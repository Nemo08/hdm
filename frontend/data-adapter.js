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
    geo: { locations: [] }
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

  const HDMDataAdapter = {
    name: 'demo',
    loadDemo(cfg) {
      loadFamilyData(cfg);
      loadWorldData();
      loadGeoData();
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
    getGraphData() {
      return {
        people: Stores.family.people,
        familyEvents: Stores.family.events,
        historicalEvents: Stores.world.historicalEvents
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
        personName: person ? person.name : ''
      };
    },
    rebuildIndex() { _idIndex = indexById(); }
  };

  global.HDMDataAdapter = HDMDataAdapter;
})(window);
