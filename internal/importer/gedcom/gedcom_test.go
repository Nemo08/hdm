package gedcom_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Nemo08/hdm/internal/domain/identity"
	"github.com/Nemo08/hdm/internal/domain/layer"
	"github.com/Nemo08/hdm/internal/importer/gedcom"
)

func fixedNow() time.Time {
	return time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
}

func importLayer(t *testing.T, raw string) (*layer.Layer, string) {
	t.Helper()
	l, err := gedcom.Import(strings.NewReader(raw), gedcom.Options{
		Title:  "Генеалогический слой",
		Author: "Исследователь",
		Now:    fixedNow,
	})
	if err != nil {
		t.Fatalf("Import вернул ошибку: %v", err)
	}
	res := l.Validate()
	if res.State == layer.ValidationInvalid {
		t.Fatalf("импортированный слой Invalid: %v", res.Errors)
	}
	if _, err := identity.Parse(l.ID); err != nil {
		t.Fatalf("layer.ID не UUIDv7: %v", err)
	}
	var buf bytes.Buffer
	if err := layer.Encode(&buf, l); err != nil {
		t.Fatalf("Encode вернул ошибку: %v", err)
	}
	encoded := buf.String()
	decoded, err := layer.Decode(strings.NewReader(encoded))
	if err != nil {
		t.Fatalf("Decode не удался: %v", err)
	}
	var again bytes.Buffer
	if err := layer.Encode(&again, decoded); err != nil {
		t.Fatalf("повторный Encode вернул ошибку: %v", err)
	}
	if again.String() != encoded {
		t.Fatalf("Encode не идемпотентен:\n%s\n%s", encoded, again.String())
	}
	return decoded, encoded
}

func collectRawImport(t *testing.T, v any, out *[]string) {
	t.Helper()
	switch x := v.(type) {
	case map[string]any:
		if raw, ok := x["raw_import"]; ok {
			lines, ok := raw.([]any)
			if !ok {
				t.Fatalf("raw_import не массив: %T", raw)
			}
			for _, line := range lines {
				s, ok := line.(string)
				if !ok {
					t.Fatalf("строка raw_import не string: %T", line)
				}
				*out = append(*out, s)
			}
		}
		for _, val := range x {
			collectRawImport(t, val, out)
		}
	case []any:
		for _, item := range x {
			collectRawImport(t, item, out)
		}
	}
}

func nonServiceLines(raw string) []string {
	var out []string
	top := ""
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, " ", 2)
		level := 0
		for _, ch := range fields[0] {
			if ch < '0' || ch > '9' {
				level = -1
				break
			}
			level = level*10 + int(ch-'0')
		}
		if level < 0 {
			continue
		}
		if level == 0 && len(fields) > 1 {
			toks := strings.Fields(fields[1])
			top = ""
			if len(toks) > 0 {
				tag := toks[len(toks)-1]
				if tag == "HEAD" || tag == "TRLR" {
					top = tag
				}
			}
		}
		if top != "" {
			continue
		}
		out = append(out, strings.TrimPrefix(line, "\ufeff"))
	}
	return out
}

func assertNoLineLoss(t *testing.T, raw, encoded string) {
	t.Helper()
	var doc any
	if err := json.NewDecoder(strings.NewReader(encoded)).Decode(&doc); err != nil {
		t.Fatalf("разбор JSON: %v", err)
	}
	var imported []string
	collectRawImport(t, doc, &imported)
	for _, line := range nonServiceLines(raw) {
		if !slices.Contains(imported, line) {
			t.Errorf("строка потеряна: %q", line)
		}
	}
}

const fullGEDCOM = `0 HEAD
1 SOUR @S1@
2 VERS 5.5.1
1 GEDC
2 VERS 5.5.1
2 FORM LINEAGE-LINKED
1 CHAR UTF-8
0 @S1@ SOUR
1 TITL Перепись 1897 года
1 AUTH Архив
1 PUBL Москва
1 NOTE источник
2 CONT продолжение
0 @I1@ INDI
1 NAME Иван /Петров/
1 SEX M
1 BIRT
2 DATE 12 MAR 1870
2 PLAC Москва, Россия
3 MAP
4 LATI N55.7558
4 LONG E37.6173
2 SOUR @S1@
3 PAGE л. 12
3 QUAY 3
3 DATA
4 TEXT Запись о рождении
2 NOTE заметка
2 CONC продолжение
1 DEAT
2 DATE @#DJULIAN@ 15 JAN 1920
1 RESI
2 DATE ABT 1900
2 PLAC   Москва,   Россия
1 EVEN
2 TYPE переезд
2 DATE BET 1901 AND 1905
1 FAMS @F1@
0 @I2@ INDI
1 NAME Мария /Иванова/
1 SEX F
0 @I3@ INDI
1 NAME Пётр /Петров/
1 SEX M
0 @F1@ FAM
1 HUSB @I1@
1 WIFE @I2@
1 CHIL @I3@
1 MARR
2 DATE 15 OCT 1895
2 PLAC Москва
2 SOUR @S1@
3 PAGE л. 30
3 QUAY 2
1 SOUR @S1@
2 PAGE л. 31
2 QUAY 1
0 @O1@ OBJE
1 FILE photo.jpg
0 @S2@ NOTE произвольная заметка
1 CONT вторая строка
0 TRLR
`

func findNodeByLabel(l *layer.Layer, label string) *layer.Node {
	for i := range l.Nodes {
		if l.Nodes[i].Label == label {
			return &l.Nodes[i]
		}
	}
	return nil
}

func findEdges(l *layer.Layer, typ, role string) []layer.Edge {
	var out []layer.Edge
	for _, e := range l.Edges {
		if e.Type == typ && e.Role == role {
			out = append(out, e)
		}
	}
	return out
}

func findNode(l *layer.Layer, kind, subtype string) *layer.Node {
	for i := range l.Nodes {
		if l.Nodes[i].Kind == kind && l.Nodes[i].Subtype == subtype {
			return &l.Nodes[i]
		}
	}
	return nil
}

func TestImportLayerMetadataAndSources(t *testing.T) {
	l, encoded := importLayer(t, fullGEDCOM)
	assertNoLineLoss(t, fullGEDCOM, encoded)

	if l.Title != "Генеалогический слой" || len(l.Author) != 1 || l.Author[0].Name != "Исследователь" {
		t.Fatalf("метаданные не заполнены: title=%q author=%v", l.Title, l.Author)
	}
	if l.UpdatedAt != "2026-12-28T10:00:00Z" {
		t.Fatalf("updated_at = %q", l.UpdatedAt)
	}
	if len(l.Sources) != 1 || l.Sources[0].Title != "Перепись 1897 года" ||
		l.Sources[0].Ref != "Архив" || l.Sources[0].AddedAt != "2026-12-28T10:00:00Z" {
		t.Fatalf("источники неверны: %+v", l.Sources)
	}
}

func TestImportIndividual(t *testing.T) {
	l, encoded := importLayer(t, fullGEDCOM)
	assertNoLineLoss(t, fullGEDCOM, encoded)

	ivan := findNodeByLabel(l, "Иван Петров")
	if ivan == nil || ivan.Kind != layer.KindActor || ivan.Subtype != "person" {
		t.Fatalf("узел Ивана не найден: %+v", ivan)
	}
	if len(ivan.AltNames) != 1 || ivan.AltNames[0].Value != "Иван /Петров/" {
		t.Fatalf("alt_names = %+v", ivan.AltNames)
	}
	var ivanProps struct {
		Sex string `json:"sex"`
	}
	if err := json.Unmarshal(ivan.Props, &ivanProps); err != nil || ivanProps.Sex != "M" {
		t.Fatalf("sex не сохранён: props=%s err=%v", ivan.Props, err)
	}
}

func TestImportBirthEventAndCitation(t *testing.T) {
	l, encoded := importLayer(t, fullGEDCOM)
	assertNoLineLoss(t, fullGEDCOM, encoded)

	birt := findNode(l, layer.KindEvent, "birt")
	if birt == nil {
		t.Fatal("событие birt не создано")
	}
	if len(birt.Whens) != 1 || birt.Whens[0].Value.Raw != "12 MAR 1870" ||
		birt.Whens[0].Value.From == nil || birt.Whens[0].Value.From.At != "1870-03-12" ||
		birt.Whens[0].Value.From.Op != layer.OpEq {
		t.Fatalf("дата рождения неверна: %+v", birt.Whens)
	}
	if len(birt.Citations) != 1 || birt.Citations[0].Locator != "л. 12" ||
		birt.Citations[0].Quote != "Запись о рождении" ||
		birt.Citations[0].Confidence != layer.ConfidenceDirect ||
		birt.Citations[0].SourceID != l.Sources[0].ID {
		t.Fatalf("цитирование рождения неверно: %+v", birt.Citations)
	}
}

func TestImportPlacesAndGeoms(t *testing.T) {
	l, encoded := importLayer(t, fullGEDCOM)
	assertNoLineLoss(t, fullGEDCOM, encoded)

	places := 0
	var moscow *layer.Node
	for i := range l.Nodes {
		if l.Nodes[i].Kind == layer.KindPlace {
			places++
			if l.Nodes[i].Label == "Москва, Россия" {
				moscow = &l.Nodes[i]
			}
		}
	}
	if places != 2 {
		t.Fatalf("ожидалось 2 уникальных места (Москва, Россия и Москва), получено %d", places)
	}
	if moscow == nil || len(moscow.Geoms) != 1 || moscow.Geoms[0].Precision != layer.PrecisionSettlement {
		t.Fatalf("geom места не создан: %+v", moscow)
	}
	var coords []float64
	if err := json.Unmarshal(moscow.Geoms[0].GeoJSON.Coordinates, &coords); err != nil ||
		len(coords) != 2 || coords[0] != 37.6173 || coords[1] != 55.7558 {
		t.Fatalf("координаты неверны: %s err=%v", moscow.Geoms[0].GeoJSON.Coordinates, err)
	}
}

func TestImportEventEdges(t *testing.T) {
	l, encoded := importLayer(t, fullGEDCOM)
	assertNoLineLoss(t, fullGEDCOM, encoded)

	subject := findEdges(l, layer.EdgeParticipated, "subject")
	if len(subject) != 4 {
		t.Fatalf("ожидалось 4 participated/subject, получено %d", len(subject))
	}
	atEdges := findEdges(l, layer.EdgeAt, "")
	if len(atEdges) < 3 {
		t.Fatalf("ожидалось минимум 3 at-ребра, получено %d", len(atEdges))
	}
	for _, e := range atEdges {
		if e.Directed != nil && !*e.Directed {
			t.Fatalf("at-ребро явно отключено от направления: %+v", e)
		}
	}
}

func TestImportParentEdges(t *testing.T) {
	l, encoded := importLayer(t, fullGEDCOM)
	assertNoLineLoss(t, fullGEDCOM, encoded)

	parents := findEdges(l, layer.EdgeRelated, "parent")
	if len(parents) != 2 {
		t.Fatalf("ожидалось 2 parent-ребра, получено %d", len(parents))
	}
	for _, e := range parents {
		if e.Directed == nil || !*e.Directed || e.From == "" || e.To == "" {
			t.Fatalf("parent-ребро некорректно: %+v", e)
		}
		if len(e.Citations) != 1 || e.Citations[0].Confidence != layer.ConfidenceUncertain ||
			e.Citations[0].Locator != "л. 31" {
			t.Fatalf("цитирование FAM не попало на parent-ребро: %+v", e.Citations)
		}
	}
}

func TestFamilyParentEdgesAreHypotheses(t *testing.T) {
	const raw = `0 HEAD
1 CHAR UTF-8
0 @I1@ INDI
1 NAME Иван /Петров/
0 @I2@ INDI
1 NAME Пётр /Петров/
0 @F1@ FAM
1 HUSB @I1@
1 CHIL @I2@
1 PEDI adopted
2 NOTE усыновление
0 TRLR
`
	l, encoded := importLayer(t, raw)
	assertNoLineLoss(t, raw, encoded)

	parents := findEdges(l, layer.EdgeRelated, "parent")
	if len(parents) != 1 {
		t.Fatalf("ожидалось 1 parent-ребро, получено %d", len(parents))
	}
	if parents[0].Status != layer.StatusHypothesis {
		t.Fatalf("status = %q, ожидалось %q", parents[0].Status, layer.StatusHypothesis)
	}
	if !strings.Contains(parents[0].Note, "FAM") || !strings.Contains(parents[0].Note, "биологическое родительство") {
		t.Fatalf("note не описывает гипотезу: %q", parents[0].Note)
	}
	var props struct {
		RawImport []string `json:"raw_import"`
	}
	if err := json.Unmarshal(parents[0].Props, &props); err != nil ||
		!slices.Contains(props.RawImport, "1 PEDI adopted") ||
		!slices.Contains(props.RawImport, "2 NOTE усыновление") {
		t.Fatalf("исходные строки FAM не сохранены в props.raw_import: %s err=%v", parents[0].Props, err)
	}
}

func TestImportMarriageEvent(t *testing.T) {
	l, encoded := importLayer(t, fullGEDCOM)
	assertNoLineLoss(t, fullGEDCOM, encoded)

	spouses := findEdges(l, layer.EdgeParticipated, "spouse")
	if len(spouses) != 2 {
		t.Fatalf("ожидалось 2 participated/spouse, получено %d", len(spouses))
	}
	marr := findNode(l, layer.KindEvent, "marr")
	if marr == nil {
		t.Fatal("событие marr не создано")
	}
	if len(marr.Citations) != 2 {
		t.Fatalf("ожидалось 2 цитирования на marr (FAM+MARR), получено %d", len(marr.Citations))
	}
	if len(marr.Whens) != 1 || marr.Whens[0].Value.Raw != "15 OCT 1895" {
		t.Fatalf("дата брака неверна: %+v", marr.Whens)
	}
}

func TestParseDate(t *testing.T) {
	tests := []struct {
		name   string
		raw    string
		wantOK bool
		kind   string
		cal    string
		fromOp string
		fromAt string
		toOp   string
		toAt   string
	}{
		{name: "год", raw: "1870", wantOK: true, kind: layer.TimeInstant, fromOp: layer.OpEq, fromAt: "1870"},
		{name: "месяц год", raw: "MAR 1870", wantOK: true, kind: layer.TimeInstant, fromOp: layer.OpEq, fromAt: "1870-03"},
		{name: "день месяц год", raw: "12 MAR 1870", wantOK: true, kind: layer.TimeInstant, fromOp: layer.OpEq, fromAt: "1870-03-12"},
		{name: "ABT", raw: "ABT 1900", wantOK: true, kind: layer.TimeInstant, fromOp: layer.OpApprox, fromAt: "1900"},
		{name: "EST", raw: "EST JUN 1900", wantOK: true, kind: layer.TimeInstant, fromOp: layer.OpApprox, fromAt: "1900-06"},
		{name: "CAL", raw: "CAL 1 JAN 1800", wantOK: true, kind: layer.TimeInstant, fromOp: layer.OpApprox, fromAt: "1800-01-01"},
		{name: "BEF", raw: "BEF 1900", wantOK: true, kind: layer.TimeInterval, toOp: layer.OpLt, toAt: "1900"},
		{name: "AFT", raw: "AFT 1900", wantOK: true, kind: layer.TimeInterval, fromOp: layer.OpGt, fromAt: "1900"},
		{name: "BET AND", raw: "BET 1901 AND 1905", wantOK: true, kind: layer.TimeInstant, fromOp: layer.OpGte, fromAt: "1901", toOp: layer.OpLte, toAt: "1905"},
		{name: "FROM TO", raw: "FROM 1901 TO 1905", wantOK: true, kind: layer.TimeInterval, fromOp: layer.OpGte, fromAt: "1901", toOp: layer.OpLte, toAt: "1905"},
		{name: "FROM", raw: "FROM 1901", wantOK: true, kind: layer.TimeInterval, fromOp: layer.OpGte, fromAt: "1901"},
		{name: "TO", raw: "TO 1905", wantOK: true, kind: layer.TimeInterval, toOp: layer.OpLte, toAt: "1905"},
		{name: "юлианский префикс", raw: "@#DJULIAN@ 15 JAN 1920", wantOK: true, kind: layer.TimeInstant, cal: layer.CalendarJulian, fromOp: layer.OpEq, fromAt: "1920-01-15"},
		{name: "грегорианский префикс", raw: "@#DGREGORIAN@ 12 MAR 1870", wantOK: true, kind: layer.TimeInstant, cal: layer.CalendarGregorian, fromOp: layer.OpEq, fromAt: "1870-03-12"},
		{name: "неизвестный календарь", raw: "@#DHEBREW@ 5700", wantOK: false},
		{name: "текстовая фраза", raw: "весной после пасхи", wantOK: false},
		{name: "невисокосный день", raw: "29 FEB 1900", wantOK: false},
		{name: "юлианский високосный день", raw: "@#DJULIAN@ 29 FEB 1900", wantOK: true, kind: layer.TimeInstant, cal: layer.CalendarJulian, fromOp: layer.OpEq, fromAt: "1900-02-29"},
		{name: "обратный порядок", raw: "BET 1905 AND 1901", wantOK: false},
		{name: "год 0", raw: "0000", wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tv, ok := gedcom.ParseDate(tt.raw)
			if ok != tt.wantOK {
				t.Fatalf("ParseDate(%q) ok=%v, ожидалось %v", tt.raw, ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if tv.Raw != tt.raw || tv.Kind != tt.kind || tv.Cal != tt.cal {
				t.Fatalf("поля даты неверны: %+v", tv)
			}
			assertBound(t, "from", tv.From, tt.fromOp, tt.fromAt)
			assertBound(t, "to", tv.To, tt.toOp, tt.toAt)
		})
	}
}

func assertBound(t *testing.T, name string, b *layer.Bound, op, at string) {
	t.Helper()
	if op == "" {
		if b != nil {
			t.Fatalf("%s не ожидалась: %+v", name, b)
		}
		return
	}
	if b == nil || b.Op != op || b.At != at {
		t.Fatalf("%s неверна: %+v (ожидалось %s %s)", name, b, op, at)
	}
}

const edgeCaseGEDCOM = `0 HEAD
1 CHAR UTF-8
0 @I1@ INDI
1 NAME Иван /Петров/
1 BIRT
2 DATEApproximately в марте
2 PLAC Деревня
3 MAP
4 LATI N999.9
4 LONG E10.0
2 SOUR @S99@
3 QUAY 0
3 PAGE без источника
1 EVEN
2 TYPE необычное событие
2 DATE FROM 1900
1 NOTE строка с неизвестным тегом
2 _CUSTOM произвольное значение
0 TRLR
`

func TestImportDuplicateXref(t *testing.T) {
	const raw = `0 HEAD
1 CHAR UTF-8
0 @I1@ INDI
1 NAME Иван /Петров/
1 BIRT
2 SOUR @S1@
0 @I1@ INDI
1 NAME Пётр /Петров/
0 @I2@ INDI
1 NAME Анна /Петрова/
0 @I3@ INDI
1 NAME Сын /Петров/
0 @F1@ FAM
1 HUSB @I1@
1 WIFE @I2@
1 CHIL @I3@
0 @S1@ SOUR
1 TITL Первый источник
0 @S1@ SOUR
1 TITL Второй источник
0 TRLR
`
	l, encoded := importLayer(t, raw)
	assertNoLineLoss(t, raw, encoded)

	ivan := findNodeByLabel(l, "Иван Петров")
	petr := findNodeByLabel(l, "Пётр Петров")
	son := findNodeByLabel(l, "Сын Петров")
	if ivan == nil || petr == nil || son == nil || ivan.ID == petr.ID {
		t.Fatalf("дублирующийся XREF склеил записи: ivan=%+v petr=%+v", ivan, petr)
	}
	for _, e := range findEdges(l, layer.EdgeRelated, "parent") {
		if e.From == petr.ID || e.To != son.ID {
			t.Fatalf("parent-ребро разрешилось не в исходное объявление @I1@: %+v", e)
		}
	}
	if len(l.Sources) != 2 || l.Sources[0].ID == l.Sources[1].ID ||
		l.Sources[0].Title != "Первый источник" || l.Sources[1].Title != "Второй источник" {
		t.Fatalf("дублирующийся SOUR обработан неверно: %+v", l.Sources)
	}
	birt := findNode(l, layer.KindEvent, "birt")
	if birt == nil || len(birt.Citations) != 1 || birt.Citations[0].SourceID != l.Sources[0].ID {
		t.Fatalf("ссылка @S1@ разрешилась не в исходное объявление: %+v", birt)
	}
}

func TestImportDuplicateXrefDiagnostic(t *testing.T) {
	const raw = "0 HEAD\n0 @I1@ INDI\n1 NAME Иван /Петров/\n0 @I1@ INDI\n1 NAME Пётр /Петров/\n0 @S1@ SOUR\n1 TITL Первый\n0 @S1@ SOUR\n1 TITL Второй\n0 TRLR\n"
	_, encoded := importLayer(t, raw)
	assertNoLineLoss(t, raw, encoded)

	var doc any
	if err := json.Unmarshal([]byte(encoded), &doc); err != nil {
		t.Fatalf("разбор JSON: %v", err)
	}
	var rawImport []string
	collectRawImport(t, doc, &rawImport)
	for _, marker := range []string{
		"0 @I1@ INDI ; повторное объявление XREF",
		"0 @S1@ SOUR ; повторное объявление XREF",
	} {
		if !slices.ContainsFunc(rawImport, func(s string) bool { return strings.HasPrefix(s, marker) }) {
			t.Fatalf("диагностическая пометка не сохранена: %q", marker)
		}
	}
}

func TestImportEdgeCases(t *testing.T) {
	l, encoded := importLayer(t, edgeCaseGEDCOM)
	assertNoLineLoss(t, edgeCaseGEDCOM, encoded)

	foundStub := false
	for _, s := range l.Sources {
		if s.Title == "@S99@" {
			foundStub = true
			var props struct {
				RawImport []string `json:"raw_import"`
			}
			if err := json.Unmarshal(s.Props, &props); err != nil ||
				!slices.Contains(props.RawImport, "0 @S99@ SOUR ; заглушка: источник не объявлен в файле") {
				t.Fatalf("пометка заглушки отсутствует: props=%s err=%v", s.Props, err)
			}
		}
	}
	if !foundStub {
		t.Fatal("заглушка для @S99@ не создана")
	}

	for _, n := range l.Nodes {
		if n.Kind == layer.KindPlace && len(n.Geoms) != 0 {
			t.Fatalf("невалидные координаты не должны порождать geom: %+v", n.Geoms)
		}
		if n.Kind == layer.KindEvent && len(n.Whens) != 0 {
			tv := n.Whens[0].Value
			if tv.Raw == "DATEApproximately в марте" {
				t.Fatal("нераспознанная дата не должна порождать When")
			}
		}
	}
}

func TestImportUndeclaredPersonStubIsHypothesis(t *testing.T) {
	const raw = `0 HEAD
1 CHAR UTF-8
0 @I1@ INDI
1 NAME Иван /Петров/
0 @I3@ INDI
1 NAME Пётр /Петров/
0 @F1@ FAM
1 HUSB @I1@
1 WIFE @I99@
1 CHIL @I3@
0 TRLR
`
	l, encoded := importLayer(t, raw)
	assertNoLineLoss(t, raw, encoded)

	ivan := findNodeByLabel(l, "Иван Петров")
	son := findNodeByLabel(l, "Пётр Петров")
	stub := findNodeByLabel(l, "I99")
	if ivan == nil || son == nil || stub == nil {
		t.Fatalf("не найдены ожидаемые узлы: ivan=%+v son=%+v stub=%+v", ivan, son, stub)
	}
	if stub.Kind != layer.KindActor || stub.Subtype != "person" ||
		stub.Status != layer.StatusHypothesis || !strings.Contains(stub.Note, "без объявления INDI") {
		t.Fatalf("заглушка не помечена как hypothesis: %+v", stub)
	}
	var props struct {
		RawImport []string `json:"raw_import"`
	}
	if err := json.Unmarshal(stub.Props, &props); err != nil ||
		!slices.Contains(props.RawImport, "0 @I99@ INDI ; заглушка: "+stub.Note) {
		t.Fatalf("пометка заглушки не сохранена в props.raw_import: %s err=%v", stub.Props, err)
	}
	froms := make(map[string]bool)
	for _, e := range findEdges(l, layer.EdgeRelated, "parent") {
		if e.To != son.ID {
			t.Fatalf("parent-ребро ведёт не к объявленному ребёнку: %+v", e)
		}
		froms[e.From] = true
	}
	if len(froms) != 2 || !froms[ivan.ID] || !froms[stub.ID] {
		t.Fatalf("ID в parent-рёбрах не совпадают с объявленным INDI и заглушкой: %v", froms)
	}
}

func TestImportMalformedLinesDoNotBreak(t *testing.T) {
	raw := "0 HEAD\n1 CHAR UTF-8\n0 @I1@ INDI\n1 NAME Иван /Петров/\nбез уровня\n1 SEX M\n0 TRLR\n"
	l, encoded := importLayer(t, raw)
	assertNoLineLoss(t, raw, encoded)
	if len(l.Nodes) == 0 {
		t.Fatal("узел не создан из-за некорректной строки")
	}
}

func TestImportNilReader(t *testing.T) {
	if _, err := gedcom.Import(nil, gedcom.Options{}); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("Import(nil) = %v, ожидалось io.ErrUnexpectedEOF", err)
	}
}

func TestImportDeterministicHeader(t *testing.T) {
	raw := "0 HEAD\n0 TRLR\n"
	l, _ := importLayer(t, raw)
	if l.FormatVersion != 1 || l.Version != 1 || l.UpdatedAt != fixedNow().UTC().Format(time.RFC3339) {
		t.Fatalf("заголовок некорректен: %+v", l)
	}
	if len(l.Nodes) != 0 || len(l.Edges) != 0 || len(l.Sources) != 0 {
		t.Fatalf("пустой GEDCOM не должен порождать сущности: nodes=%d edges=%d sources=%d",
			len(l.Nodes), len(l.Edges), len(l.Sources))
	}
}
