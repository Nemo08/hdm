package importer_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/Nemo08/hdm/internal/domain"
	"github.com/Nemo08/hdm/internal/domain/domainerrors"
	"github.com/Nemo08/hdm/internal/domain/identity"
	"github.com/Nemo08/hdm/internal/domain/semantic"
	"github.com/Nemo08/hdm/internal/gedcom"
	"github.com/Nemo08/hdm/internal/importer"
)

// uriClassPerson — URI класса E21 Person (CIDOC CRM 7.1.3, ADR-0001).
// Дублируется намеренно: маппер не экспортирует реестр URI, проверка
// идёт по официальному значению URI.
const uriClassPerson = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person")

// indi — конструктор level-0 записи INDI для тестов.
func indi(xref, tag string, line int, children ...gedcom.Node) gedcom.Node {
	return gedcom.Node{
		Level:    0,
		Tag:      tag,
		XRef:     xref,
		Line:     line,
		Children: children,
	}
}

// sampleDocument — детерминированный документ для snapshot-проверки:
// записи разных типов, вложенные узлы, маркеры аномалий, служебные
// строки с аварийными байтами и ветка HEAD.SOUR.
func sampleDocument() gedcom.Document {
	return gedcom.Document{
		Head: gedcom.Head{
			Char:     "UTF-8",
			GedcVers: "5.5.1",
			GedcForm: "LINEARAGE",
			Sour: &gedcom.Node{
				Level: 0,
				Tag:   "SOUR",
				Line:  5,
				Children: []gedcom.Node{
					{Level: 1, Tag: "DATE", Value: "2025-01-01", Line: 6},
				},
			},
		},
		Records: []gedcom.Node{
			indi("I1", "INDI", 1,
				gedcom.Node{Level: 1, Tag: "NAME", Value: "Ivan /Petrov/", Line: 2},
				gedcom.Node{
					Level:     1,
					Tag:       "BIRT",
					Line:      3,
					Anomalies: []string{"unexpected child level"},
					Children: []gedcom.Node{
						{Level: 2, Tag: "DATE", Value: "12 OCT 1837", Line: 4},
						{Level: 2, Tag: "PLAC", Value: "Moscow", Line: 5},
					},
				},
			),
			{Level: 0, Tag: "FAM", XRef: "F1", Line: 6},
			indi("", "INDI", 7), // запись без XREF (спецификация §5.1)
			{Level: 0, Tag: "TRML", Line: 8},
		},
		Stray: []gedcom.StrayLine{
			{Line: 9, Value: "", Raw: []byte{0xC0, 0x80}, Reason: "undecodable"},
		},
	}
}

// copyDocument строит глубокую копию Document для snapshot-сравнения
// «до и после Map». Копия не разделяет с оригиналом ни одного среза
// или указателя.
func copyDocument(doc gedcom.Document) gedcom.Document {
	out := doc
	if doc.Records != nil {
		out.Records = make([]gedcom.Node, len(doc.Records))
		for i, record := range doc.Records {
			out.Records[i] = copyNode(record)
		}
	}
	if doc.Stray != nil {
		out.Stray = make([]gedcom.StrayLine, len(doc.Stray))
		for i, stray := range doc.Stray {
			out.Stray[i] = stray
			out.Stray[i].Raw = slices.Clone(stray.Raw)
		}
	}
	if doc.Head.Sour != nil {
		sour := copyNode(*doc.Head.Sour)
		out.Head.Sour = &sour
	}
	return out
}

// copyNode строит глубокую копию Node: Children копируются рекурсивно,
// Anomalies и Raw — через slices.Clone (nil сохраняется как nil).
func copyNode(node gedcom.Node) gedcom.Node {
	out := node
	if node.Children != nil {
		out.Children = make([]gedcom.Node, len(node.Children))
		for i, child := range node.Children {
			out.Children[i] = copyNode(child)
		}
	}
	out.Anomalies = slices.Clone(node.Anomalies)
	out.Raw = slices.Clone(node.Raw)
	return out
}

// TestMapSingleINDICreatesOnePerson — одна level-0 запись INDI даёт один
// отдельный ресурс E21 Person; дочерние узлы (NAME, BIRT) в S1.2.1 не
// порождают дополнительных ресурсов.
func TestMapSingleINDICreatesOnePerson(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1,
				gedcom.Node{Level: 1, Tag: "NAME", Value: "Ivan /Petrov/", Line: 2},
				gedcom.Node{Level: 1, Tag: "BIRT", Line: 3},
			),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Resources) != 1 {
		t.Fatalf("ожидался 1 ресурс, получено %d", len(result.Resources))
	}
	if len(result.Links) != 1 {
		t.Fatalf("ожидалась 1 связка, получено %d", len(result.Links))
	}

	res, ok := result.Resources[result.Links[0].ResourceID]
	if !ok || res == nil {
		t.Fatal("связка не указывает на существующий ресурс")
	}
	if res.ID().IsZero() {
		t.Error("ресурс не имеет валидного ID (UUIDv7)")
	}
	if !res.HasClass(uriClassPerson) {
		t.Error("ресурс не содержит класс E21 Person")
	}
	if got := len(res.Classes()); got != 1 {
		t.Errorf("ожидался ровно 1 класс, получено %d", got)
	}
}

// TestMapMultipleINDICreatesDistinctResources — несколько INDI дают
// раздельные ресурсы с различными ID; не-INDI запись (FAM) не отображается;
// тег INDI распознаётся регистронезависимо.
func TestMapMultipleINDICreatesDistinctResources(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1),
			indi("I2", "INDI", 5),
			{Level: 0, Tag: "FAM", XRef: "F1", Line: 9},
			indi("I3", "indi", 12), // другой регистр тега: тег регистронезависим
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Resources) != 3 {
		t.Fatalf("ожидалось 3 ресурса, получено %d", len(result.Resources))
	}
	if len(result.Links) != 3 {
		t.Fatalf("ожидалось 3 связки, получено %d", len(result.Links))
	}

	seen := make(map[identity.ID]int, len(result.Links))
	wantPaths := []string{"records[0]", "records[1]", "records[3]"}
	for i, link := range result.Links {
		if seen[link.ResourceID] != 0 {
			t.Errorf("связка %d: ресурс %s создан повторно (слияние записей)", i, link.ResourceID)
		}
		seen[link.ResourceID]++
		if link.TreePath != wantPaths[i] {
			t.Errorf("связка %d: TreePath = %q, ожидался %q", i, link.TreePath, wantPaths[i])
		}
		if _, ok := result.Resources[link.ResourceID]; !ok {
			t.Errorf("связка %d: ресурс %s отсутствует в Resources", i, link.ResourceID)
		}
	}
}

// TestMapRecordLinkIdentifiesSourceRecord — связка однозначно указывает
// исходную запись (XREF без @, позиция в дереве, тег как в файле) и
// созданный ресурс; ImportID принадлежит ImportService и остаётся нулевым.
func TestMapRecordLinkIdentifiesSourceRecord(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			{Level: 0, Tag: "FAM", XRef: "F1", Line: 1},
			indi("I7", "indi", 3), // тег в нижнем регистре: RecordTag хранит регистр файла
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Links) != 1 {
		t.Fatalf("ожидалась 1 связка, получено %d", len(result.Links))
	}

	link := result.Links[0]
	if link.XRef != "I7" {
		t.Errorf("XRef = %q, ожидался %q (без обрамляющих @)", link.XRef, "I7")
	}
	if link.TreePath != "records[1]" {
		t.Errorf("TreePath = %q, ожидался %q", link.TreePath, "records[1]")
	}
	if link.RecordTag != "indi" {
		t.Errorf("RecordTag = %q, ожидался %q (регистр как в файле)", link.RecordTag, "indi")
	}
	if !link.ImportID.IsZero() {
		t.Error("ImportID должен оставаться нулевым до присвоения ImportService")
	}
	res, ok := result.Resources[link.ResourceID]
	if !ok || res == nil {
		t.Fatal("ResourceID связки не указывает на созданный ресурс")
	}
}

// TestMapINDIWithoutXRefIsNotLost — запись INDI без XREF не теряется:
// получает ресурс и связку с пустым XRef (спецификация §5.1: соответствие
// определяется позицией в дереве).
func TestMapINDIWithoutXRefIsNotLost(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			{Level: 0, Tag: "INDI", Line: 1}, // без XREF
			indi("I1", "INDI", 3),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Resources) != 2 {
		t.Fatalf("ожидалось 2 ресурса, получено %d", len(result.Resources))
	}
	if len(result.Links) != 2 {
		t.Fatalf("ожидалось 2 связки, получено %d", len(result.Links))
	}
	if result.Links[0].XRef != "" {
		t.Errorf("XRef записи без XREF = %q, ожидалась пустая строка", result.Links[0].XRef)
	}
	if result.Links[0].TreePath != "records[0]" {
		t.Errorf("TreePath = %q, ожидался %q", result.Links[0].TreePath, "records[0]")
	}
	if _, ok := result.Resources[result.Links[0].ResourceID]; !ok {
		t.Error("ресурс записи без XREF отсутствует в Resources")
	}
}

// TestMapDuplicateXRefDoesNotMergeResources — дубликаты XREF не приводят
// к слиянию: каждая запись получает свой ресурс (AGENTS.md §14.11).
// Разрешение неоднозначных XREF — зона парсера и диагностики, маппер
// ссылки не разрешает.
func TestMapDuplicateXRefDoesNotMergeResources(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1, gedcom.Node{Level: 1, Tag: "NAME", Value: "Ivan /Petrov/", Line: 2}),
			indi("I1", "INDI", 4, gedcom.Node{Level: 1, Tag: "NAME", Value: "Petr /Petrov/", Line: 5}),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Resources) != 2 {
		t.Fatalf("ожидалось 2 ресурса, получено %d (слияние дубликатов XREF)", len(result.Resources))
	}
	if len(result.Links) != 2 {
		t.Fatalf("ожидалось 2 связки, получено %d", len(result.Links))
	}
	if result.Links[0].ResourceID == result.Links[1].ResourceID {
		t.Error("дубликаты XREF получили один ресурс")
	}
	if result.Links[0].XRef != result.Links[1].XRef {
		t.Errorf("XRef связок различаются: %q и %q, ожидалось совпадение %q",
			result.Links[0].XRef, result.Links[1].XRef, "I1")
	}
	if result.Links[0].TreePath == result.Links[1].TreePath {
		t.Error("TreePath связок совпадают, ожидались records[0] и records[1]")
	}
}

// TestMapEmptyDocument — пустой Document обрабатывается безопасно:
// пустой результат без ошибки.
func TestMapEmptyDocument(t *testing.T) {
	result, err := (importer.Mapper{}).Map(&gedcom.Document{})
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Resources) != 0 {
		t.Errorf("ожидался пустой Resources, получено %d", len(result.Resources))
	}
	if len(result.Links) != 0 {
		t.Errorf("ожидался пустой Links, получено %d", len(result.Links))
	}
}

// TestMapNilDocument — nil Document отклоняется доменной ошибкой
// CodeInvalid; исходное дерево при этом не создаётся и не теряется.
func TestMapNilDocument(t *testing.T) {
	_, err := (importer.Mapper{}).Map(nil)
	if err == nil {
		t.Fatal("ожидалась ошибка для nil Document")
	}
	if !domainerrors.IsCode(err, domainerrors.CodeInvalid) {
		t.Errorf("код ошибки = %v, ожидался CodeInvalid", err)
	}
}

// TestMapNonINDIRecordsAreNotMapped — не-INDI level-0 записи (FAM, SOUR,
// TRML) не отображаются в S1.2.1; запись с уровнем ≠ 0 не является
// level-0 записью и тоже не отображается.
func TestMapNonINDIRecordsAreNotMapped(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			{Level: 0, Tag: "FAM", XRef: "F1", Line: 1},
			{Level: 0, Tag: "SOUR", XRef: "S1", Line: 3},
			{Level: 0, Tag: "TRML", Line: 5},
			{Level: 1, Tag: "INDI", XRef: "I1", Line: 7}, // уровень ≠ 0: не level-0 запись
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Resources) != 0 {
		t.Errorf("ожидалось 0 ресурсов, получено %d", len(result.Resources))
	}
	if len(result.Links) != 0 {
		t.Errorf("ожидалось 0 связок, получено %d", len(result.Links))
	}
}

// TestMapDoesNotModifyDocument — snapshot-проверка: Document до и после
// Map идентичен (спецификация §5.0, §7.5). Копия «до» строится независимо
// и не разделяет память с оригиналом.
func TestMapDoesNotModifyDocument(t *testing.T) {
	doc := sampleDocument()
	before := copyDocument(doc)

	result, err := (importer.Mapper{}).Map(&doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Resources) != 2 {
		t.Fatalf("ожидалось 2 ресурса (INDI-записи выборки), получено %d", len(result.Resources))
	}
	if !reflect.DeepEqual(doc, before) {
		t.Error("Map изменил исходный Document")
	}
}

// TestMapResourcesRegistrableInResolver — ресурсы маппера совместимы с
// контрактом Resolver (DEV-007 §7.2, §7.4): регистрация в InMemoryResolver
// и разрешение по ID возвращают те же ресурсы с классом E21 Person.
// Регистрация — зона ImportService; Map её не выполняет.
func TestMapResourcesRegistrableInResolver(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1),
			indi("I2", "INDI", 5),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}

	resolver := domain.NewInMemoryResolver()
	for id, res := range result.Resources {
		if addErr := resolver.Add(res); addErr != nil {
			t.Fatalf("Resolver.Add(%s): %v", id, addErr)
		}
	}
	for _, link := range result.Links {
		res, resolveErr := resolver.Resolve(link.ResourceID)
		if resolveErr != nil {
			t.Fatalf("Resolver.Resolve(%s): %v", link.ResourceID, resolveErr)
		}
		if !res.HasClass(uriClassPerson) {
			t.Errorf("разрешённый ресурс %s не содержит класс E21 Person", link.ResourceID)
		}
	}
}
