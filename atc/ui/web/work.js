// The displays that a controller works with. One Desk shows one position: a
// thin bar, the radar or the airport over all of the rest, and small windows
// for what is wanted now and then. Instructions are spoken; what is on the
// screen is for looking, and for what is done by hand at a real position.

import { api, app, attempt, bare, capital, confirmed, dialog, h, mount, note, span, stand, words, zulu } from './core.js';
import { forget, keep, prefs } from './prefs.js';
import { Radio } from './radio.js';
import { KEYS, soundSettings } from './settings.js';
import { events } from './events.js';
import { panels } from './panels.js';
import { strips } from './strips.js';
import { planning } from './planning.js';
import { Teacher } from './teach.js';
import { Charts, chartsOf } from './charts.js';
import { Surface } from './surface.js';
import { CAB, Cab } from './cab.js';
import { cabin } from './cabin.js';
import { SCOPE, Scope } from './scope.js';
import { Win, popup } from './windows.js';

const RATES = [[0, '❚❚', 'Pause'], [1, '1×', 'Real time'], [2, '2×', 'Twice as fast'], [4, '4×', 'Four times as fast'], [8, '8×', 'Eight times as fast']];
const MAPS = { J_NORTH: 'Sector, north flow', J_SOUTH: 'Sector, south flow', J_BDRYS: 'Boundaries', P_MVA: 'Minimum vectoring altitudes', P_WATER: 'Water', P_ARPT: 'Airports', 'V-ROUTE': 'Low airways', P_SUA: 'Special use airspace', J_IR: 'Military routes' };
const SHORT = { delivery: 'DEL', ground: 'GND', tower: 'TWR', approach: 'APP', center: 'CTR' };

// Where the windows are until they are moved: x and y are parts of the room.
const LAYOUT = 2; // when it changes, displays are set out anew and what is written on strips stays
const WINDOWS = {
  delivery: { events: { open: true, x: 1, y: 1 }, captions: { open: false, x: 0, y: 1 }, weather: { open: false, x: .3, y: 1 } },
  ground: { ramp: { open: true, x: .008, y: .012 }, events: { open: true, x: 1, y: 1 }, captions: { open: false, x: .4, y: 1 }, weather: { open: false, x: .5, y: .02 } },
  tower: { field: { open: true, x: .008, y: .012 }, radar: { open: true, x: .008, y: .985 }, events: { open: true, x: 1, y: 1 }, captions: { open: false, x: .5, y: 1 }, weather: { open: false, x: .5, y: .02 } },
  // The Tower Cab begins with nothing but what is seen, and what asks for an answer.
  cab: { radar: { open: false, x: .008, y: .985 }, field: { open: false, x: .008, y: .07 }, map: { open: false, x: .3, y: .985 }, events: { open: true, x: 1, y: 1 }, captions: { open: false, x: .5, y: 1 }, weather: { open: false, x: .5, y: .07 }, look: { open: false, x: 1, y: .05 } },
  approach: { status: { open: true, x: .035, y: .06 }, tower: { open: true, x: .035, y: .52 }, departures: { open: true, x: .035, y: .76 }, events: { open: true, x: .965, y: .06 }, list: { open: false, x: .965, y: .5 }, plan: { open: false, x: .5, y: 1 }, captions: { open: false, x: .3, y: 1 }, weather: { open: false, x: .5, y: .02 } },
  center: { status: { open: true, x: .006, y: .01 }, events: { open: true, x: .994, y: .01 }, list: { open: false, x: .994, y: .6 }, plan: { open: false, x: .3, y: .01 }, captions: { open: false, x: .006, y: 1 }, weather: { open: false, x: .006, y: .3 } },
};
const TITLES = { captions: 'Transcript', weather: 'Weather', field: 'Runways', radar: 'Radar', map: 'Surface map', look: 'Tower Cab display', ramp: 'Terminal ramp', status: 'Status', list: 'Aircraft', plan: 'Flight plan', strips: 'Strips', events: 'Coordination', tower: 'Tower list', departures: 'Departure list' };

export class Desk {
  /** only names one window, to be shown by itself on another monitor. cab
   *  shows the Tower Cab instead of the map of the airport; it is set up
   *  separately, and the strips are the same ones. */
  constructor(root, id, only, cab = false) {
    this.id = id; this.only = only; this.cab = cab;
    this.enroute = !!app.field.airspace?.enroute;
    this.kind = this.enroute ? 'approach' : app.field.positions.find(p => p.id === id).kind; // both are radar positions
    this.look = cab ? 'cab' : this.enroute ? 'center' : this.kind;
    this.key_ = cab ? id + ' cab' : id;
    const was = prefs(this.key_, {});
    if (was.layout !== LAYOUT) for (const k of Object.keys(was)) if (k !== 'notes' && k !== 'order') delete was[k];
    this.p = prefs(this.key_, { layout: LAYOUT, win: {}, strips: !cab, ...(cab ? CAB : {}), ...(this.kind === 'approach' ? { ...SCOPE[this.look], ...(screen.width > 2200 ? { size: 16 } : {}) } : {}) });
    for (const [k, v] of Object.entries(WINDOWS[this.look])) this.p.win[k] ||= { ...v };
    if (cab) { // what is written on the strips, and their order, belong to the position
      const at = prefs(id, {});
      for (const k of ['notes', 'order']) Object.defineProperty(this.p, k, { get: () => at[k], set: v => { at[k] = v; }, configurable: true });
    }
    this.common = prefs('all', { transcript: false, bigger: 0 });
    if (!only && this.common.cab !== cab && ['ground', 'tower'].includes(this.kind)) { this.common.cab = cab; keep('all'); }
    if (this.common.transcript) this.p.win.captions.open = true;
    this.selected = null;
    this.quiet = new Set(); // events that have been acknowledged
    this.line = 0; // the telephone call the key is on; 0 for the radio
    this.gone = false;
    this.radio = new Radio(() => this.talking());
    this.build(root);
    this.keys = e => this.key(e);
    this.ups = e => { if (e.code === 'KeyI') this.teacher?.release(); if (e.code === 'Space' && this.held === 'key') { e.preventDefault(); this.release(); } };
    this.drop = () => { this.release(); this.teacher?.release(); };
    document.addEventListener('keydown', this.keys);
    document.addEventListener('keyup', this.ups);
    window.addEventListener('blur', this.drop);
    if (!only) chartsOf(app.field.id).then(l => { if (l && !this.gone) { this.local_charts = l; this.update(); } });
    this.listener = () => this.update();
    app.listeners.add(this.listener);
    this.update();
    if (this.kind === 'approach' || this.kind === 'tower' || cab) this.radar();
  }
  close() {
    this.gone = true;
    app.listeners.delete(this.listener);
    document.removeEventListener('keydown', this.keys);
    document.removeEventListener('keyup', this.ups);
    window.removeEventListener('blur', this.drop);
    this.teacher?.close(); this.charts?.close();
    this.radio.close();
    this.map?.close(); this.ramp?.close(); this.plan_?.close(); this.scope?.close();
    for (const w of Object.values(this.wins)) w.close();
  }
  save() { keep(this.key_); if (this.cab) keep(this.id); }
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
      bar: h('header.bar'), rack: h('div.rack', { 'aria-label': 'Flight strips' }), events: h('div.events', { role: 'status' }),
      captions: h('ol.captions', { role: 'log', 'aria-label': 'What is said on the radio' }), display: h('section.display'),
      weather: h('div.weather'), field: h('div.field-status'), status: h('div.ssa'), list: h('div.flights'), plan: h('div.plan'), tools: h('div.dcb'),
      tower: h('div.text-list'), departures: h('div.text-list'), detail: h('aside.detail', { 'aria-label': 'Selected flight' }),
    };
    E.tabs = h('nav.tabs', { 'aria-label': 'Positions' }); E.which = h('nav.which', { 'aria-label': 'Display', hidden: this.enroute || !['ground', 'tower'].includes(this.kind) }); E.map = h('div.inset'); E.look = h('div.look'); E.where = h('div.where'); E.clock = h('time.clock'); E.sim = h('div.sim'); E.ops = h('div.ops');
    E.key = h('button.ptt', { type: 'button', 'data-key': 'ptt', 'aria-pressed': 'false', title: 'Hold this or the space bar to talk',
      onpointerdown: e => { if (e.button === 0) { e.currentTarget.setPointerCapture(e.pointerId); this.press('pointer'); } },
      onpointerup: () => this.release(), onpointercancel: () => this.release() }, h('i', { 'aria-hidden': 'true' }), h('span', 'PTT'));
    E.line = h('b.line');
    E.heard = h('span.heard', { role: 'status' });
    E.bar.append(E.tabs, E.which, E.where, h('div.talk', E.key, E.line, E.heard), E.ops, E.clock, E.sim);
    this.wins = {};
    for (const [id, state] of Object.entries(this.p.win)) if (WINDOWS[this.look][id]) this.wins[id] = new Win(id, TITLES[id], ['radar', 'ramp'].includes(id) ? h('div.inset') : E[id], state, {
      bare: ['status', 'tower', 'departures'].includes(id), fixed: id === 'events', changed: () => { this.save(); this.simple(); if (state.open) { this.update(); this.setting?.(); } },
      pop: ['captions', 'radar', 'list', ...(this.cab ? ['map', 'field', 'weather'] : [])].includes(id) ? () => this.pop(id) : null });
    E.dock = h('aside.dock', { 'aria-label': 'Flight strips' }, E.rack);
    const main = h('main', E.display), field = this.kind === 'ground' || this.kind === 'tower';
    if (field) main.append(E.dock);
    if (this.kind === 'delivery') { E.display.append(E.rack); main.append(E.detail); }
    E.display.append(...Object.values(this.wins).map(w => w.el));
    const press = (key, text, title, on, f) => h('button', { type: 'button', 'data-key': key, title, 'aria-pressed': on === null ? undefined : String(on), onclick: f }, text);
    root.replaceChildren(h('div.desk.' + this.look + (this.only ? '.only.only-' + this.only : ''), E.bar, this.kind === 'approach' ? E.tools : null, main));
    if (this.only) { this.wins[this.only] && (this.wins[this.only].el.hidden = false); E.dock.hidden = this.only !== 'strips'; }
    if (this.cab) this.cabin(press);
    else if (field) {
      // The windows on the left stand where the map would be empty.
      const pad = w => ({ left: w > 760 && innerWidth > 1100 ? Math.max(300, innerWidth * .27) + 165 : 50, right: 40, top: 40, bottom: 34 });
      const m = this.map = new Surface(app.field, { select: cs => this.select(cs), pad, tags: this.p.tags ?? 'auto', rot: this.p.rot || 0 });
      const modes = ['auto', 'all', 'off'], mode = () => this.p.tags === false ? 'off' : modes.includes(this.p.tags) ? this.p.tags : 'auto', named = () => 'LABELS ' + mode().toUpperCase();
      const tags = press('labels', named(), 'Data blocks: automatic shortens them where it is crowded. Drag a block to put it elsewhere; double-click here to put all of them back', null, e => { m.o.tags = this.p.tags = modes[(modes.indexOf(mode()) + 1) % 3]; e.target.textContent = named(); m.dirty = true; this.save(); });
      tags.addEventListener('dblclick', () => m.tidy());
      this.dockButton = press('strips', 'STRIPS', 'Flight strips (S)', this.p.strips, () => this.showStrips(!this.p.strips));
      E.display.append(m.canvas, h('div.tools', { role: 'group', 'aria-label': 'Map' }, h('button', { type: 'button', onclick: () => m.zoom(1.3), 'aria-label': 'Zoom in', title: 'Zoom in (+)' }, '+'), h('button', { type: 'button', onclick: () => m.zoom(1 / 1.3), 'aria-label': 'Zoom out', title: 'Zoom out (−)' }, '−'),
        press('fit', 'FIT', 'Show the whole field (0)', null, () => m.reset()), press('rotate', 'ROTATE', 'Turn the map by 30 degrees', null, () => { m.rot = this.p.rot = ((this.p.rot || 0) + Math.PI / 6) % (2 * Math.PI); m.reset(); this.save(); }),
        this.wins.ramp ? press('ramp', 'RAMP', 'A second map, of the terminal ramp', this.p.win.ramp.open, () => this.wins.ramp.show()) : null, this.kind === 'ground' ? this.pushKey = press('pushes', 'PUSH CTL', 'While this is on, crews ask you for every pushback. Otherwise they push back by themselves, except onto a taxiway', false, () => this.act({ kind: 'push_control', outcome: this.s.push_control ? 'off' : 'on' })) : null, tags, this.dockButton));
      if (this.wins.ramp) { this.ramp = new Surface(app.field, { select: cs => this.select(cs), near: 'terminal', pad: { left: 10, right: 10, top: 14, bottom: 14 } }); this.wins.ramp.body.append(this.ramp.canvas); }
      if (!this.only) this.showStrips(this.p.strips);
    }
  }
  showStrips(on) {
    this.p.strips = on; this.el.dock.hidden = !on;
    this.dockButton?.setAttribute('aria-pressed', String(on));
    this.save();
  }
  /** Opens a window in one of the browser's, for another monitor. */
  pop(id) {
    if (window.open(`#/window/${this.id}/${id}${this.cab ? '/cab' : ''}`, 'atc-' + this.id + id, id === 'cab' ? 'popup,width=1280,height=900' : 'popup,width=760,height=620')) this.wins[id]?.show(false);
    else note('The browser did not open the window. Allow pop-ups for this page.', 'bad');
  }

  async radar() {
    const chart = await attempt(() => api('chart'));
    if (!chart || this.gone) return;
    this.chart = chart;
    const small = this.kind !== 'approach', p = small ? this.p.repeater = { ...structuredClone(SCOPE.tower), ...this.p.repeater } : this.p;
    const sc = this.scope = new Scope(app.field, chart, small ? 'tower' : this.look, p, { here: this.here, select: (cs, clicked) => this.pick(cs, clicked), menu: (cs, x, y) => this.menuFor(cs, x, y), changed: () => { this.save(); this.simple(); this.controls(); } });
    if (small) this.wins.radar.body.append(sc.canvas);
    else {
      this.el.display.prepend(sc.canvas);
      this.videoMaps = this.enroute ? chart.maps : chart.maps.filter(m => MAPS[m.label]);
      for (const m of this.videoMaps) if (p.maps[m.id] ?? (this.enroute ? m.on : m.label === (this.s.flow?.includes('south') ? 'J_SOUTH' : 'J_NORTH'))) this.videoMap(m, true);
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
    const pair = (a, b) => h('div.pair', a, b), quick = (label, text, title) => { const m = (this.videoMaps || []).find(m => m.label === label); return m ? flip(text, title, sc.maps.has(m.id), () => this.videoMap(m, !sc.maps.has(m.id)).then(() => this.controls())) : flip(text, title + ' (not on this facility)', false, () => {}); };
    const place = flip('PLACE CTR', 'Click a place on the display to put it in the middle', !!sc.placing, () => { sc.placing = !sc.placing; sc.canvas.classList.toggle('ruling', sc.placing); });
    const home = h('button', { type: 'button', 'data-key': 'dcbCENTER', title: 'Back to the usual middle', onclick: () => { const r = sc.miles(); sc.reset(); sc.setRange(r); } }, h('b', 'OFF CTR'));
    const range = turn('RANGE', 'Range in miles', [6, 10, 15, 20, 30, 42, 60, 80, 110, 150, 200, 260], () => Math.round(sc.miles()), v => { sc.touched = true; sc.setRange(v); });
    const maps = more('MAPS', 'Video maps', () => (this.videoMaps || []).map(m => tick(MAPS[m.label] || m.label, sc.maps.has(m.id), on => this.videoMap(m, on))).concat(
      [null, tick('Fixes', p.fixes, on => p.fixes = on), this.enroute ? tick('Sector outlines', p.sectors, on => p.sectors = on) : tick('Final approach courses', p.finals, on => p.finals = on), tick('Compass at the edge', p.rose, on => p.rose = on)]));
    const rings = turn('RINGS', 'Miles between range rings', [0, 2, 5, 10, 20, 50], () => p.rings, v => p.rings = v, v => v || 'OFF'), vector = turn(this.enroute ? 'VECTOR' : 'PTL', 'Minutes that the line ahead of a target shows', [0, 1, 2, 4, 8], () => p.ptl, v => p.ptl = v, v => v || 'OFF');
    const history = turn('HIST', 'Earlier radar returns', [0, 3, 5, 7, 10], () => p.history, v => p.history = v, v => v || 'OFF'), dir = turn('LDR DIR', 'Side on which data blocks begin', [0, 1, 2, 3, 4, 5, 6, 7], () => p.dir, v => { p.dir = v; sc.spots.clear(); sc.tags.clear(); }, v => dirs[v]);
    const length = turn('LDR LEN', 'Length of the leader lines', [0, 1, 2, 3, 4], () => p.leader, v => p.leader = v), size = turn('CHAR', 'Size of the characters', [11, 12, 13, 14, 16, 18, 20, 24], () => p.size, v => p.size = v);
    const brite = more('BRITE', 'Brightness', () => [slider('Maps', 'map'), slider('Your data blocks', 'blocks'), slider('Others', 'others'), slider('Range rings', 'rings'), slider('History', 'history')]);
    const low = turn('LOW', 'Hide other aircraft below, in hundreds of feet', [0, 10, 30, 60, 100, 180, 230, 290], () => p.low, v => p.low = v, v => String(v).padStart(3, '0')), high = turn('HIGH', 'Hide other aircraft above, in hundreds of feet', [50, 100, 130, 180, 230, 290, 350, 600], () => p.high, v => p.high = v, v => v === 600 ? 'ALL' : String(v).padStart(3, '0'));
    const ruler = flip('RULER', 'Measure bearing, distance and time (M)', !!sc.ruling, () => { if (!sc.ruling && sc.rulers.length) sc.rulers = []; else sc.rule(); });
    mount(this.el.tools, JSON.stringify([Math.round(sc.miles()), p.rings, p.history, p.ptl, p.leader, p.dir, p.size, p.low, p.high, p.fixes, p.finals, p.sectors, p.rose, !!sc.ruling, !!sc.placing, [...sc.maps.keys()], this.wins.list.state.open, this.wins.plan.state.open, sc.touched]), () => this.enroute
      ? [range, home, place, maps, flip('SECTORS', 'Outlines of the sectors', p.sectors, () => p.sectors = !p.sectors), flip('FIXES', 'Fixes', p.fixes, () => p.fixes = !p.fixes), vector, history, dir, length, size, brite, low, high, rings, ruler, win('list'), win('plan')]
      : [range, pair(place, home), rings, maps, pair(quick('J_NORTH', 'NORTH', 'Sector lines, north flow'), quick('J_SOUTH', 'SOUTH', 'Sector lines, south flow')), pair(quick('P_MVA', 'MVA', 'Minimum vectoring altitudes'), quick('P_WATER', 'WATER', 'Shorelines')),
        pair(quick('P_ARPT', 'ARPTS', 'Airports'), flip('FIXES', 'Fixes', p.fixes, () => p.fixes = !p.fixes)), brite, pair(dir, length), size, pair(history, vector), pair(low, high), ruler, pair(win('list'), win('plan'))]);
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
    this.taught();
    const s = this.s, now = new Date(s.now).getTime();
    this.nowMs = now;
    if (this.selected && !this.flight(this.selected) && !this.target(this.selected) && !s.surface.some(m => m.cs === this.selected)) this.selected = null; // one that is parked and done with is only on the surface
    this.header(); this.events(); this.rack(); this.captions(); this.simple(); this.talking();
    const interval = app.state.rate ? 1000 / app.state.rate : 0;
    if (this.cab) this.look_out(interval);
    if (this.map && !this.cab || this.plan_ && (this.p.win.map.open || this.only === 'map')) {
      const wants = new Map(s.flights.filter(f => this.needs(f)).map(f => [f.cs, this.needs(f)]));
      const own = new Set(s.flights.filter(f => this.here.includes(f.owner)).map(f => f.cs));
      const goes = new Map(s.flights.map(f => [f.cs, f.dep ? bare(f.to) : stand(f.stand)]));
      const marks = s.surface.map(m => ({ ...m, goes: goes.get(m.cs) || '' })), info = { closed: s.closed.map(c => c.name), runways: s.runways, selected: this.selected, wants, own };
      const inset = this.p.win.ramp?.open && innerWidth > 1100, parked = new Set(inset ? s.flights.filter(f => f.ground === 'at_stand' && /^(Terminal|Gate)/.test(f.stand || '')).map(f => f.cs) : []);
      (this.plan_ || this.map).update(marks.map(m => parked.has(m.cs) && m.cs !== this.selected ? { ...m, mute: true } : m), info, Math.max(interval, 200));
      if (this.ramp && this.p.win.ramp.open) this.ramp.update(marks, info, Math.max(interval, 200));
    }
    if (this.scope) {
      const use = s.runways.flatMap(r => r.use), out = new Map(s.handoffs.filter(x => x.state !== 'offered' || !this.here.includes(x.to)).map(x => [x.callsign, x.to]));
      const ts = s.targets.map(t => ({ ...t, offered: t.offered && (!t.sector || this.here.includes(t.sector)), toMe: this.toMe(t.cs), handing: (t.handoff || out.get(t.cs) || '').replace(/^[A-Z]{3}_/, '') }));
      const small = this.kind !== 'approach';
      this.scope.update(ts, { selected: this.selected, use, storms: s.storms, here: this.here, own: t => small ? !!t.tower : this.own(t) }, s.now, interval);
    }
    for (const el of document.querySelectorAll('[data-since]')) el.textContent = span((now - +el.dataset.since) / 1000);
    if (this.mine && !this.only && app.state.voice?.listens) this.radio.open().catch(() => {});
  }
  /** The instructor, while there is one, sits beside the display. */
  taught() {
    const l = app.state.lesson;
    if (this.only) return;
    if (!l) { if (this.teacher) { this.teacher.close(); this.teacher = null; } return; }
    if (!this.teacher) {
      this.teacher = new Teacher({ radio: this.radio, view: () => this.scope && this.kind === 'approach' ? this.scope : this.map && !this.cab ? this.map : null, charts: () => this.viewer(), select: cs => this.select(cs), open: p => this.panel(p), write: (cs, d) => this.writes?.(cs, d) });
      this.el.display.parentElement.append(this.teacher.el);
      this.el.bar.after(this.teacher.banner);
    }
    this.teacher.update();
  }
  /** Opens a part of the display that a lesson names. */
  panel(p) {
    if (p === 'strips' && this.dockButton) this.showStrips(true);
    else if (p === 'plan' && this.kind === 'approach') { this.wins.plan.show(true); this.controls(); }
  }
  /** The charts, over the display or beside it. */
  async viewer() {
    if (this.charts) return this.charts;
    const l = await chartsOf(app.field.id);
    if (!l || this.gone) return null;
    if (!this.charts) {
      const said = id => { if (app.state.lesson) api('instructor', { do: 'chart', chart: id }).catch(() => {}); };
      this.charts = new Charts(l, { drawn: m => app.state.lesson ? this.teacher.do('draw', { mark: m }) : note('You can draw on charts during a session with the instructor.'), picked: said });
      this.el.display.before(this.charts.el);
    }
    return this.charts;
  }
  async chart(id) { const c = await this.viewer(); if (c) { await c.open(id); if (app.state.lesson) api('instructor', { do: 'chart', chart: c.id }).catch(() => {}); if (this.teacher) { this.teacher.charts = c; this.teacher.mark(); } } }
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
    mount(this.el.tabs, JSON.stringify([tabs.map(p => [p.mine, p.into, p.who, alerts[p.id]]), this.id]), () => tabs.map((p, i) => h('a' + (p.id === this.id ? '.on' : '') + (p.mine ? '.mine' : ''), { href: this.way(p), 'data-key': 'tab' + p.id, 'aria-current': p.id === this.id ? 'page' : undefined, title: `${p.name}${p.freq ? ' ' + p.freq : ''}: ${p.into ? 'combined with ' + this.name(p.into) : p.who} (Alt+${i + 1})` },
      p.kind === 'center' ? p.id.replace(/^[A-Z]+_/, '') : SHORT[p.kind], alerts[p.id] ? h('span.count', { 'aria-label': alerts[p.id] + ' waiting' }, alerts[p.id]) : null)));
    if (!this.el.which.hidden) mount(this.el.which, '1', () => [['work', 'MAP', 'Map of the airport surface'], ['cab', 'CAB', 'Tower Cab: the airport as it is seen']].map(([to, t, l]) => h('a' + ((to === 'cab') === this.cab ? '.on' : ''), { href: `#/${to}/${this.id}`, 'data-key': 'show' + to, title: l + ' (C)', 'aria-current': (to === 'cab') === this.cab ? 'page' : undefined }, t)));
    mount(this.el.where, JSON.stringify([p.name, p.freq, p.who, p.into, s.role, s.kind, s.mentor]), () => [h('b', p.name), h('span.freq', p.freq || ''), s.role === 'observer' ? h('em.role', 'OBSERVER') : p.mine ? null : h('em.role', p.who === 'Computer' ? 'COMPUTER' : p.who.toUpperCase()),
      s.kind === 'practice' ? h('em.role.calm', 'PRACTICE') : s.kind === 'check' ? h('em.role', 'CHECK') : s.mentor ? h('em.role.calm', { title: 'Your mentor listens' }, 'WITH ' + s.mentor.toUpperCase()) : null]);
    if (this.kind !== 'approach' && !this.cab) { const w = this.brief_(); mount(this.el.ops, JSON.stringify(w), () => [h('span', 'RWY ', h('b', w.use || '–')), h('span', h('b', w.wind)), h('span', h('b', w.qnh)), w.atis ? h('span.info', { title: 'ATIS on the air' }, h('b', w.atis)) : null]); }
    const t = zulu(s.now, true) + 'Z';
    if (this.el.clock.textContent !== t) this.el.clock.textContent = t;
    this.el.clock.classList.toggle('stopped', !rate);
    mount(this.el.sim, JSON.stringify([rate, left, !!app.state.lesson, !!this.local_charts, Object.values(this.wins).map(w => w.state.open)]), () => [
      h('div.speed', { role: 'group', 'aria-label': 'Speed of the simulation' }, RATES.map(([r, t, l]) => h('button' + (r === rate ? '.on' : ''), { type: 'button', 'data-key': 'rate' + r, 'aria-pressed': String(r === rate), 'aria-label': l, title: l, onclick: () => attempt(() => api('rate', { rate: r })) }, t))),
      h('button', { type: 'button', 'data-key': 'windows', 'aria-haspopup': 'true', onclick: e => this.windows(e) }, 'View'),
      this.local_charts ? h('button', { type: 'button', 'data-key': 'charts', title: 'Charts of the airport (H)', onclick: () => this.chart() }, 'Charts') : null,
      h('button', { type: 'button', 'data-key': 'menu', title: 'Positions, telephone, closures and phraseology', onclick: () => this.menu() }, 'Facility'),
      h('button', { type: 'button', 'data-key': 'settings', onclick: () => this.settings() }, 'Settings'),
      h('button', { type: 'button', 'data-key': 'end', title: left > 0 ? `The shift ends in ${left} minutes` : 'The planned time is over', onclick: () => this.end() }, app.state.lesson ? 'End session' : 'End shift'),
    ]);
  }
  /** Where a tab leads: from the Tower Cab to the cab of another position, if it has one. */
  way(p) { return (this.cab && ['ground', 'tower'].includes(p.kind) ? '#/cab/' : '#/work/') + p.id; }
  windows(e) {
    const r = e.currentTarget.getBoundingClientRect();
    popup(r.left, r.bottom + 2, 'Windows', [...Object.values(this.wins).filter(w => !w.o.fixed).map(w => [(w.state.open ? '✓ ' : '\u2003') + TITLES[w.id], () => w.show()]),
      this.dockButton || this.cab ? [(this.p.strips ? '✓ ' : '\u2003') + 'Strips', () => this.showStrips(!this.p.strips)] : null,
      null, ...['captions', ...(this.kind === 'approach' ? [] : ['strips']), ...(this.wins.radar ? ['radar'] : []), ...(this.el.which.hidden ? [] : ['cab'])].map(id => [(id === 'cab' ? 'Tower Cab' : TITLES[id]) + ' in its own window', () => this.pop(id)]), null, ['Reset this workspace', () => this.setBack()]].filter((x, i, a) => x || a[i - 1]));
  }
  /** Everything on this display as it was at first; what is written on strips stays. */
  async setBack() {
    const keepNotes = { notes: this.p.notes, order: this.p.order };
    await forget(this.key_);
    if (!this.cab) { Object.assign(prefs(this.id, {}), keepNotes); keep(this.id); }
    setTimeout(() => location.reload(), 750); // once it is kept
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

  /** What is done by hand to an aircraft on the radar, and is not said to it. */
  menuFor(cs, x, y) {
    const t = this.target(cs), sc = this.scope;
    if (!t || this.kind !== 'approach') return;
    const others = this.s.positions.filter(p => p.freq && !this.here.includes(p.id) && !p.into && (p.kind === 'approach' || p.kind === 'center')), may = this.mine && this.own(t), wait = this.s.handoffs.find(h => h.callsign === cs && h.state === 'offered');
    if (cs[0] === '#') { // a track that no flight plan goes with
      if (this.mine && this.s.unseen.length) popup(x, y, 'Track ' + (t.code || 'without a code') + (t.reported ? ', says it is ' + t.reported : ''), this.s.unseen.slice(0, 8).map(id => ['Radar contact: this is ' + id, () => this.act({ kind: 'identify', id: t.track, callsign: id })]));
      return;
    }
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

  // --- Relief ------------------------------------------------------------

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

  // --- Radio -------------------------------------------------------------

  captions() {
    const at = this.here, said = this.s.radio.filter(r => at.includes(r.ch)), list = said.slice(-40);
    if (!this.only) this.radio.hear(said, ch => this.mine && at.includes(ch));
    const el = this.el.captions, hidden = !el.clientHeight, low = this.unread || el.scrollHeight - el.scrollTop - el.clientHeight < 40;
    if (mount(el, JSON.stringify(list.map(r => [r.waiting ? 0 : r.at, r.text, r.now, r.blocked, r.waiting, r.typed])), () => list.length ? list.map(r => h('li' + (r.pilot ? '.pilot' : '.ctl') + (r.now ? '.now' : r.waiting ? '.waits' : ''), h('time', zulu(r.at, true)), h('b', r.who), r.typed ? h('i.types', { title: 'Written, not said' }, 'text') : null, h('span', r.blocked ? '(two stations transmitted at once; nothing could be understood)' : capital(r.text)), r.now ? h('i', 'on the air') : r.waiting ? h('i', 'waits for a gap') : null)) : h('li.none', `Nothing has been said on ${this.pos.freq || 'this frequency'} yet.`)) && low || this.unread && !hidden) el.scrollTop = el.scrollHeight;
    this.unread = hidden; // it opens at what was said last
  }
  talking() {
    if (this.gone || !this.s) return;
    if (this.teacher?.l) this.teacher.draw(this.teacher.l); // with the clock stopped nothing else would
    const E = this.el, r = this.radio, state = r.on?.session ? '' : r.state, voice = app.state.voice || {}, may = this.mine && voice.listens;
    E.key.disabled = !may;
    E.key.classList.toggle('down', state === 'listening');
    E.key.dataset.state = !may ? 'off' : state || (r.result && !r.result.ok ? 'again' : 'idle');
    E.key.setAttribute('aria-pressed', String(state === 'listening'));
    const call = this.s.calls.find(c => c.id === this.line);
    const ended = call && call.state !== 'talking' ? (call.state === 'hold' ? ' (on hold)' : ' (ended)') : '';
    E.line.textContent = call ? 'Telephone: ' + this.name(call.from === this.id ? call.to : call.from) + ended : '';
    E.line.hidden = !call;
    const x = r.result;
    const text = state === 'listening' ? 'Transmitting' : state === 'working' ? 'Recognizing…'
      : x ? (x.ok ? `Heard: “${x.heard}”` : `Say again: ${x.why}.${x.heard ? ` Heard: “${x.heard}”` : ''}`)
        : !this.mine ? (this.s.role === 'observer' ? 'Listening only' : 'Not your position')
          : voice.loading ? 'Speech is loading…' : voice.speaks ? 'Ready: hold Space' : voice.listens ? 'Ready: hold Space. Pilots answer in the transcript' : 'No speech: see Settings';
    if (E.heard.textContent !== text) { E.heard.textContent = text; E.heard.title = text; }
    E.heard.classList.toggle('bad', !state && (x ? !x.ok : this.mine && !voice.loading && !voice.listens));
  }
  press(how) {
    if (!this.mine || !app.state.voice?.listens || this.radio.down) return;
    this.teacher?.hush(); // the radio comes first
    if (this.line && this.s?.calls.find(c => c.id === this.line)?.state !== 'talking') return; // not on the air; see talking()
    this.held = how;
    this.radio.press(this.line || 0);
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
    this.radio.release();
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
      h('div.row', h('button', { type: 'button', 'data-key': 'reset', onclick: () => this.setBack() }, 'Reset this workspace')),
      h('h3', 'Keys'), h('dl.keys', KEYS.map(([k, t]) => h('div', h('dt', k), h('dd', t)))),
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
      const to = h('select', { required: true, 'data-key': 'ring-to' }, h('option', { value: '' }, 'Choose who to call'), others.filter(p => !p.mine).map(p => h('option', { value: p.id }, p.name)));
      const topic = h('select', [['information', 'Information'], ['release', 'Release of a departure'], ['point_out', 'Point out'], ['runway', 'Crossing or change of runways'], ['spacing', 'Spacing between arrivals'], ['staffing', 'Staffing'], ['deviation', 'Possible deviation']].map(([v, t]) => h('option', { value: v }, t)));
      const names = [...s.runways.map(r => r.id), ...app.field.taxiways], place = h('select', names.map(n => h('option', { value: n }, (n.includes('/') ? 'Runway ' : 'Taxiway ') + n)));
      const why = h('select', ['Debris', 'Disabled aircraft', 'Wildlife', 'Maintenance', 'Snow and ice'].map(v => h('option', { value: v }, v)));
      return [h('h3', 'Positions'), h('table', h('tbody', rows)),
        h('h3', 'Telephone'), this.mine && to.options.length > 1 ? h('form.fields', { onsubmit: e => { e.preventDefault(); act({ kind: 'ring', from: this.id, to: to.value, topic: topic.value, callsign: this.selected || '', text: topic.selectedOptions[0].textContent }, to.selectedOptions[0].textContent + ' is ringing. Talk on the line once it is answered.'); } }, h('label', 'Call', to), h('label', 'About', topic), h('button.main', { type: 'submit' }, 'Ring')) : h('p.none', 'You can call from a position that you work, if somebody else works another.'),
        h('h3', 'Closures'), this.mine ? h('form.fields', { onsubmit: e => { e.preventDefault(); act({ kind: 'close', to: place.value, text: why.value }, place.selectedOptions[0].textContent + ' is closed.'); } }, h('label', 'Place', place), h('label', 'Reason', why), h('button', { type: 'submit' }, 'Close it')) : null,
        [...s.closed, ...s.runways.filter(r => r.closed).map(r => ({ name: r.id, why: r.closed }))].map(c => h('p.row', `${c.name}: ${c.why}`, this.mine ? h('button', { type: 'button', onclick: () => act({ kind: 'reopen', to: c.name }, c.name + ' is open again.') }, 'Reopen') : null)),
        h('h3', 'What to say'), h('ul.phrases', this.phrases().map(p => h('li', p)))];
    });
  }
  async end() {
    if (this.teacher) return this.teacher.finish();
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
    const typing = e.target.matches?.('input[type=text],input[type=search],select,textarea');
    if (e.code === 'KeyI' && this.teacher && !typing && !e.ctrlKey && !e.altKey && !e.metaKey) { e.preventDefault(); if (!e.repeat) this.teacher.press('key'); return; }
    if (e.code === 'Space' && !typing && !e.ctrlKey && !e.altKey && !e.metaKey) {
      e.preventDefault(); // it is the key, also on a button that has the focus
      if (!e.repeat && !this.only) this.press('key');
      return;
    }
    if (e.altKey && /^[1-4]$/.test(e.key)) { const p = this.s?.positions.filter(p => p.kind !== 'center' || this.enroute)[e.key - 1]; if (p) { e.preventDefault(); location.hash = this.way(p); } return; }
    if (e.key === 'Escape') {
      if (this.scope?.ruling) this.scope.rule(false); else if (this.scope?.rulers.length) { this.scope.rulers = []; this.scope.dirty = true; } else if (this.selected) this.select(null);
      this.controls();
      return;
    }
    if (e.key === 'Enter' && !typing && !e.target.closest?.('button,a,input,summary') && this.teacher?.next()) { e.preventDefault(); return; }
    if (this.cab && e.ctrlKey && e.key === 'd') { e.preventDefault(); this.wins.look.show(); return; }
    // The keys of the view work wherever the focus is, unless something there uses them.
    if (this.cab && this.map && !typing && !e.defaultPrevented && e.target !== this.map.canvas && !e.target.closest?.('input,.strip,.win') && (e.key.length === 1 && '0123456789/+-='.includes(e.key) || e.key.startsWith('Arrow') || e.ctrlKey && e.key === 'Home')) this.map.key(e);
    if (typing || e.ctrlKey || e.altKey || e.metaKey) return;
    const k = e.key.toLowerCase();
    if (k === 't') this.wins.captions.show();
    else if (k === 's') { if (this.dockButton || this.cab) this.showStrips(!this.p.strips); else if (this.wins.list) { this.wins.list.show(); this.controls(); } }
    else if (k === 'c' && !this.el.which.hidden && !this.only) location.hash = `#/${this.cab ? 'work' : 'cab'}/${this.id}`;
    else if (k === 'h' && this.local_charts) { if (this.charts?.shown) this.charts.close_(); else this.chart(); }
    else if (k === 'd' && this.cab) this.wins.look.show();
    else if (k === 'm' && this.scope && this.kind === 'approach') { this.scope.rule(); this.controls(); }
  }
}

Object.assign(Desk.prototype, events, panels, strips, planning, cabin);
