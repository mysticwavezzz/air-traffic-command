// The pages outside of a shift: saves, choosing a shift, the career, lessons,
// the library, news, sessions and reviews.

import { api, app, attempt, capital, confirmed, day, dialog, h, kindName, mount, note, sentence, when, words, zulu } from './core.js';
import { Surface } from './surface.js';
import { Scope } from './scope.js';

const NOTICE = 'Simulation only. Not for real-world ATC, flight planning or certification.';
const MODES = { virtual: ['Volunteer network', 'Study, pass checks and earn positions as a volunteer on a made-up network.'], professional: ['Professional', 'The career of an employee at a made-up agency, with trainers, reviews and currency.'], sandbox: ['Sandbox', 'Every position is open and nothing counts.'] };

async function busy(text, f) {
  const el = h('div.cover', { role: 'alert' }, h('p', text));
  document.body.append(el);
  try { return await attempt(f); } finally { el.remove(); }
}

/** The list of saves. */
export class Start {
  constructor(root) {
    this.body = h('div.saves');
    const name = h('input', { type: 'text', maxlength: 60, required: true, placeholder: 'My tower' }), mode = Object.entries(MODES).map(([id, [t, d]], i) => h('label.mode', h('input', { type: 'radio', name: 'mode', value: id, checked: i === 2 }), h('b', t), h('span', d)));
    root.replaceChildren(h('main.start', h('header', h('h1', 'Air Traffic Command'), h('p', 'Work clearance delivery, ground, tower and approach at Richmond, Virginia, in a simulation that runs on this computer alone.')),
      h('div.cols', h('section', h('h2', 'Go on'), this.body),
        h('form', { onsubmit: e => { e.preventDefault(); busy('Building the world…', () => api('create', { name: name.value, mode: e.target.elements.mode.value })); } }, h('h2', 'Start new'), h('label', 'Name', name), h('fieldset', h('legend', 'Mode'), mode), h('button.main', { type: 'submit' }, 'Create'))),
      h('footer', NOTICE, ' It is not connected with any real agency, airline or network. All people and events in it are made up.')));
    this.load();
  }
  async load() {
    const ss = await attempt(() => api('saves'));
    if (!ss) return;
    this.body.replaceChildren(...(ss.length ? ss.map(s => h('button.save', { type: 'button', onclick: () => this.open(s.id) }, h('b', s.name), h('span', MODES[s.mode]?.[0] || s.mode), h('small', 'played ' + new Date(s.updated).toLocaleString()))) : [h('p.none', 'There are no saves yet.')]));
  }
  open(id) { busy('Opening…', () => api('open', { id })); }
  close() {}
}

const PAGES = [['work', 'Shifts'], ['career', 'Career'], ['lessons', 'Lessons'], ['library', 'Library'], ['news', 'News'], ['messages', 'Messages'], ['airport', 'Airport'], ['sessions', 'Sessions'], ['reviews', 'Reviews']];

export class Office {
  constructor(root, page, item) {
    this.page = PAGES.some(p => p[0] === page) ? page : 'work';
    this.item = item;
    this.views = [];
    this.nav = h('nav', { 'aria-label': 'Pages' }); this.top = h('div.save-name'); this.body = h('main', { tabindex: -1 });
    root.replaceChildren(h('div.office-grid', h('header', h('b', 'Air Traffic Command'), this.top), this.nav, this.body, h('footer', NOTICE)));
    this.seen = -1;
    this.listener = () => { if (app.state.office !== this.seen) { this.seen = app.state.office; this.load(); } };
    app.listeners.add(this.listener);
    this.listener();
  }
  close() { this.gone = true; app.listeners.delete(this.listener); this.views.forEach(v => v.close()); }
  async load() {
    const o = await attempt(() => api('office'));
    if (!o || this.gone) return;
    for (const k of ['ladder', 'training', 'lessons', 'access', 'offers', 'inbox', 'bulletin', 'roster', 'flights', 'sessions', 'cases', 'bookmarks']) o[k] ||= [];
    this.o = o;
    mount(this.nav, JSON.stringify([this.page, o.unread, o.cases.filter(c => c.state === 'awaiting_report').length]), () => PAGES.map(([id, t]) => h('a' + (id === this.page ? '.on' : ''), { href: '#/office/' + id, 'data-key': id, 'aria-current': id === this.page ? 'page' : undefined }, t, id === 'messages' && o.unread ? h('span.count', o.unread) : null, id === 'reviews' && o.cases.some(c => c.state === 'awaiting_report') ? h('span.count', '!') : null)));
    mount(this.top, JSON.stringify([o.name, o.now, !!app.state.shift]), () => [h('span', o.name), h('time', when(o.now)), app.state.shift ? h('a.button', { href: '#/work' }, 'Back to the shift') : h('button', { type: 'button', onclick: () => attempt(() => api('close')) }, 'Close the save')]);
    const draw = { work: this.shifts, career: this.career, lessons: this.item ? this.lesson : this.lessons, library: this.library, news: this.news, messages: this.messages, airport: this.airport, sessions: this.item ? this.session : this.sessions, reviews: this.item ? this.review : this.reviews }[this.page];
    if (this.drawn && ['lessons', 'library', 'sessions'].includes(this.page) && this.item !== undefined) return; // it has a state of its own
    if (this.drawn && this.page === 'library') return;
    this.drawn = true;
    const c = await draw.call(this, o);
    if (!this.gone && c) this.body.replaceChildren(...[c].flat(9).filter(Boolean));
  }

  shifts(o) {
    if (app.state.shift) return [h('h1', 'Shifts'), h('p', 'A shift is going on.'), h('a.button.main', { href: '#/work' }, 'Back to the shift')];
    if (o.pending) return [h('h1', 'Shifts'), h('p', `The ${o.pending.kind} ${o.pending.id} at ${o.pending.positions.join(', ')} from ${when(o.pending.start)} was saved in progress.`),
      h('div.row', h('button.main', { type: 'button', onclick: () => busy('Going back to where it was…', () => this.go('resume', {})) }, 'Go on with it'), h('button', { type: 'button', onclick: async () => { if (await confirmed('Drop the shift?', 'It will count neither for you nor against you.', 'Drop it')) attempt(() => api('abandon')); } }, 'Drop it'))];
    const f = this.form ||= { kind: o.mode === 'sandbox' ? 'practice' : 'shift', pos: new Set(), minutes: 60, rate: 20, relief: false, calm: false, below: o.mode === 'virtual', role: 'controller' };
    if (!f.pos.size) { const a = o.access.find(a => a.ok) || o.access[0]; f.pos.add(a.id); }
    const box = h('div');
    const draw = () => {
      const work = f.kind === 'shift', blocked = work && [...f.pos].some(id => !o.access.find(a => a.id === id).ok);
      mount(box, JSON.stringify([f.kind, [...f.pos], work, blocked]), () => h('form.begin', { onsubmit: e => { e.preventDefault(); this.begin(f, blocked); } },
        h('fieldset', h('legend', 'What'), [['shift', 'A shift in the world', 'Flights, weather and people go on from where the world is. It counts.'], ['practice', 'Practice', 'Made-up traffic at the rate you choose. It counts for nothing.']].map(([v, t, d]) => h('label.mode', h('input', { type: 'radio', name: 'kind', 'data-key': 'k' + v, checked: f.kind === v, onchange: () => { f.kind = v; draw(); } }), h('b', t), h('span', d)))),
        h('fieldset', h('legend', 'Positions you work'), o.access.map(a => h('label.mode', h('input', { type: 'checkbox', 'data-key': 'p' + a.id, checked: f.pos.has(a.id), onchange: e => { e.target.checked ? f.pos.add(a.id) : f.pos.size > 1 && f.pos.delete(a.id); draw(); } }), h('b', kindName[a.kind]), h('span', a.name + (work && !a.ok ? '. Not open to you: ' + a.why : work && a.training ? '. As a trainee, with a mentor' : ''))))),
        h('div.fields', h('label', 'Length', h('select', { onchange: e => f.minutes = +e.target.value }, [30, 60, 120, 240, 480].map(m => h('option', { value: m, selected: m === f.minutes }, m < 60 ? m + ' minutes' : m / 60 + (m === 60 ? ' hour' : ' hours'))))),
          work ? null : h('label', 'Flights an hour', h('select', { onchange: e => f.rate = +e.target.value }, [6, 10, 14, 20, 30, 40].map(r => h('option', { value: r, selected: r === f.rate }, r)))),
          h('label', 'You are', h('select', { onchange: e => f.role = e.target.value }, [['controller', 'the controller'], ['observer', 'an observer, who only watches'], ['instructor', 'an instructor'], ['supervisor', 'a supervisor']].map(([v, t]) => h('option', { value: v, selected: v === f.role }, t))))),
        h('label.check', h('input', { type: 'checkbox', checked: f.relief, onchange: e => f.relief = e.target.checked }), 'Take over from another controller with a briefing'),
        o.mode === 'professional' ? null : h('label.check', h('input', { type: 'checkbox', checked: f.below, onchange: e => f.below = e.target.checked }), 'Also work the positions below them; otherwise the computer does'),
        work ? null : h('label.check', h('input', { type: 'checkbox', checked: f.calm, onchange: e => f.calm = e.target.checked }), 'No weather'),
        blocked ? h('p.warn', 'You may not work this position yet. You can work it anyway, but the shift will not count.') : null,
        h('div.row', h('button.main', { type: 'submit' }, blocked ? 'Start without the qualification' : 'Start'))));
    };
    draw();
    return [h('h1', 'Shifts'), o.away?.text ? h('p.card', o.away.text) : null, h('div.cols', h('section', h('h2', 'Start one'), box),
      h('section', h('h2', 'Offered to you'), o.offers.length ? h('ul.list', o.offers.map(x => h('li', h('b', kindName[x.kind]), h('span', `${when(x.from)}, ${x.hours} h, ${x.traffic} flights. ${sentence(x.why)}`), h('button', { type: 'button', onclick: () => busy('Going to the start of the shift…', () => this.go('begin', { kind: 'shift', positions: [app.field.positions.find(p => p.kind === x.kind).id], minutes: Math.round(x.hours * 60), at: x.from, relief: true })) }, 'Take it')))) : h('p.none', 'Nothing yet. Offers come once you may work a position; practice is always open.'),
        h('h2', 'Let time pass'), h('p', 'The world goes on without you: flights, weather, people and news.'), h('div.row', [1, 6, 12, 24].map(n => h('button', { type: 'button', onclick: async () => { const r = await busy('Time passes…', () => api('away', { hours: n })); if (r) note(r.text || 'Done.', 'good'); } }, n + ' h')))))];
  }
  begin(f, override) { return busy('Filling the sky…', () => this.go('begin', { kind: f.kind, positions: [...f.pos], minutes: f.minutes, rate: f.kind === 'practice' ? f.rate : 0, relief: f.relief, calm: f.calm, top_down: f.below && this.o.mode !== 'professional', role: f.role, override })); }
  async go(verb, body) { await api(verb, body); location.hash = '#/work'; }

  career(o) {
    const plain = t => t.replace(/^lesson (\S+)$/, (_, id) => 'the lesson “' + (o.lessons.find(l => l.id === id)?.title || id) + '”').replace(/^qualification (\S+)$/, (_, id) => o.ladder.find(s => s.id === id)?.title || id);
    return [h('h1', 'Career'), h('p', `${o.hours.toFixed(1)} hours on position.`), h('ol.ladder', o.ladder.map(s => h('li' + (s.held ? '.held' : ''), h('b', s.title), h('span', s.held ? 'held' : s.ready ? 'ready for the check' : 'missing: ' + (s.missing || []).map(plain).join(', ')), s.ready && !s.held && o.next?.id === s.id && !app.state.shift ? h('button.main', { type: 'button', onclick: () => busy('Setting up the check…', () => this.go('begin', { kind: 'check', exercise: s.check })) }, 'Take the check') : null))),
      o.training?.length ? [h('h2', 'Training you were given'), h('ul.list', o.training.map(t => h('li', h('b', t.case), h('span', `${kindName[t.kind] || t.kind}: ${[(t.lessons || []).length ? 'lessons ' + t.lessons.join(', ') : '', t.check ? 'check ' + t.check : ''].filter(Boolean).join('; ')}`), h('small', t.done && !t.done.startsWith('0001') ? 'done' : 'to do'))))] : null];
  }
  lessons(o) { return [h('h1', 'Lessons'), h('ul.list', o.lessons.map(l => h('li', h('a', { href: '#/office/lessons/' + l.id }, l.title), h('span', l.minutes + ' min'), h('small', l.passed ? 'passed, ' + Math.round(l.best * 100) + '%' : l.tries ? 'best ' + Math.round(l.best * 100) + '%' : 'not tried'))))]; }
  async lesson() {
    const l = await attempt(() => api('lesson', { id: this.item }));
    if (!l) return h('p', 'There is no such lesson.');
    const result = h('div', { role: 'status' }), n = l.quiz.length;
    const form = h('form.quiz', { onsubmit: async e => {
      e.preventDefault();
      const a = l.quiz.map((_, i) => { const x = form.querySelector(`input[name=q${i}]:checked`); return x ? +x.value : -1; });
      if (a.includes(-1)) return note('Answer every question first.', 'bad');
      const r = await attempt(() => api('quiz', { lesson: l.id, answers: a }));
      if (!r) return;
      l.quiz.forEach((_, i) => form.querySelectorAll('.why')[i].replaceChildren(h('p.' + (r.right[i] ? 'good' : 'bad'), (r.right[i] ? 'Right. ' : 'Not right. ') + (r.why[i] || ''))));
      result.replaceChildren(h('p.card.' + (r.passed ? 'good' : 'warn'), `${Math.round(r.share * 100)}%: ${r.passed ? 'passed.' : 'not passed. Read it again and try once more.'}`));
    } }, l.quiz.map((q, i) => h('fieldset', h('legend', `${i + 1} of ${n}. ${q.text}`), q.options.map((x, j) => h('label.check', h('input', { type: 'radio', name: 'q' + i, value: String(j) }), x)), h('div.why'))), h('button.main', { type: 'submit' }, 'Hand in'), result);
    return [h('p', h('a', { href: '#/office/lessons' }, 'All lessons')), h('article', h('h1', l.title), l.body.map(p => h('p', p)), l.limits ? h('p.card', h('b', 'In this simulation: '), l.limits) : null, l.rules.length ? h('p', 'Rules: ', l.rules.map((r, i) => [i ? ', ' : '', h('a', { href: '#/office/library/' + r.id }, r.title)])) : null), h('h2', 'Test'), form];
  }
  async library(o) {
    const q = h('input', { type: 'search', 'aria-label': 'Search', placeholder: 'Search the rules', value: this.item ? '' : this.q || '' }), list = h('div');
    const status = h('select', { 'aria-label': 'Status' }, [['', 'Any status'], ['verified', 'Verified'], ['simplified', 'Simplified here'], ['unverified', 'Not verified'], ['game', "The game's own"]].map(([v, t]) => h('option', { value: v }, t)));
    const marks = new Set(o.bookmarks);
    const load = async () => {
      const rs = await attempt(() => api('library', { query: q.value, status: status.value }));
      if (!rs) return;
      const show = this.item && !q.value ? rs.filter(r => r.id === this.item) : rs;
      list.replaceChildren(h('p', show.length + (show.length === 1 ? ' rule' : ' rules'), this.item ? [' ', h('a', { href: '#/office/library' }, 'Show all')] : null), ...show.map(r => h('article.rule', h('h2', r.title), h('p.src', `${r.source}${r.section ? ' ' + r.section : ''}${r.edition ? ', edition ' + r.edition : ''}`), h('p', r.summary),
        h('p.tags', h('em.' + ({ verified: 'good', unverified: 'warn' }[r.status] || 'plain'), { verified: 'verified in the cited edition', simplified: 'simplified in this simulation', unverified: 'source not read: for reference only', game: "the game's own rule" }[r.status]), r.enforced ? h('em.plain', 'checked during shifts') : null, r.url ? h('a', { href: r.url, target: '_blank', rel: 'noopener noreferrer' }, 'Source') : null,
          h('button.quiet', { type: 'button', 'aria-pressed': String(marks.has(r.id)), onclick: async e => { const on = !marks.has(r.id); if (await attempt(() => api('bookmark', { rule: r.id, on }))) { on ? marks.add(r.id) : marks.delete(r.id); e.target.textContent = on ? 'Bookmarked' : 'Bookmark'; e.target.setAttribute('aria-pressed', String(on)); } } }, marks.has(r.id) ? 'Bookmarked' : 'Bookmark')))));
    };
    let t; q.addEventListener('input', () => { clearTimeout(t); t = setTimeout(load, 200); }); status.addEventListener('change', load);
    load();
    return [h('h1', 'Library'), h('p', 'Summaries in our own words of the rules that the simulation is based on. The sources are linked; they are what counts, and only for real controllers.'), h('div.row.filters', q, status), list];
  }
  news(o) {
    const fresh = o.bulletin.filter(i => !i.read).map(i => i.id);
    if (fresh.length && !this.marked) { this.marked = true; setTimeout(() => attempt(() => api('read', { items: fresh })), 1500); }
    return [h('h1', 'News'), h('p', 'Everything here happened in the simulated world. None of it is real.'), o.bulletin.length ? o.bulletin.map(i => h('article.news', h('h2', i.title), h('p.src', `${when(i.at)}, ${i.scope}, simulated`), h('p', i.text))) : h('p.none', 'Nothing has happened yet. Work a shift or let time pass.')];
  }
  messages(o) {
    const fresh = o.inbox.filter(m => !m.read).map(m => m.id);
    if (fresh.length && !this.marked) { this.marked = true; setTimeout(() => attempt(() => api('read', { messages: fresh })), 1500); }
    return [h('h1', 'Messages'), o.inbox.length ? o.inbox.map(m => h('article.news', h('h2', capital(m.from)), h('p.src', when(m.at)), h('p', m.text), /^R|C/.test(m.ref || '') && o.cases.some(c => c.id === m.ref) ? h('a', { href: '#/office/reviews/' + m.ref }, 'Open the review') : null)) : h('p.none', 'No messages.')];
  }
  airport(o) {
    return [h('h1', 'Airport'), h('div.cols', h('section', h('h2', 'Next 12 hours'), h('div.wide', h('table', h('thead', h('tr', ['Time', 'Flight', '', 'Type', 'Status'].map(t => h('th', t)))), h('tbody', o.flights.map(f => h('tr', h('td', zulu(f.at) + 'Z'), h('td', h('b', f.cs)), h('td', (f.arrives ? 'from ' : 'to ') + f.other), h('td', f.type), h('td', words(f.status) + (f.late_min >= 5 ? `, ${f.late_min} min late` : ''))))))) ),
      h('section', h('h2', 'On duty'), o.roster.length ? h('ul.list', o.roster.map(p => h('li', h('b', p.name), h('span', `${kindName[p.kind] || capital(p.kind)}, ${p.role}, ${p.years} years`), h('small', `until ${zulu(p.to)}Z, trusts you ${p.trust} of 100`)))) : h('p.none', 'Nobody.')))];
  }
  sessions(o) { return [h('h1', 'Sessions'), o.sessions.length ? h('ul.list', o.sessions.map(s => h('li', h('a', { href: '#/office/sessions/' + s.id }, `${s.id}, ${s.kind}`), h('span', `${when(s.start)}, ${(s.positions || []).join(', ') || 'watching'}`), h('small', (s.rated ? s.score + ' points' : 'too little to rate') + (s.passed === true ? ', passed' : s.passed === false ? ', not passed' : ''))))) : h('p.none', 'None yet.')]; }

  /** The debriefing, with a replay on both displays. */
  async session() {
    const d = await busy('Playing it back…', () => api('debrief', { id: this.item }));
    if (!d) return h('p', 'There is no such session.');
    const r = d.report, tape = d.tape, ref = app.field, start = new Date(tape.start).getTime();
    const north = 60 * 6076.12, east = north * Math.cos(ref.ref_lat * Math.PI / 180);
    const map = new Surface(ref, { select: cs => pick(cs) }), scope = new Scope(ref, { lat: ref.ref_lat, lon: ref.ref_lon, approaches: [], fixes: [] }, { range: 25, select: cs => pick(cs) });
    this.views.push(map, scope);
    let tick = 0, sel = null, timer = null;
    const clock = h('time'), slide = h('input', { type: 'range', min: 0, max: tape.frames.length - 1, value: 0, 'aria-label': 'Moment', oninput: e => at(+e.target.value) });
    const cap = h('p.replay-cap', { role: 'status' });
    const radio = d.timeline.filter(m => m.kind === 'radio');
    const list = h('ol.timeline'), only = h('select', { 'aria-label': 'Show', onchange: () => fill() }, [['', 'Everything'], ...[...new Set(d.timeline.map(m => m.kind))].map(k => [k, capital(k)])].map(([v, t]) => h('option', { value: v }, t)));
    const pick = cs => { sel = cs; at(tick); };
    const at = i => {
      tick = Math.max(0, Math.min(tape.frames.length - 1, i)); slide.value = tick;
      const f = tape.frames[tick], now = start + f.t * 1000;
      clock.textContent = zulu(now, true) + 'Z';
      const low = m => !m.h || m.h < (ref.elevation_ft || 0) + 60;
      map.update(f.m.filter(low).map(m => ({ cs: m.c, x: (m.o - ref.ref_lon) * east, y: (m.a - ref.ref_lat) * north, hdg: m.d, kt: m.s || 0, phase: m.p || '', type: '', dep: false })), { selected: sel, runways: [] }, timer ? 220 : 0);
      scope.update(f.m.filter(m => !low(m)).map(m => ({ cs: m.c, lat: m.a, lon: m.o, alt: m.h, kt: m.s || 0, hdg: m.d + (ref.magnetic_variation_west || 0), type: '', ours: true })), { selected: sel }, now);
      const said = radio.filter(m => m.tick <= f.t && m.tick > f.t - 12).at(-1);
      cap.textContent = said ? said.text : '';
    };
    const play = h('button.main', { type: 'button', onclick: () => { if (timer) { clearInterval(timer); timer = null; play.textContent = 'Play'; } else { play.textContent = 'Stop'; timer = setInterval(() => { if (this.gone || tick >= tape.frames.length - 1) { clearInterval(timer); timer = null; play.textContent = 'Play'; } else at(tick + 1); }, 220); } } }, 'Play');
    const fill = () => list.replaceChildren(...d.timeline.filter(m => !only.value || m.kind === only.value).slice(0, 1500).map(m => h('li', h('button', { type: 'button', onclick: () => { let i = tape.frames.findIndex(f => f.t >= m.tick); at(i < 0 ? tape.frames.length - 1 : i); } }, h('time', zulu(m.at, true)), h('em.' + (m.kind === 'finding' ? 'warn' : 'plain'), m.kind), h('span', m.text)))));
    fill();
    setTimeout(() => at(0));
    return [h('p', h('a', { href: '#/office/sessions' }, 'All sessions')), h('h1', `Debriefing ${d.setup.id}`), h('p', `${when(d.setup.start)}, ${(d.setup.positions || []).map(id => app.field.positions.find(p => p.id === id)?.name || id).join(', ') || 'watching'}, ${Math.round(d.ticks / 60)} minutes`),
      d.passed !== undefined ? h('p.card.' + (d.passed ? 'good' : 'warn'), (d.passed ? 'The check was passed.' : 'The check was not passed.') + ' ' + (d.notes || []).map(sentence).join(' ')) : null,
      h('div.cols', h('section', h('h2', r.rated ? `${r.score} of 100 points` : 'Too little was done to rate it'), h('ul.list.parts', (r.parts || []).map(p => h('li', h('b', capital(p.name)), h('meter', { min: 0, max: 100, value: String(p.score), 'aria-label': p.name }), h('span', `${p.score}. ${sentence(p.text)}`)))), (r.advice || []).length ? h('h2', 'To take away') : null, h('ul.list', (r.advice || []).map(a => h('li', h('em.' + (a.good ? 'good' : 'warn'), a.good ? 'well done' : 'to improve'), h('span', a.text), a.lesson ? h('a', { href: '#/office/lessons/' + a.lesson }, 'Lesson') : null))),
          (d.cases || []).map(id => h('p', h('a', { href: '#/office/reviews/' + id }, 'A review was opened: ' + id)))),
        h('section', h('h2', 'Replay'), h('div.replay', h('div', map.canvas), h('div', scope.canvas)), cap, h('div.row', play, slide, clock), h('div.row', h('label', 'Timeline ', only)), list))];
  }
  reviews(o) { return [h('h1', 'Reviews'), h('p', 'A review looks at what led to an event. It is not about blame.'), o.cases.length ? h('ul.list', o.cases.map(c => h('li', h('a', { href: '#/office/reviews/' + c.id }, c.id), h('span', c.text), h('small', words(c.state))))) : h('p.none', 'There are no reviews.')]; }
  async review() {
    const k = await attempt(() => api('case', { id: this.item }));
    if (!k) return h('p', 'There is no such review.');
    const again = f => async e => { e.preventDefault(); if (await attempt(f)) { this.drawn = false; this.load(); } };
    const text = h('textarea', { rows: 5, required: true, 'aria-label': 'Your report' });
    const factors = ['workload', 'misunderstanding', 'coordination', 'distraction', 'equipment', 'traffic', 'none'].map(f => h('label.check', h('input', { type: 'checkbox', value: f }), f));
    const show = (t, d) => d ? h('section.card', h('h2', t), h('p', `${d.by}: cause ${words(d.cause)}, remedy ${words(d.remedy)}.`), h('ul', (d.reasons || []).map(x => h('li', sentence(x)))), d.lesson ? h('a', { href: '#/office/lessons/' + d.lesson }, 'The lesson') : null) : null;
    return [h('p', h('a', { href: '#/office/reviews' }, 'All reviews')), h('h1', k.id), h('p', k.text), h('p.src', `${when(k.opened)}, ${words(k.state)}, `, h('a', { href: '#/office/library/' + k.rule }, 'the rule'), ', ', h('a', { href: '#/office/sessions/' + k.session }, 'the session')),
      h('section', h('h2', 'What is known'), h('p', `${k.evidence.aircraft} aircraft on your frequencies. Weather: ${k.evidence.weather || 'none recorded'}.`), (k.evidence.doubts || []).length ? h('p', 'Doubts: ' + k.evidence.doubts.join('; ') + '.') : null, h('ol.transcript', (k.evidence.transcript || []).map(l => h('li', l)))),
      k.form ? h('section.card', h('h2', 'Your report'), h('p', k.form.text), k.form.factors?.length ? h('p.src', k.form.factors.join(', ')) : null) : null,
      k.state === 'awaiting_report' ? h('form', { onsubmit: e => again(() => api('report', { id: k.id, text: text.value, factors: factors.map(l => l.firstChild).filter(i => i.checked).map(i => i.value) }))(e) }, h('h2', 'Your view'), h('p', 'Say what happened and why, in your own words.'), text, h('fieldset', h('legend', 'What played a part'), factors), h('button.main', { type: 'submit' }, 'Hand in')) : null,
      show('Decision', k.decision), k.appeal ? h('section.card', h('h2', 'Your appeal'), h('p', k.appeal.text)) : null, show('Second review', k.second),
      k.state === 'decided' && !k.appeal ? h('form', { onsubmit: e => again(() => api('appeal', { id: k.id, text: text.value }))(e) }, h('p', 'You can accept the decision, or have somebody else look at it.'), text, h('div.row', h('button.main', { type: 'button', onclick: e => again(() => api('accept', { id: k.id }))(e) }, 'Accept'), h('button', { type: 'submit' }, 'Appeal'))) : null];
  }
}
