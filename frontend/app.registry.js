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

TypeRegistry.register('person', {
  render(ctx, t, s, data, ds) {
    if (!isLayerVisible(ds.id, 'person')) return;
    data.getGraphData().people.forEach(p => {
      const le = data.getGraphData().familyEvents.find(e => e.type === 'life' && e.personId === p.id);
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
    for (const p of data.getGraphData().people) {
      const le = data.getGraphData().familyEvents.find(ev => ev.type === 'life' && ev.personId === p.id);
      if (le && Math.abs(my - t.y2s(le.lane)) < 7 && mx >= t.x2s(le.start) && mx <= t.x2s(le.end)) {
        return { type: 'person', id: p.id };
      }
    }
    return null;
  },
  infoCard(item, s, data) {
    const p = data.getGraphData().people.find(pp => pp.id === item.id);
    if (!p) return '';
    const years = (p.birth != null ? p.birth : '?') + ' — ' + (p.death != null ? p.death : 'н.в.');
    return '<div class="info-card"><div class="info-title">' + (p.name || 'Без имени')
      + '</div><div class="info-meta"><div><span>Годы:</span> ' + years
      + '</div></div><span class="info-tag" style="background:' + (p.color || '#888') + '20;color:' + (p.color || '#888') + '">Личность</span></div>';
  },
  searchIndex(data) {
    return data.getGraphData().people.map(p => ({
      type: 'person', id: p.id, title: p.name, subtitle: p.birth + '–' + (p.death || 'н.в.'), color: p.color
    }));
  }
});

TypeRegistry.register('event', {
  render(ctx, t, s, data, ds) {
    if (!isLayerVisible(ds.id, 'event')) return;
    data.getGraphData().familyEvents.filter(e => e.type === 'event').forEach(e => {
      if (e.year == null || e.lane == null) return;
      const isHov = s.hoverItem && s.hoverItem.type === 'event' && s.hoverItem.personId === e.personId && s.hoverItem.year === e.year;
      const isSel = s.selectedItem && s.selectedItem.type === 'event' && s.selectedItem.personId === e.personId && s.selectedItem.year === e.year;
      const x = t.x2s(e.year);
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
      if (e.type === 'event' && Math.hypot(mx - t.x2s(e.year), my - t.y2s(e.lane)) < 12) {
        return { type: 'event', id: e.id, personId: e.personId, year: e.year, label: e.label, desc: e.desc, lane: e.lane, locId: e.locId };
      }
    }
    return null;
  },
  infoCard(item, s, data) {
    const p = data.getGraphData().people.find(pp => pp.id === item.personId);
    const loc = item.locId ? data.getMapData().locations.find(l => l.id === item.locId) : null;
    return '<div class="info-card"><div class="info-title">' + (item.label || item.desc || 'Событие')
      + '</div><div class="info-meta"><div><span>Год:</span> ' + item.year + '</div>'
      + (p ? '<div><span>Кто:</span> ' + p.name + '</div>' : '')
      + (loc ? '<div><span>Место:</span> ' + loc.name + '</div>' : '')
      + (item.desc ? '<div style="margin-top:6px">' + item.desc + '</div>' : '')
      + '</div><span class="info-tag" style="background:rgba(232,184,109,0.16);color:#e8b86d">Событие</span></div>';
  },
  searchIndex(data) {
    return data.getGraphData().familyEvents.filter(e => e.type === 'event').map(e => {
      const p = data.getGraphData().people.find(pp => pp.id === e.personId);
      return {
        type: 'event', id: e.id, personId: e.personId, year: e.year, label: e.label, desc: e.desc,
        title: e.label || e.desc || 'Событие', subtitle: e.year + (p ? ' · ' + p.name : ''), color: '#e8b86d'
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
      type: 'historical', label: h.label, desc: h.desc, start: h.start, end: h.end,
      title: h.label, subtitle: h.start + (h.end !== h.start ? '–' + h.end : ''), color: '#e8b86d'
    }));
  }
});

TypeRegistry.register('geo', {
  infoCard(item) {
    if (item.kind === 'event') {
      const start = item.startYear ?? item.year;
      const end = item.endYear ?? item.year;
      const when = start === end ? String(start) : (start + ' – ' + end);
      return '<div class="info-card"><div class="info-title">' + item.label
        + '</div><div class="info-meta"><div><span>Год:</span> ' + when + '</div>'
        + (item.locName ? '<div><span>Место:</span> ' + item.locName + '</div>' : '')
        + (item.personName ? '<div><span>Кто:</span> ' + item.personName + '</div>' : '')
        + (item.desc ? '<div style="margin-top:6px">' + item.desc + '</div>' : '')
        + '</div><span class="info-tag" style="background:rgba(232,184,109,0.16);color:#e8b86d">Событие на карте</span></div>';
    }
    const coords = (item.lat != null && item.lng != null) ? (item.lat.toFixed(4) + '°N, ' + item.lng.toFixed(4) + '°E') : 'не указаны';
    return '<div class="info-card"><div class="info-title">' + (item.name || 'Без названия')
      + '</div><div class="info-meta"><div><span>Координаты:</span> ' + coords + '</div>'
      + '<div><span>Тип:</span> ' + ((item.domainType || item.type) === 'city' ? 'Город' : (item.domainType || item.type)) + '</div>'
      + '</div><span class="info-tag" style="background:rgba(76,212,149,0.16);color:#4cd495">Локация</span></div>';
  },
  searchIndex(data) {
    const locItems = data.getMapData().locations.map(loc => ({
      type: 'geo', kind: 'location', id: loc.id, name: loc.name, lat: loc.lat, lng: loc.lng,
      title: loc.name, subtitle: loc.lat.toFixed(2) + '°N, ' + loc.lng.toFixed(2) + '°E', color: '#4cd495'
    }));
    const locById = new Map(data.getMapData().locations.map(l => [l.id, l]));
    const eventItems = data.getGraphData().familyEvents.filter(e => e.type === 'event' && e.locId).map(e => {
      const loc = locById.get(e.locId);
      if (!loc) return null;
      const person = data.getGraphData().people.find(p => p.id === e.personId);
      const start = e.startYear ?? e.start ?? e.year;
      const end = e.endYear ?? e.end ?? e.year;
      return {
        type: 'geo', kind: 'event',
        id: e.id || ('event:' + e.personId + ':' + start + ':' + e.label),
        locId: e.locId, personId: e.personId, year: e.year ?? start, startYear: start, endYear: end,
        label: e.label, desc: e.desc, lat: loc.lat, lng: loc.lng, locName: loc.name,
        personName: person ? person.name : '',
        title: e.label || 'Событие',
        subtitle: (start === end ? String(start) : (start + '–' + end)) + ' · ' + loc.name + (person ? ' · ' + person.name : ''),
        color: '#e8b86d'
      };
    }).filter(Boolean);
    return locItems.concat(eventItems);
  }
});

