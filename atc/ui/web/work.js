// The displays that a controller works with. One Desk shows one position;
// what it shows and offers depends on the kind of position.

import { api, app, attempt, confirmed, dialog, h, kindName, mount, note, span, words, capital, zulu } from './core.js';
import { Surface } from './surface.js';
import { Scope } from './scope.js';

const ground = f => f.ground || '';
const RATES = [[0, '❚❚', 'Pause'], [1, '1×', 'Real time'], [2, '2×', 'Twice as fast'], [4, '4×', 'Four times as fast'], [8, '8×', 'Eight times as fast']];

export class Desk {
  constructor(root, id) {
    this.id = id;
    this.kind = app.field.positions.find(p => p.id === id).kind;
    this.selected = null;
    this.draft = null; // an instruction that is being put together
    this.hint = null;
    this.said = -1;
    this.gone = false;
    this.build(root);
    this.keys = e => this.key(e);
    document.addEventListener('keydown', this.keys);
    this.listener = () => this.update();
    app.listeners.add(this.listener);
    this.update();
    if (this.kind === 'approach' || this.kind === 'tower') this.radar();
  }
  close() {
    this.gone = true;
    app.listeners.delete(this.listener);
    document.removeEventListener('keydown', this.keys);
    this.map?.close(); this.scope?.close();
  }
  get s() { return app.state.shift; }
  get pos() { return this.s.positions.find(p => p.id === this.id); }
  get mine() { return this.pos.mine && this.s.role !== 'observer'; }
  /** The positions whose traffic is worked here: this one and those that
   *  are combined into it. */
  get here() { const top = this.pos.into || this.id; return this.s.positions.filter(p => p.id === top || p.into === top).map(p => p.id); }
  flight(cs) { return this.s.flights.find(f => f.cs === cs); }
  target(cs) { return this.s.targets.find(t => t.cs === cs); }

  build(root) {
    const E = this.el = {
      bar: h('header.bar'), rack: h('aside.rack', { 'aria-label': 'Flight strips' }), panel: h('section.panel', { 'aria-label': 'Instructions' }),
      desk: h('div.desk-alerts'), captions: h('ol.captions', { role: 'log', 'aria-label': 'What is said on the radio' }), hint: h('div.hint'), display: h('section.display'), status: h('div.status'),
    };
    this.input = h('input', { type: 'text', 'data-key': 'say', autocomplete: 'off', spellcheck: 'false', 'aria-label': 'Say on the radio', maxlength: 300,
      onkeydown: e => { if (e.key === 'Escape') { this.input.value = ''; this.input.blur(); e.stopPropagation(); } } });
    this.prefix = h('span.prefix');
    const say = h('form.say', { onsubmit: e => { e.preventDefault(); this.say(); } }, this.prefix, this.input, h('button', { type: 'submit' }, 'Transmit'));
    const radio = h('section.radio', { 'aria-label': 'Radio' }, E.captions, say);
    root.replaceChildren(h('div.desk.' + this.kind, E.bar, h('main', h('div.left', E.status, E.display, radio), h('div.right', E.desk, E.rack, E.hint, E.panel))));
    const f = app.field;
    if (this.kind === 'ground' || this.kind === 'tower') {
      this.map = new Surface(f, { select: cs => this.select(cs), taxiway: n => this.addTaxiway(n), pad: this.kind === 'tower' ? { left: 20, right: 330, top: 40, bottom: 24 } : undefined });
      E.display.append(this.map.canvas, this.tools(this.map, () => this.map.zoom(1.3), () => this.map.zoom(1 / 1.3), () => this.map.reset()));
    }
  }
  tools(view, inn, out, home, ...more) {
    return h('div.tools', h('button', { type: 'button', onclick: inn, 'aria-label': 'Zoom in' }, '+'), h('button', { type: 'button', onclick: out, 'aria-label': 'Zoom out' }, '−'), h('button', { type: 'button', onclick: home }, 'All'), ...more);
  }
  async radar() {
    const chart = await attempt(() => api('chart'));
    if (!chart || this.gone) return;
    this.chart = chart;
    const small = this.kind === 'tower';
    const sc = this.scope = new Scope(app.field, chart, { small, range: small ? 11 : 42, select: cs => this.select(cs),
      vector: this.kind === 'approach' ? (cs, hdg) => { this.select(cs); this.radarDraft().hdg = 'H' + String(hdg).padStart(3, '0'); this.update(); } : null,
      zoomed: nm => { if (this.rangeLabel) this.rangeLabel.textContent = Math.round(nm) + ' NM'; } });
    if (small) {
      this.el.display.append(h('div.inset', { 'aria-label': 'Radar repeater' }, sc.canvas, h('span.inset-title', 'Radar ', this.rangeLabel = h('span', '11 NM'))));
    } else {
      this.rangeLabel = h('span.range', '42 NM');
      const maps = h('div.maps', { hidden: true });
      const names = { J_NORTH: 'Sector, north flow', J_SOUTH: 'Sector, south flow', J_BDRYS: 'Boundaries', P_MVA: 'Minimum vectoring altitudes', P_WATER: 'Water', P_ARPT: 'Airports', 'V-ROUTE': 'Low airways', P_SUA: 'Special use airspace', J_IR: 'Military routes' };
      const toggle = async (m, on) => { const l = on ? await attempt(() => api('map', { id: m.id })) : null; sc.setMap(m.id, l); };
      const shown = chart.maps.filter(m => names[m.label]);
      const view = (key, text) => h('label', h('input', { type: 'checkbox', checked: sc.show[key], onchange: e => { sc.show[key] = e.target.checked; sc.dirty = true; } }), text);
      maps.append(h('fieldset', h('legend', 'Video maps'), shown.map(m => h('label', h('input', { type: 'checkbox', checked: m.label === 'J_BDRYS', onchange: e => toggle(m, e.target.checked) }), names[m.label]))),
        h('fieldset', h('legend', 'Show'), view('rings', 'Range rings'), view('finals', 'Final approach courses'), view('fixes', 'Fixes'), view('trails', 'Position history'),
          h('label', 'Prediction ', h('select', { onchange: e => { sc.show.lines = +e.target.value; sc.dirty = true; } }, [[0, 'off'], [1, '1 minute'], [2, '2 minutes'], [4, '4 minutes']].map(([v, t]) => h('option', { value: String(v), selected: v === 1 }, t))))));
      const button = h('button', { type: 'button', 'aria-expanded': 'false', onclick: () => { maps.hidden = !maps.hidden; button.setAttribute('aria-expanded', String(!maps.hidden)); } }, 'Maps');
      const step = by => { const r = [6, 10, 15, 20, 30, 42, 60, 80], now = sc.miles(); sc.setRange(by < 0 ? [...r].reverse().find(x => x < now - 1) || 6 : r.find(x => x > now + 1) || 80); sc.touched = true; };
      this.el.display.append(sc.canvas, this.tools(sc, () => step(-1), () => step(1), () => sc.reset(), this.rangeLabel, button), maps);
      const b = shown.find(m => m.label === 'J_BDRYS');
      if (b) toggle(b, true);
    }
    this.update();
  }

  // --- State -------------------------------------------------------------

  select(cs) {
    if (this.selected === cs) return;
    this.selected = cs;
    this.draft = null;
    if (this.scope) this.scope.vector = null;
    if (this.map) this.map.preview = null, this.map.picking = false;
    this.update();
  }
  update() {
    if (this.gone || !this.s) return;
    const s = this.s, now = new Date(s.now).getTime();
    this.nowMs = now;
    if (this.selected && !this.flight(this.selected) && !this.target(this.selected)) { this.selected = null; this.draft = null; }
    this.header(); this.fieldStatus(); this.desk(); this.rack(); this.panel(); this.captions(); this.suggestion();
    const interval = app.state.rate ? 1000 / app.state.rate : 0;
    if (this.map) {
      const wants = new Map(s.flights.filter(f => this.needs(f)).map(f => [f.cs, this.needs(f)]));
      this.map.update(s.surface, { closed: s.closed.map(c => c.name), runways: s.runways, selected: this.selected, wants }, Math.max(interval, 200));
    }
    if (this.scope) {
      const use = s.runways.flatMap(r => r.use);
      this.scope.update(s.targets, { selected: this.selected, use }, s.now);
      if (this.scope.vector && !this.draft) this.scope.vector = null;
    }
    for (const el of document.querySelectorAll('[data-since]')) el.textContent = span((now - +el.dataset.since) / 1000);
    const who = this.selected && (this.flight(this.selected)?.said || this.target(this.selected)?.said);
    this.prefix.textContent = who ? who + ',' : '';
    this.input.placeholder = this.mine ? (who ? 'say an instruction' : 'Say: callsign, then the instruction') : this.s.role === 'observer' ? 'Observers only listen' : 'You do not work this position';
    this.input.disabled = !this.mine;
  }
  /** What a flight waits for from this position. */
  needs(f) {
    if (!this.here.includes(f.owner)) return '';
    if (f.wants) return f.wants;
    if (f.dep && f.cleared && !f.confirmed) return 'readback';
    if (this.kind === 'tower' && f.awaits) return f.awaits;
    return '';
  }

  header() {
    const s = this.s, rate = app.state.rate, w = s.weather, alt = /\bA(\d\d)(\d\d)\b/.exec(w.metar || '');
    const left = s.length_s - s.elapsed_s;
    const tabs = s.positions.filter(p => p.kind !== 'center');
    const alerts = Object.fromEntries(tabs.map(p => [p.id, this.alerts(p)]));
    mount(this.el.bar, JSON.stringify([tabs.map(p => [p.mine, p.into, p.who, alerts[p.id]]), this.id, zulu(s.now, true), rate, w, s.flow, Math.floor(left / 60), app.state.trouble]), () => [
      h('nav.tabs', { 'aria-label': 'Positions' }, tabs.map((p, i) => h('a' + (p.id === this.id ? '.on' : '') + (p.mine ? '.mine' : ''), { href: '#/work/' + p.id, 'data-key': 'tab' + p.id, 'aria-current': p.id === this.id ? 'page' : undefined, title: `${p.name}${p.freq ? ' ' + p.freq : ''}: ${p.into ? 'combined with ' + this.name(p.into) : p.who} (Alt+${i + 1})` },
        h('b', { delivery: 'DEL', ground: 'GND', tower: 'TWR', approach: 'APP' }[p.kind]), alerts[p.id] ? h('span.count', { 'aria-label': alerts[p.id] + ' waiting' }, alerts[p.id]) : null, h('small', p.mine ? 'You' : p.who || '')))),
      h('div.clock', h('time', zulu(s.now, true)), h('small', 'UTC')),
      h('dl.wx', h('div', h('dt', 'Wind'), h('dd', w.fallback ? 'calm' : s.wind)), h('div', h('dt', 'Altimeter'), h('dd', alt ? alt[1] + '.' + alt[2] : '29.92')), h('div', h('dt', 'Visibility'), h('dd', w.visibility_sm ? w.visibility_sm + ' SM' : '10 SM')), h('div', h('dt', 'Ceiling'), h('dd', w.ceiling_ft ? w.ceiling_ft.toLocaleString('en-US') + ' ft' : 'none'))),
      h('div.speed', { role: 'group', 'aria-label': 'Speed of the simulation' }, RATES.map(([r, t, l]) => h('button' + (r === rate ? '.on' : ''), { type: 'button', 'data-key': 'rate' + r, 'aria-pressed': String(r === rate), 'aria-label': l, title: l, onclick: () => attempt(() => api('rate', { rate: r })) }, t))),
      h('div.left-time', h('small', left > 0 ? 'Shift ends in' : 'Shift is over by'), h('b', Math.floor(Math.abs(left) / 60) + ' min')),
      h('button', { type: 'button', 'data-key': 'menu', onclick: () => this.menu() }, 'Facility'),
      h('button', { type: 'button', 'data-key': 'end', onclick: () => this.end() }, 'End shift'),
    ]);
  }
  name(id) { return this.s.positions.find(p => p.id === id)?.name || id; }
  alerts(p) {
    if (!p.mine || p.into) return 0;
    const at = this.s.positions.filter(q => q.id === p.id || q.into === p.id).map(q => q.id);
    let n = this.s.flights.filter(f => at.includes(f.owner) && f.wants).length + this.s.calls.filter(c => at.includes(c.to) && c.state === 'ringing').length + this.s.handoffs.filter(x => at.includes(x.to) && x.state === 'offered').length;
    if (p.kind === 'approach') n += this.s.offered.length;
    return n;
  }
  fieldStatus() {
    const s = this.s, soon = r => s.flights.filter(f => f.phase === 'final' && r.use.includes(f.rwy) || f.phase === 'final' && r.id.split('/').includes(f.rwy)).sort((a, b) => a.seconds - b.seconds)[0];
    if (this.kind === 'delivery' || this.kind === 'approach') { mount(this.el.status, this.pos.who + this.mine + s.weather.metar, () => [this.who(), h('p.metar', s.weather.metar || '')]); return; }
    const rows = s.runways.map(r => [r, soon(r)]);
    mount(this.el.status, JSON.stringify([rows.map(([r, f]) => [r, f && [f.cs, f.miles, f.landing]]), this.pos.who, s.closed]), () => [this.who(), rows.map(([r, f]) => h('div.rwy' + (r.closed ? '.closed' : r.occupied.length ? '.busy' : ''),
      h('b', r.id), h('span', r.closed ? 'closed: ' + r.closed : r.occupied.length ? r.occupied.join(', ') + ' on the runway' : 'clear'),
      f ? h('small', `${f.cs} ${f.miles.toFixed(1)} NM out${f.landing ? ', cleared to land' : ''}`) : h('small', 'nobody on final'))),
      s.closed.map(c => h('div.rwy.closed', h('b', c.name), h('span', 'closed'), h('small', c.why)))]);
  }
  who() { const p = this.pos; return h('div.pos' + (this.mine ? '.mine' : ''), h('b', p.name), h('span', p.freq || ''), h('small', p.mine ? (p.into ? 'combined, worked by you' : 'worked by you') : 'worked by ' + (p.who === 'Computer' ? 'the computer; you are listening' : p.who))); }

  // --- Coordination ------------------------------------------------------

  desk() {
    const s = this.s, at = this.here, mine = this.mine;
    const calls = s.calls.filter(c => (at.includes(c.to) || at.includes(c.from)) && c.state !== 'ended' && c.state !== 'missed');
    const hos = s.handoffs.filter(x => x.state === 'offered' && at.includes(x.to));
    const offered = this.kind === 'approach' ? s.offered : [];
    const rel = s.reliefs.filter(r => at.includes(r.position));
    const mis = s.findings.filter(f => f.mine && at.includes(f.position) && this.nowMs - new Date(f.at) < 45000).slice(-2);
    const cap = !mine && this.pos.open && !this.pos.into && s.role !== 'observer' && !rel.length;
    mount(this.el.desk, JSON.stringify([calls, hos, offered, rel, mis, mine, cap, app.state.trouble, !app.state.rate]), () => [
      app.state.rate ? null : h('div.card', h('p', 'The clock is stopped.'), h('button.main', { type: 'button', 'data-key': 'run', onclick: () => attempt(() => api('rate', { rate: 1 })) }, 'Run')),
      app.state.trouble ? h('p.card.bad', app.state.trouble) : null,
      cap ? h('div.card', h('p', 'You may take over this position.'), h('button.main', { type: 'button', 'data-key': 'takeover', onclick: () => this.takeOver() }, 'Take the briefing')) : null,
      rel.map(r => h('div.card', h('p', `${this.name(r.position)}: a relief briefing is under way.`), h('button.main', { type: 'button', onclick: () => this.brief(r.id) }, 'Go on with it'))),
      mis.map(f => h('p.card.' + (f.severity === 'major' ? 'bad' : 'warn'), h('b', capital(f.severity) + ': '), f.text)),
      hos.map(x => h('div.card', h('p', h('b', x.callsign), ` is handed to you by ${this.name(x.from)}.`), mine ? h('div.row', h('button.main', { type: 'button', 'data-key': 'ho' + x.id, onclick: () => this.act({ kind: 'accept', callsign: x.callsign }) }, 'Accept'), h('button', { type: 'button', onclick: () => this.act({ kind: 'reject', callsign: x.callsign, text: 'unable' }) }, 'Refuse')) : null)),
      offered.map(cs => h('div.card', h('p', h('b', cs), ' is handed to you by the center.'), mine ? h('button.main', { type: 'button', 'data-key': 'of' + cs, onclick: () => this.act({ kind: 'accept', callsign: cs }) }, 'Accept') : null)),
      calls.map(c => this.call(c, at.includes(c.to), mine)),
    ]);
  }
  call(c, incoming, mine) {
    const other = this.name(incoming ? c.from : c.to), act = (kind, x = {}) => this.act({ kind, id: c.id, ...x });
    return h('div.card.phone', h('p', h('b', incoming ? other + ' calls' : 'Calling ' + other), ` about ${words(c.topic)}${c.subject ? ' of ' + c.subject : ''}${c.state === 'hold' ? ' (on hold)' : ''}`), c.transcript?.length ? h('ul', c.transcript.map(l => h('li', l.text || ''))) : null,
      !mine ? null : c.state === 'ringing' ? (incoming ? h('button.main', { type: 'button', 'data-key': 'call' + c.id, onclick: () => act('answer') }, 'Answer') : h('small', 'ringing'))
        : c.state === 'hold' ? h('button', { type: 'button', onclick: () => act('unhold') }, 'Take off hold')
          : h('div.row', h('button.main', { type: 'button', onclick: () => act('hang_up', { outcome: 'approved', text: 'approved' }) }, 'Approve'), h('button', { type: 'button', onclick: () => act('hang_up', { outcome: 'denied', text: 'unable' }) }, 'Unable'), h('button', { type: 'button', onclick: () => act('hang_up', { outcome: 'noted', text: 'roger' }) }, 'Roger'), h('button', { type: 'button', onclick: () => act('hold') }, 'Hold')));
  }
  async takeOver() {
    if (await this.act({ kind: 'relief', from: this.id, to: '' })) { const r = this.s.reliefs.find(r => r.position === this.id); if (r) this.brief(r.id); }
  }
  brief(id) {
    return dialog('Relief briefing', close => {
      const box = h('div'), draw = () => {
        const r = this.s?.reliefs.find(r => r.id === id);
        if (!r) { app.listeners.delete(draw); return; }
        const open = r.items.filter(i => !i.ack).length;
        mount(box, JSON.stringify(r.items), () => [h('p', 'Go through every point with the controller you relieve. The position is yours when you say so at the end.'),
          h('ul.brief', r.items.map((it, i) => h('li', h('label', h('input', { type: 'checkbox', 'data-key': 'item' + i, checked: it.ack, disabled: it.ack, onchange: () => this.act({ kind: 'ack', id, item: i }) }), h('b', it.topic), h('span', it.text))))),
          h('div.row.end', h('button.main', { type: 'button', 'data-key': 'have', disabled: open > 0, onclick: async () => { if (await this.act({ kind: 'finish_relief', id })) { app.listeners.delete(draw); close(true); } } }, open ? open + ' points to go' : 'I have the position'))]);
      };
      app.listeners.add(draw); draw();
      return box;
    });
  }

  // --- Strips ------------------------------------------------------------

  rack() {
    const bays = this.bays(), key = f => [f.cs, f.rwy, f.sq, f.alt, f.stand, f.wants, f.wants_at, f.landing, f.phase, f.ground, f.miles && Math.round(f.miles * 2), f.taxi, f.grants, f.awaits, f.holds, f.confirmed, f.cleared, f.pending, f.lost, f.readback === 'incorrect', f.assigned_ft, f.assigned_heading, f.expect, f.offered, f.handoff, f.mine, f.exit];
    mount(this.kind === 'delivery' ? this.el.display : this.el.rack, JSON.stringify([bays.map(b => [b.name, b.list.map(key)]), this.selected]), () => bays.map(b => h('section.bay', h('h2', b.name, h('span', b.list.length || '')), b.list.length ? h('div.strips', b.list.map(f => f.lat === undefined ? this.strip(f) : this.radarStrip(f))) : h('p.none', b.none))));
    this.el.rack.hidden = this.kind === 'delivery';
  }
  bays() {
    const fs = this.s.flights, here = f => this.here.includes(f.owner), by = (list, k) => list.sort((a, b) => k(a) < k(b) ? -1 : k(a) > k(b) ? 1 : a.cs < b.cs ? -1 : 1);
    const wait = f => f.wants_at || 'z', ramp = f => ['at_stand', 'pushing', 'pushed'].includes(ground(f));
    if (this.kind === 'delivery') return [
      { name: 'Asking for clearance', none: 'Nobody waits for a clearance.', list: by(fs.filter(f => here(f) && f.dep && !f.cleared && f.wants), wait) },
      { name: 'Cleared, to confirm', none: 'No readback to confirm.', list: by(fs.filter(f => here(f) && f.dep && f.cleared), f => f.told_at) },
      { name: 'Filed', none: 'No more flights are filed.', list: by(fs.filter(f => here(f) && f.dep && !f.cleared && !f.wants), f => f.ready || '') },
      { name: 'With ground', none: 'None yet.', list: by(fs.filter(f => !here(f) && f.dep && ['at_stand', 'pushing', 'pushed'].includes(ground(f))), f => f.cs) },
    ];
    if (this.kind === 'ground') return [
      { name: 'At the gates', none: 'Nobody is ready to push.', list: by(fs.filter(f => here(f) && f.dep && ground(f) === 'at_stand'), wait) },
      { name: 'Outbound', none: 'Nobody taxies out.', list: by(fs.filter(f => here(f) && f.dep && ground(f) !== 'at_stand'), wait) },
      { name: 'Inbound', none: 'Nobody taxies in.', list: by(fs.filter(f => here(f) && !f.dep), wait) },
      { name: 'With tower', none: 'None.', list: by(fs.filter(f => !here(f) && ground(f) && f.phase === 'surface' && this.kindOf(f.owner) === 'tower'), f => f.cs) },
    ];
    if (this.kind === 'tower') return [
      { name: 'Arrivals', none: 'Nobody is on final.', list: fs.filter(f => f.phase === 'final' && here(f)).sort((a, b) => a.seconds - b.seconds) },
      { name: 'Runway', none: 'Nobody is on or by a runway.', list: by(fs.filter(f => here(f) && ground(f) && !ramp(f)), wait) },
      { name: 'Airborne', none: 'Nobody has just departed.', list: by(fs.filter(f => here(f) && f.phase === 'departing' && !ground(f)), f => f.off || '') },
      { name: 'Taxiing out', none: 'Nobody comes from ground.', list: by(fs.filter(f => !here(f) && f.dep && f.phase === 'surface' && ['taxiing', 'holding_short'].includes(ground(f))), f => f.cs) },
      ...(this.here.length > 1 ? [{ name: 'Gates and ramp', none: 'Nobody.', list: by(fs.filter(f => here(f) && ramp(f)), wait) }] : []),
    ];
    const ts = this.s.targets.filter(t => !t.vfr && (t.ours || t.mine)), f = t => ({ ...t });
    return [
      { name: 'Arrivals', none: 'No arrivals.', list: ts.filter(t => !t.departure).sort((a, b) => this.dist(a) - this.dist(b)).map(f) },
      { name: 'Departures', none: 'No departures.', list: ts.filter(t => t.departure).sort((a, b) => a.alt - b.alt).map(f) },
    ];
  }
  kindOf(id) { return this.s.positions.find(p => p.id === id)?.kind; }
  dist(t) { return this.chart ? Math.hypot((t.lat - this.chart.lat) * 60, (t.lon - this.chart.lon) * 60 * Math.cos(t.lat * Math.PI / 180)) : 0; }
  strip(f) {
    const need = this.needs(f), wrong = f.readback === 'incorrect';
    const where = { at_stand: f.stand || 'at the gate', pushing: 'pushing back', pushed: 'ready to taxi', taxiing: f.taxi?.length ? 'taxi ' + f.taxi.join(' ') : 'taxiing', holding_short: 'short of ' + (f.holds || f.rwy), lined_up: 'on runway ' + f.rwy, takeoff_roll: 'rolling', landing_roll: 'landing', clear_of_runway: 'clear of the runway', stopped: 'stopped' }[f.ground]
      || (f.phase === 'final' ? f.miles.toFixed(1) + ' NM' : words(f.phase));
    const tag = f.lost ? ['bad', 'no radio'] : wrong ? ['bad', 'wrong readback'] : need ? ['warn', { readback: 'confirm readback' }[need] || 'wants ' + need] : f.pending ? ['', 'to ' + this.name(f.pending)] : f.landing && f.phase === 'final' ? ['good', 'cleared to land'] : f.grants?.length ? ['good', f.grants.join(', ')] : null;
    return h('button.strip.' + (f.dep ? 'dep' : 'arr') + (f.cs === this.selected ? '.on' : ''), { type: 'button', 'data-key': 's' + f.cs, 'data-cs': f.cs, 'aria-pressed': String(f.cs === this.selected), onclick: () => this.select(f.cs) },
      h('span.id', h('b', f.cs), h('small', f.type + (f.cwt ? '/' + f.cwt : ''))),
      h('span.cell', h('b', f.dep ? f.sq || '----' : f.from?.replace(/^K/, '')), h('small', f.dep ? [f.alt, f.cruise].filter(Boolean).map(a => String(a / 100).padStart(3, '0')).join(' / ') : 'from')),
      h('span.cell', h('b', f.dep ? f.to?.replace(/^K/, '') : f.stand || ''), h('small', f.dep ? f.sid || f.exit : f.stand ? 'stand' : '')),
      h('span.cell.rw', h('b', f.rwy || '–'), h('small', 'rwy')),
      h('span.state', h('span', where), tag ? h('em' + (tag[0] ? '.' + tag[0] : ''), tag[1], need && f.wants_at ? [' ', h('time', { 'data-since': new Date(f.wants_at).getTime() }, '')] : null) : null));
  }
  radarStrip(t) {
    const tag = t.offered ? ['warn', 'handoff to you'] : t.handoff ? ['', 'offered to ' + t.handoff] : t.cleared ? ['good', 'cleared approach'] : null;
    return h('button.strip.' + (t.departure ? 'dep' : 'arr') + (t.cs === this.selected ? '.on' : ''), { type: 'button', 'data-key': 's' + t.cs, 'data-cs': t.cs, 'aria-pressed': String(t.cs === this.selected), onclick: () => this.select(t.cs) },
      h('span.id', h('b', t.cs), h('small', t.type + (t.cwt ? '/' + t.cwt : ''))),
      h('span.cell', h('b', t.assigned_ft ? String(t.assigned_ft / 100).padStart(3, '0') : '–'), h('small', 'altitude')),
      h('span.cell', h('b', t.assigned_heading ? String(t.assigned_heading).padStart(3, '0') + '°' : t.direct || '–'), h('small', t.assigned_heading ? 'heading' : 'direct')),
      h('span.cell.rw', h('b', t.assigned_kt || '–'), h('small', 'kt')),
      h('span.state', h('span', t.departure ? `to ${(t.to || '').replace(/^K/, '')} over ${t.exit || 'its route'}` : `from ${(t.from || '').replace(/^K/, '')}${t.expect ? ', ' + t.expect : ''}`), tag ? h('em' + (tag[0] ? '.' + tag[0] : ''), tag[1]) : null));
  }

  // --- Radio -------------------------------------------------------------

  captions() {
    const at = this.here, said = this.s.radio.filter(r => at.includes(r.ch)), list = said.slice(-40);
    const el = this.el.captions, low = el.scrollHeight - el.scrollTop - el.clientHeight < 40;
    if (mount(el, JSON.stringify(list.map(r => [r.waiting ? 0 : r.at, r.text, r.now, r.blocked, r.waiting])), () => list.length ? list.map(r => h('li' + (r.pilot ? '.pilot' : '.ctl') + (r.now ? '.now' : r.waiting ? '.waits' : ''), h('time', zulu(r.at, true)), h('b', r.who), h('span', r.blocked ? '(two stations transmitted at once; nothing could be understood)' : capital(r.text)), r.now ? h('i', 'on the air') : r.waiting ? h('i', 'waits for a gap') : null)) : h('li.none', `Nothing has been said on ${this.pos.freq || 'this frequency'} yet.`)) && low) el.scrollTop = el.scrollHeight;
  }
  async say() {
    let text = this.input.value.trim();
    if (!text) return;
    const f = this.selected && (this.flight(this.selected) || this.target(this.selected));
    if (f) {
      const t = text.toLowerCase();
      if (!t.startsWith(f.said.toLowerCase()) && !t.startsWith(f.cs.toLowerCase())) text = f.said + ', ' + text;
    }
    const r = await this.act({ kind: 'say', text });
    if (r) this.input.value = '';
  }
  /** Does something as the controller. Returns whether it was done. */
  async act(a) {
    const r = await attempt(() => api('act', a));
    if (!r) return false;
    if (!r.ok) { note('Not understood: ' + r.reason + '. Nothing was transmitted.', 'bad'); return false; }
    this.hintAt = 0;
    return true;
  }
  async tell(cs, ...orders) {
    if (await this.act({ kind: 'instruct', callsign: cs, orders })) { this.draft = null; if (this.map) { this.map.preview = null; this.map.picking = false; } if (this.scope) this.scope.vector = null; this.update(); }
  }

  // --- Suggestions -------------------------------------------------------

  async suggestion() {
    const on = this.mine && this.s.kind !== 'check' && localStorage.getItem('hints') !== 'off';
    this.el.hint.hidden = !this.mine || this.s.kind === 'check';
    if (on && !this.asking && (!this.hintAt || this.nowMs - this.hintAt >= 1000 * Math.max(1, app.state.rate))) {
      this.asking = true; this.hintAt = this.nowMs;
      try { this.hint = await api('suggest'); } catch { this.hint = null; }
      this.asking = false;
      if (this.gone || !this.s) return;
    }
    const x = on ? this.hint : null;
    if (x && !x.action) x.busy = this.s.radio.some(r => (r.now || r.waiting) && this.here.includes(r.ch));
    mount(this.el.hint, JSON.stringify([on, x?.text, x?.busy]), () => [
      h('label', h('input', { type: 'checkbox', 'data-key': 'hints', checked: on, onchange: e => { localStorage.setItem('hints', e.target.checked ? 'on' : 'off'); this.hintAt = 0; this.update(); } }), 'Suggestions'),
      on ? x?.action ? [h('p', x.text), h('button.main', { type: 'button', 'data-key': 'do', title: 'Ctrl+Enter', onclick: () => this.follow() }, 'Do this')] : h('p.none', x?.busy ? 'The frequency is in use.' : 'Nothing needs doing right now.') : null]);
  }
  async follow() {
    const x = this.hint?.action;
    if (!x) return;
    this.hint = null;
    if (x.callsign && this.selected !== x.callsign) this.select(x.callsign);
    await this.act(x);
    this.draft = null;
    this.update();
  }

  // --- Instructions ------------------------------------------------------

  panel() {
    const f = this.selected && this.flight(this.selected), t = this.selected && this.target(this.selected);
    if (this.kind === 'approach') return this.radarPanel(t);
    if (!f) { mount(this.el.panel, 'none' + this.mine, () => h('p.none', 'Select a flight strip or an aircraft on the map to give it an instruction.')); return; }
    const mine = this.mine && this.here.includes(f.owner);
    mount(this.el.panel, JSON.stringify([f.cs, f.ground, f.phase, f.owner, f.rwy, f.cleared, f.confirmed, f.landing, f.grants, f.awaits, f.holds, f.told, f.readback, f.pending, mine, this.draft, t?.alt && Math.round(t.alt / 200)]), () => [
      h('header', h('h2', f.said), h('small', [f.cs, f.type, f.dep ? `to ${f.to}` : `from ${f.from}`].join(' · ')), h('button.quiet', { type: 'button', 'aria-label': 'Deselect', onclick: () => this.select(null) }, '×')),
      this.kind === 'delivery' ? this.plan(f) : null,
      f.told ? h('p.told', h('small', 'Last instruction'), f.told, h('em' + (f.readback === 'incorrect' || f.readback === 'lost' ? '.bad' : ''), { correct: 'read back', pending: 'no readback yet', incorrect: 'read back wrong', none: 'refused', refused: 'refused', lost: 'not received' }[f.readback] || '')) : null,
      mine ? (this.draft ? this.form(f) : h('div.acts', this.choices(f).map(([text, go, main]) => h('button' + (main ? '.main' : ''), { type: 'button', 'data-key': 'a' + text, onclick: go }, text)))) : h('p.none', f.owner ? `${this.name(f.works || f.owner)} works this flight.` : 'Nobody works this flight.'),
    ]);
  }
  plan(f) {
    return h('dl.plan', [['Route', [f.route?.startsWith(f.sid) ? '' : f.sid, f.route].filter(Boolean).join(' ') || 'direct'], ['Cruise', f.cruise ? 'FL' + f.cruise / 100 : ''], ['Initial altitude', f.alt ? f.alt.toLocaleString('en-US') + ' ft' : ''], ['Squawk', f.sq], ['Stand', f.stand], ['Runway', f.rwy]].map(([k, v]) => v ? h('div', h('dt', k), h('dd', v)) : null));
  }
  contact(kind) {
    const p = this.s.positions.find(p => p.kind === kind);
    return { kind: 'contact', position: kind === 'approach' ? 'departure' : kind, frequency: p.freq };
  }
  /** The instructions that make sense now, the likely one first. */
  choices(f) {
    const g = ground(f), c = [], tell = (...o) => () => this.tell(f.cs, ...o), start = d => () => { this.draft = d; this.begin(f); };
    const add = (text, go, main) => c.push([text, go, main]);
    const kinds = this.here.map(id => this.kindOf(id));
    if (kinds.includes('delivery') && f.dep && g === 'at_stand') {
      if (!f.cleared) add('Clear to destination…', start({ form: 'clearance' }), true);
      else if (!f.confirmed) { add('Readback correct', tell({ kind: 'readback_correct' }), true); if (!kinds.includes('ground')) add('Readback correct, contact ground', tell({ kind: 'readback_correct' }, this.contact('ground'))); add('Repeat the clearance…', start({ form: 'clearance' })); }
      else if (!kinds.includes('ground')) add('Contact ground', tell(this.contact('ground')), true);
    }
    if (kinds.includes('ground')) {
      if (g === 'at_stand' && f.dep) add('Pushback approved', tell({ kind: 'push' }), f.wants === 'push');
      if (f.dep ? ['pushed', 'pushing', 'taxiing', 'stopped', 'holding_short'].includes(g) : ['clear_of_runway', 'taxiing', 'stopped', 'holding_short'].includes(g)) add(f.dep ? 'Taxi to the runway…' : 'Taxi to parking…', start({ form: 'taxi', via: [] }), g !== 'taxiing' && g !== 'holding_short');
      if (g === 'holding_short') add('Cross runway…', start({ form: 'cross' }), f.awaits === 'crossing');
      if (f.dep && g !== 'at_stand' && !kinds.includes('tower')) add('Contact tower', tell(this.contact('tower')), g === 'holding_short');
    }
    if (kinds.includes('tower')) {
      if (f.phase === 'final') {
        if (!f.landing) add('Cleared to land', tell({ kind: 'land', runway: f.rwy, wind: this.s.wind, sequence: this.order(f) }), true);
        add('Continue', tell({ kind: 'continue_approach', runway: f.rwy })); add('Go around', tell({ kind: 'go_around' }));
      }
      if (f.dep && ['holding_short', 'lined_up', 'taxiing'].includes(g)) {
        const at = f.ground === 'holding_short' && f.holds && this.full(f) === false ? f.taxi?.at(-1) : undefined;
        if (f.grants?.some(x => x.startsWith('takeoff'))) add('Cancel takeoff clearance', tell({ kind: 'cancel_takeoff' }), true);
        else { add('Cleared for takeoff', tell({ kind: 'takeoff', runway: f.rwy, wind: this.s.wind, at }), f.awaits !== 'crossing'); if (g !== 'lined_up') add('Line up and wait', tell({ kind: 'line_up_and_wait', runway: f.rwy, traffic: this.traffic(f), at })); }
      }
      if (g === 'holding_short') add('Cross runway…', start({ form: 'cross' }), f.awaits === 'crossing');
      if (g === 'landing_roll') add('Exit at…', start({ form: 'exit' }));
      if (!kinds.includes('ground') && !f.dep && g) add('Contact ground', tell(this.contact('ground')), g === 'clear_of_runway');
      if (f.phase === 'departing' && !g) add('Contact departure', tell(this.contact('approach')), true);
    }
    if (g && g !== 'at_stand' && !['takeoff_roll', 'landing_roll'].includes(g)) { add('Hold position', tell({ kind: 'hold_position' })); add('Continue taxi', tell({ kind: 'continue_taxi' })); }
    add('Stand by', tell({ kind: 'stand_by' })); add('Say again', tell({ kind: 'say_again' }));
    const others = this.s.positions.filter(p => !this.here.includes(p.id) && !p.into && ['ground', 'tower', 'delivery'].includes(p.kind));
    if (f.pending) add('Take back the handoff', () => this.act({ kind: 'recall', callsign: f.cs }));
    else if (g && !['at_stand', 'takeoff_roll', 'landing_roll', 'lined_up'].includes(g)) for (const p of others) if (p.kind !== 'delivery') add('Hand off to ' + p.kind, () => this.act({ kind: 'handoff', callsign: f.cs, to: p.id }));
    return c;
  }
  full(f) { // whether it departs from the runway's end
    const m = this.s.surface.find(m => m.cs === f.cs), r = app.field.runways.find(r => r.ends.some(e => e.id === f.rwy));
    return m?.path?.length ? m.path.at(-1) === r.ends.find(e => e.id === f.rwy).node : true;
  }
  order(f) { const n = this.s.flights.filter(o => o.phase === 'final' && o.rwy === f.rwy && o.seconds < f.seconds).length; return n ? n + 1 : 0; }
  traffic(f) { const o = this.s.flights.filter(o => o.phase === 'final' && o.rwy === f.rwy).sort((a, b) => a.seconds - b.seconds)[0]; return o ? `a ${o.type} on a ${Math.round(o.miles)} mile final` : undefined; }

  begin(f) {
    const d = this.draft;
    if (d.form === 'clearance') Object.assign(d, { dest: f.to_name || this.city(f), sid: f.sid || '', alt: f.alt, sq: f.sq });
    if (d.form === 'taxi') { d.to = f.dep ? f.rwy : f.stand_id; d.hold = ''; this.map.picking = true; this.route(f, []); }
    if (d.form === 'cross') d.rwy = (f.holds || '').split(' ')[0];
    if (d.form === 'exit') d.at = '';
    this.preview(f); this.update();
  }
  city(f) { return (f.to || '').replace(/^K/, ''); }
  orders(f) {
    const d = this.draft, end = pair => { const r = this.s.runways.find(r => r.id === pair); return r?.use[0] || pair.split('/')[0]; };
    if (d.form === 'clearance') return [{ kind: 'clear_ifr', dest: d.dest, procedure: d.sid, altitude: +d.alt || 0, frequency: this.contact('approach').frequency, squawk: d.sq }];
    if (d.form === 'taxi') {
      const o = { kind: f.dep ? 'taxi' : 'taxi_park', via: d.via };
      if (f.dep) o.runway = d.to;
      if (d.hold) o.hold_short = [end(d.hold)];
      return [o];
    }
    if (d.form === 'cross') return d.rwy ? [{ kind: 'cross', runway: end(d.rwy) }] : [];
    if (d.form === 'exit') return d.at ? [{ kind: 'exit', at: d.at }] : [];
    return [];
  }
  /** Shows the words of the instruction that is being put together. */
  async preview(f) {
    const d = this.draft, o = this.orders(f);
    d.text = ''; d.error = '';
    if (!o.length) return;
    try { const t = (await api('words', { callsign: f.cs, orders: o })).text; if (this.draft === d) d.text = t; } catch (e) { d.error = e.message; }
    if (this.draft === d) this.update();
  }
  async route(f, via) {
    const d = this.draft;
    try {
      const r = await api('route', { callsign: f.cs, to: d.to, via });
      if (this.draft !== d) return;
      d.via = r.via; d.crosses = r.crosses; d.bad = ''; d.opposing = r.opposing || [];
      if (r.crosses?.length && !d.set) d.hold = r.crosses[0];
      if (!r.crosses?.includes(d.hold)) d.hold = '';
      this.map.preview = r.nodes; this.map.dirty = true;
    } catch (e) { if (this.draft !== d) return; d.bad = e.message; d.via = via; this.map.preview = null; }
    this.preview(f); this.update();
  }
  addTaxiway(name) {
    const f = this.flight(this.selected), d = this.draft;
    if (d?.form !== 'taxi') return;
    d.picked = d.picked || [];
    d.picked = d.picked.at(-1) === name ? d.picked.slice(0, -1) : [...d.picked, name];
    this.route(f, d.picked);
  }
  form(f) {
    const d = this.draft, set = (k, v) => { d[k] = v; if (k === 'hold') d.set = true; this.preview(f); this.update(); };
    const field = (label, k, more = {}) => h('label', label, h('input', { type: 'text', 'data-key': 'f' + k, value: d[k] ?? '', oninput: e => { d[k] = e.target.value; clearTimeout(this.typing); this.typing = setTimeout(() => this.draft === d && this.preview(f), 250); }, ...more }));
    let body;
    if (d.form === 'clearance') body = h('div.fields', field('Cleared to', 'dest'), field('Departure procedure', 'sid'), field('Initial altitude, ft', 'alt', { inputmode: 'numeric' }), field('Squawk', 'sq', { inputmode: 'numeric' }));
    if (d.form === 'taxi') body = [
      h('div.fields', f.dep ? h('label', 'Runway', h('select', { 'data-key': 'fto', onchange: e => { d.to = e.target.value; this.route(f, d.picked || []); } }, app.field.runways.flatMap(r => r.ends.map(e => e.id)).map(id => h('option', { value: id, selected: id === d.to }, id)))) : h('p', 'To stand ' + (f.stand || '')),
        h('label', 'Hold short of', h('select', { 'data-key': 'fhold', onchange: e => set('hold', e.target.value) }, h('option', { value: '' }, 'nothing'), (d.crosses || []).map(r => h('option', { value: r, selected: r === d.hold }, 'runway ' + r))))),
      h('div.via', h('small', d.picked?.length ? 'Your route' : 'Shortest route'), (d.via || []).map(v => h('b', v)), d.picked?.length ? h('button.quiet', { type: 'button', 'data-key': 'shortest', onclick: () => { d.picked = []; this.route(f, []); } }, 'Use the shortest') : null),
      h('p.tip', 'Click taxiways on the map, in order, to choose another route.'),
      d.bad ? h('p.bad', d.bad) : null, d.opposing?.length ? h('p.bad', 'Head-on with ' + d.opposing.join(', ')) : null];
    if (d.form === 'cross') body = h('div.fields', h('label', 'Runway', h('select', { 'data-key': 'frwy', onchange: e => set('rwy', e.target.value) }, this.s.runways.map(r => h('option', { value: r.id, selected: r.id === d.rwy }, r.id)))));
    if (d.form === 'exit') body = h('div.fields', h('label', 'Taxiway', h('select', { 'data-key': 'fat', onchange: e => set('at', e.target.value) }, h('option', { value: '' }, 'choose'), app.field.taxiways.map(t => h('option', { value: t, selected: t === d.at }, t)))));
    return h('form.draft', { onsubmit: e => { e.preventDefault(); const o = this.orders(f); if (o.length) this.tell(f.cs, ...o); } }, body, h('p.words', d.error ? h('span.bad', d.error) : d.text || '…'),
      h('div.row.end', h('button', { type: 'button', 'data-key': 'cancel', onclick: () => this.drop() }, 'Cancel'), h('button.main', { type: 'submit', 'data-key': 'send', disabled: !d.text }, 'Transmit')));
  }
  drop() { this.draft = null; if (this.map) { this.map.preview = null; this.map.picking = false; this.map.dirty = true; } if (this.scope) { this.scope.vector = null; this.scope.dirty = true; } this.update(); }

  // --- The radar controller's instructions -------------------------------

  radarDraft() { return this.draft ||= { form: 'radar', hdg: '', alt: '', spd: '', app: '', dct: '' }; }
  commands() { const d = this.draft; return d ? [d.app?.startsWith('E') ? d.app : '', d.hdg, d.dct && 'D' + d.dct, d.alt, d.spd, d.app && !d.app.startsWith('E') ? d.app : ''].filter(Boolean).join(' ') : ''; }
  radarPanel(t) {
    if (!t) { mount(this.el.panel, 'none', () => h('p.none', 'Select a target or a strip to give it an instruction. Pull at one of your targets to give it a heading.')); return; }
    const mine = this.mine && t.ours, d = this.draft || {};
    const level = Math.round(t.alt / 100) * 100;
    mount(this.el.panel, JSON.stringify([t.cs, mine, t.offered, t.handoff, t.mine, d, t.assigned_ft, t.assigned_heading, t.assigned_kt, t.expect, t.cleared, Math.round(level / 500), !!this.chart, t.tower, this.s.runways.map(r => r.use)]), () => {
      const put = (k, v) => () => { const x = this.radarDraft(); x[k] = x[k] === v ? '' : v; delete x.typed; if (k === 'hdg' && x.hdg) { x.dct = ''; } if (k === 'dct' && x.dct) x.hdg = ''; if (this.scope) this.scope.vector = x.hdg && +x.hdg.slice(1) ? { cs: t.cs, hdg: +x.hdg.slice(1) } : null; this.scope.dirty = true; this.speak(t); };
      const chip = (k, v, text) => h('button.chip' + (d[k] === v ? '.on' : ''), { type: 'button', 'data-key': k + v, 'aria-pressed': String(d[k] === v), onclick: put(k, v) }, text);
      const send = c => () => this.tell(t.cs, { kind: 'radar', text: c });
      const hdg = +(d.hdg || '').slice(1) || t.assigned_heading || Math.round(t.hdg / 5) * 5 || 360;
      const turn = by => () => { let n = ((hdg + by - 1 + 360) % 360) + 1; const x = this.radarDraft(); x.hdg = 'H' + String(n).padStart(3, '0'); x.dct = ''; delete x.typed; this.scope.vector = { cs: t.cs, hdg: n }; this.scope.dirty = true; this.speak(t); };
      const use = this.s.runways.flatMap(r => r.use), apps = (this.chart?.approaches || []).filter(a => a.straight).sort((a, b) => use.includes(b.runway) - use.includes(a.runway));
      const verb = a => a > level ? 'C' : 'D';
      const alts = t.departure ? [5000, 7000, 9000, 11000, 13000] : [2000, 3000, 4000, 5000, 6000, 7000, 8000];
      return [
        h('header', h('h2', t.said), h('small', `${t.type} · ${level.toLocaleString('en-US')} ft · ${t.kt} kt · heading ${String(t.hdg || 360).padStart(3, '0')}`), h('button.quiet', { type: 'button', 'aria-label': 'Deselect', onclick: () => this.select(null) }, '×')),
        t.offered && this.mine ? h('button.main', { type: 'button', onclick: () => this.act({ kind: 'accept', callsign: t.cs }) }, 'Accept the handoff') : null,
        !mine ? h('p.none', t.offered ? 'It will call once you have accepted it.' : t.tower ? 'The tower works this aircraft.' : t.mine ? 'It is on its way to your frequency.' : 'Another sector works this aircraft.') : h('form.draft.radar-form', { onsubmit: e => { e.preventDefault(); const c = this.commands(); if (c) this.tell(t.cs, { kind: 'radar', text: c }); } },
          h('div.field', h('span', 'Heading'), h('div.chips', [-30, -10].map(n => h('button.chip', { type: 'button', 'data-key': 't' + n, onclick: turn(n), 'aria-label': `${-n} degrees left` }, '−' + -n)), h('input.hdg', { type: 'text', inputmode: 'numeric', maxlength: 3, 'data-key': 'hdg', 'aria-label': 'Heading', placeholder: String(hdg).padStart(3, '0'), value: d.typed ?? (d.hdg || '').slice(1), oninput: e => { const v = e.target.value; this.radarDraft().typed = v; if (/^\d{3}$/.test(v) && +v >= 1 && +v <= 360) { const x = this.radarDraft(); x.hdg = 'H' + v; x.dct = ''; this.scope.vector = { cs: t.cs, hdg: +v }; this.scope.dirty = true; this.speak(t); } } }), [10, 30].map(n => h('button.chip', { type: 'button', 'data-key': 't' + n, onclick: turn(n), 'aria-label': `${n} degrees right` }, '+' + n)))),
          h('div.field', h('span', 'Altitude'), h('div.chips', alts.map(a => chip('alt', verb(a) + a / 100, a / 1000 + ',000')))),
          h('div.field', h('span', 'Speed'), h('div.chips', [170, 190, 210, 250].map(v => chip('spd', 'S' + v, v)), chip('spd', 'S', 'normal'))),
          t.departure ? h('div.field', h('span', 'Direct'), h('div.chips', t.exit ? chip('dct', t.exit, t.exit) : null)) : [
            h('div.field', h('span', 'Direct'), h('div.chips', apps.filter(a => a.gate).slice(0, 4).map(a => chip('dct', a.gate, a.gate)))),
            h('div.field', h('span', 'Approach'), h('div.chips', h('select', { 'data-key': 'appsel', 'aria-label': 'Approach', onchange: e => { this.app = e.target.value; const x = this.radarDraft(); x.app = ''; this.speak(t); } }, apps.map(a => h('option', { value: a.id, selected: a.id === this.pick(apps, t) }, a.name))), chip('app', 'E' + this.pick(apps, t), 'Expect'), chip('app', 'C' + this.pick(apps, t), 'Cleared'), chip('app', 'CSI' + this.pick(apps, t), 'Straight in')))],
          h('p.words', d.error ? h('span.bad', d.error) : d.text || 'Choose what to say. Several items go out in one transmission.'),
          h('div.row.end', t.departure ? h('button', { type: 'button', onclick: () => this.act({ kind: 'handoff', callsign: t.cs, to: 'CENTER' }), disabled: !!t.handoff }, t.handoff ? 'Offered to center' : 'Hand off to center') : h('button', { type: 'button', onclick: send('TO') }, 'Contact tower'), t.departure && !t.mine ? h('button', { type: 'button', onclick: send('FC') }, 'Contact center') : null,
            this.draft ? h('button', { type: 'button', 'data-key': 'cancel', onclick: () => this.drop() }, 'Clear') : null, h('button.main', { type: 'submit', 'data-key': 'send', disabled: !d.text }, 'Transmit'))),
      ];
    });
  }
  pick(apps, t) { return apps.some(a => a.id === this.app) ? this.app : apps.find(a => a.name === t.expect)?.id || apps[0]?.id; }
  async speak(t) {
    const d = this.draft, c = this.commands();
    d.text = ''; d.error = '';
    if (c) try { d.text = (await api('words', { callsign: t.cs, orders: [{ kind: 'radar', text: c }] })).text; } catch (e) { d.error = e.message; }
    if (this.draft === d) this.update();
  }

  // --- The facility ------------------------------------------------------

  menu() {
    const s = this.s, others = s.positions.filter(p => p.kind !== 'center');
    return dialog('Facility', close => {
      const act = async (a, text) => { if (await this.act(a)) { note(text, 'good'); close(); } };
      const rows = others.map(p => h('tr', h('th', p.name), h('td', p.freq), h('td', p.into ? 'combined with ' + this.name(p.into) : p.mine ? 'you' : p.who), h('td.row',
        p.mine && !p.into ? h('button', { type: 'button', onclick: () => act({ kind: 'reconfigure', changes: [{ position: p.id, staff: 'computer' }] }, p.name + ' is worked by the computer.') }, 'Give to the computer') : null,
        p.into ? h('button', { type: 'button', onclick: () => act({ kind: 'reconfigure', changes: [{ position: p.id, staff: 'computer' }] }, p.name + ' is open.') }, 'Split off') : null,
        !p.into && p.id !== this.id && p.kind !== 'approach' && this.kind !== 'approach' && (p.mine || p.who === 'Computer') && this.pos.mine && !this.pos.into ? h('button', { type: 'button', onclick: () => act({ kind: 'reconfigure', changes: [{ position: p.id, into: this.id }] }, `${p.name} is combined with ${this.pos.name}.`) }, 'Combine with ' + this.kind) : null)));
      const to = h('select', others.filter(p => !p.mine).map(p => h('option', { value: p.id }, p.name)));
      const topic = h('select', [['information', 'Information'], ['release', 'Release of a departure'], ['point_out', 'Point out'], ['runway', 'Crossing or change of runways'], ['spacing', 'Spacing between arrivals'], ['staffing', 'Staffing'], ['deviation', 'Possible deviation']].map(([v, t]) => h('option', { value: v }, t)));
      const text = h('input', { type: 'text', maxlength: 200, placeholder: 'What you say' });
      const names = [...s.runways.map(r => r.id), ...app.field.taxiways], place = h('select', names.map(n => h('option', { value: n }, (n.includes('/') ? 'Runway ' : 'Taxiway ') + n))), why = h('input', { type: 'text', maxlength: 100, placeholder: 'Reason' });
      return [h('h3', 'Positions'), h('table', h('tbody', rows)),
        h('h3', 'Telephone'), this.mine && to.options.length ? h('form.fields', { onsubmit: e => { e.preventDefault(); act({ kind: 'ring', from: this.id, to: to.value, topic: topic.value, callsign: this.selected || '', text: text.value || topic.selectedOptions[0].textContent }, 'It is ringing.'); } }, h('label', 'Call', to), h('label', 'About', topic), h('label', 'Text', text), h('button.main', { type: 'submit' }, 'Ring')) : h('p.none', 'You can call from a position that you work, if somebody else works another.'),
        h('h3', 'Closures'), this.mine ? h('form.fields', { onsubmit: e => { e.preventDefault(); act({ kind: 'close', to: place.value, text: why.value }, place.selectedOptions[0].textContent + ' is closed.'); } }, h('label', 'Place', place), h('label', 'Reason', why), h('button', { type: 'submit' }, 'Close it')) : null,
        [...s.closed, ...s.runways.filter(r => r.closed).map(r => ({ name: r.id, why: r.closed }))].map(c => h('p.row', `${c.name}: ${c.why}`, this.mine ? h('button', { type: 'button', onclick: () => act({ kind: 'reopen', to: c.name }, c.name + ' is open again.') }, 'Reopen') : null)),
        h('h3', 'Keys'), h('p', 'Alt+1 to Alt+4 change the position, / goes to the radio, Ctrl+Enter does what is suggested, Escape goes back a step. On a map the arrows move it, + and − zoom, 0 shows all of it.')];
    });
  }
  async end() {
    const early = this.s.length_s - this.s.elapsed_s > 60;
    if (!await confirmed('End the shift?', early ? 'The planned time is not up. Your positions go to the computer and the shift is assessed as far as it went.' : 'Your positions go to the next controller and the shift is assessed.', 'End the shift')) return;
    note('The shift is being assessed…');
    const r = await attempt(() => api('end'));
    if (r) note('The shift has been assessed.', 'good');
    if (r) location.hash = '#/office/sessions/' + r.id;
  }
  key(e) {
    if (document.querySelector('dialog[open]')) return;
    const typing = e.target.matches?.('input,select,textarea');
    if (e.altKey && /^[1-4]$/.test(e.key)) { const p = this.s?.positions.filter(p => p.kind !== 'center')[e.key - 1]; if (p) { e.preventDefault(); location.hash = '#/work/' + p.id; } }
    else if (e.ctrlKey && e.key === 'Enter') { e.preventDefault(); this.follow(); }
    else if (e.key === '/' && !typing) { e.preventDefault(); this.input.focus(); }
    else if (e.key === 'Escape') { if (this.draft) this.drop(); else if (this.selected) this.select(null); else if (typing) e.target.blur(); }
  }
}
