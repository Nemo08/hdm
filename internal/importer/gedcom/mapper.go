package gedcom

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/Nemo08/hdm/internal/domain/identity"
	"github.com/Nemo08/hdm/internal/domain/layer"
)

// Options задаёт опциональные метаданные создаваемого слоя.
type Options struct {
	Title  string
	Author string
	Now    func() time.Time
}

type rawProps struct {
	RawImport []string `json:"raw_import"`
	Sex       string   `json:"sex,omitempty"`
}

type rawBucket struct {
	lines []string
}

type nodeEntry struct {
	node   *layer.Node
	sex    string
	bucket *rawBucket
}

type edgeEntry struct {
	edge   *layer.Edge
	bucket *rawBucket
}

type sourceEntry struct {
	source *layer.Source
	bucket *rawBucket
}

type importer struct {
	opts           Options
	now            string
	sources        []*layer.Source
	sourceBuckets  []*sourceEntry
	nodes          []*nodeEntry
	edges          []*edgeEntry
	xrefIDs        map[string]string
	xrefTags       map[string]string
	recordIDs      map[*Record]string
	duplicateXrefs map[*Record]bool
	stubPersonIDs  map[string]string
	stubSourceIDs  map[string]string
	placeIDs       map[string]string
	edgeKeys       map[string]bool
	claims         map[int]*rawBucket
	layerB         *rawBucket
	err            error
}

// Import разбирает базовое подмножество GEDCOM в автономный слой LAYER v1
// без потери строк и без падений на неизвестных тегах или датах.
func Import(r io.Reader, opts Options) (*layer.Layer, error) {
	roots, lines, err := Parse(r)
	if err != nil {
		return nil, fmt.Errorf("разбор GEDCOM: %w", err)
	}
	i := newImporter(opts)
	i.registerXrefs(roots)
	for _, rec := range roots {
		i.mapTopLevel(rec)
	}
	if i.err != nil {
		return nil, fmt.Errorf("импорт GEDCOM: %w", i.err)
	}
	return i.finalize(lines)
}

func newImporter(opts Options) *importer {
	now := time.Now
	if opts.Now != nil {
		now = opts.Now
	}
	return &importer{
		opts:           opts,
		now:            now().UTC().Format(time.RFC3339),
		xrefIDs:        make(map[string]string),
		xrefTags:       make(map[string]string),
		recordIDs:      make(map[*Record]string),
		duplicateXrefs: make(map[*Record]bool),
		stubPersonIDs:  make(map[string]string),
		stubSourceIDs:  make(map[string]string),
		placeIDs:       make(map[string]string),
		edgeKeys:       make(map[string]bool),
		claims:         make(map[int]*rawBucket),
		layerB:         &rawBucket{},
	}
}

func (i *importer) newID() string {
	id, err := identity.New()
	if err != nil {
		if i.err == nil {
			i.err = err
		}
		return ""
	}
	return id.String()
}

func (i *importer) registerXrefs(roots []*Record) {
	for _, rec := range roots {
		if rec.Xref == "" {
			continue
		}
		id := i.newID()
		i.recordIDs[rec] = id
		if _, exists := i.xrefIDs[rec.Xref]; exists {
			i.duplicateXrefs[rec] = true
			continue
		}
		i.xrefIDs[rec.Xref] = id
		i.xrefTags[rec.Xref] = rec.Tag
	}
}

func (i *importer) idForRecord(rec *Record) string {
	if id, ok := i.recordIDs[rec]; ok {
		return id
	}
	return i.newID()
}

func (i *importer) duplicateXrefNote(rec *Record) []string {
	if !i.duplicateXrefs[rec] {
		return nil
	}
	return []string{fmt.Sprintf("0 %s %s ; повторное объявление XREF: запись получила собственный ID, ссылки разрешаются в исходное объявление", rec.Xref, rec.Tag)}
}

func (i *importer) mapTopLevel(rec *Record) {
	switch strings.ToUpper(rec.Tag) {
	case "SOUR":
		i.mapSource(rec)
	case "INDI":
		i.mapIndividual(rec)
	case "FAM":
		i.mapFamily(rec)
	default:
		// HEAD, TRLR и неизвестные верхнеуровневые записи остаются
		// в layer.props.raw_import без выдумывания новых сущностей.
		i.layerB.lines = append(i.layerB.lines, i.duplicateXrefNote(rec)...)
	}
}

func (i *importer) newNode(kind, subtype, label string) (*layer.Node, *rawBucket) {
	bucket := &rawBucket{}
	n := &layer.Node{
		ID:      i.newID(),
		Kind:    kind,
		Subtype: subtype,
		Label:   label,
	}
	i.nodes = append(i.nodes, &nodeEntry{node: n, bucket: bucket})
	return n, bucket
}

func (i *importer) newEdge(edge layer.Edge) *layer.Edge {
	bucket := &rawBucket{}
	edge.ID = i.newID()
	e := &edge
	i.edges = append(i.edges, &edgeEntry{edge: e, bucket: bucket})
	return e
}

func (i *importer) addUniqueEdge(edge layer.Edge) *layer.Edge {
	key := edge.Type + "|" + edge.Role + "|" + edge.From + "|" + edge.To
	if i.edgeKeys[key] {
		return nil
	}
	i.edgeKeys[key] = true
	return i.newEdge(edge)
}

func (i *importer) bucketForEdge(target *layer.Edge) *rawBucket {
	for _, e := range i.edges {
		if e.edge == target {
			return e.bucket
		}
	}
	return i.layerB
}

func recText(r *Record) string {
	if r == nil {
		return ""
	}
	return strings.TrimSpace(r.Text())
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func boolPtr(v bool) *bool {
	return &v
}

func (i *importer) mapSource(rec *Record) {
	bucket := &rawBucket{}
	fallback := firstNonEmpty(strings.Trim(rec.Xref, "@"), "SOUR")
	s := &layer.Source{
		ID:      i.idForRecord(rec),
		Title:   firstNonEmpty(recText(rec.Child("TITL")), recText(rec.Child("ABBR")), fallback),
		Ref:     firstNonEmpty(recText(rec.Child("AUTH")), recText(rec.Child("PUBL"))),
		AddedAt: i.now,
	}
	i.sources = append(i.sources, s)
	claimTree(rec, bucket, i.claims)
	bucket.lines = append(bucket.lines, i.duplicateXrefNote(rec)...)
	i.sourceBuckets = append(i.sourceBuckets, &sourceEntry{source: s, bucket: bucket})
}

func cleanName(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "/", "")), " ")
}

func (i *importer) mapIndividual(rec *Record) {
	names := rec.ChildrenByTag("NAME")
	label := cleanName(recText(firstRecord(names)))
	altNames := make([]layer.AltName, 0, len(names))
	for idx, n := range names {
		raw := strings.TrimSpace(n.Text())
		if raw == "" {
			continue
		}
		if idx == 0 && cleanName(raw) == label {
			if raw != label {
				altNames = append(altNames, layer.AltName{Value: raw})
			}
			continue
		}
		altNames = append(altNames, layer.AltName{Value: raw})
	}
	if label == "" {
		label = firstNonEmpty(strings.Trim(rec.Xref, "@"), "INDI")
	}
	actor, bucket := i.newNode(layer.KindActor, "person", label)
	if rec.Xref != "" {
		actor.ID = i.idForRecord(rec)
	}
	actor.AltNames = altNames
	for _, entry := range i.nodes {
		if entry.node == actor {
			entry.sex = recText(rec.Child("SEX"))
		}
	}
	claimTree(rec, bucket, i.claims)
	bucket.lines = append(bucket.lines, i.duplicateXrefNote(rec)...)
	for _, ev := range rec.Children {
		if isEventTag(ev.Tag) {
			i.mapEvent(ev, []string{actor.ID}, "subject")
		}
	}
}

func firstRecord(recs []*Record) *Record {
	if len(recs) == 0 {
		return nil
	}
	return recs[0]
}

func isEventTag(tag string) bool {
	switch strings.ToUpper(tag) {
	case "BIRT", "DEAT", "MARR", "RESI", "EVEN":
		return true
	default:
		return false
	}
}

func eventSubtype(rec *Record) string {
	if strings.EqualFold(rec.Tag, "EVEN") {
		return firstNonEmpty(strings.ToLower(recText(rec.Child("TYPE"))), "even")
	}
	return strings.ToLower(rec.Tag)
}

func eventLabel(rec *Record, subtype string) string {
	labels := map[string]string{
		"birt": "Рождение",
		"deat": "Смерть",
		"marr": "Брак",
		"resi": "Проживание",
	}
	if label, ok := labels[subtype]; ok {
		return label
	}
	return firstNonEmpty(recText(rec.Child("TYPE")), "Событие")
}

func (i *importer) mapEvent(rec *Record, subjects []string, role string) *layer.Node {
	subtype := eventSubtype(rec)
	ev, bucket := i.newNode(layer.KindEvent, subtype, eventLabel(rec, subtype))
	claimTree(rec, bucket, i.claims)
	for _, subject := range subjects {
		if subject == "" {
			continue
		}
		i.newEdge(layer.Edge{
			Type:     layer.EdgeParticipated,
			From:     subject,
			To:       ev.ID,
			Directed: boolPtr(true),
			Role:     role,
		})
	}
	i.attachEventDate(ev, rec)
	for _, plac := range rec.ChildrenByTag("PLAC") {
		if placeID := i.mapPlace(plac); placeID != "" {
			i.addUniqueEdge(layer.Edge{Type: layer.EdgeAt, From: ev.ID, To: placeID})
		}
	}
	for _, sour := range rec.ChildrenByTag("SOUR") {
		ev.Citations = append(ev.Citations, i.citationsFrom(sour)...)
	}
	return ev
}

func (i *importer) attachEventDate(ev *layer.Node, rec *Record) {
	date := rec.Child("DATE")
	if date == nil {
		return
	}
	if tv, ok := ParseDate(date.Text()); ok {
		ev.Whens = []layer.When{{Value: tv}}
	}
}

func normalizePlace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func (i *importer) mapPlace(plac *Record) string {
	label := strings.TrimSpace(plac.Text())
	normalized := normalizePlace(label)
	if normalized == "" {
		return ""
	}
	if id, ok := i.placeIDs[normalized]; ok {
		return id
	}
	place, bucket := i.newNode(layer.KindPlace, "", label)
	i.placeIDs[normalized] = place.ID
	claimTree(plac, bucket, i.claims)
	if geom, ok := mapPoint(plac.Child("MAP")); ok {
		place.Geoms = []layer.Geom{geom}
	}
	return place.ID
}

func mapPoint(mp *Record) (layer.Geom, bool) {
	if mp == nil {
		return layer.Geom{}, false
	}
	lat, okLat := parseCoord(recText(mp.Child("LATI")), true)
	lon, okLon := parseCoord(recText(mp.Child("LONG")), false)
	if !okLat || !okLon || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return layer.Geom{}, false
	}
	coords, err := json.Marshal([]float64{lon, lat})
	if err != nil {
		return layer.Geom{}, false
	}
	return layer.Geom{
		GeoJSON:   layer.GeoJSON{Type: layer.GeoPoint, Coordinates: coords},
		Precision: layer.PrecisionSettlement,
	}, true
}

func parseCoord(s string, latitude bool) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	limit := 180.0
	if latitude {
		limit = 90.0
	}
	sign := 1.0
	if len(s) > 1 {
		switch strings.ToUpper(s[:1]) {
		case "N", "E":
			s = s[1:]
		case "S", "W":
			sign, s = -1, s[1:]
		}
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	v *= sign
	return v, v >= -limit && v <= limit
}

func pointerXrefs(recs []*Record) []string {
	var out []string
	for _, r := range recs {
		if v := strings.TrimSpace(r.Value); v != "" {
			out = append(out, v)
		}
	}
	return out
}

const stubPersonNote = "узел создан по ссылке без объявления INDI в файле"

func (i *importer) personIDFor(ref string) string {
	if id, ok := i.xrefIDs[ref]; ok {
		return id
	}
	if id, ok := i.stubPersonIDs[ref]; ok {
		return id
	}
	n, bucket := i.newNode(layer.KindActor, "person", strings.Trim(ref, "@"))
	n.Status = layer.StatusHypothesis
	n.Note = stubPersonNote
	bucket.lines = append(bucket.lines, "0 "+ref+" INDI ; заглушка: "+stubPersonNote)
	i.stubPersonIDs[ref] = n.ID
	return n.ID
}

func (i *importer) familyCitations(rec *Record) []layer.Citation {
	sours := rec.ChildrenByTag("SOUR")
	out := make([]layer.Citation, 0, len(sours))
	for _, sour := range sours {
		out = append(out, i.citationsFrom(sour)...)
	}
	return out
}

const parentHypothesisNote = "связь выведена из записи FAM и не подтверждает биологическое родительство"

func (i *importer) mapFamily(rec *Record) {
	parents := append(pointerXrefs(rec.ChildrenByTag("HUSB")), pointerXrefs(rec.ChildrenByTag("WIFE"))...)
	children := pointerXrefs(rec.ChildrenByTag("CHIL"))
	citations := i.familyCitations(rec)
	var firstEdge *layer.Edge
	for _, child := range children {
		childID := i.personIDFor(child)
		for _, parent := range parents {
			e := i.addUniqueEdge(layer.Edge{
				Type:     layer.EdgeRelated,
				Role:     "parent",
				Directed: boolPtr(true),
				From:     i.personIDFor(parent),
				To:       childID,
				ClaimMeta: layer.ClaimMeta{
					Status:    layer.StatusHypothesis,
					Note:      parentHypothesisNote,
					Citations: citations,
				},
			})
			if firstEdge == nil && e != nil {
				firstEdge = e
			}
		}
	}
	familyBucket := i.layerB
	if firstEdge != nil {
		familyBucket = i.bucketForEdge(firstEdge)
	}
	claimTree(rec, familyBucket, i.claims)
	familyBucket.lines = append(familyBucket.lines, i.duplicateXrefNote(rec)...)
	parentIDs := make([]string, 0, len(parents))
	for _, p := range parents {
		parentIDs = append(parentIDs, i.personIDFor(p))
	}
	for _, marr := range rec.ChildrenByTag("MARR") {
		ev := i.mapEvent(marr, parentIDs, "spouse")
		ev.Citations = append(ev.Citations, citations...)
	}
}

func sourceText(sour *Record) *Record {
	data := sour.Child("DATA")
	if data == nil {
		return nil
	}
	return data.Child("TEXT")
}

func confidenceFrom(quay string) string {
	switch strings.TrimSpace(quay) {
	case "3":
		return layer.ConfidenceDirect
	case "2":
		return layer.ConfidenceIndirect
	case "0", "1":
		return layer.ConfidenceUncertain
	default:
		return ""
	}
}

func (i *importer) citationsFrom(sour *Record) []layer.Citation {
	return []layer.Citation{{
		SourceID:   i.sourceIDForRef(strings.TrimSpace(sour.Value)),
		Locator:    recText(sour.Child("PAGE")),
		Quote:      recText(sourceText(sour)),
		Confidence: confidenceFrom(recText(sour.Child("QUAY"))),
	}}
}

func (i *importer) sourceIDForRef(ref string) string {
	if strings.HasPrefix(ref, "@") && strings.HasSuffix(ref, "@") && len(ref) > 2 {
		if tag, declared := i.xrefTags[ref]; declared && tag == "SOUR" {
			return i.xrefIDs[ref]
		}
	}
	if id, ok := i.stubSourceIDs[ref]; ok {
		return id
	}
	title := firstNonEmpty(ref, "SOUR")
	stub, bucket := &layer.Source{
		ID:      i.newID(),
		Title:   title,
		AddedAt: i.now,
	}, &rawBucket{}
	bucket.lines = append(bucket.lines, "0 "+ref+" SOUR ; заглушка: источник не объявлен в файле")
	stub.Props = rawPropsJSON("", bucket.lines)
	i.sources = append(i.sources, stub)
	i.stubSourceIDs[ref] = stub.ID
	return stub.ID
}

func (i *importer) finalize(lines []Line) (*layer.Layer, error) {
	for _, ln := range lines {
		bucket := i.claims[ln.Index]
		if bucket == nil {
			bucket = i.layerB
		}
		bucket.lines = append(bucket.lines, ln.Raw)
	}
	for _, e := range i.nodes {
		e.node.Props = rawPropsJSON(e.sex, e.bucket.lines)
	}
	for _, e := range i.edges {
		e.edge.Props = rawPropsJSON("", e.bucket.lines)
	}
	for _, e := range i.sourceBuckets {
		if e.source.Props == nil {
			e.source.Props = rawPropsJSON("", e.bucket.lines)
		}
	}
	l := i.buildLayer()
	if len(i.layerB.lines) == 0 {
		return l, nil
	}
	return withLayerProps(l, i.layerB.lines)
}

func (i *importer) buildLayer() *layer.Layer {
	l := &layer.Layer{
		FormatVersion: layer.SupportedFormatVersion,
		ID:            i.newID(),
		Version:       1,
		UpdatedAt:     i.now,
		Title:         i.opts.Title,
		Sources:       make([]layer.Source, 0, len(i.sources)),
		Nodes:         make([]layer.Node, 0, len(i.nodes)),
		Edges:         make([]layer.Edge, 0, len(i.edges)),
	}
	if i.opts.Author != "" {
		l.Author = []layer.Author{{Name: i.opts.Author}}
	}
	for _, s := range i.sources {
		l.Sources = append(l.Sources, *s)
	}
	for _, e := range i.nodes {
		l.Nodes = append(l.Nodes, *e.node)
	}
	for _, e := range i.edges {
		l.Edges = append(l.Edges, *e.edge)
	}
	return l
}

func withLayerProps(l *layer.Layer, lines []string) (*layer.Layer, error) {
	encoded, err := json.Marshal(l)
	if err != nil {
		return nil, fmt.Errorf("кодирование слоя: %w", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		return nil, fmt.Errorf("разбор слоя: %w", err)
	}
	props, err := json.Marshal(rawProps{RawImport: lines})
	if err != nil {
		return nil, fmt.Errorf("кодирование raw_import: %w", err)
	}
	fields["props"] = props
	encoded, err = json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("кодирование слоя: %w", err)
	}
	out, err := layer.Decode(bytes.NewReader(encoded))
	if err != nil {
		return nil, fmt.Errorf("чтение слоя: %w", err)
	}
	return out, nil
}

func rawPropsJSON(sex string, lines []string) json.RawMessage {
	if sex == "" && len(lines) == 0 {
		return nil
	}
	encoded, err := json.Marshal(rawProps{RawImport: lines, Sex: sex})
	if err != nil {
		return nil
	}
	return encoded
}
