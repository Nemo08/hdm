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

TypeRegistry.register('person', {
  render(ctx, t, s, data, ds) {
    if (!isLayerVisible(ds.id, 'person')) return;
    const graph = data.getGraphData();
    graph.people.filter(p => p.layerId === ds.id).forEach(p => {
      const le = graph.familyEvents.find(e => e.kind === 'life' && e.personId === p.id);
      if (!le || le.start == null) return;
      const isHov = s.hoverItem && s.hoverItem.type === 'person' && s.hoverItem.id === p.id;
      const isSel = s.selectedItem && s.selectedItem.type === 'person' && s.selectedItem.id === p.id;
      const y = t.y2s(le.lane);
      const x1 = t.x2s(le.start);
      const x2 = t.x2s(le.end != null ? le.end : CFG.endYear);
      ctx.strokeStyle = p.color;
      ctx.lineWidth = ((isHov || isSel) ? 4.5 : 2.5);
      ctx.globalAlpha = (isHov || isSel) ? 1 : 0.62;
      ctx.lineCap = 'round';
      ctx.beginPath();
      ctx.moveTo(Math.max(-50, x1), y);
      ctx.lineTo(Math.min(canvas.width + 50, x2), y);
      ctx.stroke();
      ctx.globalAlpha = 1;
      ctx.fillStyle = p.color;
      ctx.beginPath();
      ctx.arc(x1, y, CFG.personRadius, 0, Math.PI * 2);
      ctx.fill();
    });
  },
  hitTest(mx, my, t, s, data, ds) {
    if (!isLayerVisible(ds.id, 'person')) return null;
    const graph = data.getGraphData();
    for (const p of graph.people) {
      if (p.layerId !== ds.id) continue;
      const le = graph.familyEvents.find(ev => ev.kind === 'life' && ev.personId === p.id);
      if (le && Math.abs(my - t.y2s(le.lane)) < 7 && mx >= t.x2s(le.start) && mx <= t.x2s(le.end)) {
        return { type: 'person', id: p.id, layerId: p.layerId };
      }
    }
    return null;
  },
  infoCard(item, s, data) {
    const p = data.getObjectById(item.id, item.layerId)
      || data.getGraphData().people.find(pp => pp.id === item.id && (item.layerId == null || pp.layerId === item.layerId));
    if (!p) return '';
    const years = (p.birth != null ? p.birth : '?') + ' — ' + (p.death != null ? p.death : 'н.в.');
    const meta = claimMetaHtml(p);
    return '<div class="info-card"><div class="info-title">' + (p.name || p.label || 'Без имени')
      + '</div><div class="info-meta"><div><span>Годы:</span> ' + years
      + '</div>' + meta
      + '</div><span class="info-tag" style="background:' + (p.color || '#888') + '20;color:' + (p.color || '#888') + '">Личность</span></div>';
  },
  searchIndex(data) {
    return data.getGraphData().people.map(p => ({
      type: 'person', id: p.id, layerId: p.layerId, title: p.name || p.label, subtitle: (p.birth != null ? p.birth : '?') + '–' + (p.death || 'н.в.'), color: p.color,
      desc: (Array.isArray(p.alt_names) ? p.alt_names.join(' ') : '') + ' ' + (p.note || '')
    }));
  }
});

TypeRegistry.register('event', {
  render(ctx, t, s, data, ds) {
    if (!isLayerVisible(ds.id, 'event')) return;
    data.getGraphData().familyEvents.filter(e => e.kind === 'event' && e.layerId === ds.id).forEach(e => {
      const year = e.year != null ? e.year : e.start;
      if (year == null || e.lane == null) return;
      const isHov = s.hoverItem && s.hoverItem.type === 'event' && String(s.hoverItem.id || '') === String(e.id || '') && s.hoverItem.personId === e.personId && s.hoverItem.year === year;
      const isSel = s.selectedItem && s.selectedItem.type === 'event' && String(s.selectedItem.id || '') === String(e.id || '') && s.selectedItem.personId === e.personId && s.selectedItem.year === year;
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
      const year = e.year != null ? e.year : e.start;
      if (e.kind === 'event' && e.layerId === ds.id && year != null && Math.hypot(mx - t.x2s(year), my - t.y2s(e.lane)) < 12) {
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
      const p = e.personId != null ? data.getObjectById(e.personId) : null;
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
