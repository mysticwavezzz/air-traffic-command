// Flight strips: the bays of each position, what stands on a strip, and what is
// written on it by hand. Moving a strip or writing on it says nothing to anybody.

import { app, bare, h, mount, stand, words, zulu } from './core.js';

const ground = f => f.ground || '';

export const strips = {
  rack() {
    if (this.kind === 'approach') return;
    const notes = this.p.notes ||= {}, bays = this.bays().map(b => ({ ...b, list: this.sorted(b) }));
    const key = f => [f.cs, f.rwy, f.route, f.sq, f.alt, f.stand, f.slot, f.no_gate, f.wants, f.wants_at, f.landing, f.phase, f.ground, f.miles && Math.round(f.miles * 2), f.taxi, f.grants, f.awaits, f.holds, f.confirmed, f.cleared, f.pending, f.lost, f.readback, notes[f.cs]];
    if (this.editing) return; // somebody writes on a strip
    const typed = this.el.detail.contains(document.activeElement) && document.activeElement.dataset.key, at = typed && document.activeElement.selectionStart;
    if (this.kind === 'delivery') { this.detail(); if (typed && document.activeElement.dataset?.key !== typed) { const e = this.el.detail.querySelector(`[data-key="${typed}"]`); e?.focus({ preventScroll: true }); try { if (at != null) e.setSelectionRange(at, at); } catch { /* it has no text */ } } }
    mount(this.el.rack, JSON.stringify([bays.map(b => [b.name, b.list.map(key)]), this.selected]), () => bays.map(b => h('section.bay' + (b.list.length ? '' : '.none'), { 'aria-label': b.name, ondragover: e => { if (this.carried) e.preventDefault(); }, ondrop: e => this.dropped(e, b) },
      h('h2', b.name, h('span', b.list.length || '')), h('div.strips', b.list.length ? b.list.map(f => this.strip(f, b)) : this.kind === 'delivery' ? h('p', b.none) : null))));
  },
  /** The order in a bay: as somebody has put the strips, then as they came. */
  sorted(b) {
    const order = this.p.order?.[b.name] || [];
    return [...b.list.filter(f => order.includes(f.cs)).sort((x, y) => order.indexOf(x.cs) - order.indexOf(y.cs)), ...b.list.filter(f => !order.includes(f.cs))];
  },
  reorder(b, cs, to) {
    const list = this.sorted(b).map(f => f.cs).filter(x => x !== cs);
    list.splice(Math.max(0, to), 0, cs);
    (this.p.order ||= {})[b.name] = list;
    this.save(); this.rack();
  },
  dropped(e, b) {
    const cs = this.carried;
    this.carried = null;
    if (!cs || !b.list.some(f => f.cs === cs)) return; // it goes to another bay when it gets there
    e.preventDefault();
    const all = [...e.currentTarget.querySelectorAll('.strip')].filter(x => x.dataset.cs !== cs);
    this.reorder(b, cs, all.filter(x => { const r = x.getBoundingClientRect(); return e.clientY > r.top + r.height / 2; }).length);
  },
  bays() {
    const fs = this.s.flights, here = f => this.here.includes(f.owner), by = (list, k) => list.sort((a, b) => k(a) < k(b) ? -1 : k(a) > k(b) ? 1 : a.cs < b.cs ? -1 : 1);
    const wait = f => f.wants_at || 'z', ramp = f => ['at_stand', 'pushing', 'pushed'].includes(ground(f));
    if (this.kind === 'delivery') return [
      { name: 'Requesting clearance', none: 'Nobody waits for a clearance.', list: by(fs.filter(f => here(f) && f.dep && !f.cleared && f.wants), wait) },
      { name: 'Awaiting readback', none: 'No readback to confirm.', list: by(fs.filter(f => here(f) && f.dep && f.cleared), f => f.told_at) },
      { name: 'Filed', none: 'No more flights are filed.', list: by(fs.filter(f => here(f) && f.dep && !f.cleared && !f.wants), f => f.ready || '') },
      { name: 'Transferred to ground', none: 'None yet.', list: by(fs.filter(f => !here(f) && f.dep && ['at_stand', 'pushing', 'pushed'].includes(ground(f))), f => f.cs) },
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
  },
  kindOf(id) { return this.s.positions.find(p => p.id === id)?.kind; },
  strip(f, bay) {
    const need = this.needs(f), on = f.cs === this.selected, note_ = this.p.notes[f.cs] || [], del = this.kind === 'delivery';
    const where = { at_stand: f.stand || 'gate', pushing: 'pushing', pushed: 'pushed', taxiing: f.taxi?.length ? f.taxi.join(' ') : 'taxiing', holding_short: 'short ' + (f.holds || f.rwy), lined_up: 'on ' + f.rwy, takeoff_roll: 'rolling', landing_roll: 'landing', clear_of_runway: 'clear', stopped: 'stopped' }[f.ground]
      || (f.phase === 'final' ? f.miles.toFixed(1) + ' NM' : words(f.phase));
    const tag = f.lost ? ['bad', 'NORDO'] : need ? ['warn', need === 'readback' ? 'readback?' : need + '?'] : f.pending ? ['', '→ ' + this.name(f.pending).replace(/^Richmond /, '')] : f.landing && f.phase === 'final' ? ['good', '✓ to land'] : f.grants?.length ? ['good', '✓ ' + f.grants.join(', ')] : del && f.cleared ? ['good', '✓ cleared'] : null;
    const write = i => e => {
      const cell = e.currentTarget, x = h('input', { type: 'text', maxlength: 6, value: note_[i] || '', 'aria-label': `Box ${i + 1} on the strip of ${f.cs}` });
      const done = () => { if (!this.editing) return; this.editing = false; const v = [...(this.p.notes[f.cs] || [])]; v[i] = x.value.trim().toUpperCase(); this.p.notes[f.cs] = v; for (const cs of Object.keys(this.p.notes)) if (!this.flight(cs)) delete this.p.notes[cs]; this.save(); this.rack(); };
      e.stopPropagation();
      this.editing = true; x.addEventListener('blur', done); x.addEventListener('keydown', k => { k.stopPropagation(); if (k.key === 'Enter' || k.key === 'Escape') x.blur(); });
      cell.replaceChildren(x); x.focus();
    };
    const id = h('button.id', { type: 'button', 'data-key': 's' + f.cs, 'aria-pressed': String(on), title: `“${f.said}”`, onclick: () => this.select(on && del ? null : f.cs), onkeydown: e => { if (e.altKey && /^Arrow(Up|Down)$/.test(e.key)) { e.preventDefault(); this.reorder(bay, f.cs, this.sorted(bay).findIndex(x => x.cs === f.cs) + (e.key === 'ArrowUp' ? -1 : 1)); } } },
      h('b', (del ? '' : f.dep ? '▲' : '▼') + f.cs), f.types ? h('i.types', { title: 'Receives voice, answers in writing' }, '/r') : null, h('small', f.type + (f.cwt ? '/' + f.cwt : ''), f.dep && this.s.atis ? h('i.letter' + (f.atis && f.atis !== this.s.atis.letter ? '.old' : ''), { title: f.atis ? `It said it has information ${f.atis}${f.atis !== this.s.atis.letter ? `; ${this.s.atis.letter} is current` : ''}` : 'It has not said which information it has' }, f.atis || '–') : null));
    const boxes = n => h('span.notes', Array.from({ length: n }, (_, i) => h('button', { type: 'button', 'aria-label': `Box ${i + 1}: ${note_[i] || 'empty'}`, title: 'Write on the strip', onclick: write(i) }, note_[i] || '')));
    const state = h('span.state', h('span', where), tag ? h('em' + (tag[0] ? '.' + tag[0] : ''), tag[1], need && f.wants_at ? [' ', h('time', { 'data-since': new Date(f.wants_at).getTime() }, '')] : null) : null);
    const alts = [f.alt, f.cruise].map(a => a ? String(a / 100).padStart(3, '0') : '---');
    const frame = { 'data-cs': f.cs, draggable: 'true', ondragstart: e => { this.carried = f.cs; e.dataTransfer.effectAllowed = 'move'; e.dataTransfer.setData('text/plain', f.cs); }, ondragend: () => { this.carried = null; } };
    const kind = 'div.strip.' + (f.dep ? 'dep' : 'arr') + (on ? '.on' : '') + (need ? '.asks' : '');
    if (del) return h(kind, frame, id,
      h('span.col', h('b', f.sq || '----'), h('small' + (f.slot ? '.edct' : ''), f.slot ? 'E' + zulu(f.slot).replace(':', '') : f.ready ? 'P' + zulu(f.ready).replace(':', '') : 'P----'), h('small', alts[1])),
      h('span.col', h('b', bare(f.from) || bare(app.field.id)), h('small', 'RWY'), h('small', f.rwy || '--')),
      h('span.way', h('b', f.plan ? [f.plan.sid, f.plan.route].filter(Boolean).join(' ') || 'DIRECT' : f.route?.startsWith(f.sid || ' ') ? f.route : [f.sid, f.route].filter(Boolean).join(' ') || 'DIRECT'), h('b.to', bare(f.to))), boxes(6), state);
    return h(kind, frame, id,
      h('span', h('b', f.dep ? f.sq || '----' : bare(f.from)), h('small', f.dep ? alts.join('/') : 'from')),
      h('span', h('b', f.dep ? bare(f.to) : stand(f.stand) || '–'), f.slot && f.dep ? h('small.edct', { title: 'It may take off from five minutes before until five minutes after this time' }, 'EDCT ' + zulu(f.slot).replace(':', '')) : h('small', f.dep ? f.sid || f.exit || 'direct' : f.no_gate ? 'occupied' : 'stand')),
      h('span.rw', h('b', f.rwy || '–')), boxes(3), state);
  },
  /** Beside the strips of clearance delivery: the whole flight plan, and what
   *  the clearance says, in the order it is read. Filed and assigned values
   *  are told apart. */
  detail() {
    const s = this.s, f = this.selected && this.flight(this.selected), b = this.brief_(), dep = s.positions.find(p => p.kind === 'approach'), gnd = s.positions.find(p => p.kind === 'ground');
    mount(this.el.detail, JSON.stringify([f && [f.cs, f.cleared, f.confirmed, f.wants, f.readback, f.told, f.owner, f.ground, f.lost, f.sq, f.alt], b, s.weather.metar, s.atis?.letter, dep?.freq, gnd?.freq, f?.plan, f?.plan && (this.drafts(f.cs).rules || ''), this.mine]), () => {
      const line = (k, v, sub, hot) => h('div' + (hot ? '.hot' : ''), h('dt', k), h('dd', v || 'unknown', sub ? h('small', sub) : null));
      const find = s.flights.some(f => f.plan) ? this.finder() : null, field = [h('h3', 'Field'), h('dl', b.atis ? line('Information', b.atis) : null, line('Runway', b.use || 'none'), line('Wind', b.wind), line('Altimeter', b.qnh)), h('p.metar', s.weather.fallback ? app.state.lesson ? 'Calm and clear, for this exercise.' : 'No report for this time.' : s.weather.metar)];
      if (!f) return [find, h('div.empty', h('b', 'No strip selected'), h('p', 'Select a strip to see its flight plan and what its clearance says.')), field];
      if (f.plan) return [find, this.editor(f, line, field)];
      const given = f.cleared, at = f.confirmed || f.owner && this.kindOf(f.owner) !== 'delivery' ? 4 : f.cleared ? 3 : f.wants ? 2 : 1;
      return [h('header', h('h2', f.cs), h('span', `“${f.said}”`), f.types ? h('i.types', { title: 'Receives voice, answers in writing' }, '/r') : null), h('p.type', `${f.type}${f.cwt ? ', category ' + f.cwt : ''}${f.stand ? ' · ' + f.stand : ''}`),
        h('ol.steps', ['Filed', 'Requested', 'Cleared', 'Confirmed'].map((t, i) => h('li' + (i + 1 < at || at === 4 ? '.done' : i + 1 === at ? '.now' : ''), t))),
        h('h3', given ? 'Clearance issued' : 'Clearance to read'), h('dl.craft', line('Cleared to', f.to_name || bare(f.to), bare(f.to)), line('Route', f.sid ? f.sid : 'as filed', f.sid ? 'then as filed' : ''), line('Altitude', f.alt ? f.alt.toLocaleString('en-US') + ' ft' : '', 'initial'), line('Frequency', dep?.freq, 'departure'), line('Squawk', f.sq, '', true)),
        f.cleared && !f.confirmed ? h('p.flag', 'Check the readback and confirm or correct it, then send to ground ' + (gnd?.freq || '')) : f.lost ? h('p.flag.bad', 'No radio contact') : null,
        h('h3', 'Flight plan as filed'), h('p.filed', f.route || 'direct'), h('dl', line('Cruise', f.cruise ? 'FL' + String(f.cruise / 100).padStart(3, '0') : '', 'filed'), line('Exit', f.exit || 'none'), line('Proposed', f.ready ? zulu(f.ready) + 'Z' : '')),
        f.told ? [h('h3', 'Last said'), h('p.told', f.told)] : null, field];
    });
  },
};
