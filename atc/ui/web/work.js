// The displays that a controller works with. One Desk shows one position.
// It has what a controller has: the flight strips, the airport or the radar,
// the radio and the telephone. Instructions are spoken; the buttons are for
// what is done by hand.

import { api, app, attempt, confirmed, dialog, h, mount, note, span, words, capital, zulu } from './core.js';
import { Radio } from './radio.js';
import { Surface } from './surface.js';
import { Scope } from './scope.js';

const ground = f => f.ground || '';
const RATES = [[0, '❚❚', 'Pause'], [1, '1×', 'Real time'], [2, '2×', 'Twice as fast'], [4, '4×', 'Four times as fast'], [8, '8×', 'Eight times as fast']];

export class Desk {
  constructor(root, id) {
    this.id = id;
    this.enroute = !!app.field.airspace?.enroute;
    this.kind = this.enroute ? 'approach' : app.field.positions.find(p => p.id === id).kind; // both are radar positions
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
      bar: h('header.bar'), rack: h('aside.rack', { 'aria-label': 'Flight strips' }),
      desk: h('div.desk-alerts'), captions: h('ol.captions', { role: 'log', 'aria-label': 'What is said on the radio' }), display: h('section.display'), status: h('div.status'),
    };
    E.key = h('button.ptt', { type: 'button', 'data-key': 'ptt', 'aria-pressed': 'false',
      onpointerdown: e => { if (e.button === 0) { e.currentTarget.setPointerCapture(e.pointerId); this.press('pointer'); } },
      onpointerup: () => this.release(), onpointercancel: () => this.release() }, 'Hold to talk', h('small', 'or the space bar'));
    E.line = h('b.line');
    E.heard = h('p.heard', { role: 'status' });
    E.voices = h('input', { type: 'checkbox', 'data-key': 'voices', checked: this.radio.voices, onchange: e => this.radio.setVoices(e.target.checked) });
    const talk = h('div.talk', E.key, h('div.said', E.line, E.heard), h('label.voices', E.voices, 'Pilot voices'));
    const radio = h('section.radio', { 'aria-label': 'Radio' }, E.captions, talk);
    root.replaceChildren(h('div.desk.' + this.kind, E.bar, h('main', h('div.left', E.status, E.display, radio), h('div.right', E.desk, E.rack))));
    const f = app.field;
    if (this.kind === 'ground' || this.kind === 'tower') {
      this.map = new Surface(f, { select: cs => this.select(cs), pad: this.kind === 'tower' ? { left: 20, right: 330, top: 40, bottom: 24 } : undefined });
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
    const sc = this.scope = new Scope(app.field, chart, { small, range: small ? 11 : this.enroute ? 110 : 42, select: cs => this.select(cs),
      zoomed: nm => { if (this.rangeLabel) this.rangeLabel.textContent = Math.round(nm) + ' NM'; } });
    if (small) {
      this.el.display.append(h('div.inset', { 'aria-label': 'Radar repeater' }, sc.canvas, h('span.inset-title', 'Radar ', this.rangeLabel = h('span', '11 NM'))));
    } else {
      this.rangeLabel = h('span.range', (this.enroute ? 110 : 42) + ' NM');
      const maps = h('div.maps', { hidden: true });
      const names = { J_NORTH: 'Sector, north flow', J_SOUTH: 'Sector, south flow', J_BDRYS: 'Boundaries', P_MVA: 'Minimum vectoring altitudes', P_WATER: 'Water', P_ARPT: 'Airports', 'V-ROUTE': 'Low airways', P_SUA: 'Special use airspace', J_IR: 'Military routes' };
      const toggle = async (m, on) => { const l = on ? await attempt(() => api('map', { id: m.id })) : null; sc.setMap(m.id, l); };
      const shown = this.enroute ? chart.maps : chart.maps.filter(m => names[m.label]), on = m => this.enroute ? m.on : m.label === 'J_BDRYS';
      const view = (key, text) => h('label', h('input', { type: 'checkbox', checked: sc.show[key], onchange: e => { sc.show[key] = e.target.checked; sc.dirty = true; } }), text);
      maps.append(h('fieldset', h('legend', 'Video maps'), shown.map(m => h('label', h('input', { type: 'checkbox', checked: on(m), onchange: e => toggle(m, e.target.checked) }), names[m.label] || m.label))),
        h('fieldset', h('legend', 'Show'), view('rings', 'Range rings'), view('finals', 'Final approach courses'), view('fixes', 'Fixes'), view('trails', 'Position history'),
          h('label', 'Prediction ', h('select', { onchange: e => { sc.show.lines = +e.target.value; sc.dirty = true; } }, [[0, 'off'], [1, '1 minute'], [2, '2 minutes'], [4, '4 minutes']].map(([v, t]) => h('option', { value: String(v), selected: v === 1 }, t))))));
      const button = h('button', { type: 'button', 'aria-expanded': 'false', onclick: () => { maps.hidden = !maps.hidden; button.setAttribute('aria-expanded', String(!maps.hidden)); } }, 'Maps');
      const step = by => { const r = [6, 10, 15, 20, 30, 42, 60, 80, ...(this.enroute ? [110, 150, 200] : [])], now = sc.miles(); sc.setRange(by < 0 ? [...r].reverse().find(x => x < now - 1) || 6 : r.find(x => x > now + 1) || r.at(-1)); sc.touched = true; };
      this.el.display.append(sc.canvas, this.tools(sc, () => step(-1), () => step(1), () => sc.reset(), this.rangeLabel, button), maps);
      for (const m of shown.filter(on)) toggle(m, true);
    }
    this.update();
  }

  // --- State -------------------------------------------------------------

  select(cs) {
    if (this.selected === cs) return;
    this.selected = cs;
    this.update();
  }
  update() {
    if (this.gone || !this.s) return;
    const s = this.s, now = new Date(s.now).getTime();
    this.nowMs = now;
    if (this.selected && !this.flight(this.selected) && !this.target(this.selected)) this.selected = null;
    this.header(); this.fieldStatus(); this.desk(); this.rack(); this.captions(); this.talking();
    const interval = app.state.rate ? 1000 / app.state.rate : 0;
    if (this.map) {
      const wants = new Map(s.flights.filter(f => this.needs(f)).map(f => [f.cs, this.needs(f)]));
      this.map.update(s.surface, { closed: s.closed.map(c => c.name), runways: s.runways, selected: this.selected, wants }, Math.max(interval, 200));
    }
    if (this.scope) {
      const use = s.runways.flatMap(r => r.use);
      this.scope.update(s.targets, { selected: this.selected, use, storms: s.storms }, s.now);
    }
    for (const el of document.querySelectorAll('[data-since]')) el.textContent = span((now - +el.dataset.since) / 1000);
    if (this.mine && app.state.voice?.listens) this.radio.open().catch(() => {});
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
    const tabs = s.positions.filter(p => p.kind !== 'center' || this.enroute);
    const alerts = Object.fromEntries(tabs.map(p => [p.id, this.alerts(p)]));
    mount(this.el.bar, JSON.stringify([tabs.map(p => [p.mine, p.into, p.who, alerts[p.id]]), this.id, zulu(s.now, true), rate, w, s.flow, Math.floor(left / 60), app.state.trouble]), () => [
      h('nav.tabs', { 'aria-label': 'Positions' }, tabs.map((p, i) => h('a' + (p.id === this.id ? '.on' : '') + (p.mine ? '.mine' : ''), { href: '#/work/' + p.id, 'data-key': 'tab' + p.id, 'aria-current': p.id === this.id ? 'page' : undefined, title: `${p.name}${p.freq ? ' ' + p.freq : ''}: ${p.into ? 'combined with ' + this.name(p.into) : p.who} (Alt+${i + 1})` },
        h('b', { delivery: 'DEL', ground: 'GND', tower: 'TWR', approach: 'APP', center: 'CTR' }[p.kind]), alerts[p.id] ? h('span.count', { 'aria-label': alerts[p.id] + ' waiting' }, alerts[p.id]) : null, h('small', p.mine ? 'You' : p.who || '')))),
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
    if (p.kind === 'approach' || this.enroute) n += this.s.offered.length;
    return n;
  }
  fieldStatus() {
    const s = this.s, soon = r => s.flights.filter(f => f.phase === 'final' && r.use.includes(f.rwy) || f.phase === 'final' && r.id.split('/').includes(f.rwy)).sort((a, b) => a.seconds - b.seconds)[0];
    if (this.kind === 'delivery' || this.kind === 'approach') {
      const dep = this.kind === 'delivery' ? s.positions.find(p => p.kind === 'approach')?.freq : null;
      mount(this.el.status, this.pos.who + this.mine + s.weather.metar, () => [this.who(), dep ? h('div.pos', h('b', 'Departure frequency'), h('span', dep)) : null, h('p.metar', s.weather.metar || '')]);
      return;
    }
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
    const voice = app.state.voice || {};
    if (this.line && !calls.some(c => c.id === this.line)) this.line = 0;
    mount(this.el.desk, JSON.stringify([calls, hos, offered, rel, mis, mine, cap, app.state.trouble, !app.state.rate, voice, this.line]), () => [
      voice.loading ? h('p.card', 'Speech is loading. The microphone works in a moment.') : null,
      mine && !voice.loading && !voice.listens ? h('p.card.bad', h('b', 'You cannot talk yet: '), capital(voice.why || 'speech recognition is not installed') + '.') : null,
      app.state.rate ? null : h('div.card', h('p', 'The clock is stopped.'), h('button.main', { type: 'button', 'data-key': 'run', onclick: () => attempt(() => api('rate', { rate: 1 })) }, 'Run')),
      app.state.trouble ? h('p.card.bad', app.state.trouble) : null,
      cap ? h('div.card', h('p', 'You may take over this position.'), h('button.main', { type: 'button', 'data-key': 'takeover', onclick: () => this.takeOver() }, 'Take the briefing')) : null,
      rel.map(r => h('div.card', h('p', `${this.name(r.position)}: a relief briefing is under way.`), h('button.main', { type: 'button', onclick: () => this.brief(r.id) }, 'Go on with it'))),
      mis.map(f => h('p.card.' + (f.severity === 'major' ? 'bad' : 'warn'), h('b', capital(f.severity) + ': '), f.text)),
      hos.map(x => h('div.card', h('p', h('b', x.callsign), ` is handed to you by ${this.name(x.from)}.`), mine ? h('div.row', h('button.main', { type: 'button', 'data-key': 'ho' + x.id, onclick: () => this.act({ kind: 'accept', callsign: x.callsign }) }, 'Accept'), h('button', { type: 'button', onclick: () => this.act({ kind: 'reject', callsign: x.callsign, text: 'unable' }) }, 'Refuse')) : null)),
      offered.map(cs => h('div.card', h('p', h('b', cs), this.enroute ? ' is handed to you by another sector.' : ' is handed to you by the center.'), mine ? h('button.main', { type: 'button', 'data-key': 'of' + cs, onclick: () => this.act({ kind: 'accept', callsign: cs }) }, 'Accept') : null)),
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
    const bays = this.bays(), key = f => [f.cs, f.rwy, f.sq, f.alt, f.stand, f.wants, f.wants_at, f.landing, f.phase, f.ground, f.miles && Math.round(f.miles * 2), f.taxi, f.grants, f.awaits, f.holds, f.confirmed, f.cleared, f.pending, f.lost, f.readback === 'incorrect', f.assigned_ft, f.assigned_heading, f.expect, f.offered, f.handoff, f.mine, f.exit, f.ours, f.departure];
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
      this.kind === 'delivery' || this.here.some(id => this.kindOf(id) === 'delivery') && f.dep && !f.confirmed ? h('span.route', [f.to_name, f.route?.startsWith(f.sid || ' ') ? f.route : [f.sid, f.route].filter(Boolean).join(' ') || 'direct'].filter(Boolean).join(' · ')) : null,
      h('span.state', h('span', where), tag ? h('em' + (tag[0] ? '.' + tag[0] : ''), tag[1], need && f.wants_at ? [' ', h('time', { 'data-since': new Date(f.wants_at).getTime() }, '')] : null) : null));
  }
  radarStrip(t) {
    const strip = this.radarFace(t);
    // Offering a departure to the center is done at the scope, not by voice.
    if (!t.departure || t.cs !== this.selected || !this.mine || !t.ours) return strip;
    return h('div.with-action', strip, h('button', { type: 'button', 'data-key': 'ho' + t.cs, disabled: !!t.handoff, onclick: () => this.act({ kind: 'handoff', callsign: t.cs, to: 'CENTER' }) }, t.handoff ? 'Offered to the center' : 'Hand off to the center'));
  }
  radarFace(t) {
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
    this.radio.hear(said, ch => this.mine && at.includes(ch));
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
    E.line.textContent = call ? 'Telephone: ' + this.name(call.from === this.id ? call.to : call.from) + ended : `Radio${this.pos.freq ? ' ' + this.pos.freq : ''}`;
    const x = r.result;
    const text = r.state === 'listening' ? 'Transmitting…' : r.state === 'working' ? 'Listening to what you said…'
      : x ? (x.ok ? `Heard: “${x.heard}”` : `Say again: ${x.why}.${x.heard ? ` Heard: “${x.heard}”` : ''}`)
        : !this.mine ? (this.s.role === 'observer' ? 'Observers only listen.' : 'You do not work this position.')
          : voice.speaks ? 'Say the callsign, then the instruction.' : voice.listens ? 'Say the callsign, then the instruction. Pilots answer in the captions only.' : 'The microphone is not available.';
    if (E.heard.textContent !== text) E.heard.textContent = text;
    E.heard.classList.toggle('bad', !r.state && !!x && !x.ok);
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

  // --- The facility ------------------------------------------------------

  menu() {
    const s = this.s, others = s.positions.filter(p => p.kind !== 'center' || this.enroute);
    return dialog('Facility', close => {
      const act = async (a, text) => { if (await this.act(a)) { note(text, 'good'); close(); } };
      const rows = others.map(p => h('tr', h('th', p.name), h('td', p.freq), h('td', p.into ? 'combined with ' + this.name(p.into) : p.mine ? 'you' : p.who), h('td.row',
        p.mine && !p.into ? h('button', { type: 'button', onclick: () => act({ kind: 'reconfigure', changes: [{ position: p.id, staff: 'computer' }] }, p.name + ' is worked by the computer.') }, 'Give to the computer') : null,
        p.into ? h('button', { type: 'button', onclick: () => act({ kind: 'reconfigure', changes: [{ position: p.id, staff: 'computer' }] }, p.name + ' is open.') }, 'Split off') : null,
        !p.into && p.id !== this.id && p.kind !== 'approach' && this.kind !== 'approach' && (p.mine || p.who === 'Computer') && this.pos.mine && !this.pos.into ? h('button', { type: 'button', onclick: () => act({ kind: 'reconfigure', changes: [{ position: p.id, into: this.id }] }, `${p.name} is combined with ${this.pos.name}.`) }, 'Combine with ' + this.kind) : null)));
      const to = h('select', others.filter(p => !p.mine).map(p => h('option', { value: p.id }, p.name)));
      const topic = h('select', [['information', 'Information'], ['release', 'Release of a departure'], ['point_out', 'Point out'], ['runway', 'Crossing or change of runways'], ['spacing', 'Spacing between arrivals'], ['staffing', 'Staffing'], ['deviation', 'Possible deviation']].map(([v, t]) => h('option', { value: v }, t)));
      const names = [...s.runways.map(r => r.id), ...app.field.taxiways], place = h('select', names.map(n => h('option', { value: n }, (n.includes('/') ? 'Runway ' : 'Taxiway ') + n)));
      const why = h('select', ['Debris', 'Disabled aircraft', 'Wildlife', 'Maintenance', 'Snow and ice'].map(v => h('option', { value: v }, v)));
      return [h('h3', 'Positions'), h('table', h('tbody', rows)),
        h('h3', 'Telephone'), this.mine && to.options.length ? h('form.fields', { onsubmit: e => { e.preventDefault(); act({ kind: 'ring', from: this.id, to: to.value, topic: topic.value, callsign: this.selected || '', text: topic.selectedOptions[0].textContent }, 'It is ringing. Talk on the line once it is answered.'); } }, h('label', 'Call', to), h('label', 'About', topic), h('button.main', { type: 'submit' }, 'Ring')) : h('p.none', 'You can call from a position that you work, if somebody else works another.'),
        h('h3', 'Closures'), this.mine ? h('form.fields', { onsubmit: e => { e.preventDefault(); act({ kind: 'close', to: place.value, text: why.value }, place.selectedOptions[0].textContent + ' is closed.'); } }, h('label', 'Place', place), h('label', 'Reason', why), h('button', { type: 'submit' }, 'Close it')) : null,
        [...s.closed, ...s.runways.filter(r => r.closed).map(r => ({ name: r.id, why: r.closed }))].map(c => h('p.row', `${c.name}: ${c.why}`, this.mine ? h('button', { type: 'button', onclick: () => act({ kind: 'reopen', to: c.name }, c.name + ' is open again.') }, 'Reopen') : null)),
        h('h3', 'What to say'), h('ul.phrases', this.phrases().map(p => h('li', p))),
        h('h3', 'Keys'), h('p', 'Hold the space bar to talk. Alt+1 to Alt+4 change the position and Escape deselects. On a map the arrows move it, + and − zoom, 0 shows all of it.')];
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
    if (document.querySelector('dialog[open]')) return;
    const typing = e.target.matches?.('input[type=text],select,textarea');
    if (e.code === 'Space' && !typing && !e.ctrlKey && !e.altKey && !e.metaKey) {
      e.preventDefault(); // it is the key, also on a button that has the focus
      if (!e.repeat) this.press('key');
      return;
    }
    if (e.altKey && /^[1-4]$/.test(e.key)) { const p = this.s?.positions.filter(p => p.kind !== 'center' || this.enroute)[e.key - 1]; if (p) { e.preventDefault(); location.hash = '#/work/' + p.id; } }
    else if (e.key === 'Escape') { if (this.selected) this.select(null); else if (typing) e.target.blur(); }
  }
}
