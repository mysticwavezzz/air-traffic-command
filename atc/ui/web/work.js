// The displays that a controller works with. One Desk shows one position: a
// thin bar, the radar or the airport over all of the rest, and small windows
// for what is wanted now and then. Instructions are spoken; what is on the
// screen is for looking, and for what is done by hand at a real position.

import { api, app, attempt, capital, confirmed, dialog, h, mount, note, span, words, zulu } from './core.js';
import { forget, keep, prefs } from './prefs.js';
import { Radio } from './radio.js';
import { soundSettings } from './settings.js';
import { Surface } from './surface.js';
import { SCOPE, Scope } from './scope.js';
import { Win, popup } from './windows.js';

const ground = f => f.ground || '';
const bare = id => (id || '').replace(/^K(?=...$)/, '');
const RATES = [[0, '❚❚', 'Pause'], [1, '1×', 'Real time'], [2, '2×', 'Twice as fast'], [4, '4×', 'Four times as fast'], [8, '8×', 'Eight times as fast']];
const MAPS = { J_NORTH: 'Sector, north flow', J_SOUTH: 'Sector, south flow', J_BDRYS: 'Boundaries', P_MVA: 'Minimum vectoring altitudes', P_WATER: 'Water', P_ARPT: 'Airports', 'V-ROUTE': 'Low airways', P_SUA: 'Special use airspace', J_IR: 'Military routes' };
const SHORT = { delivery: 'DEL', ground: 'GND', tower: 'TWR', approach: 'APP', center: 'CTR' };

// Where the windows are until they are moved: x and y are parts of the room.
const WINDOWS = {
  delivery: { captions: { open: false, x: 0, y: 1 }, weather: { open: false, x: 1, y: 1 } },
  ground: { captions: { open: false, x: 0, y: 1 }, weather: { open: false, x: 0, y: .12 }, field: { open: true, x: 0, y: 0 } },
  tower: { captions: { open: false, x: 0, y: 1 }, weather: { open: false, x: 0, y: .2 }, field: { open: true, x: 0, y: 0 }, radar: { open: true, x: 1, y: 1 } },
  approach: { captions: { open: false, x: 0, y: 1 }, weather: { open: false, x: 1, y: .4 }, status: { open: true, x: 0, y: .02 }, list: { open: false, x: 1, y: .8 }, plan: { open: false, x: .5, y: 1 } },
  center: { captions: { open: false, x: 0, y: 1 }, weather: { open: false, x: 1, y: .4 }, status: { open: true, x: 0, y: .02 }, list: { open: false, x: 1, y: .8 }, plan: { open: false, x: 1, y: 1 } },
};
const TITLES = { captions: 'Transcript', weather: 'Weather', field: 'Runways', radar: 'Radar', status: 'Status', list: 'Aircraft', plan: 'Flight plan', strips: 'Strips' };

export class Desk {
  /** only names one window, to be shown by itself on another monitor. */
  constructor(root, id, only) {
    this.id = id; this.only = only;
    this.enroute = !!app.field.airspace?.enroute;
    this.kind = this.enroute ? 'approach' : app.field.positions.find(p => p.id === id).kind; // both are radar positions
    this.look = this.enroute ? 'center' : this.kind;
    this.p = prefs(id, { win: {}, strips: true, ...(this.kind === 'approach' ? SCOPE[this.look] : {}) });
    for (const [k, v] of Object.entries(WINDOWS[this.look])) this.p.win[k] ||= { ...v };
    this.common = prefs('all', { transcript: false, bigger: 0 });
    if (this.common.transcript) this.p.win.captions.open = true;
    this.selected = null;
    this.line = 0; // the telephone call the key is on; 0 for the radio
    this.gone = false;
    this.radio = new Radio(() => this.talking());
    this.build(root);
    this.keys = e => this.key(e);
    this.ups = e => { if (e.code === 'Space' && this.held === 'key') { e.preventDefault(); this.release(); } };
    this.drop = () => this.release();
    document.addEventListener('keydown', this.keys);
    document.addEventListener('keyup', this.ups);
    window.addEventListener('blur', this.drop);
    this.listener = () => this.update();
    app.listeners.add(this.listener);
    this.update();
    if (this.kind === 'approach' || this.kind === 'tower') this.radar();
  }
  close() {
    this.gone = true;
    app.listeners.delete(this.listener);
    document.removeEventListener('keydown', this.keys);
    document.removeEventListener('keyup', this.ups);
    window.removeEventListener('blur', this.drop);
    this.radio.close();
    this.map?.close(); this.scope?.close();
    for (const w of Object.values(this.wins)) w.close();
  }
  save() { keep(this.id); }
  get s() { return app.state.shift; }
  get pos() { return this.s.positions.find(p => p.id === this.id); }
  get mine() { return this.pos.mine && this.s.role !== 'observer'; }
  /** The positions whose traffic is worked here: this one and those that
   *  are combined into it. */
  get here() { const top = this.pos.into || this.id; return this.s.positions.filter(p => p.id === top || p.into === top).map(p => p.id); }
  flight(cs) { return this.s.flights.find(f => f.cs === cs); }
  target(cs) { return this.s.targets.find(t => t.cs === cs); }
  /** Whether a target is worked here, not only seen. */
  own(t) { return !!(t.mine || t.ours) && (!t.sector || this.here.includes(t.sector)); }

  // --- The parts of the screen -------------------------------------------

  build(root) {
    const E = this.el = {
      bar: h('header.bar'), rack: h('div.rack', { 'aria-label': 'Flight strips' }), desk: h('div.desk-alerts', { role: 'status' }),
      captions: h('ol.captions', { role: 'log', 'aria-label': 'What is said on the radio' }), display: h('section.display'),
      weather: h('div.weather'), field: h('div.field-status'), status: h('div.ssa'), list: h('div.flights'), plan: h('div.plan'), tools: h('div.dcb'),
    };
    E.tabs = h('nav.tabs', { 'aria-label': 'Positions' }); E.where = h('div.where'); E.clock = h('time.clock'); E.sim = h('div.sim');
    E.key = h('button.ptt', { type: 'button', 'data-key': 'ptt', 'aria-pressed': 'false', title: 'Hold this or the space bar to talk',
      onpointerdown: e => { if (e.button === 0) { e.currentTarget.setPointerCapture(e.pointerId); this.press('pointer'); } },
      onpointerup: () => this.release(), onpointercancel: () => this.release() }, 'Talk');
    E.line = h('b.line');
    E.heard = h('span.heard', { role: 'status' });
    E.bar.append(E.tabs, E.where, E.clock, h('div.talk', E.key, E.line, E.heard), E.sim);
    this.wins = {};
    for (const [id, state] of Object.entries(this.p.win)) if (WINDOWS[this.look][id]) this.wins[id] = new Win(id, TITLES[id], id === 'radar' ? h('div.inset') : E[id], state, {
      bare: ['field', 'status'].includes(id), changed: () => { this.save(); this.simple(); if (state.open) this.update(); },
      pop: ['captions', 'radar', 'list'].includes(id) ? () => this.pop(id) : null });
    E.dock = h('aside.dock', { 'aria-label': 'Flight strips' }, E.rack);
    const main = h('main', E.display);
    if (this.kind === 'ground' || this.kind === 'tower') main.append(E.dock);
    if (this.kind === 'delivery') E.display.append(E.rack);
    E.display.append(E.desk, ...Object.values(this.wins).map(w => w.el));
    root.replaceChildren(h('div.desk.' + this.look + (this.only ? '.only.only-' + this.only : ''), E.bar, this.kind === 'approach' ? E.tools : null, main));
    if (this.only) { this.wins[this.only] && (this.wins[this.only].el.hidden = false); E.dock.hidden = this.only !== 'strips'; }
    if (this.kind === 'ground' || this.kind === 'tower') {
      this.map = new Surface(app.field, { select: cs => this.select(cs), pad: { left: 60, right: this.kind === 'tower' ? 320 : 40, top: 40, bottom: 40 }, tags: this.p.tags !== false });
      const m = this.map;
      const tags = h('button', { type: 'button', 'aria-pressed': String(this.p.tags !== false), onclick: e => { m.o.tags = this.p.tags = !m.o.tags; e.target.setAttribute('aria-pressed', String(m.o.tags)); m.dirty = true; this.save(); } }, 'Labels');
      this.dockButton = h('button', { type: 'button', 'data-key': 'strips', 'aria-pressed': String(this.p.strips), onclick: () => this.showStrips(!this.p.strips) }, 'Strips');
      E.display.append(m.canvas, h('div.tools', h('button', { type: 'button', onclick: () => m.zoom(1.3), 'aria-label': 'Zoom in' }, '+'), h('button', { type: 'button', onclick: () => m.zoom(1 / 1.3), 'aria-label': 'Zoom out' }, '−'),
        h('button', { type: 'button', onclick: () => m.reset() }, 'All'), tags, this.dockButton));
      if (!this.only) this.showStrips(this.p.strips);
    }
  }
  showStrips(on) {
    this.p.strips = on; this.el.dock.hidden = !on;
    this.dockButton.setAttribute('aria-pressed', String(on));
    this.save();
  }
  /** Opens a window in one of the browser's, for another monitor. */
  pop(id) {
    if (window.open(`#/window/${this.id}/${id}`, 'atc-' + this.id + id, 'popup,width=760,height=620')) this.wins[id]?.show(false);
    else note('The browser did not open the window. Allow pop-ups for this page.', 'bad');
  }

  async radar() {
    const chart = await attempt(() => api('chart'));
    if (!chart || this.gone) return;
    this.chart = chart;
    const small = this.kind === 'tower', p = small ? this.p.repeater = { ...structuredClone(SCOPE.tower), ...this.p.repeater } : this.p;
    const sc = this.scope = new Scope(app.field, chart, this.look, p, { select: (cs, clicked) => this.pick(cs, clicked), menu: (cs, x, y) => this.menuFor(cs, x, y), changed: () => { this.save(); this.simple(); this.controls(); } });
    if (small) this.wins.radar.body.append(sc.canvas);
    else {
      this.el.display.prepend(sc.canvas);
      this.videoMaps = this.enroute ? chart.maps : chart.maps.filter(m => MAPS[m.label]);
      for (const m of this.videoMaps) if (p.maps[m.id] ?? (this.enroute ? m.on : m.label === 'J_BDRYS')) this.videoMap(m, true);
      sc.resized = () => this.controls();
      this.controls();
    }
    this.update();
  }
  async videoMap(m, on) {
    this.p.maps[m.id] = on;
    const l = on ? await attempt(() => api('map', { id: m.id })) : null;
    if (!this.gone) this.scope.setMap(m.id, l);
  }

  /** The keys along the top of a radar display. Each shows its setting; a
   *  click takes the next one, a click with the right button the one before,
   *  and the wheel or the arrows go either way. */
  controls() {
    const sc = this.scope, p = this.p;
    if (!sc || this.kind !== 'approach') return;
    const turn = (key, title, list, get, set, show = String) => {
      const go = by => { const now = get(); let i = by > 0 ? list.findIndex(v => v > now + 1e-6) : list.findLastIndex(v => v < now - 1e-6); if (i < 0) i = by > 0 ? list.length - 1 : 0; set(list[i]); sc.dirty = true; this.save(); this.controls(); };
      return h('button', { type: 'button', 'data-key': 'dcb' + key, title: title + '. Click for more, right-click for less.', onclick: () => go(1), oncontextmenu: e => { e.preventDefault(); go(-1); }, onwheel: e => { e.preventDefault(); go(e.deltaY < 0 ? 1 : -1); },
        onkeydown: e => { const d = { ArrowUp: 1, ArrowRight: 1, ArrowDown: -1, ArrowLeft: -1 }[e.key]; if (d) { e.preventDefault(); go(d); } } }, h('small', key), h('b', show(get())));
    };
    const flip = (key, title, on, f) => h('button' + (on ? '.on' : ''), { type: 'button', 'data-key': 'dcb' + key, title, 'aria-pressed': String(!!on), onclick: () => { f(); sc.dirty = true; this.save(); this.controls(); } }, h('b', key));
    const more = (key, title, build) => h('button', { type: 'button', 'data-key': 'dcb' + key, title, 'aria-haspopup': 'true', onclick: e => { const r = e.currentTarget.getBoundingClientRect(); popup(r.left, r.bottom + 2, title, build()); } }, h('b', key));
    const tick = (text, on, f) => h('label', h('input', { type: 'checkbox', checked: on, onchange: e => { f(e.target.checked); sc.dirty = true; this.save(); } }), text);
    const slider = (text, k) => h('label.slide', text, h('input', { type: 'range', min: 1, max: 10, value: p.bright[k], oninput: e => { p.bright[k] = +e.target.value; sc.dirty = true; this.save(); } }));
    const dirs = ['N', 'NE', 'E', 'SE', 'S', 'SW', 'W', 'NW'], win = id => flip(id === 'list' ? 'LIST' : 'PLAN', id === 'list' ? 'The aircraft you work' : 'The flight plan of the selected aircraft', this.wins[id].state.open, () => this.wins[id].show());
    mount(this.el.tools, JSON.stringify([Math.round(sc.miles()), p.rings, p.history, p.ptl, p.leader, p.dir, p.size, p.low, p.high, p.share, p.fixes, p.finals, p.sectors, !!sc.ruling, this.wins.list.state.open, this.wins.plan.state.open, sc.touched]), () => [
      turn('RANGE', 'Range in miles', [6, 10, 15, 20, 30, 42, 60, 80, 110, 150, 200, 260], () => Math.round(sc.miles()), v => { sc.touched = true; sc.setRange(v); }),
      h('button', { type: 'button', 'data-key': 'dcbCENTER', title: 'Center the display', onclick: () => { const r = sc.miles(); sc.reset(); sc.setRange(r); } }, h('b', 'CENTER')),
      more('MAPS', 'Video maps', () => (this.videoMaps || []).map(m => tick(MAPS[m.label] || m.label, sc.maps.has(m.id), on => this.videoMap(m, on))).concat(
        [null, tick('Fixes', p.fixes, on => p.fixes = on), this.enroute ? tick('Sector outlines', p.sectors, on => p.sectors = on) : tick('Final approach courses', p.finals, on => p.finals = on)])),
      turn('RINGS', 'Miles between range rings', [0, 2, 5, 10, 20, 50], () => p.rings, v => p.rings = v, v => v || 'OFF'),
      turn(this.enroute ? 'VECTOR' : 'PTL', 'Minutes that the line ahead of a target shows', [0, 1, 2, 4, 8], () => p.ptl, v => p.ptl = v, v => v || 'OFF'),
      turn('HISTORY', 'Earlier radar returns', [0, 3, 5, 7, 10], () => p.history, v => p.history = v, v => v || 'OFF'),
      turn('LDR DIR', 'Side on which data blocks begin', [0, 1, 2, 3, 4, 5, 6, 7], () => p.dir, v => { p.dir = v; sc.spots.clear(); sc.tags.clear(); }, v => dirs[v]),
      turn('LDR LEN', 'Length of the leader lines', [0, 1, 2, 3, 4], () => p.leader, v => p.leader = v),
      turn('CHAR', 'Size of the characters', [11, 12, 13, 14, 16, 18, 20, 24], () => p.size, v => p.size = v),
      more('BRITE', 'Brightness', () => [slider('Maps', 'map'), slider('Your data blocks', 'blocks'), slider('Others', 'others'), slider('Range rings', 'rings'), slider('History', 'history')]),
      turn('LOW', 'Hide other aircraft below, in hundreds of feet', [0, 10, 30, 60, 100, 180, 230, 290], () => p.low, v => p.low = v, v => String(v).padStart(3, '0')),
      turn('HIGH', 'Hide other aircraft above, in hundreds of feet', [50, 100, 130, 180, 230, 290, 350, 600], () => p.high, v => p.high = v, v => v === 600 ? 'ALL' : String(v).padStart(3, '0')),
      flip('RULER', 'Measure bearing, distance and time (M)', !!sc.ruling, () => { if (!sc.ruling && sc.rulers.length) sc.rulers = []; else sc.rule(); }),
      win('list'), win('plan'),
    ]);
  }

  // --- State -------------------------------------------------------------

  select(cs) {
    if (this.selected === cs) return;
    this.selected = cs;
    this.update();
  }
  /** A click on a radar target. One that is offered here is taken with it, as
   *  at a real scope. */
  pick(cs, clicked) {
    const t = cs && this.target(cs);
    if (clicked && t && this.mine) {
      if (this.toMe(cs) || t.offered && (!t.sector || this.here.includes(t.sector))) this.act({ kind: 'accept', callsign: cs });
    }
    this.select(cs);
  }
  toMe(cs) { return this.s.handoffs.some(x => x.callsign === cs && x.state === 'offered' && this.here.includes(x.to)); }
  update() {
    if (this.gone || !this.s) return;
    const s = this.s, now = new Date(s.now).getTime();
    this.nowMs = now;
    if (this.selected && !this.flight(this.selected) && !this.target(this.selected)) this.selected = null;
    this.header(); this.desk(); this.rack(); this.captions(); this.simple(); this.talking();
    const interval = app.state.rate ? 1000 / app.state.rate : 0;
    if (this.map) {
      const wants = new Map(s.flights.filter(f => this.needs(f)).map(f => [f.cs, this.needs(f)]));
      const own = new Set(s.flights.filter(f => this.here.includes(f.owner)).map(f => f.cs));
      this.map.update(s.surface, { closed: s.closed.map(c => c.name), runways: s.runways, selected: this.selected, wants, own }, Math.max(interval, 200));
    }
    if (this.scope) {
      const use = s.runways.flatMap(r => r.use), out = new Map(s.handoffs.filter(x => x.state !== 'offered' || !this.here.includes(x.to)).map(x => [x.callsign, x.to]));
      const ts = s.targets.map(t => ({ ...t, offered: t.offered && (!t.sector || this.here.includes(t.sector)), toMe: this.toMe(t.cs), handing: (t.handoff || out.get(t.cs) || '').replace(/^[A-Z]{3}_/, '') }));
      const small = this.kind === 'tower';
      this.scope.update(ts, { selected: this.selected, use, storms: s.storms, here: this.here, own: t => small ? !!t.tower : this.own(t) }, s.now, interval);
    }
    for (const el of document.querySelectorAll('[data-since]')) el.textContent = span((now - +el.dataset.since) / 1000);
    if (this.mine && !this.only && app.state.voice?.listens) this.radio.open().catch(() => {});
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
    const s = this.s, rate = app.state.rate, p = this.pos, tabs = s.positions.filter(p => p.kind !== 'center' || this.enroute);
    const alerts = Object.fromEntries(tabs.map(p => [p.id, this.alerts(p)])), left = Math.round((s.length_s - s.elapsed_s) / 60);
    mount(this.el.tabs, JSON.stringify([tabs.map(p => [p.mine, p.into, p.who, alerts[p.id]]), this.id]), () => tabs.map((p, i) => h('a' + (p.id === this.id ? '.on' : '') + (p.mine ? '.mine' : ''), { href: '#/work/' + p.id, 'data-key': 'tab' + p.id, 'aria-current': p.id === this.id ? 'page' : undefined, title: `${p.name}${p.freq ? ' ' + p.freq : ''}: ${p.into ? 'combined with ' + this.name(p.into) : p.who} (Alt+${i + 1})` },
      p.kind === 'center' ? p.id.replace(/^[A-Z]+_/, '') : SHORT[p.kind], alerts[p.id] ? h('span.count', { 'aria-label': alerts[p.id] + ' waiting' }, alerts[p.id]) : null)));
    mount(this.el.where, JSON.stringify([p.name, p.freq, p.who, p.into]), () => [h('b', p.name), h('span.freq', p.freq || ''), p.mine ? null : h('small', p.who === 'Computer' ? 'worked by the computer' : 'worked by ' + p.who)]);
    const t = zulu(s.now, true) + 'Z';
    if (this.el.clock.textContent !== t) this.el.clock.textContent = t;
    mount(this.el.sim, JSON.stringify([rate, left, Object.values(this.wins).map(w => w.state.open)]), () => [
      h('div.speed', { role: 'group', 'aria-label': 'Speed of the simulation' }, RATES.map(([r, t, l]) => h('button' + (r === rate ? '.on' : ''), { type: 'button', 'data-key': 'rate' + r, 'aria-pressed': String(r === rate), 'aria-label': l, title: l, onclick: () => attempt(() => api('rate', { rate: r })) }, t))),
      h('button', { type: 'button', 'data-key': 'windows', 'aria-haspopup': 'true', onclick: e => this.windows(e) }, 'View'),
      h('button', { type: 'button', 'data-key': 'menu', onclick: () => this.menu() }, 'Facility'),
      h('button', { type: 'button', 'data-key': 'settings', onclick: () => this.settings() }, 'Settings'),
      h('button', { type: 'button', 'data-key': 'end', title: left > 0 ? `The shift ends in ${left} minutes` : 'The planned time is over', onclick: () => this.end() }, 'End shift'),
    ]);
  }
  windows(e) {
    const r = e.currentTarget.getBoundingClientRect();
    popup(r.left, r.bottom + 2, 'Windows', [...Object.values(this.wins).map(w => [(w.state.open ? '✓ ' : '\u2003') + TITLES[w.id], () => w.show()]),
      this.dockButton ? [(this.p.strips ? '✓ ' : '\u2003') + 'Strips', () => this.showStrips(!this.p.strips)] : null,
      null, ...['captions', ...(this.kind === 'approach' ? [] : ['strips']), ...(this.wins.radar ? ['radar'] : [])].map(id => [TITLES[id] + ' in its own window', () => this.pop(id)])].filter((x, i, a) => x || a[i - 1]));
  }
  name(id) { return this.s.positions.find(p => p.id === id)?.name || id; }
  offers(at) { return this.s.offered.filter(cs => { const t = this.target(cs); return !t?.sector || at.includes(t.sector); }); }
  alerts(p) {
    if (!p.mine || p.into) return 0;
    const at = this.s.positions.filter(q => q.id === p.id || q.into === p.id).map(q => q.id);
    let n = this.s.flights.filter(f => at.includes(f.owner) && f.wants).length + this.s.calls.filter(c => at.includes(c.to) && c.state === 'ringing').length + this.s.handoffs.filter(x => at.includes(x.to) && x.state === 'offered').length;
    if (p.kind === 'approach' || this.enroute) n += this.offers(at).length;
    return n;
  }

  /** The windows that only show something. */
  simple() {
    if (!this.s || this.gone) return;
    const s = this.s, w = s.weather, E = this.el, alt = /\bA(\d\d)(\d\d)\b/.exec(w.metar || ''), qnh = alt ? alt[1] + '.' + alt[2] : '29.92', on = id => this.wins[id]?.state.open || this.only === id;
    const wind = w.fallback ? 'calm' : s.wind;
    if (on('weather')) mount(E.weather, JSON.stringify([w, s.wind]), () => [h('p.metar', w.fallback ? 'No report for this time. Calm and clear weather is made up.' : w.metar),
      h('dl', [['Wind', wind], ['Altimeter', qnh], ['Visibility', (w.visibility_sm || 10) + ' SM'], ['Ceiling', w.ceiling_ft ? w.ceiling_ft.toLocaleString('en-US') + ' ft' : 'none']].map(([k, v]) => h('div', h('dt', k), h('dd', v))))]);
    if (on('field')) {
      const soon = r => s.flights.filter(f => f.phase === 'final' && (r.use.includes(f.rwy) || r.id.split('/').includes(f.rwy))).sort((a, b) => a.seconds - b.seconds)[0], rows = s.runways.map(r => [r, soon(r)]);
      mount(E.field, JSON.stringify([rows.map(([r, f]) => [r, f && [f.cs, f.miles, f.landing]]), s.closed, wind, qnh]), () => [h('p', h('b', wind), ' ', qnh),
        rows.map(([r, f]) => h('p.rwy' + (r.closed ? '.closed' : r.occupied.length ? '.busy' : ''), h('b', r.id), h('span', r.closed ? '✕ closed: ' + r.closed : r.occupied.length ? '■ ' + r.occupied.join(', ') : '□ clear'), f ? h('small', `${f.cs} ${f.miles.toFixed(1)}${f.landing ? ' cleared' : ''}`) : null)),
        s.closed.map(c => h('p.rwy.closed', h('b', c.name), h('span', '✕ closed: ' + c.why)))]);
    }
    if (on('status')) {
      const p = this.p, use = [...new Set(s.runways.flatMap(r => r.use))].join(' ');
      mount(E.status, JSON.stringify([zulu(s.now, true), qnh, wind, use, p.low, p.high, s.storms.length, this.scope && Math.round(this.scope.miles())]), () => (this.enroute ? [zulu(s.now, true).replaceAll(':', ' '), 'KRIC ' + qnh, p.low || p.high < 600 ? `LIM ${p.low}-${p.high}` : null]
        : [zulu(s.now, true).replaceAll(':', '').replace(/(....)/, '$1/') + ' ' + qnh, 'RIC ' + wind, use ? 'RWY ' + use : null, `FLT ${String(p.low).padStart(3, '0')} ${p.high === 600 ? 'ALL' : p.high}`, s.storms.length ? 'WX PRECIPITATION' : null]).filter(Boolean).map(t => h('p', t)));
    }
    if (on('list')) {
      const ts = s.targets.filter(t => !t.vfr && this.own(t)).sort((a, b) => a.cs < b.cs ? -1 : 1);
      mount(E.list, JSON.stringify([ts.map(t => [t.cs, t.assigned_ft, t.assigned_heading, t.direct, t.assigned_kt, t.cleared]), this.selected]), () => ts.length ? h('table', h('thead', h('tr', ['Flight', 'Type', 'To', 'Alt', 'Hdg', 'Kt'].map(t => h('th', t)))), h('tbody', ts.map(t => h('tr' + (t.cs === this.selected ? '.on' : ''),
        h('td', h('button.quiet', { type: 'button', 'data-key': 's' + t.cs, onclick: () => this.select(t.cs) }, (t.departure ? '↗ ' : '↘ ') + t.cs)), h('td', t.type), h('td', bare(t.to)), h('td', t.assigned_ft ? String(t.assigned_ft / 100).padStart(3, '0') : ''), h('td', t.cleared ? 'APP' : t.assigned_heading ? String(t.assigned_heading).padStart(3, '0') : t.direct || ''), h('td', t.assigned_kt || ''))))) : h('p.none', 'You work nobody at the moment.'));
    }
    if (on('plan')) {
      const t = this.selected && this.target(this.selected);
      mount(E.plan, JSON.stringify(t && [t.cs, t.squawk, t.assigned_ft, t.expect, t.direct, t.cleared, this.scope?.paths.has(t.cs), t.handoff]), () => !t ? h('p.none', 'Select an aircraft.') : [h('p', h('b', t.cs), ` ${t.type}${t.cwt ? '/' + t.cwt : ''}  ${t.squawk || ''}`), h('p', `${bare(t.from)} → ${bare(t.to)}${t.exit ? ' over ' + t.exit : ''}`),
        h('p', `${t.cruise_ft ? 'Cruise ' + t.cruise_ft / 100 : ''}${t.assigned_ft ? '  assigned ' + t.assigned_ft / 100 : ''}${t.expect ? '  ' + t.expect : ''}`), h('p.said-as', `“${t.said}”`)]);
    }
  }

  /** What is done by hand to an aircraft on the radar, and is not said to it. */
  menuFor(cs, x, y) {
    const t = this.target(cs), sc = this.scope;
    if (!t || this.kind !== 'approach') return;
    const others = this.s.positions.filter(p => p.freq && !this.here.includes(p.id) && !p.into && (p.kind === 'approach' || p.kind === 'center')), may = this.mine && this.own(t), wait = this.s.handoffs.find(h => h.callsign === cs && h.state === 'offered');
    popup(x, y, cs, [
      this.toMe(cs) || t.offered ? ['Accept the handoff', () => this.act({ kind: 'accept', callsign: cs })] : null,
      this.toMe(cs) ? ['Refuse the handoff', () => this.act({ kind: 'reject', callsign: cs, text: 'unable' })] : null,
      may && !wait && !t.handoff ? [this.enroute ? 'Hand off to the next sector' : 'Hand off to the center', () => this.act({ kind: 'handoff', callsign: cs, to: 'CENTER' })] : null,
      may && wait && this.here.includes(wait.from) ? ['Take the handoff back', () => this.act({ kind: 'recall', callsign: cs })] : null,
      ...(may ? others.map(p => ['Point out to ' + p.name, () => this.act({ kind: 'ring', from: this.id, to: p.id, topic: 'point_out', callsign: cs, text: 'Point out' })]) : []), null,
      [sc.paths.has(cs) ? 'Hide the route' : 'Show the route', async () => { if (sc.paths.delete(cs)) { sc.dirty = true; return; } const r = await attempt(() => api('path', { id: cs })); if (r) { sc.paths.set(cs, r); sc.dirty = true; } }],
      ['Flight plan', () => { this.select(cs); this.wins.plan.show(true); this.controls(); }],
      sc.tags.has(cs) ? ['Put the data block back', () => { sc.tags.delete(cs); sc.dirty = true; }] : null,
    ].filter((v, i, a) => v || i && a[i - 1]));
  }

  // --- Coordination ------------------------------------------------------

  desk() {
    const s = this.s, at = this.here, mine = this.mine;
    const calls = s.calls.filter(c => (at.includes(c.to) || at.includes(c.from)) && c.state !== 'ended' && c.state !== 'missed');
    const hos = s.handoffs.filter(x => x.state === 'offered' && at.includes(x.to)), offered = this.kind === 'approach' ? this.offers(at) : [];
    const rel = s.reliefs.filter(r => at.includes(r.position) || r.on === s.player || r.into === this.id);
    const learns = s.kind === 'practice' || !!s.mentor; // at work one hears of small things afterwards
    const mis = s.findings.filter(f => f.mine && (learns || f.severity === 'major') && at.includes(f.position) && this.nowMs - new Date(f.at) < 45000).slice(-2);
    const cap = !mine && this.pos.open && !this.pos.into && s.role !== 'observer' && !rel.length, voice = app.state.voice || {};
    const ap = s.positions.find(p => p.kind === 'approach');
    if (this.line && !calls.some(c => c.id === this.line)) this.line = 0;
    if (mine && !this.only) for (const c of calls) {
      if (c.state !== 'talking' && !(c.state === 'ringing' && at.includes(c.to))) continue;
      const other = at.includes(c.from) ? c.to : c.from, p = s.positions.find(p => p.id === other), l = c.transcript?.at(-1);
      if (c.state === 'talking' && l?.text && !at.includes(l.who) && l.who !== s.player) this.radio.phone(c.id, l, p?.staff || other);
    }
    // Aircraft that others hand over: a click on one takes it, here or on the radar.
    const chips = [...hos.map(x => ['ho', x.callsign, this.name(x.from)]), ...offered.map(cs => ['of', cs, this.enroute ? 'another sector' : 'the center'])];
    mount(this.el.desk, JSON.stringify([calls, hos, offered, rel, mis, mine, cap, app.state.trouble, !app.state.rate, voice, this.line, s.staffing, s.releases_stopped]), () => [
      app.state.rate ? null : h('div.card', h('p', 'The clock is stopped.'), h('button.main', { type: 'button', 'data-key': 'run', onclick: () => attempt(() => api('rate', { rate: 1 })) }, 'Run')),
      app.state.trouble ? h('p.card.bad', app.state.trouble) : null,
      cap ? h('div.card', h('p', 'You may take over this position.'), h('button.main', { type: 'button', 'data-key': 'takeover', onclick: () => this.takeOver() }, 'Take the briefing')) : null,
      rel.map(r => h('div.card', h('p', `${this.name(r.position)}: a relief briefing is under way.`), r.on === s.player ? h('button.main', { type: 'button', 'data-key': 'brief' + r.id, onclick: () => this.brief(r.id) }, 'Go on with it') : null)),
      s.staffing && s.role !== 'observer' && !this.only ? h('div.card', h('p', s.staffing.text), h('button', { type: 'button', 'data-key': 'staffing', onclick: () => this.act({ kind: 'reconfigure', changes: s.staffing.changes }) }, 'Do that')) : null,
      s.releases_stopped && !this.only && ap && (at.includes(ap.id) || at.some(id => s.positions.find(p => p.id === id)?.kind === 'tower')) ? h('div.card.warn', h('p', h('b', 'Releases stopped. '), at.includes(ap.id) ? 'The tower holds departures until you release them.' : `After a go-around, departures wait for ${ap.name}.`),
        mine && !at.includes(ap.id) && !calls.some(c => c.topic === 'release') ? h('button', { type: 'button', 'data-key': 'release', onclick: () => this.act({ kind: 'ring', from: at.find(id => s.positions.find(p => p.id === id)?.kind === 'tower'), to: ap.id, topic: 'release', text: 'Request release of departures' }) }, 'Call for release') : null) : null,
      mis.map(f => h('p.card.' + (f.severity === 'major' ? 'bad' : 'warn'), h('b', capital(f.severity) + ': '), f.text)),
      chips.length ? h('div.card.handoffs', h('span', 'Handoffs'), chips.map(([k, cs, who]) => h('button', { type: 'button', 'data-key': k + cs, disabled: !mine, title: `${cs} from ${who}: accept`, onclick: () => this.act({ kind: 'accept', callsign: cs }) }, cs))) : null,
      calls.map(c => this.call(c, at.includes(c.to), mine)),
    ]);
  }
  call(c, incoming, mine) {
    const other = this.name(incoming ? c.from : c.to), act = kind => this.act({ kind, id: c.id }), on = this.line === c.id;
    return h('div.card.phone' + (on ? '.on' : ''), h('p', h('b', incoming ? other + ' calls' : 'Calling ' + other), ` about ${words(c.topic)}${c.subject ? ' of ' + c.subject : ''}${c.state === 'hold' ? ' (on hold)' : ''}`), c.transcript?.length ? h('ul', c.transcript.map(l => h('li', l.text || ''))) : null,
      !mine ? null : c.state === 'ringing' ? (incoming ? h('button.main', { type: 'button', 'data-key': 'call' + c.id, onclick: async () => { if (await act('answer')) { this.line = c.id; this.update(); } } }, 'Answer') : h('small', 'ringing'))
        : c.state === 'hold' ? h('button', { type: 'button', onclick: () => act('unhold') }, 'Take off hold')
          : [h('small', on ? `Your key is on this line. Say it, then “approved”, “unable” or “roger”.` : ''),
            h('div.row', h('button' + (on ? '' : '.main'), { type: 'button', 'data-key': 'line' + c.id, 'aria-pressed': String(on), onclick: () => { this.line = on ? 0 : c.id; this.update(); } }, on ? 'Back to the radio' : 'Talk on this line'),
              h('button', { type: 'button', onclick: () => { this.line = 0; act('hold'); } }, 'Hold'))]);
  }
  async takeOver() {
    if (await this.act({ kind: 'relief', from: this.id, to: '' })) { const r = await this.relief(this.id); if (r) this.brief(r.id); }
  }
  /** The briefing for a position, once the state has it. */
  async relief(id) {
    for (let i = 0; i < 40; i++) { const r = this.s?.reliefs.find(r => r.position === id); if (r) return r; await new Promise(done => setTimeout(done, 100)); }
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
    if (this.kind === 'approach') return;
    const notes = this.p.notes ||= {}, bays = this.bays().map(b => ({ ...b, list: this.sorted(b) }));
    const key = f => [f.cs, f.rwy, f.sq, f.alt, f.stand, f.wants, f.wants_at, f.landing, f.phase, f.ground, f.miles && Math.round(f.miles * 2), f.taxi, f.grants, f.awaits, f.holds, f.confirmed, f.cleared, f.pending, f.lost, f.readback === 'incorrect', notes[f.cs]];
    if (this.editing) return; // somebody writes on a strip
    mount(this.el.rack, JSON.stringify([bays.map(b => [b.name, b.list.map(key)]), this.selected]), () => bays.map(b => h('section.bay', { 'aria-label': b.name, ondragover: e => { if (this.carried) e.preventDefault(); }, ondrop: e => this.dropped(e, b) },
      h('h2', b.name, h('span', b.list.length || '')), h('div.strips', b.list.map(f => this.strip(f, b))))));
  }
  /** The order in a bay: as somebody has put the strips, then as they came. */
  sorted(b) {
    const order = this.p.order?.[b.name] || [];
    return [...b.list.filter(f => order.includes(f.cs)).sort((x, y) => order.indexOf(x.cs) - order.indexOf(y.cs)), ...b.list.filter(f => !order.includes(f.cs))];
  }
  reorder(b, cs, to) {
    const list = this.sorted(b).map(f => f.cs).filter(x => x !== cs);
    list.splice(Math.max(0, to), 0, cs);
    (this.p.order ||= {})[b.name] = list;
    this.save(); this.rack();
  }
  dropped(e, b) {
    const cs = this.carried;
    this.carried = null;
    if (!cs || !b.list.some(f => f.cs === cs)) return; // it goes to another bay when it gets there
    e.preventDefault();
    const all = [...e.currentTarget.querySelectorAll('.strip')].filter(x => x.dataset.cs !== cs);
    this.reorder(b, cs, all.filter(x => { const r = x.getBoundingClientRect(); return e.clientY > r.top + r.height / 2; }).length);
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
    return [];
  }
  kindOf(id) { return this.s.positions.find(p => p.id === id)?.kind; }
  strip(f, bay) {
    const need = this.needs(f), wrong = f.readback === 'incorrect', on = f.cs === this.selected, note_ = this.p.notes[f.cs] || [], del = this.kind === 'delivery';
    const where = { at_stand: f.stand || 'gate', pushing: 'pushing', pushed: 'pushed', taxiing: f.taxi?.length ? f.taxi.join(' ') : 'taxiing', holding_short: 'short ' + (f.holds || f.rwy), lined_up: 'on ' + f.rwy, takeoff_roll: 'rolling', landing_roll: 'landing', clear_of_runway: 'clear', stopped: 'stopped' }[f.ground]
      || (f.phase === 'final' ? f.miles.toFixed(1) + ' NM' : words(f.phase));
    const tag = f.lost ? ['bad', 'NORDO'] : wrong ? ['bad', '✕ readback'] : need ? ['warn', need === 'readback' ? 'readback?' : need + '?'] : f.pending ? ['', '→ ' + this.name(f.pending).replace(/^Richmond /, '')] : f.landing && f.phase === 'final' ? ['good', '✓ to land'] : f.grants?.length ? ['good', '✓ ' + f.grants.join(', ')] : del && f.cleared ? ['good', '✓ cleared'] : null;
    const write = i => e => {
      const cell = e.currentTarget, x = h('input', { type: 'text', maxlength: 6, value: note_[i] || '', 'aria-label': `Box ${i + 1} on the strip of ${f.cs}` });
      const done = () => { if (!this.editing) return; this.editing = false; const v = [...(this.p.notes[f.cs] || [])]; v[i] = x.value.trim().toUpperCase(); this.p.notes[f.cs] = v; for (const cs of Object.keys(this.p.notes)) if (!this.flight(cs)) delete this.p.notes[cs]; this.save(); this.rack(); };
      e.stopPropagation();
      this.editing = true; x.addEventListener('blur', done); x.addEventListener('keydown', k => { k.stopPropagation(); if (k.key === 'Enter' || k.key === 'Escape') x.blur(); });
      cell.replaceChildren(x); x.focus();
    };
    return h('div.strip.' + (f.dep ? 'dep' : 'arr') + (on ? '.on' : '') + (del && on ? '.full' : ''), { 'data-cs': f.cs, draggable: 'true', ondragstart: e => { this.carried = f.cs; e.dataTransfer.effectAllowed = 'move'; e.dataTransfer.setData('text/plain', f.cs); }, ondragend: () => { this.carried = null; } },
      h('button.id', { type: 'button', 'data-key': 's' + f.cs, 'aria-pressed': String(on), title: `“${f.said}”`, onclick: () => this.select(on && del ? null : f.cs), onkeydown: e => { if (e.altKey && /^Arrow(Up|Down)$/.test(e.key)) { e.preventDefault(); this.reorder(bay, f.cs, this.sorted(bay).findIndex(x => x.cs === f.cs) + (e.key === 'ArrowUp' ? -1 : 1)); } } },
        h('b', (f.dep ? '▲' : '▼') + f.cs), h('small', f.type + (f.cwt ? '/' + f.cwt : ''))),
      h('span', h('b', f.dep ? f.sq || '----' : bare(f.from)), h('small', f.dep ? [f.alt, f.cruise].filter(Boolean).map(a => String(a / 100).padStart(3, '0')).join('/') : 'from')),
      h('span', h('b', f.dep ? bare(f.to) : f.stand || '–'), h('small', f.dep ? f.sid || f.exit || 'direct' : 'stand')),
      h('span.rw', h('b', f.rwy || '–')),
      h('span.notes', [0, 1, 2].map(i => h('button', { type: 'button', 'aria-label': `Box ${i + 1}: ${note_[i] || 'empty'}`, title: 'Write on the strip', onclick: write(i) }, note_[i] || ''))),
      h('span.state', h('span', where), tag ? h('em' + (tag[0] ? '.' + tag[0] : ''), tag[1], need && f.wants_at ? [' ', h('time', { 'data-since': new Date(f.wants_at).getTime() }, '')] : null) : null),
      del && on ? h('span.route', h('b', f.to_name || bare(f.to)), ' ', f.route?.startsWith(f.sid || ' ') ? f.route : [f.sid, f.route].filter(Boolean).join(' ') || 'direct', h('small', `“${f.said}”${f.stand ? ', ' + f.stand : ''}`)) : null);
  }

  // --- Radio -------------------------------------------------------------

  captions() {
    const at = this.here, said = this.s.radio.filter(r => at.includes(r.ch)), list = said.slice(-40);
    if (!this.only) this.radio.hear(said, ch => this.mine && at.includes(ch));
    const el = this.el.captions, low = el.scrollHeight - el.scrollTop - el.clientHeight < 40;
    if (mount(el, JSON.stringify(list.map(r => [r.waiting ? 0 : r.at, r.text, r.now, r.blocked, r.waiting])), () => list.length ? list.map(r => h('li' + (r.pilot ? '.pilot' : '.ctl') + (r.now ? '.now' : r.waiting ? '.waits' : ''), h('time', zulu(r.at, true)), h('b', r.who), h('span', r.blocked ? '(two stations transmitted at once; nothing could be understood)' : capital(r.text)), r.now ? h('i', 'on the air') : r.waiting ? h('i', 'waits for a gap') : null)) : h('li.none', `Nothing has been said on ${this.pos.freq || 'this frequency'} yet.`)) && low) el.scrollTop = el.scrollHeight;
  }
  talking() {
    if (this.gone || !this.s) return;
    const E = this.el, r = this.radio, voice = app.state.voice || {}, may = this.mine && voice.listens;
    E.key.disabled = !may;
    E.key.classList.toggle('down', r.state === 'listening');
    E.key.setAttribute('aria-pressed', String(r.state === 'listening'));
    const call = this.s.calls.find(c => c.id === this.line);
    const ended = call && call.state !== 'talking' ? (call.state === 'hold' ? ' (on hold)' : ' (ended)') : '';
    E.line.textContent = call ? 'Telephone: ' + this.name(call.from === this.id ? call.to : call.from) + ended : '';
    E.line.hidden = !call;
    const x = r.result;
    const text = r.state === 'listening' ? 'Transmitting…' : r.state === 'working' ? 'Recognizing…'
      : x ? (x.ok ? `Heard: “${x.heard}”` : `Say again: ${x.why}.${x.heard ? ` Heard: “${x.heard}”` : ''}`)
        : !this.mine ? (this.s.role === 'observer' ? 'Observers only listen.' : 'You do not work this position.')
          : voice.loading ? 'Speech is loading…' : voice.speaks ? 'Hold the space bar to talk.' : voice.listens ? 'Hold the space bar to talk. Pilots answer in the transcript only.' : 'You cannot talk yet. See Settings.';
    if (E.heard.textContent !== text) { E.heard.textContent = text; E.heard.title = text; }
    E.heard.classList.toggle('bad', !r.state && (x ? !x.ok : this.mine && !voice.loading && !voice.listens));
  }
  press(how) {
    if (!this.mine || !app.state.voice?.listens || this.radio.down) return;
    if (this.line && this.s?.calls.find(c => c.id === this.line)?.state !== 'talking') return; // not on the air; see talking()
    this.held = how;
    this.radio.press();
    if (this.line) {
      this.holding = this.line;
      this.keep();
      this.keeping = setInterval(() => this.keep(), 1000);
    }
  }
  release() {
    if (!this.held) return;
    this.held = null;
    this.stopKeep();
    this.radio.release(this.line);
  }
  /** Tells the program the key is still held on the call, so it is not ended mid-sentence. */
  keep() {
    fetch('/api/keep?call=' + this.holding, { method: 'POST' }).then(r => { if (!r.ok) this.stopKeep(); }, () => this.stopKeep());
  }
  stopKeep() {
    clearInterval(this.keeping);
    this.keeping = null;
  }
  /** Does something with a button, as opposed to saying it. */
  async act(a) {
    const r = await attempt(() => api('act', a));
    return !!r;
  }

  // --- Settings ----------------------------------------------------------

  settings() {
    return dialog('Settings', () => [
      soundSettings(() => this.radio.hush()),
      h('h3', 'This display'), h('label.check', h('input', { type: 'checkbox', checked: this.common.transcript, onchange: e => { this.common.transcript = e.target.checked; keep('all'); this.wins.captions.show(e.target.checked); } }), 'Open the transcript at the start of a shift'),
      h('div.row', h('button', { type: 'button', onclick: async () => { await forget(this.id); location.reload(); } }, 'Set this display back')),
      h('h3', 'Keys'), h('dl.keys', [['Space', 'talk while it is held'], ['Alt+1 to 4', 'another position'], ['T', 'transcript'], ['S', 'strips, or the list of aircraft'], ['M', 'measure on the radar'], ['+ − 0 and arrows', 'zoom, show all of it, move'], ['Alt+↑ ↓ on a strip', 'move it in its bay'], ['Esc', 'deselect, or stop measuring']].map(([k, t]) => h('div', h('dt', k), h('dd', t)))),
    ]);
  }

  // --- The facility ------------------------------------------------------

  menu() {
    const s = this.s, others = s.positions.filter(p => p.kind !== 'center' || this.enroute);
    return dialog('Facility', close => {
      const act = async (a, text) => { if (await this.act(a)) { note(text, 'good'); close(); } };
      const rows = others.map(p => h('tr', h('th', p.name), h('td', p.freq), h('td', p.into ? 'combined with ' + this.name(p.into) : p.mine ? 'you' : p.who), h('td.row',
        p.mine && !p.into ? h('button', { type: 'button', onclick: () => act({ kind: 'reconfigure', changes: [{ position: p.id, staff: 'computer' }] }, p.name + ' is worked by the computer.') }, 'Give to the computer') : null,
        p.into && this.mine ? h('button', { type: 'button', 'data-key': 'split' + p.id, onclick: () => act({ kind: 'split', from: p.id }, `The computer takes a briefing for ${p.name}, then works it.`) }, 'Split off') : null,
        !p.into && p.id !== this.id && (p.kind === 'approach' || p.kind === 'center') === (this.kind === 'approach') && (p.mine || p.who === 'Computer') && this.mine && !this.pos.into ? h('button', { type: 'button', 'data-key': 'combine' + p.id, onclick: async () => {
          if (p.mine) return act({ kind: 'reconfigure', changes: [{ position: p.id, into: this.id }] }, `${p.name} is combined with ${this.pos.name}.`);
          if (await this.act({ kind: 'combine', from: p.id, to: this.id })) { close(); const r = await this.relief(p.id); if (r) this.brief(r.id); }
        } }, 'Combine with ' + (this.enroute ? this.pos.name : this.kind)) : null)));
      const to = h('select', others.filter(p => !p.mine).map(p => h('option', { value: p.id }, p.name)));
      const topic = h('select', [['information', 'Information'], ['release', 'Release of a departure'], ['point_out', 'Point out'], ['runway', 'Crossing or change of runways'], ['spacing', 'Spacing between arrivals'], ['staffing', 'Staffing'], ['deviation', 'Possible deviation']].map(([v, t]) => h('option', { value: v }, t)));
      const names = [...s.runways.map(r => r.id), ...app.field.taxiways], place = h('select', names.map(n => h('option', { value: n }, (n.includes('/') ? 'Runway ' : 'Taxiway ') + n)));
      const why = h('select', ['Debris', 'Disabled aircraft', 'Wildlife', 'Maintenance', 'Snow and ice'].map(v => h('option', { value: v }, v)));
      return [h('h3', 'Positions'), h('table', h('tbody', rows)),
        h('h3', 'Telephone'), this.mine && to.options.length ? h('form.fields', { onsubmit: e => { e.preventDefault(); act({ kind: 'ring', from: this.id, to: to.value, topic: topic.value, callsign: this.selected || '', text: topic.selectedOptions[0].textContent }, 'It is ringing. Talk on the line once it is answered.'); } }, h('label', 'Call', to), h('label', 'About', topic), h('button.main', { type: 'submit' }, 'Ring')) : h('p.none', 'You can call from a position that you work, if somebody else works another.'),
        h('h3', 'Closures'), this.mine ? h('form.fields', { onsubmit: e => { e.preventDefault(); act({ kind: 'close', to: place.value, text: why.value }, place.selectedOptions[0].textContent + ' is closed.'); } }, h('label', 'Place', place), h('label', 'Reason', why), h('button', { type: 'submit' }, 'Close it')) : null,
        [...s.closed, ...s.runways.filter(r => r.closed).map(r => ({ name: r.id, why: r.closed }))].map(c => h('p.row', `${c.name}: ${c.why}`, this.mine ? h('button', { type: 'button', onclick: () => act({ kind: 'reopen', to: c.name }, c.name + ' is open again.') }, 'Reopen') : null)),
        h('h3', 'What to say'), h('ul.phrases', this.phrases().map(p => h('li', p)))];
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
  /** Examples for the position, for the flight that is selected if one is. */
  phrases() {
    const f = this.selected && (this.flight(this.selected) || this.target(this.selected)), who = f?.said || 'United 931', rwy = f?.rwy || this.s.runways[0]?.use[0] || '34';
    const dep = this.s.positions.find(p => p.kind === 'approach')?.freq || '126.4';
    const by = {
      delivery: [`${who}, cleared to Atlanta airport via the Kalli Seven departure, maintain five thousand, departure frequency ${dep}, squawk 4521.`, `${who}, readback correct, contact ground 121.9.`],
      ground: [`${who}, pushback approved.`, `${who}, runway ${rwy}, taxi via Alpha, Uniform Four.`, `${who}, taxi via Alpha, hold short of runway ${rwy}.`, `${who}, cross runway 7.`, `${who}, hold position.`, `${who}, contact tower 121.1.`],
      tower: [`${who}, runway ${rwy}, line up and wait.`, `${who}, runway ${rwy}, cleared for takeoff.`, `${who}, runway ${rwy}, cleared to land.`, `${who}, go around.`, `${who}, contact departure ${dep}.`],
      approach: [`${who}, turn left heading two seven zero.`, `${who}, descend and maintain four thousand.`, `${who}, reduce speed to two one zero.`, `${who}, cleared ILS runway ${rwy} approach.`, `${who}, contact tower.`],
    };
    return [...new Set(this.here.flatMap(id => by[this.kindOf(id)] || []))];
  }
  key(e) {
    if (document.querySelector('dialog[open],.popup')) return;
    const typing = e.target.matches?.('input[type=text],select,textarea');
    if (e.code === 'Space' && !typing && !e.ctrlKey && !e.altKey && !e.metaKey) {
      e.preventDefault(); // it is the key, also on a button that has the focus
      if (!e.repeat && !this.only) this.press('key');
      return;
    }
    if (e.altKey && /^[1-4]$/.test(e.key)) { const p = this.s?.positions.filter(p => p.kind !== 'center' || this.enroute)[e.key - 1]; if (p) { e.preventDefault(); location.hash = '#/work/' + p.id; } return; }
    if (e.key === 'Escape') {
      if (this.scope?.ruling) this.scope.rule(false); else if (this.scope?.rulers.length) { this.scope.rulers = []; this.scope.dirty = true; } else if (this.selected) this.select(null);
      this.controls();
      return;
    }
    if (typing || e.ctrlKey || e.altKey || e.metaKey) return;
    const k = e.key.toLowerCase();
    if (k === 't') this.wins.captions.show();
    else if (k === 's') { if (this.dockButton) this.showStrips(!this.p.strips); else if (this.wins.list) { this.wins.list.show(); this.controls(); } }
    else if (k === 'm' && this.scope && this.kind === 'approach') { this.scope.rule(); this.controls(); }
  }
}
