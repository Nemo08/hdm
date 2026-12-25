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
//  4. CHAR отсутствует, не найден в непосредственной ветке HEAD или имеет
//     неизвестное значение — непрозрачный режим + error категории 2 (без
//     отката к ASCII; пользовательские значения не декодируются как ASCII).
//  5. Любое несовпадение BOM и объявления (UTF-16 BOM при ANSEL/UTF-8/ASCII,
//     UTF-8 BOM при ANSEL/ASCII/UNICODE) — объявление не переопределяется:
//     error категории 2 уровня потока, байты BOM не поглощаются и остаются
//     в данных (проявляются как сбой декодирования первой строки, байты уходят
//     в Raw). Исключение — UTF-8 BOM при UTF-8: поглощается как маркер.
//  6. Объявление HEAD.CHAR принимается только из непосредственной ветки
//     начальной записи HEAD (review fix 002 R1): строка уровня 1 с точным
//     токеном CHAR и обязательным разделителем-пробелом, до первой строки
//     уровня 0 после HEAD. HEAD должен быть первой записью передачи (GEDCOM
//     5.5.1, review fix 003): если до «0 HEAD» встретилась другая запись
//     уровня 0 — объявление не найдено; в последующих записях объявление не
//     ищется. Обнаружение уровня/тега — побайтовая структурная эвристика
//     (ASCII и UTF-16 NUL-чередующиеся формы); граница тега проверяется
//     (пробел/CR/LF/конец потока), поэтому CHARX и CHARUTF-8 тегом CHAR не
//     считаются. Если HEAD или его CHAR нельзя надёжно распознать —
//     непрозрачный режим.
//
// Сбой декодирования строки в известной кодировке (невалидные байты): Value
// пусто, байты сохраняются в Raw, диагностика — error категории 2 с номером
// строки. В непрозрачном режиме декодирование не выполняется вовсе: все
// строки сохраняются непрозрачно (один диагностический элемент уровня потока).
//
// Терминаторы строки (отчёт Q4.3–Q4.4): ровно четыре вида — CR, LF, CRLF,
// LF+CR; жадное самое длинное совпадение. Декодер сохраняет все декодируемые
// символы строки, включая ведущие пробелы/табы (review fix 002 R2): разделитель
// после тега и обработка значения — зона синтаксического парсера (спецификация
// §2.4.1: ровно один пробел после тега — delim, дополнительные ведущие пробелы
// значения сохраняются как часть значения). Ведущие пробелы также сохраняются
// в Raw аварийных строк (исходные байты строки, DEV-007 §4.1 п.2). Пустые
// строки не пропускаются здесь: правило «пустая строка — warning + пропуск»
// (§2.6) принадлежит разбору (parse.go).
//
// Непрозрачный режим (review fix 002 R3): границы строк определяются кодировкой
// (в UTF-16 терминаторы — кодовые единицы с NUL-байтами), поэтому без надёжно
// известной кодировки и порядка байтов они ненадёжно определимы. Поток целиком
// сохраняется одним непрозрачным блоком (number = wholeStreamNumber), без ложной
// структуры строк и без побайтовой разрезки UTF-16.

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

// wholeStreamNumber — номер строки для непрозрачного блока всего потока
// (review fix 002 R3): в непрозрачном режиме поток не разбивается на строки,
// поэтому структура строк ложна; 0 — согласованно с Line=0 потоковых
// диагностик (номера строк 1-based).
const wholeStreamNumber = 0

// rawLine — строка до декодирования: номер (1-based по физическим строкам
// потока, пустые строки сохраняют номера) и исходные байты без терминатора
// (включая ведущие пробелы/табы — декодер их сохраняет, review fix 002 R2).
type rawLine struct {
	number int
	bytes  []byte
}

// decodedLine — результат декодирования строки. Инвариант: raw != nil тогда и
// только тогда, когда строка не декодирована (сбой в известной кодировке либо
// непрозрачный режим); в этом случае value пусто, а исходные байты сохранены
// в raw. Для корректно декодированных строк raw равен nil (DEV-007 §4.1 п.3:
// байты корректных строк не дублируются). В непрозрачном режиме весь поток
// сохраняется одним блоком с number = wholeStreamNumber (R3): побайтовая
// разрезка UTF-16 давала бы ложную структуру строк.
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

	// Непрозрачный режим (review fix 002 R3): границы строк определяются
	// кодировкой (в UTF-16 терминаторы — кодовые единицы с NUL-байтами), поэтому
	// без надёжно известной кодировки и порядка байтов они ненадёжно определимы.
	// Поток целиком без потерь сохраняется одним непрозрачным блоком, без ложной
	// структуры строк и без побайтовой разрезки UTF-16.
	if mode == modeOpaque {
		if len(data) == 0 {
			return nil, diags
		}
		return []decodedLine{{number: wholeStreamNumber, raw: data}}, diags
	}

	// Поглощение BOM только когда оно согласовано с объявлением (политика п.1, п.5;
	// review fix 002 R4): UTF-16 BOM при UNICODE, UTF-8 BOM при UTF-8. Во всех
	// остальных случаях байты BOM не поглощаются и остаются в данных
	// (проявляются как сбой декодирования первой строки, байты уходят в Raw).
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

// selectDecoder выбирает декодер по объявлению HEAD.CHAR и BOM (политика п.1–6;
// review fix 002 R4: любое несовпадение BOM и объявления — потоковая диагностика,
// объявление не переопределяется, байты BOM не поглощаются).
func selectDecoder(decl string, found bool, bom bomKind) (decodeMode, []diagnostics.Item) {
	if !found {
		return modeOpaque, []diagnostics.Item{{
			Category: diagnostics.CategoryEncoding,
			Level:    diagnostics.LevelError,
			Message:  "HEAD.CHAR не найдено: кодировка не объявлена, поток сохранён непрозрачно",
		}}
	}
	utf16BOM := bom == bomUTF16LE || bom == bomUTF16BE
	utf8BOM := bom == bomUTF8
	switch decl {
	case "ANSEL":
		if diag, ok := bomConflictDiag("ANSEL", utf16BOM, utf8BOM); ok {
			return modeANSEL, []diagnostics.Item{diag}
		}
		return modeANSEL, nil
	case "UTF-8":
		// UTF-8 BOM при UTF-8 — единственный согласованный маркер (политика п.1),
		// поглощается в decodeTransmission; diagnostics не требуется.
		if diag, ok := bomConflictDiag("UTF-8", utf16BOM, false); ok {
			return modeUTF8, []diagnostics.Item{diag}
		}
		return modeUTF8, nil
	case "UNICODE":
		if utf16BOM {
			return modeUTF16, nil
		}
		if utf8BOM {
			return modeOpaque, []diagnostics.Item{{
				Category: diagnostics.CategoryEncoding,
				Level:    diagnostics.LevelError,
				Message:  "UTF-8 BOM конфликтует с объявлением HEAD.CHAR=UNICODE: объявление не переопределено, поток сохранён непрозрачно (порядок байтов не угадывается)",
			}}
		}
		return modeOpaque, []diagnostics.Item{{
			Category: diagnostics.CategoryEncoding,
			Level:    diagnostics.LevelError,
			Message:  "HEAD.CHAR=UNICODE без UTF-16 BOM: порядок байтов не угадывается, поток сохранён непрозрачно",
		}}
	case "ASCII":
		if diag, ok := bomConflictDiag("ASCII", utf16BOM, utf8BOM); ok {
			return modeASCII, []diagnostics.Item{diag}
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

// bomConflictDiag конструирует потоковую диагностику несовпадения BOM и
// объявления HEAD.CHAR (review fix 002 R4): объявление не переопределяется,
// байты BOM не поглощаются и остаются в данных потока (проявляются как сбой
// декодирования первой строки, байты уходят в Raw).
func bomConflictDiag(decl string, utf16BOM, utf8BOM bool) (diagnostics.Item, bool) {
	var bomName string
	switch {
	case utf16BOM:
		bomName = "UTF-16"
	case utf8BOM:
		bomName = "UTF-8"
	default:
		return diagnostics.Item{}, false
	}
	return diagnostics.Item{
		Category: diagnostics.CategoryEncoding,
		Level:    diagnostics.LevelError,
		Message:  bomName + " BOM конфликтует с объявлением HEAD.CHAR=" + decl + ": объявление не переопределено, байты BOM сохранены в потоке",
	}, true
}

// findCharDeclaration ищет объявление HEAD.CHAR побайтовым регистронезависимым
// поиском в ASCII- и UTF-16 (NUL-чередующейся) байтовых формах. Это структурное
// распознавание потока для bootstrap (флаг F-10): поиск идёт по сырым байтам до
// того, как кодировка известна, и не декодирует значения.
//
// Объявление принимается только из непосредственной ветки начальной записи HEAD
// (review fix 002 R1), двумя фазами:
//
//  1. HEAD как первая запись передачи (GEDCOM 5.5.1, review fix 003): первая
//     строка, структурно распознанная как запись уровня 0, должна быть точной
//     «0 HEAD» (уровень 0, обязательный разделитель-пробел, тег HEAD с
//     границей); другая запись уровня 0 до HEAD означает, что объявление не
//     найдено, и HEAD в последующих записях не ищется;
//  2. Строки уровня 1 внутри блока HEAD — до следующей строки уровня 0 (или конца
//     потока): уровень ровно «1», обязательный разделитель-пробел, точный токен
//     CHAR с границей (пробел/CR/LF/конец потока — CHARX и CHARUTF-8 не тег CHAR),
//     побеждает первая подошедшая строка.
//
// В последующих записях объявление не ищется. Если HEAD не является первой
// записью передачи либо его CHAR нельзя надёжно распознать — объявление не
// найдено (непрозрачный режим). Эвристика допускает патологические ложные
// срабатывания (строка внутри значения, совпадающая с шаблоном «уровень+CHAR»):
// например, NUL-байт сразу после терминатора в ASCII-потоке.
func findCharDeclaration(data []byte) (string, bool) {
	_, bomLen := detectBOM(data)
	// Фаза 1: HEAD как первая запись передачи — начало ветки HEAD
	// (review fix 003): другая запись уровня 0 до «0 HEAD» отвергает
	// объявление, HEAD в последующих записях не ищется.
	afterHeadTag, ok := findHeadLine(data, bomLen)
	if !ok {
		return "", false
	}
	// Фаза 2: уровень-1 строки блока HEAD до следующей строки уровня 0.
	// Сканирование начинается сразу за тегом HEAD: позиции внутри остатка
	// строки HEAD не являются началами строк (isBootstrapLineStart), поэтому
	// остаток (разделитель, значение, терминатор) пропускается автоматически.
	for i := afterHeadTag; i < len(data); i++ {
		if !isBootstrapLineStart(data, i, bomLen) {
			continue // Не начало строки.
		}
		j := skipLineSpace(data, i)
		if j >= len(data) {
			break // Хвост потока — пробелы/табы без терминатора.
		}
		if data[j] == '0' {
			return "", false // Следующая строка уровня 0: блок HEAD закрыт.
		}
		if value, ok := matchCharLine(data, i); ok {
			return value, true
		}
	}
	// Блок HEAD закрыт строкой уровня 0 либо CHAR-строки в блоке нет.
	return "", false
}

// findHeadLine находит запись HEAD как первую запись передачи (GEDCOM 5.5.1,
// review fix 003) и возвращает позицию сразу за тегом HEAD. Обход строк потока:
// первая строка, структурно распознанная как запись уровня 0 (isLevel0RecordLine),
// должна быть HEAD. Если до HEAD встретилась другая запись уровня 0 — объявление
// не найдено, HEAD в последующих записях не ищется. Строки, не являющиеся
// записями уровня 0 (пустые, дефектные, уровень >= 1), пропускаются: по
// спецификации §2.6 строка вне записи (до HEAD) — warning, HEAD остаётся первой
// записью. Дальнейший поиск ветки начинается с позиции за тегом: начало
// следующей физической строки определяется isBootstrapLineStart, поэтому
// остаток строки HEAD (разделитель, значение, терминатор) пропускается
// автоматически — в отличие от поиска терминатора, который не срабатывает на
// разделителе или значении после тега и на CRLF в UTF-16 LE (терминатор из двух
// половин).
func findHeadLine(data []byte, bomLen int) (int, bool) {
	for i := 0; i < len(data); i++ {
		if !isBootstrapLineStart(data, i, bomLen) {
			continue
		}
		if !isLevel0RecordLine(data, i) {
			continue // Не запись уровня 0: пустая/дефектная строка или уровень >= 1.
		}
		tag, afterTag, ok := matchLevelTagLine(data, i, '0', "HEAD")
		if !ok || tag != "HEAD" {
			return 0, false // Другая запись уровня 0 до HEAD: HEAD не первая запись.
		}
		return afterTag, true
	}
	return 0, false
}

// isLevel0RecordLine структурно проверяет, может ли строка, начинающаяся в
// lineStart, быть записью уровня 0 (review fixes 003, 004) по производственной
// форме GEDCOM 5.5.1: gedcom_line := level + delim + [optional_xref_ID] + tag,
// где optional_xref_ID := xref_ID + delim, xref_ID := '@' + identifier + '@'.
//
// Проверки (review fix 004):
//
//   - уровень начинается в начале физической строки: ведущие пробелы/табы не
//     часть корректной записи уровня 0 (первый символ — '0' в формах ASCII и
//     UTF-16 LE, пара «NUL, '0'» — в UTF-16 BE);
//   - обязательный разделитель-пробел после уровня (spaceDelimPos);
//   - тег: первый символ — alpha или digit (alpha стандарта включает '_'
//     0x5F); форма '@' после разделителя — XREF, проверяется xrefRecordOK;
//   - незавершённый XREF или отсутствующий тег — не запись уровня 0.
//
// Точный тег не разбирается: структурной формы достаточно для проверки «HEAD —
// первая запись передачи»; сравнение с HEAD выполняет matchLevelTagLine.
// Проверка минимальна (bootstrap — не полноценный парсер): допустимые символы
// тела идентификатора не перечисляются — остановки по '@' и терминатору
// достаточно для надёжного распознавания структуры записи.
func isLevel0RecordLine(data []byte, lineStart int) bool {
	// Уровень — первый символ физической строки (review fix 004): ведущие
	// пробелы/табы записью уровня 0 не считаются.
	var afterDigit int
	switch {
	case lineStart < len(data) && data[lineStart] == '0':
		afterDigit = lineStart + 1 // ASCII / UTF-16 LE: младшая половина '0'.
	case lineStart+1 < len(data) && data[lineStart] == 0x00 && data[lineStart+1] == '0':
		afterDigit = lineStart + 2 // UTF-16 BE: верхняя, затем младшая половина.
	default:
		return false
	}
	tagPos, ok := spaceDelimPos(data, afterDigit)
	if !ok || tagPos >= len(data) {
		return false // Разделитель-пробел обязателен; тег отсутствует.
	}
	if data[tagPos] != '@' {
		return isAlphaOrDigit(data[tagPos]) // Тег напрямую (без XREF).
	}
	return xrefRecordOK(data, tagPos) // XREF-форма: '@' + id + '@' + delim + tag.
}

// xrefRecordOK проверяет XREF-форму записи уровня 0 (review fix 004); tagPos —
// позиция открывающего '@'. Требуется: первый символ идентификатора — alpha или
// digit, закрывающий '@' до терминатора/конца потока, разделитель после
// закрывающего '@' и тег с допустимым первым символом. Незавершённый XREF
// (нет закрывающего '@') или отсутствующий тег — не запись уровня 0. NUL
// пропускается как NUL-выравнивание UTF-16 (эвристика bootstrap).
func xrefRecordOK(data []byte, tagPos int) bool {
	closePos := -1
	for p := tagPos + 1; p < len(data); p++ {
		b := data[p]
		if b == 0x00 {
			continue // NUL-выравнивание (UTF-16 формы).
		}
		if b == '@' {
			closePos = p
			break
		}
		if b == crByte || b == lfByte {
			return false // Незавершённый XREF: строка закончилась.
		}
	}
	if closePos < 0 {
		return false // Незавершённый XREF: закрывающего '@' нет до конца потока.
	}
	// Первый символ идентификатора: первый байт, не являющийся NUL, после
	// открывающего '@' (совпадает с открывающим — пустой идентификатор).
	q := tagPos + 1
	for q < closePos && data[q] == 0x00 {
		q++
	}
	if q == closePos || !isAlphaOrDigit(data[q]) {
		return false // Пустой идентификатор или недопустимый первый символ.
	}
	// Разделитель после закрывающего '@' и тег с допустимым первым символом.
	tagPos2, ok := spaceDelimPos(data, closePos+1)
	if !ok || tagPos2 >= len(data) {
		return false // После XREF нет разделителя или тега.
	}
	return isAlphaOrDigit(data[tagPos2])
}

// isAlphaOrDigit — alpha или digit: допустимый первый символ тега GEDCOM или
// идентификатора xref_ID. По производственным правилам GEDCOM 5.5.1
// (спецификация §2.2): alpha := [(0x41)-(0x5A) | (0x61)-(0x7A) | (0x5F)]
// (включает '_'), digit := 0-9; первый символ xref_ID — alpha или digit, тег —
// строка из alpha/digit.
func isAlphaOrDigit(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') ||
		(b >= '0' && b <= '9') || b == '_'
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
// строкой «1 CHAR <значение>» непосредственной ветки HEAD (review fix 002 R1):
// уровень ровно «1», обязательный разделитель-пробел, точный токен CHAR с
// границей. Извлекает значение (верхний регистр; значения стандарта — чистый
// ASCII). Пустой токен означает «тег без значения».
func matchCharLine(data []byte, lineStart int) (string, bool) {
	tag, afterTag, ok := matchLevelTagLine(data, lineStart, '1', "CHAR")
	if !ok || tag != "CHAR" {
		return "", false
	}
	return strings.ToUpper(extractCharValue(data, afterTag)), true
}

// matchLevelTagLine проверяет, что строка, начинающаяся в lineStart, имеет
// вид: [ведущие пробелы/табы] LEVEL (ровно одна цифра levelDigit) +
// обязательный разделитель-пробел + тег tag (точный токен без учёта регистра,
// граница — пробел/CR/LF/конец потока; review fix 002 R1). Возвращает имя тега
// (верхний регистр) и позицию сразу за тегом. Разделитель и граница проверяются
// в обеих байтовых формах (ASCII и UTF-16 NUL-чередующаяся): между младшими
// половинами цифрового раздела и первого символа тега лежит ровно один
// пробельный символ-разделитель — [20] в ASCII-форме и [00, 20, 00] в UTF-16
// (LE и BE дают одинаковый побайтовый паттерн).
func matchLevelTagLine(data []byte, lineStart int, levelDigit byte, tag string) (string, int, bool) {
	i := skipLineSpace(data, lineStart)
	if i >= len(data) || data[i] != levelDigit {
		return "", 0, false
	}
	i++ // Цифра уровня поглощена.
	tagPos, ok := spaceDelimPos(data, i)
	if !ok {
		return "", 0, false // Разделитель-пробел обязателен.
	}
	n, ok := matchTagAt(data, tagPos, tag)
	if !ok {
		return "", 0, false
	}
	afterTag := tagPos + n
	if !tagBoundaryOK(data, afterTag, n) {
		return "", 0, false // Граница тега: пробел/CR/LF/конец потока.
	}
	return strings.ToUpper(tag), afterTag, true
}

// spaceDelimPos проверяет, что ровно один пробел-разделитель стоит сразу за
// младшей половиной цифры уровня (позиция i — первый байт после цифры), и
// возвращает позицию младшей половины первого символа тега. Формы: ASCII —
// [20]; UTF-16 LE и BE — [00, 20, 00] (верхняя половина цифры, пробел,
// верхняя половина первого символа тега — для ASCII-символов она равна 0x00).
func spaceDelimPos(data []byte, i int) (int, bool) {
	if i < len(data) && data[i] == spaceByte {
		return i + 1, true // ASCII-форма.
	}
	if i+2 < len(data) && data[i] == 0x00 && data[i+1] == spaceByte && data[i+2] == 0x00 {
		return i + 3, true // UTF-16 (LE и BE).
	}
	return 0, false
}

// tagBoundaryOK проверяет граница тега: позиция afterTag — конец потока либо
// пробел/CR/LF (начало разделителя или терминатора). Для UTF-16-форм (n == 8)
// граница проверяется в обеих раскладках: LE — младшая половина следующего
// символа (0x20/0x0D/0x0A), BE — верхняя половина (0x00) и младшая.
func tagBoundaryOK(data []byte, afterTag int, n int) bool {
	if afterTag >= len(data) {
		return true // Конец потока.
	}
	if n == 4 { // ASCII-форма.
		b := data[afterTag]
		return b == spaceByte || b == crByte || b == lfByte
	}
	b := data[afterTag]
	if b == spaceByte || b == crByte || b == lfByte {
		return true // UTF-16 LE: младшая половина разделителя/терминатора.
	}
	// UTF-16 BE: верхняя половина (0x00), затем младшая.
	return b == 0x00 && afterTag+1 < len(data) &&
		(data[afterTag+1] == spaceByte || data[afterTag+1] == crByte || data[afterTag+1] == lfByte)
}

// matchTagAt проверяет тег tag (ровно 4 ASCII-символа, без учёта регистра) в
// позиции data[pos:] и возвращает число поглощённых байтов. Две байтовые формы:
// ASCII и UTF-16 (NUL после каждого символа тега). UTF-16 BE покрыта тем же
// NUL-чередующимся паттерном: skipLineSpace стирает NUL перед каждым символом,
// после чего тег BE побайтово равен тегу LE.
func matchTagAt(data []byte, pos int, tag string) (int, bool) {
	if len(tag) != 4 {
		return 0, false
	}
	if pos+4 <= len(data) { // ASCII-форма.
		ok := true
		for i := 0; i < 4; i++ {
			if !eqASCIIByteCI(data[pos+i], tag[i]) {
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
		for i := 0; i < 4; i++ {
			if !eqASCIIByteCI(data[pos+2*i], tag[i]) || data[pos+2*i+1] != 0x00 {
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

// decodeLine декодирует одну строку. Декодер сохраняет все декодируемые
// символы строки, включая ведущие пробелы/табы (review fix 002 R2): разделитель
// после тега и обработка значения — зона синтаксического парсера (спецификация
// §2.4.1). Возвращает результат и сообщение диагностики (пустое — ошибки нет).
// При сбое: value пусто, raw — исходные байты строки (DEV-007 §4.1 п.2).
func decodeLine(ln rawLine, mode decodeMode, le bool) (decodedLine, string) {
	var (
		value string
		ok    bool
	)
	switch mode {
	case modeASCII:
		value, ok = decodeASCII(ln.bytes)
	case modeUTF8:
		value, ok = decodeUTF8(ln.bytes)
	case modeANSEL:
		value, ok = decodeANSEL(ln.bytes)
	case modeUTF16:
		value, ok = decodeUTF16(ln.bytes, le)
	case modeOpaque:
		// Непрозрачный режим: декодирование не выполняется, байты сохраняются.
		return decodedLine{number: ln.number, raw: ln.bytes}, ""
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
// U+FFFD, что недопустимо без исходных байтов). Все декодируемые символы
// строки сохраняются, включая ведущие пробелы/табы (review fix 002 R2).
// Нечётная длина — сбой декодирования.
func decodeUTF16(b []byte, le bool) (string, bool) {
	if len(b)%2 != 0 {
		return "", false
	}
	units, _, _ := toCodeUnits(b, le)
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
