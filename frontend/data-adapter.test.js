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

const CFG = {
  startYear: 1900,
  endYear: 2030,
  colors: ['#6aa9ff', '#4cd495', '#e8b86d', '#f07b82', '#c792ea', '#7ec8ff', '#f78fb3', '#56d564']
};

const DEMO_LAYER = fs.readFileSync(path.join(__dirname, 'demo-layer.json'), 'utf8');

test('demo adapter still loads demo data', function () {
  const adapter = loadAdapter();
  adapter.loadDemo(CFG);
  const graph = adapter.getGraphData();
  if (graph.people.length !== 8) { throw new Error('people: ' + graph.people.length); }
  if (graph.familyEvents.length < 8) { throw new Error('familyEvents: ' + graph.familyEvents.length); }
  if (adapter.getMapData().locations.length !== 5) { throw new Error('locations: ' + adapter.getMapData().locations.length); }
});

test('LAYER demo file maps into adapter views', async function () {
  const adapter = loadAdapter();
  const layer = await adapter.loadLayerText(DEMO_LAYER);
  const info = adapter.getLayerInfo();
  if (!info || info.readOnly !== false || info.format_version !== 1) {
    throw new Error('info: ' + JSON.stringify(info));
  }
  const graph = adapter.getGraphData();
  const people = graph.people;
  if (people.length !== 4) { throw new Error('people: ' + people.length); }
  const byName = {};
  people.forEach(p => { byName[p.name] = p; });
  if (byName['Иван Петрович'].birth !== 1920 || byName['Иван Петрович'].death !== 2000) {
    throw new Error('Иван: ' + JSON.stringify(byName['Иван Петрович']));
  }
  if (byName['Борис'].birth !== 1900) { throw new Error('Борис: ' + JSON.stringify(byName['Борис'])); }
  if (byName['Цезарь'].birth !== -44) { throw new Error('Цезарь: ' + JSON.stringify(byName['Цезарь'])); }
  if (people[0].status !== 'hypothesis' || !people[0].note) {
    throw new Error('claim_meta не переданы: ' + JSON.stringify(people[0]));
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
  const objectId = '01900000-0000-7000-8000-0000000000e1';
  const obj = adapter.getObjectById(objectId);
  if (!obj || obj.kind !== 'object') { throw new Error('object not indexed: ' + JSON.stringify(obj)); }
  if (adapter.getObjectKind(objectId) !== 'object') { throw new Error('getObjectKind'); }
  // Event with at-edge binding must expose the place.
  const event = graph.familyEvents.find(e => e.id === '01900000-0000-7000-8000-0000000000c1');
  if (!event || event.locId !== '01900000-0000-7000-8000-0000000000d1') {
    throw new Error('event locId: ' + JSON.stringify(event));
  }
  if (event.lane !== byName['Иван Петрович'].lane) {
    throw new Error('event lane должен совпадать с линией жизни субъекта: ' + event.lane + ' vs ' + byName['Иван Петрович'].lane);
  }
});

test('future format_version is read-only', async function () {
  const adapter = loadAdapter();
  const layer = JSON.parse(DEMO_LAYER);
  layer.format_version = 2;
  await adapter.loadLayerText(JSON.stringify(layer));
  const info = adapter.getLayerInfo();
  if (!info || info.readOnly !== true) { throw new Error('info: ' + JSON.stringify(info)); }
});

test('invalid JSON is rejected', async function () {
  const adapter = loadAdapter();
  let err = null;
  try { await adapter.loadLayerText('{ not json'); } catch (e) { err = e; }
  if (!err) { throw new Error('ожидался отклонённый промис'); }
});
