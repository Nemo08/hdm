package layer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/Nemo08/hdm/internal/domain/identity"
)

// ValidationState — трёхзначный результат валидации слоя.
type ValidationState string

const (
	// ValidationValid означает отсутствие нарушений и завершённость всех проверок.
	ValidationValid ValidationState = "valid"
	// ValidationInvalid означает доказанное нарушение инварианта.
	ValidationInvalid ValidationState = "invalid"
	// ValidationWarning означает отсутствие ошибок при незавершённых проверках.
	ValidationWarning ValidationState = "warning"
)

// ValidationResult — результат валидации слоя.
type ValidationResult struct {
	State    ValidationState
	Errors   []error
	Warnings []error
}

// IsValid сообщает, что нарушений нет и все проверки завершены.
func (r ValidationResult) IsValid() bool {
	return r.State == ValidationValid && len(r.Errors) == 0 && len(r.Warnings) == 0
}

func finishValidation(res ValidationResult) ValidationResult {
	switch {
	case len(res.Errors) > 0:
		res.State = ValidationInvalid
	case len(res.Warnings) > 0:
		res.State = ValidationWarning
	default:
		res.State = ValidationValid
	}
	return res
}

var iso8601Layouts = []string{
	time.RFC3339Nano,
	"2006-01-02T15:04:05",
	"2006-01-02",
	"2006-01",
	"2006",
}

func isISO8601(s string) bool {
	if s == "" {
		return false
	}
	for _, layout := range iso8601Layouts {
		if _, err := time.Parse(layout, s); err == nil {
			return true
		}
	}
	return false
}

func validateProps(raw json.RawMessage) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return wrapErr(ErrInvalidFormat, "props должен быть JSON-объектом")
	}
	return nil
}

func validateHeader(l *Layer) []error {
	var errs []error
	if l.FormatVersion < 1 {
		errs = append(errs, wrapErr(ErrInvalidFormat, fmt.Sprintf("format_version должен быть >= 1, получен %d", l.FormatVersion)))
	}
	if l.Version < 1 {
		errs = append(errs, wrapErr(ErrInvalidFormat, "version должен быть >= 1"))
	}
	if !isISO8601(l.UpdatedAt) {
		errs = append(errs, wrapErr(ErrInvalidFormat, "updated_at должен быть ISO 8601"))
	}
	for i, s := range l.Sources {
		if !isISO8601(s.AddedAt) {
			errs = append(errs, wrapErr(ErrInvalidFormat, fmt.Sprintf("sources[%d].added_at должен быть ISO 8601", i)))
		}
		if s.AccessedAt != "" && !isISO8601(s.AccessedAt) {
			errs = append(errs, wrapErr(ErrInvalidFormat, fmt.Sprintf("sources[%d].accessed_at должен быть ISO 8601", i)))
		}
	}
	return errs
}

func registerID(seen map[string]bool, id, kind string) []error {
	if _, err := identity.Parse(id); err != nil {
		return []error{wrapErr(ErrInvalidID, fmt.Sprintf("%s: %s", kind, id))}
	}
	if seen[id] {
		return []error{wrapErr(ErrDuplicateID, fmt.Sprintf("%s: %s", kind, id))}
	}
	seen[id] = true
	return nil
}

func validateReferences(l *Layer) []error {
	var errs []error
	seen := make(map[string]bool)
	nodeKinds := make(map[string]string, len(l.Nodes))
	sourceIDs := make(map[string]bool, len(l.Sources))

	errs = append(errs, registerID(seen, l.ID, "layer.id")...)
	for i, s := range l.Sources {
		errs = append(errs, registerID(seen, s.ID, fmt.Sprintf("sources[%d].id", i))...)
		sourceIDs[s.ID] = true
	}
	for i, n := range l.Nodes {
		errs = append(errs, registerID(seen, n.ID, fmt.Sprintf("nodes[%d].id", i))...)
		nodeKinds[n.ID] = n.Kind
	}
	for i, e := range l.Edges {
		errs = append(errs, registerID(seen, e.ID, fmt.Sprintf("edges[%d].id", i))...)
	}

	for i, s := range l.Sources {
		if s.ObjectID != "" {
			kind, ok := nodeKinds[s.ObjectID]
			if !ok {
				errs = append(errs, wrapErr(ErrUnknownReference, fmt.Sprintf("sources[%d].object_id: узел не найден: %s", i, s.ObjectID)))
			} else if kind != KindObject {
				errs = append(errs, wrapErr(ErrUnknownReference, fmt.Sprintf("sources[%d].object_id: узел имеет kind=%s, требуется object", i, kind)))
			}
		}
	}
	for i, e := range l.Edges {
		if _, ok := nodeKinds[e.From]; !ok {
			errs = append(errs, wrapErr(ErrUnknownReference, fmt.Sprintf("edges[%d].from: узел не найден: %s", i, e.From)))
		}
		if _, ok := nodeKinds[e.To]; !ok {
			errs = append(errs, wrapErr(ErrUnknownReference, fmt.Sprintf("edges[%d].to: узел не найден: %s", i, e.To)))
		}
	}
	for _, meta := range collectClaimMeta(l) {
		for _, c := range meta.Citations {
			if _, err := identity.Parse(c.SourceID); err != nil {
				errs = append(errs, wrapErr(ErrInvalidID, "citation.source_id: "+c.SourceID))
			} else if !sourceIDs[c.SourceID] {
				errs = append(errs, wrapErr(ErrUnknownReference, "citation.source_id: источник не найден: "+c.SourceID))
			}
		}
	}
	return errs
}

func collectClaimMeta(l *Layer) []ClaimMeta {
	var metas []ClaimMeta
	for _, n := range l.Nodes {
		metas = append(metas, n.ClaimMeta)
		for _, a := range n.AltNames {
			metas = append(metas, a.ClaimMeta)
		}
		for _, w := range n.Whens {
			metas = append(metas, w.ClaimMeta)
		}
		for _, g := range n.Geoms {
			metas = append(metas, g.ClaimMeta)
		}
	}
	for _, e := range l.Edges {
		metas = append(metas, e.ClaimMeta)
	}
	return metas
}

func validateClaimMeta(meta ClaimMeta) []error {
	var errs []error
	if meta.Status != "" && !slices.Contains([]string{
		StatusConfirmed, StatusHypothesis, StatusDisputed, StatusRejected,
	}, meta.Status) {
		errs = append(errs, wrapErr(ErrInvalidClaim, "недопустимый status: "+meta.Status))
	}
	if meta.Status == StatusRejected && meta.Note == "" && len(meta.Citations) == 0 {
		errs = append(errs, wrapErr(ErrInvalidClaim, "status=rejected требует note или минимум одну citation"))
	}
	for _, c := range meta.Citations {
		if c.Confidence != "" && !slices.Contains([]string{
			ConfidenceDirect, ConfidenceIndirect, ConfidenceUncertain,
		}, c.Confidence) {
			errs = append(errs, wrapErr(ErrInvalidClaim, "недопустимый confidence: "+c.Confidence))
		}
	}
	return errs
}

func validateOptionalTime(tv *TimeValue, defaultCalendar string) ([]error, []error) {
	if tv == nil {
		return nil, nil
	}
	return validateTimeValue(tv, defaultCalendar)
}

func validateNode(n Node, index int, defaultCalendar string) ([]error, []error) {
	var errs, warns []error
	if !slices.Contains([]string{KindActor, KindEvent, KindPlace, KindObject}, n.Kind) {
		errs = append(errs, wrapErr(ErrInvalidFormat, fmt.Sprintf("nodes[%d].kind: неизвестный вид %q", index, n.Kind)))
	}
	if n.Label == "" {
		errs = append(errs, wrapErr(ErrInvalidFormat, fmt.Sprintf("nodes[%d].label пуст", index)))
	}
	if err := validateProps(n.Props); err != nil {
		errs = append(errs, fmt.Errorf("nodes[%d]: %w", index, err))
	}
	for i, a := range n.AltNames {
		if a.Value == "" {
			errs = append(errs, wrapErr(ErrInvalidFormat, fmt.Sprintf("nodes[%d].alt_names[%d].value пуст", index, i)))
		}
		e, w := validateOptionalTime(a.When, defaultCalendar)
		errs, warns = append(errs, e...), append(warns, w...)
	}
	for _, wn := range n.Whens {
		e, w := validateTimeValue(&wn.Value, defaultCalendar)
		errs, warns = append(errs, e...), append(warns, w...)
	}
	for _, g := range n.Geoms {
		if !slices.Contains([]string{PrecisionPoint, PrecisionSettlement, PrecisionDistrict, PrecisionArea}, g.Precision) {
			errs = append(errs, wrapErr(ErrInvalidGeometry, "недопустимая precision: "+g.Precision))
		}
		geErrs, geWarns := validateGeoJSON(&g.GeoJSON)
		errs, warns = append(errs, geErrs...), append(warns, geWarns...)
		e, w := validateOptionalTime(g.When, defaultCalendar)
		errs, warns = append(errs, e...), append(warns, w...)
	}
	return errs, warns
}

func validateContents(l *Layer) ([]error, []error) {
	var errs, warns []error
	calendar := resolveCalendar("", l.CalendarDefault)
	for i, s := range l.Sources {
		if err := validateProps(s.Props); err != nil {
			errs = append(errs, fmt.Errorf("sources[%d]: %w", i, err))
		}
	}
	for i, n := range l.Nodes {
		e, w := validateNode(n, i, calendar)
		errs, warns = append(errs, e...), append(warns, w...)
	}
	for i, e := range l.Edges {
		if err := validateProps(e.Props); err != nil {
			errs = append(errs, fmt.Errorf("edges[%d]: %w", i, err))
		}
		te, tw := validateOptionalTime(e.When, calendar)
		errs, warns = append(errs, te...), append(warns, tw...)
	}
	for _, meta := range collectClaimMeta(l) {
		errs = append(errs, validateClaimMeta(meta)...)
	}
	return errs, warns
}

func nodeMap(l *Layer) map[string]Node {
	nodes := make(map[string]Node, len(l.Nodes))
	for _, n := range l.Nodes {
		nodes[n.ID] = n
	}
	return nodes
}

// Validate проверяет инварианты слоя и возвращает трёхзначный результат.
func (l *Layer) Validate() ValidationResult {
	var res ValidationResult
	if l == nil {
		res.Errors = append(res.Errors, wrapErr(ErrInvalidFormat, "слой равен nil"))
		return finishValidation(res)
	}
	if l.FormatVersion > SupportedFormatVersion {
		l.ReadOnly = true
		res.Warnings = append(res.Warnings, wrapErr(ErrUnsupportedFormat,
			fmt.Sprintf("format_version %d выше поддерживаемого %d", l.FormatVersion, SupportedFormatVersion)))
		return finishValidation(res)
	}
	res.Errors = append(res.Errors, validateHeader(l)...)
	res.Errors = append(res.Errors, validateReferences(l)...)
	errs, warns := validateContents(l)
	res.Errors, res.Warnings = append(res.Errors, errs...), append(res.Warnings, warns...)
	errs, warns = validateGraph(l, nodeMap(l))
	res.Errors, res.Warnings = append(res.Errors, errs...), append(res.Warnings, warns...)
	return finishValidation(res)
}
