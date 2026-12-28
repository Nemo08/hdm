'use strict';

const fs = require('fs');
const path = require('path');
const vm = require('vm');
const { test } = require('node:test');

function loadAdapter() {
  const code = fs.readFileSync(path.join(__dirname, 'data-adapter.js'), 'utf8');
  const sandbox = { window: {}, console: console };
  vm.createContext(sandbox);
  vm.runInContext(code, sandbox);
  return sandbox.window.HDMDataAdapter;
}

// Small stable fixture for structural assertions; the shipped demo files are
// checked separately by 'shipped demo layers load cleanly' below.
const DEMO_LAYER = fs.readFileSync(path.join(__dirname, 'demo-layer-fixture.json'), 'utf8');

function minimalLayer(id, nodes, edges) {
  return {
    format_version: 1,
    id: id,
    version: 1,
    updated_at: '2026-01-01T00:00:00Z',
    nodes: nodes || [],
    edges: edges || [],
    sources: []
  };
}

test('empty adapter state (project tree startup)', function () {
  const adapter = loadAdapter();
  if (adapter.getLayers().length !== 0) { throw new Error('getLayers must be empty'); }
  const graph = adapter.getGraphData();
  if (graph.people.length || graph.familyEvents.length || graph.historicalEvents.length || graph.edges.length) {
    throw new Error('graph data must be empty');
  }
  const map = adapter.getMapData();
  if (map.locations.length || map.geoEvents.length) { throw new Error('map data must be empty'); }
  if (adapter.getLayerObjects().length !== 0) { throw new Error('objects must be empty'); }
  if (adapter.getLayerInfo() !== null) { throw new Error('getLayerInfo must be null'); }
  if (adapter.getObjectById('anything') !== null) { throw new Error('index must be empty'); }
});

test('LAYER demo file maps into adapter views', async function () {
  const adapter = loadAdapter();
  const info = await adapter.loadLayerText(DEMO_LAYER);
  if (!info || info.readOnly !== false || info.format_version !== 1 || !info.uid) {
    throw new Error('info: ' + JSON.stringify(info));
  }
  const entries = adapter.getLayers();
  if (entries.length !== 1) { throw new Error('entries: ' + entries.length); }
  const entry = entries[0];
  if (entry.uid !== info.uid) { throw new Error('entry uid mismatch'); }

  // Real counts per group.
  const c = entry.counts;
  if (c.actor !== 4 || c.event !== 1 || c.place !== 2 || c.object !== 1 || c.edges !== 4) {
    throw new Error('counts: ' + JSON.stringify(c));
  }

  // Metadata is preserved; missing fields are not invented.
  const meta = entry.meta;
  if (meta.title !== 'Демо-слой LAYER') { throw new Error('meta.title: ' + meta.title); }
  if (meta.id !== '01900000-0000-7000-8000-000000000001') { throw new Error('meta.id'); }
  if (meta.format_version !== 1 || meta.version !== 1) { throw new Error('meta version fields'); }
  if (meta.updated_at !== '2026-12-28T10:00:00Z') { throw new Error('meta.updated_at'); }
  if (meta.calendar_default !== 'G') { throw new Error('meta.calendar_default'); }
  if (meta.author !== undefined || meta.license !== undefined || meta.citation !== undefined) {
    throw new Error('missing meta fields must stay absent: ' + JSON.stringify(meta));
  }

  const graph = adapter.getGraphData();
  const people = graph.people;
  if (people.length !== 4) { throw new Error('people: ' + people.length); }
  const byName = {};
  people.forEach(p => { byName[p.name] = p; });
  // birth/death are never invented from whens; raw whens stay intact.
  const ivan = byName['Иван Петрович'];
  if (ivan.birth !== null || ivan.death !== null) {
    throw new Error('birth/death must stay null: ' + JSON.stringify(ivan));
  }
  if (!Array.isArray(ivan.whens) || ivan.whens.length !== 2
    || ivan.whens[0].value.raw !== '1920' || ivan.whens[1].value.raw !== '2000') {
    throw new Error('Иван whens must stay raw: ' + JSON.stringify(ivan.whens));
  }
  if (byName['Борис'].birth !== null || byName['Борис'].death !== null) {
    throw new Error('Борис: ' + JSON.stringify(byName['Борис']));
  }
  if (byName['Цезарь'].birth !== null || byName['Цезарь'].death !== null) {
    throw new Error('Цезарь: ' + JSON.stringify(byName['Цезарь']));
  }
  if (people[0].status !== 'hypothesis' || !people[0].note) {
    throw new Error('claim_meta не переданы: ' + JSON.stringify(people[0]));
  }
  if (!people.every(p => p.layerId === entry.uid)) { throw new Error('people layerId'); }
  // No life-line events are invented from whens.
  if (graph.familyEvents.some(e => e.kind === 'life' || e.type === 'life')) {
    throw new Error('life events must not be invented: ' + JSON.stringify(graph.familyEvents.map(e => e.id)));
  }
  if (graph.familyEvents.length !== 1) {
    throw new Error('familyEvents must contain only real events: ' + JSON.stringify(graph.familyEvents.map(e => e.id)));
  }

  const edges = graph.edges;
  if (edges.length !== 4) { throw new Error('edges: ' + edges.length); }
  const atEdges = edges.filter(e => e.type === 'at');
  if (atEdges.length !== 2 || atEdges[0].role !== 'origin' || atEdges[1].role !== 'destination') {
    throw new Error('at edges: ' + JSON.stringify(atEdges));
  }
  if (!edges.every(e => e.directed === undefined || e.directed === true)) {
    throw new Error('directed не сохранён: ' + JSON.stringify(edges));
  }

  const map = adapter.getMapData();
  if (map.locations.length !== 2) { throw new Error('locations: ' + map.locations.length); }
  if (map.geoEvents.length !== 1) { throw new Error('geoEvents: ' + map.geoEvents.length); }
  const ev = map.geoEvents[0];
  if (!ev || ev.locId !== '01900000-0000-7000-8000-0000000000d1') {
    throw new Error('geoEvent locId: ' + (ev && ev.locId));
  }
  if (!map.locations.every(l => l.layerId === entry.uid)) { throw new Error('locations layerId'); }

  const objectId = '01900000-0000-7000-8000-0000000000e1';
  const obj = adapter.getObjectById(objectId);
  if (!obj || obj.kind !== 'object') { throw new Error('object not indexed: ' + JSON.stringify(obj)); }
  if (adapter.getObjectKind(objectId) !== 'object') { throw new Error('getObjectKind'); }
  const objs = adapter.getLayerObjects();
  if (objs.length !== 1 || objs[0].id !== objectId || objs[0].layerId !== entry.uid) {
    throw new Error('getLayerObjects: ' + JSON.stringify(objs));
  }

  // Event with at-edge binding must expose the place.
  const event = graph.familyEvents.find(e => e.id === '01900000-0000-7000-8000-0000000000c1');
  if (!event || event.locId !== '01900000-0000-7000-8000-0000000000d1') {
    throw new Error('event locId: ' + JSON.stringify(event));
  }
  if (event.lane !== byName['Иван Петрович'].lane) {
    throw new Error('event lane должен совпадать с линией жизни субъекта: ' + event.lane + ' vs ' + byName['Иван Петрович'].lane);
  }
  if (event.kind !== 'event') { throw new Error('event kind: ' + event.kind); }
});

test('second layer is independent and lanes stay unique', async function () {
  const adapter = loadAdapter();
  const info1 = await adapter.loadLayerText(DEMO_LAYER);
  // Clone with a different id/title to keep node ids unique across entries.
  const layer2 = JSON.parse(DEMO_LAYER);
  layer2.id = '01900000-0000-7000-8000-000000000002';
  layer2.title = 'Второй слой';
  const idMap = {};
  layer2.nodes = layer2.nodes.map((n, i) => {
    const newId = n.id.slice(0, -1) + String(i + 2);
    idMap[n.id] = newId;
    return Object.assign({}, n, { id: newId });
  });
  layer2.edges = layer2.edges.map((e, i) => ({
    id: e.id.slice(0, -1) + String(i + 5),
    type: e.type,
    from: idMap[e.from],
    to: idMap[e.to],
    directed: e.directed,
    role: e.role
  }));
  const info2 = await adapter.loadLayerText(JSON.stringify(layer2));
  if (info1.uid === info2.uid) { throw new Error('uids must differ'); }

  const entries = adapter.getLayers();
  if (entries.length !== 2) { throw new Error('entries: ' + entries.length); }
  if (adapter.getLayerEntry(info1.uid) === null || adapter.getLayerEntry(info2.uid) === null) {
    throw new Error('getLayerEntry');
  }

  const graph = adapter.getGraphData();
  if (graph.people.length !== 8) { throw new Error('people: ' + graph.people.length); }
  const lanes = graph.people.map(p => p.lane);
  if (new Set(lanes).size !== lanes.length) { throw new Error('lanes must be unique across entries: ' + JSON.stringify(lanes)); }
  if (graph.edges.length !== 8) { throw new Error('edges: ' + graph.edges.length); }

  const map = adapter.getMapData();
  if (map.locations.length !== 4) { throw new Error('locations: ' + map.locations.length); }
  if (map.geoEvents.length !== 2) { throw new Error('geoEvents: ' + map.geoEvents.length); }

  const objs = adapter.getLayerObjects();
  if (objs.length !== 2) { throw new Error('objects: ' + objs.length); }
  if (!objs.every(o => o.layerId)) { throw new Error('objects layerId'); }

  // Meta of the second entry.
  const meta2 = adapter.getLayerEntry(info2.uid).meta;
  if (meta2.title !== 'Второй слой') { throw new Error('meta2.title'); }
  if (adapter.getLayerInfo().uid !== info2.uid) { throw new Error('getLayerInfo must point to the last entry'); }
});

test('hiding a layer removes content from views but keeps the entry', async function () {
  const adapter = loadAdapter();
  const info = await adapter.loadLayerText(DEMO_LAYER);
  const uid = info.uid;

  adapter.setLayerVisible(uid, false);
  const entry = adapter.getLayerEntry(uid);
  if (entry.visible !== false) { throw new Error('entry.visible'); }
  if (adapter.getLayers().length !== 1) { throw new Error('entry must stay in the tree'); }
  if (adapter.getGraphData().people.length !== 0) { throw new Error('hidden people must be excluded'); }
  if (adapter.getGraphData().edges.length !== 0) { throw new Error('hidden edges must be excluded'); }
  if (adapter.getMapData().locations.length !== 0) { throw new Error('hidden locations must be excluded'); }
  if (adapter.getLayerObjects().length !== 0) { throw new Error('hidden objects must be excluded'); }
  // Data itself is not deleted.
  if (adapter.getObjectById('01900000-0000-7000-8000-0000000000b1') === null) {
    throw new Error('hidden layer data must stay resolvable by id');
  }

  adapter.setLayerVisible(uid, true);
  if (adapter.getGraphData().people.length !== 4) { throw new Error('people must return after show'); }
  if (adapter.getMapData().locations.length !== 2) { throw new Error('locations must return after show'); }
});

test('invalid JSON does not corrupt loaded entries', async function () {
  const adapter = loadAdapter();
  await adapter.loadLayerText(DEMO_LAYER);
  let err = null;
  try { await adapter.loadLayerText('{ not json'); } catch (e) { err = e; }
  if (!err) { throw new Error('ожидался отклонённый промис'); }
  if (adapter.getLayers().length !== 1) { throw new Error('entries must stay intact'); }
  if (adapter.getGraphData().people.length !== 4) { throw new Error('data must stay intact'); }
});

test('invalid structure is rejected without touching entries', async function () {
  const adapter = loadAdapter();
  await adapter.loadLayerText(DEMO_LAYER);
  const broken = JSON.parse(DEMO_LAYER);
  broken.edges[0].to = '01900000-0000-7000-8000-000000009999'; // dangling reference
  let err = null;
  try { await adapter.loadLayerText(JSON.stringify(broken)); } catch (e) { err = e; }
  if (!err) { throw new Error('ожидался отклонённый промис'); }
  if (adapter.getLayers().length !== 1) { throw new Error('entries must stay intact'); }
  if (adapter.getLayerInfo().uid !== 'layer:1') { throw new Error('last entry must stay intact'); }
});

test('future format_version is read-only', async function () {
  const adapter = loadAdapter();
  const layer = JSON.parse(DEMO_LAYER);
  layer.format_version = 2;
  const info = await adapter.loadLayerText(JSON.stringify(layer));
  if (!info || info.readOnly !== true) { throw new Error('info: ' + JSON.stringify(info)); }
});

test('title falls back to layer id', async function () {
  const adapter = loadAdapter();
  const layer = JSON.parse(DEMO_LAYER);
  delete layer.title;
  const info = await adapter.loadLayerText(JSON.stringify(layer));
  const meta = adapter.getLayerEntry(info.uid).meta;
  if (meta.title !== layer.id) { throw new Error('meta.title fallback: ' + meta.title); }
});

test('identical node ids in different layers resolve independently', async function () {
  const adapter = loadAdapter();
  const layerA = minimalLayer('layer-a', [
    { id: 'shared-id', kind: 'actor', label: 'Из слоя A', props: { src: 'A' } }
  ]);
  const layerB = minimalLayer('layer-b', [
    { id: 'shared-id', kind: 'actor', label: 'Из слоя B', props: { src: 'B' } }
  ]);
  const infoA = await adapter.loadLayerText(JSON.stringify(layerA));
  const infoB = await adapter.loadLayerText(JSON.stringify(layerB));

  // Composite identity: layerUid + nodeId. Actor lookups return the person view
  // (name derived from label, layerId present); raw nodes stay intact in the entry.
  const pa = adapter.getObjectById('shared-id', infoA.uid);
  const pb = adapter.getObjectById('shared-id', infoB.uid);
  if (!pa || pa.name !== 'Из слоя A' || pa.layerId !== infoA.uid) {
    throw new Error('layer A object: ' + JSON.stringify(pa));
  }
  if (!pb || pb.name !== 'Из слоя B' || pb.layerId !== infoB.uid) {
    throw new Error('layer B object: ' + JSON.stringify(pb));
  }
  const rawA = adapter.getLayerEntry(infoA.uid).layer.nodes[0];
  const rawB = adapter.getLayerEntry(infoB.uid).layer.nodes[0];
  if (rawA.props.src !== 'A' || rawB.props.src !== 'B' || rawA.kind !== 'actor') {
    throw new Error('raw nodes must stay intact: ' + JSON.stringify([rawA, rawB]));
  }
  if (adapter.getObjectKind('shared-id', infoA.uid) !== 'person') { throw new Error('getObjectKind with layer'); }

  // Both nodes are displayed independently (two people, unique lanes).
  const graph = adapter.getGraphData();
  if (graph.people.length !== 2) { throw new Error('people: ' + graph.people.length); }
  const lanes = graph.people.map(p => p.lane);
  if (new Set(lanes).size !== lanes.length) { throw new Error('lanes must be unique: ' + JSON.stringify(lanes)); }
  if (!graph.people.every(p => p.name === 'Из слоя A' || p.name === 'Из слоя B')) {
    throw new Error('people names: ' + JSON.stringify(graph.people.map(p => p.name)));
  }

  // Selection with layer context must not mix objects: wrong-layer lookup returns null,
  // not the other layer's object.
  if (adapter.getObjectById('shared-id', 'layer:unknown') !== null) {
    throw new Error('unknown layer must not resolve');
  }

  // Legacy fallback (no layer context): first-loaded match wins.
  const legacy = adapter.getObjectById('shared-id');
  if (!legacy || legacy.name !== 'Из слоя A') {
    throw new Error('legacy fallback: ' + JSON.stringify(legacy));
  }
});

test('edge views preserve raw fields, layerId and flattened claim_meta', async function () {
  const adapter = loadAdapter();
  const info = await adapter.loadLayerText(DEMO_LAYER);
  const edges = adapter.getGraphData().edges;
  const byId = {};
  edges.forEach(e => { byId[e.id] = e; });

  // participated edge: raw from/to/directed/role + flattened claim_meta.
  const f1 = byId['01900000-0000-7000-8000-0000000000f1'];
  if (!f1) { throw new Error('edge f1 missing: ' + JSON.stringify(edges)); }
  if (f1.type !== 'participated') { throw new Error('f1.type: ' + f1.type); }
  if (f1.from !== '01900000-0000-7000-8000-0000000000b1' || f1.to !== '01900000-0000-7000-8000-0000000000c1') {
    throw new Error('f1 endpoints: ' + JSON.stringify(f1));
  }
  if (f1.directed !== true || f1.role !== 'subject') { throw new Error('f1 directed/role: ' + JSON.stringify(f1)); }
  if (f1.layerId !== info.uid) { throw new Error('f1.layerId: ' + f1.layerId); }
  if (f1.status !== 'rejected' || f1.note !== 'Ребро не подтверждено источником') {
    throw new Error('f1 claim_meta flattening: ' + JSON.stringify(f1));
  }
  // claim_meta without citations must not invent them.
  if (f1.citations !== undefined) { throw new Error('f1.citations must stay absent: ' + JSON.stringify(f1.citations)); }

  // at edges preserve role (origin/destination) and direction.
  const atEdges = edges.filter(e => e.type === 'at');
  if (atEdges.length !== 2) { throw new Error('at edges: ' + atEdges.length); }
  if (atEdges[0].role !== 'origin' || atEdges[1].role !== 'destination') {
    throw new Error('at roles: ' + JSON.stringify(atEdges.map(e => e.role)));
  }
  if (!atEdges.every(e => e.directed === true)) { throw new Error('at edges must keep directed'); }

  // related edge preserves when and claim_meta.
  const f4 = byId['01900000-0000-7000-8000-0000000000f4'];
  if (!f4) { throw new Error('edge f4 missing'); }
  if (!f4.when || f4.when.raw !== '1900') { throw new Error('f4.when: ' + JSON.stringify(f4.when)); }
  if (f4.role !== 'parent' || f4.status !== 'rejected') { throw new Error('f4 role/status: ' + JSON.stringify(f4)); }

  // Every edge view belongs to the owning layer entry.
  if (!edges.every(e => e.layerId === info.uid)) { throw new Error('edge layerId mismatch'); }
});

test('edge citations resolve against layer sources', async function () {
  const adapter = loadAdapter();
  const layer = minimalLayer('layer-c', [
    { id: 'n1', kind: 'actor', label: 'А' },
    { id: 'n2', kind: 'actor', label: 'Б' }
  ], [
    {
      id: 'e1', type: 'related', from: 'n1', to: 'n2', directed: false,
      claim_meta: { status: 'confirmed', citations: [{ source_id: 'src-1' }] }
    }
  ]);
  layer.sources = [{ id: 'src-1', title: 'Архивная запись', added_at: '2026-01-01T00:00:00Z' }];
  const info = await adapter.loadLayerText(JSON.stringify(layer));
  const edge = adapter.getGraphData().edges[0];
  if (!edge || edge.layerId !== info.uid) { throw new Error('edge: ' + JSON.stringify(edge)); }
  if (!Array.isArray(edge.citations) || edge.citations[0] !== 'Архивная запись') {
    throw new Error('citations must resolve to source title: ' + JSON.stringify(edge.citations));
  }
  if (edge.directed !== false) { throw new Error('directed=false must be preserved'); }
});

test('edges of a hidden layer are excluded while the visible layer keeps its edges', async function () {
  const adapter = loadAdapter();
  const mk = (id, label) => minimalLayer(id, [
    { id: 'n1', kind: 'actor', label: label + ' 1' },
    { id: 'n2', kind: 'actor', label: label + ' 2' }
  ], [
    { id: 'e1', type: 'related', from: 'n1', to: 'n2', directed: true, role: 'r' }
  ]);
  const infoA = await adapter.loadLayerText(JSON.stringify(mk('layer-a', 'A')));
  const infoB = await adapter.loadLayerText(JSON.stringify(mk('layer-b', 'Б')));

  adapter.setLayerVisible(infoB.uid, false);
  const edges = adapter.getGraphData().edges;
  if (edges.length !== 1) { throw new Error('hidden layer edges must be excluded: ' + JSON.stringify(edges)); }
  if (edges[0].layerId !== infoA.uid) { throw new Error('remaining edge must belong to the visible layer'); }

  adapter.setLayerVisible(infoB.uid, true);
  if (adapter.getGraphData().edges.length !== 2) { throw new Error('edges must return after show'); }
});

test('edge endpoints resolve per layer when node ids are duplicated', async function () {
  const adapter = loadAdapter();
  const mk = (id, prefix) => minimalLayer(id, [
    { id: 'shared-a', kind: 'actor', label: prefix + ' 1' },
    { id: 'shared-b', kind: 'actor', label: prefix + ' 2' }
  ], [
    { id: 'e-rel', type: 'related', from: 'shared-a', to: 'shared-b', directed: true, role: 'parent' }
  ]);
  const infoA = await adapter.loadLayerText(JSON.stringify(mk('layer-a', 'А')));
  const infoB = await adapter.loadLayerText(JSON.stringify(mk('layer-b', 'Б')));

  const edges = adapter.getGraphData().edges;
  if (edges.length !== 2) { throw new Error('edges: ' + edges.length); }
  for (const e of edges) {
    // Endpoints resolve within the edge's own layer, not the first-loaded match.
    const from = adapter.getObjectById(e.from, e.layerId);
    const to = adapter.getObjectById(e.to, e.layerId);
    if (!from || from.layerId !== e.layerId || !to || to.layerId !== e.layerId) {
      throw new Error('endpoint resolution mismatch: ' + JSON.stringify({ from: from, to: to, edge: e }));
    }
    const expectedFrom = e.layerId === infoA.uid ? 'А 1' : 'Б 1';
    const expectedTo = e.layerId === infoA.uid ? 'А 2' : 'Б 2';
    if (from.name !== expectedFrom || to.name !== expectedTo) {
      throw new Error('endpoint names mixed across layers: ' + JSON.stringify([from.name, to.name]));
    }
  }
});

test('actor alt_names are preserved without claim_meta', async function () {
  const adapter = loadAdapter();
  const layer = minimalLayer('layer-alt', [
    { id: 'a1', kind: 'actor', label: 'Основное имя', alt_names: ['Альтернатива 1', 'Alias 2'] },
    { id: 'a2', kind: 'actor', label: 'Без альтернативных имён' }
  ]);
  const info = await adapter.loadLayerText(JSON.stringify(layer));
  const graph = adapter.getGraphData();
  const a1 = graph.people.find(p => p.id === 'a1');
  const a2 = graph.people.find(p => p.id === 'a2');
  if (!a1 || !a2) { throw new Error('people: ' + JSON.stringify(graph.people)); }
  // Alternative names must survive independently of claim_meta.
  if (!Array.isArray(a1.alt_names) || a1.alt_names.length !== 2
    || a1.alt_names[0] !== 'Альтернатива 1' || a1.alt_names[1] !== 'Alias 2') {
    throw new Error('alt_names lost without claim_meta: ' + JSON.stringify(a1));
  }
  // Missing alt_names stay an empty array, not undefined.
  if (!Array.isArray(a2.alt_names) || a2.alt_names.length !== 0) {
    throw new Error('alt_names default: ' + JSON.stringify(a2));
  }
  // claim_meta fields are NOT invented for a node without claim_meta.
  if (a1.status !== undefined || a1.note !== undefined || a1.citations !== undefined) {
    throw new Error('claim_meta fields must stay absent: ' + JSON.stringify(a1));
  }
  // Raw node keeps its original alt_names.
  const raw = adapter.getLayerEntry(info.uid).layer.nodes.find(n => n.id === 'a1');
  if (!raw || !Array.isArray(raw.alt_names) || raw.alt_names.length !== 2) {
    throw new Error('raw node alt_names: ' + JSON.stringify(raw));
  }
});

test('actor with multiple independent whens keeps them raw without life line', async function () {
  const adapter = loadAdapter();
  const layer = minimalLayer('layer-w', [
    {
      id: 'a1', kind: 'actor', label: 'Много дат', whens: [
        { value: { kind: 'instant', raw: '1812', from: { at: '1812', op: 'eq' } } },
        { value: { kind: 'interval', raw: '1941–1945', from: { at: '1941', op: 'gte' }, to: { at: '1945', op: 'lte' } } },
        { value: { kind: 'instant', raw: 'без даты', cal: 'XYZ' } }
      ]
    },
    { id: 'a2', kind: 'actor', label: 'Без дат' }
  ]);
  const info = await adapter.loadLayerText(JSON.stringify(layer));
  const graph = adapter.getGraphData();
  const a1 = graph.people.find(p => p.id === 'a1');
  const a2 = graph.people.find(p => p.id === 'a2');
  if (!a1 || !a2) { throw new Error('people: ' + JSON.stringify(graph.people)); }

  // No invented birth/death from arbitrary whens.
  if (a1.birth !== null || a1.death !== null) { throw new Error('a1 birth/death: ' + JSON.stringify(a1)); }
  if (a2.birth !== null || a2.death !== null) { throw new Error('a2 birth/death: ' + JSON.stringify(a2)); }

  // Raw whens preserved, including unparseable entries and actors without whens.
  if (!Array.isArray(a1.whens) || a1.whens.length !== 3) { throw new Error('a1 whens: ' + JSON.stringify(a1.whens)); }
  if (a1.whens[2].value.raw !== 'без даты' || a1.whens[2].value.cal !== 'XYZ') {
    throw new Error('unparseable when must stay raw: ' + JSON.stringify(a1.whens[2]));
  }
  if (!Array.isArray(a2.whens) || a2.whens.length !== 0) { throw new Error('a2 whens: ' + JSON.stringify(a2.whens)); }

  // No life-line events are produced.
  if (graph.familyEvents.length !== 0) {
    throw new Error('no life events may be invented: ' + JSON.stringify(graph.familyEvents));
  }

  // whenSpan parses single whens entries without merging them.
  const s0 = adapter.whenSpan(a1.whens[0]);
  if (!s0 || s0.start !== 1812 || s0.end !== 1812) { throw new Error('whenSpan instant: ' + JSON.stringify(s0)); }
  const s1 = adapter.whenSpan(a1.whens[1]);
  if (!s1 || s1.start !== 1941 || s1.end !== 1945) { throw new Error('whenSpan interval: ' + JSON.stringify(s1)); }
  if (adapter.whenSpan(a1.whens[2]) !== null) { throw new Error('unparseable when must yield null'); }
  if (adapter.whenSpan(null) !== null || adapter.whenSpan({}) !== null) { throw new Error('whenSpan of empty input'); }
  if (info.uid !== a1.layerId) { throw new Error('layerId mismatch'); }
});

// The shipped demo files must stay loadable: both layers parse, views are
// non-empty, every edge endpoint resolves within its own layer (actors, events
// and raw object nodes all count), lanes stay unique and any calendar-specific
// whens (e.g. Julian) survive raw. No demo content is hardcoded here: the
// checks are structural, so demo data can change without touching the test.
test('shipped demo layers load cleanly', async function () {
  const adapter = loadAdapter();
  const demo1 = fs.readFileSync(path.join(__dirname, 'demo-layer.json'), 'utf8');
  const demo2 = fs.readFileSync(path.join(__dirname, 'demo-layer-2.json'), 'utf8');
  const info1 = await adapter.loadLayerText(demo1);
  const info2 = await adapter.loadLayerText(demo2);
  if (!info1 || !info2 || info1.uid === info2.uid) { throw new Error('layers must load independently'); }

  const graph = adapter.getGraphData();
  if (!graph.people.length || !graph.edges.length) { throw new Error('views must not be empty'); }
  const lanes = graph.people.map(p => p.lane);
  if (new Set(lanes).size !== lanes.length) { throw new Error('lanes must be unique across demo layers'); }

  // Every edge endpoint resolves inside the edge's own layer. Object nodes are
  // raw layer nodes (no view wrapper), so the resolver covers stores plus raw
  // nodes of every loaded layer.
  const known = new Set();
  for (const entry of adapter.getLayers()) {
    for (const p of entry.stores.family.people) { known.add(entry.uid + '|' + p.id); }
    for (const ev of entry.stores.family.events) { known.add(entry.uid + '|' + ev.id); }
    for (const h of entry.stores.world.historicalEvents) { known.add(entry.uid + '|' + h.id); }
    for (const n of entry.layer.nodes) { known.add(entry.uid + '|' + n.id); }
  }
  for (const e of graph.edges) {
    if (!known.has(e.layerId + '|' + e.from) || !known.has(e.layerId + '|' + e.to)) {
      throw new Error('dangling endpoint in shipped demo: ' + JSON.stringify(e));
    }
  }

  // Calendar-specific whens stay raw: every raw when carrying a cal field must
  // survive unchanged in the loaded views (no coercion to plain years).
  for (const rawText of [demo1, demo2]) {
    const rawLayer = JSON.parse(rawText);
    for (const n of rawLayer.nodes) {
      const calWhens = (Array.isArray(n.whens) ? n.whens : []).filter(function (w) {
        return w && w.value && w.value.cal != null;
      });
      if (!calWhens.length) { continue; }
      const person = graph.people.find(p => p.id === n.id);
      if (!person) { throw new Error('actor with calendar whens missing from views: ' + n.id); }
      for (const w of calWhens) {
        const kept = person.whens.find(function (x) {
          return x && x.value && x.value.raw === w.value.raw && x.value.cal === w.value.cal;
        });
        if (!kept) { throw new Error('calendar when must stay raw (node ' + n.id + '): ' + JSON.stringify(w)); }
      }
    }
  }
});
