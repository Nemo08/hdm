package gedcom

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/Nemo08/hdm/internal/diagnostics"
)

// Тесты bootstrap-политики кодировок, декодеров и разбивки на строки
// (DEV-007 §8.5; спецификация gedcom-mapping §2.5, §7.3; DEV-008 review fix
// 001, 002: R1 — объявление только из ветки HEAD; R2 — сохранение ведущих
// пробелов; R3 — непрозрачный режим без побайтовой разрезки UTF-16; R4 —
// матрица конфликтов BOM и объявления).

// utf16LEBytes кодирует строку в байты UTF-16 little-endian.
func utf16LEBytes(s string) []byte {
	units := utf16.Encode([]rune(s))
	b := make([]byte, 0, len(units)*2)
	for _, u := range units {
		b = append(b, byte(u), byte(u>>8))
	}
	return b
}

// utf16BEBytes кодирует строку в байты UTF-16 big-endian.
func utf16BEBytes(s string) []byte {
	units := utf16.Encode([]rune(s))
	b := make([]byte, 0, len(units)*2)
	for _, u := range units {
		b = append(b, byte(u>>8), byte(u))
	}
	return b
}

// assertNoFFFD проверяет, что ни одно декодированное значение не содержит
// U+FFFD (политика: замена на U+FFFD без исходных байтов недопустима).
func assertNoFFFD(t *testing.T, lines []decodedLine) {
	t.Helper()
	for _, ln := range lines {
		if strings.ContainsRune(ln.value, utf8.RuneError) {
			t.Errorf("строка %d: декодированное значение содержит U+FFFD: %q", ln.number, ln.value)
		}
	}
}

func TestSelectDecoder(t *testing.T) {
	tests := []struct {
		name    string
		decl    string
		found   bool
		bom     bomKind
		want    decodeMode
		wantErr int
		msgHas  string
	}{
		{"CHAR не найдено", "", false, bomNone, modeOpaque, 1, "не найдено"},
		{"ANSEL", "ANSEL", true, bomNone, modeANSEL, 0, ""},
		{"UTF-8", "UTF-8", true, bomNone, modeUTF8, 0, ""},
		{"ASCII", "ASCII", true, bomNone, modeASCII, 0, ""},
		{"UNICODE без BOM", "UNICODE", true, bomNone, modeOpaque, 1, "без UTF-16 BOM"},
		{"UNICODE + LE BOM", "UNICODE", true, bomUTF16LE, modeUTF16, 0, ""},
		{"UNICODE + BE BOM", "UNICODE", true, bomUTF16BE, modeUTF16, 0, ""},
		{"ANSEL + UTF-16 BOM", "ANSEL", true, bomUTF16LE, modeANSEL, 1, "конфликтует"},
		{"UTF-8 + UTF-16 BOM", "UTF-8", true, bomUTF16BE, modeUTF8, 1, "конфликтует"},
		{"ASCII + UTF-16 BOM", "ASCII", true, bomUTF16LE, modeASCII, 1, "конфликтует"},
		{"UTF-8 + UTF-8 BOM", "UTF-8", true, bomUTF8, modeUTF8, 0, ""},
		{"ANSEL + UTF-8 BOM", "ANSEL", true, bomUTF8, modeANSEL, 1, "конфликтует"},
		{"ASCII + UTF-8 BOM", "ASCII", true, bomUTF8, modeASCII, 1, "конфликтует"},
		{"UNICODE + UTF-8 BOM", "UNICODE", true, bomUTF8, modeOpaque, 1, "конфликтует"},
		{"неизвестное значение", "LATIN1", true, bomNone, modeOpaque, 1, "неизвестное значение"},
		{"тег без значения", "", true, bomNone, modeOpaque, 1, "без значения"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mode, diags := selectDecoder(tt.decl, tt.found, tt.bom)
			if mode != tt.want {
				t.Errorf("режим = %v, ожидался %v", mode, tt.want)
			}
			if len(diags) != tt.wantErr {
				t.Fatalf("диагностик = %d, ожидалось %d: %v", len(diags), tt.wantErr, diags)
			}
			for _, d := range diags {
				if d.Level != diagnostics.LevelError {
					t.Errorf("уровень = %v, ожидался error", d.Level)
				}
				if d.Line != 0 {
					t.Errorf("диагностика уровня потока должна иметь Line=0, получено %d", d.Line)
				}
				if tt.msgHas != "" && !strings.Contains(d.Message, tt.msgHas) {
					t.Errorf("сообщение %q не содержит %q", d.Message, tt.msgHas)
				}
			}
		})
	}
}

// findCharCase — тестовый кейс для findCharDeclaration: входные данные,
// ожидаемое значение и признак найдено ли объявление.
type findCharCase struct {
	name  string
	data  []byte
	want  string
	found bool
}

// runFindCharCases прогоняет таблицу кейсов findCharDeclaration (общая для
// TestFindCharDeclaration и TestFindCharDeclarationLevel0Records).
func runFindCharCases(t *testing.T, tests []findCharCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value, found := findCharDeclaration(tt.data)
			if found != tt.found || value != tt.want {
				t.Errorf("findCharDeclaration = (%q, %v), ожидалось (%q, %v)", value, found, tt.want, tt.found)
			}
		})
	}
}

// TestFindCharDeclaration — поиск объявления HEAD.CHAR (review fixes 002 R1,
// 003): HEAD должен быть первой записью передачи; запись уровня 0
// распознаётся по структурной форме gedcom_line (подробнее —
// TestFindCharDeclarationLevel0Records); объявление принимается только из
// непосредственной ветки HEAD (уровень 1, точный токен CHAR, обязательный
// разделитель-пробел, граница тега); в последующих записях объявление не
// ищется.
func TestFindCharDeclaration(t *testing.T) {
	tests := []findCharCase{
		// Базовое распознавание ветки HEAD.
		{"ASCII стандартный", []byte("0 HEAD\r\n1 CHAR ANSEL\r\n0 TRLR\r\n"), "ANSEL", true},
		{"регистронезависимо", []byte("0 head\r\n1 char aNsEl\r\n"), "ANSEL", true},
		{"ведущие пробелы", []byte("0 HEAD\r\n  1 CHAR UTF-8\r\n"), "UTF-8", true},
		{"значение в конце потока без терминатора", []byte("0 HEAD\r\n1 CHAR ANSEL"), "ANSEL", true},
		{"первое совпадение побеждает", []byte("0 HEAD\r\n1 CHAR ANSEL\r\n1 CHAR UTF-8\r\n"), "ANSEL", true},
		{"токен — первое слово", []byte("0 HEAD\r\n1 CHAR ANSEL extra\r\n"), "ANSEL", true},
		{"тег без значения", []byte("0 HEAD\r\n1 CHAR\r\n0 TRLR\r\n"), "", true},
		{"пробел после тега HEAD", []byte("0 HEAD \r\n1 CHAR UTF-8\r\n"), "UTF-8", true},
		{"значение после тега HEAD", []byte("0 HEAD junk\r\n1 CHAR UTF-8\r\n"), "UTF-8", true},
		// R1: объявление только из непосредственной ветки HEAD.
		{"HEAD нет", []byte("1 CHAR UTF-8\r\n0 TRLR\r\n"), "", false},
		{"CHAR до HEAD не рассматривается", []byte("1 CHAR UTF-8\r\n0 HEAD\r\n1 NAME John\r\n"), "", false},
		{"CHAR в последующей записи после блока HEAD", []byte("0 HEAD\r\n1 NAME John\r\n0 @I1@ INDI\r\n1 CHAR UTF-8\r\n"), "", false},
		{"уровень 2 в HEAD — не объявление", []byte("0 HEAD\r\n2 CHAR UTF-8\r\n0 TRLR\r\n"), "", false},
		{"CHAR внутри NOTE-продолжения", []byte("0 HEAD\r\n1 NOTE text\r\n2 CONT 1 CHAR UTF-8\r\n"), "", false},
		// Review fix 003: HEAD — только первая запись передачи; другая запись
		// уровня 0 до «0 HEAD» отвергает объявление, HEAD в последующих
		// записях не ищется.
		{"CHAR внутри записи INDI: INDI до HEAD отвергает поздний HEAD", []byte("0 @I1@ INDI\r\n1 CHAR UTF-8\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "", false},
		{"0 INDI до 0 HEAD — CHAR не распознаётся", []byte("0 INDI\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "", false},
		{"0 NOTE до 0 HEAD — CHAR не распознаётся", []byte("0 NOTE text\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "", false},
		{"HEAD не ищется после другой записи уровня 0", []byte("0 TRLR\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "", false},
		{"UTF-16 LE: INDI до HEAD отвергает поздний HEAD", utf16LEBytes("0 INDI\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "", false},
		// Review fix 003: строка, не являющаяся записью уровня 0 (пустая,
		// дефектная), — не «другая запись»: HEAD остаётся первой записью
		// передачи (спецификация §2.6: строка вне записи до HEAD — warning).
		{"пустая строка до HEAD", []byte("\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "ANSEL", true},
		{"дефектная строка до HEAD", []byte("garbage\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "ANSEL", true},
		// R1: точный токен, разделитель и граница тега.
		{"CHARX — граница тега", []byte("0 HEAD\r\n1 CHARX UTF-8\r\n"), "", false},
		{"CHARUTF-8 — нет разделителя", []byte("0 HEAD\r\n1 CHARUTF-8\r\n"), "", false},
		{"HEADX — не HEAD", []byte("0 HEADX\r\n1 CHAR UTF-8\r\n"), "", false},
		{"двухзначный уровень — не объявление", []byte("0 HEAD\r\n12 CHAR ASCII\r\n"), "", false},
		{"табуляция вместо разделителя", []byte("0 HEAD\r\n1\tCHAR ASCII\r\n"), "", false},
		{"три цифры уровня — не объявление", []byte("100 CHAR ANSEL\r\n"), "", false},
		{"CHAR без уровня", []byte("0 HEAD\r\n CHAR ANSEL\r\n"), "", false},
		{"CHAR не в начале строки", []byte("0 HEAD\r\n1 NOTE see CHAR ANSEL\r\n"), "", false},
		{"пустой поток", []byte(""), "", false},
		// Байтовые формы UTF-16 и BOM.
		{"UTF-16 LE без BOM", utf16LEBytes("0 HEAD\r\n1 CHAR ANSEL\r\n0 TRLR\r\n"), "ANSEL", true},
		{"UTF-16 LE с BOM", append([]byte{0xFF, 0xFE}, utf16LEBytes("0 HEAD\r\n1 CHAR UNICODE\r\n")...), "UNICODE", true},
		{"UTF-16 BE без BOM", utf16BEBytes("0 HEAD\r\n1 CHAR ANSEL\r\n"), "ANSEL", true},
		{"UTF-16 BE с BOM", append([]byte{0xFE, 0xFF}, utf16BEBytes("0 HEAD\r\n1 CHAR ANSEL\r\n")...), "ANSEL", true},
		{"UTF-8 BOM перед первой строкой", append([]byte{0xEF, 0xBB, 0xBF}, []byte("0 HEAD\r\n1 CHAR UTF-8\r\n")...), "UTF-8", true},
	}
	runFindCharCases(t, tests)
}

// TestFindCharDeclarationLevel0Records — review fix 004: запись уровня 0
// распознаётся по структурной форме gedcom_line (0 + delim + [xref_ID + delim]
// + tag). Уровень начинается в начале физической строки (ведущие пробелы/табы
// записью уровня 0 не считаются); XREF должен быть завершён и отделяться
// разделителем от тега; после XREF требуется тег с допустимым первым символом.
// Повреждённые строки (незавершённый XREF, XREF без тега) записями уровня 0 не
// признаются — HEAD остаётся первой записью передачи; корректная запись уровня
// 0 (с XREF и без) перед «0 HEAD» отвергает поздний HEAD. Сценарии
// повторены для байтовых форм UTF-16 LE/BE с учётом NUL-байтов.
func TestFindCharDeclarationLevel0Records(t *testing.T) {
	tests := []findCharCase{
		{"0 @BROKEN до 0 HEAD — незавершённый XREF, HEAD распознаётся", []byte("0 @BROKEN\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "ANSEL", true},
		{"0 @X@ до 0 HEAD — XREF без тега, HEAD распознаётся", []byte("0 @X@\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "ANSEL", true},
		{"0 @I1@ INDI до 0 HEAD — корректная запись, поздний HEAD отвергается", []byte("0 @I1@ INDI\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "", false},
		{"0 INDI до 0 HEAD — корректная запись без XREF, поздний HEAD отвергается", []byte("0 INDI\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "", false},
		{"ведущий пробел перед 0 INDI — не запись, HEAD распознаётся", []byte(" 0 INDI\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "ANSEL", true},
		{"ведущая табуляция перед 0 INDI — не запись, HEAD распознаётся", []byte("\t0 INDI\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "ANSEL", true},
		{"UTF-16 LE: 0 @I1@ INDI до 0 HEAD — поздний HEAD отвергается", utf16LEBytes("0 @I1@ INDI\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "", false},
		{"UTF-16 LE: 0 INDI до 0 HEAD — поздний HEAD отвергается", utf16LEBytes("0 INDI\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "", false},
		{"UTF-16 LE: 0 @BROKEN до 0 HEAD — HEAD распознаётся", utf16LEBytes("0 @BROKEN\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "ANSEL", true},
		{"UTF-16 LE: ведущий пробел перед 0 INDI — HEAD распознаётся", utf16LEBytes(" 0 INDI\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "ANSEL", true},
		{"UTF-16 BE: 0 INDI до 0 HEAD — поздний HEAD отвергается", utf16BEBytes("0 INDI\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "", false},
		{"UTF-16 BE: 0 @I1@ INDI до 0 HEAD — поздний HEAD отвергается", utf16BEBytes("0 @I1@ INDI\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "", false},
		{"UTF-16 BE: 0 @BROKEN до 0 HEAD — HEAD распознаётся", utf16BEBytes("0 @BROKEN\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "ANSEL", true},
		{"UTF-16 BE: ведущий пробел перед 0 INDI — HEAD распознаётся", utf16BEBytes(" 0 INDI\r\n0 HEAD\r\n1 CHAR ANSEL\r\n"), "ANSEL", true},
	}
	runFindCharCases(t, tests)
}

func TestBOMPolicy(t *testing.T) {
	t.Run("UNICODE + FF FE: BOM поглощён, поток декодирован", func(t *testing.T) {
		body := "0 HEAD\r\n1 CHAR UNICODE\r\n1 NAME тест\r\n0 TRLR\r\n"
		data := append([]byte{0xFF, 0xFE}, utf16LEBytes(body)...)
		lines, diags := decodeTransmission(data)
		if len(diags) != 0 {
			t.Fatalf("диагностик = %d, ожидалось 0: %v", len(diags), diags)
		}
		if len(lines) != 4 {
			t.Fatalf("строк = %d, ожидалось 4", len(lines))
		}
		if lines[2].value != "1 NAME тест" {
			t.Errorf("строка 3 = %q, ожидалось %q", lines[2].value, "1 NAME тест")
		}
		for _, ln := range lines {
			if ln.raw != nil {
				t.Errorf("строка %d: raw должен быть nil для декодированной строки", ln.number)
			}
		}
	})

	t.Run("UNICODE + FE FF: порядок байтов из BOM", func(t *testing.T) {
		body := "0 HEAD\r\n1 CHAR UNICODE\r\n1 NAME тест\r\n0 TRLR\r\n"
		data := append([]byte{0xFE, 0xFF}, utf16BEBytes(body)...)
		lines, diags := decodeTransmission(data)
		if len(diags) != 0 {
			t.Fatalf("диагностик = %d, ожидалось 0: %v", len(diags), diags)
		}
		if lines[2].value != "1 NAME тест" {
			t.Errorf("строка 3 = %q, ожидалось %q", lines[2].value, "1 NAME тест")
		}
	})

	t.Run("UNICODE без BOM: непрозрачно, порядок байтов не угадывается", func(t *testing.T) {
		body := []byte("0 HEAD\r\n1 CHAR UNICODE\r\n1 NAME тест\r\n0 TRLR\r\n")
		lines, diags := decodeTransmission(body)
		if len(diags) != 1 || diags[0].Category != diagnostics.CategoryEncoding || diags[0].Line != 0 {
			t.Fatalf("диагностика = %v, ожидалась одна error категории 2 с Line=0", diags)
		}
		// R3: без надёжно известной кодировки границы строк не угадываются —
		// весь поток сохраняется одним непрозрачным блоком без потерь.
		if len(lines) != 1 {
			t.Fatalf("строк = %d, ожидался 1 блок всего потока", len(lines))
		}
		if lines[0].number != wholeStreamNumber {
			t.Errorf("номер блока = %d, ожидался %d", lines[0].number, wholeStreamNumber)
		}
		if lines[0].value != "" || string(lines[0].raw) != string(body) {
			t.Errorf("блок = (raw=%q, value=%q), ожидалось весь поток без потерь", lines[0].raw, lines[0].value)
		}
		assertNoFFFD(t, lines)
	})

	t.Run("UTF-8 + EF BB BF: BOM поглощён", func(t *testing.T) {
		body := []byte("0 HEAD\r\n1 CHAR UTF-8\r\n1 NAME Привет\r\n0 TRLR\r\n")
		data := append([]byte{0xEF, 0xBB, 0xBF}, body...)
		lines, diags := decodeTransmission(data)
		if len(diags) != 0 {
			t.Fatalf("диагностик = %d, ожидалось 0: %v", len(diags), diags)
		}
		if lines[0].value != "0 HEAD" {
			t.Errorf("строка 1 = %q (BOM не поглощён?)", lines[0].value)
		}
		if lines[2].value != "1 NAME Привет" {
			t.Errorf("строка 3 = %q", lines[2].value)
		}
	})

	t.Run("ANSEL + UTF-16 BOM: объявление не переопределено, BOM в данных", func(t *testing.T) {
		body := utf16LEBytes("0 HEAD\r\n1 CHAR ANSEL\r\n1 NAME John\r\n")
		data := append([]byte{0xFF, 0xFE}, body...)
		lines, diags := decodeTransmission(data)
		// Диагностика конфликта уровня потока + сбой первой строки (байты BOM).
		if len(diags) < 2 {
			t.Fatalf("диагностик = %d, ожидалось >= 2: %v", len(diags), diags)
		}
		if diags[0].Line != 0 || !strings.Contains(diags[0].Message, "конфликтует") {
			t.Errorf("первая диагностика = %v, ожидалась потоковая о конфликте", diags[0])
		}
		if lines[0].raw == nil || lines[0].raw[0] != 0xFF || lines[0].raw[1] != 0xFE {
			t.Errorf("строка 1 должна сохранить байты BOM в raw, получено raw=%v", lines[0].raw)
		}
		if !hasLineDiag(diags, 1) {
			t.Errorf("ожидалась построчная диагностика строки 1: %v", diags)
		}
	})

	t.Run("UTF-8 объявлен + UTF-16 BOM: объявление не переопределено", func(t *testing.T) {
		body := utf16LEBytes("0 HEAD\r\n1 CHAR UTF-8\r\n1 NAME John\r\n")
		data := append([]byte{0xFF, 0xFE}, body...)
		lines, diags := decodeTransmission(data)
		if len(diags) < 2 || diags[0].Line != 0 {
			t.Fatalf("диагностика конфликта отсутствует: %v", diags)
		}
		if lines[0].raw == nil {
			t.Error("первая строка должна провалить декодирование (raw != nil)")
		}
	})

	t.Run("ASCII объявлен + UTF-16 BOM: объявление не переопределено", func(t *testing.T) {
		body := utf16LEBytes("0 HEAD\r\n1 CHAR ASCII\r\n1 NAME John\r\n")
		data := append([]byte{0xFF, 0xFE}, body...)
		lines, diags := decodeTransmission(data)
		if len(diags) < 2 || diags[0].Line != 0 {
			t.Fatalf("диагностика конфликта отсутствует: %v", diags)
		}
		if lines[0].raw == nil {
			t.Error("первая строка должна провалить декодирование (raw != nil)")
		}
	})
}

// checkUTF8BOMConflict проверяет сценарий R4: UTF-8 BOM при явном объявлении
// ANSEL/ASCII — объявление не переопределяется, байты BOM не поглощаются и
// остаются в данных: потоковая диагностика о конфликте плюс сбой декодирования
// первой строки (байты BOM уходят в Raw).
func checkUTF8BOMConflict(t *testing.T, charDecl string) {
	t.Helper()
	body := []byte("0 HEAD\r\n1 CHAR " + charDecl + "\r\n1 NAME John\r\n")
	data := append([]byte{0xEF, 0xBB, 0xBF}, body...)
	lines, diags := decodeTransmission(data)
	if len(diags) < 2 || diags[0].Line != 0 || !strings.Contains(diags[0].Message, "конфликтует") {
		t.Fatalf("диагностика = %v, ожидалась потоковая о конфликте плюс построчная", diags)
	}
	if lines[0].raw == nil || lines[0].raw[0] != 0xEF {
		t.Errorf("строка 1 должна сохранить байты BOM в raw, получено raw=%v", lines[0].raw)
	}
	if !hasLineDiag(diags, 1) {
		t.Errorf("ожидалась построчная диагностика строки 1: %v", diags)
	}
}

// TestBOMDeclarationConflict — матрица несовпадений BOM и объявления HEAD.CHAR
// (review fix 002 R4): объявление не переопределяется BOM-ом, байты BOM не
// поглощаются и остаются в данных потока.
func TestBOMDeclarationConflict(t *testing.T) {
	t.Run("UTF-8 BOM при объявлении ANSEL: конфликт, BOM в данных, первая строка проваливается", func(t *testing.T) {
		checkUTF8BOMConflict(t, "ANSEL")
	})

	t.Run("ASCII + UTF-8 BOM: конфликт, BOM в данных, первая строка проваливается", func(t *testing.T) {
		checkUTF8BOMConflict(t, "ASCII")
	})

	t.Run("UNICODE + UTF-8 BOM: непрозрачно, поток без потерь", func(t *testing.T) {
		// Порядок байтов UTF-16 по UTF-8 BOM не определяется: объявление не
		// переопределяется, поток сохраняется одним непрозрачным блоком.
		body := utf16LEBytes("0 HEAD\r\n1 CHAR UNICODE\r\n1 NAME John\r\n")
		data := append([]byte{0xEF, 0xBB, 0xBF}, body...)
		lines, diags := decodeTransmission(data)
		if len(diags) != 1 || diags[0].Line != 0 || !strings.Contains(diags[0].Message, "конфликтует") {
			t.Fatalf("диагностика = %v, ожидалась одна потоковая о конфликте", diags)
		}
		if len(lines) != 1 || lines[0].number != wholeStreamNumber {
			t.Fatalf("строк = %d, ожидался 1 блок всего потока", len(lines))
		}
		if string(lines[0].raw) != string(data) {
			t.Errorf("блок должен сохранять весь поток без потерь, включая BOM")
		}
		assertNoFFFD(t, lines)
	})
}

// hasLineDiag проверяет наличие построчной диагностики с указанным номером.
func hasLineDiag(diags []diagnostics.Item, line int) bool {
	for _, d := range diags {
		if d.Line == line && d.Category == diagnostics.CategoryEncoding {
			return true
		}
	}
	return false
}

func TestDecodeASCII(t *testing.T) {
	t.Run("успешный путь", func(t *testing.T) {
		data := []byte("0 HEAD\r\n1 CHAR ASCII\r\n1 NAME John Doe\r\n0 TRLR\r\n")
		lines, diags := decodeTransmission(data)
		if len(diags) != 0 {
			t.Fatalf("диагностик = %d: %v", len(diags), diags)
		}
		want := []string{"0 HEAD", "1 CHAR ASCII", "1 NAME John Doe", "0 TRLR"}
		for i, w := range want {
			if lines[i].value != w || lines[i].raw != nil {
				t.Errorf("строка %d = (%q, raw=%v), ожидалось %q", lines[i].number, lines[i].value, lines[i].raw, w)
			}
		}
	})

	t.Run("байт > 0x7F: сбой строки, raw сохранён", func(t *testing.T) {
		data := []byte("0 HEAD\r\n1 CHAR ASCII\r\n1 NAME Caf\xC3\xA9\r\n")
		lines, diags := decodeTransmission(data)
		if len(diags) != 1 || diags[0].Line != 3 || diags[0].Category != diagnostics.CategoryEncoding {
			t.Fatalf("диагностика = %v, ожидалась одна категории 2 для строки 3", diags)
		}
		if lines[2].raw == nil || string(lines[2].raw) != "1 NAME Caf\xC3\xA9" {
			t.Errorf("raw строки 3 = %q, ожидалось исходное", lines[2].raw)
		}
		if lines[2].value != "" {
			t.Errorf("value непрошедшей строки должен быть пуст, получено %q", lines[2].value)
		}
		if lines[0].raw != nil || lines[1].raw != nil {
			t.Error("декодированные строки не должны дублировать байты в raw")
		}
	})
}

func TestDecodeUTF8(t *testing.T) {
	t.Run("успешный путь с кириллицей", func(t *testing.T) {
		data := []byte("0 HEAD\r\n1 CHAR UTF-8\r\n1 NAME Привет / Тест\r\n0 TRLR\r\n")
		lines, diags := decodeTransmission(data)
		if len(diags) != 0 {
			t.Fatalf("диагностик = %d: %v", len(diags), diags)
		}
		if lines[2].value != "1 NAME Привет / Тест" {
			t.Errorf("строка 3 = %q", lines[2].value)
		}
	})

	for _, tt := range []struct {
		name string
		line []byte
	}{
		{"байт 0xFF", []byte("1 NAME \xFF")},
		{"обрезанная последовательность", []byte("1 NAME \xC3")},
		{"overlong-последовательность", []byte("1 NAME \xC0\x80")},
		{"суррогат, закодированный в UTF-8", []byte("1 NAME \xED\xA0\x80")},
		{"валидная и невалидная части строки", []byte("1 NAME OK\xFFbad")},
	} {
		t.Run("сбой: "+tt.name, func(t *testing.T) {
			data := append([]byte("0 HEAD\r\n1 CHAR UTF-8\r\n"), tt.line...)
			data = append(data, '\r', '\n')
			lines, diags := decodeTransmission(data)
			if len(diags) != 1 || diags[0].Line != 3 {
				t.Fatalf("диагностика = %v, ожидалась одна для строки 3", diags)
			}
			if lines[2].raw == nil || string(lines[2].raw) != string(tt.line) {
				t.Errorf("raw строки 3 = %q, ожидалось %q", lines[2].raw, tt.line)
			}
			if lines[2].value != "" {
				t.Errorf("value должен быть пуст при сбое")
			}
		})
	}
}

func TestDecodeANSEL(t *testing.T) {
	tests := []struct {
		name string
		in   []byte
		want string
		ok   bool
	}{
		{"ASCII passthrough", []byte("John Doe 123"), "John Doe 123", true},
		{"предкомпонованная å (EA + a)", []byte{0xEA, 'a'}, "\u00E5", true},
		{"предкомпонованная Á (E2 + A)", []byte{0xE2, 'A'}, "\u00C1", true},
		{"предкомпонованная é (E2 + e)", []byte{0xE2, 'e'}, "\u00E9", true},
		{"предкомпонованная ç (F0 + c)", []byte{0xF0, 'c'}, "\u00E7", true},
		{"предкомпонованная ñ (E4 + n)", []byte{0xE4, 'n'}, "\u00F1", true},
		{"предкомпонованная ô (E3 + o)", []byte{0xE3, 'o'}, "\u00F4", true},
		{"предкомпонованная ÿ (E8 + y)", []byte{0xE8, 'y'}, "\u00FF", true},
		{"предкомпонованная Ç (F0 + C)", []byte{0xF0, 'C'}, "\u00C7", true},
		{"spacing Ł", []byte{0xA1}, "\u0141", true},
		{"spacing ß", []byte{0xCF}, "\u00DF", true},
		{"spacing ا", []byte{0xAE}, "\u0627", true},
		{"spacing þ", []byte{0xB4}, "\u00FE", true},
		{"spacing-база с marca без предкомпонованной формы", []byte{0xE2, 0xA1}, "\u0141\u0301", true},
		{"пара вне таблицы: a + low line", []byte{0xF6, 'a'}, "a\u0332", true},
		{"ED и FE дают одну марку U+0313", []byte{0xED, 'a'}, "a\u0313", true},
		{"FE как база марки", []byte{0xFE, 'a'}, "a\u0313", true},
		{"две marca до базы", []byte{0xE1, 0xE2, 'a'}, "a\u0300\u0301", true},
		{"пробел как база", []byte{0xE2, ' '}, " \u0301", true},
		{"управляющий символ проходит", []byte{0x07}, "\x07", true},
		{"висячая marca в конце", []byte("ab\xE2"), "", false},
		{"marca перед управляющим", []byte{0xE2, 0x07}, "", false},
		{"marca перед неопределённым кодом", []byte{0xE2, 0x80}, "", false},
		{"неопределённый код 0x80", []byte{0x80}, "", false},
		{"неопределённый код 0xFF", []byte{0xFF}, "", false},
		{"неопределённый код 0xA7", []byte{0xA7}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := decodeANSEL(tt.in)
			if ok != tt.ok || got != tt.want {
				t.Errorf("decodeANSEL(%X) = (%q, %v), ожидалось (%q, %v)", tt.in, got, ok, tt.want, tt.ok)
			}
		})
	}
}

// TestAnselTables верифицирует таблицы ANSEL структурно и спот-проверками.
// Полная нормативная проверка NFD/NFC каждой из 257 пар выполнена при
// генерации таблицы (Python 3.13, Unicode 15.1.0, ошибок: 0 — см. заголовок
// ansel_precomposed.go); стандартная библиотека Go не содержит нормализации,
// поэтому тест guards структуру, множество неопределённых кодов и
// интеграцию декодера с таблицей.
func TestAnselTables(t *testing.T) {
	t.Run("марки: 16 кодов, ED==FE==U+0313, F6==U+0332", func(t *testing.T) {
		if len(anselMarks) != 16 {
			t.Errorf("марок = %d, ожидалось 16", len(anselMarks))
		}
		if anselMarks[0xED] != 0x0313 || anselMarks[0xFE] != 0x0313 {
			t.Errorf("ED/FE должны давать U+0313, получено %U/%U", anselMarks[0xED], anselMarks[0xFE])
		}
		if anselMarks[0xF6] != 0x0332 {
			t.Errorf("F6 должен давать U+0332, получено %U", anselMarks[0xF6])
		}
		for code, r := range anselMarks {
			if !unicode.Is(unicode.Mn, r) {
				t.Errorf("марка 0x%02X -> %U не является combining-знаком (Mn)", code, r)
			}
		}
	})

	t.Run("spacing: 25 кодов, не пересекаются с марками", func(t *testing.T) {
		if len(anselSpacing) != 25 {
			t.Errorf("spacing-символов = %d, ожидалось 25", len(anselSpacing))
		}
		for code, r := range anselSpacing {
			if isAnselMark(code) {
				t.Errorf("код 0x%02X одновременно spacing и marca", code)
			}
			if !anselIsBase(code) {
				t.Errorf("spacing-код 0x%02X не проходит как база", code)
			}
			if !utf8.ValidRune(r) {
				t.Errorf("spacing 0x%02X -> невалидная руна %U", code, r)
			}
		}
		if anselSpacing[0xA1] != 0x0141 || anselSpacing[0xCF] != 0x00DF || anselSpacing[0xAE] != 0x0627 {
			t.Errorf("спот-значения spacing неверны")
		}
	})

	t.Run("предкомпонованная таблица: 257 пар, ключи в допустимых множествах", func(t *testing.T) {
		if len(anselPrecomposed) != 257 {
			t.Errorf("пар = %d, ожидалось 257", len(anselPrecomposed))
		}
		markSet := map[rune]bool{}
		for _, r := range anselMarks {
			markSet[r] = true
		}
		// База пары — руна: печатный ASCII (идентичен байту ANSEL) или значение
		// spacing-символа (ANSEL-байт -> руна через anselBaseRune).
		spacingRunes := map[rune]bool{}
		for _, r := range anselSpacing {
			spacingRunes[r] = true
		}
		for key, pre := range anselPrecomposed {
			printableASCII := key.base >= 0x20 && key.base <= 0x7E
			if !printableASCII && !spacingRunes[key.base] {
				t.Errorf("база %U вне допустимого множества (печатный ASCII или spacing-руна)", key.base)
			}
			if !markSet[key.mark] {
				t.Errorf("марка %U пары %U+%U не из таблицы ANSEL-марок", key.mark, key.base, key.mark)
			}
			if !utf8.ValidRune(pre) || unicode.Is(unicode.Mn, pre) {
				t.Errorf("значение пары %U+%U -> %U не является одиночной не-маркой", key.base, key.mark, pre)
			}
		}
	})

	t.Run("интеграция: декодер возвращает предкомпонованные формы", func(t *testing.T) {
		spots := []struct {
			in   []byte
			want rune
		}{
			{[]byte{0xEA, 'a'}, 0x00E5},
			{[]byte{0xE2, 'A'}, 0x00C1},
			{[]byte{0xE2, 'e'}, 0x00E9},
			{[]byte{0xF0, 'c'}, 0x00E7},
			{[]byte{0xE4, 'n'}, 0x00F1},
			{[]byte{0xE3, 'o'}, 0x00F4},
			{[]byte{0xE8, 'y'}, 0x00FF},
			{[]byte{0xF0, 'C'}, 0x00C7},
			// spacing-база: ANSEL-байт -> руна -> предкомпонованная пара.
			{[]byte{0xE2, 0xA2}, 0x01FE}, // Ø + acute -> Ǿ
			{[]byte{0xE2, 0xB5}, 0x01FD}, // æ + acute -> ǽ
			{[]byte{0xE5, 0xB5}, 0x01E3}, // æ + macron -> ǣ
			{[]byte{0xE2, 0xB2}, 0x01FF}, // ø + acute -> ǿ
		}
		for _, s := range spots {
			got, ok := decodeANSEL(s.in)
			if !ok || got != string(s.want) {
				t.Errorf("decodeANSEL(%X) = (%q, %v), ожидалась руна %U", s.in, got, ok, s.want)
			}
		}
	})

	t.Run("неопределённые коды: 87, включают 0x80 и 0xFF", func(t *testing.T) {
		count := 0
		for code := 0x80; code <= 0xFF; code++ {
			if isAnselMark(byte(code)) || anselIsSpacing(byte(code)) {
				continue
			}
			count++
			if _, ok := decodeANSEL([]byte{byte(code)}); ok {
				t.Errorf("код 0x%02X неопределён, но декодируется", code)
			}
		}
		if count != 87 {
			t.Errorf("неопределённых кодов = %d, ожидалось 87", count)
		}
	})
}

func TestSplitLines(t *testing.T) {
	tests := []struct {
		name string
		in   []byte
		want []rawLine
	}{
		{"CRLF", []byte("a\r\nb"), []rawLine{{1, []byte("a")}, {2, []byte("b")}}},
		{"только CR", []byte("a\rb"), []rawLine{{1, []byte("a")}, {2, []byte("b")}}},
		{"только LF", []byte("a\nb"), []rawLine{{1, []byte("a")}, {2, []byte("b")}}},
		{"CR CR LF: два терминатора", []byte("a\r\r\nb"), []rawLine{{1, []byte("a")}, {2, []byte("")}, {3, []byte("b")}}},
		{"LF CR: один терминатор", []byte("a\n\rb"), []rawLine{{1, []byte("a")}, {2, []byte("b")}}},
		{"пустая строка сохраняет номер", []byte("a\r\n\r\nb"), []rawLine{{1, []byte("a")}, {2, []byte("")}, {3, []byte("b")}}},
		{"терминатор в конце", []byte("a\r\n"), []rawLine{{1, []byte("a")}}},
		{"пустой поток", []byte(""), nil},
		{"одна пустая строка", []byte("\r\n"), []rawLine{{1, []byte("")}}},
		{"строка без терминатора", []byte("TRLR"), []rawLine{{1, []byte("TRLR")}}},
		{"ведущие пробелы сохраняются в raw", []byte("  indented\r\nx"), []rawLine{{1, []byte("  indented")}, {2, []byte("x")}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := splitLines(tt.in)
			if len(got) != len(tt.want) {
				t.Fatalf("строк = %d, ожидалось %d: %+v", len(got), len(tt.want), got)
			}
			for i := range got {
				if got[i].number != tt.want[i].number || string(got[i].bytes) != string(tt.want[i].bytes) {
					t.Errorf("строка %d = (%d, %q), ожидалось (%d, %q)",
						i, got[i].number, got[i].bytes, tt.want[i].number, tt.want[i].bytes)
				}
			}
		})
	}
}

func TestSplitLinesUTF16(t *testing.T) {
	t.Run("LE: разбивка в пространстве кодовых единиц", func(t *testing.T) {
		data := utf16LEBytes("0 HEAD\r\n1 X\r\n")
		got := splitLinesUTF16(data, true)
		if len(got) != 2 {
			t.Fatalf("строк = %d, ожидалось 2", len(got))
		}
		if string(got[0].bytes) != string(utf16LEBytes("0 HEAD")) {
			t.Errorf("строка 1 = %X", got[0].bytes)
		}
		if string(got[1].bytes) != string(utf16LEBytes("1 X")) {
			t.Errorf("строка 2 = %X", got[1].bytes)
		}
	})

	t.Run("BE: разбивка в пространстве кодовых единиц", func(t *testing.T) {
		data := utf16BEBytes("0 HEAD\r\n1 X\r\n")
		got := splitLinesUTF16(data, false)
		if len(got) != 2 {
			t.Fatalf("строк = %d, ожидалось 2", len(got))
		}
		if string(got[0].bytes) != string(utf16BEBytes("0 HEAD")) {
			t.Errorf("строка 1 = %X", got[0].bytes)
		}
	})

	t.Run("незавершённая кодовая единица добавляется к последней строке", func(t *testing.T) {
		data := append(utf16LEBytes("A\r\n"), 0x43)
		got := splitLinesUTF16(data, true)
		if len(got) != 2 {
			t.Fatalf("строк = %d, ожидалось 2", len(got))
		}
		if string(got[0].bytes) != string(utf16LEBytes("A")) {
			t.Errorf("строка 1 = %X", got[0].bytes)
		}
		if len(got[1].bytes) != 1 || got[1].bytes[0] != 0x43 {
			t.Errorf("строка 2 = %X, ожидался одиночный байт", got[1].bytes)
		}
	})

	t.Run("нечётная длина без терминаторов", func(t *testing.T) {
		data := append(utf16LEBytes("AB"), 0x43)
		got := splitLinesUTF16(data, true)
		if len(got) != 1 || len(got[0].bytes) != 5 {
			t.Fatalf("ожидалась одна строка из 5 байт, получено %+v", got)
		}
	})

	t.Run("пустой поток", func(t *testing.T) {
		if got := splitLinesUTF16(nil, true); len(got) != 0 {
			t.Fatalf("ожидалось 0 строк, получено %d", len(got))
		}
	})
}

func TestDecodeUTF16(t *testing.T) {
	t.Run("LE и BE успешный путь", func(t *testing.T) {
		if v, ok := decodeUTF16(utf16LEBytes("John"), true); !ok || v != "John" {
			t.Errorf("LE = (%q, %v)", v, ok)
		}
		if v, ok := decodeUTF16(utf16BEBytes("John"), false); !ok || v != "John" {
			t.Errorf("BE = (%q, %v)", v, ok)
		}
	})

	t.Run("пары суррогатов", func(t *testing.T) {
		// U+1F600 = D83D DE00.
		le := []byte{0x3D, 0xD8, 0x00, 0xDE}
		if v, ok := decodeUTF16(le, true); !ok || v != "\U0001F600" {
			t.Errorf("пара суррогатов = (%q, %v)", v, ok)
		}
		be := []byte{0xD8, 0x3D, 0xDE, 0x00}
		if v, ok := decodeUTF16(be, false); !ok || v != "\U0001F600" {
			t.Errorf("пара суррогатов BE = (%q, %v)", v, ok)
		}
	})

	for _, tt := range []struct {
		name string
		in   []byte
		le   bool
	}{
		{"одиночный старший суррогат", []byte{0x00, 0xD8}, true},
		{"одиночный младший суррогат", []byte{0x00, 0xDC}, true},
		{"старший суррогат без младшего", []byte{0x00, 0xD8, 0x41, 0x00}, true},
		{"нечётная длина", []byte{0x41}, true},
	} {
		t.Run("сбой: "+tt.name, func(t *testing.T) {
			if v, ok := decodeUTF16(tt.in, tt.le); ok {
				t.Errorf("ожидался сбой декодирования, получено (%q, true)", v)
			}
		})
	}

	t.Run("ведущие пробел/таб сохраняются (R2)", func(t *testing.T) {
		// Декодер сохраняет все декодируемые символы строки; разделитель и
		// обработка значения — зона парсера (спецификация §2.4.1).
		for _, tt := range []struct{ in, want string }{
			{" John", " John"},
			{"\tJohn", "\tJohn"},
		} {
			if v, ok := decodeUTF16(utf16LEBytes(tt.in), true); !ok || v != tt.want {
				t.Errorf("%q = (%q, %v), ожидалось сохранение", tt.in, v, ok)
			}
		}
	})

	t.Run("пустая строка", func(t *testing.T) {
		if v, ok := decodeUTF16(nil, true); !ok || v != "" {
			t.Errorf("пустая строка = (%q, %v)", v, ok)
		}
	})
}

// TestOpaqueMode — непрозрачный режим (review fix 002 R3): без надёжно
// известной кодировки поток сохраняется одним блоком целиком (number =
// wholeStreamNumber), без ложной структуры строк и побайтовой разрезки.
func TestOpaqueMode(t *testing.T) {
	t.Run("CHAR отсутствует: потоковая диагностика, блок всего потока", func(t *testing.T) {
		data := []byte("0 HEAD\r\n1 NAME John\r\n0 TRLR\r\n")
		lines, diags := decodeTransmission(data)
		if len(diags) != 1 || diags[0].Category != diagnostics.CategoryEncoding ||
			diags[0].Level != diagnostics.LevelError || diags[0].Line != 0 {
			t.Fatalf("диагностика = %v, ожидалась одна error категории 2 с Line=0", diags)
		}
		if len(lines) != 1 {
			t.Fatalf("строк = %d, ожидался 1 блок всего потока", len(lines))
		}
		if lines[0].number != wholeStreamNumber {
			t.Errorf("номер блока = %d, ожидался %d", lines[0].number, wholeStreamNumber)
		}
		if lines[0].value != "" || string(lines[0].raw) != string(data) {
			t.Errorf("блок = (raw=%q, value=%q), ожидалось весь поток без потерь", lines[0].raw, lines[0].value)
		}
		assertNoFFFD(t, lines)
	})

	t.Run("неизвестное значение CHAR", func(t *testing.T) {
		data := []byte("0 HEAD\r\n1 CHAR LATIN1\r\n1 NAME John\r\n")
		lines, diags := decodeTransmission(data)
		if len(diags) != 1 || !strings.Contains(diags[0].Message, "неизвестное значение") {
			t.Fatalf("диагностика = %v", diags)
		}
		if len(lines) != 1 || lines[0].number != wholeStreamNumber || lines[0].value != "" {
			t.Fatalf("ожидался 1 непрозрачный блок всего потока, получено %+v", lines)
		}
		if string(lines[0].raw) != string(data) {
			t.Errorf("raw = %q, ожидался весь поток без потерь", lines[0].raw)
		}
	})

	t.Run("якорь без HEAD/CHAR: значения не декодируются как ASCII", func(t *testing.T) {
		// Структура ASCII-совместима, но без объявления кодировка неизвестна:
		// распознавание структуры (parse.go) может продолжить работу по байтам,
		// однако значения пользователей ASCII-декодированию не подлежат.
		data := []byte("0 @I1@ INDI\r\n1 NAME John\r\n1 FAMC @F1@\r\n0 TRLR\r\n")
		lines, diags := decodeTransmission(data)
		if len(diags) != 1 || diags[0].Category != diagnostics.CategoryEncoding {
			t.Fatalf("диагностика = %v", diags)
		}
		if len(lines) != 1 || lines[0].value != "" {
			t.Fatalf("ожидался 1 непрозрачный блок всего потока, получено %+v", lines)
		}
		if string(lines[0].raw) != string(data) {
			t.Errorf("raw = %q, ожидалось исходное поведение байтов всего потока", lines[0].raw)
		}
	})

	t.Run("пустой поток", func(t *testing.T) {
		lines, diags := decodeTransmission(nil)
		if len(lines) != 0 || len(diags) != 1 || diags[0].Category != diagnostics.CategoryEncoding {
			t.Fatalf("lines=%v diags=%v", lines, diags)
		}
	})
}

// TestLeadingWhitespacePreserved — review fix 002 R2: декодер сохраняет все
// декодируемые символы строки, включая ведущие пробелы/табы; разделитель
// после тега и обработка значения — зона синтаксического парсера
// (спецификация §2.4.1).
func TestLeadingWhitespacePreserved(t *testing.T) {
	for _, tt := range []struct {
		name string
		data []byte
		want []string // ожидаемые значения строк 3..n
	}{
		{
			"ASCII",
			[]byte("0 HEAD\r\n1 CHAR ASCII\r\n   1 NAME John\r\n\t1 FAMC @F1@\r\n"),
			[]string{"   1 NAME John", "\t1 FAMC @F1@"},
		},
		{
			"UTF-8",
			[]byte("0 HEAD\r\n1 CHAR UTF-8\r\n  1 NAME Привет\r\n"),
			[]string{"  1 NAME Привет"},
		},
		{
			"ANSEL",
			[]byte("0 HEAD\r\n1 CHAR ANSEL\r\n \t1 NAME " + "\xEA" + "a\r\n"),
			[]string{" \t1 NAME å"},
		},
		{
			"UTF-16 LE",
			append([]byte{0xFF, 0xFE}, utf16LEBytes("0 HEAD\r\n1 CHAR UNICODE\r\n  1 NAME Иван\r\n")...),
			[]string{"  1 NAME Иван"},
		},
		{
			"UTF-16 BE",
			append([]byte{0xFE, 0xFF}, utf16BEBytes("0 HEAD\r\n1 CHAR UNICODE\r\n  1 NAME Иван\r\n")...),
			[]string{"  1 NAME Иван"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			lines, diags := decodeTransmission(tt.data)
			if len(diags) != 0 {
				t.Fatalf("диагностик = %d: %v", len(diags), diags)
			}
			for i, want := range tt.want {
				if lines[i+2].value != want {
					t.Errorf("строка %d = %q, ожидалось %q", i+3, lines[i+2].value, want)
				}
			}
		})
	}

	t.Run("аварийная строка сохраняет ведущие пробелы в raw", func(t *testing.T) {
		data := []byte("0 HEAD\r\n1 CHAR ASCII\r\n   1 NAME \xFF\r\n")
		lines, diags := decodeTransmission(data)
		if len(diags) != 1 || diags[0].Line != 3 {
			t.Fatalf("диагностика = %v", diags)
		}
		if string(lines[2].raw) != "   1 NAME \xFF" {
			t.Errorf("raw строки 3 = %q, ожидалось сохранение ведущих пробелов", lines[2].raw)
		}
	})
}

// TestOpaqueUTF16NoByteSplit — review fix 002 R3: в непрозрачном режиме UTF-16
// не разрезается побайтивно (терминаторы — кодовые единицы с NUL-байтами, а
// порядок байтов неизвестен); поток целиком сохраняется одним блоком без потерь.
func TestOpaqueUTF16NoByteSplit(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		msg  string
	}{
		{
			"UTF-16 LE без BOM, HEAD.CHAR=UNICODE",
			utf16LEBytes("0 HEAD\r\n1 CHAR UNICODE\r\n1 NAME Иван\r\n0 TRLR\r\n"),
			"порядок байтов не угадывается",
		},
		{
			"UTF-16 BE без BOM, HEAD.CHAR=UNICODE",
			utf16BEBytes("0 HEAD\r\n1 CHAR UNICODE\r\n1 NAME Иван\r\n0 TRLR\r\n"),
			"порядок байтов не угадывается",
		},
		{
			"UTF-16 LE без HEAD.CHAR",
			utf16LEBytes("0 TRLR\r\n1 NAME Иван\r\n"),
			"не найдено",
		},
		{
			"UTF-16 BE без HEAD.CHAR",
			utf16BEBytes("0 TRLR\r\n1 NAME Иван\r\n"),
			"не найдено",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines, diags := decodeTransmission(tt.data)
			if len(diags) != 1 || diags[0].Category != diagnostics.CategoryEncoding ||
				diags[0].Level != diagnostics.LevelError || diags[0].Line != 0 {
				t.Fatalf("диагностика = %v, ожидалась одна потоковая error категории 2", diags)
			}
			if !strings.Contains(diags[0].Message, tt.msg) {
				t.Errorf("сообщение %q не содержит %q", diags[0].Message, tt.msg)
			}
			if len(lines) != 1 {
				t.Fatalf("строк = %d, ожидался 1 блок всего потока (без побайтовой разрезки)", len(lines))
			}
			if lines[0].number != wholeStreamNumber {
				t.Errorf("номер блока = %d, ожидался %d", lines[0].number, wholeStreamNumber)
			}
			if string(lines[0].raw) != string(tt.data) {
				t.Errorf("блок должен сохранять весь поток без потерь (без побайтовой разрезки UTF-16)")
			}
			if lines[0].value != "" {
				t.Errorf("value должен быть пустым в непрозрачном режиме")
			}
			assertNoFFFD(t, lines)
		})
	}
}

func TestDiagnosticsOrderAndNumbering(t *testing.T) {
	t.Run("потоковая диагностика первая, построчные по возрастанию номеров", func(t *testing.T) {
		// UTF-8 объявлен + UTF-16 BOM: потоковый конфликт + сбой первой строки.
		body := utf16LEBytes("0 HEAD\r\n1 CHAR UTF-8\r\n1 NAME John\r\n")
		data := append([]byte{0xFF, 0xFE}, body...)
		_, diags := decodeTransmission(data)
		if len(diags) < 2 {
			t.Fatalf("диагностик = %d, ожидалось >= 2", len(diags))
		}
		if diags[0].Line != 0 {
			t.Errorf("первая диагностика должна быть потоковой (Line=0), получено Line=%d", diags[0].Line)
		}
		prev := 0
		for _, d := range diags[1:] {
			if d.Line <= prev {
				t.Errorf("номера построчных диагностик не возрастают: %d после %d", d.Line, prev)
			}
			prev = d.Line
			if d.Category != diagnostics.CategoryEncoding || d.Level != diagnostics.LevelError {
				t.Errorf("построчная диагностика = %v", d)
			}
		}
	})

	t.Run("номер строки сбоя соответствует физической строке", func(t *testing.T) {
		data := []byte("0 HEAD\r\n1 CHAR ANSEL\r\n1 NAME ok\r\n1 NAME \x80\r\n")
		lines, diags := decodeTransmission(data)
		if len(diags) != 1 || diags[0].Line != 4 {
			t.Fatalf("диагностика = %v, ожидалась одна для строки 4", diags)
		}
		if lines[3].number != 4 || lines[3].raw == nil {
			t.Errorf("строка 4 = (%d, raw=%v)", lines[3].number, lines[3].raw)
		}
		if string(lines[3].raw) != "1 NAME \x80" {
			t.Errorf("raw строки 4 = %q", lines[3].raw)
		}
	})
}

func TestInvariantRawOnlyWhenUndecoded(t *testing.T) {
	// Инвариант decodedLine: raw != nil ⟺ строка не декодирована.
	inputs := [][]byte{
		[]byte("0 HEAD\r\n1 CHAR ANSEL\r\n1 NAME \xEA a\r\n1 NAME \x80 bad\r\n0 TRLR\r\n"),
		[]byte("0 HEAD\r\n1 CHAR ASCII\r\n1 NAME \xFF\r\n0 TRLR\r\n"),
		[]byte("0 HEAD\r\n1 CHAR UNICODE\r\n1 NAME x\r\n"),
		[]byte("0 HEAD\r\n1 CHAR UTF-8\r\n1 NAME \xC3\r\n0 TRLR\r\n"),
		append([]byte{0xFF, 0xFE}, utf16LEBytes("0 HEAD\r\n1 CHAR ANSEL\r\n1 NAME John\r\n")...),
	}
	for _, data := range inputs {
		lines, diags := decodeTransmission(data)
		failed := 0
		for _, ln := range lines {
			if ln.raw != nil {
				failed++
				if ln.value != "" {
					t.Errorf("строка %d: raw != nil при непустом value", ln.number)
				}
				if !hasLineDiag(diags, ln.number) && !isOpaque(diags) {
					t.Errorf("строка %d: raw != nil, но построчной диагностики нет", ln.number)
				}
			}
		}
		if isOpaque(diags) {
			if failed != len(lines) {
				t.Errorf("непрозрачный режим: все %d строк должны иметь raw != nil, непрозрачны %d", len(lines), failed)
			}
		} else {
			lineDiags := 0
			for _, d := range diags {
				if d.Line > 0 {
					lineDiags++
				}
			}
			if lineDiags != failed {
				t.Errorf("построчных диагностик = %d, строк с raw != nil = %d", lineDiags, failed)
			}
		}
		assertNoFFFD(t, lines)
	}
}

// isOpaque проверяет, что диагностика относится к непрозрачному режиму:
// все диагностики — потоковые (Line=0), построчных нет.
func isOpaque(diags []diagnostics.Item) bool {
	if len(diags) == 0 {
		return false
	}
	for _, d := range diags {
		if d.Line != 0 {
			return false
		}
	}
	return true
}

func TestEndToEnd(t *testing.T) {
	t.Run("ANSEL: полная передача", func(t *testing.T) {
		data := []byte("0 HEAD\r\n1 CHAR ANSEL\r\n1 NAME " + "\xEA" + "a\r\n0 TRLR\r\n")
		lines, diags := decodeTransmission(data)
		if len(diags) != 0 {
			t.Fatalf("диагностик = %d: %v", len(diags), diags)
		}
		if len(lines) != 4 {
			t.Fatalf("строк = %d, ожидалось 4", len(lines))
		}
		for i, ln := range lines {
			if ln.number != i+1 {
				t.Errorf("номер строки %d = %d", i, ln.number)
			}
		}
		if lines[2].value != "1 NAME \u00E5" {
			t.Errorf("строка 3 = %q, ожидалось %q", lines[2].value, "1 NAME å")
		}
	})

	t.Run("UNICODE LE: полная передача с кириллицей", func(t *testing.T) {
		body := "0 HEAD\r\n1 CHAR UNICODE\r\n1 NAME Иван\r\n0 TRLR\r\n"
		data := append([]byte{0xFF, 0xFE}, utf16LEBytes(body)...)
		lines, diags := decodeTransmission(data)
		if len(diags) != 0 {
			t.Fatalf("диагностик = %d: %v", len(diags), diags)
		}
		if lines[2].value != "1 NAME Иван" {
			t.Errorf("строка 3 = %q", lines[2].value)
		}
	})

	t.Run("ASCII с латиницей 1251: сбой строки 3", func(t *testing.T) {
		data := []byte("0 HEAD\r\n1 CHAR ASCII\r\n1 NAME \u0418\u0432\u0430\u043d\r\n0 TRLR\r\n")
		lines, diags := decodeTransmission(data)
		if len(diags) != 1 || diags[0].Line != 3 {
			t.Fatalf("диагностика = %v", diags)
		}
		if lines[2].raw == nil || lines[3].value != "0 TRLR" {
			t.Errorf("строки после сбоя должны декодироваться: %v", lines[3])
		}
	})
}
