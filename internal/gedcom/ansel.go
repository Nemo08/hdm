package gedcom

// Декодирование ANSEL (GEDCOM 5.5.1, Appendix C; отчёт Q1–Q2).
//
// ANSEL — надмножество ASCII (коды 0x00–0x7F идентичны ASCII); коды 0x80–0xFF:
// 16 non-spacing marcas (диакритики ПЕРЕД базовым символом), 25 spacing-символов
// и 87 кодов, не определённых таблицей стандарта (недопустимы: грамматика
// otherchar ограничена диапазоном 0x80–0xFE, флаг F-2 отчёта — 0xFF также
// недопустим). Марка без базы (конец строки или не-базовый символ) — сбой
// декодирования строки.

// precomposedKey — пара (базовый символ, диакритика) в таблице предкомпонованных форм.
type precomposedKey struct {
	base rune
	mark rune
}

// anselMarks — non-spacing диакритики: ANSEL-код -> Unicode combining-знак.
// 16 кодов Appendix C; ED (high comma, off center) и FE (high comma, centered)
// оба дают U+0313 (Unicode не различает позиции запятой); F6 (underscore) —
// только U+0332 (логический underscore ASCII 0x5F проходит passthrough).
var anselMarks = map[byte]rune{
	0xE1: 0x0300, // grave accent
	0xE2: 0x0301, // acute accent
	0xE3: 0x0302, // circumflex accent
	0xE4: 0x0303, // tilde
	0xE5: 0x0304, // macron
	0xE6: 0x0306, // breve
	0xE7: 0x0307, // dot above
	0xE8: 0x0308, // umlaut (diaeresis)
	0xE9: 0x030C, // hacek (caron)
	0xEA: 0x030A, // circle above (angstrom)
	0xED: 0x0313, // high comma, off center
	0xEE: 0x030B, // double acute accent
	0xF0: 0x0327, // cedilla
	0xF1: 0x0328, // right hook, ogonek
	0xF6: 0x0332, // underscore -> combining low line
	0xFE: 0x0313, // high comma, centered
}

// anselSpacing — spacing-символы ANSEL: код -> Unicode-руна.
// Отображение установлено по колонке Name таблицы Appendix C (нормативны
// HEX/Dec/Name; колонка Graphic — плейсхолдеры WordPerfect, Q1.5–Q1.6 отчёта):
// A1→Ł, A3→Đ, A8→·, A9→♭, AE→ا, B0→ع, B1→ł, B3→đ, B8→ı.
var anselSpacing = map[byte]rune{
	0xA1: 0x0141, // slash L uppercase   Ł
	0xA2: 0x00D8, // slash O uppercase   Ø
	0xA3: 0x0110, // slash D uppercase   Đ
	0xA4: 0x00DE, // thorn uppercase     Þ
	0xA5: 0x00C6, // ligature AE         Æ
	0xA6: 0x0152, // ligature OE         Œ
	0xA8: 0x00B7, // middle dot          ·
	0xA9: 0x266D, // musical flat        ♭
	0xAA: 0x00AE, // registered          ®
	0xAB: 0x00B1, // plus or minus       ±
	0xAE: 0x0627, // alif                ا
	0xB0: 0x0639, // ayn                 ع
	0xB1: 0x0142, // slash l lowercase   ł
	0xB2: 0x00F8, // slash o lowercase   ø
	0xB3: 0x0111, // slash d lowercase   đ
	0xB4: 0x00FE, // thorn lowercase     þ
	0xB5: 0x00E6, // ligature ae         æ
	0xB6: 0x0153, // ligature oe         œ
	0xB8: 0x0131, // dotless i           ı
	0xB9: 0x00A3, // pound               £
	0xBA: 0x00F0, // eth                 ð
	0xC3: 0x00A9, // copyright           ©
	0xC5: 0x00BF, // inverted question   ¿
	0xC6: 0x00A1, // inverted exclam     ¡
	0xCF: 0x00DF, // Ess Zed             ß
}

// anselIsBase — может ли байт служить базовым символом для диакритики:
// печатный ASCII 0x20–0x7E или ANSEL spacing-символ.
func anselIsBase(b byte) bool {
	if b >= 0x20 && b <= 0x7E {
		return true
	}
	_, ok := anselSpacing[b]
	return ok
}

// decodeANSEL декодирует байты строки из ANSEL в текст.
// Возвращает false, если строка не декодируется (неопределённый код 0x80–0xFF
// или висячая marca без базы) — вызывающая сторона сохраняет байты в Raw
// и выдаёт диагностику категории 2.
func decodeANSEL(line []byte) (string, bool) {
	var out []rune
	var marks []rune // накопленные marca (цепочки mark+mark допустимы)
	for _, b := range line {
		switch {
		case b < 0x80:
			// ASCII passthrough (0x00–0x7F идентичны ASCII, Q3.1 отчёта).
			if anselIsBase(b) {
				out = appendBase(out, b, marks)
				marks = nil
			} else if len(marks) > 0 {
				// Marca перед управляющим символом: базы нет — сбой декодирования.
				return "", false
			} else {
				// Управляющий символ без марок проходит декодирование как есть;
				// структурная проверка строки отклонит его позже (категория 1).
				out = append(out, rune(b))
			}
		case anselIsSpacing(b):
			out = appendBase(out, b, marks)
			marks = nil
		case isAnselMark(b):
			marks = append(marks, anselMarks[b])
		default:
			// Неопределённый код таблицы стандарта (включая 0xFF, F-2).
			return "", false
		}
	}
	if len(marks) > 0 {
		// Висячая marca в конце строки: сбой декодирования.
		return "", false
	}
	return string(out), true
}

func isAnselMark(b byte) bool {
	_, ok := anselMarks[b]
	return ok
}

func anselIsSpacing(b byte) bool {
	_, ok := anselSpacing[b]
	return ok
}

// appendBase добавляет базовый символ с накопленными диакритиками:
// предкомпонованная форма, если пара есть в таблице, иначе база + marcas.
// Байт базы преобразуется в Unicode-руну: печатный ASCII идентичен, ANSEL
// spacing-символы берутся из таблицы (appendBase вызывают оба места).
func appendBase(out []rune, base byte, marks []rune) []rune {
	b := anselBaseRune(base)
	if len(marks) == 1 {
		if pre, ok := anselPrecomposed[precomposedKey{base: b, mark: marks[0]}]; ok {
			return append(out, pre)
		}
	}
	out = append(out, b)
	return append(out, marks...)
}

// anselBaseRune преобразует байт базы в Unicode-руну: печатный ASCII
// идентичен, ANSEL spacing-символы — по таблице.
func anselBaseRune(b byte) rune {
	if r, ok := anselSpacing[b]; ok {
		return r
	}
	return rune(b)
}
