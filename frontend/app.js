// ---------- Project tree (layers) ----------

// Datasets mirror layer entries for renderers/hit-tests (one dataset per LAYER).
function syncDatasets() {
  state.datasets = {};
  for (const entry of HDMDataAdapter.getLayers()) {
    state.datasets[entry.uid] = {
      id: entry.uid,
      name: entry.meta.title,
      loaded: true,
      layers: LAYER_GROUPS.map(g => ({ id: g.group, type: g.type, label: g.label, visible: entry.visible }))
    };
  }
}

function isLayerVisible(datasetId, layerType) {
  const ds = state.datasets[datasetId];
  if (!ds) return false;
  const gf = state.groupFilter;
  if (gf) {
    if (gf.uid !== datasetId) return false;
    const def = LAYER_GROUPS.find(g => g.group === gf.group);
    if (!def || def.type !== layerType) return false;
  }
  const layer = ds.layers.find(l => l.type === layerType);
  return layer ? layer.visible : false;
}

function getActiveDatasets() {
  return Object.values(state.datasets).filter(ds => ds.loaded);
}

function groupCount(entry, group) {
  return group === 'edges' ? entry.counts.edges : entry.counts[group];
}

function renderLayerTree() {
  const treeEl = document.getElementById('layer-tree');
  if (!treeEl) return;
  treeEl.innerHTML = '';
  const entries = HDMDataAdapter.getLayers();
  if (!entries.length) {
    const empty = document.createElement('div');
    empty.className = 'tree-empty';
    empty.innerHTML = 'Проект пуст. Нажмите <b>+</b> в заголовке, чтобы загрузить LAYER JSON.';
    treeEl.appendChild(empty);
    return;
  }
  for (const entry of entries) {
    treeEl.appendChild(buildLayerEntryEl(entry));
  }
  applyLayerSearchFilter();
}

function buildLayerEntryEl(entry) {
  const el = document.createElement('div');
  el.className = 'tree-entry'
    + (entry.visible ? '' : ' hidden')
    + (entry.collapsed ? ' collapsed' : '')
    + (state.selectedLayerUid === entry.uid ? ' selected' : '');
  el.dataset.uid = entry.uid;

  const header = document.createElement('div');
  header.className = 'tree-entry-header';
  header.setAttribute('role', 'button');
  header.setAttribute('tabindex', '0');
  header.setAttribute('aria-expanded', String(!entry.collapsed));
  header.innerHTML = '<span class="tree-toggle">▾</span>'
    + '<span class="tree-vis" role="button" tabindex="0" title="' + (entry.visible ? 'Скрыть слой' : 'Показать слой') + '" aria-label="' + (entry.visible ? 'Скрыть слой' : 'Показать слой') + '">' + (entry.visible ? '◉' : '○') + '</span>'
    + '<span class="tree-entry-title">' + entry.meta.title + '</span>'
    + '<span class="entry-badge">v' + entry.meta.format_version + '</span>';

  const visEl = header.querySelector('.tree-vis');
  visEl.onclick = (e) => { e.stopPropagation(); toggleLayerVisibility(entry.uid); };
  visEl.onkeydown = (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); e.stopPropagation(); toggleLayerVisibility(entry.uid); } };

  const toggleEl = header.querySelector('.tree-toggle');
  toggleEl.onclick = (e) => {
    e.stopPropagation();
    entry.collapsed = !entry.collapsed;
    el.classList.toggle('collapsed', entry.collapsed);
    header.setAttribute('aria-expanded', String(!entry.collapsed));
  };

  header.onclick = () => selectLayer(entry.uid);
  header.onkeydown = (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); selectLayer(entry.uid); } };

  el.appendChild(header);

  const groupsEl = document.createElement('div');
  groupsEl.className = 'tree-groups';
  for (const g of LAYER_GROUPS) {
    const row = document.createElement('div');
    row.className = 'tree-group-row';
    row.dataset.group = g.group;
    row.setAttribute('role', 'button');
    row.setAttribute('tabindex', '0');
    row.innerHTML = '<span class="group-label">' + g.label + '</span><span class="group-count">' + groupCount(entry, g.group) + '</span>';
    const activate = () => selectGroup(entry.uid, g.group);
    row.onclick = activate;
    row.onkeydown = (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); activate(); } };
    groupsEl.appendChild(row);
  }
  el.appendChild(groupsEl);
  return el;
}

function refreshTreeSelection() {
  document.querySelectorAll('.tree-entry').forEach(el => {
    el.classList.toggle('selected', el.dataset.uid === state.selectedLayerUid);
  });
  document.querySelectorAll('.tree-group-row').forEach(row => {
    const gf = state.groupFilter;
    const entryEl = row.closest('.tree-entry');
    const selected = !!gf && !!entryEl && entryEl.dataset.uid === gf.uid && row.dataset.group === gf.group;
    row.classList.toggle('selected', selected);
  });
}

function selectLayer(uid) {
  if (state.selectedLayerUid === uid) {
    // Повторный клик по активному слою снимает выбор.
    state.selectedLayerUid = null;
    state.groupFilter = null;
    updateInfo(null);
  } else {
    state.selectedLayerUid = uid;
    state.groupFilter = null;
    updateInfo({ type: 'layer', uid: uid });
  }
  refreshTreeSelection();
}

function toggleLayerVisibility(uid) {
  const entry = HDMDataAdapter.getLayerEntry(uid);
  if (!entry) return;
  HDMDataAdapter.setLayerVisible(uid, !entry.visible);
  syncDatasets();
  rebuildSearchIndex();
  renderLayerTree();
  renderAll();
  // Открытые результаты поиска должны пересчитаться под новую видимость слоёв.
  const searchInput = document.getElementById('global-search');
  const searchBox = document.getElementById('search-results');
  if (searchInput && searchBox && searchBox.classList.contains('visible') && searchInput.value.trim()) {
    showSearchResults(performGlobalSearch(searchInput.value));
  }
}

function selectGroup(uid, group) {
  state.selectedLayerUid = uid;
  if (state.groupFilter && state.groupFilter.uid === uid && state.groupFilter.group === group) {
    // Повторный клик по выбранной группе снимает фильтр.
    state.groupFilter = null;
    updateInfo({ type: 'layer', uid: uid });
  } else {
    state.groupFilter = { uid: uid, group: group };
    updateInfo({ type: 'group', uid: uid, group: group });
  }
  refreshTreeSelection();
  renderAll();
}

function applyLayerSearchFilter() {
  const input = document.getElementById('layer-search');
  const q = input ? input.value.trim().toLowerCase() : '';
  document.querySelectorAll('.tree-entry').forEach(el => {
    const title = el.querySelector('.tree-entry-title').textContent.toLowerCase();
    const titleMatch = !q || title.includes(q);
    let anyGroupShown = false;
    el.querySelectorAll('.tree-group-row').forEach(row => {
      const label = row.querySelector('.group-label').textContent.toLowerCase();
      const show = !q || label.includes(q) || titleMatch;
      row.style.display = show ? '' : 'none';
      if (show) anyGroupShown = true;
    });
    el.style.display = (!q || titleMatch || anyGroupShown) ? '' : 'none';
  });
}

// Data is provided by HDMDataAdapter (data-adapter.js) — single source of truth.
// Layer entries are added via HDMDataAdapter.setLayerData / loadLayerFile.

function rebuildSearchIndex() {
  state.allItems = [];
  Object.keys(TypeRegistry.searchIndexes).forEach(typeId => {
    const indexer = TypeRegistry.searchIndexes[typeId];
    if (indexer) state.allItems.push(...indexer(HDMDataAdapter));
  });
}

function performGlobalSearch(query) {
  if (!query.trim()) return [];
  const q = query.toLowerCase();
  return state.allItems.filter(item =>
    item.title.toLowerCase().includes(q)
    || (item.subtitle && item.subtitle.toLowerCase().includes(q))
    || (item.desc && item.desc.toLowerCase().includes(q))
  ).slice(0, 20);
}

function showSearchResults(results) {
  const box = document.getElementById('search-results');
  if (!box) return;
  if (results.length === 0) {
    box.innerHTML = '<div class="search-empty">Ничего не найдено</div>';
  } else {
    box.innerHTML = results.map(r => {
      const rid = r.id != null ? r.id : (r.personId != null ? r.personId : (r.label || r.name || ''));
      return '<div class="search-result-item" role="option" tabindex="0"'
        + ' data-type="' + r.type + '" data-id="' + rid + '"'
        + ' data-layer-id="' + (r.layerId != null ? r.layerId : '') + '"'
        + ' data-year="' + (r.year || '') + '" data-label="' + (r.label || r.name || '') + '">'
        + '<div class="search-result-title">' + r.title
        + '<span class="search-result-tag">' + r.type + '</span></div>'
        + '<div class="search-result-sub">' + (r.subtitle || '') + '</div></div>';
    }).join('');
    box.querySelectorAll('.search-result-item').forEach(el => {
      const activate = () => {
        navigateToItem(el.dataset.type, el.dataset.id, el.dataset.year ? Number(el.dataset.year) : null, el.dataset.label, el.dataset.layerId || null);
        box.classList.remove('visible');
        document.getElementById('global-search').value = '';
      };
      el.onclick = activate;
      el.onkeydown = (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); activate(); } };
    });
  }
  box.classList.add('visible');
}

let canvas, ctx, container, trackWrapper, globalCursor, yearDisplay;
let map, geoLayer;

function getViewWidth() {
  const mainArea = document.getElementById('main-area');
  return (mainArea && mainArea.getBoundingClientRect().width) || canvas.width || 0;
}
function getCurrentYearFromOffset() {
  return (getViewWidth() / 2 - state.offsetX) / (CFG.pxPerYear * state.scale) + CFG.startYear;
}
function centerOnYear(year) {
  state.offsetX = (getViewWidth() / 2) - ((year - CFG.startYear) * CFG.pxPerYear * state.scale);
}
function zoomAroundCursor(factor) {
  const anchorYear = getCurrentYearFromOffset();
  state.scale = Math.max(0.002, Math.min(8, state.scale * factor));
  centerOnYear(anchorYear);
  renderAll();
}

function navigateToItem(type, id, year, label, layerId) {
  if (type === 'person') {
    const p = HDMDataAdapter.getObjectById(id, layerId);
    if (p) {
      if (state.view !== 'graph') setView('graph');
      const anchorYear = personAnchorYear(p, HDMDataAdapter);
      if (anchorYear != null) centerOnYear(anchorYear);
      renderAll();
      selectObject('person', p.id, p.layerId, { type: 'person', id: p.id, layerId: p.layerId });
    }
  } else if (type === 'event') {
    const byId = HDMDataAdapter.getObjectById(id, layerId);
    const e = (byId && byId.kind === 'event' ? byId : null) || HDMDataAdapter.getGraphData().familyEvents.find(ev =>
      ev.kind === 'event' && (String(ev.personId) === String(id) || ev.label === label) && (!year || ev.year === year)
      && (layerId == null || ev.layerId === layerId)
    );
    if (e) {
      if (state.view !== 'graph') setView('graph');
      if (e.year != null) centerOnYear(e.year);
      renderAll();
      selectObject('event', e.id, e.layerId, { type: 'event', id: e.id, layerId: e.layerId, personId: e.personId, year: e.year, label: e.label, desc: e.desc, lane: e.lane, locId: e.locId });
    }
  } else if (type === 'historical') {
    const h = HDMDataAdapter.getObjectById(id, layerId);
    if (h) {
      if (state.view !== 'graph') setView('graph');
      if (h.start != null) centerOnYear(h.start);
      renderAll();
      selectObject('historical', h.id, layerId, Object.assign({}, h, { type: 'historical', hType: h.hType || h.type }));
    }
  } else if (type === 'geo') {
    // Canonical event id or legacy geo-event key
    const eventById = (!String(id).startsWith('loc')) ? HDMDataAdapter.getObjectById(id, layerId) : null;
    if (String(id).startsWith('geo-event:') || (eventById && eventById.kind === 'event')) {
      let ev = null;
      if (String(id).startsWith('geo-event:')) {
        // Legacy key (personId:year:label) carries no layer context, so the
        // lookup scans all layers and the first match wins. If node ids or
        // event labels duplicate across layers, a different layer's event may
        // be selected. Canonical 'event' ids (below) are layer-scoped.
        const parts = String(id).split(':');
        const personId = Number(parts[1]);
        const evYear = Number(parts[2]);
        const evLabel = parts.slice(3).join(':');
        ev = HDMDataAdapter.getGraphData().familyEvents.find(e => e.kind === 'event' && e.personId === personId && e.year === evYear && e.label === evLabel);
      } else {
        ev = eventById;
      }
      const loc = ev ? HDMDataAdapter.getObjectById(ev.locId, ev.layerId) : null;
      if (ev && loc) {
        if (state.view !== 'map') setView('map');
        if (!map) { try { initMap(); } catch (e) {} }
        const yearVal = ev.year ?? ev.startYear ?? ev.start ?? null;
        if (yearVal != null) centerOnYear(yearVal);
        if (map && loc.lat != null && loc.lng != null) map.setView([loc.lat, loc.lng], 11);
        const person = HDMDataAdapter.getObjectById(ev.personId, ev.layerId);
        selectObject('geo', ev.id, ev.layerId, {
          type: 'geo', kind: 'event', id: ev.id || String(id), layerId: ev.layerId,
          personId: ev.personId, year: ev.year, startYear: ev.startYear ?? ev.start ?? ev.year, endYear: ev.endYear ?? ev.end ?? ev.year,
          label: ev.label, desc: ev.desc, locId: ev.locId, lat: loc.lat, lng: loc.lng, locName: loc.name,
          personName: person ? person.name : ''
        });
        renderAll();
      }
      return;
    }
    const loc = HDMDataAdapter.getObjectById(id, layerId) || HDMDataAdapter.getMapData().locations.find(l =>
      (layerId == null || l.layerId === layerId) && (String(l.id) === String(id) || l.name === id || l.name === label));
    if (loc) {
      if (state.view !== 'map') setView('map');
      if (!map) { try { initMap(); } catch (e) {} }
      if (map && loc.lat != null && loc.lng != null) map.setView([loc.lat, loc.lng], 11);
      updateInfo(Object.assign({}, loc, { type: 'geo', kind: 'location', domainType: loc.domainType || loc.type }));
      renderAll();
    }
  } else if (type === 'object') {
    const obj = HDMDataAdapter.getObjectById(id, layerId);
    if (obj) {
      if (state.view !== 'graph') setView('graph');
      selectObject('object', obj.id, obj.layerId, { type: 'object', id: obj.id, layerId: obj.layerId, label: obj.label || obj.name });
      renderAll();
    }
  } else if (type === 'edge') {
    // Edges are not in the object index; resolve within graph edges by id + layer.
    const e = HDMDataAdapter.getGraphData().edges.find(ev =>
      String(ev.id) === String(id) && (layerId == null || ev.layerId === layerId));
    if (e) {
      if (state.view !== 'graph') setView('graph');
      renderAll();
      selectObject('edge', e.id, e.layerId, edgeItem(e));
    }
  }
}

function setView(view) {
  state.view = view;
  document.querySelectorAll('.view-btn').forEach(btn => {
    const active = btn.dataset.view === view;
    btn.classList.toggle('active', active);
    btn.setAttribute('aria-pressed', String(active));
  });
  document.getElementById('canvas-container').style.display = view === 'map' ? 'none' : 'block';
  document.getElementById('map-container').style.display = view === 'map' ? 'block' : 'none';
  if (view === 'map') {
    try { initMap(); } catch (err) { console.warn('Map init failed:', err); }
    setTimeout(() => {
      if (map) { try { map.invalidateSize(); } catch (e) {} }
      renderAll();
    }, 60);
    renderAll();
  } else {
    resizeCanvas();
  }
}

function initMap() {
  if (map) return;
  const containerEl = document.getElementById('map-container');
  const fallback = document.getElementById('map-fallback');
  if (typeof L === 'undefined') {
    if (fallback) fallback.style.display = 'flex';
    return;
  }
  if (fallback) fallback.style.display = 'none';
  map = L.map('map-container', { zoomControl: false, attributionControl: true, minZoom: 3, maxZoom: 18 }).setView([55.7558, 37.6173], 5);
  L.tileLayer('https://{s}.tile.openstreetmap.de/{z}/{x}/{y}.png', {
    attribution: '&copy; OpenStreetMap contributors', maxZoom: 19, subdomains: 'abc'
  }).addTo(map);
  L.control.zoom({ position: 'topright' }).addTo(map);
  geoLayer = L.layerGroup().addTo(map);
  map.on('click', () => selectObject(null, null, null, null));
  renderGeoMarkers();
}

function getGeoEventsForTime(adapter, currentYear) {
  const mapData = adapter.getMapData();
  return mapData.geoEvents
    .filter(e => {
      const start = e.startYear ?? e.start ?? e.year;
      const end = e.endYear ?? e.end ?? e.year;
      if (start == null) return false;
      if (end !== start) return currentYear >= start && currentYear <= end;
      return Math.abs((e.year ?? start) - currentYear) <= 3;
    })
    .map(e => adapter.toGeoEventView(e))
    .filter(Boolean);
}

function renderGeoMarkers() {
  if (!map || !geoLayer || typeof L === 'undefined') return;
  geoLayer.clearLayers();

  const currentYear = getCurrentYearFromOffset();
  const geoEvents = getGeoEventsForTime(HDMDataAdapter, currentYear);
  const activeLocIds = new Set(geoEvents.map(e => e.locId));
  const locations = HDMDataAdapter.getMapData().locations;

  // Show base location only when it has a geo-event in the current time window (or is selected)
  locations.forEach(loc => {
    if (loc.lat == null || loc.lng == null) return;
    if (!isLayerVisible(loc.layerId, 'geo')) return;
    const isSel = state.selectedItem && state.selectedItem.type === 'geo' && state.selectedItem.kind !== 'event' && state.selectedItem.id === loc.id && state.selectedItem.layerId === loc.layerId;
    const active = activeLocIds.has(loc.id);
    if (!active && !isSel) return;
    const marker = L.circleMarker([loc.lat, loc.lng], {
      radius: isSel ? 8 : 6,
      color: isSel ? '#4cd495' : '#6b7a6f',
      weight: isSel ? 2.5 : 1.5,
      fillColor: '#4cd495',
      fillOpacity: 0.9
    });
    marker.bindTooltip(loc.name, { direction: 'right', offset: [10, 0], opacity: 0.9 });
    marker.on('click', (e) => {
      L.DomEvent.stopPropagation(e);
      selectObject('geo', loc.id, loc.layerId, Object.assign({}, loc, { type: 'geo', kind: 'location', domainType: loc.type }));
      renderGeoMarkers();
    });
    marker.addTo(geoLayer);
  });

  geoEvents.forEach(ev => {
    if (ev.lat == null || ev.lng == null) return;
    if (!isLayerVisible(ev.layerId, 'event')) return;
    const isSel = state.selectedItem && state.selectedItem.type === 'geo' && state.selectedItem.kind === 'event' && state.selectedItem.id === ev.id && state.selectedItem.layerId === ev.layerId;
    const start = ev.startYear ?? ev.year;
    const end = ev.endYear ?? ev.year;
    const nearCurrent = start === end ? Math.abs(start - currentYear) <= 0.5 : (currentYear >= start && currentYear <= end);
    const marker = L.circleMarker([ev.lat, ev.lng], {
      radius: isSel ? 8 : (nearCurrent ? 7 : 6),
      color: isSel ? '#f3f6fa' : '#0b0d10',
      weight: 1.5,
      fillColor: nearCurrent ? '#e8b86d' : '#6aa9ff',
      fillOpacity: (isSel || nearCurrent) ? 0.95 : 0.75
    });
    const when = start === end ? String(start) : (start + '–' + end);
    marker.bindTooltip(when + ' · ' + ev.label, { direction: 'top', offset: [0, -8], opacity: 0.95 });
    marker.on('click', (e) => {
      L.DomEvent.stopPropagation(e);
      selectObject('geo', ev.id, ev.layerId, ev);
      renderGeoMarkers();
    });
    marker.addTo(geoLayer);
  });
}

function getTransforms() {
  return {
    x2s: yr => (yr - CFG.startYear) * CFG.pxPerYear * state.scale + state.offsetX,
    y2s: ln => ln * CFG.laneHeight + state.offsetY,
    s2x: sx => (sx - state.offsetX) / (CFG.pxPerYear * state.scale) + CFG.startYear
  };
}

function resizeCanvas() {
  if (!canvas || !container) return;
  canvas.width = container.clientWidth;
  canvas.height = container.clientHeight;
  if (!state.initializedX) {
    centerOnYear(1950);
    state.initializedX = true;
  }
  const h = (HDMDataAdapter.getGraphData().people.length || 8) * CFG.laneHeight;
  state.offsetY = (canvas.height - h) / 2 - 10;
  renderAll();
}

function renderAll() {
  if (state.view === 'graph') renderGraph();
  else renderGeoMarkers();
  renderTimeline();
  updateGlobalCursor();
}

function updateGlobalCursor() {
  if (!globalCursor || !trackWrapper) return;
  const tr = trackWrapper.getBoundingClientRect();
  globalCursor.style.left = (tr.left + tr.width / 2) + 'px';
  globalCursor.style.top = tr.top + 'px';
  globalCursor.style.height = tr.height + 'px';
  globalCursor.style.bottom = 'auto';
  globalCursor.style.display = 'block';
}

function renderGraph() {
  if (!ctx || !canvas) return;
  ctx.fillStyle = '#0f1622';
  ctx.fillRect(0, 0, canvas.width, canvas.height);

  const t = getTransforms();
  const cx = canvas.width / 2;
  const datasets = getActiveDatasets();

  // current-year vertical line
  ctx.strokeStyle = 'rgba(232, 184, 109, 0.22)';
  ctx.lineWidth = 1;
  ctx.beginPath();
  ctx.moveTo(cx, 0);
  ctx.lineTo(cx, canvas.height - 96);
  ctx.stroke();

  // historical zones (legacy renderer; LAYER entries provide no historical events)
  if (TypeRegistry.renderers.historical) {
    for (const ds of datasets) {
      TypeRegistry.renderers.historical(ctx, t, state, HDMDataAdapter, ds);
    }
  }

  // LAYER edges (registry 'connection'): real connections from → to, drawn under nodes.
  if (TypeRegistry.renderers.connection) {
    for (const ds of datasets) {
      TypeRegistry.renderers.connection(ctx, t, state, HDMDataAdapter, ds);
    }
  }

  // people
  if (TypeRegistry.renderers.person) {
    for (const ds of datasets) {
      TypeRegistry.renderers.person(ctx, t, state, HDMDataAdapter, ds);
    }
  }

  // events
  if (TypeRegistry.renderers.event) {
    for (const ds of datasets) {
      TypeRegistry.renderers.event(ctx, t, state, HDMDataAdapter, ds);
    }
  }

  // name labels (keep out of panels; hide when bar is offscreen)
  if (datasets.some(ds => isLayerVisible(ds.id, 'person'))) {
    const layersPanel = document.getElementById('layers-sidebar');
    const infoPanel = document.getElementById('info-sidebar');
    const layersOpen = layersPanel && !layersPanel.classList.contains('collapsed');
    const infoOpen = infoPanel && !infoPanel.classList.contains('collapsed');
    const canvasRect = canvas.getBoundingClientRect();
    let safeLeft = 56;
    if (layersOpen) {
      const r = layersPanel.getBoundingClientRect();
      // extra margin for panel shadow/blur
      safeLeft = Math.max(safeLeft, r.right - canvasRect.left + 56);
    }
    let safeRightMargin = 32;
    if (infoOpen) {
      const r = infoPanel.getBoundingClientRect();
      // extra margin for panel shadow/blur
      safeRightMargin = Math.max(safeRightMargin, canvasRect.right - r.left + 56);
    }
    const rightLimit = canvas.width - safeRightMargin;

    ctx.font = '600 11.5px system-ui, sans-serif';
    ctx.textBaseline = 'middle';
    ctx.fillStyle = '#e7edf5';
    const graphData = HDMDataAdapter.getGraphData();
    graphData.people.forEach(p => {
      // Name anchors on the first datable when; actors without whens get no label.
      const spans = personWhenSpans(p, HDMDataAdapter);
      if (!spans.length) return;
      const anchor = spans[0];
      const y = t.y2s(p.lane);
      const anchorX = t.x2s(anchor.start);
      const spanLeft = t.x2s(Math.min.apply(null, spans.map(sp => sp.start)));
      const spanRight = t.x2s(Math.max.apply(null, spans.map(sp => sp.end != null ? sp.end : sp.start)));
      // Hide name if none of the person's marks fall into the safe area
      if (spanRight < safeLeft || spanLeft > rightLimit) return;

      const w = ctx.measureText(p.name).width;
      const minX = safeLeft;
      const maxX = rightLimit - w;
      if (maxX < minX) return; // no room to show full name

      // Prefer placing name just left of the anchor, but clamp fully into safe area
      let nameX = anchorX - w - 12;
      if (nameX < minX) nameX = minX;
      if (nameX > maxX) nameX = maxX;
      ctx.fillText(p.name, nameX, y - 10);
    });
  }
}

function renderTimeline() {
  if (!trackWrapper || !yearDisplay) return;
  const transforms = getTransforms();
  const trackW = trackWrapper.clientWidth;
  const viewW = getViewWidth();
  const shift = (viewW - trackW) / 2;
  const currentYear = getCurrentYearFromOffset();
  const ppy = CFG.pxPerYear * state.scale;
  yearDisplay.textContent = ppy >= 38 ? formatYearMonth(currentYear) : String(Math.round(currentYear));
  trackWrapper.querySelectorAll('.tick').forEach(tick => tick.remove());

  const vs = transforms.s2x(shift - 60);
  const ve = transforms.s2x(shift + trackW + 60);

  if (ppy >= 38) {
    for (let m = Math.floor(vs * 12) - 1; m <= Math.ceil(ve * 12) + 1; m++) {
      const y = m / 12;
      const sx = transforms.x2s(y) - shift;
      if (sx < -60 || sx > trackW + 60) continue;
      const mi = ((m % 12) + 12) % 12;
      const isYear = mi === 0;
      const isQuarter = mi % 3 === 0;
      // Show year ticks always; quarters at medium zoom; all months only when very zoomed in
      if (!isYear && !(isQuarter && ppy >= 38) && !(ppy >= 80)) continue;
      if (!isYear && !isQuarter && ppy < 80) continue;

      const tick = document.createElement('div');
      tick.className = 'tick' + (isYear ? ' major' : '') + (Math.abs(y - currentYear) < 1 / 24 ? ' active' : '');
      tick.style.left = sx + 'px';
      if (!isYear) {
        const h = isQuarter ? 8 : 5;
        tick.style.height = h + 'px';
        tick.style.top = (22 - h / 2) + 'px'; // center on track line
        tick.style.opacity = isQuarter ? '0.75' : '0.45';
      }
      // Only label years on the axis; month names are shown in #year-display
      if (isYear) {
        const lbl = document.createElement('div');
        lbl.className = 'tick-label';
        lbl.textContent = String(Math.floor((m - mi) / 12));
        tick.appendChild(lbl);
      }
      trackWrapper.appendChild(tick);
    }
    return;
  }

  let interval = 1;
  if (ppy < 0.08) interval = 1000;
  else if (ppy < 0.18) interval = 500;
  else if (ppy < 0.4) interval = 200;
  else if (ppy < 1.2) interval = 100;
  else if (ppy < 2.5) interval = 50;
  else if (ppy < 5) interval = 25;
  else if (ppy < 9) interval = 10;
  else if (ppy < 16) interval = 5;
  else if (ppy < 28) interval = 2;
  else interval = 1;

  const majorEvery = interval >= 500 ? 1000 : (interval >= 200 ? 1000 : (interval >= 100 ? 500 : (interval >= 50 ? 100 : (interval >= 25 ? 100 : 10))));
  for (let y = Math.ceil(vs / interval) * interval; y <= Math.floor(ve / interval) * interval; y += interval) {
    const sx = transforms.x2s(y) - shift;
    if (sx < -80 || sx > trackW + 80) continue;
    const isMajor = (y % majorEvery === 0);
    const tick = document.createElement('div');
    tick.className = 'tick' + (isMajor ? ' major' : '') + (Math.abs(y - currentYear) < Math.max(0.5, interval / 2) ? ' active' : '');
    tick.style.left = sx + 'px';
    // Label major ticks, and also non-major when there's enough space
    const pxPerTick = interval * ppy;
    if (isMajor || pxPerTick >= 44) {
      const lbl = document.createElement('div');
      lbl.className = 'tick-label';
      lbl.textContent = String(y);
      tick.appendChild(lbl);
    }
    trackWrapper.appendChild(tick);
  }
}

function hitTestGraph(mx, my) {
  const t = getTransforms();
  // Precise lane geometry first (markers, then lane segments), wide interval
  // bands last: a person marker or a participation segment on an actor lane
  // must win over the vertical band of an interval event covering the x-range.
  for (const typeId of ['person', 'connection', 'event', 'historical']) {
    for (const ds of getActiveDatasets()) {
      const tester = TypeRegistry.hitTests[typeId];
      const hit = tester ? tester(mx, my, t, state, HDMDataAdapter, ds) : null;
      if (hit) return hit;
    }
  }
  return null;
}

function resolveSelectedObject(type, id, layerId, fallback) {
  // For derived view objects (e.g. geo-event with map-specific fields), prefer fallback.
  if (fallback && fallback.kind === 'event' && fallback.type === 'geo') return fallback;

  const byId = HDMDataAdapter.getObjectById(id, layerId);
  if (byId) {
    // Return canonical object with UI type hint.
    if (type === 'historical') return Object.assign({}, byId, { type: 'historical', hType: byId.hType || byId.type });
    if (type === 'geo') return Object.assign({}, byId, { type: 'geo', kind: byId.kind || 'location', domainType: byId.domainType || byId.type });
    if (type === 'person') return Object.assign({}, byId, { type: 'person' });
    return Object.assign({}, byId, { type: type || byId.type });
  }
  return fallback || null;
}

function selectObject(type, id, layerId, fallback) {
  const obj = resolveSelectedObject(type, id, layerId, fallback);
  state.selectedId = obj ? (obj.id != null ? String(obj.id) : null) : null;
  state.selectedType = obj ? (obj.type || type || null) : null;
  updateInfo(obj);
  return obj;
}

function updateInfo(item) {
  state.selectedItem = item;
  state.selectedId = item ? (item.id != null ? String(item.id) : null) : (state.selectedId || null);
  state.selectedType = item ? (item.type || null) : null;
  const c = document.getElementById('info-content');
  if (!c) return;
  if (!item) {
    state.selectedId = null;
    state.selectedType = null;
    c.innerHTML = '<div class="empty-state"><div class="empty-icon">◎</div>Кликните на элемент<br>для просмотра деталей</div>';
    return;
  }
  const cardGen = TypeRegistry.getInfoCard(item.type);
  c.innerHTML = cardGen ? cardGen(item, state, HDMDataAdapter) : '<div class="empty-state">Нет информации</div>';
}

function sameLayer(a, b) {
  return a.layerId == null || b.layerId == null || a.layerId === b.layerId;
}

function isSameItem(a, b) {
  if (!a && !b) return true;
  if (!a || !b || a.type !== b.type) return false;
  if (a.type === 'person') return a.id === b.id && sameLayer(a, b);
  if (a.type === 'event') return a.personId === b.personId && a.year === b.year && sameLayer(a, b);
  if (a.type === 'historical') return a.label === b.label;
  if (a.type === 'edge') return a.id === b.id && sameLayer(a, b);
  if (a.type === 'geo') {
    if (a.kind === 'event' || b.kind === 'event') return a.kind === b.kind && a.id === b.id && sameLayer(a, b);
    return a.id === b.id && sameLayer(a, b);
  }
  return false;
}

function setLoadStatus(text, cls) {
  const el = document.getElementById('load-status');
  if (!el) return;
  el.textContent = text || '';
  el.className = 'load-status' + (cls ? ' ' + cls : '');
}

function afterLayerLoaded(info) {
  syncDatasets();
  rebuildSearchIndex();
  renderLayerTree();
  renderAll();
  // Новый слой становится активным: показываем его метаданные.
  state.selectedLayerUid = info.uid;
  state.groupFilter = null;
  refreshTreeSelection();
  updateInfo({ type: 'layer', uid: info.uid });
  setLoadStatus('');
}

function handleLayerFile(file) {
  setLoadStatus('Загрузка...', '');
  HDMDataAdapter.loadLayerFile(file).then(afterLayerLoaded).catch(err => {
    setLoadStatus('Ошибка загрузки: ' + (err && err.message ? err.message : String(err)), 'is-error');
    console.error('LAYER load error', err);
  });
}

function initApp() {
  canvas = document.getElementById('canvas');
  ctx = canvas.getContext('2d', { alpha: false });
  container = document.getElementById('canvas-container');
  trackWrapper = document.getElementById('track-wrapper');
  globalCursor = document.getElementById('global-cursor');
  yearDisplay = document.getElementById('year-display');

  // Panel toggles
  const layersSidebar = document.getElementById('layers-sidebar');
  const layersToggle = document.getElementById('layers-toggle');
  if (layersToggle && layersSidebar) {
    layersToggle.onclick = () => {
      const collapsed = layersSidebar.classList.toggle('collapsed');
      layersToggle.setAttribute('aria-expanded', String(!collapsed));
    };
  }
  const infoSidebar = document.getElementById('info-sidebar');
  const infoToggle = document.getElementById('info-toggle');
  if (infoToggle && infoSidebar) {
    infoToggle.onclick = () => {
      const collapsed = infoSidebar.classList.toggle('collapsed');
      infoToggle.classList.toggle('active', !collapsed);
      infoToggle.setAttribute('aria-expanded', String(!collapsed));
    };
  }

  // Zoom buttons
  const zoomIn = document.getElementById('zoom-in');
  const zoomOut = document.getElementById('zoom-out');
  const zoomReset = document.getElementById('zoom-reset');
  if (zoomIn) zoomIn.onclick = () => zoomAroundCursor(1.4);
  if (zoomOut) zoomOut.onclick = () => zoomAroundCursor(1 / 1.4);
  if (zoomReset) zoomReset.onclick = () => { state.scale = 1; centerOnYear(1950); renderAll(); };

  // Layer tree + add-layer menu
  renderLayerTree();

  const addLayerBtn = document.getElementById('add-layer-btn');
  const addMenu = document.getElementById('add-menu');
  const layerFileInput = document.getElementById('layer-file-input');
  const closeAddMenu = () => {
    if (!addMenu) return;
    addMenu.setAttribute('hidden', '');
    if (addLayerBtn) addLayerBtn.setAttribute('aria-expanded', 'false');
  };
  if (addLayerBtn && addMenu) {
    addLayerBtn.onclick = (e) => {
      e.stopPropagation();
      const willOpen = addMenu.hasAttribute('hidden');
      if (willOpen) addMenu.removeAttribute('hidden'); else closeAddMenu();
      addLayerBtn.setAttribute('aria-expanded', String(willOpen));
    };
    document.addEventListener('click', e => {
      if (!e.target.closest('#add-layer-btn') && !e.target.closest('#add-menu')) closeAddMenu();
    });
    const menuLoadLayer = document.getElementById('menu-load-layer');
    if (menuLoadLayer && layerFileInput) {
      menuLoadLayer.onclick = () => { closeAddMenu(); layerFileInput.click(); };
    }
  }
  if (layerFileInput) {
    layerFileInput.addEventListener('change', async (e) => {
      const file = e.target.files && e.target.files[0];
      if (file) handleLayerFile(file);
      layerFileInput.value = '';
    });
  }

  // Layer search
  const layerSearch = document.getElementById('layer-search');
  if (layerSearch) {
    layerSearch.addEventListener('input', applyLayerSearchFilter);
  }

  // Global search
  const searchInput = document.getElementById('global-search');
  if (searchInput) {
    searchInput.addEventListener('input', e => showSearchResults(performGlobalSearch(e.target.value)));
    searchInput.addEventListener('focus', () => {
      if (searchInput.value.trim()) showSearchResults(performGlobalSearch(searchInput.value));
    });
  }
  document.addEventListener('click', e => {
    const sr = document.getElementById('search-results');
    if (sr && !e.target.closest('#global-search-wrapper')) sr.classList.remove('visible');
  });

  // View switcher
  document.querySelectorAll('.view-btn').forEach(b => { b.onclick = () => setView(b.dataset.view); });

  // Graph interactions
  const drag = { mode: null, lastX: 0, lastY: 0, moved: false };

  container.addEventListener('mousemove', e => {
    if (state.view !== 'graph') return;
    const r = container.getBoundingClientRect();
    const item = hitTestGraph(e.clientX - r.left, e.clientY - r.top);
    if (!isSameItem(state.hoverItem, item)) {
      state.hoverItem = item;
      container.style.cursor = item ? 'pointer' : (state.isDragging ? 'grabbing' : 'grab');
      renderAll();
    }
  });

  container.addEventListener('click', e => {
    if (state.view !== 'graph' || drag.moved) return;
    const r = container.getBoundingClientRect();
    const hit = hitTestGraph(e.clientX - r.left, e.clientY - r.top);
    if (hit) selectObject(hit.type, hit.id, hit.layerId != null ? hit.layerId : null, hit); else selectObject(null, null, null, null);
    state.hoverItem = hit;
    renderAll();
  });

  container.addEventListener('dblclick', e => {
    if (state.view !== 'graph') return;
    const r = container.getBoundingClientRect();
    const hit = hitTestGraph(e.clientX - r.left, e.clientY - r.top);
    if (!hit) return;
    let year = null;
    if (hit.type === 'event') year = hit.year;
    else if (hit.type === 'person') {
      const p = HDMDataAdapter.getObjectById(hit.id, hit.layerId != null ? hit.layerId : null);
      if (p) year = personAnchorYear(p, HDMDataAdapter);
    } else if (hit.type === 'historical') year = hit.start;
    if (year == null) return;
    centerOnYear(year);
    selectObject(hit.type, hit.id, hit.layerId != null ? hit.layerId : null, hit);
    state.hoverItem = hit;
    renderAll();
  });

  container.addEventListener('wheel', e => {
    if (state.view !== 'graph') return;
    e.preventDefault();
    zoomAroundCursor(Math.exp(-e.deltaY * 0.0014));
  }, { passive: false });

  container.addEventListener('mousedown', e => {
    if (state.view !== 'graph') return;
    drag.mode = 'graph';
    drag.moved = false;
    drag.lastX = e.clientX;
    drag.lastY = e.clientY;
    state.isDragging = true;
  });

  // Timeline interactions
  trackWrapper.addEventListener('mousedown', e => {
    drag.mode = 'timeline';
    drag.moved = false;
    drag.lastX = e.clientX;
    trackWrapper.style.cursor = 'grabbing';
    e.preventDefault();
  });
  trackWrapper.addEventListener('wheel', e => {
    e.preventDefault();
    zoomAroundCursor(Math.exp(-e.deltaY * 0.0016));
  }, { passive: false });

  window.addEventListener('mousemove', e => {
    if (!drag.mode) return;
    const dx = e.clientX - drag.lastX;
    const dy = e.clientY - drag.lastY;
    if (Math.hypot(dx, dy) > 2) drag.moved = true;
    state.offsetX += dx;
    if (drag.mode === 'graph') state.offsetY += dy;
    drag.lastX = e.clientX;
    drag.lastY = e.clientY;
    renderAll();
  });

  window.addEventListener('mouseup', () => {
    if (drag.mode === 'timeline') trackWrapper.style.cursor = '';
    drag.mode = null;
    state.isDragging = false;
  });

  window.addEventListener('resize', () => {
    if (state.view === 'graph') resizeCanvas();
    else { if (map) { try { map.invalidateSize(); } catch (e) {} } renderAll(); }
  });

  resizeCanvas();
}

document.addEventListener('DOMContentLoaded', initApp);

