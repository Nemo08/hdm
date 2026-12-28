/**
 * HDM data boundary (P0).
 *
 * Public adapter contract (UI must use only this):
 * - getLayers() -> LayerEntry[]                // loaded LAYER JSON entries (tree source of truth)
 * - getLayerEntry(uid) -> LayerEntry | null
 * - loadLayerText(text) -> Promise<LayerInfo>   // validate + add a new independent entry
 * - loadLayerFile(file) -> Promise<LayerEntry>
 * - setLayerVisible(uid, visible) -> void      // hides content from views, keeps data
 * - getGraphData() -> { people, familyEvents, historicalEvents, edges } // views over VISIBLE layers
 * - getMapData()   -> { locations, geoEvents }
 * - getLayerObjects() -> object nodes of visible layers
 * - getObjectById(id, layerUid) -> canonical object | null
 * - getObjectKind(id, layerUid) -> string | null
 * - toGeoEventView(event) -> derived geo-event view | null (canonical event id preserved)
 * - whenSpan(when) -> { start, end } | null (single whens entry; no cross-when merging)
 * - rebuildIndex() -> void
 *
 * Notes:
 * - Each LAYER entry owns its stores (people/events/locations) and raw layer; nothing mixes between entries.
 * - getGraphData()/getMapData() aggregate only visible entries; item.layerId identifies the owning entry.
 * - Actor views keep raw whens and never invent birth/death from them (no life-line coercion).
 * - Node ids are unique inside one Layer but NOT across layers: identity is composite (layerUid + id).
 *   getObjectById(id, layerUid) resolves within the given layer; without layerUid the first-loaded
 *   match is returned (legacy fallback for callers without layer context).
 * - geoEvents is a derived view (event nodes with locId) and keeps canonical event id.
 * - Demo adapter can be replaced by an HDM adapter implementing the same contract.
 */
(function (global) {
  'use strict';

  // Loaded layer entries (single source of truth). Each entry:
  // { uid, layer, meta, counts, stores, visible, collapsed }
  const layerEntries = [];
  // Composite identity index: node ids are unique per Layer only, so lookups are keyed
  // by "layerUid|nodeId". The legacy map (raw id, first-loaded wins) serves callers
  // without layer context.
  let _idIndex = { composite: new Map(), legacy: new Map() };
  let _laneCounter = 0;   // lanes are unique across all entries
  let _uidCounter = 0;

  // ---------- LAYER v1 source ----------

  const LAYER_SUPPORTED_VERSION = 1;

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

  // Edge view for UI: keeps all raw fields, adds layerId and flattened claim_meta.
  function edgeViewOf(e, ownerId, layer) {
    const view = Object.assign({}, e, { layerId: ownerId });
    if (e.claim_meta) {
      view.status = e.claim_meta.status;
      view.note = e.claim_meta.note;
      view.citations = resolveCitations(e.claim_meta.citations, layer.sources);
    }
    return view;
  }

  function buildLayerStores(layer, cfg, laneState, ownerId) {
    const people = [];
    const familyEvents = [];
    const locations = [];
    const actorLaneById = {};

    for (const n of layer.nodes) {
      if (n.kind === 'place') {
        const g = pointGeomOf(n);
        if (g) {
          locations.push({ id: n.id, layerId: ownerId, name: n.label, lat: g.lat, lng: g.lng, type: n.subtype || 'city' });
        }
      }
    }

    for (const n of layer.nodes) {
      if (n.kind !== 'actor') { continue; }
      const lane = laneState.next++;
      // birth/death are NOT derived from whens: arbitrary whens (migration, census,
      // correspondence) must not be coerced into a life line. Raw whens stay intact;
      // the UI renders them as independent marks/segments.
      const p = {
        id: n.id,
        layerId: ownerId,
        type: 'person',
        name: n.label,
        birth: null,
        death: null,
        whens: Array.isArray(n.whens) ? n.whens : [],
        lane: lane,
        color: cfg.colors[lane % cfg.colors.length]
      };
      // alt_names are kept independently of claim_meta: alternative names must be
      // available in search and info card even when the node has no claim_meta.
      p.alt_names = n.alt_names || [];
      if (n.claim_meta) {
        p.status = n.claim_meta.status;
        p.note = n.claim_meta.note;
        p.citations = resolveCitations(n.claim_meta.citations, layer.sources);
      }
      people.push(p);
      actorLaneById[n.id] = lane;
    }

    for (const n of layer.nodes) {
      if (n.kind !== 'event') { continue; }
      const span = whensSpan(n.whens);
      const ev = {
        id: n.id,
        layerId: ownerId,
        kind: 'event',
        type: n.subtype || 'event',
        year: span ? span.start : null,
        start: span ? span.start : null,
        end: span ? span.end : null,
        label: n.label,
        desc: n.note || '',
        lane: -1,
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
        ev.lane = laneState.next++;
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
    const composite = new Map();
    const legacy = new Map();
    function add(layerUid, key, kind, object) {
      const ck = layerUid + '|' + String(key);
      if (!composite.has(ck)) { composite.set(ck, { kind: kind, object: object }); }
      const lk = String(key);
      if (!legacy.has(lk)) { legacy.set(lk, { kind: kind, object: object }); }
    }
    for (const entry of layerEntries) {
      const uid = entry.uid;
      entry.stores.family.people.forEach(function (p) { add(uid, p.id, 'person', p); });
      entry.stores.family.events.forEach(function (e) { if (e.id) { add(uid, e.id, e.kind, e); } });
      entry.stores.world.historicalEvents.forEach(function (h) { add(uid, h.id, 'historical', h); });
      entry.stores.geo.locations.forEach(function (l) { add(uid, l.id, 'geo', l); });
      for (const n of entry.layer.nodes) {
        add(uid, n.id, n.kind, n);
      }
    }
    return { composite: composite, legacy: legacy };
  }

  function lookup(id, layerUid) {
    if (id == null) return null;
    const key = String(id);
    return (layerUid != null)
      ? _idIndex.composite.get(layerUid + '|' + key) || null
      : _idIndex.legacy.get(key) || null;
  }

  function countKinds(layer) {
    const counts = { actor: 0, event: 0, place: 0, object: 0, edges: layer.edges.length };
    for (const n of layer.nodes) {
      if (n.kind === 'actor' || n.kind === 'event' || n.kind === 'place' || n.kind === 'object') { counts[n.kind]++; }
    }
    return counts;
  }

  function metaOf(layer) {
    // Only fields present in the layer; never invent missing values.
    const meta = {
      title: typeof layer.title === 'string' && layer.title !== '' ? layer.title : layer.id,
      id: layer.id,
      format_version: layer.format_version,
      version: layer.version,
      updated_at: layer.updated_at
    };
    if (layer.calendar_default != null) { meta.calendar_default = layer.calendar_default; }
    if (Array.isArray(layer.author) && layer.author.length) { meta.author = layer.author; }
    if (layer.license != null) { meta.license = layer.license; }
    if (layer.citation != null) { meta.citation = layer.citation; }
    return meta;
  }

  function createLayerEntry(layer) {
    const cfg = (typeof CFG !== 'undefined' && CFG) ? CFG : { startYear: 1900, endYear: 2030, colors: ['#6aa9ff', '#4cd495', '#e8b86d', '#f07b82', '#c792ea', '#7ec8ff', '#f78fb3', '#56d564'] };
    const uid = 'layer:' + (++_uidCounter);
    const laneState = { next: _laneCounter };
    const stores = buildLayerStores(layer, cfg, laneState, uid);
    _laneCounter = laneState.next;
    return {
      uid: uid,
      layer: layer,
      meta: metaOf(layer),
      counts: countKinds(layer),
      stores: stores,
      visible: true,
      collapsed: false
    };
  }

  function visibleEntries() {
    return layerEntries.filter(function (e) { return e.visible; });
  }

  function entryInfo(entry) {
    return {
      uid: entry.uid,
      title: entry.meta.title,
      format_version: entry.meta.format_version,
      readOnly: entry.meta.format_version > LAYER_SUPPORTED_VERSION
    };
  }

  const HDMDataAdapter = {
    name: 'hdm',
    getLayers() {
      return layerEntries.slice();
    },
    getLayerEntry(uid) {
      return layerEntries.find(function (e) { return e.uid === uid; }) || null;
    },
    setLayerVisible(uid, visible) {
      const entry = this.getLayerEntry(uid);
      if (!entry) { return; }
      entry.visible = !!visible;
    },
    getObjectById(id, layerUid) {
      const hit = lookup(id, layerUid);
      return hit ? hit.object : null;
    },
    getObjectKind(id, layerUid) {
      const hit = lookup(id, layerUid);
      return hit ? hit.kind : null;
    },
    getLayerObjects() {
      const out = [];
      for (const entry of visibleEntries()) {
        for (const n of entry.layer.nodes) {
          if (n.kind === 'object') { out.push(Object.assign({}, n, { layerId: entry.uid })); }
        }
      }
      return out;
    },
    getGraphData() {
      const people = [];
      const familyEvents = [];
      const historicalEvents = [];
      const edges = [];
      for (const entry of visibleEntries()) {
        people.push(...entry.stores.family.people);
        familyEvents.push(...entry.stores.family.events);
        historicalEvents.push(...entry.stores.world.historicalEvents);
        // Edge views carry layerId and flattened claim_meta fields for the UI card;
        // raw edge fields (type, from, to, directed, role, when, claim_meta) are preserved.
        edges.push(...entry.layer.edges.map(function (e) { return edgeViewOf(e, entry.uid, entry.layer); }));
      }
      return { people: people, familyEvents: familyEvents, historicalEvents: historicalEvents, edges: edges };
    },
    getMapData() {
      const locations = [];
      const geoEvents = [];
      for (const entry of visibleEntries()) {
        locations.push(...entry.stores.geo.locations);
        geoEvents.push(...entry.stores.family.events.filter(e => e.kind === 'event' && e.locId));
      }
      return { locations: locations, geoEvents: geoEvents };
    },
    // Builds a derived geo view for a canonical event (keeps canonical event id).
    toGeoEventView(e) {
      if (!e) return null;
      const loc = this.getObjectById(e.locId, e.layerId);
      if (!loc) return null;
      const person = e.personId != null ? this.getObjectById(e.personId, e.layerId) : null;
      const start = e.startYear ?? e.start ?? e.year;
      const end = e.endYear ?? e.end ?? e.year;
      return {
        type: 'geo', kind: 'event',
        id: e.id || ('event:' + e.personId + ':' + start + ':' + e.label),
        layerId: e.layerId,
        personId: e.personId, year: e.year ?? start, startYear: start, endYear: end,
        label: e.label, desc: e.desc, locId: e.locId,
        lat: loc.lat, lng: loc.lng, locName: loc.name,
        personName: person ? person.name : '',
        atRoles: e.atRoles || [],
        edgeWhens: e.edgeWhens || []
      };
    },
    // Parses a single whens entry into a year span { start, end } or null when the
    // entry carries no datable bound. Does not merge whens across entries.
    whenSpan(when) {
      if (!when || !when.value) { return null; }
      return timeToSpan(when.value);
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
      // Validate first: a load error must not touch already loaded entries.
      validateLayerStructure(layer);
      const entry = createLayerEntry(layer);
      layerEntries.push(entry);
      _idIndex = indexByIdAll();
      return entryInfo(entry);
    },
    getLayerInfo() {
      if (!layerEntries.length) { return null; }
      return entryInfo(layerEntries[layerEntries.length - 1]);
    }
  };

  global.HDMDataAdapter = HDMDataAdapter;
})(window);
