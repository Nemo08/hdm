const TypeRegistry = {
  renderers: {},
  hitTests: {},
  infoCards: {},
  searchIndexes: {},
  register(typeId, config) {
    if (config.render) this.renderers[typeId] = config.render;
    if (config.hitTest) this.hitTests[typeId] = config.hitTest;
    if (config.infoCard) this.infoCards[typeId] = config.infoCard;
    if (config.searchIndex) this.searchIndexes[typeId] = config.searchIndex;
  },
  getInfoCard(type) { return this.infoCards[type] || null; }
};

function claimMetaHtml(item) {
  if (!item) return '';
  const parts = [];
  if (item.status) {
    const labels = { confirmed: 'подтверждено', hypothesis: 'гипотеза', disputed: 'спорно', rejected: 'отклонено' };
    const colors = { confirmed: '#4cd495', hypothesis: '#e8b86d', disputed: '#f07b82', rejected: '#9aa3ad' };
    const label = labels[item.status] || item.status;
    const color = colors[item.status] || '#9aa3ad';
    parts.push('<div><span>Статус:</span> <span style="color:' + color + '">' + label + '</span></div>');
  }
  if (item.note) parts.push('<div><span>Примечание:</span> ' + item.note + '</div>');
  if (Array.isArray(item.citations) && item.citations.length) {
    const cites = item.citations.map(function (c) { return typeof c === 'string' ? c : (c && (c.title || c.source_id)) || ''; }).filter(Boolean);
    if (cites.length) parts.push('<div><span>Источники:</span> ' + cites.join(', ') + '</div>');
  }
  if (Array.isArray(item.alt_names) && item.alt_names.length) {
    parts.push('<div><span>Другие имена:</span> ' + item.alt_names.join(', ') + '</div>');
  }
  return parts.join('');
}

// Groups of a LAYER entry shown in the project tree (type = renderer/hit-test group key).
const LAYER_GROUPS = [
  { group: 'actor', type: 'person', label: 'Люди' },
  { group: 'event', type: 'event', label: 'События' },
  { group: 'place', type: 'geo', label: 'Места' },
  { group: 'object', type: 'object', label: 'Объекты' },
  { group: 'edges', type: 'connection', label: 'Связи' }
];

// LAYER edge types supported by the graph renderer.
const EDGE_TYPE_LABELS = {
  participated: 'Участие',
  at: 'Место события',
  part_of: 'Часть',
  related: 'Связано'
};
const EDGE_TYPE_COLORS = {
  participated: '#6aa9ff',
  at: '#4cd495',
  part_of: '#c792ea',
  related: '#9aa3ad'
};

function edgeNodeName(data, layerId, nodeId) {
  const o = data.getObjectById(nodeId, layerId);
  if (!o) return String(nodeId);
  return o.label || o.name || o.title || String(nodeId);
}

// Timeline anchor of a node inside one layer: { x, y } in screen space, or null
// when the node has no timeline anchor.
// Anchoring matrix (per LAYER v1 node kinds):
//   - actor:  anchored iff it has at least one whens entry with a datable bound
//             (personAnchorYear → personWhenSpans); actors without whens → null.
//   - event:  anchored iff its year/start parses (ev.year ?? ev.start); → null.
//   - place / object (any other kind): never anchored → null.
// One-anchor edges render a dashed stub to the anchored endpoint; zero-anchor
// edges have no Canvas geometry at all (see edgeGeometry).
function nodeAnchor(data, t, layerId, nodeId) {
  const graph = data.getGraphData();
  const p = graph.people.find(pp => pp.layerId === layerId && pp.id === nodeId);
  if (p) {
    const year = personAnchorYear(p, data);
    return year == null ? null : { x: t.x2s(year), y: t.y2s(p.lane) };
  }
  const ev = graph.familyEvents.find(e => e.layerId === layerId && e.id === nodeId && e.kind === 'event');
  if (ev) {
    const year = ev.year != null ? ev.year : ev.start;
    return year == null ? null : { x: t.x2s(year), y: t.y2s(ev.lane) };
  }
  return null;
}

// Resolved spans of an actor's whens, in raw order; entries without a datable
// bound are skipped. Whens are never merged into a single life span.
function personWhenSpans(p, data) {
  if (!p || !Array.isArray(p.whens)) { return []; }
  const spans = [];
  for (const w of p.whens) {
    const s = (data && data.whenSpan) ? data.whenSpan(w) : null;
    if (s) { spans.push(s); }
  }
  return spans;
}

// Year that anchors a person on the timeline: the first whens entry with a
// parseable bound (null when the actor has no datable whens).
function personAnchorYear(p, data) {
  const spans = personWhenSpans(p, data);
  return spans.length ? spans[0].start : null;
}

function drawEdgeArrow(ctx, x1, y1, x2, y2, color) {
  const angle = Math.atan2(y2 - y1, x2 - x1);
  const size = 7;
  ctx.fillStyle = color;
  ctx.beginPath();
  ctx.moveTo(x2, y2);
  ctx.lineTo(x2 - size * Math.cos(angle - Math.PI / 6), y2 - size * Math.sin(angle - Math.PI / 6));
  ctx.lineTo(x2 - size * Math.cos(angle + Math.PI / 6), y2 - size * Math.sin(angle + Math.PI / 6));
  ctx.closePath();
  ctx.fill();
}

function distToSegment(px, py, x1, y1, x2, y2) {
  const dx = x2 - x1;
  const dy = y2 - y1;
  const lenSq = dx * dx + dy * dy;
  if (lenSq === 0) return Math.hypot(px - x1, py - y1);
  let u = ((px - x1) * dx + (py - y1) * dy) / lenSq;
  u = Math.max(0, Math.min(1, u));
  return Math.hypot(px - (x1 + u * dx), py - (y1 + u * dy));
}

// Geometry of an edge in screen space: [p1, p2, stub]. p1/p2 always have x,y;
// stub marks that one endpoint was projected (no real timeline anchor).
// Returns null when BOTH endpoints lack anchors (zero-anchor edge): such an
// edge has no Canvas placement and is skipped by render/hitTest, but it is
// NOT lost — it stays in getGraphData().edges, remains searchable (the
// 'connection' searchIndex lists every edge) and its infoCard shows both
// endpoints. No fake coordinates are invented for unanchored edges.
function edgeGeometry(data, t, layerId, edge) {
  // Parent-child links are vertical at the child's birth x (see
  // parentChildVertical); every other edge uses the anchor matrix below.
  const vc = parentChildVertical(data, t, layerId, edge);
  if (vc) return [vc[0], vc[1], false];
  const a = nodeAnchor(data, t, layerId, edge.from);
  const b = nodeAnchor(data, t, layerId, edge.to);
  if (!a && !b) return null;
  if (a && b) return [a, b, false];
  // One endpoint lacks a timeline anchor: draw to/from a stub point below the
  // anchored endpoint; the stub point replaces the unanchored endpoint.
  const anchored = a || b;
  const stubPoint = { x: anchored.x, y: anchored.y + 26 };
  return a ? [a, stubPoint, true] : [stubPoint, b, true];
}

// Participation geometry for `participated` edges: the link is drawn on the
// actor's own lane, spanning the target event period (start → end). Returns
// [x1, y, x2] in screen space, or null when the edge is not participated, the
// actor has no lane, or the target event has no datable interval — in that
// case edgeGeometry (anchor matrix) is used instead.
function participationSegment(data, t, layerId, edge) {
  if (!edge || edge.type !== 'participated') return null;
  const graph = data.getGraphData();
  const actor = graph.people.find(p => p.layerId === layerId && p.id === edge.from);
  if (!actor || actor.lane == null) return null;
  const ev = graph.familyEvents.find(e => e.layerId === layerId && e.id === edge.to && e.kind === 'event');
  if (!ev || ev.start == null || ev.end == null || ev.end <= ev.start) return null;
  const y = t.y2s(actor.lane);
  return [t.x2s(ev.start), y, t.x2s(ev.end)];
}

// Parent-child (kinship) geometry: the link is anchored in time by the child's
// birth — the start of the child's lifeline — and the parent marks that same
// birth on their own lane. Both endpoints therefore share the child's birth x
// and differ only in lane, so the edge renders as a vertical segment. Returns
// [p1, p2] in screen space, or null when the edge is not actor→actor, an
// endpoint has no lane, or the child has no datable birth — edgeGeometry then
// falls back to the anchor matrix. Convention: from = parent, to = child.
function parentChildVertical(data, t, layerId, edge) {
  if (!edge) return null;
  const graph = data.getGraphData();
  const parent = graph.people.find(p => p.layerId === layerId && p.id === edge.from);
  const child = graph.people.find(p => p.layerId === layerId && p.id === edge.to);
  if (!parent || !child) return null;
  if (parent.lane == null || child.lane == null) return null;
  const birth = personAnchorYear(child, data);
  if (birth == null) return null;
  const x = t.x2s(birth);
  return [{ x, y: t.y2s(parent.lane) }, { x, y: t.y2s(child.lane) }];
}

function edgeItem(edge) {
  // UI type is 'edge'; the original LAYER type stays in edgeType.
  return Object.assign({}, edge, { type: 'edge', edgeType: edge.type });
}

TypeRegistry.register('person', {
  render(ctx, t, s, data, ds) {
    if (!isLayerVisible(ds.id, 'person')) return;
    const graph = data.getGraphData();
    graph.people.filter(p => p.layerId === ds.id).forEach(p => {
      const spans = personWhenSpans(p, data);
      if (!spans.length) return;
      const isHov = s.hoverItem && s.hoverItem.type === 'person' && s.hoverItem.id === p.id
        && (s.hoverItem.layerId == null || s.hoverItem.layerId === p.layerId);
      const isSel = s.selectedItem && s.selectedItem.type === 'person' && s.selectedItem.id === p.id
        && (s.selectedItem.layerId == null || s.selectedItem.layerId === p.layerId);
      const strong = isHov || isSel;
      const y = t.y2s(p.lane);
      ctx.strokeStyle = p.color;
      ctx.fillStyle = p.color;
      ctx.lineWidth = strong ? 4.5 : 2.5;
      ctx.globalAlpha = strong ? 1 : 0.62;
      ctx.lineCap = 'round';
      for (const sp of spans) {
        const x1 = t.x2s(sp.start);
        const x2 = t.x2s(sp.end != null ? sp.end : sp.start);
        const isInterval = x2 > x1 + 0.5;
        if (isInterval) {
          ctx.beginPath();
          ctx.moveTo(Math.max(-50, x1), y);
          ctx.lineTo(Math.min(canvas.width + 50, x2), y);
          ctx.stroke();
        }
        // Dot marks the when itself (instant or interval start).
        ctx.beginPath();
        ctx.arc(x1, y, strong ? CFG.personRadius + 1.5 : CFG.personRadius, 0, Math.PI * 2);
        ctx.fill();
        if (isInterval) {
          ctx.beginPath();
          ctx.arc(x2, y, strong ? CFG.personRadius : CFG.personRadius - 1, 0, Math.PI * 2);
          ctx.fill();
        }
      }
      ctx.globalAlpha = 1;
    });
  },
  hitTest(mx, my, t, s, data, ds) {
    if (!isLayerVisible(ds.id, 'person')) return null;
    const graph = data.getGraphData();
    for (const p of graph.people) {
      if (p.layerId !== ds.id) continue;
      const spans = personWhenSpans(p, data);
      if (!spans.length) continue;
      const y = t.y2s(p.lane);
      if (Math.abs(my - y) >= 7) continue;
      for (const sp of spans) {
        const x1 = t.x2s(sp.start);
        const x2 = t.x2s(sp.end != null ? sp.end : sp.start);
        if (Math.abs(mx - x1) <= CFG.personRadius + 3 || (x2 > x1 && mx >= x1 && mx <= x2)) {
          return { type: 'person', id: p.id, layerId: p.layerId };
        }
      }
    }
    return null;
  },
  infoCard(item, s, data) {
    const p = data.getObjectById(item.id, item.layerId)
      || data.getGraphData().people.find(pp => pp.id === item.id && (item.layerId == null || pp.layerId === item.layerId));
    if (!p) return '';
    // Raw whens only: no invented life span from arbitrary dates.
    const whensText = (Array.isArray(p.whens) && p.whens.length)
      ? p.whens.map(function (w) { return (w && w.value && w.value.raw) || '?'; }).join('; ')
      : 'н/д';
    const meta = claimMetaHtml(p);
    return '<div class="info-card"><div class="info-title">' + (p.name || p.label || 'Без имени')
      + '</div><div class="info-meta"><div><span>Когда:</span> ' + whensText + '</div>'
      + meta
      + '</div><span class="info-tag" style="background:' + (p.color || '#888') + '20;color:' + (p.color || '#888') + '">Личность</span></div>';
  },
  searchIndex(data) {
    return data.getGraphData().people.map(p => ({
      type: 'person', id: p.id, layerId: p.layerId, title: p.name || p.label,
      subtitle: (Array.isArray(p.whens) && p.whens.length)
        ? p.whens.map(function (w) { return (w && w.value && w.value.raw) || '?'; }).join('; ')
        : 'н/д',
      color: p.color,
      desc: (Array.isArray(p.alt_names) ? p.alt_names.join(' ') : '') + ' ' + (p.note || '')
    }));
  }
});

TypeRegistry.register('event', {
  render(ctx, t, s, data, ds) {
    if (!isLayerVisible(ds.id, 'event')) return;
    data.getGraphData().familyEvents.filter(e => e.kind === 'event' && e.layerId === ds.id).forEach(e => {
      const year = e.year != null ? e.year : e.start;
      const isHov = s.hoverItem && s.hoverItem.type === 'event' && String(s.hoverItem.id || '') === String(e.id || '') && s.hoverItem.personId === e.personId && s.hoverItem.year === year;
      const isSel = s.selectedItem && s.selectedItem.type === 'event' && String(s.selectedItem.id || '') === String(e.id || '') && s.selectedItem.personId === e.personId && s.selectedItem.year === year;
      const isInterval = e.start != null && e.end != null && e.end > e.start;
      if (isInterval) {
        // Interval event (e.g. a war): a vertical band spanning the period,
        // legacy-style — fillRect over the full canvas height + label on top.
        const x1 = t.x2s(e.start);
        const x2 = Math.max(x1 + CFG.minZoneWidth, t.x2s(e.end));
        if (x2 < -80 || x1 > canvas.width + 80) return;
        ctx.fillStyle = CFG.eventColors[e.type] || CFG.eventColors.era;
        ctx.globalAlpha = (isHov || isSel) ? 0.5 : 1;
        ctx.fillRect(x1, 0, x2 - x1, canvas.height);
        ctx.globalAlpha = (isHov || isSel) ? 1 : 0.72;
        ctx.fillStyle = '#e8b86d';
        ctx.font = '600 10px system-ui, sans-serif';
        ctx.textAlign = 'center';
        ctx.fillText(e.label, (x1 + x2) / 2, 82);
        ctx.globalAlpha = 1;
        return;
      }
      if (year == null || e.lane == null) return;
      // Point event: diamond marker on the event lane.
      const x = t.x2s(year);
      const y = t.y2s(e.lane);
      const sz = (isHov || isSel) ? 7 : CFG.eventSize;
      ctx.fillStyle = '#e8b86d';
      ctx.beginPath();
      ctx.moveTo(x, y - sz);
      ctx.lineTo(x + sz, y);
      ctx.lineTo(x, y + sz);
      ctx.lineTo(x - sz, y);
      ctx.closePath();
      ctx.fill();
    });
  },
  hitTest(mx, my, t, s, data, ds) {
    if (!isLayerVisible(ds.id, 'event')) return null;
    for (const e of data.getGraphData().familyEvents) {
      if (e.kind !== 'event' || e.layerId !== ds.id) continue;
      const year = e.year != null ? e.year : e.start;
      if (e.start != null && e.end != null && e.end > e.start) {
        // Interval band: any y inside the band's x-range hits (mirrors render).
        const x1 = t.x2s(e.start);
        const x2 = Math.max(x1 + CFG.minZoneWidth, t.x2s(e.end));
        if (mx >= x1 && mx <= x2) {
          return { type: 'event', id: e.id, layerId: e.layerId, personId: e.personId, year: year, label: e.label, desc: e.desc, lane: e.lane, locId: e.locId };
        }
        continue;
      }
      if (year != null && e.lane != null && Math.hypot(mx - t.x2s(year), my - t.y2s(e.lane)) < 12) {
        return { type: 'event', id: e.id, layerId: e.layerId, personId: e.personId, year: year, label: e.label, desc: e.desc, lane: e.lane, locId: e.locId };
      }
    }
    return null;
  },
  infoCard(item, s, data) {
    const ev = (item.id && data.getObjectById(item.id, item.layerId)) || item;
    const p = ev.personId != null ? data.getObjectById(ev.personId, ev.layerId) : null;
    const loc = ev.locId ? data.getObjectById(ev.locId, ev.layerId) : null;
    const roles = Array.isArray(ev.atRoles) ? ev.atRoles.filter(Boolean) : [];
    const meta = claimMetaHtml(ev);
    const year = ev.year != null ? ev.year : (ev.start != null ? ev.start : '?');
    return '<div class="info-card"><div class="info-title">' + (ev.label || ev.desc || 'Событие')
      + '</div><div class="info-meta"><div><span>Год:</span> ' + year + '</div>'
      + (p ? '<div><span>Кто:</span> ' + (p.name || p.label) + '</div>' : '')
      + (loc ? '<div><span>Место:</span> ' + (loc.name || loc.label) + '</div>' : '')
      + (roles.length ? '<div><span>Роли места:</span> ' + roles.join(', ') + '</div>' : '')
      + (ev.desc ? '<div style="margin-top:6px">' + ev.desc + '</div>' : '')
      + meta
      + '</div><span class="info-tag" style="background:rgba(232,184,109,0.16);color:#e8b86d">Событие</span></div>';
  },
  searchIndex(data) {
    return data.getGraphData().familyEvents.filter(e => e.kind === 'event').map(e => {
      // Участник резолвится внутри своего слоя: node id могут дублироваться
      // между слоями, и fallback без layerId вернул бы первого совпавшего
      // актора из чужого слоя.
      const p = e.personId != null ? data.getObjectById(e.personId, e.layerId) : null;
      const year = e.year != null ? e.year : e.start;
      return {
        type: 'event', id: e.id, layerId: e.layerId, personId: e.personId, year: year, label: e.label, desc: e.desc,
        title: e.label || e.desc || 'Событие', subtitle: (year != null ? year : '?') + (p ? ' · ' + (p.name || p.label) : ''),
        color: '#e8b86d'
      };
    });
  }
});

TypeRegistry.register('historical', {
  render(ctx, t, s, data, ds) {
    if (!isLayerVisible(ds.id, 'historical')) return;
    data.getGraphData().historicalEvents.forEach(h => {
      if (h.start == null) return;
      const x1 = t.x2s(h.start);
      const x2 = Math.max(x1 + CFG.minZoneWidth, t.x2s((h.end != null ? h.end : h.start + 1)));
      if (x2 < -80 || x1 > canvas.width + 80) return;
      const isHov = s.hoverItem && s.hoverItem.type === 'historical' && s.hoverItem.label === h.label;
      const isSel = s.selectedItem && s.selectedItem.type === 'historical' && s.selectedItem.label === h.label;
      ctx.fillStyle = CFG.eventColors[h.type] || CFG.eventColors.era;
      ctx.globalAlpha = (isHov || isSel) ? 0.5 : 1;
      ctx.fillRect(x1, 0, x2 - x1, canvas.height);
      ctx.globalAlpha = (isHov || isSel) ? 1 : 0.72;
      ctx.fillStyle = h.type === 'war' ? '#f07b82' : (h.type === 'census' ? '#6aa9ff' : '#e8b86d');
      ctx.font = '600 10px system-ui, sans-serif';
      ctx.textAlign = 'center';
      ctx.fillText(h.label, (x1 + x2) / 2, 82);
      ctx.globalAlpha = 1;
    });
  },
  hitTest(mx, my, t, s, data, ds) {
    if (!isLayerVisible(ds.id, 'historical')) return null;
    for (const h of data.getGraphData().historicalEvents) {
      const x1 = t.x2s(h.start);
      const x2 = Math.max(x1 + CFG.minZoneWidth, t.x2s(h.end || h.start + 1));
      if (mx >= x1 && mx <= x2) return Object.assign({}, h, { type: 'historical', hType: h.type });
    }
    return null;
  },
  infoCard(item) {
    const start = item.start != null ? item.start : '?';
    const end = item.end != null ? item.end : start;
    const period = (start !== '?' && end !== start) ? (start + ' – ' + end) : String(start);
    return '<div class="info-card"><div class="info-title">' + (item.label || 'Без названия')
      + '</div><div class="info-meta"><div><span>Период:</span> ' + period
      + '</div>' + (item.desc ? '<div style="margin-top:6px">' + item.desc + '</div>' : '')
      + '</div><span class="info-tag" style="background:rgba(232,184,109,0.16);color:#e8b86d">Эпоха</span></div>';
  },
  searchIndex(data) {
    // layerId здесь отсутствует: historicalEvents пока всегда пуст (stores.world
    // не наполняется адаптером), поэтому fallback getObjectById без слоя
    // (первый совпавший id) практически недостижим. Когда появятся
    // исторические события — передавать h.layerId аналогично другим индексам.
    return data.getGraphData().historicalEvents.map(h => ({
      type: 'historical', id: h.id, label: h.label, desc: h.desc, start: h.start, end: h.end,
      title: h.label, subtitle: h.start + (h.end !== h.start ? '–' + h.end : ''), color: '#e8b86d'
    }));
  }
});

TypeRegistry.register('geo', {
  infoCard(item, s, data) {
    if (item.kind === 'event') {
      const start = item.startYear ?? item.year;
      const end = item.endYear ?? item.year;
      const when = start === end ? String(start) : (start + ' – ' + end);
      const roles = Array.isArray(item.atRoles) ? item.atRoles.filter(Boolean) : [];
      const meta = claimMetaHtml(item);
      return '<div class="info-card"><div class="info-title">' + (item.label || 'Событие')
        + '</div><div class="info-meta"><div><span>Год:</span> ' + when + '</div>'
        + (item.locName ? '<div><span>Место:</span> ' + item.locName + '</div>' : '')
        + (item.personName ? '<div><span>Кто:</span> ' + item.personName + '</div>' : '')
        + (roles.length ? '<div><span>Роли места:</span> ' + roles.join(', ') + '</div>' : '')
        + (item.desc ? '<div style="margin-top:6px">' + item.desc + '</div>' : '')
        + meta
        + '</div><span class="info-tag" style="background:rgba(232,184,109,0.16);color:#e8b86d">Событие на карте</span></div>';
    }
    const loc = (item && item.id && data && data.getObjectById) ? (data.getObjectById(item.id, item.layerId) || item) : item;
    const coords = (loc.lat != null && loc.lng != null) ? (loc.lat.toFixed(4) + '°N, ' + loc.lng.toFixed(4) + '°E') : 'не указаны';
    const meta = claimMetaHtml(loc);
    return '<div class="info-card"><div class="info-title">' + (loc.name || loc.label || 'Без названия')
      + '</div><div class="info-meta"><div><span>Координаты:</span> ' + coords + '</div>'
      + '<div><span>Тип:</span> ' + ((loc.domainType || loc.type || loc.subtype) === 'city' ? 'Город' : (loc.domainType || loc.type || loc.subtype || 'место')) + '</div>'
      + meta
      + '</div><span class="info-tag" style="background:rgba(76,212,149,0.16);color:#4cd495">Локация</span></div>';
  },
  searchIndex(data) {
    const mapData = data.getMapData();
    const locItems = mapData.locations.map(loc => ({
      type: 'geo', kind: 'location', id: loc.id, layerId: loc.layerId, name: loc.name, lat: loc.lat, lng: loc.lng,
      title: loc.name || loc.label, subtitle: (loc.lat != null ? loc.lat.toFixed(2) + '°N, ' + loc.lng.toFixed(2) + '°E' : ''), color: '#4cd495'
    }));
    const eventItems = mapData.geoEvents.map(e => {
      const view = data.toGeoEventView(e);
      if (!view) return null;
      const start = view.startYear ?? view.year;
      const end = view.endYear ?? view.year;
      return Object.assign({}, view, {
        title: view.label || 'Событие',
        subtitle: (start === end ? String(start) : (start + '–' + end)) + ' · ' + (view.locName || '') + (view.personName ? ' · ' + view.personName : ''),
        color: '#e8b86d'
      });
    }).filter(Boolean);
    return locItems.concat(eventItems);
  }
});

TypeRegistry.register('object', {
  infoCard(item, s, data) {
    const obj = (item && item.id && data && data.getObjectById) ? (data.getObjectById(item.id, item.layerId) || item) : item;
    const meta = claimMetaHtml(obj);
    const props = obj && obj.props && typeof obj.props === 'object' && !Array.isArray(obj.props)
      ? Object.keys(obj.props).map(function (k) { return '<div><span>' + k + ':</span> ' + String(obj.props[k]) + '</div>'; }).join('')
      : '';
    return '<div class="info-card"><div class="info-title">' + (obj.label || obj.name || 'Объект')
      + '</div><div class="info-meta">' + props + meta
      + '</div><span class="info-tag" style="background:rgba(106,169,255,0.16);color:#6aa9ff">Объект</span></div>';
  },
  searchIndex(data) {
    const objs = (data.getLayerObjects ? data.getLayerObjects() : []);
    return objs.map(function (o) {
      return { type: 'object', id: o.id, layerId: o.layerId, title: o.label || o.name || 'Объект', subtitle: o.kind || 'object', color: '#6aa9ff' };
    });
  }
});

// Edges of LAYER entries: real connections only (from → to, directed, role, type).
// Canvas placement depends on anchors (see nodeAnchor): one unanchored endpoint is
// projected onto the anchored one with a dashed stub; edges where BOTH endpoints
// lack anchors (e.g. place → object) have no geometry and are not drawn or
// hit-tested on the Canvas — they remain available via search and info card.
TypeRegistry.register('connection', {
  render(ctx, t, s, data, ds) {
    if (!isLayerVisible(ds.id, 'connection')) return;
    const graph = data.getGraphData();
    for (const edge of graph.edges) {
      if (edge.layerId !== ds.id) continue;
      const isSel = s.selectedItem && s.selectedItem.type === 'edge'
        && s.selectedItem.id === edge.id && s.selectedItem.layerId === edge.layerId;
      const color = EDGE_TYPE_COLORS[edge.type] || '#9aa3ad';
      const seg = participationSegment(data, t, ds.id, edge);
      if (seg) {
        // Participation on the actor's own lane, spanning the event period.
        const sx1 = seg[0], sy = seg[1], sx2 = seg[2];
        ctx.strokeStyle = color;
        ctx.lineWidth = isSel ? 3 : 1.5;
        ctx.globalAlpha = isSel ? 1 : 0.75;
        ctx.beginPath();
        ctx.moveTo(sx1, sy);
        ctx.lineTo(sx2, sy);
        ctx.stroke();
        if (edge.directed) drawEdgeArrow(ctx, sx1, sy, sx2, sy, color);
        ctx.globalAlpha = 1;
        continue;
      }
      const geo = edgeGeometry(data, t, ds.id, edge);
      if (!geo) continue;
      const [p1, p2, stub] = geo;
      ctx.strokeStyle = color;
      ctx.lineWidth = isSel ? 3 : 1.5;
      ctx.globalAlpha = isSel ? 1 : 0.75;
      if (stub) ctx.setLineDash([4, 3]);
      if (p1.x === p2.x && p1.y === p2.y) {
        // self-loop: small ring instead of a zero-length line
        ctx.beginPath();
        ctx.arc(p1.x, p1.y, 6, 0, Math.PI * 2);
        ctx.stroke();
      } else {
        ctx.beginPath();
        ctx.moveTo(p1.x, p1.y);
        ctx.lineTo(p2.x, p2.y);
        ctx.stroke();
        if (edge.directed) drawEdgeArrow(ctx, p1.x, p1.y, p2.x, p2.y, color);
      }
      if (stub) {
        const m = (p1.y > p2.y) ? p1 : p2; // the projected endpoint
        ctx.fillStyle = color;
        ctx.fillRect(m.x - 3, m.y - 3, 6, 6);
      }
      ctx.setLineDash([]);
      ctx.globalAlpha = 1;
    }
  },
  hitTest(mx, my, t, s, data, ds) {
    if (!isLayerVisible(ds.id, 'connection')) return null;
    const graph = data.getGraphData();
    for (const edge of graph.edges) {
      if (edge.layerId !== ds.id) continue;
      const seg = participationSegment(data, t, ds.id, edge);
      if (seg) {
        if (distToSegment(mx, my, seg[0], seg[1], seg[2], seg[1]) <= 6) {
          // Yield to the target event's marker when the click sits on it, so a
          // point-event diamond stays selectable at its anchor.
          const anchor = nodeAnchor(data, t, ds.id, edge.to);
          if (!anchor || Math.hypot(mx - anchor.x, my - anchor.y) > 8) return edgeItem(edge);
        }
        continue;
      }
      const geo = edgeGeometry(data, t, ds.id, edge);
      if (!geo) continue;
      const [p1, p2] = geo;
      if (p1.x === p2.x && p1.y === p2.y) {
        if (Math.hypot(mx - p1.x, my - p1.y) <= 8) return edgeItem(edge);
        continue;
      }
      if (distToSegment(mx, my, p1.x, p1.y, p2.x, p2.y) <= 6) return edgeItem(edge);
    }
    return null;
  },
  infoCard(item, s, data) {
    const typeKey = item.edgeType || item.type;
    const typeLabel = EDGE_TYPE_LABELS[typeKey] || typeKey || 'Связь';
    const entry = data.getLayerEntry ? data.getLayerEntry(item.layerId) : null;
    const rows = [];
    rows.push('<div><span>От:</span> ' + edgeNodeName(data, item.layerId, item.from) + '</div>');
    rows.push('<div><span>До:</span> ' + edgeNodeName(data, item.layerId, item.to) + '</div>');
    rows.push('<div><span>Направление:</span> ' + (item.directed ? 'направленная (from → to)' : 'ненаправленная') + '</div>');
    if (item.role != null) rows.push('<div><span>Роль:</span> ' + item.role + '</div>');
    if (item.when && item.when.raw != null) rows.push('<div><span>Когда:</span> ' + item.when.raw + '</div>');
    if (entry) rows.push('<div><span>Слой:</span> ' + entry.meta.title + '</div>');
    const meta = claimMetaHtml(item);
    return '<div class="info-card"><div class="info-title">' + typeLabel
      + '</div><div class="info-meta">' + rows.join('') + meta
      + '</div><span class="info-tag" style="background:rgba(154,163,173,0.16);color:#9aa3ad">Связь</span></div>';
  },
  searchIndex(data) {
    return data.getGraphData().edges.map(e => ({
      type: 'edge', id: e.id, layerId: e.layerId,
      title: (EDGE_TYPE_LABELS[e.type] || e.type) + ': ' + edgeNodeName(data, e.layerId, e.from) + ' → ' + edgeNodeName(data, e.layerId, e.to),
      subtitle: (e.role ? String(e.role) : '') + (e.directed === false ? ' · ненаправленная' : ''),
      color: EDGE_TYPE_COLORS[e.type] || '#9aa3ad'
    }));
  }
});

// Edge items carry type 'edge' (selection, search, isSameItem), while the renderer
// group key is 'connection'; alias the info card lookup so updateInfo finds it.
TypeRegistry.infoCards['edge'] = TypeRegistry.infoCards['connection'];

// Metadata card for a selected LAYER entry (right panel). Only present fields are shown.
TypeRegistry.register('layer', {
  infoCard(item, s, data) {
    const entry = (data.getLayerEntry ? data.getLayerEntry(item.uid) : null);
    if (!entry) return '<div class="empty-state">Слой не найден</div>';
    const meta = entry.meta;
    const parts = [];
    function row(label, value) {
      if (value == null || value === '') return;
      parts.push('<div><span>' + label + ':</span> ' + value + '</div>');
    }
    row('ID', meta.id);
    row('format_version', meta.format_version);
    row('version', meta.version);
    row('updated_at', meta.updated_at);
    row('calendar_default', meta.calendar_default);
    if (Array.isArray(meta.author) && meta.author.length) {
      const names = meta.author.map(function (a) {
        return (a && (a.name || a.orcid || a.contact || a.url)) || '';
      }).filter(Boolean).join(', ');
      row('Авторы', names);
    }
    row('license', meta.license);
    row('citation', meta.citation);
    const counts = entry.counts;
    const countsLine = LAYER_GROUPS.map(function (g) {
      const n = g.group === 'edges' ? counts.edges : counts[g.group];
      return g.label + ' ' + n;
    }).join(' · ');
    return '<div class="info-card"><div class="info-title">' + meta.title
      + '</div><div class="info-meta">' + parts.join('')
      + '<div class="layer-counts">' + countsLine + '</div>'
      + '</div><span class="info-tag" style="background:rgba(232,184,109,0.16);color:#e8b86d">Слой'
      + (meta.format_version > 1 ? ' · только для чтения' : '')
      + (entry.visible ? '' : ' · скрыт') + '</span></div>';
  }
});

// Card for a selected tree group (content filtering of the views).
TypeRegistry.register('group', {
  infoCard(item, s, data) {
    const entry = (data.getLayerEntry ? data.getLayerEntry(item.uid) : null);
    const def = LAYER_GROUPS.find(function (g) { return g.group === item.group; });
    if (!entry || !def) return '<div class="empty-state">Группа не найдена</div>';
    const count = item.group === 'edges' ? entry.counts.edges : entry.counts[item.group];
    return '<div class="info-card"><div class="info-title">' + def.label
      + '</div><div class="info-meta">'
      + '<div><span>Слой:</span> ' + entry.meta.title + '</div>'
      + '<div><span>Количество:</span> ' + count + '</div>'
      + '</div><span class="info-tag" style="background:rgba(106,169,255,0.16);color:#6aa9ff">Группа · фильтр представления</span></div>';
  }
});
