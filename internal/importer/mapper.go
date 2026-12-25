package importer

import (
	"fmt"
	"strings"

	"github.com/Nemo08/hdm/internal/diagnostics"
	"github.com/Nemo08/hdm/internal/domain/domainerrors"
	"github.com/Nemo08/hdm/internal/domain/identity"
	"github.com/Nemo08/hdm/internal/domain/semantic"
	"github.com/Nemo08/hdm/internal/gedcom"
)

// uriClassPerson — официальный URI класса E21 Person (CIDOC CRM 7.1.3,
// ADR-0001). Константа приватная: экспортируемый реестр URI контрактом не
// требуется; проекции домена используют собственные приватные константы
// того же назначения (internal/domain/person_projector.go).
const uriClassPerson = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E21_Person")

// tagINDI — тег level-0 записи индивидуала. Теги GEDCOM 5.5.1
// регистронезависимы, а Node.Tag хранит регистр как в файле, поэтому
// сравнение тега выполняется регистронезависимо (strings.EqualFold).
const tagINDI = "INDI"

// Официальные URI проекции NAME (CIDOC CRM 7.1.3, ADR-0001;
// спецификация §5.2): класс E41 Appellation, свойство связи
// P1 "is identified by" (Person → Appellation) и свойство значения
// P190 "has symbolic content" (Appellation → Literal).
const (
	uriClassAppellation    = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E41_Appellation")
	uriPropIsIdentifiedBy  = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P1_is_identified_by")
	uriPropSymbolicContent = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P190_has_symbolic_content")
)

// tagNAME — тег узла личного имени (прямой дочерний узел INDI,
// уровень 1). Сравнение регистронезависимо (см. tagINDI).
const tagNAME = "NAME"

// Официальные URI проекции событий BIRT/DEAT (CIDOC CRM 7.1.3;
// спецификация §5.4.1): классы E67 Birth и E69 Death
// (подклассы E5 Event), свойства связи P98 "brought into life
// (was born)" (E67 → Person) и P100 "was death of (died in)"
// (E69 → Person) и их обратные свойства P98i "was born" /
// P100i "died in" (Person → событие). Оба направления создаёт
// маппер (решение архитектора Q-DEV007-4, DEV-007 §2.3, §10):
// проекция ProjectPerson извлекает событие по обратным свойствам.
//
// Фрагменты URI взяты из официальной декларации CIDOC CRM 7.1.3
// (https://cidoc-crm.org/html/cidoc_crm_v7.1.3.html): метка свойства
// содержит синоним в скобках («brought into life (was born)»), но
// URI-фрагмент использует только основную часть метки —
// P98_brought_into_life и P100_was_death_of. Обратные фрагменты
// P98i_was_born и P100i_died_in совпадают с константами
// internal/domain/person_projector.go. Точные канонические строки
// утверждаются тестом TestEventPropertyURIsCanonical (mapper_test.go).
const (
	uriClassEvent          = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E5_Event")
	uriClassBirth          = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E67_Birth")
	uriClassDeath          = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/E69_Death")
	uriPropBroughtIntoLife = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P98_brought_into_life")
	uriPropWasDeathOf      = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P100_was_death_of")
	uriPropWasBorn         = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P98i_was_born")
	uriPropDiedIn          = semantic.URI("http://www.cidoc-crm.org/cidoc-crm/P100i_died_in")
)

// tagBIRT, tagDEAT — теги узлов событий рождения и смерти (прямые
// дочерние узлы INDI, уровень 1; спецификация §5.4.1). Сравнение
// регистронезависимо (см. tagINDI).
const (
	tagBIRT = "BIRT"
	tagDEAT = "DEAT"
)

// eventProjection — параметры проекции узла события (спецификация
// §5.4.1): класс события (E67 Birth / E69 Death) и парные свойства
// «событие → Person» (P98/P100 на ресурсе события) и
// «Person → событие» (P98i/P100i на Person).
type eventProjection struct {
	class        semantic.URI
	propOnEvent  semantic.URI
	propOnPerson semantic.URI
}

// Проекция для узлов BIRT и DEAT (спецификация §5.4.1).
var (
	birthProjection = eventProjection{
		class:        uriClassBirth,
		propOnEvent:  uriPropBroughtIntoLife,
		propOnPerson: uriPropWasBorn,
	}
	deathProjection = eventProjection{
		class:        uriClassDeath,
		propOnEvent:  uriPropWasDeathOf,
		propOnPerson: uriPropDiedIn,
	}
)

// Mapper — семантическое преобразование исходного дерева GEDCOM в ресурсы
// Semantic Layer по правилам спецификации отображения (DEV-007 §7.2).
//
// Mapper не использует профиль поддержки: уровень поддержки не ограничивает
// содержимое Semantic Layer (DEV-006 §3.3). Регистрация созданных ресурсов
// в резолвере — зона use case (ImportService, DEV-007 §7.2, §7.4): Map
// только возвращает ресурсы через MapResult.Resources.
type Mapper struct{}

// MapResult — вывод маппера (DEV-007 §7.2): ресурсы CRM-графа,
// provenance-связки «исходная запись ↔ ресурс» и диагностика.
//
// Маппер пока не порождает диагностику (набор категорий 3/6/7 —
// последующие итерации S1.2), поэтому Diagnostics равен nil. Links —
// пустой срез, если отображаемых записей нет.
type MapResult struct {
	// Resources — созданные ресурсы по внутренним идентификаторам HDM
	// (UUIDv7, DEV-003 §3.5.1). XREF исходной записи не является
	// внутренним ID (спецификация §4.2). Включает ресурсы level-0
	// записей (INDI → E21 Person) и порождённые ими дочерние ресурсы
	// (NAME → E41 Appellation, спецификация §5.2; BIRT/DEAT → ресурсы
	// событий, спецификация §5.4.1).
	Resources map[identity.ID]*semantic.Resource
	// Links — provenance-связки «исходная запись ↔ ресурс» (DEV-007 §5.4):
	// по одной связке на каждый созданный ресурс. Порядок детерминирован:
	// для каждой записи INDI — связка Person, затем связки ресурсов
	// дочерних узлов (NAME, BIRT/DEAT) в порядке узлов record.Children.
	Links []RecordLink
	// Diagnostics — диагностика маппера (категории 3, 6, 7; DEV-007 §7.3).
	Diagnostics []diagnostics.Item
}

// RecordLink — связка provenance «исходная запись GEDCOM ↔ созданный
// HDM-ресурс» (DEV-007 §5.4; спецификация §4.3). Отдельный объект, а не
// поле Resource. Correspondence вместо RecordLink не вводится: это разные
// уровни модели.
//
// Связка создаётся на каждый созданный ресурс (DEV-007 §5.4): для
// level-0 записи INDI и для каждого ресурса, порождённого её дочерним
// узлом (E41 Appellation из NAME, ресурс события из BIRT/DEAT).
// TreePath дочерней связки указывает на опорный узел; семантические
// связи CRM-графа (P1, P98/P100) описывают семантику и не заменяют
// provenance-связку.
type RecordLink struct {
	// ImportID — идентификатор события импорта (DEV-007 §5.3–§5.4).
	// Присваивается use case (ImportService); маппер оставляет поле
	// нулевым.
	ImportID identity.ID
	// XRef — XREF_ID исходной level-0 записи без обрамляющих @ (спецификация
	// §4.5); пуст для записей без XREF. У связок ресурсов дочерних узлов —
	// XREF записи-родителя.
	XRef string
	// TreePath — путь к опорному узлу в исходном дереве (DEV-007 §6.1):
	// «records[N]» — позиция level-0 записи в Document.Records;
	// «records[N]/children[M]» — M-й дочерний узел N-й записи (опорный
	// узел ресурса, созданного из этого узла, например NAME, BIRT).
	TreePath string
	// RecordTag — тег level-0 записи как в файле (регистр сохранён).
	RecordTag string
	// ResourceID — UUIDv7 созданного ресурса (DEV-003 §3.5.1).
	ResourceID identity.ID
}

// Map выполняет семантическое отображение исходного дерева (DEV-007 §7.2).
//
// Document не изменяет (спецификация §5.0, §7.5): исходное дерево
// остаётся собственностью вызывающей стороны и сохраняется полностью.
// Отображаются level-0 записи INDI → E21 Person (спецификация §5.1),
// их прямые дочерние узлы NAME → E41 Appellation со связью P1 и
// значением P190 (спецификация §5.2) и прямые дочерние узлы BIRT/DEAT
// → ресурсы событий с двойными классами E67+E5 / E69+E5 и свойствами
// P98/P98i / P100/P100i (спецификация §5.4.1). По одному ресурсу на
// запись/узел, слияние объектов запрещено (AGENTS.md §14.11); FAM и
// родительские связи пока не отображаются (последующие итерации S1.2).
//
// Provenance: по одной связке Links на каждый созданный ресурс; для
// ресурсов, порождённых дочерними узлами, TreePath указывает на
// опорный узел (DEV-007 §5.4).
//
// Ошибка — внутренняя несогласованность (nil Document, сбой генерации
// UUIDv7, некорректный CRM-терм); исходное дерево при этом не теряется.
// Правило непрерывности спецификации §7.5 (сбой проекции ≠ потеря
// данных) будет дополнено диагностикой категорий 3/6/7 в последующих
// итерациях S1.2.
func (m Mapper) Map(doc *gedcom.Document) (MapResult, error) {
	if doc == nil {
		return MapResult{}, domainerrors.New(domainerrors.CodeInvalid, "importer: Map: Document не может быть nil")
	}

	result := MapResult{
		Resources: make(map[identity.ID]*semantic.Resource),
	}
	links := make([]RecordLink, 0, len(doc.Records))

	for i, record := range doc.Records {
		if !isINDIRecord(record) {
			continue
		}
		res, err := semantic.New()
		if err != nil {
			return MapResult{}, domainerrors.Wrap(err, domainerrors.CodeInternal, "importer: создание ресурса E21 Person")
		}
		if err := res.AddClass(uriClassPerson); err != nil {
			return MapResult{}, domainerrors.Wrap(err, domainerrors.CodeInternal, "importer: назначение класса E21 Person")
		}
		id := res.ID()
		result.Resources[id] = &res
		// Порядок связок детерминирован (DEV-007 §5.4): сначала связка
		// Person, затем связки ресурсов дочерних узлов (NAME, BIRT/DEAT)
		// в порядке узлов record.Children.
		childLinks, err := mapChildren(&res, record, i, result.Resources)
		if err != nil {
			return MapResult{}, err
		}
		links = append(links, RecordLink{
			XRef:       record.XRef,
			TreePath:   fmt.Sprintf("records[%d]", i),
			RecordTag:  record.Tag,
			ResourceID: id,
		})
		links = append(links, childLinks...)
	}
	result.Links = links

	return result, nil
}

// isINDIRecord — корректная level-0 запись INDI: уровень 0 и тег INDI
// (регистронезависимо). Узлы с маркерами аномалий не отсеиваются:
// аномалии — зона диагностики (категория 6), маппер диагностику пока не
// порождает; запись в любом случае сохраняется в исходном дереве.
func isINDIRecord(n gedcom.Node) bool {
	return n.Level == 0 && strings.EqualFold(n.Tag, tagINDI)
}

// mapChildren отображает прямые дочерние узлы записи INDI в ресурсы в
// порядке их следования в исходном дереве (спецификация §5.2, §5.4.1):
// NAME → E41 Appellation, BIRT/DEAT → ресурсы событий. Каждый
// отображённый узел порождает одну связку RecordLink; неотображённые
// узлы связок не получают и остаются в исходном дереве (DEV-007 §5.4).
//
// Единый проход по record.Children обеспечивает детерминированный
// порядок: связки Links следуют порядку узлов, а значения свойств на
// Person (P1, P98i, P100i) — порядку вставки соответствующих узлов.
func mapChildren(person *semantic.Resource, record gedcom.Node, recordIndex int,
	resources map[identity.ID]*semantic.Resource,
) ([]RecordLink, error) {
	links := make([]RecordLink, 0, len(record.Children))
	for j, child := range record.Children {
		link, mapped, err := mapChild(person, child, j, record, recordIndex, resources)
		if err != nil {
			return nil, err
		}
		if mapped {
			links = append(links, link)
		}
	}
	return links, nil
}

// mapChild отображает один прямой дочерний узел записи INDI в ресурс:
// NAME → E41 Appellation (спецификация §5.2), BIRT/DEAT → ресурс
// события (спецификация §5.4.1). Возвращает связку и true, если узел
// отображён; для типов узлов, не отображаемых в данной итерации
// (прочие теги событий и т.п.), — нулевую связку и false: узел
// остаётся в исходном дереве (DEV-007 §5.4). Ошибка — внутренняя
// несогласованность; исходное дерево при этом не теряется.
func mapChild(person *semantic.Resource, child gedcom.Node, childIndex int,
	record gedcom.Node, recordIndex int,
	resources map[identity.ID]*semantic.Resource,
) (RecordLink, bool, error) {
	if isNameNode(child) {
		link, err := mapNameNode(person, child, childIndex, record, recordIndex, resources)
		if err != nil {
			return RecordLink{}, false, err
		}
		return link, true, nil
	}
	if proj, ok := eventProjectionFor(child); ok {
		link, err := mapEventNode(person, childIndex, record, recordIndex, resources, proj)
		if err != nil {
			return RecordLink{}, false, err
		}
		return link, true, nil
	}
	return RecordLink{}, false, nil
}

// mapNameNode отображает дочерний узел NAME в ресурс E41 Appellation
// (спецификация §5.2): строка имени сохраняется как есть, без
// нормализации и разложения на части (слэши не интерпретируются);
// TYPE, GIVN, SURN и прочие дочерние конструкции NAME не разбираются.
// Связь Person → Appellation выражается свойством P1 "is identified
// by" (внутренняя ссылка HDM), значение имени — свойством P190
// "has symbolic content" (Literal без datatype: GEDCOM не поставляет
// тип строки, и выдумывать его маппер не вправе).
//
// Повторные NAME (в том числе с одинаковым значением) дают отдельные
// ресурсы без слияния (AGENTS.md §14.11).
func mapNameNode(person *semantic.Resource, child gedcom.Node, childIndex int,
	record gedcom.Node, recordIndex int,
	resources map[identity.ID]*semantic.Resource,
) (RecordLink, error) {
	app, err := semantic.New()
	if err != nil {
		return RecordLink{}, domainerrors.Wrap(err, domainerrors.CodeInternal,
			"importer: создание ресурса E41 Appellation")
	}
	if err := app.AddClass(uriClassAppellation); err != nil {
		return RecordLink{}, domainerrors.Wrap(err, domainerrors.CodeInternal,
			"importer: назначение класса E41 Appellation")
	}
	lit, err := semantic.NewLiteral(child.Value, "", "")
	if err != nil {
		return RecordLink{}, domainerrors.Wrap(err, domainerrors.CodeInternal,
			"importer: создание литерала P190")
	}
	if err := app.AddProp(uriPropSymbolicContent, lit); err != nil {
		return RecordLink{}, domainerrors.Wrap(err, domainerrors.CodeInternal,
			"importer: добавление свойства P190")
	}
	resources[app.ID()] = &app
	if err := person.AddProp(uriPropIsIdentifiedBy, semantic.NewURIRef(app.ID())); err != nil {
		return RecordLink{}, domainerrors.Wrap(err, domainerrors.CodeInternal,
			"importer: добавление свойства P1")
	}
	return childLink(record, recordIndex, childIndex, app.ID()), nil
}

// mapEventNode отображает дочерний узел события BIRT/DEAT в ресурс
// события (спецификация §5.4.1): ресурсу присваиваются двойные классы
// (E67 Birth / E69 Death + E5 Event — проекция ProjectEvent требует
// класс E5 Event, а E67/E69 являются его подклассами), на ресурс
// события добавляется свойство P98/P100 «событие → владелец Person»
// (внутренняя ссылка HDM), на Person — обратное свойство P98i/P100i
// «Person → событие» (оба направления создаёт маппер, Q-DEV007-4).
//
// Detail-узлы события (DATE, PLAC, AGE и прочие) не интерпретируются
// и в ресурс события не переносятся: они сохраняются в исходном
// дереве (спецификация §5.4.1, §6). Наличие структуры события —
// достаточное основание для создания ресурса, даже без DATE/PLAC.
//
// Несколько BIRT/DEAT у одного INDI — аномалия исходных данных:
// каждый узел создаёт свой ресурс и связки, ничего не отбрасывается
// (спецификация §5.4.1; диагностика warning — последующая итерация).
func mapEventNode(person *semantic.Resource, childIndex int,
	record gedcom.Node, recordIndex int,
	resources map[identity.ID]*semantic.Resource,
	proj eventProjection,
) (RecordLink, error) {
	event, err := semantic.New()
	if err != nil {
		return RecordLink{}, domainerrors.Wrap(err, domainerrors.CodeInternal,
			"importer: создание ресурса события")
	}
	if err := event.AddClass(proj.class); err != nil {
		return RecordLink{}, domainerrors.Wrap(err, domainerrors.CodeInternal,
			"importer: назначение класса события")
	}
	if err := event.AddClass(uriClassEvent); err != nil {
		return RecordLink{}, domainerrors.Wrap(err, domainerrors.CodeInternal,
			"importer: назначение класса E5 Event")
	}
	if err := event.AddProp(proj.propOnEvent, semantic.NewURIRef(person.ID())); err != nil {
		return RecordLink{}, domainerrors.Wrap(err, domainerrors.CodeInternal,
			"importer: добавление свойства события к Person")
	}
	resources[event.ID()] = &event
	if err := person.AddProp(proj.propOnPerson, semantic.NewURIRef(event.ID())); err != nil {
		return RecordLink{}, domainerrors.Wrap(err, domainerrors.CodeInternal,
			"importer: добавление обратного свойства Person к событию")
	}
	return childLink(record, recordIndex, childIndex, event.ID()), nil
}

// childLink строит provenance-связку для ресурса, порождённого
// дочерним узлом level-0 записи (DEV-007 §5.4): XRef и RecordTag —
// родительской level-0 записи, TreePath — путь к дочернему узлу в
// формате «records[N]/children[M]», где N — позиция записи в
// Document.Records, M — позиция узла в record.Children; ResourceID —
// созданный ресурс.
func childLink(record gedcom.Node, recordIndex, childIndex int, resourceID identity.ID) RecordLink {
	return RecordLink{
		XRef:       record.XRef,
		TreePath:   fmt.Sprintf("records[%d]/children[%d]", recordIndex, childIndex),
		RecordTag:  record.Tag,
		ResourceID: resourceID,
	}
}

// isNameNode — узел личного имени NAME: прямой дочерний узел level-0
// записи (уровень 1) и тег NAME (регистронезависимо). Узел с уровнем,
// отличным от 1, прямым дочерним узлом INDI не считается; аномалии
// структуры — зона диагностики (категория 6): узел с маркерами
// аномалий всё равно отображается и сохраняется в исходном дереве.
func isNameNode(n gedcom.Node) bool {
	return n.Level == 1 && strings.EqualFold(n.Tag, tagNAME)
}

// eventProjectionFor возвращает проекцию события для дочернего узла,
// если узел является событием BIRT или DEAT: прямой дочерний узел
// level-0 записи (уровень 1), тег регистронезависимо (см. isNameNode;
// аномалии узел не отсеивают). Для прочих узлов — нулевая проекция и
// false: такие узлы в данной итерации не отображаются (прочие теги
// событий INDI — последующие итерации S1.2).
func eventProjectionFor(n gedcom.Node) (eventProjection, bool) {
	if n.Level != 1 {
		return eventProjection{}, false
	}
	switch {
	case strings.EqualFold(n.Tag, tagBIRT):
		return birthProjection, true
	case strings.EqualFold(n.Tag, tagDEAT):
		return deathProjection, true
	default:
		return eventProjection{}, false
	}
}
