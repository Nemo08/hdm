package gedcom

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Nemo08/hdm/internal/diagnostics"
)

// Кодировки и bootstrap-политика (DEV-007 §8.5; спецификация §2.5, §7.3;
// DEV-008 review fix 001).
//
// Нормативная основа: импорт декодирует transmission ТОЛЬКО в кодировке,
// объявленной HEAD.CHAR (спецификация §2.5 п.2); универсальная резервная
// кодировка (включая ASCII, Latin-1) не применяется. Если кодировка не может
// быть применена, строки сохраняются непрозрачно: исходные байты — в Raw,
// декодированное значение пусто, диагностика — error категории 2
// (спецификация §2.5 п.3, §7.3; DEV-007 §4.1 п.2). Замена на U+FFFD без
// исходных байтов не допускается.
//
// Bootstrap разрешает «замкнутый круг» (отчёт Q1–Q2, флаг F-10): HEAD.CHAR
// находится внутри заголовка, который уже должен быть декодирован. Разрешение:
//
//  1. BOM не является селектором декодера — он только определяет порядок байтов
//     UTF-16 (FE FF / FF FE при HEAD.CHAR=UNICODE) либо поглощается как маркер
//     (EF BB BF при HEAD.CHAR=UTF-8).
//  2. Декодер выбирается объявлением HEAD.CHAR (ANSEL / UTF-8 / UNICODE / ASCII).
//     Объявление ищется побайтовым регистронезависимым поиском тега CHAR в
//     ASCII- и UTF-16 LE/BE (NUL-чередующиеся) формах. Это структурное
//     распознавание потока (bootstrap), а не декодирование пользовательских
//     значений: поиск выполняется по сырым байтам до того, как кодировка известна.
//  3. UNICODE без UTF-16 BOM — порядок байтов не угадывается: непрозрачный режим
//     + error категории 2.
//  4. CHAR отсутствует или имеет неизвестное значение — непрозрачный режим
//     + error категории 2 (без отката к ASCII; строки сохраняются непрозрачно,
//     пользовательские значения не декодируются как ASCII).
//  5. UTF-16 BOM при явном объявлении ANSEL/UTF-8/ASCII — объявление не
//     переопределяется: error категории 2, декодер берётся из объявления, байты
//     BOM остаются в данных потока (первая строка провалит декодирование, байты
//     пойдут в Raw). UTF-8 BOM при объявлении, отличном от UTF-8, также не
//     поглощается: байты BOM остаются в потоке и проявляются как сбой
//     декодирования первой строки (error категории 2).
//
// Сбой декодирования строки в известной кодировке (невалидные байты): Value
// пусто, байты сохраняются в Raw, диагностика — error категории 2 с номером
// строки. В непрозрачном режиме декодирование не выполняется вовсе: все
// строки сохраняются непрозрачно (один диагностический элемент уровня потока).
//
// Терминаторы строки (отчёт Q4.3–Q4.4): ровно четыре вида — CR, LF, CRLF,
// LF+CR; жадное самое длинное совпадение. Ведущие пробелы/табы строки игнорируются
// при декодировании (Q4.5), но сохраняются в Raw аварийных строк (исходные байты
// строки, DEV-007 §4.1 п.2). Пустые строки не пропускаются здесь: правило
// «пустая строка — warning + пропуск» (§2.6) принадлежит разбору (parse.go).

const (
	lfByte    = 0x0A
	crByte    = 0x0D
	spaceByte = 0x20
	tabByte   = 0x09
)

// decodeMode — режим декодирования потока.
type decodeMode int

const (
	modeASCII  decodeMode = iota // HEAD.CHAR=ASCII: 7-bit, байты > 0x7F — сбой.
	modeANSEL                    // HEAD.CHAR=ANSEL: Z39.47-1985 / Appendix C.
	modeUTF8                     // HEAD.CHAR=UTF-8.
	modeUTF16                    // HEAD.CHAR=UNICODE + UTF-16 BOM.
	modeOpaque                   // Кодировка не определена: непрозрачное сохранение.
)

// bomKind — результат определения BOM в начале потока.
type bomKind int

const (
	bomNone    bomKind = iota // BOM отсутствует.
	bomUTF16LE                // FF FE — UTF-16 little-endian.
	bomUTF16BE                // FE FF — UTF-16 big-endian.
	bomUTF8                   // EF BB BF — UTF-8.
)

// rawLine — строка до декодирования: номер (1-based по физическим строкам
// потока, пустые строки сохраняют номера) и исходные байты без терминатора
// (включая ведущие пробелы/табы — они игнорируются только при декодировании).
type rawLine struct {
	number int
	bytes  []byte
}

// decodedLine — результат декодирования строки. Инвариант: raw != nil тогда и
// только тогда, когда строка не декодирована (сбой в известной кодировке либо
// непрозрачный режим); в этом случае value пусто, а исходные байты сохранены
// в raw. Для корректно декодированных строк raw равен nil (DEV-007 §4.1 п.3:
// байты корректных строк не дублируются).
type decodedLine struct {
	number int
	value  string
	raw    []byte
}

// decodeTransmission разбивает поток на строки и декодирует их согласно
// bootstrap-политике. Возвращает строки в исходном порядке (номера 1-based) и
// диагностику: сначала элементы уровня потока (выбор декодера, конфликт
// BOM/объявления), затем построчные ошибки декодирования по номерам строк.
// Вызывающая сторона (разбор, parse.go) строит исходное дерево из результата.
func decodeTransmission(data []byte) ([]decodedLine, []diagnostics.Item) {
	kind, bomLen := detectBOM(data)
	decl, found := findCharDeclaration(data)
	mode, diags := selectDecoder(decl, found, kind)

	// Поглощение BOM только когда оно согласовано с объявлением (политика п.1, п.5):
	// UTF-16 BOM при UNICODE, UTF-8 BOM при UTF-8. Иначе байты BOM остаются в данных.
	body := data
	switch {
	case mode == modeUTF16:
		body = data[bomLen:]
	case mode == modeUTF8 && kind == bomUTF8:
		body = data[bomLen:]
	}

	var lines []rawLine
	if mode == modeUTF16 {
		lines = splitLinesUTF16(body, kind == bomUTF16LE)
	} else {
		lines = splitLines(body)
	}

	out := make([]decodedLine, 0, len(lines))
	le := kind == bomUTF16LE
	for _, ln := range lines {
		dl, err := decodeLine(ln, mode, le)
		out = append(out, dl)
		if err != "" {
			diags = append(diags, diagnostics.Item{
				Category: diagnostics.CategoryEncoding,
				Level:    diagnostics.LevelError,
				Message:  err,
				Line:     ln.number,
			})
		}
	}
	return out, diags
}

// selectDecoder выбирает декодер по объявлению HEAD.CHAR и BOM (политика п.1–5).
func selectDecoder(decl string, found bool, bom bomKind) (decodeMode, []diagnostics.Item) {
	if !found {
		return modeOpaque, []diagnostics.Item{{
			Category: diagnostics.CategoryEncoding,
			Level:    diagnostics.LevelError,
			Message:  "HEAD.CHAR не найдено: кодировка не объявлена, поток сохранён непрозрачно",
		}}
	}
	utf16BOM := bom == bomUTF16LE || bom == bomUTF16BE
	switch decl {
	case "ANSEL":
		if utf16BOM {
			return modeANSEL, []diagnostics.Item{{
				Category: diagnostics.CategoryEncoding,
				Level:    diagnostics.LevelError,
				Message:  "UTF-16 BOM конфликтует с объявлением HEAD.CHAR=ANSEL: объявление не переопределено, байты BOM сохранены в потоке",
			}}
		}
		return modeANSEL, nil
	case "UTF-8":
		if utf16BOM {
			return modeUTF8, []diagnostics.Item{{
				Category: diagnostics.CategoryEncoding,
				Level:    diagnostics.LevelError,
				Message:  "UTF-16 BOM конфликтует с объявлением HEAD.CHAR=UTF-8: объявление не переопределено, байты BOM сохранены в потоке",
			}}
		}
		return modeUTF8, nil
	case "UNICODE":
		if utf16BOM {
			return modeUTF16, nil
		}
		return modeOpaque, []diagnostics.Item{{
			Category: diagnostics.CategoryEncoding,
			Level:    diagnostics.LevelError,
			Message:  "HEAD.CHAR=UNICODE без UTF-16 BOM: порядок байтов не угадывается, поток сохранён непрозрачно",
		}}
	case "ASCII":
		if utf16BOM {
			return modeASCII, []diagnostics.Item{{
				Category: diagnostics.CategoryEncoding,
				Level:    diagnostics.LevelError,
				Message:  "UTF-16 BOM конфликтует с объявлением HEAD.CHAR=ASCII: объявление не переопределено, байты BOM сохранены в потоке",
			}}
		}
		return modeASCII, nil
	default:
		msg := "неизвестное значение HEAD.CHAR: " + decl + ": поток сохранён непрозрачно"
		if decl == "" {
			msg = "тег HEAD.CHAR без значения: поток сохранён непрозрачно"
		}
		return modeOpaque, []diagnostics.Item{{
			Category: diagnostics.CategoryEncoding,
			Level:    diagnostics.LevelError,
			Message:  msg,
		}}
	}
}

// findCharDeclaration ищет объявление HEAD.CHAR побайтовым регистронезависимым
// поиском в ASCII- и UTF-16 (NUL-чередующейся) байтовых формах. Это структурное
// распознавание потока для bootstrap (флаг F-10): поиск идёт по сырым байтам до
// того, как кодировка известна, и не декодирует значения. Тег распознаётся
// только в позиции начала строки (isBootstrapLineStart): после терминатора,
// необязательные ведущие пробелы/табы (Q4.5), уровень из 1–2 цифр, пробел.
// Побеждает первая подошедшая строка. Эвристика допускает патологические
// ложные срабатывания (строка внутри значения, совпадающая с шаблоном
// «уровень+CHAR»): например, NUL-байт сразу после терминатора в ASCII-потоке.
func findCharDeclaration(data []byte) (string, bool) {
	_, bomLen := detectBOM(data)
	for i := 0; i < len(data); i++ {
		if !isBootstrapLineStart(data, i, bomLen) {
			continue // Не начало строки.
		}
		if value, ok := matchCharLine(data, i); ok {
			return value, true
		}
	}
	return "", false
}

// isBootstrapLineStart определяет, может ли позиция i быть началом физической
// строки в одной из байтовых форм:
//   - ASCII: строка начинается после байта терминатора CR/LF (или в начале
//     потока / сразу после BOM);
//   - UTF-16 BE: строка начинается с верхнего байта первого символа,
//     предыдущий байт — младшая половина терминатора (0x0A/0x0D): правило
//     ASCII работает;
//   - UTF-16 LE: младшая половина терминатора — NUL, поэтому строка начинается
//     после пары (CR|LF, NUL).
func isBootstrapLineStart(data []byte, i, bomLen int) bool {
	if i == 0 || i == bomLen {
		return true // Начало потока или первой строки после BOM.
	}
	if b := data[i-1]; b == lfByte || b == crByte {
		return true // ASCII / UTF-16 BE: перед позицией — терминатор.
	}
	return i >= 2 && data[i-1] == 0x00 && (data[i-2] == lfByte || data[i-2] == crByte)
}

// matchCharLine проверяет, является ли строка, начинающаяся в lineStart,
// строкой тега CHAR, и извлекает её значение (верхний регистр; значения
// стандарта — чистый ASCII).
func matchCharLine(data []byte, lineStart int) (string, bool) {
	i := skipLineSpace(data, lineStart)
	digits := 0
	for i < len(data) && digits < 3 && isASCIIDigit(data[i]) {
		digits++
		i++
	}
	if digits != 1 && digits != 2 {
		return "", false
	}
	i = skipLineSpace(data, i)
	n, ok := matchTagAt(data, i)
	if !ok {
		return "", false
	}
	return strings.ToUpper(extractCharValue(data, i+n)), true
}

// matchTagAt проверяет тег CHAR без учёта регистра в позиции data[pos:] и
// возвращает число поглощённых байтов. Две байтовые формы: ASCII ("CHAR") и
// UTF-16 (NUL после каждого символа тега). UTF-16 BE покрыта тем же
// NUL-чередующимся паттерном: skipLineSpace стирает NUL перед каждым символом,
// после чего тег BE побайтово равен тегу LE (восьмой байт — верхняя половина
// следующего символа: 0x00 для любого ASCII-символа после тега).
func matchTagAt(data []byte, pos int) (int, bool) {
	tag := [4]byte{'C', 'H', 'A', 'R'}
	if pos+4 <= len(data) { // ASCII-форма.
		ok := true
		for i, want := range tag {
			if !eqASCIIByteCI(data[pos+i], want) {
				ok = false
				break
			}
		}
		if ok {
			return 4, true
		}
	}
	if pos+8 <= len(data) { // UTF-16 (LE и BE после пропуска NUL): NUL после символа.
		ok := true
		for i, want := range tag {
			if !eqASCIIByteCI(data[pos+2*i], want) || data[pos+2*i+1] != 0x00 {
				ok = false
				break
			}
		}
		if ok {
			return 8, true
		}
	}
	return 0, false
}

// eqASCIIByteCI сравнивает байт с литерой ASCII без учёта регистра (буквы
// различаются битом 0x20).
func eqASCIIByteCI(got, want byte) bool {
	return got == want || got == want^0x20
}

// skipLineSpace пропускает ведущие пробелы/табы и NUL-выравнивание (UTF-16
// формы) — эвристика bootstrap.
func skipLineSpace(data []byte, i int) int {
	for i < len(data) && isLineSpaceByte(data[i]) {
		i++
	}
	return i
}

func isLineSpaceByte(b byte) bool {
	return b == spaceByte || b == tabByte || b == 0x00
}

func isASCIIDigit(b byte) bool {
	return b >= 0x30 && b <= 0x39
}

// extractCharValue извлекает токен значения CHAR, начиная с позиции from:
// сначала пропускает разделитель между тегом и значением (пробел/таб/NUL),
// затем собирает байты, не являющиеся разделителями (пробел/таб) или
// терминаторами (CR/LF), пропуская NUL-выравнивание (UTF-16 формы).
// Форма-агностична: значения CHAR стандарта (ANSEL/UTF-8/UNICODE/ASCII) —
// чистый ASCII. Пустой токен означает «тег без значения».
func extractCharValue(data []byte, from int) string {
	i := from
	for i < len(data) && isLineSpaceByte(data[i]) {
		i++ // Разделитель между тегом и значением.
	}
	var out []byte
	for ; i < len(data); i++ {
		b := data[i]
		switch b {
		case 0x00:
			continue // NUL-выравнивание (UTF-16 формы).
		case spaceByte, tabByte, crByte, lfByte:
			return string(out) // Токен закончился.
		default:
			out = append(out, b)
		}
	}
	return string(out)
}

// splitLines разбивает поток на физические строки терминаторами (CR, LF,
// CRLF, LF+CR — жадное самое длинное совпадение, Q4.3–Q4.4). Пустые строки
// сохраняют номера и передаются дальше: правило «пустая строка — warning +
// пропуск» (§2.6) принадлежит разбору. Последняя строка без терминатора
// возвращается как строка.
func splitLines(data []byte) []rawLine {
	var lines []rawLine
	number := 1
	start := 0
	for i := 0; i < len(data); i++ {
		b := data[i]
		if b != crByte && b != lfByte {
			continue
		}
		end := i + 1
		if i+1 < len(data) && ((b == crByte && data[i+1] == lfByte) || (b == lfByte && data[i+1] == crByte)) {
			end = i + 2 // CRLF или LF+CR — один терминатор.
		}
		lines = append(lines, rawLine{number: number, bytes: data[start:i]})
		number++
		i = end - 1
		start = end
	}
	if start < len(data) {
		lines = append(lines, rawLine{number: number, bytes: data[start:]})
	}
	return lines
}

// splitLinesUTF16 разбивает поток на физические строки в пространстве кодовых
// единиц: терминаторы — кодовые единицы 0x000D/0x000A с тем же жадным правилом.
// Байты каждой строки восстанавливаются согласно порядку байтов (Raw —
// исходные байты строки). Незавершённая кодовая единица в конце (нечётная
// длина) добавляется к последней строке и делает её декодирование неудачным.
func splitLinesUTF16(data []byte, le bool) []rawLine {
	units, dangling, hasDangling := toCodeUnits(data, le)
	var lines []rawLine
	number := 1
	start := 0
	for i := 0; i < len(units); i++ {
		u := units[i]
		if u != 0x000D && u != 0x000A {
			continue
		}
		end := i + 1
		if i+1 < len(units) && ((u == 0x000D && units[i+1] == 0x000A) || (u == 0x000A && units[i+1] == 0x000D)) {
			end = i + 2 // CRLF или LF+CR — один терминатор.
		}
		lines = append(lines, rawLine{number: number, bytes: unitsToBytes(units[start:i], le)})
		number++
		i = end - 1
		start = end
	}
	if hasDangling || start < len(units) {
		tail := unitsToBytes(units[start:], le)
		if hasDangling {
			tail = append(tail, dangling)
		}
		lines = append(lines, rawLine{number: number, bytes: tail})
	}
	return lines
}

// toCodeUnits преобразует байты в кодовые единицы UTF-16 согласно порядку
// байтов; незавершённая конечная кодовая единица (нечётная длина)
// возвращается отдельно (dangling).
func toCodeUnits(data []byte, le bool) (units []uint16, dangling byte, hasDangling bool) {
	units = make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		if le {
			units = append(units, uint16(data[i])|uint16(data[i+1])<<8)
		} else {
			units = append(units, uint16(data[i])<<8|uint16(data[i+1]))
		}
	}
	if len(data)%2 == 1 {
		dangling = data[len(data)-1]
		hasDangling = true
	}
	return units, dangling, hasDangling
}

// unitsToBytes восстанавливает байты из кодовых единиц согласно порядку байтов.
func unitsToBytes(units []uint16, le bool) []byte {
	out := make([]byte, 0, len(units)*2)
	for _, u := range units {
		if le {
			out = append(out, byte(u), byte(u>>8))
		} else {
			out = append(out, byte(u>>8), byte(u))
		}
	}
	return out
}

// decodeLine декодирует одну строку. Возвращает результат и сообщение
// диагностики (пустое — ошибки нет). При сбое: value пусто, raw — исходные
// байты строки (DEV-007 §4.1 п.2).
func decodeLine(ln rawLine, mode decodeMode, le bool) (decodedLine, string) {
	if mode == modeOpaque {
		// Непрозрачный режим: декодирование не выполняется, байты сохраняются.
		return decodedLine{number: ln.number, raw: ln.bytes}, ""
	}
	content := ln.bytes
	if mode != modeUTF16 {
		content = trimLeadingSpace(ln.bytes) // Ведущие пробелы/табы игнорируются (Q4.5).
	}
	var (
		value string
		ok    bool
	)
	switch mode {
	case modeASCII:
		value, ok = decodeASCII(content)
	case modeUTF8:
		value, ok = decodeUTF8(content)
	case modeANSEL:
		value, ok = decodeANSEL(content)
	case modeUTF16:
		value, ok = decodeUTF16(content, le)
	}
	if !ok {
		return decodedLine{number: ln.number, raw: ln.bytes},
			fmt.Sprintf("сбой декодирования в кодировке %s", modeName(mode))
	}
	return decodedLine{number: ln.number, value: value}, ""
}

// modeName — человекочитаемое имя кодировки для диагностики.
func modeName(mode decodeMode) string {
	switch mode {
	case modeASCII:
		return "ASCII"
	case modeANSEL:
		return "ANSEL"
	case modeUTF8:
		return "UTF-8"
	case modeUTF16:
		return "UTF-16"
	case modeOpaque:
		return "не определена"
	}
	return "неизвестна"
}

// trimLeadingSpace убирает ведущие пробелы/табы строки (игнорируются при
// декодировании, Q4.5); исходные байты при этом сохраняются в Raw.
func trimLeadingSpace(b []byte) []byte {
	i := 0
	for i < len(b) && (b[i] == spaceByte || b[i] == tabByte) {
		i++
	}
	return b[i:]
}

// decodeASCII декодирует 7-битную строку: байты > 0x7F — сбой декодирования
// (DEV-007 §8.5, строка ASCII).
func decodeASCII(b []byte) (string, bool) {
	for _, c := range b {
		if c > 0x7F {
			return "", false
		}
	}
	return string(b), true
}

// decodeUTF8 декодирует строку по Unicode UTF-8; невалидные последовательности —
// сбой декодирования (замена на U+FFFD без исходных байтов недопустима).
func decodeUTF8(b []byte) (string, bool) {
	if !utf8.Valid(b) {
		return "", false
	}
	return string(b), true
}

// decodeUTF16 декодирует строку UTF-16: суррогатные пары валидируются вручную
// (unicode/utf16.Decode не используется — он заменяет одиночные суррогаты на
// U+FFFD, что недопустимо без исходных байтов); ведущие кодовые единицы
// пробела/табула игнорируются (Q4.5). Нечётная длина — сбой декодирования.
func decodeUTF16(b []byte, le bool) (string, bool) {
	if len(b)%2 != 0 {
		return "", false
	}
	units, _, _ := toCodeUnits(b, le)
	i := 0
	for i < len(units) && (units[i] == 0x0020 || units[i] == 0x0009) {
		i++
	}
	units = units[i:]
	var out []rune
	for i := 0; i < len(units); i++ {
		u := uint32(units[i])
		switch {
		case u >= 0xD800 && u <= 0xDBFF: // Старший суррогат.
			if i+1 >= len(units) {
				return "", false // Одиночный старший суррогат.
			}
			l := uint32(units[i+1])
			if l < 0xDC00 || l > 0xDFFF {
				return "", false // Старший суррогат без младшего.
			}
			out = append(out, rune(0x10000+(u-0xD800)<<10+(l-0xDC00)))
			i++
		case u >= 0xDC00 && u <= 0xDFFF:
			return "", false // Одиночный младший суррогат.
		default:
			out = append(out, rune(u))
		}
	}
	return string(out), true
}

// detectBOM ищет BOM в начале потока и возвращает его вид и длину в байтах.
func detectBOM(data []byte) (bomKind, int) {
	switch {
	case len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE:
		return bomUTF16LE, 2
	case len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF:
		return bomUTF16BE, 2
	case len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF:
		return bomUTF8, 3
	}
	return bomNone, 0
}
