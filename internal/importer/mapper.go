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
// В S1.2.1 маппер не порождает диагностику (набор категорий 3/6/7 —
// последующие итерации S1.2), поэтому Diagnostics равен nil. Links —
// пустой срез, если отображаемых записей нет.
type MapResult struct {
	// Resources — созданные ресурсы по внутренним идентификаторам HDM
	// (UUIDv7, DEV-003 §3.5.1). XREF исходной записи не является
	// внутренним ID (спецификация §4.2).
	Resources map[identity.ID]*semantic.Resource
	// Links — provenance-связки «исходная запись ↔ ресурс» (DEV-007 §5.4).
	Links []RecordLink
	// Diagnostics — диагностика маппера (категории 3, 6, 7; DEV-007 §7.3).
	Diagnostics []diagnostics.Item
}

// RecordLink — связка provenance «исходная запись GEDCOM ↔ созданный
// HDM-ресурс» (DEV-007 §5.4; спецификация §4.3). Отдельный объект, а не
// поле Resource. Correspondence вместо RecordLink не вводится: это разные
// уровни модели.
type RecordLink struct {
	// ImportID — идентификатор события импорта (DEV-007 §5.3–§5.4).
	// Присваивается use case (ImportService); в S1.2.1 маппер оставляет
	// поле нулевым.
	ImportID identity.ID
	// XRef — XREF_ID исходной записи без обрамляющих @ (спецификация
	// §4.5); пуст для записей без XREF.
	XRef string
	// TreePath — путь к опорному узлу в исходном дереве: позиция level-0
	// записи в Document.Records (DEV-007 §6.1, формат «records[N]»).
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
// В S1.2.1 отображается только level-0 запись INDI → E21 Person
// (спецификация §5.1): один ресурс на запись, слияние записей запрещено
// (AGENTS.md §14.11); NAME, события, FAM и родительские связи не
// отображаются.
//
// Ошибка — внутренняя несогласованность (nil Document, сбой генерации
// UUIDv7); исходное дерево при этом не теряется. Сбой отдельной проекции
// (неоднозначность, ошибка разрешения ссылки) в S1.2.1 невозможен:
// проекции ссылок ещё нет; правило непрерывности спецификации §7.5 будет
// дополнено диагностикой категорий 3/6/7 в последующих итерациях S1.2.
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
		links = append(links, RecordLink{
			XRef:       record.XRef,
			TreePath:   fmt.Sprintf("records[%d]", i),
			RecordTag:  record.Tag,
			ResourceID: id,
		})
	}
	result.Links = links

	return result, nil
}

// isINDIRecord — корректная level-0 запись INDI: уровень 0 и тег INDI
// (регистронезависимо). Узлы с маркерами аномалий не отсеиваются:
// аномалии — зона диагностики (категория 6), в S1.2.1 диагностика не
// порождается; запись в любом случае сохраняется в исходном дереве.
func isINDIRecord(n gedcom.Node) bool {
	return n.Level == 0 && strings.EqualFold(n.Tag, tagINDI)
}
