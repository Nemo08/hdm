// Package semantic предоставляет минимальную модель семантического графа
// для представления CIDOC CRM ресурсов.
//
// Это прототип для проверки гипотезы DEV-003 §9.1: достаточна ли модель
// Resource + map[URI][]Term для базовых CRM-конструкций.
package semantic

import (
	"strings"

	"github.com/Nemo08/hdm/internal/domain/domainerrors"
	"github.com/Nemo08/hdm/internal/domain/identity"
)

// URI — универсальный идентификатор ресурса или свойства.
type URI string

// Term — значение: URI (ссылка) или Literal (значение).
// Закрытый marker-метод ограничивает допустимые типы.
type Term interface {
	isTerm()
}

// Literal — значение с datatype или language (взаимоисключающие).
// В RDF языковой литерал имеет семантику rdf:langString и не может
// одновременно иметь datatype.
type Literal struct {
	value    string
	datatype URI
	language string
}

// Resource — ресурс CRM-графа.
// Идентичность: UUIDv7 (внутренний ID HDM).
// IRI и External ID сохраняются как props (см. DEV-003 §3.5.1).
type Resource struct {
	id      identity.ID
	classes []URI
	props   map[URI][]Term
}

// New создаёт Resource с новым UUIDv7.
func New() (Resource, error) {
	id, err := identity.New()
	if err != nil {
		return Resource{}, err
	}
	return Resource{
		id:    id,
		props: make(map[URI][]Term),
	}, nil
}

// ID возвращает идентификатор Resource.
func (r Resource) ID() identity.ID {
	return r.id
}

// Classes возвращает копию списка классов Resource.
func (r Resource) Classes() []URI {
	result := make([]URI, len(r.classes))
	copy(result, r.classes)
	return result
}

// HasClass проверяет наличие класса у Resource.
func (r Resource) HasClass(uri URI) bool {
	for _, c := range r.classes {
		if c == uri {
			return true
		}
	}
	return false
}

// AddClass добавляет класс к Resource (multiple instantiation).
// Возвращает ошибку для пустого URI. Не дублирует существующие классы.
func (r *Resource) AddClass(uri URI) error {
	if uri == "" {
		return domainerrors.New(domainerrors.CodeInvalid, "semantic: URI класса не может быть пустым")
	}
	if r.HasClass(uri) {
		return nil // уже есть, не дублируем
	}
	r.classes = append(r.classes, uri)
	return nil
}

// Props возвращает копию значений свойства Resource.
// Возвращает nil, если свойство отсутствует.
func (r Resource) Props(predicate URI) []Term {
	terms, ok := r.props[predicate]
	if !ok || len(terms) == 0 {
		return nil
	}
	result := make([]Term, len(terms))
	copy(result, terms)
	return result
}

// AddProp добавляет значение свойства к Resource.
// Возвращает ошибку для nil term, пустого predicate или некорректного типа term.
// Некорректные типы: nil, typed nil, *Literal, любые типы кроме URI и Literal.
// Не дублирует одинаковые значения.
func (r *Resource) AddProp(predicate URI, term Term) error {
	if predicate == "" {
		return domainerrors.New(domainerrors.CodeInvalid, "semantic: URI свойства не может быть пустым")
	}

	// Валидация типа term: должен быть URI или Literal (не указатель)
	switch term.(type) {
	case URI:
		// OK
	case Literal:
		// OK
	default:
		return domainerrors.New(domainerrors.CodeInvalid, "semantic: term должен быть URI или Literal")
	}

	// Инициализация map при необходимости (для zero-value Resource)
	if r.props == nil {
		r.props = make(map[URI][]Term)
	}

	// Проверка на дубликат
	for _, t := range r.props[predicate] {
		if equalTerm(t, term) {
			return nil // уже есть, не дублируем
		}
	}

	r.props[predicate] = append(r.props[predicate], term)
	return nil
}

// RemoveProp удаляет значение свойства из Resource.
// Если после удаления slice пуст, удаляет ключ свойства.
func (r *Resource) RemoveProp(predicate URI, term Term) {
	terms := r.props[predicate]
	if len(terms) == 0 {
		return
	}

	result := make([]Term, 0, len(terms))
	for _, t := range terms {
		if !equalTerm(t, term) {
			result = append(result, t)
		}
	}

	if len(result) == 0 {
		delete(r.props, predicate)
	} else {
		r.props[predicate] = result
	}
}

// NewLiteral создаёт Literal с указанными значениями.
// Datatype и language взаимоисключающие: для RDF языковой литерал
// имеет семантику rdf:langString и не может одновременно иметь datatype.
// Пустой datatype допустим (литерал без типа).
func NewLiteral(value string, datatype URI, language string) (Literal, error) {
	if datatype != "" && language != "" {
		return Literal{}, domainerrors.New(domainerrors.CodeInvalid,
			"semantic: datatype и language взаимоисключающие")
	}
	return Literal{
		value:    value,
		datatype: datatype,
		language: language,
	}, nil
}

// Value возвращает значение Literal.
func (l Literal) Value() string {
	return l.value
}

// Datatype возвращает datatype Literal (пустая строка, если не задан).
func (l Literal) Datatype() URI {
	return l.datatype
}

// Language возвращает language Literal (пустая строка, если не задан).
func (l Literal) Language() string {
	return l.language
}

// isTerm реализует marker-метод для Term.
func (l Literal) isTerm() {}

// isTerm реализует marker-метод для Term.
func (u URI) isTerm() {}

// NewURIRef создаёт URI внутренней ссылки на Resource.
// Формат: urn:hdm:resource:<uuidv7> (см. DEV-003 §3.2.1).
func NewURIRef(id identity.ID) URI {
	return URI("urn:hdm:resource:" + id.String())
}

// IsInternalRef проверяет, является ли URI валидной внутренней ссылкой HDM.
// Возвращает true только для URI вида urn:hdm:resource:<uuidv7> с корректным UUIDv7
// (канонический формат, версия 7, RFC 9562 variant).
//
// Возвращает false для malformed internal IRI и внешних URI, но не различает эти случаи.
// Различение malformed/external понадобится при реализации RDF-импорта (§3.2.1 DEV-003).
func IsInternalRef(uri URI) bool {
	const prefix = "urn:hdm:resource:"
	if !strings.HasPrefix(string(uri), prefix) {
		return false
	}

	suffix := string(uri)[len(prefix):]
	id, err := identity.Parse(suffix)
	if err != nil {
		return false
	}

	// Проверка канонического формата (lowercase, 8-4-4-4-12)
	// identity.Parse уже проверяет версию и variant
	return id.String() == suffix
}

// equalTerm сравнивает два Term на равенство.
func equalTerm(a, b Term) bool {
	switch at := a.(type) {
	case URI:
		bt, ok := b.(URI)
		return ok && at == bt
	case Literal:
		bt, ok := b.(Literal)
		return ok && at.value == bt.value && at.datatype == bt.datatype && at.language == bt.language
	default:
		return false
	}
}
