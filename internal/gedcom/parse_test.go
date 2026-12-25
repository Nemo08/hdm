package gedcom

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/Nemo08/hdm/internal/diagnostics"
)

// Тесты внутреннего механизма построения исходного дерева из
// декодированных строк (DEV-008 / S1.1.a; DEV-007 §4.1; спецификация
// gedcom-mapping §2–§3, §7.1–§7.2). Проверяются: записи и иерархия,
// порядок и повторы, XREF-заголовки и pointer'ы, некорректные строки
// (§2.6), строки вне записей, HEAD/TRLR-оболочка (§3.5.1),
// диагностика категорий 1 и 5, неизменность входа.
//
// Зоны других подитераций здесь не проверяются и не порождены:
// XRefIndex и категория 4 (S1.1.b), LogicalValue (S1.1.c), категория 2
// (S1.1.d), категория 7 (S1.1.e).

// testLines формирует decodedLine из текста (ASCII, разделитель строк —
// '\n'): номера 1-based, значение строки — как есть. Конечный '\n' —
// терминатор последней строки, а не пустая строка-разделитель.
func testLines(text string) []decodedLine {
	if text == "" {
		return nil
	}
	parts := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	lines := make([]decodedLine, 0, len(parts))
	for i, s := range parts {
		lines = append(lines, decodedLine{number: i + 1, value: s})
	}
	return lines
}

// wantNode — ожидаемый узел дерева: поля и порядок детей (рекурсивно).
type wantNode struct {
	level     int
	tag       string
	value     string
	xref      string
	line      int
	anomalies []string
	children  []wantNode
}

// checkNode рекурсивно сверяет узел с ожидаемым: уровень, тег, значение,
// XRef, номер строки, маркеры аномалий и детей (порядок и количество).
func checkNode(t *testing.T, got Node, want wantNode) {
	t.Helper()
	if got.Level != want.level {
		t.Errorf("level = %d, ожидался %d", got.Level, want.level)
	}
	if got.Tag != want.tag {
		t.Errorf("tag = %q, ожидался %q", got.Tag, want.tag)
	}
	if got.Value != want.value {
		t.Errorf("value = %q, ожидалось %q", got.Value, want.value)
	}
	if got.XRef != want.xref {
		t.Errorf("XRef = %q, ожидался %q", got.XRef, want.xref)
	}
	if got.Line != want.line {
		t.Errorf("line = %d, ожидался %d", got.Line, want.line)
	}
	if !slices.Equal(got.Anomalies, want.anomalies) {
		t.Errorf("anomalies = %v, ожидалось %v", got.Anomalies, want.anomalies)
	}
	if len(got.Children) != len(want.children) {
		t.Fatalf("число детей = %d, ожидалось %d", len(got.Children), len(want.children))
	}
	for i := range got.Children {
		checkNode(t, got.Children[i], want.children[i])
	}
}

// checkStray сверяет строку служебной части с ожидаемой: StrayLine
// несравним оператором == из-за поля Raw []byte, поэтому сравнение
// по полям (байты Raw — побайтово).
func checkStray(t *testing.T, got, want StrayLine) {
	t.Helper()
	if got.Line != want.Line || got.Value != want.Value || got.Reason != want.Reason {
		t.Errorf("StrayLine = %+v, ожидался %+v", got, want)
	}
	if !bytes.Equal(got.Raw, want.Raw) {
		t.Errorf("Raw = %x, ожидалось %x", got.Raw, want.Raw)
	}
}

// TestBuildDocumentExample1 — спецификация §8, пример 1: базовый INDI
// с NAME и BIRT. Исходное дерево: 5 строк, XREF I1, значения как есть;
// диагностика отсутствует.
func TestBuildDocumentExample1(t *testing.T) {
	doc, diags := buildDocument(testLines(
		"0 @I1@ INDI\n1 NAME Ivan /Petrov/\n1 BIRT\n2 DATE 12 OCT 1837\n2 PLAC Moscow\n"))
	if len(diags) != 0 {
		t.Fatalf("диагностик = %d, ожидалось 0: %v", len(diags), diags)
	}
	if len(doc.Records) != 1 {
		t.Fatalf("записей = %d, ожидалась 1", len(doc.Records))
	}
	checkNode(t, doc.Records[0], wantNode{
		level: 0, tag: "INDI", xref: "I1", line: 1,
		children: []wantNode{
			{level: 1, tag: "NAME", value: "Ivan /Petrov/", line: 2},
			{level: 1, tag: "BIRT", line: 3, children: []wantNode{
				{level: 2, tag: "DATE", value: "12 OCT 1837", line: 4},
				{level: 2, tag: "PLAC", value: "Moscow", line: 5},
			}},
		},
	})
	if len(doc.Stray) != 0 {
		t.Errorf("Stray = %v, ожидался пустой", doc.Stray)
	}
	// XRefIndex не строится в S1.1.a (зона S1.1.b): любая ссылка не разрешена.
	if status, _ := doc.Index.Resolve("I1"); status != ResolveNotFound {
		t.Errorf("Resolve(I1) = %v, ожидался ResolveNotFound (XRefIndex — зона S1.1.b)", status)
	}
}

// TestBuildDocumentRecordsOrderAndRepeats — порядок и повторы level-0
// записей (спецификация §2.2, §3.2; пример 12): дубликаты XREF_ID
// сохраняются все, в исходном порядке. Диагностика дубликатов — категория 4,
// зона S1.1.b; здесь не выдаётся.
func TestBuildDocumentRecordsOrderAndRepeats(t *testing.T) {
	doc, diags := buildDocument(testLines(
		"0 @I1@ INDI\n1 NAME A\n0 @I1@ INDI\n1 NAME B\n0 @I2@ INDI\n"))
	if len(diags) != 0 {
		t.Fatalf("диагностик = %d, ожидалось 0: %v", len(diags), diags)
	}
	if len(doc.Records) != 3 {
		t.Fatalf("записей = %d, ожидалось 3", len(doc.Records))
	}
	checkNode(t, doc.Records[0], wantNode{
		level: 0, tag: "INDI", xref: "I1", line: 1,
		children: []wantNode{{level: 1, tag: "NAME", value: "A", line: 2}},
	})
	checkNode(t, doc.Records[1], wantNode{
		level: 0, tag: "INDI", xref: "I1", line: 3,
		children: []wantNode{{level: 1, tag: "NAME", value: "B", line: 4}},
	})
	checkNode(t, doc.Records[2], wantNode{level: 0, tag: "INDI", xref: "I2", line: 5})
}

// TestBuildDocumentNestingAndLevelTransitions — вложенность и переходы
// уровней (спецификация §2.2): потомки присоединяются к ближайшему
// доступному родителю, уровень N ≤ уровня родителя закрывает ветку;
// CONC/CONT хранятся раздельно в исходном порядке (пример 13 —
// логическое значение зона S1.1.c).
func TestBuildDocumentNestingAndLevelTransitions(t *testing.T) {
	doc, diags := buildDocument(testLines(
		"0 @N1@ NOTE Informat\n1 CONC ion\n1 CONT Вторая строка\n" +
			"0 @I1@ INDI\n1 BIRT\n2 DATE 12 OCT 1837\n2 PLAC Moscow\n1 AGE 34\n"))
	if len(diags) != 0 {
		t.Fatalf("диагностик = %d, ожидалось 0: %v", len(diags), diags)
	}
	if len(doc.Records) != 2 {
		t.Fatalf("записей = %d, ожидалось 2", len(doc.Records))
	}
	checkNode(t, doc.Records[0], wantNode{
		level: 0, tag: "NOTE", xref: "N1", line: 1,
		value: "Informat", children: []wantNode{
			{level: 1, tag: "CONC", value: "ion", line: 2},
			{level: 1, tag: "CONT", value: "Вторая строка", line: 3},
		},
	})
	checkNode(t, doc.Records[1], wantNode{
		level: 0, tag: "INDI", xref: "I1", line: 4,
		children: []wantNode{
			{level: 1, tag: "BIRT", line: 5, children: []wantNode{
				{level: 2, tag: "DATE", value: "12 OCT 1837", line: 6},
				{level: 2, tag: "PLAC", value: "Moscow", line: 7},
			}},
			// Уровень 1 после уровня 2 закрывает ветку BIRT: AGE — sibling BIRT.
			{level: 1, tag: "AGE", value: "34", line: 8},
		},
	})
}

// TestBuildDocumentXRefPointers — pointer'ы в значениях (спецификация
// §2.3, §4.5; пример 2): значение сохраняет обрамляющие @, Node.XRef —
// идентификатор без обрамляющих @.
func TestBuildDocumentXRefPointers(t *testing.T) {
	doc, diags := buildDocument(testLines(
		"0 @F1@ FAM\n1 HUSB @I1@\n1 WIFE @I2@\n1 CHIL @I3@\n0 @I3@ INDI\n1 FAMC @F1@\n"))
	if len(diags) != 0 {
		t.Fatalf("диагностик = %d, ожидалось 0: %v", len(diags), diags)
	}
	if len(doc.Records) != 2 {
		t.Fatalf("записей = %d, ожидалось 2", len(doc.Records))
	}
	checkNode(t, doc.Records[0], wantNode{
		level: 0, tag: "FAM", xref: "F1", line: 1,
		children: []wantNode{
			{level: 1, tag: "HUSB", value: "@I1@", xref: "I1", line: 2},
			{level: 1, tag: "WIFE", value: "@I2@", xref: "I2", line: 3},
			{level: 1, tag: "CHIL", value: "@I3@", xref: "I3", line: 4},
		},
	})
	checkNode(t, doc.Records[1], wantNode{
		level: 0, tag: "INDI", xref: "I3", line: 5,
		children: []wantNode{
			{level: 1, tag: "FAMC", value: "@F1@", xref: "F1", line: 6},
		},
	})
}

// TestBuildDocumentUnknownTags — пример 8: неизвестные теги сохраняются
// полностью (спецификация §1.3); диагностика неизвестных тегов — категория 7,
// зона S1.1.e; здесь не выдаётся.
func TestBuildDocumentUnknownTags(t *testing.T) {
	doc, diags := buildDocument(testLines(
		"0 @I1@ INDI\n1 FOOBAR some value\n2 BARBAZ nested\n"))
	if len(diags) != 0 {
		t.Fatalf("диагностик = %d, ожидалось 0: %v", len(diags), diags)
	}
	checkNode(t, doc.Records[0], wantNode{
		level: 0, tag: "INDI", xref: "I1", line: 1,
		children: []wantNode{
			{
				level: 1, tag: "FOOBAR", value: "some value", line: 2,
				children: []wantNode{{level: 2, tag: "BARBAZ", value: "nested", line: 3}},
			},
		},
	})
}

// TestBuildDocumentTagAndValueEdges — краевые случаи тегов и значений
// (спецификация §2.1): пользовательский тег, текст с @ внутри, тег без
// значения, дополнительные ведущие пробелы значения.
func TestBuildDocumentTagAndValueEdges(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  wantNode
	}{
		{
			"пользовательский тег с подчёркиванием сохраняется",
			"0 INDI\n1 _PRIVATE note\n",
			wantNode{
				level: 0, tag: "INDI", line: 1,
				children: []wantNode{{level: 1, tag: "_PRIVATE", value: "note", line: 2}},
			},
		},
		{
			"текст с @ внутри не является pointer'ом",
			"0 INDI\n1 NOTE a@b@c\n",
			wantNode{
				level: 0, tag: "INDI", line: 1,
				children: []wantNode{{level: 1, tag: "NOTE", value: "a@b@c", line: 2}},
			},
		},
		{
			"тег без значения допустим",
			"0 INDI\n1 BIRT\n",
			wantNode{
				level: 0, tag: "INDI", line: 1,
				children: []wantNode{{level: 1, tag: "BIRT", line: 2}},
			},
		},
		{
			"дополнительные ведущие пробелы значения сохранены",
			"0 INDI\n1 NOTE  два ведущих пробела\n",
			wantNode{
				level: 0, tag: "INDI", line: 1,
				children: []wantNode{{level: 1, tag: "NOTE", value: " два ведущих пробела", line: 2}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, diags := buildDocument(testLines(tt.input))
			if len(diags) != 0 {
				t.Fatalf("диагностик = %d, ожидалось 0: %v", len(diags), diags)
			}
			if len(doc.Records) != 1 {
				t.Fatalf("записей = %d, ожидалась 1", len(doc.Records))
			}
			checkNode(t, doc.Records[0], tt.want)
		})
	}
}

// checkStrayDiag проверяет результат обработки структурно неразобранной
// строки (§2.6): ровно один элемент Stray и ровно одна ошибка категории 1
// (синтаксис) на строке строки.
func checkStrayDiag(t *testing.T, doc *Document, diags []diagnostics.Item, want StrayLine, msgHas string) {
	t.Helper()
	if len(doc.Stray) != 1 {
		t.Fatalf("Stray = %v, ожидался 1 элемент", doc.Stray)
	}
	checkStray(t, doc.Stray[0], want)
	if len(diags) != 1 {
		t.Fatalf("диагностик = %d, ожидалась 1: %v", len(diags), diags)
	}
	d := diags[0]
	if d.Level != diagnostics.LevelError {
		t.Errorf("уровень = %v, ожидался error", d.Level)
	}
	if d.Category != diagnostics.CategorySyntax {
		t.Errorf("категория = %d, ожидалась 1 (синтаксис)", d.Category)
	}
	if d.Line != want.Line {
		t.Errorf("диагностика на строке %d, ожидалась строка %d", d.Line, want.Line)
	}
	if !strings.Contains(d.Message, msgHas) {
		t.Errorf("сообщение %q не содержит %q", d.Message, msgHas)
	}
}

// TestBuildDocumentStrayInvalidLines — структурно неразобранная строка
// (§2.6): ошибка категории 1, строка целиком в служебной части с маркером
// «structurally invalid», в иерархии не участвует.
func TestBuildDocumentStrayInvalidLines(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		strayV string // ожидаемый Stray.Value (Line = 2, Reason = structurally invalid)
		msgHas string
	}{
		{"уровень не число", "0 INDI\nX NAME broken", "X NAME broken", "уровень не является числом"},
		{"нет разделителя после уровня", "0 INDI\n1NAME value", "1NAME value", "отсутствует разделитель после уровня"},
		{"уровень с незначащим нулём", "0 INDI\n01 NAME value", "01 NAME value", "незначащ"},
		{"уровень более двух цифр", "0 INDI\n100 NAME value", "100 NAME value", "более двух цифр"},
		{"нет разделителя после XREF", "0 INDI\n0 @I1@INDI", "0 @I1@INDI", "после XREF отсутствует разделитель"},
		{"нет разделителя перед значением", "0 INDI\n1 NAME@x", "1 NAME@x", "отсутствует разделитель перед значением"},
		{"незавершённый XREF в заголовке", "0 INDI\n0 @I1 INDI", "0 @I1 INDI", "незавершённый XREF"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, diags := buildDocument(testLines(tt.input))
			checkStrayDiag(t, doc, diags,
				StrayLine{Line: 2, Value: tt.strayV, Reason: reasonStructural}, tt.msgHas)
		})
	}
}

// TestBuildDocumentExample15 — спецификация §8, пример 15: повреждённая
// строка (уровень не число) — в служебной части с маркером «structurally
// invalid»; запись INDI и корректная строка NAME остаются в дереве.
func TestBuildDocumentExample15(t *testing.T) {
	doc, diags := buildDocument(testLines(
		"0 @I1@ INDI\nX NAME broken\n1 NAME normal\n"))
	if len(diags) != 1 {
		t.Fatalf("диагностик = %d, ожидалась 1: %v", len(diags), diags)
	}
	if len(doc.Records) != 1 {
		t.Fatalf("записей = %d, ожидалась 1", len(doc.Records))
	}
	checkNode(t, doc.Records[0], wantNode{
		level: 0, tag: "INDI", xref: "I1", line: 1,
		children: []wantNode{{level: 1, tag: "NAME", value: "normal", line: 3}},
	})
}

// TestBuildDocumentMissingTag — строка с уровнем без тега (§2.6):
// ошибка категории 1, узел сохраняется с пустым тегом и маркером аномалии.
func TestBuildDocumentMissingTag(t *testing.T) {
	t.Run("уровень 1", func(t *testing.T) {
		doc, diags := buildDocument(testLines("0 @I1@ INDI\n1\n"))
		if len(diags) != 1 {
			t.Fatalf("диагностик = %d, ожидалась 1: %v", len(diags), diags)
		}
		d := diags[0]
		if d.Level != diagnostics.LevelError || d.Category != diagnostics.CategorySyntax ||
			d.Line != 2 || !strings.Contains(d.Message, "отсутствует тег") {
			t.Errorf("диагностика = %+v, ожидалась error/категория 1/строка 2/«отсутствует тег»", d)
		}
		if len(doc.Stray) != 0 {
			t.Errorf("Stray = %v, ожидался пустой (узел сохраняется в дереве)", doc.Stray)
		}
		checkNode(t, doc.Records[0], wantNode{
			level: 0, tag: "INDI", xref: "I1", line: 1,
			children: []wantNode{
				{level: 1, tag: "", line: 2, anomalies: []string{anomalyMissingTag}},
			},
		})
	})
	t.Run("уровень 0 — некорректный заголовок записи", func(t *testing.T) {
		doc, diags := buildDocument(testLines("0 @I1@\n"))
		if len(diags) != 1 {
			t.Fatalf("диагностик = %d, ожидалась 1: %v", len(diags), diags)
		}
		d := diags[0]
		if d.Level != diagnostics.LevelError || d.Category != diagnostics.CategorySyntax ||
			d.Line != 1 || !strings.Contains(d.Message, "отсутствует тег") {
			t.Errorf("диагностика = %+v, ожидалась error/категория 1/строка 1/«отсутствует тег»", d)
		}
		// §2.6: строка сохраняется с пустым тегом; на уровне 0 — как запись
		// (валидный XREF заголовка сохранён).
		checkNode(t, doc.Records[0], wantNode{
			level: 0, tag: "", xref: "I1", line: 1, anomalies: []string{anomalyMissingTag},
		})
	})
}

// TestBuildDocumentLevelSkip — пропуск уровней (§2.2, §2.6): ошибка
// категории 5, узел сохраняется с маркером и присоединяется к ближайшему
// доступному родителю; последующий уровень ≤ закрывает ветку.
func TestBuildDocumentLevelSkip(t *testing.T) {
	doc, diags := buildDocument(testLines("0 @I1@ INDI\n3 NAME x\n1 AGE 1\n"))
	if len(diags) != 1 {
		t.Fatalf("диагностик = %d, ожидалась 1: %v", len(diags), diags)
	}
	d := diags[0]
	if d.Level != diagnostics.LevelError || d.Category != diagnostics.CategoryStructure || d.Line != 2 {
		t.Errorf("диагностика = %+v, ожидалась error/категория 5/строка 2", d)
	}
	if !strings.Contains(d.Message, "пропуск уровней") {
		t.Errorf("сообщение %q не содержит «пропуск уровней»", d.Message)
	}
	checkNode(t, doc.Records[0], wantNode{
		level: 0, tag: "INDI", xref: "I1", line: 1,
		children: []wantNode{
			{level: 3, tag: "NAME", value: "x", line: 2, anomalies: []string{anomalyLevelSkip}},
			{level: 1, tag: "AGE", value: "1", line: 3},
		},
	})
}

// TestBuildDocumentInvalidXRef — некорректный XREF_ID (§2.3, §2.6):
// ошибка категории 1, маркер аномалии, идентификатор сохраняется как есть.
func TestBuildDocumentInvalidXRef(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		child  bool   // аномалия на дочернем узле (pointer в значении), а не на записи
		wantX  string // ожидаемый Node.XRef узла с аномалией
		msgHas string
	}{
		{"пустой XREF в заголовке", "0 @@ INDI", false, "", "пустой XREF_ID"},
		{"некорректный первый символ в заголовке", "0 @-I@ INDI", false, "-I", "первый символ"},
		{"pointer с некорректным первым символом", "0 INDI\n1 FAMC @-F@", true, "-F", "первый символ"},
		{"pointer с '@' внутри идентификатора", "0 INDI\n1 FAMC @a@b@", true, "a@b", "содержит '@'"},
		{"значение начинается с '@', но не pointer", "0 INDI\n1 FAMC @F1", true, "", "не является pointer'ом"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, diags := buildDocument(testLines(tt.input))
			if len(diags) != 1 {
				t.Fatalf("диагностик = %d, ожидалась 1: %v", len(diags), diags)
			}
			d := diags[0]
			if d.Level != diagnostics.LevelError || d.Category != diagnostics.CategorySyntax {
				t.Errorf("диагностика = %+v, ожидалась error/категория 1", d)
			}
			if !strings.Contains(d.Message, tt.msgHas) {
				t.Errorf("сообщение %q не содержит %q", d.Message, tt.msgHas)
			}
			// Узел сохранён с маркером и идентификатором как есть (§2.6).
			node := doc.Records[0]
			if tt.child {
				if len(node.Children) != 1 {
					t.Fatalf("дочерних узлов = %d, ожидался 1", len(node.Children))
				}
				node = node.Children[0]
			}
			if len(node.Anomalies) != 1 || node.Anomalies[0] != anomalyBadXRef {
				t.Errorf("anomalies = %v, ожидался [%q]", node.Anomalies, anomalyBadXRef)
			}
			if node.XRef != tt.wantX {
				t.Errorf("XRef = %q, ожидался %q", node.XRef, tt.wantX)
			}
		})
	}
}

// TestBuildDocumentXRefLengthLimit — предел длины XREF_ID (§2.3: максимум
// 22 символа вместе с обрамляющими '@', то есть 20 символов внутри).
// Длина считается в кодовых точках Unicode, а не в байтах: многобайтный
// идентификатор (первый символ — ASCII по isAlphaOrDigit, далее 'И',
// U+0418) не должен превышать предел преждевременно. Превышение предела —
// ошибка категории 1, маркер «invalid xref», идентификатор сохраняется как
// есть; такая ссылка не должна считаться валидной для XRefIndex (S1.1.b).
// Проверка применяется в обоих контекстах: XREF заголовка записи и
// pointer в значении.
func TestBuildDocumentXRefLengthLimit(t *testing.T) {
	id20 := strings.Repeat("A", 20)
	id21 := strings.Repeat("A", 21)
	id20u := "A" + strings.Repeat("И", 19) // 20 символов, 39 байт UTF-8.
	id21u := "A" + strings.Repeat("И", 20) // 21 символ, 41 байт UTF-8.
	tests := []struct {
		name    string
		input   string
		child   bool   // узел с XRef — дочерний (pointer в значении), а не запись
		wantOK  bool   // идентификатор в пределах: без диагностики и маркера
		wantX   string // ожидаемый Node.XRef
		wantVal string // ожидаемый Node.Value
	}{
		{"XREF заголовка в 20 символов — допустим", "0 @" + id20 + "@ INDI\n", false, true, id20, ""},
		{"XREF заголовка в 21 символ — ошибка", "0 @" + id21 + "@ INDI\n", false, false, id21, ""},
		{"pointer в 20 символов — допустим", "0 INDI\n1 FAMC @" + id20 + "@\n", true, true, id20, "@" + id20 + "@"},
		{"pointer в 21 символ — ошибка", "0 INDI\n1 FAMC @" + id21 + "@\n", true, false, id21, "@" + id21 + "@"},
		{"XREF заголовка из 20 многобайтных символов — допустим", "0 @" + id20u + "@ INDI\n", false, true, id20u, ""},
		{"XREF заголовка из 21 многобайтного символа — ошибка", "0 @" + id21u + "@ INDI\n", false, false, id21u, ""},
		{"pointer из 20 многобайтных символов — допустим", "0 INDI\n1 FAMC @" + id20u + "@\n", true, true, id20u, "@" + id20u + "@"},
		{"pointer из 21 многобайтного символа — ошибка", "0 INDI\n1 FAMC @" + id21u + "@\n", true, false, id21u, "@" + id21u + "@"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, diags := buildDocument(testLines(tt.input))
			if tt.wantOK {
				if len(diags) != 0 {
					t.Fatalf("диагностик = %d, ожидалось 0: %v", len(diags), diags)
				}
			} else {
				if len(diags) != 1 {
					t.Fatalf("диагностик = %d, ожидалась 1: %v", len(diags), diags)
				}
				d := diags[0]
				if d.Level != diagnostics.LevelError || d.Category != diagnostics.CategorySyntax {
					t.Errorf("диагностика = %+v, ожидалась error/категория 1", d)
				}
				if !strings.Contains(d.Message, "длина") {
					t.Errorf("сообщение %q не упоминает длину", d.Message)
				}
			}
			// Узел сохранён в дереве; идентификатор и значение — как есть.
			node := doc.Records[0]
			if tt.child {
				if len(node.Children) != 1 {
					t.Fatalf("дочерних узлов = %d, ожидался 1", len(node.Children))
				}
				node = node.Children[0]
			}
			if node.XRef != tt.wantX {
				t.Errorf("XRef = %q, ожидался %q", node.XRef, tt.wantX)
			}
			if node.Value != tt.wantVal {
				t.Errorf("Value = %q, ожидалось %q", node.Value, tt.wantVal)
			}
			// Маркер «invalid xref» — только при превышении предела.
			wantAnomalies := []string(nil)
			if !tt.wantOK {
				wantAnomalies = []string{anomalyBadXRef}
			}
			if !slices.Equal(node.Anomalies, wantAnomalies) {
				t.Errorf("anomalies = %v, ожидалось %v", node.Anomalies, wantAnomalies)
			}
		})
	}
}

// TestBuildDocumentOutsideRecord — строки вне записи (§2.6): до первой
// level-0 строки и после TRLR (при любом уровне) — warning категории 5,
// строка в служебной части с маркером «outside record»; level-0 строка
// после TRLR записью не становится.
func TestBuildDocumentOutsideRecord(t *testing.T) {
	t.Run("до первой level-0 строки", func(t *testing.T) {
		doc, diags := buildDocument(testLines("1 NAME orphan\n0 INDI\n"))
		if len(doc.Stray) != 1 {
			t.Fatalf("Stray = %v, ожидался 1 элемент", doc.Stray)
		}
		checkStray(t, doc.Stray[0], StrayLine{Line: 1, Value: "1 NAME orphan", Reason: reasonOutside})
		if len(diags) != 1 || diags[0].Level != diagnostics.LevelWarning ||
			diags[0].Category != diagnostics.CategoryStructure || diags[0].Line != 1 {
			t.Errorf("диагностика = %+v, ожидалась warning/категория 5/строка 1", diags)
		}
		if len(doc.Records) != 1 {
			t.Errorf("записей = %d, ожидалась 1", len(doc.Records))
		}
	})
	t.Run("после TRLR", func(t *testing.T) {
		doc, diags := buildDocument(testLines(
			"0 INDI\n1 NAME ok\n0 TRLR\n1 AFTER\n0 @I2@ INDI\n"))
		if len(doc.Stray) != 2 {
			t.Fatalf("Stray = %v, ожидалось 2 элемента", doc.Stray)
		}
		checkStray(t, doc.Stray[0], StrayLine{Line: 4, Value: "1 AFTER", Reason: reasonOutside})
		checkStray(t, doc.Stray[1], StrayLine{Line: 5, Value: "0 @I2@ INDI", Reason: reasonOutside})
		warn := 0
		for _, d := range diags {
			if d.Level == diagnostics.LevelWarning &&
				d.Category == diagnostics.CategoryStructure {
				warn++
			}
		}
		if warn != 2 {
			t.Errorf("warning категории 5 = %d, ожидалось 2: %v", warn, diags)
		}
		if len(doc.Records) != 1 || doc.Records[0].XRef != "" {
			t.Errorf("Records = %+v: level-0 после TRLR записью не становится", doc.Records)
		}
	})
}

// TestBuildDocumentEmptyLine — пустая строка-разделитель (§2.6):
// warning, пропуск; в дерево и Stray не входит. Категория в §2.6 не
// зафиксирована; отнесена к категории 1 (структура строки) по §7.1.
func TestBuildDocumentEmptyLine(t *testing.T) {
	doc, diags := buildDocument(testLines("0 INDI\n\n1 NAME ok\n"))
	if len(diags) != 1 {
		t.Fatalf("диагностик = %d, ожидалась 1: %v", len(diags), diags)
	}
	d := diags[0]
	if d.Level != diagnostics.LevelWarning || d.Category != diagnostics.CategorySyntax || d.Line != 2 {
		t.Errorf("диагностика = %+v, ожидалась warning/категория 1/строка 2", d)
	}
	if len(doc.Stray) != 0 {
		t.Errorf("Stray = %v, ожидался пустой", doc.Stray)
	}
	checkNode(t, doc.Records[0], wantNode{
		level: 0, tag: "INDI", line: 1,
		children: []wantNode{{level: 1, tag: "NAME", value: "ok", line: 3}},
	})
}

// TestBuildDocumentUndecodableLine — непрозрачная строка (raw != nil):
// сохраняется в служебную часть с байтами целиком (инвариант decodedLine);
// диагностика категории 2 выдаётся декодированием и здесь не дублируется;
// иерархия строкой не нарушается.
func TestBuildDocumentUndecodableLine(t *testing.T) {
	raw := []byte("0 \xff\xfe NAME")
	lines := []decodedLine{
		{number: 1, value: "0 INDI"},
		{number: 2, raw: raw},
		{number: 3, value: "1 NAME ok"},
	}
	doc, diags := buildDocument(lines)
	if len(doc.Stray) != 1 {
		t.Fatalf("Stray = %v, ожидался 1 элемент", doc.Stray)
	}
	s := doc.Stray[0]
	if s.Line != 2 || s.Reason != reasonUndecodable || s.Value != "" {
		t.Errorf("Stray[0] = %+v, ожидался line 2 / %q / пустое Value", s, reasonUndecodable)
	}
	if !bytes.Equal(s.Raw, raw) {
		t.Errorf("Raw = %x, ожидалось %x", s.Raw, raw)
	}
	if len(diags) != 0 {
		t.Errorf("диагностик = %d, ожидалось 0 (категория 2 — зона декодирования): %v", len(diags), diags)
	}
	checkNode(t, doc.Records[0], wantNode{
		level: 0, tag: "INDI", line: 1,
		children: []wantNode{{level: 1, tag: "NAME", value: "ok", line: 3}},
	})
}

// TestBuildDocumentHeadWrapper — пример 14: HEAD и TRLR — транспортная
// оболочка, не записи (§3.5.1); из HEAD извлекаются CHAR, вся ветка SOUR
// и GEDC VERS/FORM; прочее содержимое HEAD в дерево не сохраняется.
func TestBuildDocumentHeadWrapper(t *testing.T) {
	doc, diags := buildDocument(testLines(
		"0 HEAD\n1 SOUR FamilySearch\n2 VERS 5.5.1\n2 NAME Family Tree Maker\n" +
			"1 DEST ANY\n1 DATE 23 DEC 2026\n2 TIME 12:00:00\n" +
			"1 CHAR ANSEL\n1 GEDC\n2 VERS 5.5.1\n2 FORM LINEAGE-LINKED\n" +
			"0 @I1@ INDI\n0 TRLR\n"))
	if len(diags) != 0 {
		t.Fatalf("диагностик = %d, ожидалось 0: %v", len(diags), diags)
	}
	if len(doc.Records) != 1 {
		t.Fatalf("записей = %d, ожидалась 1 (HEAD/TRLR — оболочка)", len(doc.Records))
	}
	checkNode(t, doc.Records[0], wantNode{level: 0, tag: "INDI", xref: "I1", line: 12})
	if doc.Head.Char != "ANSEL" {
		t.Errorf("Head.Char = %q, ожидался %q", doc.Head.Char, "ANSEL")
	}
	if doc.Head.Sour == nil {
		t.Fatal("Head.Sour = nil, ожидалась ветка SOUR целиком")
	}
	checkNode(t, *doc.Head.Sour, wantNode{
		level: 1, tag: "SOUR", value: "FamilySearch", line: 2,
		children: []wantNode{
			{level: 2, tag: "VERS", value: "5.5.1", line: 3},
			{level: 2, tag: "NAME", value: "Family Tree Maker", line: 4},
		},
	})
	if doc.Head.GedcVers != "5.5.1" || doc.Head.GedcForm != "LINEAGE-LINKED" {
		t.Errorf("GEDC = (%q, %q), ожидалось (5.5.1, LINEAGE-LINKED)",
			doc.Head.GedcVers, doc.Head.GedcForm)
	}
	if len(doc.Stray) != 0 {
		t.Errorf("Stray = %v, ожидался пустой", doc.Stray)
	}
}

// TestBuildDocumentHeadFirstWins — первый CHAR, первая SOUR и первый GEDC
// приоритетны (productions допускают одиночное вхождение {1:1};
// защита от повторного переопределения — деталь S1.1).
func TestBuildDocumentHeadFirstWins(t *testing.T) {
	doc, _ := buildDocument(testLines(
		"0 HEAD\n1 CHAR ANSEL\n1 CHAR UTF-8\n" +
			"1 SOUR First\n2 NAME A\n1 SOUR Second\n" +
			"1 GEDC\n2 VERS 5.5.1\n2 FORM LINEAGE-LINKED\n" +
			"1 GEDC\n2 VERS 9\n2 FORM OTHER\n0 TRLR\n"))
	if doc.Head.Char != "ANSEL" {
		t.Errorf("Head.Char = %q, ожидался %q (first-wins)", doc.Head.Char, "ANSEL")
	}
	if doc.Head.Sour == nil || doc.Head.Sour.Value != "First" {
		t.Errorf("Head.Sour = %+v, ожидалась первая ветка SOUR", doc.Head.Sour)
	}
	if doc.Head.GedcVers != "5.5.1" || doc.Head.GedcForm != "LINEAGE-LINKED" {
		t.Errorf("GEDC = (%q, %q), ожидалось (5.5.1, LINEAGE-LINKED) (first-wins)",
			doc.Head.GedcVers, doc.Head.GedcForm)
	}
}

// TestBuildDocumentHeadClosedByRecord — HEAD без TRLR, закрытый следующей
// записью или концом файла: метаданные извлекаются при закрытии оболочки.
func TestBuildDocumentHeadClosedByRecord(t *testing.T) {
	t.Run("HEAD закрыт записью", func(t *testing.T) {
		doc, diags := buildDocument(testLines("0 HEAD\n1 CHAR ANSEL\n0 INDI\n"))
		if len(diags) != 0 {
			t.Fatalf("диагностик = %d, ожидалось 0: %v", len(diags), diags)
		}
		if doc.Head.Char != "ANSEL" {
			t.Errorf("Head.Char = %q, ожидался %q", doc.Head.Char, "ANSEL")
		}
		if len(doc.Records) != 1 || doc.Records[0].Tag != "INDI" {
			t.Errorf("Records = %+v, ожидалась одна запись INDI", doc.Records)
		}
	})
	t.Run("файл завершается внутри HEAD", func(t *testing.T) {
		doc, diags := buildDocument(testLines("0 HEAD\n1 CHAR ANSEL\n"))
		if len(diags) != 0 {
			t.Fatalf("диагностик = %d, ожидалось 0: %v", len(diags), diags)
		}
		if doc.Head.Char != "ANSEL" {
			t.Errorf("Head.Char = %q, ожидался %q (оболочка закрыта концом файла)", doc.Head.Char, "ANSEL")
		}
		if len(doc.Records) != 0 {
			t.Errorf("Records = %+v, ожидался пустой (HEAD — оболочка, не запись)", doc.Records)
		}
	})
}

// TestBuildDocumentNoInputMutation — построение дерева не изменяет входные
// строки (значения, номера, байты raw) и не мутирует их при сохранении в
// служебную часть.
func TestBuildDocumentNoInputMutation(t *testing.T) {
	raw := []byte{0x30, 0xFF, 0x0A}
	lines := []decodedLine{
		{number: 1, value: "0 @I1@ INDI"},
		{number: 2, value: "1 NAME ok"},
		{number: 3, raw: raw},
		{number: 4, value: ""},
	}
	snapshot := make([]decodedLine, len(lines))
	copy(snapshot, lines)
	rawSnapshot := slices.Clone(raw)

	buildDocument(lines)

	for i := range lines {
		if lines[i].number != snapshot[i].number || lines[i].value != snapshot[i].value {
			t.Errorf("строка %d изменена: %+v, ожидался %+v", i+1, lines[i], snapshot[i])
		}
	}
	if !bytes.Equal(lines[2].raw, rawSnapshot) {
		t.Errorf("raw строки 3 изменён: %x, ожидалось %x", lines[2].raw, rawSnapshot)
	}
}

// TestBuildDocumentDiagnosticCategories — на повреждённом документе
// построение дерева выдаёт диагностику только категорий 1 (синтаксис) и 5
// (структура): категории 2, 4, 7 — зоны других подитераций (S1.1.b/d/e).
func TestBuildDocumentDiagnosticCategories(t *testing.T) {
	_, diags := buildDocument(testLines(
		"X bad\n1 orphan\n0 INDI\n\n3 NAME skip\n0 TRLR\n1 after\n"))
	if len(diags) == 0 {
		t.Fatal("диагностика отсутствует")
	}
	for _, d := range diags {
		if d.Category != diagnostics.CategorySyntax && d.Category != diagnostics.CategoryStructure {
			t.Errorf("диагностика вне категорий 1/5: %+v", d)
		}
		if d.Line < 1 {
			t.Errorf("построчная диагностика без номера строки: %+v", d)
		}
	}
}
