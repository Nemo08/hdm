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
