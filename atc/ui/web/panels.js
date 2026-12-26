// What the windows show: the weather, the runways, lists of aircraft and the
// flight plan of the one that is selected.

import { app, bare, doubts, h, mount, words, zulu } from './core.js';

const FL = ft => ft == null ? 'XXX' : String(Math.round(ft / 100)).padStart(3, '0');

export const panels = {
  /** The runways in use, the wind and the altimeter, as they fit in a line. */
  brief_() {
    const s = this.s, w = s.weather, alt = /\bA(\d\d)(\d\d)\b/.exec(w.metar || ''), m = /^(\S+) at (\d+)(?:.*?gust\w*\s*(\d+))?/i.exec(s.wind || '');
    return { atis: s.atis?.letter || '', use: [...new Set(s.runways.flatMap(r => r.use))].join(' '), qnh: alt ? alt[1] + '.' + alt[2] : '29.92', wind: w.fallback ? 'CALM' : m ? `${m[1]}/${m[2].padStart(2, '0')}${m[3] ? 'G' + m[3] : ''}` : (s.wind || 'calm').toUpperCase() };
  },
  simple() {
    if (!this.s || this.gone) return;
    const s = this.s, w = s.weather, E = this.el, b = this.brief_(), on = id => this.wins[id]?.state.open || this.only === id;
    if (on('weather')) mount(E.weather, JSON.stringify([w, s.wind, s.atis?.letter, s.atis?.at, !!app.state.voice?.speaks]), () => [s.atis ? h('section.atis', h('header', h('b', { title: 'Information on the air' }, s.atis.letter), h('span', `ATIS, recorded ${zulu(s.atis.at)}Z`), app.state.voice?.speaks ? h('button.quiet', { type: 'button', 'data-key': 'atis', onclick: () => this.radio?.broadcast(s.atis) }, 'Listen') : null),
      h('p', s.atis.text), s.atis.made_up ? h('p.none', 'There is no real observation for this time; the weather is made up.') : null,
      (s.letters || []).length ? h('details', h('summary', 'Earlier'), h('ul', s.letters.map(l => h('li', { title: l.text }, h('b', l.letter), ` ${zulu(l.at)}Z, ${l.why === 'first' ? 'at the start' : l.why === 'runways' ? 'other runways before' : l.why}`)))) : null) : null, h('p.metar', w.fallback ? 'No report for this time. Calm and clear weather is made up.' : w.metar),
      h('dl', [['Wind', w.fallback ? 'calm' : s.wind], ['Altimeter', b.qnh], ['Visibility', (w.visibility_sm || 10) + ' SM'], ['Ceiling', w.ceiling_ft ? w.ceiling_ft.toLocaleString('en-US') + ' ft' : 'none'], ['Runways', b.use || 'none']].map(([k, v]) => h('div', h('dt', k), h('dd', v))))]);
    this.pushKey?.setAttribute('aria-pressed', String(!!s.push_control));
    if (on('field')) this.runways(E.field);
    if (on('status')) this.status(E.status, b);
    if (on('tower')) this.names(E.tower, `${bare(app.field.airport || app.field.id)} TOWER`, s.targets.filter(t => t.tower && !t.vfr).sort((x, y) => (x.final || 99) - (y.final || 99)).map(t => [t.cs, t.type.padEnd(4), t.departure ? 'DEP' : t.rwy || '']));
    if (on('departures')) this.names(E.departures, 'DEPARTURES', s.flights.filter(f => f.dep && f.phase === 'surface' && !['at_stand', ''].includes(f.ground || '')).map(f => [f.cs, f.sq || '----', (f.exit || bare(f.to)).slice(0, 5)]));
    if (on('list')) {
      const ts = s.targets.filter(t => !t.vfr && this.own(t)).sort((a, b) => a.cs < b.cs ? -1 : 1);
      mount(E.list, JSON.stringify([ts.map(t => [t.cs, t.assigned_ft, t.assigned_heading, t.direct, t.assigned_kt, t.cleared]), this.selected]), () => ts.length ? h('table', h('thead', h('tr', ['Flight', 'Type', 'To', 'Alt', 'Hdg', 'Kt'].map(t => h('th', t)))), h('tbody', ts.map(t => h('tr' + (t.cs === this.selected ? '.on' : ''),
        h('td', h('button.quiet', { type: 'button', 'data-key': 's' + t.cs, onclick: () => this.select(t.cs) }, (t.departure ? '↗ ' : '↘ ') + t.cs)), h('td', t.type), h('td', bare(t.to)), h('td', t.assigned_ft ? FL(t.assigned_ft) : ''), h('td', t.cleared ? 'APP' : t.assigned_heading ? String(t.assigned_heading).padStart(3, '0') : t.direct || ''), h('td', t.assigned_kt || ''))))) : h('p.none', 'You work nobody at the moment.'));
    }
    if (on('plan')) this.plan(E.plan);
  },
  /** A list as text on the display itself, no longer than it can be read. */
  names(el, title, rows) {
    const most = 7;
    mount(el, JSON.stringify([rows, this.selected]), () => [h('p', title), rows.length > most ? h('p', `MORE: ${most}/${rows.length}`) : null, rows.slice(0, most).map(([cs, ...more]) => h('button' + (cs === this.selected ? '.on' : ''), { type: 'button', 'data-key': 'n' + cs, onclick: () => { this.select(cs); this.scope?.locate(cs); } }, cs.padEnd(8) + more.join(' ')))]);
  },
  status(el, b) {
    const s = this.s, p = this.p, t = this.selected && this.target(this.selected), field = bare(app.field.airport || app.field.id);
    const pick = t && [`${t.cs} ${t.type}${t.cwt ? '/' + t.cwt : ''} ${t.squawk || ''}`, `${bare(t.from) || '---'}..${t.exit ? t.exit + '..' : ''}${bare(t.to) || '---'}`,
      [t.assigned_ft ? 'A' + FL(t.assigned_ft) : '', t.assigned_heading ? 'H' + String(t.assigned_heading).padStart(3, '0') : t.direct ? 'DCT ' + t.direct : '', t.assigned_kt ? 'S' + t.assigned_kt : '', t.cleared ? 'CLRD ' + (t.expect || 'APP') : t.expect ? 'EXP ' + t.expect : ''].filter(Boolean).join(' ') || 'NOTHING ASSIGNED'];
    const time = zulu(s.now, true).split(':');
    mount(el, JSON.stringify([time, b, s.unseen, p.low, p.high, p.ptl, s.storms.length, this.scope && Math.round(this.scope.miles()), pick]), () => this.enroute
      ? [h('p.big', time[0] + time[1] + ' ' + time[2]), h('p', `${this.id.replace('_', '')} ${b.qnh}${p.low || p.high < 600 ? `  LIM ${String(p.low).padStart(3, '0')}B${p.high}` : ''}`), s.unseen.length ? h('p', 'NO TRACK ' + s.unseen.join(' ')) : null, pick ? h('div.pick', pick.map(t => h('p', t))) : null]
      : [[h('i', '▼'), ' ', `${time[0]}${time[1]}/${time[2]} ${b.qnh}`], `${field} ${b.wind}  ${s.weather.visibility_sm && s.weather.visibility_sm < 10 ? s.weather.visibility_sm : 10}SM`, `RWY ${b.use || '--'}`, `${this.scope ? Math.round(this.scope.miles()) || p.range : ''}NM PTL: ${p.ptl || 'OFF'}`,
        `${String(p.low).padStart(3, '0')} ${p.high === 600 ? '999' : p.high} N`, s.storms.length ? 'WX PRECIP' : null, s.unseen.length ? 'NO TRACK ' + s.unseen.join(' ') : null].filter(Boolean).map(t => h('p', t)).concat(pick ? h('div.pick', pick.map(t => h('p', t))) : []));
  },
  plan(el) {
    const t = this.selected && this.target(this.selected);
    mount(el, JSON.stringify(t && [t.cs, t.squawk, t.assigned_ft, t.assigned_heading, t.assigned_kt, t.expect, t.direct, t.cleared, t.handoff, Math.round(t.alt / 100), Math.round(t.kt / 10), t.code, t.notes, t.state]), () => !t ? h('p.none', 'Select an aircraft.') : [
      h('p', h('b', t.cs), h('span', `${t.type}${t.cwt ? '/' + t.cwt : ''}`), h('span', (t.squawk || 'no code') + (t.code && t.squawk && t.code !== t.squawk ? ', sends ' + t.code : '')), h('span.said-as', `“${t.said}”${t.types ? ' /r: answers in writing' : ''}`)),
      doubts(t).length ? h('p.flag', doubts(t).join('. ')) : null,
      h('dl', [['Route', `${bare(t.from) || '?'} → ${t.exit ? t.exit + ' → ' : ''}${bare(t.to) || '?'}`], ['Cruise', t.cruise_ft ? FL(t.cruise_ft) : 'unknown'], ['Altitude', `${FL(t.alt)}${t.assigned_ft ? ', assigned ' + FL(t.assigned_ft) : ''}`], ['Heading', t.assigned_heading ? 'assigned ' + String(t.assigned_heading).padStart(3, '0') : t.direct ? 'direct ' + t.direct : 'own navigation'], ['Speed', `${t.kt}${t.assigned_kt ? ', assigned ' + t.assigned_kt : ''}`], ['Approach', t.cleared ? 'cleared ' + (t.expect || '') : t.expect ? 'expects ' + t.expect : '–']].map(([k, v]) => h('div', h('dt', k), h('dd', v))))]);
  },
  /** The runways as the tower sees them: who is on them, who comes, who waits. */
  /** Who comes to the airport, as far as tracks and flight plans tell: those
   *  on their way, those with approach, and those lined up with a runway. */
  coming() {
    const f = app.field, k = Math.cos(f.ref_lat * Math.PI / 180), home = f.airport || f.id, final = new Set(this.s.flights.filter(x => x.phase === 'final').map(x => x.cs));
    const all = this.s.targets.filter(t => !t.departure && !t.vfr && t.to && bare(t.to) === bare(home) && !final.has(t.cs)).map(t => { const nm = Math.hypot((t.lat - f.ref_lat) * 60, (t.lon - f.ref_lon) * 60 * k); return { cs: t.cs, type: t.type, rwy: t.rwy, nm, min: t.kt > 60 ? nm / t.kt * 60 : null, coast: t.state === 'coasting' }; }).sort((a, b) => a.nm - b.nm);
    return { near: all.filter(t => t.nm <= 30), far: all.filter(t => t.nm > 30) };
  },
  runways(el) {
    const s = this.s, far = 12, c = this.kind === 'tower' ? this.coming() : { near: [], far: [] };
    const line = [c.near, c.far].map(l => l.map(t => [t.cs, Math.round(t.nm), t.rwy, Math.round(t.min), t.coast]));
    const row = t => h('button' + (t.cs === this.selected ? '.on' : ''), { type: 'button', 'data-key': 'c' + t.cs, title: `${t.cs}, ${t.type || 'type unknown'}: ${Math.round(t.nm)} miles${t.min === null ? '' : ', about ' + Math.round(t.min) + ' minutes'}`, onclick: () => this.select(t.cs) }, `${t.cs.padEnd(8)}${(t.rwy || '--').padEnd(3)}${String(Math.round(t.nm)).padStart(4)}NM${t.min === null ? '' : String(Math.round(t.min)).padStart(4) + 'M'}${t.coast ? ' CST' : ''}`);
    const seq = this.kind !== 'tower' ? null : h('div.seq', [['WITH APPROACH', c.near], ['EXPECTED', c.far]].map(([name, l]) => h('div', h('small', name + (l.length ? '' : ': NONE')), l.slice(0, 6).map(row), l.length > 6 ? h('small', `AND ${l.length - 6} MORE`) : null)));
    const rows = s.runways.flatMap(r => (r.use.length ? r.use : [r.id.split('/')[0]]).map(end => ({ r, end,
      due: s.flights.filter(f => f.phase === 'final' && f.rwy === end).sort((a, b) => a.miles - b.miles),
      wait: s.flights.filter(f => f.dep && f.rwy === end && (f.awaits || f.ground === 'holding_short' || f.ground === 'lined_up')) })));
    mount(el, JSON.stringify([rows.map(({ r, end, due, wait }) => [end, r.closed, r.occupied, due.map(f => [f.cs, Math.round(f.miles * 5), f.landing]), wait.map(f => [f.cs, f.ground, f.grants])]), s.closed, s.releases_stopped, this.selected, line]), () => [
      rows.map(({ r, end, due, wait }) => h('div.rwy' + (r.closed ? '.closed' : r.occupied.length ? '.busy' : ''), h('b.end', end), h('div',
        h('p', h('span', r.closed ? '✕ CLOSED: ' + r.closed : r.occupied.length ? '■ ' + r.occupied.join(' ') : '□ CLEAR'), wait.length ? h('small', 'WAIT ' + wait.map(f => (f.ground === 'lined_up' ? 'LUAW ' : '') + f.cs).join(', ')) : null),
        h('div.final', { role: 'img', 'aria-label': due.length ? 'On final: ' + due.map(f => `${f.cs} ${f.miles.toFixed(1)} miles`).join(', ') : 'Nobody on final' }, [0, 3, 6, 9, 12].map(n => h('i', { style: `left:${n / far * 100}%` }, n || '')),
          due.filter(f => f.miles <= far + 2).map((f, i) => h('span' + (f.landing ? '.ok' : '') + (f.cs === this.selected ? '.on' : '') + (i % 2 ? '.low' : ''), { style: `left:${Math.min(96, f.miles / far * 100)}%` }, f.cs + (f.landing ? '✓' : ''))))))),
      s.closed.map(c => h('p.shut', h('b', c.name), ' ✕ closed: ' + c.why)), s.releases_stopped ? h('p.shut', '✕ DEPARTURE RELEASES STOPPED') : null, seq]);
  },
};
