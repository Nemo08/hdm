package importer_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/Nemo08/hdm/internal/domain"
	"github.com/Nemo08/hdm/internal/domain/domainerrors"
	"github.com/Nemo08/hdm/internal/domain/identity"
	"github.com/Nemo08/hdm/internal/domain/profile"
	"github.com/Nemo08/hdm/internal/domain/semantic"
	"github.com/Nemo08/hdm/internal/gedcom"
	"github.com/Nemo08/hdm/internal/importer"
)

// uriClassPerson — URI класса E21 Person (CIDOC CRM 7.1.3, ADR-0001).
// Дублируется намеренно: маппер не экспортирует реестр URI, проверка
// идёт по официальному значению URI.
const uriClassPerson = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person")

// URI проекции NAME (спецификация §5.2); дублируются намеренно по той
// же причине, что и uriClassPerson.
const (
	uriClassAppellation    = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E41_Appellation")
	uriPropIsIdentifiedBy  = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by")
	uriPropSymbolicContent = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P190_has_symbolic_content")
)

// URI проекции событий BIRT/DEAT (спецификация §5.4.1); дублируются
// намеренно по той же причине, что и uriClassPerson. Точные канонические
// строки P98/P100 независимо утверждаются TestEventPropertyURIsCanonical
// (hard-coded литералы официальной декларации CIDOC CRM 7.1.3).
const (
	uriClassEvent          = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E5_Event")
	uriClassBirth          = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E67_Birth")
	uriClassDeath          = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E69_Death")
	uriPropBroughtIntoLife = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P98_brought_into_life")
	uriPropWasDeathOf      = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P100_was_death_of")
	uriPropWasBorn         = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P98i_was_born")
	uriPropDiedIn          = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P100i_died_in")
)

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

// nameNode — конструктор узла NAME для тестов (прямой дочерний узел
// level-0 записи, уровень 1): тег передаётся явно (проверка
// регистронезависимости тега), value — исходная строка имени.
func nameNode(tag, value string, children ...gedcom.Node) gedcom.Node {
	return gedcom.Node{
		Level:    1,
		Tag:      tag,
		Value:    value,
		Children: children,
	}
}

// eventNode — конструктор узла события BIRT/DEAT для тестов (прямой
// дочерний узел level-0 записи, уровень 1): тег передаётся явно
// (проверка регистронезависимости тега), children — detail-узлы
// события (DATE, PLAC, AGE и прочие).
func eventNode(tag string, children ...gedcom.Node) gedcom.Node {
	return gedcom.Node{
		Level:    1,
		Tag:      tag,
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

// resourcesWithClass — ID ресурсов с указанным классом. Порядок обхода
// map недетерминирован; используется только для подсчёта и поиска
// единственного ресурса класса.
func resourcesWithClass(resources map[identity.ID]*semantic.Resource, class semantic.URI) []identity.ID {
	result := make([]identity.ID, 0, len(resources))
	for id, res := range resources {
		if res.HasClass(class) {
			result = append(result, id)
		}
	}
	return result
}

// p190Value — единственное значение P190 "has symbolic content" ресурса
// как строка. Тест завершается ошибкой, если P190 отсутствует,
// дублируется или имеет формат, отличный от semantic.Literal.
func p190Value(t *testing.T, res *semantic.Resource) string {
	t.Helper()
	terms := res.Props(uriPropSymbolicContent)
	if len(terms) != 1 {
		t.Fatalf("ожидалось ровно 1 значение P190, получено %d", len(terms))
	}
	lit, ok := terms[0].(semantic.Literal)
	if !ok {
		t.Fatalf("значение P190 должно быть semantic.Literal, получен %T", terms[0])
	}
	return lit.Value()
}

// singleRef — единственное значение свойства-ссылки ресурса как
// внутренняя ссылка HDM. Тест завершается ошибкой, если свойство
// отсутствует, дублируется, имеет формат, отличный от semantic.URI,
// или ссылку не на внутренний ресурс HDM.
func singleRef(t *testing.T, res *semantic.Resource, predicate semantic.URI) semantic.URI {
	t.Helper()
	terms := res.Props(predicate)
	if len(terms) != 1 {
		t.Fatalf("ожидалось ровно 1 значение %v, получено %d", predicate, len(terms))
	}
	ref, ok := terms[0].(semantic.URI)
	if !ok {
		t.Fatalf("значение %v должно быть semantic.URI, получен %T", predicate, terms[0])
	}
	if !semantic.IsInternalRef(ref) {
		t.Errorf("%v = %v не является корректной внутренней ссылкой HDM", predicate, ref)
	}
	return ref
}

// checkEventResource проверяет ресурс события (спецификация §5.4.1):
// единственный ресурс класса eventClass с двойным классом eventClass +
// E5 Event, свойство propOnEvent «событие → Person» на событии и
// обратное свойство propOnPerson «Person → событие» на Person
// (оба направления, Q-DEV007-4); направление не перепутано. Person
// берётся из первой связки (детерминированный порядок, DEV-007 §5.4).
// Возвращает ID события.
func checkEventResource(t *testing.T, result importer.MapResult,
	eventClass, propOnEvent, propOnPerson semantic.URI,
) identity.ID {
	t.Helper()

	events := resourcesWithClass(result.Resources, eventClass)
	if len(events) != 1 {
		t.Fatalf("ожидался 1 ресурс %v, получено %d", eventClass, len(events))
	}
	eventID := events[0]
	event := result.Resources[eventID]
	if !event.HasClass(eventClass) || !event.HasClass(uriClassEvent) {
		t.Errorf("событие должно содержать классы %v и E5 Event", eventClass)
	}
	if got := len(event.Classes()); got != 2 {
		t.Errorf("ожидалось 2 класса события (%v + E5), получено %d", eventClass, got)
	}

	person := result.Resources[result.Links[0].ResourceID]
	if got := singleRef(t, event, propOnEvent); got != semantic.NewURIRef(person.ID()) {
		t.Errorf("%v = %v, ожидалась внутренняя ссылка на Person %v", propOnEvent, got, person.ID())
	}
	if got := singleRef(t, person, propOnPerson); got != semantic.NewURIRef(eventID) {
		t.Errorf("%v = %v, ожидалась внутренняя ссылка на событие %v", propOnPerson, got, eventID)
	}
	// Направление не перепутано: обратное свойство отсутствует на
	// событии, прямое — на Person.
	if terms := event.Props(propOnPerson); len(terms) != 0 {
		t.Errorf("на событии не ожидается %v, получено %d значений", propOnPerson, len(terms))
	}
	if terms := person.Props(propOnEvent); len(terms) != 0 {
		t.Errorf("на Person не ожидается %v, получено %d значений", propOnEvent, len(terms))
	}
	return eventID
}

// resolverFrom создаёт in-memory Resolver со всеми переданными ресурсами.
// Нужен для интеграционных проверок доменных проекций (DEV-005 §4.3):
// ProjectPerson/ProjectEvent разрешают внутренние ссылки между ресурсами
// через Resolver.
func resolverFrom(t *testing.T, resources map[identity.ID]*semantic.Resource) *domain.InMemoryResolver {
	t.Helper()
	resolver := domain.NewInMemoryResolver()
	for id, res := range resources {
		if addErr := resolver.Add(res); addErr != nil {
			t.Fatalf("Resolver.Add(%s): %v", id, addErr)
		}
	}
	return resolver
}

// TestMapSingleINDICreatesOnePerson — одна level-0 запись INDI даёт один
// отдельный ресурс E21 Person; её NAME-дочерний узел даёт отдельный
// ресурс E41 Appellation (спецификация §5.2); OCCU-узел (не отображается
// в данной итерации) ресурсов не создаёт. BIRT/DEAT отображаются —
// см. тесты событий.
func TestMapSingleINDICreatesOnePerson(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1,
				nameNode("NAME", "Ivan /Petrov/"),
				gedcom.Node{Level: 1, Tag: "OCCU", Line: 3},
			),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	// Связка на каждый созданный ресурс (DEV-007 §5.4): Person и его
	// Appellation; OCCU-узел связки не создаёт.
	if len(result.Links) != 2 {
		t.Fatalf("ожидалось 2 связки, получено %d", len(result.Links))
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
	appRes, appOK := result.Resources[result.Links[1].ResourceID]
	if !appOK || !appRes.HasClass(uriClassAppellation) {
		t.Error("вторая связка не указывает на Appellation")
	}
	if got := len(res.Classes()); got != 1 {
		t.Errorf("ожидался ровно 1 класс, получено %d", got)
	}
	if got := len(result.Resources); got != 2 {
		t.Errorf("ожидалось 2 ресурса (Person + Appellation), получено %d", got)
	}
	if apps := resourcesWithClass(result.Resources, uriClassAppellation); len(apps) != 1 {
		t.Errorf("ожидался 1 ресурс E41 Appellation, получено %d", len(apps))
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

// TestMapRecordLinkForSingleName — INDI с одним узлом NAME даёт две
// связки (DEV-007 §5.4): Person и его Appellation. У связки Appellation
// TreePath указывает на опорный NAME-узел, XRef и RecordTag — XREF и
// тег исходной level-0 записи, ResourceID — на созданный Appellation,
// ImportID остаётся нулевым (присваивает ImportService).
func TestMapRecordLinkForSingleName(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1, nameNode("NAME", "Ivan /Petrov/")),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Links) != 2 {
		t.Fatalf("ожидалось 2 связки, получено %d", len(result.Links))
	}

	// Первая связка — Person (детерминированный порядок, DEV-007 §5.4).
	personLink := result.Links[0]
	if personLink.TreePath != "records[0]" {
		t.Errorf("TreePath связки Person = %q, ожидался %q", personLink.TreePath, "records[0]")
	}
	personRes, ok := result.Resources[personLink.ResourceID]
	if !ok || !personRes.HasClass(uriClassPerson) {
		t.Error("связка Person указывает не на Person")
	}

	// Вторая связка — Appellation с путём к NAME-узлу.
	appLink := result.Links[1]
	if appLink.TreePath != "records[0]/children[0]" {
		t.Errorf("TreePath связки Appellation = %q, ожидался %q",
			appLink.TreePath, "records[0]/children[0]")
	}
	if appLink.XRef != "I1" {
		t.Errorf("XRef = %q, ожидался %q", appLink.XRef, "I1")
	}
	if appLink.RecordTag != "INDI" {
		t.Errorf("RecordTag = %q, ожидался %q", appLink.RecordTag, "INDI")
	}
	if !appLink.ImportID.IsZero() {
		t.Error("ImportID должен оставаться нулевым до присвоения ImportService")
	}
	appRes, ok := result.Resources[appLink.ResourceID]
	if !ok || !appRes.HasClass(uriClassAppellation) {
		t.Error("связка Appellation не указывает на созданный Appellation")
	}
}

// TestMapNameRecordLinkOrderAndPaths — связки Appellation создаются в
// порядке узлов NAME; TreePath использует фактическую позицию узла в
// record.Children (а не только среди NAME-узлов); позиция записи N —
// индекс level-0 записи в Document.Records; неотображённые узлы (OCCU,
// FAM) связок не получают.
func TestMapNameRecordLinkOrderAndPaths(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			{Level: 0, Tag: "FAM", XRef: "F1", Line: 1}, // не отображается
			indi("I1", "INDI", 3,
				nameNode("NAME", "Alpha /A/"),               // children[0]
				gedcom.Node{Level: 1, Tag: "OCCU", Line: 5}, // children[1]: не отображается
				nameNode("NAME", "Beta"),                    // children[2]
			),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Links) != 3 {
		t.Fatalf("ожидалось 3 связки, получено %d", len(result.Links))
	}

	wantPaths := []string{
		"records[1]",
		"records[1]/children[0]",
		"records[1]/children[2]",
	}
	for i, want := range wantPaths {
		if result.Links[i].TreePath != want {
			t.Errorf("связка %d: TreePath = %q, ожидался %q", i, result.Links[i].TreePath, want)
		}
	}
	if result.Links[1].ResourceID == result.Links[2].ResourceID {
		t.Error("разные NAME-узлы получили один Appellation")
	}
}

// TestMapRecordLinksAcrossTwoINDIRecords — две INDI-записи с NAME: все
// связки несут XRef и RecordTag своей записи-родителя; Appellation
// записей не смешиваются (P190 и P1-связь соответствуют имени своей
// записи).
func TestMapRecordLinksAcrossTwoINDIRecords(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1, nameNode("NAME", "Ivan /Petrov/")),
			indi("I2", "INDI", 4, nameNode("NAME", "Anna /Ivanova/")),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Links) != 4 {
		t.Fatalf("ожидалось 4 связки, получено %d", len(result.Links))
	}

	// Раскладка: [0] Person I1, [1] Appellation I1, [2] Person I2,
	// [3] Appellation I2.
	wantXRef := []string{"I1", "I1", "I2", "I2"}
	wantPath := []string{
		"records[0]", "records[0]/children[0]",
		"records[1]", "records[1]/children[0]",
	}
	for i, link := range result.Links {
		if link.XRef != wantXRef[i] {
			t.Errorf("связка %d: XRef = %q, ожидался %q", i, link.XRef, wantXRef[i])
		}
		if link.RecordTag != "INDI" {
			t.Errorf("связка %d: RecordTag = %q, ожидался %q", i, link.RecordTag, "INDI")
		}
		if link.TreePath != wantPath[i] {
			t.Errorf("связка %d: TreePath = %q, ожидался %q", i, link.TreePath, wantPath[i])
		}
		if _, ok := result.Resources[link.ResourceID]; !ok {
			t.Errorf("связка %d: ресурс %s отсутствует в Resources", i, link.ResourceID)
		}
	}

	// Appellation не смешиваются между записями.
	app1 := result.Resources[result.Links[1].ResourceID]
	app2 := result.Resources[result.Links[3].ResourceID]
	if got := p190Value(t, app1); got != "Ivan /Petrov/" {
		t.Errorf("Appellation I1: P190 = %q, ожидалось %q", got, "Ivan /Petrov/")
	}
	if got := p190Value(t, app2); got != "Anna /Ivanova/" {
		t.Errorf("Appellation I2: P190 = %q, ожидалось %q", got, "Anna /Ivanova/")
	}
	person1 := result.Resources[result.Links[0].ResourceID]
	p1 := person1.Props(uriPropIsIdentifiedBy)
	if len(p1) != 1 {
		t.Fatalf("ожидалось 1 значение P1 у Person I1, получено %d", len(p1))
	}
	if ref, ok := p1[0].(semantic.URI); !ok || ref != semantic.NewURIRef(app1.ID()) {
		t.Error("P1 Person I1 не ведёт на Appellation записи I1")
	}
}

// TestMapEveryResourceHasRecordLink — инвариант provenance (DEV-007
// §5.4): ResourceID каждой связки существует в Resources; каждому
// созданному ресурсу соответствует ровно одна связка (число связок
// равно числу ресурсов, ResourceID связок различны).
func TestMapEveryResourceHasRecordLink(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1,
				nameNode("NAME", "Ivan /Petrov/"),
				nameNode("NAME", "Ivan /Petrov/"),
			),
			indi("I2", "INDI", 5),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Links) != len(result.Resources) {
		t.Fatalf("ожидалось %d связок (по одной на ресурс), получено %d",
			len(result.Resources), len(result.Links))
	}
	seen := make(map[identity.ID]int, len(result.Links))
	for i, link := range result.Links {
		if _, ok := result.Resources[link.ResourceID]; !ok {
			t.Errorf("связка %d: ResourceID %s отсутствует в Resources", i, link.ResourceID)
			continue
		}
		seen[link.ResourceID]++
	}
	for id, count := range seen {
		if count != 1 {
			t.Errorf("ресурс %s имеет %d связок, ожидалась ровно 1", id, count)
		}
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
	if len(result.Resources) != 4 {
		t.Fatalf("ожидалось 4 ресурса (2 Person + 2 Appellation), получено %d (слияние дубликатов XREF)", len(result.Resources))
	}
	// Связки (DEV-007 §5.4): по одной на каждый ресурс — 2 Person +
	// 2 Appellation; порядок записи: сначала Person, затем его
	// Appellation, поэтому связки Person дубликатов — индексы 0 и 2.
	if len(result.Links) != 4 {
		t.Fatalf("ожидалось 4 связки, получено %d", len(result.Links))
	}
	if result.Links[0].ResourceID == result.Links[2].ResourceID {
		t.Error("дубликаты XREF получили один ресурс")
	}
	if result.Links[0].XRef != result.Links[2].XRef {
		t.Errorf("XRef связок различаются: %q и %q, ожидалось совпадение %q",
			result.Links[0].XRef, result.Links[2].XRef, "I1")
	}
	if result.Links[0].TreePath != "records[0]" || result.Links[2].TreePath != "records[1]" {
		t.Errorf("TreePath связок Person: %q и %q, ожидались records[0] и records[1]",
			result.Links[0].TreePath, result.Links[2].TreePath)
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
// TRML) пока не отображаются (последующие итерации S1.2); запись с
// уровнем ≠ 0 не является level-0 записью и тоже не отображается.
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
	if len(result.Resources) != 4 {
		t.Fatalf("ожидалось 4 ресурса (2 Person + 1 Appellation + 1 событие рождения выборки), получено %d", len(result.Resources))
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

// TestMapNameCreatesAppellationWithP1 — один узел NAME порождает один
// ресурс E41 Appellation; Person связан с ним свойством P1 "is identified
// by" (внутренняя ссылка HDM), значение имени — свойством P190 "has
// symbolic content" у Appellation (спецификация §5.2).
func TestMapNameCreatesAppellationWithP1(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1, nameNode("NAME", "Ivan /Petrov/")),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Resources) != 2 {
		t.Fatalf("ожидалось 2 ресурса (Person + Appellation), получено %d", len(result.Resources))
	}

	persons := resourcesWithClass(result.Resources, uriClassPerson)
	apps := resourcesWithClass(result.Resources, uriClassAppellation)
	if len(persons) != 1 || len(apps) != 1 {
		t.Fatalf("ожидался 1 Person и 1 Appellation, получено %d и %d", len(persons), len(apps))
	}
	person := result.Resources[persons[0]]
	app := result.Resources[apps[0]]

	// P1 на Person: ровно одна внутренняя ссылка на Appellation.
	p1 := person.Props(uriPropIsIdentifiedBy)
	if len(p1) != 1 {
		t.Fatalf("ожидалось 1 значение P1, получено %d", len(p1))
	}
	wantRef := semantic.NewURIRef(apps[0])
	if got, ok := p1[0].(semantic.URI); !ok || got != wantRef {
		t.Errorf("P1 = %v (%T), ожидалась внутренняя ссылка на %v", p1[0], p1[0], wantRef)
	}
	// P190 на Appellation: точная исходная строка имени.
	if got := p190Value(t, app); got != "Ivan /Petrov/" {
		t.Errorf("P190 = %q, ожидалось %q", got, "Ivan /Petrov/")
	}
	// Направление: P190 нет на Person, P1 нет на Appellation.
	if terms := person.Props(uriPropSymbolicContent); len(terms) != 0 {
		t.Errorf("на Person не ожидается P190, получено %d значений", len(terms))
	}
	if terms := app.Props(uriPropIsIdentifiedBy); len(terms) != 0 {
		t.Errorf("на Appellation не ожидается P1, получено %d значений", len(terms))
	}
}

// TestMapMultipleNamesPreserveOrder — несколько NAME-узлов дают отдельные
// Appellation; порядок значений P1 на Person совпадает с порядком узлов в
// исходном дереве (спецификация §5.2: повторные NAME — отдельные ресурсы,
// порядок сохраняется). Тег NAME распознаётся регистронезависимо.
func TestMapMultipleNamesPreserveOrder(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1,
				nameNode("NAME", "Alpha /A/"),
				nameNode("name", "Beta"),
				nameNode("NaMe", "Gamma /G/"),
			),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	apps := resourcesWithClass(result.Resources, uriClassAppellation)
	if len(apps) != 3 {
		t.Fatalf("ожидалось 3 Appellation, получено %d", len(apps))
	}

	// Соответствие «значение имени → ID Appellation» (значения различны).
	valueToID := make(map[string]identity.ID, len(apps))
	for _, id := range apps {
		valueToID[p190Value(t, result.Resources[id])] = id
	}

	person := result.Resources[result.Links[0].ResourceID]
	p1 := person.Props(uriPropIsIdentifiedBy)
	wantValues := []string{"Alpha /A/", "Beta", "Gamma /G/"}
	if len(p1) != len(wantValues) {
		t.Fatalf("ожидалось %d значений P1, получено %d", len(wantValues), len(p1))
	}
	for i, term := range p1 {
		ref, ok := term.(semantic.URI)
		if !ok {
			t.Fatalf("P1[%d]: значение должно быть semantic.URI, получен %T", i, term)
		}
		id, found := valueToID[wantValues[i]]
		if !found {
			t.Errorf("P1[%d]: Appellation со значением %q не найден", i, wantValues[i])
			continue
		}
		if ref != semantic.NewURIRef(id) {
			t.Errorf("P1[%d] = %v, ожидалась ссылка на Appellation со значением %q (порядок)", i, ref, wantValues[i])
		}
	}
}

// TestMapP190PreservesExactName — значение P190 точно совпадает с
// исходной строкой NAME: слэши, кратные пробелы и регистр сохранены без
// нормализации и разложения на части (спецификация §5.2, §5.8: слэши —
// часть исходного значения, интерпретации не выполняется).
func TestMapP190PreservesExactName(t *testing.T) {
	const raw = "  Ivan  Q.  /van der Petrov/  "
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1, nameNode("NAME", raw)),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	apps := resourcesWithClass(result.Resources, uriClassAppellation)
	if len(apps) != 1 {
		t.Fatalf("ожидался 1 Appellation, получено %d", len(apps))
	}
	if got := p190Value(t, result.Resources[apps[0]]); got != raw {
		t.Errorf("P190 = %q, ожидалась точная строка %q", got, raw)
	}
}

// TestMapNamePiecesNotInterpreted — дочерние конструкции NAME (TYPE,
// GIVN, SURN) не теряются из исходного дерева и не интерпретируются
// преждевременно: у Appellation ровно один класс и одно значение P190 с
// именем целиком; слэши не разбораны на GIVEN_NAME/SURNAME
// (спецификация §5.2, вопрос Q-SLASH).
func TestMapNamePiecesNotInterpreted(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1, nameNode("NAME", "Ivan /Petrov/",
				gedcom.Node{Level: 2, Tag: "TYPE", Value: "aka", Line: 3},
				gedcom.Node{Level: 2, Tag: "GIVN", Value: "Ivan", Line: 4},
				gedcom.Node{Level: 2, Tag: "SURN", Value: "Petrov", Line: 5},
			)),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}

	// Исходное дерево не изменено: NAME сохранил все дочерние узлы
	// со своими значениями.
	sourceName := doc.Records[0].Children[0]
	if len(sourceName.Children) != 3 {
		t.Fatalf("дочерние узлы NAME потеряны: получено %d", len(sourceName.Children))
	}
	for i, want := range []string{"aka", "Ivan", "Petrov"} {
		if got := sourceName.Children[i].Value; got != want {
			t.Errorf("дочерний узел NAME[%d] = %q, ожидалось %q", i, got, want)
		}
	}

	// Appellation: ровно один класс и одно значение P190 с именем
	// целиком — преждевременной интерпретации TYPE/GIVN/SURN нет.
	apps := resourcesWithClass(result.Resources, uriClassAppellation)
	if len(apps) != 1 {
		t.Fatalf("ожидался 1 Appellation, получено %d", len(apps))
	}
	app := result.Resources[apps[0]]
	if got := len(app.Classes()); got != 1 {
		t.Errorf("ожидался 1 класс Appellation, получено %d", got)
	}
	if got := p190Value(t, app); got != "Ivan /Petrov/" {
		t.Errorf("P190 = %q, ожидалось имя целиком %q", got, "Ivan /Petrov/")
	}
}

// TestMapPersonWithoutNameHasNoP1 — отсутствие NAME-узлов оставляет
// Person без P1: создаётся только ресурс E21; P1 допускает кратность
// 0..n (спецификация §5.2).
func TestMapPersonWithoutNameHasNoP1(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1,
				gedcom.Node{Level: 1, Tag: "OCCU", Line: 2},
			),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Resources) != 1 {
		t.Fatalf("ожидался 1 ресурс (Person), получено %d", len(result.Resources))
	}
	// Единственная связка — на Person: неотображённые узлы (OCCU)
	// связок не получают (DEV-007 §5.4).
	if len(result.Links) != 1 {
		t.Fatalf("ожидалась 1 связка (Person), получено %d", len(result.Links))
	}
	person := result.Resources[result.Links[0].ResourceID]
	if terms := person.Props(uriPropIsIdentifiedBy); len(terms) != 0 {
		t.Errorf("без NAME-узлов P1 не ожидается, получено %d значений", len(terms))
	}
}

// TestMapDuplicateNamesCreateSeparateAppellations — повторяющиеся NAME
// (в том числе с одинаковым значением) дают отдельные Appellation без
// слияния; на Person присутствуют обе ссылки P1 (спецификация §5.2:
// кратность {0:M}; AGENTS.md §14.11).
func TestMapDuplicateNamesCreateSeparateAppellations(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1,
				nameNode("NAME", "Ivan /Petrov/"),
				nameNode("NAME", "Ivan /Petrov/"),
			),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if got := len(result.Resources); got != 3 {
		t.Fatalf("ожидалось 3 ресурса (Person + 2 Appellation), получено %d", got)
	}
	apps := resourcesWithClass(result.Resources, uriClassAppellation)
	if len(apps) != 2 {
		t.Fatalf("ожидалось 2 Appellation (слияние повторов), получено %d", len(apps))
	}

	person := result.Resources[result.Links[0].ResourceID]
	p1 := person.Props(uriPropIsIdentifiedBy)
	if len(p1) != 2 {
		t.Fatalf("ожидалось 2 значения P1, получено %d", len(p1))
	}
	// Обе ссылки ведут на различные Appellation.
	refs := make(map[semantic.URI]bool, 2)
	for i, term := range p1 {
		ref, ok := term.(semantic.URI)
		if !ok {
			t.Fatalf("P1[%d]: значение должно быть semantic.URI, получен %T", i, term)
		}
		if refs[ref] {
			t.Errorf("P1[%d]: дублирующая ссылка %v (слияние Appellation)", i, ref)
		}
		refs[ref] = true
	}
	for _, id := range apps {
		if got := p190Value(t, result.Resources[id]); got != "Ivan /Petrov/" {
			t.Errorf("Appellation %s: P190 = %q", id, got)
		}
	}
	// Связки (DEV-007 §5.4): Person + по одной на каждый Appellation в
	// порядке узлов NAME; повторные NAME дают разные ResourceID и
	// разные TreePath.
	if len(result.Links) != 3 {
		t.Fatalf("ожидалось 3 связки, получено %d", len(result.Links))
	}
	if result.Links[1].ResourceID == result.Links[2].ResourceID {
		t.Error("повторные NAME: связки указывают на один Appellation")
	}
	if result.Links[1].TreePath != "records[0]/children[0]" ||
		result.Links[2].TreePath != "records[0]/children[1]" {
		t.Errorf("TreePath связок Appellation: %q и %q, ожидались records[0]/children[0] и records[0]/children[1]",
			result.Links[1].TreePath, result.Links[2].TreePath)
	}
}

// TestMapNamesNotSharedBetweenPersons — разные Person не разделяют
// Appellation: каждый Person ссылается по P1 только на свой Appellation;
// одинаковые значения имён у разных записей не объединяются
// (AGENTS.md §14.11).
func TestMapNamesNotSharedBetweenPersons(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1, nameNode("NAME", "Ivan /Petrov/")),
			indi("I2", "INDI", 4, nameNode("NAME", "Ivan /Petrov/")),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	apps := resourcesWithClass(result.Resources, uriClassAppellation)
	if len(apps) != 2 {
		t.Fatalf("ожидалось 2 Appellation, получено %d", len(apps))
	}

	// У каждого Person ровно одна ссылка P1, и ссылки всех Person
	// различны: Appellation не принадлежит нескольким Person. Связки на
	// Appellation пропускаются: P1 на Appellation не ожидается.
	seen := make(map[semantic.URI]bool, len(apps))
	for _, link := range result.Links {
		res := result.Resources[link.ResourceID]
		if !res.HasClass(uriClassPerson) {
			continue
		}
		p1 := res.Props(uriPropIsIdentifiedBy)
		if len(p1) != 1 {
			t.Fatalf("связка %s: ожидалось 1 значение P1, получено %d", link.TreePath, len(p1))
		}
		ref, ok := p1[0].(semantic.URI)
		if !ok {
			t.Fatalf("связка %s: P1 должно быть semantic.URI, получен %T", link.TreePath, p1[0])
		}
		if seen[ref] {
			t.Errorf("связка %s: Appellation %v разделяется между Person", link.TreePath, ref)
		}
		seen[ref] = true
		if !semantic.IsInternalRef(ref) {
			t.Errorf("связка %s: P1 = %v не является корректной внутренней ссылкой HDM", link.TreePath, ref)
		}
	}
	if len(seen) != len(apps) {
		t.Errorf("число ссылок P1 (%d) не равно числу Appellation (%d)", len(seen), len(apps))
	}
}

// TestMapGraphConsumableByProjectPerson — интеграционная проверка
// (DEV-007 §8.2): ресурсы импортёра совместимы с доменной проекцией
// ProjectPerson — Person из Map проецируется через InMemoryResolver,
// имена извлекаются через P1/P190 в исходном порядке и с точными
// значениями.
func TestMapGraphConsumableByProjectPerson(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1,
				nameNode("NAME", "Иван /Петров/"),
				nameNode("NAME", "Petr Petrov"),
			),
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

	personRes := result.Resources[result.Links[0].ResourceID]
	person, projErr := domain.ProjectPerson(personRes, profile.Base(), resolver)
	if projErr != nil {
		t.Fatalf("ProjectPerson: %v", projErr)
	}

	names := person.Names()
	want := []string{"Иван /Петров/", "Petr Petrov"}
	if len(names) != len(want) {
		t.Fatalf("ожидалось %d имён, получено %d", len(want), len(names))
	}
	for i, app := range names {
		if app.Value() != want[i] {
			t.Errorf("Names()[%d] = %q, ожидалось %q", i, app.Value(), want[i])
		}
		if app.ID().IsZero() {
			t.Errorf("Names()[%d]: нулевой ID Appellation", i)
		}
	}
}

// TestMapBirthCreatesBirthEvent — узел BIRT порождает ресурс события
// рождения (спецификация §5.4.1): двойной класс E67 Birth + E5 Event,
// свойство P98 «событие → Person» на событии и обратное свойство P98i
// «Person → событие» на Person (оба направления, Q-DEV007-4).
func TestMapBirthCreatesBirthEvent(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1,
				nameNode("NAME", "Ivan /Petrov/"),
				eventNode("BIRT"),
			),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Resources) != 3 {
		t.Fatalf("ожидалось 3 ресурса (Person + Appellation + Birth), получено %d", len(result.Resources))
	}
	if len(result.Links) != 3 {
		t.Fatalf("ожидалось 3 связки, получено %d", len(result.Links))
	}
	eventID := checkEventResource(t, result, uriClassBirth, uriPropBroughtIntoLife, uriPropWasBorn)
	if result.Links[2].ResourceID != eventID {
		t.Errorf("третья связка указывает на %v, ожидалось событие %v", result.Links[2].ResourceID, eventID)
	}
}

// TestMapDeathCreatesDeathEvent — узел DEAT порождает ресурс события
// смерти (спецификация §5.4.1): двойной класс E69 Death + E5 Event,
// свойство P100 «событие → Person» на событии и обратное свойство
// P100i «Person → событие» на Person. Смерть не «переодевается»
// в рождение.
func TestMapDeathCreatesDeathEvent(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1,
				nameNode("NAME", "Ivan /Petrov/"),
				eventNode("DEAT",
					gedcom.Node{Level: 2, Tag: "DATE", Value: "1 JAN 1901", Line: 3},
				),
			),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Resources) != 3 {
		t.Fatalf("ожидалось 3 ресурса (Person + Appellation + Death), получено %d", len(result.Resources))
	}
	eventID := checkEventResource(t, result, uriClassDeath, uriPropWasDeathOf, uriPropDiedIn)
	event := result.Resources[eventID]
	if event.HasClass(uriClassBirth) {
		t.Error("событие смерти не должно содержать класс E67 Birth")
	}
	person := result.Resources[result.Links[0].ResourceID]
	if terms := person.Props(uriPropWasBorn); len(terms) != 0 {
		t.Errorf("у Person без BIRT не ожидается P98i, получено %d значений", len(terms))
	}
}

// TestEventPropertyURIsCanonical — точные канонические строки URI
// свойств P98/P100 и обратных P98i/P100i по официальной декларации
// CIDOC CRM 7.1.3
// (https://cidoc-crm.org/html/cidoc_crm_v7.1.3.html).
// Литералы здесь заданы намеренно независимо от зеркальных констант:
// если mapper.go и mapper_test.go совпадут в ошибке, остальные тесты
// этого не заметят — сравнение с официальными строками выявит расхождение.
func TestEventPropertyURIsCanonical(t *testing.T) {
	const (
		canonicalP98   = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P98_brought_into_life")
		canonicalP100  = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P100_was_death_of")
		canonicalP98i  = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P98i_was_born")
		canonicalP100i = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P100i_died_in")
	)

	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1,
				eventNode("BIRT"),
				eventNode("DEAT"),
			),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Resources) != 3 {
		t.Fatalf("ожидалось 3 ресурса (Person + Birth + Death), получено %d", len(result.Resources))
	}

	births := resourcesWithClass(result.Resources, uriClassBirth)
	if len(births) != 1 {
		t.Fatalf("ожидался 1 ресурс с классом E67 Birth, получено %d", len(births))
	}
	deaths := resourcesWithClass(result.Resources, uriClassDeath)
	if len(deaths) != 1 {
		t.Fatalf("ожидался 1 ресурс с классом E69 Death, получено %d", len(deaths))
	}

	birth := result.Resources[births[0]]
	death := result.Resources[deaths[0]]
	if got := birth.Props(canonicalP98); len(got) != 1 {
		t.Errorf("ресурс события E67 Birth: ожидалось ровно 1 значение канонического P98_brought_into_life, получено %d", len(got))
	}
	if got := death.Props(canonicalP100); len(got) != 1 {
		t.Errorf("ресурс события E69 Death: ожидалось ровно 1 значение канонического P100_was_death_of, получено %d", len(got))
	}

	person := result.Resources[result.Links[0].ResourceID]
	p98i := person.Props(canonicalP98i)
	if len(p98i) != 1 {
		t.Fatalf("ожидалось 1 значение канонического P98i_was_born на Person, получено %d", len(p98i))
	}
	if ref, ok := p98i[0].(semantic.URI); !ok || ref != semantic.NewURIRef(births[0]) {
		t.Errorf("значение канонического P98i_was_born не является ссылкой на событие рождения: %v (%T)", p98i[0], p98i[0])
	}
	p100i := person.Props(canonicalP100i)
	if len(p100i) != 1 {
		t.Fatalf("ожидалось 1 значение канонического P100i_died_in на Person, получено %d", len(p100i))
	}
	if ref, ok := p100i[0].(semantic.URI); !ok || ref != semantic.NewURIRef(deaths[0]) {
		t.Errorf("значение канонического P100i_died_in не является ссылкой на событие смерти: %v (%T)", p100i[0], p100i[0])
	}
}

// TestMapEventTagsCaseInsensitive — теги событий распознаются
// регистронезависимо (GEDCOM 5.5.1): birt и DeAt дают те же проекции,
// что BIRT и DEAT.
func TestMapEventTagsCaseInsensitive(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1,
				eventNode("birt"),
				eventNode("DeAt"),
			),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Resources) != 3 || len(result.Links) != 3 {
		t.Fatalf("ожидалось 3 ресурса и 3 связки, получено %d и %d", len(result.Resources), len(result.Links))
	}
	if births := resourcesWithClass(result.Resources, uriClassBirth); len(births) != 1 {
		t.Errorf("ожидался 1 ресурс E67 Birth (тег birt), получено %d", len(births))
	}
	if deaths := resourcesWithClass(result.Resources, uriClassDeath); len(deaths) != 1 {
		t.Errorf("ожидался 1 ресурс E69 Death (тег DeAt), получено %d", len(deaths))
	}
	person := result.Resources[result.Links[0].ResourceID]
	if got := len(person.Props(uriPropWasBorn)); got != 1 {
		t.Errorf("ожидалось 1 значение P98i (тег birt), получено %d", got)
	}
	if got := len(person.Props(uriPropDiedIn)); got != 1 {
		t.Errorf("ожидалось 1 значение P100i (тег DeAt), получено %d", got)
	}
}

// TestMapEventOrderInterleavedWithNames — порядок связок и значений
// свойств на Person совпадает с порядком узлов в исходном дереве:
// события чередуются с Appellation в порядке record.Children
// (DEV-007 §5.4; спецификация §5.2, §5.4.1).
func TestMapEventOrderInterleavedWithNames(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1,
				nameNode("NAME", "Alpha /A/"), // children[0]
				eventNode("BIRT"),             // children[1]
				eventNode("DEAT"),             // children[2]
				nameNode("NAME", "Beta /B/"),  // children[3]
			),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Resources) != 5 || len(result.Links) != 5 {
		t.Fatalf("ожидалось 5 ресурсов и 5 связок, получено %d и %d", len(result.Resources), len(result.Links))
	}

	// Связки следуют порядку узлов record.Children: Person,
	// Appellation, Birth, Death, Appellation (DEV-007 §5.4).
	wantPaths := []string{
		"records[0]",
		"records[0]/children[0]",
		"records[0]/children[1]",
		"records[0]/children[2]",
		"records[0]/children[3]",
	}
	wantClasses := []semantic.URI{
		uriClassPerson, uriClassAppellation, uriClassBirth, uriClassDeath, uriClassAppellation,
	}
	for i, link := range result.Links {
		if link.TreePath != wantPaths[i] {
			t.Errorf("связка %d: TreePath = %q, ожидался %q", i, link.TreePath, wantPaths[i])
		}
		if res := result.Resources[link.ResourceID]; res == nil || !res.HasClass(wantClasses[i]) {
			t.Errorf("связка %d: ресурс не содержит класс %v", i, wantClasses[i])
		}
	}

	// Порядок значений свойств на Person совпадает с порядком узлов:
	// P1 — по порядку NAME, P98i/P100i — по порядку событий (Props
	// возвращает значения в порядке вставки).
	person := result.Resources[result.Links[0].ResourceID]
	p1 := person.Props(uriPropIsIdentifiedBy)
	if len(p1) != 2 {
		t.Fatalf("ожидалось 2 значения P1, получено %d", len(p1))
	}
	if ref, ok := p1[0].(semantic.URI); !ok || ref != semantic.NewURIRef(result.Links[1].ResourceID) {
		t.Errorf("P1[0] = %v, ожидалась ссылка на Appellation из связки 1", p1[0])
	}
	if ref, ok := p1[1].(semantic.URI); !ok || ref != semantic.NewURIRef(result.Links[4].ResourceID) {
		t.Errorf("P1[1] = %v, ожидалась ссылка на Appellation из связки 4", p1[1])
	}
	if got := singleRef(t, person, uriPropWasBorn); got != semantic.NewURIRef(result.Links[2].ResourceID) {
		t.Errorf("P98i = %v, ожидалась ссылка на событие из связки 2", got)
	}
	if got := singleRef(t, person, uriPropDiedIn); got != semantic.NewURIRef(result.Links[3].ResourceID) {
		t.Errorf("P100i = %v, ожидалась ссылка на событие из связки 3", got)
	}
}

// TestMapMultipleBirthsCreateSeparateEvents — несколько BIRT у одного
// INDI (аномалия исходных данных): каждый узел создаёт свой ресурс и
// связки, ничего не отбрасывается (спецификация §5.4.1;
// AGENTS.md §14.11 — слияние запрещено).
func TestMapMultipleBirthsCreateSeparateEvents(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1,
				eventNode("BIRT", gedcom.Node{Level: 2, Tag: "DATE", Value: "12 OCT 1837", Line: 3}),
				eventNode("BIRT", gedcom.Node{Level: 2, Tag: "DATE", Value: "13 OCT 1837", Line: 5}),
			),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Resources) != 3 || len(result.Links) != 3 {
		t.Fatalf("ожидалось 3 ресурса и 3 связки, получено %d и %d", len(result.Resources), len(result.Links))
	}
	births := resourcesWithClass(result.Resources, uriClassBirth)
	if len(births) != 2 {
		t.Fatalf("ожидалось 2 ресурса E67 Birth (слияние повторов?), получено %d", len(births))
	}
	if births[0] == births[1] {
		t.Fatal("оба BIRT-узла получили один ресурс")
	}

	// На Person два значения P98i в порядке узлов; обе ссылки ведут
	// на различные события.
	person := result.Resources[result.Links[0].ResourceID]
	p98i := person.Props(uriPropWasBorn)
	if len(p98i) != 2 {
		t.Fatalf("ожидалось 2 значения P98i, получено %d", len(p98i))
	}
	for i, term := range p98i {
		ref, ok := term.(semantic.URI)
		if !ok {
			t.Fatalf("P98i[%d]: значение должно быть semantic.URI, получен %T", i, term)
		}
		if ref != semantic.NewURIRef(result.Links[i+1].ResourceID) {
			t.Errorf("P98i[%d] = %v, ожидалась ссылка на событие из связки %d (порядок)", i, ref, i+1)
		}
	}
	if result.Links[1].TreePath != "records[0]/children[0]" ||
		result.Links[2].TreePath != "records[0]/children[1]" {
		t.Errorf("TreePath связок событий: %q и %q, ожидались records[0]/children[0] и records[0]/children[1]",
			result.Links[1].TreePath, result.Links[2].TreePath)
	}
}

// TestMapEventDetailNodesNotInterpreted — detail-узлы события (DATE,
// PLAC, AGE и прочие) не интерпретируются и не порождают ресурсов:
// у события ровно 2 класса и одно свойство P98; место события (P7),
// тип (P2/E61) и временной интервал не создаются (спецификация
// §5.4.1, §5.6, §6). Detail-узлы сохраняются в исходном дереве.
func TestMapEventDetailNodesNotInterpreted(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1,
				eventNode("BIRT",
					gedcom.Node{Level: 2, Tag: "DATE", Value: "12 OCT 1837", Line: 3},
					gedcom.Node{Level: 2, Tag: "PLAC", Value: "Moscow", Line: 4},
					gedcom.Node{Level: 2, Tag: "AGE", Value: "21", Line: 5},
				),
			),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	// Только Person и событие: DATE, PLAC и AGE ресурсов не порождают.
	if len(result.Resources) != 2 {
		t.Fatalf("ожидалось 2 ресурса (Person + событие), получено %d", len(result.Resources))
	}
	births := resourcesWithClass(result.Resources, uriClassBirth)
	if len(births) != 1 {
		t.Fatalf("ожидался 1 ресурс E67 Birth, получено %d", len(births))
	}
	event := result.Resources[births[0]]
	if got := len(event.Classes()); got != 2 {
		t.Errorf("ожидалось 2 класса события (E67 + E5), получено %d", got)
	}
	if got := len(event.Props(uriPropBroughtIntoLife)); got != 1 {
		t.Errorf("ожидалось 1 значение P98, получено %d", got)
	}

	// Исходное дерево не изменено: detail-узлы остались у BIRT-узла
	// со своими значениями (спецификация §5.4.1: сохранение
	// исходного содержимого).
	birt := doc.Records[0].Children[0]
	if len(birt.Children) != 3 {
		t.Fatalf("detail-узлы BIRT потеряны: получено %d", len(birt.Children))
	}
	for i, want := range []string{"12 OCT 1837", "Moscow", "21"} {
		if got := birt.Children[i].Value; got != want {
			t.Errorf("detail-узел BIRT[%d] = %q, ожидалось %q", i, got, want)
		}
	}
}

// TestMapEventNodeLevelNotOneNotMapped — узел с уровнем ≠ 1 не является
// прямым дочерним узлом level-0 записи и не отображается: BIRT
// уровнем 2 ресурса события не создаёт.
func TestMapEventNodeLevelNotOneNotMapped(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1,
				gedcom.Node{Level: 2, Tag: "BIRT", Line: 2}, // уровень ≠ 1
			),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Resources) != 1 || len(result.Links) != 1 {
		t.Fatalf("ожидался 1 ресурс и 1 связка (Person), получено %d и %d", len(result.Resources), len(result.Links))
	}
	person := result.Resources[result.Links[0].ResourceID]
	if terms := person.Props(uriPropWasBorn); len(terms) != 0 {
		t.Errorf("BIRT уровнем ≠ 1 не отображается, P98i не ожидается, получено %d значений", len(terms))
	}
}

// TestMapEventUnderFAMNotMapped — узел события внутри не-INDI записи
// (FAM) не отображается: в данной итерации отображаются только
// дочерние узлы level-0 записей INDI (спецификация §5.1; события FAM —
// последующие итерации, §5.4.2).
func TestMapEventUnderFAMNotMapped(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			{
				Level: 0, Tag: "FAM", XRef: "F1", Line: 1,
				Children: []gedcom.Node{{Level: 1, Tag: "BIRT", Line: 2}},
			},
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Resources) != 0 || len(result.Links) != 0 {
		t.Errorf("ожидалось 0 ресурсов и 0 связок для FAM, получено %d и %d",
			len(result.Resources), len(result.Links))
	}
}

// TestMapPersonWithoutEventHasNoP98i — отсутствие BIRT/DEAT-узлов
// оставляет Person без P98i/P100i: события не выдумываются
// (спецификация §5.4.1: основание для события — структура события
// в исходном дереве).
func TestMapPersonWithoutEventHasNoP98i(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1, nameNode("NAME", "Ivan /Petrov/")),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	person := result.Resources[result.Links[0].ResourceID]
	if terms := person.Props(uriPropWasBorn); len(terms) != 0 {
		t.Errorf("без BIRT-узлов P98i не ожидается, получено %d значений", len(terms))
	}
	if terms := person.Props(uriPropDiedIn); len(terms) != 0 {
		t.Errorf("без DEAT-узлов P100i не ожидается, получено %d значений", len(terms))
	}
}

// TestMapEventsNotSharedBetweenPersons — разные Person не разделяют
// события: каждый BIRT-узел создаёт событие, связанное свойством P98
// только со своим владельцем (AGENTS.md §14.11).
func TestMapEventsNotSharedBetweenPersons(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1, eventNode("BIRT")),
			indi("I2", "INDI", 4, eventNode("BIRT")),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Resources) != 4 {
		t.Fatalf("ожидалось 4 ресурса (2 Person + 2 события), получено %d", len(result.Resources))
	}
	births := resourcesWithClass(result.Resources, uriClassBirth)
	if len(births) != 2 {
		t.Fatalf("ожидалось 2 ресурса E67 Birth, получено %d", len(births))
	}
	if births[0] == births[1] {
		t.Fatal("оба Person разделяют одно событие рождения")
	}

	// Раскладка связок: [0] Person I1, [1] Birth I1, [2] Person I2,
	// [3] Birth I2. События не смешиваются между записями.
	for _, idx := range []int{0, 2} {
		person := result.Resources[result.Links[idx].ResourceID]
		eventRes := result.Resources[result.Links[idx+1].ResourceID]
		if got := singleRef(t, eventRes, uriPropBroughtIntoLife); got != semantic.NewURIRef(person.ID()) {
			t.Errorf("связка %d: P98 события ведёт не на своего владельца", idx)
		}
		if got := singleRef(t, person, uriPropWasBorn); got != semantic.NewURIRef(eventRes.ID()) {
			t.Errorf("связка %d: P98i Person ведёт не на своё событие", idx)
		}
	}
}

// TestMapMultipleBirthsExceedPersonProjection — ограничение минимальной
// проекции (спецификация §5.4.1, DEV-005 §6.3): при нескольких BIRT у
// одного INDI маппер создаёт все события (данные не теряются), но поле
// события рождения в модели проекции Person одиночное — ProjectPerson
// отклоняет Person с несколькими значениями P98i ошибкой CodeInvalid
// (молчаливый выбор первого значения не допускается).
func TestMapMultipleBirthsExceedPersonProjection(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1,
				eventNode("BIRT"),
				eventNode("BIRT"),
			),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}
	if len(result.Resources) != 3 {
		t.Fatalf("ожидалось 3 ресурса (Person + 2 события), получено %d", len(result.Resources))
	}

	resolver := resolverFrom(t, result.Resources)

	personRes := result.Resources[result.Links[0].ResourceID]
	_, projErr := domain.ProjectPerson(personRes, profile.Base(), resolver)
	if projErr == nil {
		t.Fatal("ожидалась ошибка ProjectPerson при нескольких значениях P98i")
	}
	if !domainerrors.IsCode(projErr, domainerrors.CodeInvalid) {
		t.Errorf("код ошибки = %v, ожидался CodeInvalid", projErr)
	}
}

// TestMapGraphConsumableByProjectPersonWithEvents — интеграционная
// проверка (DEV-007 §8.2, DEV-008 S1.2.3): ресурсы событий импортёра
// совместимы с доменными проекциями — Person из Map проецируется с
// ссылками BirthEvent/DeathEvent на созданные события, а ресурс
// события проецируется через ProjectEvent (двойного класса E67+E5
// достаточно: проекция требует класс E5 Event). DATE/PLAC не
// интерпретируются: у события нет типов (P2) и временного интервала
// (P4).
func TestMapGraphConsumableByProjectPersonWithEvents(t *testing.T) {
	doc := &gedcom.Document{
		Records: []gedcom.Node{
			indi("I1", "INDI", 1,
				nameNode("NAME", "Иван /Петров/"),
				eventNode("BIRT",
					gedcom.Node{Level: 2, Tag: "DATE", Value: "12 OCT 1837", Line: 3},
					gedcom.Node{Level: 2, Tag: "PLAC", Value: "Москва", Line: 4},
				),
				eventNode("DEAT"),
			),
		},
	}

	result, err := (importer.Mapper{}).Map(doc)
	if err != nil {
		t.Fatalf("Map: неожиданная ошибка: %v", err)
	}

	resolver := resolverFrom(t, result.Resources)

	personRes := result.Resources[result.Links[0].ResourceID]
	person, projErr := domain.ProjectPerson(personRes, profile.Base(), resolver)
	if projErr != nil {
		t.Fatalf("ProjectPerson: %v", projErr)
	}

	births := resourcesWithClass(result.Resources, uriClassBirth)
	deaths := resourcesWithClass(result.Resources, uriClassDeath)
	if len(births) != 1 || len(deaths) != 1 {
		t.Fatalf("ожидалось по 1 событию Birth/Death, получено %d и %d", len(births), len(deaths))
	}
	birth := person.BirthEvent()
	if birth == nil || birth.ID() != births[0] {
		t.Errorf("BirthEvent() = %v, ожидалась ссылка на событие %v", birth, births[0])
	}
	death := person.DeathEvent()
	if death == nil || death.ID() != deaths[0] {
		t.Errorf("DeathEvent() = %v, ожидалась ссылка на событие %v", death, deaths[0])
	}

	// Ресурс события проецируется через ProjectEvent: двойной класс
	// E67+E5 достаточен (требуется класс E5 Event).
	eventProj, projErr := domain.ProjectEvent(result.Resources[births[0]], profile.Base(), resolver)
	if projErr != nil {
		t.Fatalf("ProjectEvent: %v", projErr)
	}
	if eventProj.ID() != births[0] {
		t.Errorf("ProjectEvent().ID() = %v, ожидалось %v", eventProj.ID(), births[0])
	}
	if got := len(eventProj.Types()); got != 0 {
		t.Errorf("ожидалось 0 типов события, получено %d", got)
	}
	if eventProj.TimeSpan() != nil {
		t.Error("ожидался nil временного интервала (DATE не интерпретируется)")
	}
	if got := len(eventProj.Participants()); got != 0 {
		t.Errorf("ожидалось 0 участников, получено %d", got)
	}
}
