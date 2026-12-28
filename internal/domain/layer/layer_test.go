package layer_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/Nemo08/hdm/internal/domain/domainerrors"
	"github.com/Nemo08/hdm/internal/domain/layer"
)

const (
	idLayer = "01900000-0000-7000-8000-000000000001"
	idSrc   = "01900000-0000-7000-8000-000000000002"
	idEvt   = "01900000-0000-7000-8000-000000000003"
	idPlc   = "01900000-0000-7000-8000-000000000004"
	idEdge  = "01900000-0000-7000-8000-000000000005"
	idObj   = "01900000-0000-7000-8000-000000000006"
	idAct   = "01900000-0000-7000-8000-000000000007"
	idNodeB = "01900000-0000-7000-8000-000000000008"
	idNodeC = "01900000-0000-7000-8000-000000000009"
	idSrc2  = "01900000-0000-7000-8000-00000000000a"
	idEdge2 = "01900000-0000-7000-8000-00000000000b"
)

func defaultSources() string {
	return fmt.Sprintf(`[{"id":%q,"title":"Источник","added_at":"2026-12-28"}]`, idSrc)
}

func defaultNodes() string {
	return fmt.Sprintf(`[{"id":%q,"kind":"event","label":"Событие"},{"id":%q,"kind":"place","label":"Место"}]`, idEvt, idPlc)
}

func defaultEdges() string {
	return fmt.Sprintf(`[{"id":%q,"type":"at","from":%q,"to":%q}]`, idEdge, idEvt, idPlc)
}

func layerWith(sources, nodes, edges string) string {
	if sources == "" {
		sources = defaultSources()
	}
	if nodes == "" {
		nodes = defaultNodes()
	}
	if edges == "" {
		edges = "[]"
	}
	return fmt.Sprintf(`{"format_version":1,"id":%q,"version":1,"updated_at":"2026-12-28T00:00:00Z","sources":%s,"nodes":%s,"edges":%s}`,
		idLayer, sources, nodes, edges)
}

func decodeLayer(t *testing.T, raw string) *layer.Layer {
	t.Helper()
	l, err := layer.Decode(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("Decode вернул ошибку: %v", err)
	}
	return l
}

func requireState(t *testing.T, res layer.ValidationResult, want layer.ValidationState, wantErr, wantWarn error) {
	t.Helper()
	if res.State != want {
		t.Fatalf("State = %q, ожидалось %q; errors=%v warnings=%v", res.State, want, res.Errors, res.Warnings)
	}
	if res.IsValid() != (want == layer.ValidationValid) {
		t.Fatalf("IsValid() = %v при State=%q", res.IsValid(), want)
	}
	if wantErr != nil && !errors.Is(errors.Join(res.Errors...), wantErr) {
		t.Fatalf("среди ошибок нет %v: %v", wantErr, res.Errors)
	}
	if wantWarn != nil && !errors.Is(errors.Join(res.Warnings...), wantWarn) {
		t.Fatalf("среди предупреждений нет %v: %v", wantWarn, res.Warnings)
	}
}

func parseAny(t *testing.T, raw string) any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var out any
	if err := dec.Decode(&out); err != nil {
		t.Fatalf("не удалось разобрать JSON: %v", err)
	}
	return out
}

func TestValidBaseLayer(t *testing.T) {
	l := decodeLayer(t, layerWith("", "", defaultEdges()))
	requireState(t, l.Validate(), layer.ValidationValid, nil, nil)
	if l.ReadOnly {
		t.Fatal("слой format_version=1 помечен ReadOnly")
	}
}

func TestRoundTripLossless(t *testing.T) {
	rich := fmt.Sprintf(`{
		"format_version": 1,
		"id": %q,
		"version": 3,
		"updated_at": "2026-12-28T10:00:00Z",
		"calendar_default": "G",
		"title": "Слой",
		"future_layer_flag": {"nested": [1, 2, {"deep": true}], "big": 9007199254740993},
		"author": [{"name": "А", "orcid": "0000", "author_extra": ["x", "y"]}, {"name": "Б"}],
		"sources": [
			{"id": %q, "title": "S1", "kind": "custom-kind", "added_at": "2026-01-01", "source_extra": 123, "props": {"raw_import": ["a", "b"], "meta": {"k": null}}},
			{"id": %q, "title": "S2", "added_at": "2026-01-02"}
		],
		"nodes": [
			{"id": %q, "kind": "event", "label": "E1", "node_extra": "сохранить",
			 "alt_names": [
			   {"value": "Первое", "when": {"kind": "instant", "raw": "1000", "from": {"at": "1000", "op": "eq", "bound_extra": 1}, "tv_extra": "x"}, "alt_extra": "a1"},
			   {"value": "Второе", "when": {"kind": "instant", "raw": "1100", "from": {"at": "1100", "op": "eq"}}}
			 ],
			 "whens": [
			   {"value": {"kind": "interval", "raw": "1000..1100", "from": {"at": "1000", "op": "gte"}, "to": {"at": "1100", "op": "lte"}}, "status": "hypothesis", "when_extra": "w1"},
			   {"value": {"kind": "instant", "raw": "1200", "from": {"at": "1200", "op": "approx"}}}
			 ],
			 "geoms": [
			   {"geojson": {"type": "Point", "coordinates": [30, 50], "bbox": [29, 49, 31, 51], "geo_extra": "g"}, "precision": "point", "geom_extra": 7},
			   {"geojson": {"type": "Point", "coordinates": [10, 20]}, "precision": "settlement", "when": {"kind": "instant", "raw": "1300", "from": {"at": "1300", "op": "eq"}}}
			 ],
			 "status": "disputed", "note": "заметка", "citations": [
			   {"source_id": %q, "locator": "л.1", "citation_extra": "c1"},
			   {"source_id": %q, "confidence": "direct"}
			 ],
			 "props": {"raw_import": ["0 HEAD", "1 GEDC"]}},
			{"id": %q, "kind": "place", "label": "P1", "props": {}}
		],
		"edges": [
			{"id": %q, "type": "related", "from": %q, "to": %q, "directed": false, "role": "unknown_role", "edge_extra": "e1", "props": {"p": 1}},
			{"id": %q, "type": "related", "from": %q, "to": %q, "directed": false, "role": "unknown_role"}
		]
	}`, idLayer, idSrc, idSrc2, idEvt, idSrc, idSrc2, idPlc, idEdge, idEvt, idPlc, idEdge2, idEvt, idPlc)

	l := decodeLayer(t, rich)
	requireState(t, l.Validate(), layer.ValidationValid, nil, nil)

	var buf bytes.Buffer
	if err := layer.Encode(&buf, l); err != nil {
		t.Fatalf("Encode вернул ошибку: %v", err)
	}
	if !reflect.DeepEqual(parseAny(t, rich), parseAny(t, buf.String())) {
		t.Fatalf("round-trip изменил данные:\nисходный: %s\nитоговый:  %s", rich, buf.String())
	}
}

func TestReadOnlyFormatVersion(t *testing.T) {
	tests := []struct {
		name     string
		version  int
		wantRO   bool
		wantErr  error
		wantCode domainerrors.Code
	}{
		{name: "поддерживаемая версия", version: 1, wantRO: false},
		{name: "будущая версия", version: 2, wantRO: true, wantErr: layer.ErrReadOnly, wantCode: domainerrors.CodeUnsupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw := strings.Replace(layerWith("", "", defaultEdges()), `"format_version":1`,
				fmt.Sprintf(`"format_version":%d`, tt.version), 1)
			l := decodeLayer(t, raw)
			if l.ReadOnly != tt.wantRO {
				t.Fatalf("ReadOnly = %v, ожидалось %v", l.ReadOnly, tt.wantRO)
			}
			var buf bytes.Buffer
			err := layer.Encode(&buf, l)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Encode error = %v, ожидалось %v", err, tt.wantErr)
			}
			if tt.wantCode != "" && !domainerrors.IsCode(err, tt.wantCode) {
				t.Fatalf("код ошибки не %q: %v", tt.wantCode, err)
			}
		})
	}
}

func TestFutureFormatSkipsV1Validation(t *testing.T) {
	raw := `{"format_version":2,"id":"не-uuid","version":0,"updated_at":"не дата",` +
		`"nodes":[{"id":"x","kind":"unknown","label":""}],"edges":[{"id":"y","type":"unknown","from":"a","to":"b"}]}`
	l := decodeLayer(t, raw)
	res := l.Validate()
	requireState(t, res, layer.ValidationWarning, nil, layer.ErrUnsupportedFormat)
	if !l.ReadOnly {
		t.Fatal("ReadOnly не установлен для format_version=2")
	}
	var buf bytes.Buffer
	if err := layer.Encode(&buf, l); !errors.Is(err, layer.ErrReadOnly) {
		t.Fatalf("Encode вернул %v, ожидалось ErrReadOnly", err)
	}
}

func withWhens(whens string) string {
	nodes := fmt.Sprintf(`[{"id":%q,"kind":"event","label":"Событие","whens":%s},{"id":%q,"kind":"place","label":"Место"}]`,
		idEvt, whens, idPlc)
	return layerWith("", nodes, defaultEdges())
}

func bound(at, op string) string {
	return fmt.Sprintf(`{"at":%q,"op":%q}`, at, op)
}

func TestBoundAtFormatAndCalendar(t *testing.T) {
	tests := []struct {
		name      string
		at        string
		cal       string
		wantState layer.ValidationState
		wantErr   error
		wantWarn  error
	}{
		{name: "георианский високосный 2000-02-29", at: "2000-02-29", cal: "G", wantState: layer.ValidationValid},
		{name: "георианский 1900-02-29 невисокосный", at: "1900-02-29", cal: "G", wantState: layer.ValidationInvalid, wantErr: layer.ErrInvalidBound},
		{name: "юлианский 1900-02-29 високосный", at: "1900-02-29", cal: "J", wantState: layer.ValidationValid},
		{name: "юлианский 2100-02-29 високосный", at: "2100-02-29", cal: "J", wantState: layer.ValidationValid},
		{name: "юлианский 2101-02-29 невисокосный", at: "2101-02-29", cal: "J", wantState: layer.ValidationInvalid, wantErr: layer.ErrInvalidBound},
		{name: "BCE -0044", at: "-0044-03-15", cal: "G", wantState: layer.ValidationValid},
		{name: "запрет года 0000", at: "0000-01-01", cal: "G", wantState: layer.ValidationInvalid, wantErr: layer.ErrInvalidBound},
		{name: "запрет года -0000", at: "-0000", cal: "G", wantState: layer.ValidationInvalid, wantErr: layer.ErrInvalidBound},
		{name: "месяц 13", at: "1000-13-01", cal: "G", wantState: layer.ValidationInvalid, wantErr: layer.ErrInvalidBound},
		{name: "день 32", at: "1000-01-32", cal: "G", wantState: layer.ValidationInvalid, wantErr: layer.ErrInvalidBound},
		{name: "неверный формат", at: "100", cal: "G", wantState: layer.ValidationInvalid, wantErr: layer.ErrInvalidBound},
		{name: "непрозрачный календарь не проверяет день", at: "1000-02-30", cal: "Mayan", wantState: layer.ValidationWarning, wantWarn: layer.ErrIncompleteCheck},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			whens := fmt.Sprintf(`[{"value":{"kind":"instant","raw":%q,"cal":%q,"from":%s}}]`,
				tt.at, tt.cal, bound(tt.at, "eq"))
			res := decodeLayer(t, withWhens(whens)).Validate()
			requireState(t, res, tt.wantState, tt.wantErr, tt.wantWarn)
		})
	}
}

type timeValueCase struct {
	name      string
	tv        string
	wantState layer.ValidationState
	wantErr   error
	wantWarn  error
}

func runTimeValueCases(t *testing.T, tests []timeValueCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			whens := fmt.Sprintf(`[{"value":%s}]`, tt.tv)
			res := decodeLayer(t, withWhens(whens)).Validate()
			requireState(t, res, tt.wantState, tt.wantErr, tt.wantWarn)
		})
	}
}

func TestTimeValueNonEmpty(t *testing.T) {
	runTimeValueCases(t, []timeValueCase{
		{
			name:      "1000 gte..1000 lte непустой",
			tv:        fmt.Sprintf(`{"kind":"interval","raw":"1000","from":%s,"to":%s}`, bound("1000", "gte"), bound("1000", "lte")),
			wantState: layer.ValidationValid,
		},
		{
			name:      "1000 gt..1000 lte пустой",
			tv:        fmt.Sprintf(`{"kind":"interval","raw":"1000","from":%s,"to":%s}`, bound("1000", "gt"), bound("1000", "lte")),
			wantState: layer.ValidationInvalid,
			wantErr:   layer.ErrEmptyInterval,
		},
		{
			name:      "from позже to",
			tv:        fmt.Sprintf(`{"kind":"interval","raw":"x","from":%s,"to":%s}`, bound("1100", "gte"), bound("1000", "lte")),
			wantState: layer.ValidationInvalid,
			wantErr:   layer.ErrEmptyInterval,
		},
		{
			name:      "BCE -0044..0100",
			tv:        fmt.Sprintf(`{"kind":"interval","raw":"x","from":%s,"to":%s}`, bound("-0044", "gte"), bound("0100", "lte")),
			wantState: layer.ValidationValid,
		},
		{
			name:      "interval approx без второй границы",
			tv:        fmt.Sprintf(`{"kind":"interval","raw":"~1000","from":%s}`, bound("1000", "approx")),
			wantState: layer.ValidationInvalid,
			wantErr:   layer.ErrInvalidTime,
		},
		{
			name:      "неизвестный календарь отключает сравнение",
			tv:        fmt.Sprintf(`{"kind":"interval","raw":"x","cal":"Mayan","from":%s,"to":%s}`, bound("1100", "gte"), bound("1000", "lte")),
			wantState: layer.ValidationWarning,
			wantWarn:  layer.ErrIncompleteCheck,
		},
	})
}

func TestOpaqueCalendarWithSingleBound(t *testing.T) {
	runTimeValueCases(t, []timeValueCase{
		{
			name:      "instant с одной границей и неизвестным календарём",
			tv:        fmt.Sprintf(`{"kind":"instant","raw":"1000","cal":"Mayan","from":%s}`, bound("1000", "eq")),
			wantState: layer.ValidationWarning,
			wantWarn:  layer.ErrIncompleteCheck,
		},
		{
			name:      "interval только с from и неизвестным календарём",
			tv:        fmt.Sprintf(`{"kind":"interval","raw":"x","cal":"Mayan","from":%s}`, bound("1000", "gte")),
			wantState: layer.ValidationWarning,
			wantWarn:  layer.ErrIncompleteCheck,
		},
		{
			name:      "interval только с to и неизвестным календарём",
			tv:        fmt.Sprintf(`{"kind":"interval","raw":"x","cal":"Mayan","to":%s}`, bound("1000", "lte")),
			wantState: layer.ValidationWarning,
			wantWarn:  layer.ErrIncompleteCheck,
		},
		{
			name:      "instant с двумя границами не сравнивается при неизвестном календаре",
			tv:        fmt.Sprintf(`{"kind":"instant","raw":"x","cal":"Mayan","from":%s,"to":%s}`, bound("1100", "gte"), bound("1000", "lte")),
			wantState: layer.ValidationWarning,
			wantWarn:  layer.ErrIncompleteCheck,
		},
		{
			name:      "правило approx не ослабевает при неизвестном календаре",
			tv:        fmt.Sprintf(`{"kind":"interval","raw":"~1000","cal":"Mayan","from":%s}`, bound("1000", "approx")),
			wantState: layer.ValidationInvalid,
			wantErr:   layer.ErrInvalidTime,
		},
	})
}

func TestInstantTimeOps(t *testing.T) {
	runTimeValueCases(t, []timeValueCase{
		{
			name:      "instant 2 границы gte..lte на равных датах",
			tv:        fmt.Sprintf(`{"kind":"instant","raw":"1000","from":%s,"to":%s}`, bound("1000", "gte"), bound("1000", "lte")),
			wantState: layer.ValidationValid,
		},
		{
			name:      "instant 2 границы gt..lte на равных датах",
			tv:        fmt.Sprintf(`{"kind":"instant","raw":"1000","from":%s,"to":%s}`, bound("1000", "gt"), bound("1000", "lte")),
			wantState: layer.ValidationInvalid,
			wantErr:   layer.ErrEmptyInterval,
		},
		{
			name:      "instant 1 граница approx",
			tv:        fmt.Sprintf(`{"kind":"instant","raw":"~1000","from":%s}`, bound("1000", "approx")),
			wantState: layer.ValidationValid,
		},
	})
}

func tvInterval(fromAt, toAt, cal string) string {
	calField := ""
	if cal != "" {
		calField = fmt.Sprintf(`,"cal":%q`, cal)
	}
	return fmt.Sprintf(`{"kind":"interval","raw":"x"%s,"from":%s,"to":%s}`,
		calField, bound(fromAt, "gte"), bound(toAt, "lte"))
}

func cycleLayer(nodeATime, nodeBTime, edgeATime, edgeBTime string) string {
	whenA, whenB := "", ""
	if nodeATime != "" {
		whenA = fmt.Sprintf(`,"whens":[{"value":%s}]`, nodeATime)
	}
	if nodeBTime != "" {
		whenB = fmt.Sprintf(`,"whens":[{"value":%s}]`, nodeBTime)
	}
	nodes := fmt.Sprintf(`[{"id":%q,"kind":"place","label":"A"%s},{"id":%q,"kind":"place","label":"B"%s}]`,
		idNodeB, whenA, idNodeC, whenB)
	wa, wb := "", ""
	if edgeATime != "" {
		wa = fmt.Sprintf(`,"when":%s`, edgeATime)
	}
	if edgeBTime != "" {
		wb = fmt.Sprintf(`,"when":%s`, edgeBTime)
	}
	edges := fmt.Sprintf(`[
		{"id":%q,"type":"part_of","from":%q,"to":%q%s},
		{"id":%q,"type":"part_of","from":%q,"to":%q%s}
	]`, idEdge, idNodeB, idNodeC, wa, idEdge2, idNodeC, idNodeB, wb)
	return layerWith("", nodes, edges)
}

func TestPartOfCycles(t *testing.T) {
	tests := []struct {
		name      string
		raw       string
		wantState layer.ValidationState
		wantErr   error
		wantWarn  error
	}{
		{
			name:      "пересекающиеся периоды",
			raw:       cycleLayer(tvInterval("1000", "1200", ""), tvInterval("1100", "1300", ""), "", ""),
			wantState: layer.ValidationInvalid,
			wantErr:   layer.ErrCycle,
		},
		{
			name:      "непересекающиеся периоды",
			raw:       cycleLayer(tvInterval("1000", "1100", ""), tvInterval("1200", "1300", ""), "", ""),
			wantState: layer.ValidationValid,
		},
		{
			name:      "несопоставимые календари",
			raw:       cycleLayer(tvInterval("1000", "1200", "Mayan"), tvInterval("1100", "1300", "G"), "", ""),
			wantState: layer.ValidationWarning,
			wantWarn:  layer.ErrIncompleteCheck,
		},
		{
			name:      "открытая граница",
			raw:       cycleLayer(fmt.Sprintf(`{"kind":"interval","raw":"x","from":%s}`, bound("1000", "gte")), tvInterval("1100", "1300", ""), "", ""),
			wantState: layer.ValidationWarning,
			wantWarn:  layer.ErrIncompleteCheck,
		},
		{
			name:      "даты отсутствуют",
			raw:       cycleLayer("", "", "", ""),
			wantState: layer.ValidationWarning,
			wantWarn:  layer.ErrIncompleteCheck,
		},
		{
			name:      "пересечение задано временем рёбер",
			raw:       cycleLayer("", "", tvInterval("1000", "1200", ""), tvInterval("1100", "1300", "")),
			wantState: layer.ValidationInvalid,
			wantErr:   layer.ErrCycle,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := decodeLayer(t, tt.raw).Validate()
			requireState(t, res, tt.wantState, tt.wantErr, tt.wantWarn)
		})
	}
}

func TestRecursiveCitationReferences(t *testing.T) {
	const badSrc = "01900000-0000-7000-8000-0000000000ff"
	tests := []referenceCase{
		{
			name:      "все цитирования на существующий источник",
			nodes:     fmt.Sprintf(`[{"id":%q,"kind":"event","label":"E","alt_names":[{"value":"A","citations":[{"source_id":%q}]}],"whens":[{"value":{"kind":"instant","raw":"1000","from":%s},"citations":[{"source_id":%q}]}],"geoms":[{"geojson":{"type":"Point","coordinates":[1,2]},"precision":"point","citations":[{"source_id":%q}]}],"citations":[{"source_id":%q}]},{"id":%q,"kind":"place","label":"P"}]`, idEvt, idSrc, bound("1000", "eq"), idSrc, idSrc, idSrc, idPlc),
			edges:     fmt.Sprintf(`[{"id":%q,"type":"at","from":%q,"to":%q,"citations":[{"source_id":%q}]}]`, idEdge, idEvt, idPlc, idSrc),
			wantState: layer.ValidationValid,
		},
		{
			name:      "битый source_id в node.citations",
			nodes:     fmt.Sprintf(`[{"id":%q,"kind":"event","label":"E","citations":[{"source_id":%q}]},{"id":%q,"kind":"place","label":"P"}]`, idEvt, badSrc, idPlc),
			wantState: layer.ValidationInvalid,
			wantErr:   layer.ErrUnknownReference,
		},
		{
			name:      "битый source_id в alt_names",
			nodes:     fmt.Sprintf(`[{"id":%q,"kind":"event","label":"E","alt_names":[{"value":"A","citations":[{"source_id":%q}]}]},{"id":%q,"kind":"place","label":"P"}]`, idEvt, badSrc, idPlc),
			wantState: layer.ValidationInvalid,
			wantErr:   layer.ErrUnknownReference,
		},
		{
			name:      "битый source_id в geoms",
			nodes:     fmt.Sprintf(`[{"id":%q,"kind":"event","label":"E","geoms":[{"geojson":{"type":"Point","coordinates":[1,2]},"precision":"point","citations":[{"source_id":%q}]}]},{"id":%q,"kind":"place","label":"P"}]`, idEvt, badSrc, idPlc),
			wantState: layer.ValidationInvalid,
			wantErr:   layer.ErrUnknownReference,
		},
		{
			name:      "битый source_id в edge.citations",
			edges:     fmt.Sprintf(`[{"id":%q,"type":"at","from":%q,"to":%q,"citations":[{"source_id":%q}]}]`, idEdge, idEvt, idPlc, badSrc),
			wantState: layer.ValidationInvalid,
			wantErr:   layer.ErrUnknownReference,
		},
	}
	runReferenceCases(t, tests)
}

type referenceCase struct {
	name      string
	sources   string
	nodes     string
	edges     string
	wantState layer.ValidationState
	wantErr   error
}

func runReferenceCases(t *testing.T, tests []referenceCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := decodeLayer(t, layerWith(tt.sources, tt.nodes, tt.edges)).Validate()
			requireState(t, res, tt.wantState, tt.wantErr, nil)
		})
	}
}

func TestReferenceAndIDInvariants(t *testing.T) {
	runReferenceCases(t, []referenceCase{
		{
			name:      "не-UUIDv7 в source_id",
			nodes:     fmt.Sprintf(`[{"id":%q,"kind":"event","label":"E","citations":[{"source_id":"6ba7c828-ba78-11d3-8a39-0800200c9a66"}]},{"id":%q,"kind":"place","label":"P"}]`, idEvt, idPlc),
			wantState: layer.ValidationInvalid,
			wantErr:   layer.ErrInvalidID,
		},
		{
			name:      "object_id на узел kind=place",
			sources:   fmt.Sprintf(`[{"id":%q,"title":"S","added_at":"2026-12-28","object_id":%q}]`, idSrc, idPlc),
			wantState: layer.ValidationInvalid,
			wantErr:   layer.ErrUnknownReference,
		},
		{
			name:      "object_id на узел kind=object",
			sources:   fmt.Sprintf(`[{"id":%q,"title":"S","added_at":"2026-12-28","object_id":%q}]`, idSrc, idObj),
			nodes:     fmt.Sprintf(`[{"id":%q,"kind":"event","label":"E"},{"id":%q,"kind":"place","label":"P"},{"id":%q,"kind":"object","label":"O"}]`, idEvt, idPlc, idObj),
			wantState: layer.ValidationValid,
		},
		{
			name:      "повторяющийся id в слое",
			edges:     fmt.Sprintf(`[{"id":%q,"type":"at","from":%q,"to":%q}]`, idEvt, idEvt, idPlc),
			wantState: layer.ValidationInvalid,
			wantErr:   layer.ErrDuplicateID,
		},
	})
}

func geoLayer(geom string) string {
	nodes := fmt.Sprintf(`[{"id":%q,"kind":"event","label":"E"},{"id":%q,"kind":"place","label":"P","geoms":[%s]}]`,
		idEvt, idPlc, geom)
	return layerWith("", nodes, defaultEdges())
}

func TestGeoRFC7946(t *testing.T) {
	square := `[[0,0],[1,0],[1,1],[0,1],[0,0]]`
	tests := []struct {
		name      string
		geom      string
		wantState layer.ValidationState
	}{
		{name: "Point", geom: `{"geojson":{"type":"Point","coordinates":[30.5,50.25]},"precision":"point"}`, wantState: layer.ValidationValid},
		{name: "Point с высотой и границами", geom: `{"geojson":{"type":"Point","coordinates":[-180,90,100]},"precision":"area"}`, wantState: layer.ValidationValid},
		{name: "lon > 180", geom: `{"geojson":{"type":"Point","coordinates":[181,0]},"precision":"point"}`, wantState: layer.ValidationInvalid},
		{name: "lat < -90", geom: `{"geojson":{"type":"Point","coordinates":[0,-91]},"precision":"point"}`, wantState: layer.ValidationInvalid},
		{name: "пустые координаты", geom: `{"geojson":{"type":"Point","coordinates":[]},"precision":"point"}`, wantState: layer.ValidationInvalid},
		{name: "LineString", geom: `{"geojson":{"type":"LineString","coordinates":[[0,0],[1,1]]},"precision":"district"}`, wantState: layer.ValidationValid},
		{name: "LineString из одной точки", geom: `{"geojson":{"type":"LineString","coordinates":[[0,0]]},"precision":"district"}`, wantState: layer.ValidationInvalid},
		{name: "Polygon", geom: fmt.Sprintf(`{"geojson":{"type":"Polygon","coordinates":[%s]},"precision":"area"}`, square), wantState: layer.ValidationValid},
		{name: "Polygon незамкнутое кольцо", geom: `{"geojson":{"type":"Polygon","coordinates":[[[0,0],[1,0],[1,1],[0,1]]]},"precision":"area"}`, wantState: layer.ValidationInvalid},
		{name: "Polygon вырожденное кольцо", geom: `{"geojson":{"type":"Polygon","coordinates":[[[0,0],[1,0],[2,0],[0,0]]]},"precision":"area"}`, wantState: layer.ValidationInvalid},
		{name: "MultiPoint", geom: `{"geojson":{"type":"MultiPoint","coordinates":[[0,0],[1,1]]},"precision":"settlement"}`, wantState: layer.ValidationValid},
		{name: "MultiLineString", geom: `{"geojson":{"type":"MultiLineString","coordinates":[[[0,0],[1,1]]]},"precision":"district"}`, wantState: layer.ValidationValid},
		{name: "MultiPolygon", geom: fmt.Sprintf(`{"geojson":{"type":"MultiPolygon","coordinates":[[%s]]},"precision":"area"}`, square), wantState: layer.ValidationValid},
		{name: "GeometryCollection", geom: fmt.Sprintf(`{"geojson":{"type":"GeometryCollection","geometries":[{"type":"Point","coordinates":[1,2]},{"type":"Polygon","coordinates":[%s]}]},"precision":"area"}`, square), wantState: layer.ValidationValid},
		{name: "неизвестный тип", geom: `{"geojson":{"type":"Triangle","coordinates":[0,0]},"precision":"point"}`, wantState: layer.ValidationInvalid},
		{name: "недопустимая precision", geom: `{"geojson":{"type":"Point","coordinates":[0,0]},"precision":"exact"}`, wantState: layer.ValidationInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := decodeLayer(t, geoLayer(tt.geom)).Validate()
			wantErr := error(nil)
			if tt.wantState == layer.ValidationInvalid {
				wantErr = layer.ErrInvalidGeometry
			}
			requireState(t, res, tt.wantState, wantErr, nil)
		})
	}
}

func assertGeoJSONUnchanged(t *testing.T, encoded, geom string) {
	t.Helper()
	var got struct {
		Nodes []struct {
			Geoms []struct {
				GeoJSON map[string]any `json:"geojson"`
			} `json:"geoms"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal([]byte(encoded), &got); err != nil {
		t.Fatalf("разбор JSON: %v", err)
	}
	var want map[string]any
	if err := json.Unmarshal([]byte(geom), &want); err != nil {
		t.Fatalf("разбор ожидаемой геометрии: %v", err)
	}
	if len(got.Nodes) < 2 || len(got.Nodes[1].Geoms) != 1 ||
		!reflect.DeepEqual(got.Nodes[1].Geoms[0].GeoJSON, want["geojson"]) {
		t.Fatalf("исходная геометрия не сохранена: %s", encoded)
	}
}

func TestGeoAntimeridianWarning(t *testing.T) {
	crossingLine := `[[170,0],[-170,10]]`
	crossingRing := `[[170,0],[-170,0],[-170,10],[170,10],[170,0]]`
	tests := []struct {
		name     string
		geom     string
		wantWarn bool
	}{
		{
			name:     "LineString через антимеридиан",
			geom:     fmt.Sprintf(`{"geojson":{"type":"LineString","coordinates":%s},"precision":"district"}`, crossingLine),
			wantWarn: true,
		},
		{
			name:     "Polygon через антимеридиан",
			geom:     fmt.Sprintf(`{"geojson":{"type":"Polygon","coordinates":[%s]},"precision":"area"}`, crossingRing),
			wantWarn: true,
		},
		{
			name:     "MultiLineString через антимеридиан",
			geom:     fmt.Sprintf(`{"geojson":{"type":"MultiLineString","coordinates":[%s]},"precision":"district"}`, crossingLine),
			wantWarn: true,
		},
		{
			name:     "MultiPolygon через антимеридиан",
			geom:     fmt.Sprintf(`{"geojson":{"type":"MultiPolygon","coordinates":[[%s]]},"precision":"area"}`, crossingRing),
			wantWarn: true,
		},
		{
			name:     "GeometryCollection через антимеридиан",
			geom:     fmt.Sprintf(`{"geojson":{"type":"GeometryCollection","geometries":[{"type":"LineString","coordinates":%s}]},"precision":"district"}`, crossingLine),
			wantWarn: true,
		},
		{
			name:     "разность долгот ровно 180 без предупреждения",
			geom:     `{"geojson":{"type":"LineString","coordinates":[[-90,0],[90,0]]},"precision":"district"}`,
			wantWarn: false,
		},
		{
			name:     "MultiPoint не образует отрезков",
			geom:     `{"geojson":{"type":"MultiPoint","coordinates":[[170,0],[-170,0]]},"precision":"point"}`,
			wantWarn: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw := geoLayer(tt.geom)
			res := decodeLayer(t, raw).Validate()
			if tt.wantWarn {
				requireState(t, res, layer.ValidationWarning, nil, layer.ErrIncompleteCheck)
			} else {
				requireState(t, res, layer.ValidationValid, nil, nil)
			}
			var buf bytes.Buffer
			if err := layer.Encode(&buf, decodeLayer(t, raw)); err != nil {
				t.Fatalf("Encode вернул ошибку: %v", err)
			}
			assertGeoJSONUnchanged(t, buf.String(), tt.geom)
		})
	}
}

func TestClaimMetaRejectedAndStatus(t *testing.T) {
	tests := []struct {
		name      string
		meta      string
		wantState layer.ValidationState
	}{
		{name: "rejected без note и citations", meta: `,"status":"rejected"`, wantState: layer.ValidationInvalid},
		{name: "rejected с note", meta: `,"status":"rejected","note":"опровергнуто"`, wantState: layer.ValidationValid},
		{name: "rejected с citation", meta: fmt.Sprintf(`,"status":"rejected","citations":[{"source_id":%q}]`, idSrc), wantState: layer.ValidationValid},
		{name: "неизвестный status", meta: `,"status":"maybe"`, wantState: layer.ValidationInvalid},
		{name: "неизвестный confidence", meta: fmt.Sprintf(`,"citations":[{"source_id":%q,"confidence":"magic"}]`, idSrc), wantState: layer.ValidationInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nodes := fmt.Sprintf(`[{"id":%q,"kind":"event","label":"E"%s},{"id":%q,"kind":"place","label":"P"}]`,
				idEvt, tt.meta, idPlc)
			res := decodeLayer(t, layerWith("", nodes, defaultEdges())).Validate()
			wantErr := error(nil)
			if tt.wantState == layer.ValidationInvalid {
				wantErr = layer.ErrInvalidClaim
			}
			requireState(t, res, tt.wantState, wantErr, nil)
		})
	}
}

func testAllKindsNodes() string {
	return fmt.Sprintf(`[
		{"id":%q,"kind":"event","label":"E"},
		{"id":%q,"kind":"place","label":"P"},
		{"id":%q,"kind":"actor","label":"A"},
		{"id":%q,"kind":"object","label":"O"}
	]`, idEvt, idPlc, idAct, idObj)
}

func TestEdgeDirections(t *testing.T) {
	tests := []struct {
		name      string
		edge      string
		wantState layer.ValidationState
	}{
		{name: "participated actor -> event", edge: fmt.Sprintf(`{"id":%q,"type":"participated","from":%q,"to":%q}`, idEdge, idAct, idEvt), wantState: layer.ValidationValid},
		{name: "participated object -> event", edge: fmt.Sprintf(`{"id":%q,"type":"participated","from":%q,"to":%q}`, idEdge, idObj, idEvt), wantState: layer.ValidationValid},
		{name: "participated event -> event", edge: fmt.Sprintf(`{"id":%q,"type":"participated","from":%q,"to":%q}`, idEdge, idEvt, idEvt), wantState: layer.ValidationInvalid},
		{name: "at event -> place", edge: fmt.Sprintf(`{"id":%q,"type":"at","from":%q,"to":%q}`, idEdge, idEvt, idPlc), wantState: layer.ValidationValid},
		{name: "at place -> place", edge: fmt.Sprintf(`{"id":%q,"type":"at","from":%q,"to":%q}`, idEdge, idPlc, idPlc), wantState: layer.ValidationInvalid},
		{name: "part_of разные kind", edge: fmt.Sprintf(`{"id":%q,"type":"part_of","from":%q,"to":%q}`, idEdge, idAct, idObj), wantState: layer.ValidationInvalid},
		{name: "part_of одинаковый kind", edge: fmt.Sprintf(`{"id":%q,"type":"part_of","from":%q,"to":%q}`, idEdge, idAct, idAct), wantState: layer.ValidationInvalid},
		{name: "related directed role", edge: fmt.Sprintf(`{"id":%q,"type":"related","from":%q,"to":%q,"role":"caused","directed":true}`, idEdge, idEvt, idAct), wantState: layer.ValidationValid},
		{name: "related directed role с directed=false", edge: fmt.Sprintf(`{"id":%q,"type":"related","from":%q,"to":%q,"role":"parent","directed":false}`, idEdge, idAct, idAct), wantState: layer.ValidationInvalid},
		{name: "related same_as directed=false", edge: fmt.Sprintf(`{"id":%q,"type":"related","from":%q,"to":%q,"role":"same_as","directed":false}`, idEdge, idAct, idObj), wantState: layer.ValidationValid},
		{name: "related same_as самоссылка", edge: fmt.Sprintf(`{"id":%q,"type":"related","from":%q,"to":%q,"role":"same_as","directed":false}`, idEdge, idAct, idAct), wantState: layer.ValidationInvalid},
		{name: "related неизвестный role directed=false", edge: fmt.Sprintf(`{"id":%q,"type":"related","from":%q,"to":%q,"role":"custom","directed":false}`, idEdge, idEvt, idPlc), wantState: layer.ValidationValid},
		{name: "неизвестный type", edge: fmt.Sprintf(`{"id":%q,"type":"owns","from":%q,"to":%q}`, idEdge, idAct, idObj), wantState: layer.ValidationInvalid},
		{name: "отсутствующий узел", edge: fmt.Sprintf(`{"id":%q,"type":"at","from":%q,"to":%q}`, idEdge, idEvt, idSrc), wantState: layer.ValidationInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := decodeLayer(t, layerWith("", testAllKindsNodes(), fmt.Sprintf(`[%s]`, tt.edge))).Validate()
			wantErr := error(nil)
			if tt.wantState == layer.ValidationInvalid {
				wantErr = layer.ErrInvalidEdge
				if strings.Contains(tt.name, "отсутствующий") {
					wantErr = layer.ErrUnknownReference
				}
			}
			requireState(t, res, tt.wantState, wantErr, nil)
		})
	}
}

func TestSelectCurrent(t *testing.T) {
	mkWhen := func(status, at string) layer.When {
		return layer.When{
			ClaimMeta: layer.ClaimMeta{Status: status},
			Value: layer.TimeValue{
				Kind: layer.TimeInstant,
				Raw:  at,
				From: &layer.Bound{At: at, Op: layer.OpEq},
			},
		}
	}
	tests := []struct {
		name  string
		whens []layer.When
		want  int
	}{
		{name: "confirmed важнее hypothesis", whens: []layer.When{mkWhen(layer.StatusHypothesis, "1500"), mkWhen(layer.StatusConfirmed, "1000")}, want: 1},
		{name: "более поздняя дата при равном статусе", whens: []layer.When{mkWhen(layer.StatusConfirmed, "1000"), mkWhen(layer.StatusConfirmed, "1500")}, want: 1},
		{name: "равные даты — первый индекс", whens: []layer.When{mkWhen("", "1000"), mkWhen("", "1000")}, want: 0},
		{name: "rejected последний", whens: []layer.When{mkWhen(layer.StatusRejected, "2000"), mkWhen(layer.StatusDisputed, "1000")}, want: 1},
		{name: "пустой срез", whens: nil, want: -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := layer.SelectWhen(tt.whens, "G"); got != tt.want {
				t.Fatalf("SelectWhen = %d, ожидалось %d", got, tt.want)
			}
		})
	}
	geoms := []layer.Geom{
		{ClaimMeta: layer.ClaimMeta{Status: layer.StatusDisputed}},
		{ClaimMeta: layer.ClaimMeta{Status: layer.StatusConfirmed}},
	}
	if got := layer.SelectGeom(geoms, "G"); got != 1 {
		t.Fatalf("SelectGeom = %d, ожидалось 1", got)
	}
	names := []layer.AltName{
		{Value: "первое", ClaimMeta: layer.ClaimMeta{Status: layer.StatusConfirmed}},
		{Value: "второе", ClaimMeta: layer.ClaimMeta{Status: layer.StatusConfirmed}},
	}
	if got := layer.SelectAltName(names, "G"); got != 0 {
		t.Fatalf("SelectAltName = %d, ожидалось 0", got)
	}
}

func TestCodecErrors(t *testing.T) {
	if _, err := layer.Decode(nil); !errors.Is(err, layer.ErrInvalidFormat) {
		t.Fatalf("Decode(nil) = %v", err)
	}
	if _, err := layer.Decode(strings.NewReader("{bad")); !errors.Is(err, layer.ErrInvalidFormat) {
		t.Fatalf("Decode(некорректный JSON) = %v", err)
	}
	if _, err := layer.Decode(strings.NewReader(layerWith("", "", defaultEdges()) + `{"extra":1}`)); !errors.Is(err, layer.ErrInvalidFormat) {
		t.Fatalf("Decode(лишние данные) = %v", err)
	}
	if err := layer.Encode(nil, &layer.Layer{}); !errors.Is(err, layer.ErrInvalidFormat) {
		t.Fatalf("Encode(nil writer) = %v", err)
	}
	var buf bytes.Buffer
	if err := layer.Encode(&buf, nil); !errors.Is(err, layer.ErrInvalidFormat) {
		t.Fatalf("Encode(nil layer) = %v", err)
	}
}
