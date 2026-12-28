/**
 * HDM data boundary (P0).
 *
 * Public adapter contract (UI must use only this):
 * - loadDemo(cfg) -> void                      // demo-only bootstrap; HDM adapter would load/fetch differently
 * - getGraphData() -> { people, familyEvents, historicalEvents }
 * - getMapData()   -> { locations, geoEvents }
 * - getObjectById(id) -> canonical object | null
 * - getObjectKind(id) -> string | null
 * - toGeoEventView(event) -> derived geo-event view | null (canonical event id preserved)
 * - rebuildIndex() -> void
 *
 * Notes:
 * - getGraphData()/getMapData() return views over the SAME canonical object set (shared IDs).
 * - geoEvents is a derived view (family events with locId) and keeps canonical event id.
 * - Demo adapter can be replaced by an HDM adapter implementing the same contract.
 */
(function (global) {
  'use strict';

  // Canonical stores (single source of truth).
  const Stores = {
    family: { people: [], events: [] },
    world: { historicalEvents: [] },
    geo: { locations: [] },
    layerEdges: []
  };

  function loadFamilyData(cfg) {
    Stores.family.people = [
      { id: 0, type: 'person', name: 'Иван Петрович', birth: 1920, death: 1990, lane: 0, color: cfg.colors[0], lat: 55.7558, lng: 37.6173 },
      { id: 1, type: 'person', name: 'Мария Ивановна', birth: 1925, death: 1995, lane: 1, color: cfg.colors[0], lat: 55.7580, lng: 37.6200 },
      { id: 2, type: 'person', name: 'Сергей Иванович', birth: 1945, death: null, lane: 2, color: cfg.colors[5], lat: 59.9343, lng: 30.3351 },
      { id: 3, type: 'person', name: 'Петр Иванович', birth: 1950, death: 2020, lane: 3, color: cfg.colors[1], lat: 56.8389, lng: 60.6057 },
      { id: 4, type: 'person', name: 'Анна Сергеевна', birth: 1955, death: null, lane: 4, color: cfg.colors[2], lat: 56.8400, lng: 60.6100 },
      { id: 5, type: 'person', name: 'Ольга Ивановна', birth: 1960, death: 2010, lane: 5, color: cfg.colors[4], lat: 55.0084, lng: 82.9357 },
      { id: 6, type: 'person', name: 'Алексей Петрович', birth: 1985, death: null, lane: 6, color: cfg.colors[3], lat: 45.0355, lng: 38.9753 },
      { id: 7, type: 'person', name: 'Екатерина П.', birth: 1990, death: null, lane: 7, color: cfg.colors[6], lat: 45.0400, lng: 38.9800 }
    ];
    Stores.family.events = Stores.family.people.map(p => ({
      id: 'life:' + p.id,
      type: 'life', personId: p.id, start: p.birth, end: p.death || cfg.endYear, lane: p.lane, hasDeath: !!p.death
    }));
    Stores.family.events.push(
      { id: 'birth:2', type: 'birth', childId: 2, parentIds: [0, 1], year: 1945, childLane: 2, parentLanes: [0, 1] },
      { id: 'birth:3', type: 'birth', childId: 3, parentIds: [0, 1], year: 1950, childLane: 3, parentLanes: [0, 1] },
      { id: 'birth:6', type: 'birth', childId: 6, parentIds: [3, 4], year: 1985, childLane: 6, parentLanes: [3, 4] },
      { id: 'birth:7', type: 'birth', childId: 7, parentIds: [3, 4], year: 1990, childLane: 7, parentLanes: [3, 4] },
      { id: 'marriage:0-1', type: 'marriage', ids: [0, 1], year: 1943, lanes: [0, 1] },
      { id: 'marriage:3-4', type: 'marriage', ids: [3, 4], year: 1982, lanes: [3, 4] },
      { id: 'event:0:1941', type: 'event', personId: 0, year: 1941, label: 'Уход на фронт', lane: 0, desc: 'Призван в армию', locId: 'loc1' },
      { id: 'event:3:1975', type: 'event', personId: 3, year: 1975, label: 'Переезд в Екатеринбург', lane: 3, desc: 'Смена места жительства', locId: 'loc3' },
      { id: 'event:4:2015', type: 'event', personId: 4, year: 2015, label: 'Выход на пенсию', lane: 4, desc: 'Оформление пенсии', locId: 'loc3' },
      { id: 'event:2:1970', type: 'event', personId: 2, year: 1970, label: 'Свадьба в СПб', lane: 2, desc: 'Регистрация брака', locId: 'loc2' }
    );
  }

  function loadWorldData() {
    Stores.world.historicalEvents = [
      { id: 'hist:ww2', type: 'war', start: 1941, end: 1945, label: 'Великая Отечественная война', desc: '1941–1945 гг.' },
      { id: 'hist:census1959', type: 'census', start: 1959, end: 1959, label: 'Перепись населения 1959', desc: 'Первая послевоенная перепись' },
      { id: 'hist:era1990s', type: 'era', start: 1991, end: 2000, label: 'Эпоха перемен', desc: 'Распад СССР, реформы 90-х' }
    ];
  }

  function loadGeoData() {
    Stores.geo.locations = [
      { id: 'loc1', name: 'Москва', lat: 55.7558, lng: 37.6173, type: 'city' },
      { id: 'loc2', name: 'Санкт-Петербург', lat: 59.9343, lng: 30.3351, type: 'city' },
      { id: 'loc3', name: 'Екатеринбург', lat: 56.8389, lng: 60.6057, type: 'city' },
      { id: 'loc4', name: 'Новосибирск', lat: 55.0084, lng: 82.9357, type: 'city' },
      { id: 'loc5', name: 'Краснодар', lat: 45.0355, lng: 38.9753, type: 'city' }
    ];
  }

  function indexById() {
    const map = new Map();
    Stores.family.people.forEach(p => map.set(String(p.id), { kind: 'person', object: p }));
    Stores.family.events.forEach(e => { if (e.id) map.set(String(e.id), { kind: e.type, object: e }); });
    Stores.world.historicalEvents.forEach(h => map.set(String(h.id), { kind: 'historical', object: h }));
    Stores.geo.locations.forEach(l => map.set(String(l.id), { kind: 'geo', object: l }));
    return map;
  }

  let _idIndex = new Map();

  // ---------- LAYER v1 source ----------

  const LAYER_SUPPORTED_VERSION = 1;
  let _layerNodes = null;
  let _layerInfo = null;

  function validateLayerStructure(layer) {
    if (!layer || typeof layer !== 'object') { throw new Error('LAYER: ожидается объект'); }
    if (typeof layer.format_version !== 'number') { throw new Error('LAYER: отсутствует format_version'); }
    if (typeof layer.id !== 'string' || layer.id === '') { throw new Error('LAYER: отсутствует id'); }
    if (typeof layer.version !== 'number') { throw new Error('LAYER: отсутствует version'); }
    if (typeof layer.updated_at !== 'string') { throw new Error('LAYER: отсутствует updated_at'); }
    if (!Array.isArray(layer.nodes)) { throw new Error('LAYER: nodes должен быть массивом'); }
    if (!Array.isArray(layer.edges)) { throw new Error('LAYER: edges должен быть массивом'); }
    if (!Array.isArray(layer.sources)) { throw new Error('LAYER: sources должен быть массивом'); }
    for (const n of layer.nodes) {
      if (!n || typeof n.id !== 'string' || typeof n.kind !== 'string' || typeof n.label !== 'string') {
        throw new Error('LAYER: некорректный узел');
      }
    }
    for (const e of layer.edges) {
      if (!e || typeof e.id !== 'string' || typeof e.type !== 'string' || typeof e.from !== 'string' || typeof e.to !== 'string') {
        throw new Error('LAYER: некорректное ребро');
      }
    }
    const nodeIds = new Set(layer.nodes.map(function (n) { return n.id; }));
    for (const e of layer.edges) {
      if (!nodeIds.has(e.from) || !nodeIds.has(e.to)) {
        throw new Error('LAYER: ребро ссылается на несуществующий узел');
      }
    }
  }

  function loadLayerText(text) {
    return new Promise(function (resolve, reject) {
      let layer;
      try {
        layer = JSON.parse(text);
      } catch (err) {
        reject(new Error('Некорректный JSON: ' + err.message));
        return;
      }
      try {
        validateLayerStructure(layer);
      } catch (err) {
        reject(err);
        return;
      }
      resolve(layer);
    });
  }

  function boundYear(b) {
    if (!b || typeof b.at !== 'string') { return null; }
    const m = /^(-?\d{4,})/.exec(b.at);
    if (!m) { return null; }
    return parseInt(m[1], 10);
  }

  function timeToSpan(tv) {
    if (!tv) { return null; }
    if (tv.kind === 'instant' && tv.from) {
      const y = boundYear(tv.from);
      return y == null ? null : { start: y, end: y };
    }
    if (tv.kind === 'interval') {
      let start = null;
      let end = null;
      if (tv.from) { const y = boundYear(tv.from); if (y != null) { start = y; } }
      if (tv.to) { const y = boundYear(tv.to); if (y != null && (end == null || y > end)) { end = y; } }
      if (start == null) { return null; }
      return { start: start, end: end };
    }
    return null;
  }

  function whensSpan(whens) {
    if (!Array.isArray(whens)) { return null; }
    let start = null;
    let end = null;
    for (const w of whens) {
      if (!w || !w.value) { continue; }
      const span = timeToSpan(w.value);
      if (!span) { continue; }
      if (start == null || span.start < start) { start = span.start; }
      if (end == null || span.end > end) { end = span.end; }
    }
    if (start == null) { return null; }
    return { start: start, end: end };
  }

  function pointGeomOf(node) {
    if (!Array.isArray(node.geoms)) { return null; }
    for (const g of node.geoms) {
      if (!g || !g.geojson || !g.geojson.coordinates) { continue; }
      const coords = g.geojson.coordinates;
      if (g.geojson.type === 'Point') {
        if (Array.isArray(coords) && coords.length >= 2) { return { lat: coords[1], lng: coords[0] }; }
        continue;
      }
      if (g.geojson.type === 'Polygon' && Array.isArray(coords) && Array.isArray(coords[0]) && Array.isArray(coords[0][0])) {
        return { lat: coords[0][0][1], lng: coords[0][0][0] };
      }
    }
    return null;
  }

  function resolveCitations(citations, sources) {
    if (!Array.isArray(citations)) { return citations; }
    const byId = {};
    if (Array.isArray(sources)) {
      sources.forEach(function (s) { if (s && s.id) { byId[s.id] = s; } });
    }
    return citations.map(function (c) {
      if (c && typeof c === 'object') {
        const s = c.source_id ? byId[c.source_id] : null;
        return s ? s.title : c.source_id;
      }
      return c;
    });
  }

  function atRolesOf(layer, eventId) {
    return layer.edges.filter(function (e) { return e.type === 'at' && e.from === eventId; }).map(function (e) { return e.role; });
  }

  function buildLayerStores(layer, cfg) {
    const people = [];
    const familyEvents = [];
    const locations = [];
    let lane = 0;
    const actorLaneById = {};

    for (const n of layer.nodes) {
      if (n.kind === 'place') {
        const g = pointGeomOf(n);
        if (g) {
          locations.push({ id: n.id, name: n.label, lat: g.lat, lng: g.lng, type: n.subtype || 'city' });
        }
      }
    }

    for (const n of layer.nodes) {
      if (n.kind !== 'actor') { continue; }
      const span = whensSpan(n.whens);
      const birth = span ? span.start : null;
      const death = span && span.end != null ? span.end : null;
      const p = {
        id: n.id,
        type: 'person',
        name: n.label,
        birth: birth,
        death: death,
        lane: lane,
        color: cfg.colors[lane % cfg.colors.length]
      };
      if (n.claim_meta) {
        p.status = n.claim_meta.status;
        p.note = n.claim_meta.note;
        p.citations = resolveCitations(n.claim_meta.citations, layer.sources);
        p.alt_names = n.alt_names || [];
      }
      people.push(p);
      actorLaneById[n.id] = lane;
      if (birth != null) {
        familyEvents.push({
          id: 'life:' + n.id,
          type: 'life',
          personId: n.id,
          start: birth,
          end: death != null ? death : cfg.endYear,
          lane: lane
        });
      }
      lane++;
    }

    for (const n of layer.nodes) {
      if (n.kind !== 'event') { continue; }
      const span = whensSpan(n.whens);
      const ev = {
        id: n.id,
        type: n.subtype || 'event',
        year: span ? span.start : null,
        start: span ? span.start : null,
        end: span ? span.end : null,
        label: n.label,
        desc: n.note || '',
        lane: lane,
        locId: undefined
      };
      if (n.claim_meta) {
        ev.status = n.claim_meta.status;
        ev.note = n.claim_meta.note;
        ev.citations = resolveCitations(n.claim_meta.citations, layer.sources);
        ev.alt_names = n.alt_names || [];
      }
      for (const e of layer.edges) {
        if (e.type === 'participated' && e.to === n.id && e.role === 'subject') { ev.personId = e.from; }
      }
      if (ev.personId != null && Object.prototype.hasOwnProperty.call(actorLaneById, ev.personId)) {
        ev.lane = actorLaneById[ev.personId];
      } else {
        lane++;
      }
      if (n.id) {
        ev.edgeWhens = layer.edges.filter(function (e) { return e.to === n.id && e.when; }).map(function (e) { return e.when; });
        ev.atRoles = atRolesOf(layer, n.id);
      }
      familyEvents.push(ev);
    }

    for (const e of layer.edges) {
      if (e.type !== 'at') { continue; }
      let from = null;
      let to = null;
      for (const n of layer.nodes) {
        if (n.id === e.from) { from = n; }
        if (n.id === e.to) { to = n; }
      }
      if (!from || !to || from.kind !== 'event' || to.kind !== 'place') { continue; }
      for (const ev of familyEvents) {
        if (ev.id === e.from && ev.locId === undefined) { ev.locId = e.to; }
      }
    }

    return {
      family: { people: people, events: familyEvents },
      world: { historicalEvents: [] },
      geo: { locations: locations }
    };
  }

  function indexByIdAll() {
    const map = new Map();
    Stores.family.people.forEach(function (p) { if (!map.has(String(p.id))) { map.set(String(p.id), { kind: 'person', object: p }); } });
    Stores.family.events.forEach(function (e) { if (e.id && !map.has(String(e.id))) { map.set(String(e.id), { kind: e.type, object: e }); } });
    Stores.world.historicalEvents.forEach(function (h) { if (!map.has(String(h.id))) { map.set(String(h.id), { kind: 'historical', object: h }); } });
    Stores.geo.locations.forEach(function (l) { if (!map.has(String(l.id))) { map.set(String(l.id), { kind: 'geo', object: l }); } });
    if (_layerNodes) {
      for (const n of _layerNodes) {
        if (!map.has(String(n.id))) { map.set(String(n.id), { kind: n.kind, object: n }); }
      }
    }
    return map;
  }

  function installLayer(layer) {
    const cfg = (typeof CFG !== 'undefined' && CFG) ? CFG : { startYear: 1900, endYear: 2030, colors: ['#6aa9ff', '#4cd495', '#e8b86d', '#f07b82', '#c792ea', '#7ec8ff', '#f78fb3', '#56d564'] };
    const stores = buildLayerStores(layer, cfg);
    Stores.family = stores.family;
    Stores.world = stores.world;
    Stores.geo = stores.geo;
    _layerNodes = layer.nodes;
    Stores.layerEdges = layer.edges || [];
    _layerInfo = { format_version: layer.format_version, title: layer.title || '' };
    _idIndex = indexByIdAll();
  }

  const HDMDataAdapter = {
    name: 'demo',
    loadDemo(cfg) {
      loadFamilyData(cfg);
      loadWorldData();
      loadGeoData();
      _layerNodes = null;
      _layerInfo = null;
      Stores.layerEdges = [];
      _idIndex = indexById();
    },
    getObjectById(id) {
      if (id == null) return null;
      const hit = _idIndex.get(String(id));
      return hit ? hit.object : null;
    },
    getObjectKind(id) {
      const hit = _idIndex.get(String(id));
      return hit ? hit.kind : null;
    },
    getLayerObjects() {
      if (!_layerNodes) { return []; }
      return _layerNodes.filter(function (n) { return n.kind === 'object'; });
    },
    getGraphData() {
      return {
        people: Stores.family.people,
        familyEvents: Stores.family.events,
        historicalEvents: Stores.world.historicalEvents,
        edges: Stores.layerEdges
      };
    },
    getMapData() {
      return {
        locations: Stores.geo.locations,
        geoEvents: Stores.family.events.filter(e => e.type === 'event' && e.locId)
      };
    },
    // Builds a derived geo view for a canonical event (keeps canonical event id).
    toGeoEventView(e) {
      if (!e) return null;
      const loc = this.getObjectById(e.locId);
      if (!loc) return null;
      const person = e.personId != null ? this.getObjectById(e.personId) : null;
      const start = e.startYear ?? e.start ?? e.year;
      const end = e.endYear ?? e.end ?? e.year;
      return {
        type: 'geo', kind: 'event',
        id: e.id || ('event:' + e.personId + ':' + start + ':' + e.label),
        personId: e.personId, year: e.year ?? start, startYear: start, endYear: end,
        label: e.label, desc: e.desc, locId: e.locId,
        lat: loc.lat, lng: loc.lng, locName: loc.name,
        personName: person ? person.name : '',
        atRoles: e.atRoles || [],
        edgeWhens: e.edgeWhens || []
      };
    },
    rebuildIndex() { _idIndex = indexByIdAll(); },
    loadLayerText(text) {
      return loadLayerText(text).then(function (layer) {
        return HDMDataAdapter.setLayerData(layer);
      });
    },
    loadLayerFile(file) {
      if (!file) { return Promise.reject(new Error('loadLayerFile: нет файла')); }
      return new Promise(function (resolve, reject) {
        const reader = new FileReader();
        reader.onload = function () {
          try {
            resolve(HDMDataAdapter.setLayerData(JSON.parse(String(reader.result))));
          } catch (err) {
            reject(err);
          }
        };
        reader.onerror = function () { reject(new Error('loadLayerFile: ошибка чтения файла')); };
        reader.readAsText(file);
      });
    },
    setLayerData(layer) {
      installLayer(layer);
      return HDMDataAdapter.getLayerInfo();
    },
    getLayerInfo() {
      if (!_layerNodes) { return null; }
      return {
        format_version: _layerInfo ? _layerInfo.format_version : undefined,
        title: _layerInfo ? _layerInfo.title : '',
        readOnly: !!_layerInfo && _layerInfo.format_version > LAYER_SUPPORTED_VERSION
      };
    }
  };

  global.HDMDataAdapter = HDMDataAdapter;
})(window);
