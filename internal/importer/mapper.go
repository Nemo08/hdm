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
	// (NAME → E41 Appellation, спецификация §5.2).
	Resources map[identity.ID]*semantic.Resource
	// Links — provenance-связки «исходная запись ↔ ресурс» (DEV-007 §5.4):
	// по одной связке на каждый созданный ресурс. Порядок детерминирован:
	// для каждой записи INDI — связка Person, затем связки её Appellation
	// в порядке узлов NAME.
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
// узлом (E41 Appellation из NAME). TreePath дочерней связки указывает
// на опорный узел; связь P1 в CRM-графе описывает семантику и не
// заменяет provenance-связку.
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
	// узел ресурса, созданного из этого узла, например NAME).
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
// Отображаются level-0 записи INDI → E21 Person (спецификация §5.1) и
// их прямые дочерние узлы NAME → E41 Appellation со связью P1 и
// значением P190 (спецификация §5.2). По одному ресурсу на запись/узел,
// слияние объектов запрещено (AGENTS.md §14.11); события, FAM и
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
		// Person, затем связки Appellation в порядке узлов NAME.
		nameLinks, err := mapNames(&res, record, i, result.Resources)
		if err != nil {
			return MapResult{}, err
		}
		links = append(links, RecordLink{
			XRef:       record.XRef,
			TreePath:   fmt.Sprintf("records[%d]", i),
			RecordTag:  record.Tag,
			ResourceID: id,
		})
		links = append(links, nameLinks...)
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

// mapNames отображает прямые дочерние узлы NAME записи INDI в ресурсы
// E41 Appellation (спецификация §5.2): каждый узел NAME — отдельный
// ресурс; строка имени сохраняется как есть, без нормализации и
// разложения на части (слэши не интерпретируются); TYPE, GIVN, SURN и
// прочие дочерние конструкции NAME не разбираются. Связь Person →
// Appellation выражается свойством P1 "is identified by" (внутренняя
// ссылка HDM), значение имени — свойством P190 "has symbolic content"
// (Literal без datatype: GEDCOM не поставляет тип строки, и выдумывать
// его маппер не вправе).
//
// Порядок значений P1 на Person совпадает с порядком узлов NAME в
// исходном дереве. Повторные NAME (в том числе с одинаковым значением)
// дают отдельные ресурсы без слияния (AGENTS.md §14.11). Ошибка —
// внутренняя несогласованность; исходное дерево при этом не теряется.
//
// На каждый созданный Appellation возвращается provenance-связка
// RecordLink (DEV-007 §5.4): XRef и RecordTag — исходной level-0
// записи, ResourceID — на созданный ресурс, TreePath — путь к опорному
// NAME-узлу в формате «records[N]/children[M]», где N — позиция записи
// в Document.Records, M — позиция узла в record.Children. Порядок
// связок совпадает с порядком узлов NAME; для неотображённых узлов
// (отличных от NAME) связки не создаются.
func mapNames(person *semantic.Resource, record gedcom.Node, recordIndex int,
	resources map[identity.ID]*semantic.Resource,
) ([]RecordLink, error) {
	links := make([]RecordLink, 0, len(record.Children))
	for j, child := range record.Children {
		if !isNameNode(child) {
			continue
		}
		app, err := semantic.New()
		if err != nil {
			return nil, domainerrors.Wrap(err, domainerrors.CodeInternal,
				"importer: создание ресурса E41 Appellation")
		}
		if err := app.AddClass(uriClassAppellation); err != nil {
			return nil, domainerrors.Wrap(err, domainerrors.CodeInternal,
				"importer: назначение класса E41 Appellation")
		}
		lit, err := semantic.NewLiteral(child.Value, "", "")
		if err != nil {
			return nil, domainerrors.Wrap(err, domainerrors.CodeInternal,
				"importer: создание литерала P190")
		}
		if err := app.AddProp(uriPropSymbolicContent, lit); err != nil {
			return nil, domainerrors.Wrap(err, domainerrors.CodeInternal,
				"importer: добавление свойства P190")
		}
		resources[app.ID()] = &app
		if err := person.AddProp(uriPropIsIdentifiedBy, semantic.NewURIRef(app.ID())); err != nil {
			return nil, domainerrors.Wrap(err, domainerrors.CodeInternal,
				"importer: добавление свойства P1")
		}
		links = append(links, RecordLink{
			XRef:       record.XRef,
			TreePath:   fmt.Sprintf("records[%d]/children[%d]", recordIndex, j),
			RecordTag:  record.Tag,
			ResourceID: app.ID(),
		})
	}
	return links, nil
}

// isNameNode — узел личного имени NAME: прямой дочерний узел level-0
// записи (уровень 1) и тег NAME (регистронезависимо). Узел с уровнем,
// отличным от 1, прямым дочерним узлом INDI не считается; аномалии
// структуры — зона диагностики (категория 6).
func isNameNode(n gedcom.Node) bool {
	return n.Level == 1 && strings.EqualFold(n.Tag, tagNAME)
}
