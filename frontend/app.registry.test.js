'use strict';

const fs = require('fs');
const path = require('path');
const vm = require('vm');
const { test } = require('node:test');

// Loads data-adapter.js and app.registry.js into one VM sandbox so registry
// search indexes / info cards run against the real adapter contract.
function loadEnv() {
  const sandbox = { window: {}, console: console };
  vm.createContext(sandbox);
  vm.runInContext(fs.readFileSync(path.join(__dirname, 'data-adapter.js'), 'utf8'), sandbox);
  vm.runInContext(fs.readFileSync(path.join(__dirname, 'app.registry.js'), 'utf8'), sandbox);
  return {
    adapter: sandbox.window.HDMDataAdapter,
    registry: vm.runInContext('TypeRegistry', sandbox),
    // Top-level function declarations are global props; const bindings need runInContext.
    edgeGeometry: vm.runInContext('edgeGeometry', sandbox)
  };
}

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

test('event searchIndex resolves the participant within its own layer when node ids duplicate', async function () {
  const { adapter, registry } = loadEnv();
  const mk = (id, actorName, eventLabel) => minimalLayer(id, [
    {
      id: 'shared-actor', kind: 'actor', label: actorName,
      whens: [{ value: { kind: 'instant', raw: '1900', from: { at: '1900', op: 'eq' } } }]
    },
    {
      id: 'shared-event', kind: 'event', label: eventLabel,
      whens: [{ value: { kind: 'interval', raw: '1914–1918', from: { at: '1914', op: 'gte' }, to: { at: '1918', op: 'lte' } } }]
    }
  ], [
    { id: 'e-part-' + id, type: 'participated', from: 'shared-actor', to: 'shared-event', directed: true, role: 'subject' }
  ]);
  const infoA = await adapter.loadLayerText(JSON.stringify(mk('layer-a', 'Актёр из слоя А', 'Событие А')));
  const infoB = await adapter.loadLayerText(JSON.stringify(mk('layer-b', 'Актёр из слоя Б', 'Событие Б')));

  const items = registry.searchIndexes.event(adapter);
  if (items.length !== 2) { throw new Error('event items: ' + JSON.stringify(items)); }
  const itemA = items.find(i => i.layerId === infoA.uid);
  const itemB = items.find(i => i.layerId === infoB.uid);
  if (!itemA || !itemB) { throw new Error('items per layer: ' + JSON.stringify(items)); }
  if (!itemA.subtitle.includes('Актёр из слоя А') || itemA.subtitle.includes('слоя Б')) {
    throw new Error('layer A event must show its own participant: ' + JSON.stringify(itemA));
  }
  if (!itemB.subtitle.includes('Актёр из слоя Б') || itemB.subtitle.includes('слоя А')) {
    throw new Error('layer B event must show its own participant: ' + JSON.stringify(itemB));
  }
});

test('event infoCard resolves the participant within the event layer', async function () {
  const { adapter, registry } = loadEnv();
  const mk = (id, actorName, eventLabel) => minimalLayer(id, [
    { id: 'shared-actor', kind: 'actor', label: actorName },
    { id: 'shared-event', kind: 'event', label: eventLabel }
  ], [
    { id: 'e-part-' + id, type: 'participated', from: 'shared-actor', to: 'shared-event', role: 'subject' }
  ]);
  const infoA = await adapter.loadLayerText(JSON.stringify(mk('layer-a', 'Актёр А', 'Событие А')));
  const infoB = await adapter.loadLayerText(JSON.stringify(mk('layer-b', 'Актёр Б', 'Событие Б')));
  // Карточка события второго слоя обязана показать актёра второго слоя,
  // а не первого совпавшего (legacy fallback).
  const card = registry.infoCards.event({ type: 'event', id: 'shared-event', layerId: infoB.uid }, {}, adapter);
  if (!card.includes('Актёр Б') || card.includes('Актёр А')) {
    throw new Error('infoCard participant: ' + card);
  }
});

// Anchoring matrix fixture: actor with datable whens (anchored), actor without
// whens (unanchored), event with datable whens (anchored), place/object (never).
const GEO_NODES = [
  { id: 'a-dated', kind: 'actor', label: 'Актёр с датой',
    whens: [{ value: { kind: 'instant', raw: '1900', from: { at: '1900', op: 'eq' } } }] },
  { id: 'a-undated', kind: 'actor', label: 'Актёр без дат' },
  { id: 'ev-dated', kind: 'event', label: 'Событие с датой',
    whens: [{ value: { kind: 'interval', raw: '1914–1918', from: { at: '1914', op: 'gte' }, to: { at: '1918', op: 'lte' } } }] },
  { id: 'pl1', kind: 'place', label: 'Место 1', lat: 55.75, lng: 37.62 },
  { id: 'ob1', kind: 'object', label: 'Объект 1' }
];
const GEO_EDGES = [
  { id: 'e-zero', type: 'related', from: 'pl1', to: 'ob1', directed: true, role: 'related' },
  { id: 'e-one', type: 'part_of', from: 'a-dated', to: 'pl1', directed: true },
  { id: 'e-both', type: 'participated', from: 'a-dated', to: 'ev-dated', directed: true, role: 'subject' }
];

// Identity transform: screen x == year, screen y == lane.
const IDENTITY_T = { x2s: y => y, y2s: l => l };

test('zero-anchor edge keeps no Canvas geometry but stays intact in data, search and info card', async function () {
  const { adapter, registry, edgeGeometry } = loadEnv();
  const info = await adapter.loadLayerText(JSON.stringify(minimalLayer('layer-geo', GEO_NODES, GEO_EDGES)));

  // The edge is preserved in getGraphData().edges with raw fields intact.
  const graph = adapter.getGraphData();
  const edge = graph.edges.find(e => e.id === 'e-zero' && e.layerId === info.uid);
  if (!edge) { throw new Error('zero-anchor edge missing from edges: ' + JSON.stringify(graph.edges)); }
  if (edge.type !== 'related' || edge.from !== 'pl1' || edge.to !== 'ob1' || edge.directed !== true) {
    throw new Error('raw edge fields altered: ' + JSON.stringify(edge));
  }

  // No fake coordinates: geometry is null when both endpoints lack anchors.
  const geo = edgeGeometry(adapter, IDENTITY_T, info.uid, edge);
  if (geo !== null) { throw new Error('zero-anchor edge must have null geometry: ' + JSON.stringify(geo)); }

  // Availability: the edge is indexed for search and its card shows both endpoints.
  const items = registry.searchIndexes.connection(adapter);
  const item = items.find(i => i.id === 'e-zero' && i.layerId === info.uid);
  if (!item) { throw new Error('zero-anchor edge missing from connection searchIndex: ' + JSON.stringify(items)); }
  if (item.title.indexOf('Место 1') === -1 || item.title.indexOf('Объект 1') === -1) {
    throw new Error('search title must name both endpoints: ' + JSON.stringify(item));
  }
  const card = registry.infoCards.connection({ type: 'edge', edgeType: 'related', id: 'e-zero', layerId: info.uid, from: 'pl1', to: 'ob1', directed: true }, {}, adapter);
  if (card.indexOf('Место 1') === -1 || card.indexOf('Объект 1') === -1) {
    throw new Error('infoCard must show both endpoints: ' + card);
  }
});

test('one-anchor edge renders a dashed stub, both-anchor edge a solid segment', async function () {
  const { adapter, edgeGeometry } = loadEnv();
  const info = await adapter.loadLayerText(JSON.stringify(minimalLayer('layer-geo', GEO_NODES, GEO_EDGES)));
  const graph = adapter.getGraphData();

  // a-dated anchored at year 1900; pl1 has no anchor → stub below the anchor.
  const one = edgeGeometry(adapter, IDENTITY_T, info.uid, graph.edges.find(e => e.id === 'e-one'));
  if (!one || one[2] !== true || one[0].x !== 1900) {
    throw new Error('one-anchor edge geometry: ' + JSON.stringify(one));
  }
  if (one[1].x !== one[0].x || one[1].y <= one[0].y) {
    throw new Error('stub must sit below the anchored endpoint: ' + JSON.stringify(one));
  }

  // a-dated (1900) → ev-dated (1914): both anchored, solid segment.
  const both = edgeGeometry(adapter, IDENTITY_T, info.uid, graph.edges.find(e => e.id === 'e-both'));
  if (!both || both[2] !== false || both[0].x !== 1900 || both[1].x !== 1914) {
    throw new Error('both-anchor edge geometry: ' + JSON.stringify(both));
  }
});

test('person searchIndex and infoCard expose alt_names without claim_meta', async function () {
  const { adapter, registry } = loadEnv();
  const info = await adapter.loadLayerText(JSON.stringify(minimalLayer('layer-alt', [
    {
      id: 'a1', kind: 'actor', label: 'Иван',
      alt_names: ['Яван', 'Ivan P.'],
      whens: [{ value: { kind: 'instant', raw: '1900', from: { at: '1900', op: 'eq' } } }]
    }
  ])));
  const items = registry.searchIndexes.person(adapter);
  const item = items.find(i => i.id === 'a1');
  if (!item) { throw new Error('person not indexed: ' + JSON.stringify(items)); }
  if (item.desc.indexOf('Яван') === -1 || item.desc.indexOf('Ivan P.') === -1) {
    throw new Error('alt_names missing from search desc: ' + JSON.stringify(item));
  }
  const card = registry.infoCards.person({ type: 'person', id: 'a1', layerId: info.uid }, {}, adapter);
  if (card.indexOf('Яван') === -1) {
    throw new Error('alt_names missing from info card: ' + card);
  }
});
