// Package layer реализует автономный локальный слой HDM формата version 1
// без межслойных ссылок, с валидацией Valid / Invalid / Warning и lossless
// JSON-сериализацией на стандартной библиотеке.
//
//nolint:dupl // Явные alias-методы encoding/json необходимы для lossless round-trip каждого типа.
package layer

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/Nemo08/hdm/internal/domain/domainerrors"
)

// SupportedFormatVersion — максимальный поддерживаемый формат слоя.
const SupportedFormatVersion = 1

// Календари и календарь по умолчанию.
const (
	CalendarGregorian = "G"
	CalendarJulian    = "J"
	DefaultCalendar   = CalendarGregorian
)

// Виды узлов.
const (
	KindActor  = "actor"
	KindEvent  = "event"
	KindPlace  = "place"
	KindObject = "object"
)

// Типы рёбер.
const (
	EdgeParticipated = "participated"
	EdgeAt           = "at"
	EdgePartOf       = "part_of"
	EdgeRelated      = "related"
)

// Операторы границ времени.
const (
	OpEq     = "eq"
	OpApprox = "approx"
	OpGt     = "gt"
	OpGte    = "gte"
	OpLt     = "lt"
	OpLte    = "lte"
)

// Виды TimeValue.
const (
	TimeInstant  = "instant"
	TimeInterval = "interval"
)

// Статусы утверждений.
const (
	StatusConfirmed  = "confirmed"
	StatusHypothesis = "hypothesis"
	StatusDisputed   = "disputed"
	StatusRejected   = "rejected"
)

// Уровни достоверности цитирования.
const (
	ConfidenceDirect    = "direct"
	ConfidenceIndirect  = "indirect"
	ConfidenceUncertain = "uncertain"
)

// Точность геометрии (независима от типа GeoJSON).
const (
	PrecisionPoint      = "point"
	PrecisionSettlement = "settlement"
	PrecisionDistrict   = "district"
	PrecisionArea       = "area"
)

// Типы геометрий RFC 7946.
const (
	GeoPoint              = "Point"
	GeoLineString         = "LineString"
	GeoPolygon            = "Polygon"
	GeoMultiPoint         = "MultiPoint"
	GeoMultiLineString    = "MultiLineString"
	GeoMultiPolygon       = "MultiPolygon"
	GeoGeometryCollection = "GeometryCollection"
)

// Доменные ошибки слоя. Проверяются через errors.Is / errors.As.
var (
	ErrReadOnly          = domainerrors.New(domainerrors.CodeUnsupported, "слой доступен только для чтения")
	ErrUnsupportedFormat = domainerrors.New(domainerrors.CodeUnsupported, "формат слоя не поддерживается для записи")
	ErrInvalidFormat     = domainerrors.New(domainerrors.CodeInvalid, "некорректный формат слоя")
	ErrInvalidID         = domainerrors.New(domainerrors.CodeInvalid, "некорректный идентификатор")
	ErrDuplicateID       = domainerrors.New(domainerrors.CodeInvalid, "повторяющийся идентификатор")
	ErrUnknownReference  = domainerrors.New(domainerrors.CodeInvalid, "ссылка на отсутствующий объект")
	ErrInvalidBound      = domainerrors.New(domainerrors.CodeInvalid, "некорректная граница времени")
	ErrInvalidTime       = domainerrors.New(domainerrors.CodeInvalid, "некорректное значение времени")
	ErrEmptyInterval     = domainerrors.New(domainerrors.CodeInvalid, "пустой интервал времени")
	ErrInvalidGeometry   = domainerrors.New(domainerrors.CodeInvalid, "некорректная геометрия RFC 7946")
	ErrInvalidEdge       = domainerrors.New(domainerrors.CodeInvalid, "некорректное ребро")
	ErrInvalidClaim      = domainerrors.New(domainerrors.CodeInvalid, "некорректные метаданные утверждения")
	ErrCycle             = domainerrors.New(domainerrors.CodeInvalid, "цикл part_of на пересекающихся периодах")
	ErrIncompleteCheck   = domainerrors.New(domainerrors.CodeUnsupported, "проверка не завершена")
)

// extraFields хранит неизвестные JSON-поля в исходном виде для lossless round-trip.
type extraFields map[string]json.RawMessage

func wrapErr(base error, msg string) error {
	return fmt.Errorf("%w: %s", base, msg)
}

func extractExtra(data []byte, known []string) (extraFields, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	ex := make(extraFields)
	for key, value := range fields {
		if !slices.Contains(known, key) {
			ex[key] = value
		}
	}
	return ex, nil
}

func decodeObject(data []byte, dst any, known []string) (extraFields, error) {
	if err := json.Unmarshal(data, dst); err != nil {
		return nil, err
	}
	return extractExtra(data, known)
}

func encodeObject(src any, known []string, ex extraFields) ([]byte, error) {
	encoded, err := json.Marshal(src)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		return nil, err
	}
	for key, value := range ex {
		if !slices.Contains(known, key) {
			fields[key] = value
		}
	}
	return json.Marshal(fields)
}

// Layer — автономный локальный слой HDM (format_version = 1).
type Layer struct {
	FormatVersion   int      `json:"format_version"`
	ID              string   `json:"id"`
	Version         int      `json:"version"`
	UpdatedAt       string   `json:"updated_at"`
	CalendarDefault string   `json:"calendar_default,omitempty"`
	Title           string   `json:"title,omitempty"`
	Author          []Author `json:"author,omitempty"`
	License         string   `json:"license,omitempty"`
	Citation        string   `json:"citation,omitempty"`
	Sources         []Source `json:"sources"`
	Nodes           []Node   `json:"nodes"`
	Edges           []Edge   `json:"edges"`
	ReadOnly        bool     `json:"-"`
	extra           extraFields
}

// Author — автор слоя.
type Author struct {
	Name    string `json:"name"`
	ORCID   string `json:"orcid,omitempty"`
	Contact string `json:"contact,omitempty"`
	URL     string `json:"url,omitempty"`
	extra   extraFields
}

// Source — источник внутри слоя.
type Source struct {
	ID         string          `json:"id"`
	Title      string          `json:"title"`
	Kind       string          `json:"kind,omitempty"`
	Ref        string          `json:"ref,omitempty"`
	Date       string          `json:"date,omitempty"`
	URL        string          `json:"url,omitempty"`
	AccessedAt string          `json:"accessed_at,omitempty"`
	AddedAt    string          `json:"added_at"`
	ObjectID   string          `json:"object_id,omitempty"`
	Props      json.RawMessage `json:"props,omitempty"`
	extra      extraFields
}

// Node — сущность слоя: actor, event, place или object.
type Node struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	Subtype  string    `json:"subtype,omitempty"`
	Label    string    `json:"label"`
	AltNames []AltName `json:"alt_names,omitempty"`
	Whens    []When    `json:"whens,omitempty"`
	Geoms    []Geom    `json:"geoms,omitempty"`
	ClaimMeta
	Props json.RawMessage `json:"props,omitempty"`
	extra extraFields
}

// AltName — альтернативная подпись узла.
type AltName struct {
	Value string     `json:"value"`
	When  *TimeValue `json:"when,omitempty"`
	ClaimMeta
	extra extraFields
}

// When — утверждение о времени узла.
type When struct {
	Value TimeValue `json:"value"`
	ClaimMeta
	extra extraFields
}

// Geom — геометрия узла с точностью и временем.
type Geom struct {
	GeoJSON   GeoJSON    `json:"geojson"`
	Precision string     `json:"precision"`
	When      *TimeValue `json:"when,omitempty"`
	ClaimMeta
	extra extraFields
}

// Edge — направленное или симметричное ребро графа слоя.
type Edge struct {
	ID       string     `json:"id"`
	Type     string     `json:"type"`
	From     string     `json:"from"`
	To       string     `json:"to"`
	Directed *bool      `json:"directed,omitempty"`
	Role     string     `json:"role,omitempty"`
	When     *TimeValue `json:"when,omitempty"`
	ClaimMeta
	Props json.RawMessage `json:"props,omitempty"`
	extra extraFields
}

// ClaimMeta — общие метаданные утверждения; поля вложены в JSON-объект владельца.
type ClaimMeta struct {
	Status    string     `json:"status,omitempty"`
	Note      string     `json:"note,omitempty"`
	Citations []Citation `json:"citations,omitempty"`
}

// Citation — ссылка на источник внутри этого же слоя.
type Citation struct {
	SourceID   string `json:"source_id"`
	Locator    string `json:"locator,omitempty"`
	Quote      string `json:"quote,omitempty"`
	Confidence string `json:"confidence,omitempty"`
	Note       string `json:"note,omitempty"`
	extra      extraFields
}

// TimeValue — момент (instant) или интервал (interval) времени.
type TimeValue struct {
	Kind  string `json:"kind"`
	Raw   string `json:"raw"`
	From  *Bound `json:"from,omitempty"`
	To    *Bound `json:"to,omitempty"`
	Cal   string `json:"cal,omitempty"`
	extra extraFields
}

// Bound — граница времени: строка at и оператор op.
type Bound struct {
	At    string `json:"at"`
	Op    string `json:"op"`
	extra extraFields
}

// GeoJSON — геометрия профиля RFC 7946.
type GeoJSON struct {
	Type        string          `json:"type"`
	Coordinates json.RawMessage `json:"coordinates,omitempty"`
	Geometries  []GeoJSON       `json:"geometries,omitempty"`
	extra       extraFields
}

// UnmarshalJSON разбирает Layer с сохранением неизвестных полей.
func (l *Layer) UnmarshalJSON(data []byte) error {
	type plain Layer
	var p plain
	ex, err := decodeObject(data, &p, []string{
		"format_version", "id", "version", "updated_at", "calendar_default",
		"title", "author", "license", "citation", "sources", "nodes", "edges",
	})
	if err != nil {
		return err
	}
	*l = Layer(p)
	l.extra = ex
	return nil
}

// MarshalJSON кодирует Layer вместе с сохранёнными неизвестными полями.
func (l Layer) MarshalJSON() ([]byte, error) {
	type plain Layer
	return encodeObject(plain(l), []string{
		"format_version", "id", "version", "updated_at", "calendar_default",
		"title", "author", "license", "citation", "sources", "nodes", "edges",
	}, l.extra)
}

// UnmarshalJSON разбирает Author с сохранением неизвестных полей.
func (a *Author) UnmarshalJSON(data []byte) error {
	type plain Author
	var p plain
	ex, err := decodeObject(data, &p, []string{"name", "orcid", "contact", "url"})
	if err != nil {
		return err
	}
	*a = Author(p)
	a.extra = ex
	return nil
}

// MarshalJSON кодирует Author вместе с сохранёнными неизвестными полями.
func (a Author) MarshalJSON() ([]byte, error) {
	type plain Author
	return encodeObject(plain(a), []string{"name", "orcid", "contact", "url"}, a.extra)
}

// UnmarshalJSON разбирает Source с сохранением неизвестных полей.
func (s *Source) UnmarshalJSON(data []byte) error {
	type plain Source
	var p plain
	ex, err := decodeObject(data, &p, []string{
		"id", "title", "kind", "ref", "date", "url", "accessed_at", "added_at", "object_id", "props",
	})
	if err != nil {
		return err
	}
	*s = Source(p)
	s.extra = ex
	return nil
}

// MarshalJSON кодирует Source вместе с сохранёнными неизвестными полями.
func (s Source) MarshalJSON() ([]byte, error) {
	type plain Source
	return encodeObject(plain(s), []string{
		"id", "title", "kind", "ref", "date", "url", "accessed_at", "added_at", "object_id", "props",
	}, s.extra)
}

// UnmarshalJSON разбирает Node с сохранением неизвестных полей.
func (n *Node) UnmarshalJSON(data []byte) error {
	type plain Node
	var p plain
	ex, err := decodeObject(data, &p, []string{
		"id", "kind", "subtype", "label", "alt_names", "whens", "geoms",
		"status", "note", "citations", "props",
	})
	if err != nil {
		return err
	}
	*n = Node(p)
	n.extra = ex
	return nil
}

// MarshalJSON кодирует Node вместе с сохранёнными неизвестными полями.
func (n Node) MarshalJSON() ([]byte, error) {
	type plain Node
	return encodeObject(plain(n), []string{
		"id", "kind", "subtype", "label", "alt_names", "whens", "geoms",
		"status", "note", "citations", "props",
	}, n.extra)
}

// UnmarshalJSON разбирает AltName с сохранением неизвестных полей.
func (a *AltName) UnmarshalJSON(data []byte) error {
	type plain AltName
	var p plain
	ex, err := decodeObject(data, &p, []string{"value", "when", "status", "note", "citations"})
	if err != nil {
		return err
	}
	*a = AltName(p)
	a.extra = ex
	return nil
}

// MarshalJSON кодирует AltName вместе с сохранёнными неизвестными полями.
func (a AltName) MarshalJSON() ([]byte, error) {
	type plain AltName
	return encodeObject(plain(a), []string{"value", "when", "status", "note", "citations"}, a.extra)
}

// UnmarshalJSON разбирает When с сохранением неизвестных полей.
func (w *When) UnmarshalJSON(data []byte) error {
	type plain When
	var p plain
	ex, err := decodeObject(data, &p, []string{"value", "status", "note", "citations"})
	if err != nil {
		return err
	}
	*w = When(p)
	w.extra = ex
	return nil
}

// MarshalJSON кодирует When вместе с сохранёнными неизвестными полями.
func (w When) MarshalJSON() ([]byte, error) {
	type plain When
	return encodeObject(plain(w), []string{"value", "status", "note", "citations"}, w.extra)
}

// UnmarshalJSON разбирает Geom с сохранением неизвестных полей.
func (g *Geom) UnmarshalJSON(data []byte) error {
	type plain Geom
	var p plain
	ex, err := decodeObject(data, &p, []string{"geojson", "precision", "when", "status", "note", "citations"})
	if err != nil {
		return err
	}
	*g = Geom(p)
	g.extra = ex
	return nil
}

// MarshalJSON кодирует Geom вместе с сохранёнными неизвестными полями.
func (g Geom) MarshalJSON() ([]byte, error) {
	type plain Geom
	return encodeObject(plain(g), []string{"geojson", "precision", "when", "status", "note", "citations"}, g.extra)
}

// UnmarshalJSON разбирает Edge с сохранением неизвестных полей.
func (e *Edge) UnmarshalJSON(data []byte) error {
	type plain Edge
	var p plain
	ex, err := decodeObject(data, &p, []string{
		"id", "type", "from", "to", "directed", "role", "when",
		"status", "note", "citations", "props",
	})
	if err != nil {
		return err
	}
	*e = Edge(p)
	e.extra = ex
	return nil
}

// MarshalJSON кодирует Edge вместе с сохранёнными неизвестными полями.
func (e Edge) MarshalJSON() ([]byte, error) {
	type plain Edge
	return encodeObject(plain(e), []string{
		"id", "type", "from", "to", "directed", "role", "when",
		"status", "note", "citations", "props",
	}, e.extra)
}

// UnmarshalJSON разбирает Citation с сохранением неизвестных полей.
func (c *Citation) UnmarshalJSON(data []byte) error {
	type plain Citation
	var p plain
	ex, err := decodeObject(data, &p, []string{"source_id", "locator", "quote", "confidence", "note"})
	if err != nil {
		return err
	}
	*c = Citation(p)
	c.extra = ex
	return nil
}

// MarshalJSON кодирует Citation вместе с сохранёнными неизвестными полями.
func (c Citation) MarshalJSON() ([]byte, error) {
	type plain Citation
	return encodeObject(plain(c), []string{"source_id", "locator", "quote", "confidence", "note"}, c.extra)
}

// UnmarshalJSON разбирает TimeValue с сохранением неизвестных полей.
func (t *TimeValue) UnmarshalJSON(data []byte) error {
	type plain TimeValue
	var p plain
	ex, err := decodeObject(data, &p, []string{"kind", "raw", "from", "to", "cal"})
	if err != nil {
		return err
	}
	*t = TimeValue(p)
	t.extra = ex
	return nil
}

// MarshalJSON кодирует TimeValue вместе с сохранёнными неизвестными полями.
func (t TimeValue) MarshalJSON() ([]byte, error) {
	type plain TimeValue
	return encodeObject(plain(t), []string{"kind", "raw", "from", "to", "cal"}, t.extra)
}

// UnmarshalJSON разбирает Bound с сохранением неизвестных полей.
func (b *Bound) UnmarshalJSON(data []byte) error {
	type plain Bound
	var p plain
	ex, err := decodeObject(data, &p, []string{"at", "op"})
	if err != nil {
		return err
	}
	*b = Bound(p)
	b.extra = ex
	return nil
}

// MarshalJSON кодирует Bound вместе с сохранёнными неизвестными полями.
func (b Bound) MarshalJSON() ([]byte, error) {
	type plain Bound
	return encodeObject(plain(b), []string{"at", "op"}, b.extra)
}

// UnmarshalJSON разбирает GeoJSON с сохранением неизвестных полей.
func (g *GeoJSON) UnmarshalJSON(data []byte) error {
	type plain GeoJSON
	var p plain
	ex, err := decodeObject(data, &p, []string{"type", "coordinates", "geometries"})
	if err != nil {
		return err
	}
	*g = GeoJSON(p)
	g.extra = ex
	return nil
}

// MarshalJSON кодирует GeoJSON вместе с сохранёнными неизвестными полями.
func (g GeoJSON) MarshalJSON() ([]byte, error) {
	type plain GeoJSON
	return encodeObject(plain(g), []string{"type", "coordinates", "geometries"}, g.extra)
}
