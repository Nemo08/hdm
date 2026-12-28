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
    registry: vm.runInContext('TypeRegistry', sandbox)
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
