// What stands around the view of the Tower Cab: the line with the time and the
// weather, the window in which it is set up, and the menu of an aircraft. The
// strips, the radio, the telephone and the other windows are those of the
// position, whichever display it uses.

import { app, bare, h, mount, stand, zulu } from './core.js';
import { CAB, Cab } from './cab.js';
import { Surface } from './surface.js';
import { popup } from './windows.js';

const SIDES = ['N', 'NE', 'E', 'SE', 'S', 'SW', 'W', 'NW'];
const FT = 60 * 6076.11549; // feet to a degree, as the program has it

/** The flight category that a report amounts to. */
export function category(w) {
  const v = w.visibility_sm || 10, c = w.ceiling_ft || Infinity;
  return v < 1 || c < 500 ? 'LIFR' : v < 3 || c < 1000 ? 'IFR' : v <= 5 || c <= 3000 ? 'MVFR' : 'VFR';
}

export const cabin = {
  cabin() {
    const E = this.el;
    this.map = new Cab(app.field, this.p, { select: cs => this.select(cs), menu: (cs, x, y) => this.blockMenu(cs, x, y), changed: () => { this.save(); this.setting(); }, pad: () => ({ left: 30, right: 30, top: 44, bottom: 30 }) });
    this.plan_ = new Surface(app.field, { select: cs => this.select(cs), pad: { left: 14, right: 14, top: 20, bottom: 16 } });
    E.map.append(this.plan_.canvas);
    E.line_ = h('button.cab-line', { type: 'button', 'data-key': 'metar', title: 'Click for the whole report', onclick: () => { if (this.fresh) this.fresh = false; else { this.p.metar = !this.p.metar; this.save(); } this.report(); } });
    E.display.append(this.map.canvas, E.line_);
    this.setting();
    if (!this.only) this.showStrips(this.p.strips);
  },
  /** Gives the view what can be seen: aircraft on the ground and in the air. */
  look_out(interval) {
    const s = this.s, f = app.field, kx = FT * Math.cos(f.ref_lat * Math.PI / 180), var_ = f.magnetic_variation_west || 0;
    const by = new Map(s.flights.map(x => [x.cs, x])), goes = cs => { const x = by.get(cs); return x ? (x.dep ? bare(x.to) : stand(x.stand)) : ''; };
    const marks = s.surface.map(m => ({ ...m, goes: goes(m.cs) })), down = new Set(marks.map(m => m.cs));
    for (const t of s.targets) if (!down.has(t.cs)) marks.push({ cs: t.cs, type: t.type, cwt: t.cwt, air: true, seen: t.seen, alt: t.up ?? t.alt ?? 0, hdg: t.hdg - var_, kt: t.kt, x: (t.lon - f.ref_lon) * kx, y: (t.lat - f.ref_lat) * FT, goes: goes(t.cs) || bare(t.to) });
    const wants = new Map(s.flights.filter(x => this.needs(x)).map(x => [x.cs, this.needs(x)]));
    this.map.update(marks, { selected: this.selected, wants, weather: s.weather, closed: s.closed.map(c => c.name), runways: s.runways }, Math.max(interval, 200));
    this.report();
  },
  /** The time, the wind and the altimeter, in the color of the weather. A new
   *  report blinks until it is clicked. */
  report() {
    const s = this.s, w = s.weather, b = this.brief_(), p = this.p, el = this.el.line_, t = zulu(s.now, true).split(':');
    if (this.heardOf !== undefined && this.heardOf !== w.metar) this.fresh = true;
    this.heardOf = w.metar;
    el.hidden = p.status === 'off';
    el.className = `cab-line ${p.status} ${category(w).toLowerCase()}${this.fresh ? ' fresh' : ''}`;
    el.style.fontSize = p.statusText + 'px';
    const text = (b.atis ? b.atis + '  ' : '') + (w.fallback ? 'NO REPORT' : p.metar ? w.metar : `${b.wind.replace('/', '').replace('CALM', '00000')}${b.wind.includes('KT') ? '' : 'KT'}  ${b.qnh}`);
    mount(el, JSON.stringify([t, text, s.weather, p.metar, b.use]), () => [h('time', `${t[0]}${t[1]}/${t[2]}`), h('b', { title: category(w) }, text), p.metar ? null : h('span', `RWY ${b.use || '--'}`)]);
    el.setAttribute('aria-label', `${t[0]}${t[1]} zulu, ${category(w)}, ${text}`);
  },
  blockMenu(cs, x, y) {
    const m = this.map, a = m.marks.get(cs);
    if (!a) return;
    const strip = this.flight(cs), out = m.shows(a);
    popup(x, y, `${cs} ${a.type}`, [
      [out ? 'Hide the data block' : 'Show the data block', () => m.set(cs, { show: !out })],
      h('div.sides', { role: 'group', 'aria-label': 'Side of the data block' }, [7, 0, 1, 6, null, 2, 5, 4, 3].map(d => d === null ? h('i') : h('button', { type: 'button', 'aria-label': 'Data block to the ' + SIDES[d], onclick: () => { m.set(cs, { dir: d, at: null, show: true }); document.querySelector('.popup')?.remove(); } }, SIDES[d]))),
      m.placed_(cs) ? ['Put the data block back', () => m.back(cs)] : null, null,
      strip ? ['Show its strip', () => { this.select(cs); this.showStrips(true); this.setting(); this.el.rack.querySelector(`[data-cs="${CSS.escape(cs)}"]`)?.scrollIntoView({ block: 'nearest' }); }] : null,
    ].filter((v, i, l) => v || v === null && l[i + 1]));
  },
  /** The window in which the view is set up. */
  setting() {
    const p = this.p, m = this.map, E = this.el.look, on = this.wins.look?.state.open;
    if (!on || !m) return;
    const set = (k, v) => { p[k] = v; for (const a of m.marks.values()) a.spot = undefined; m.dirty = true; this.save(); this.report(); this.setting(); if (this.s) this.look_out(0); };
    const tick = (k, text) => h('label.check', h('input', { type: 'checkbox', 'data-key': 'cab-' + k, checked: !!p[k], onchange: e => set(k, e.target.checked) }), text);
    const slide = (k, text, min, max, step = 1) => h('label', h('span', text), h('input', { type: 'range', 'data-key': 'cab-' + k, min, max, step, value: p[k], oninput: e => { p[k] = +e.target.value; m.dirty = true; this.save(); this.report(); } }));
    const pick = (k, text, all) => h('label', h('span', text), h('select', { 'data-key': 'cab-' + k, onchange: e => set(k, /^\d+$/.test(e.target.value) ? +e.target.value : e.target.value) }, all.map(([v, t]) => h('option', { value: v, selected: v === p[k] }, t))));
    const tint = (k, text) => h('label', h('span', text), h('input', { type: 'color', 'data-key': 'cab-' + k, value: p[k], oninput: e => { p[k] = e.target.value; m.dirty = true; this.save(); } }));
    const go = (key, text, title, f) => h('button', { type: 'button', 'data-key': key, title, 'aria-label': title, onclick: f }, text);
    mount(E, JSON.stringify([p.photo, p.diagram, p.names, p.blocks, p.id, p.type, p.asks, p.parked, p.goes, p.dir, p.leader, p.apart, p.status, p.metar, p.lock, p.clear, m.none, this.s?.kind]), () => [
      h('div.row', go('cab-in', '+', 'Zoom in (+)', () => m.zoom(1.4)), go('cab-out', '−', 'Zoom out (−)', () => m.zoom(1 / 1.4)), go('cab-left', '⟲', 'Turn to the left (Shift and ←)', () => m.turn(-Math.PI / 12)), go('cab-right', '⟳', 'Turn to the right (Shift and →)', () => m.turn(Math.PI / 12)), go('cab-north', 'NORTH UP', 'North at the top', () => m.north()), go('cab-fit', 'FIT', 'Show the whole field (0)', () => m.reset())),
      h('fieldset', h('legend', 'Picture'), tick('photo', 'Aerial photograph'), slide('bright', 'Brightness', 20, 100), pick('diagram', 'Airport diagram', [['full', 'Full'], ['lines', 'Markings'], ['off', 'Off']]), tick('names', 'Names of taxiways'), tint('ground', 'Ground without photograph')),
      h('fieldset', h('legend', 'Data blocks'), tick('blocks', 'Show data blocks'), pick('id', 'First line', [['callsign', 'Callsign'], ['airline', 'Airline only'], ['none', 'Nothing']]), tick('type', 'Type, and altitude in flight'), tick('goes', 'Destination or gate'), tick('asks', 'What the pilot asked for'), tick('parked', 'Also for parked aircraft'),
        pick('dir', 'Side', SIDES.map((t, i) => [i, t])), pick('leader', 'Leader line', [0, 1, 2, 3, 4, 5].map(i => [i, i ? String(i) : 'None'])), tick('apart', 'Move apart where they overlap'), slide('text', 'Size', 9, 22), tint('ink', 'Color')),
      h('fieldset', h('legend', 'Aircraft'), slide('size', 'Smallest size', .7, 2, .1), tint('plane', 'Color')),
      h('fieldset', h('legend', 'Status line'), pick('status', 'Place', [['top', 'Top'], ['bottom', 'Bottom'], ['off', 'Off']]), tick('metar', 'Whole weather report'), slide('statusText', 'Size', 10, 24)),
      h('fieldset', h('legend', 'Other'), tick('lock', 'Mouse does not move the view'), this.s?.kind === 'practice' ? tick('clear', 'Unlimited visibility (practice)') : null, h('button', { type: 'button', 'data-key': 'cab-default', onclick: () => { Object.assign(p, structuredClone(CAB)); this.setting(); m.reset(); set('photo', true); } }, 'Set back')),
      h('p.hint_', 'Drag a data block to move it. Click an aircraft to select it, again to hide its block. Wheel: zoom. Shift and wheel: turn. 1 to 9: side of the blocks. / and 0 to 5: leader length.'),
      m.none ? h('p.hint_', 'There is no photograph of this airport.') : h('p.hint_', 'Photograph: USDA NAIP, from the USGS. Not for navigation.'),
      m.drawn ? null : h('p.hint_.warn', 'The taxiways and stands of this airport are made up for the simulation. They are drawn over the photograph and do not match it.')]);
  },
};
