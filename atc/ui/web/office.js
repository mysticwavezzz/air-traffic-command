// The program outside of a shift: saves, the next shift, the career, lessons,
// messages, news and records. A list of pages on the left, one page beside it;
// every page has an address, and what is selected on it is part of that.

import { api, app, attempt, bare, capital, confirmed, day, h, kindName, mount, note, sentence, when, words, zulu } from './core.js';
import { academy } from './academy.js';
import { busy, empty, facts, icon, line, panel, segments, split } from './parts.js';
import { debriefing } from './replay.js';
import { Surface } from './surface.js';
import { KEYS, look, looks, soundSettings, speechSetup } from './settings.js';

const NOTICE = 'Simulation only. Not for real-world ATC, flight planning or certification.';
const MODES = {
  professional: ['FAA-inspired career', 'You are employed at a made-up agency: trainers, certification on each position, reviews and currency.'],
  virtual: ['VATSIM-inspired career', 'You volunteer on a made-up online network: study, pass checks and earn ratings.'],
  sandbox: ['Sandbox', 'Every position is open and nothing counts.'],
};
const HOUR = 3600e3, DAY = 24 * HOUR;

/** The list of saves. */
// What the people involved could know, in parts that are opened when wanted.
const known = k => k ? h('div.known', [['What the display showed', k.display], ['What was understood of what you said', k.heard], ['Who had the aircraft', k.owners], ['On the telephone', k.phone]]
  .filter(x => x[1]?.length).map(([t, ls]) => h('details', h('summary', `${t} (${ls.length})`), h('ol.transcript', ls.map(l => h('li', l))))), k.rule ? h('p.src', 'Judged by: ' + k.rule) : null) : null;

export class Start {
  constructor(root) {
    this.body = h('div.saves');
    const name = h('input', { type: 'text', maxlength: 60, required: true, placeholder: 'My tower' }), mode = Object.entries(MODES).map(([id, [t, d]], i) => h('label.mode', h('input', { type: 'radio', name: 'mode', value: id, checked: i === 0 }), h('b', t), h('span', d)));
    root.replaceChildren(h('main.start', h('header', h('h1', 'Air Traffic Command'), h('p', 'Clearance delivery, ground, tower and approach at Richmond, Virginia, and sectors of Washington Center. Everything runs on this computer.')),
      h('div.start-cols', h('section.panel', h('header', h('h2', 'Continue')), this.body),
        h('form.panel', { onsubmit: e => { e.preventDefault(); busy('Building the world…', () => api('create', { name: name.value, mode: e.target.elements.mode.value })); } }, h('header', h('h2', 'New career')), h('div.pad', h('label.field', 'Name', name), h('fieldset', h('legend', 'Mode'), mode), h('button.main', { type: 'submit' }, 'Create')))),
      h('footer', NOTICE, ' It is not connected with the FAA, VATSIM or any airline, and awards no real credential. All people and events in it are made up.')));
    this.load();
  }
  async load() {
    const ss = await attempt(() => api('saves'));
    if (!ss) return;
    this.body.replaceChildren(...(ss.length ? ss.map(s => h('button.save', { type: 'button', onclick: () => this.open(s.id) }, h('b', s.name), h('span', MODES[s.mode]?.[0] || s.mode), h('small', 'last played ' + new Date(s.updated).toLocaleString()))) : [empty('No careers yet', 'Create one to begin. It is kept on this computer.')]));
  }
  open(id) { busy('Opening…', () => api('open', { id })); }
  close() {}
}

const PAGES = [['home', 'Home'], ['control', 'Control'], ['schedule', 'Schedule'], ['career', 'Career'], ['academy', 'Academy'], ['facility', 'Facility'], ['messages', 'Messages'], ['news', 'Aviation News'], ['records', 'Records'], ['settings', 'Settings']];
// Pages that belong to one of those in the list, and the tabs over them.
const TABS = { academy: [['academy', 'Overview'], ['courses', 'Courses'], ['progress', 'Progress'], ['library2', 'Charts'], ['notebook', 'Notes']], career: [['career', 'Qualifications'], ['training', 'Training'], ['lessons', 'Lessons'], ['library', 'Procedures']], records: [['records', 'Shifts'], ['reviews', 'Reviews'], ['inquiries', 'Pilot deviations']] };
const HOME = { courses: 'academy', progress: 'academy', library2: 'academy', notebook: 'academy', training: 'career', lessons: 'career', library: 'career', reviews: 'records', inquiries: 'records', sessions: 'records', work: 'control', airport: 'facility' };
const ALL = new Set([...PAGES.map(p => p[0]), ...Object.keys(HOME)]);

const title = n => n === n.toUpperCase() ? n.toLowerCase().replace(/\b[a-z]/g, c => c.toUpperCase()).replace(/\bIntl\b/, 'International').replace(/\bAnd\b/, 'and') : n;
const plainStep = t => t.replace(/^Simulated /, '').replace(/ Certification$/, '');
/** A length of time as people say it; records of old saves may not have one. */
const lasted = s => s ? s < 3570 ? Math.max(1, Math.round(s / 60)) + ' min' : Math.floor(Math.round(s / 60) / 60) + ' h ' + String(Math.round(s / 60) % 60).padStart(2, '0') + ' min' : 'unknown';
const cutTo = (t, n) => t.length > n ? t.slice(0, n - 1).replace(/\s+\S*$/, '') + '…' : t;
const roleName = p => p.role === 'controller' ? kindName[p.kind] || capital(p.kind) : `${kindName[p.kind] || capital(p.kind)}${p.role === p.kind ? '' : ', ' + p.role}`;

export class Office {
  constructor(root, page, item) {
    this.views = []; this.token = 0; this.steps = 0;
    this.nav = h('nav', { 'aria-label': 'Pages' }); this.top = h('div.who'); this.foot = h('div.foot'); this.body = h('main', { tabindex: -1 });
    this.head = h('header.topbar'); this.grid = h('div.office-grid', h('header.side', this.top, this.nav, this.foot), h('div.page', this.head, this.body));
    this.grid.classList.toggle('narrow', !looks().side);
    root.replaceChildren(this.grid);
    this.listener = () => { if (!app.state.save) return; const on = `${!!app.state.shift}${!!app.state.lesson}`; if (app.state.office !== this.seen || on !== this.on) { this.seen = app.state.office; this.on = on; this.load(); } };
    app.listeners.add(this.listener);
    this.set(page, item);
    this.listener();
  }
  close() { this.gone = true; app.listeners.delete(this.listener); this.views.forEach(v => v.close()); }
  set(page, item) {
    this.page = page === 'work' ? 'control' : page === 'airport' ? 'facility' : ALL.has(page) ? page : 'home';
    this.item = item; this.scrolledTo = null; this.drawn = false; this.marked = false;
  }
  /** Another page, or something else selected on this one. */
  go(page, item) { this.steps++; this.set(page, item); this.load(); }

  async load() {
    const token = ++this.token, o = await attempt(() => api('office'));
    if (!o || this.gone || token !== this.token) return;
    for (const k of ['ladder', 'training', 'lessons', 'access', 'offers', 'inbox', 'bulletin', 'roster', 'flights', 'sessions', 'cases', 'bookmarks', 'coach', 'inquiries']) o[k] ||= [];
    o.sessions.sort((a, b) => a.start < b.start ? 1 : -1);
    this.o = o;
    const at = HOME[this.page] || this.page, due = o.cases.filter(c => c.state === 'awaiting_report').length, count = { messages: o.unread, records: due, news: o.bulletin.filter(i => !i.read).length };
    mount(this.nav, JSON.stringify([at, count]), () => PAGES.map(([id, t]) => h('a' + (id === at ? '.on' : ''), { href: '#/office/' + id, title: t, 'data-key': id, 'aria-current': id === at ? 'page' : undefined }, icon(id), h('span', t), count[id] ? h('span.count', count[id]) : null)));
    mount(this.top, JSON.stringify([o.name, o.now, o.mode]), () => [h('b', o.name), h('span', MODES[o.mode]?.[0] || o.mode), h('time', { title: 'Time in the simulation' }, when(o.now))]);
    mount(this.foot, JSON.stringify([!!app.state.shift, !!app.state.lesson]), () => [app.state.shift ? h('a.button.main', { href: '#/work' }, 'Back to the shift') : app.state.lesson ? h('a.button.main', { href: '#/class' }, 'Back to the lesson') : h('button.quiet', { type: 'button', 'data-key': 'close', onclick: () => attempt(() => api('close')) }, 'Switch career'), h('small', NOTICE)]);
    if (this.drawn && ['lessons', 'library', 'sessions', 'settings', 'control', 'reviews', 'inquiries', 'library2', 'courses', 'notebook'].includes(this.page)) return; // it has a state of its own
    this.drawn = true; this.name = PAGES.find(p => p[0] === at)[1]; this.tools = null;
    const draw = { home: this.home, control: this.control, schedule: this.schedule, career: this.career, academy: this.academy, courses: this.courses, progress: this.progress, library2: this.library2, notebook: this.notebook, training: this.training, lessons: this.lessons, library: this.library, news: this.news, messages: this.messages, facility: this.facility, records: this.records, sessions: this.item ? this.session : this.records,
      reviews: this.item ? this.review : this.reviews, inquiries: this.item ? this.inquiry : this.inquiries, settings: this.settings }[this.page];
    const old = this.views; this.views = [];
    const c = await draw.call(this, o);
    if (this.gone || token !== this.token) { this.views.forEach(v => v.close()); this.views = old; return; }
    old.forEach(v => v.close());
    const same = this.shown === this.page, kept = same && new Map([...this.body.querySelectorAll('[data-scroll]')].map(e => [e.dataset.scroll, e.scrollTop])), top = same ? this.body.scrollTop : 0, tabs = TABS[at], key = this.body.contains(document.activeElement) && document.activeElement.dataset.key;
    const alone = this.item && (['sessions', 'reviews', 'inquiries'].includes(this.page) || this.page === 'progress' && this.item !== 'exams');
    this.head.replaceChildren(...[h('button.icon-button', { type: 'button', 'data-key': 'side', 'aria-label': 'Show or hide the list of pages', title: 'Show or hide the list of pages', onclick: () => { const on = this.grid.classList.toggle('narrow'); look('side', !on); } }, icon('side')),
      h('button.icon-button', { type: 'button', 'data-key': 'back', 'aria-label': 'Back', title: 'Back', disabled: !this.steps, onclick: () => history.back() }, icon('back')), h('h1', this.name),
      tabs && !alone ? h('nav.subs', { 'aria-label': 'Parts of this page' }, tabs.map(([id, t]) => h('a' + (id === this.page || id === 'records' && this.page === 'sessions' ? '.on' : ''), { href: '#/office/' + id, 'data-key': 'sub' + id, 'aria-current': id === this.page ? 'page' : undefined }, t))) : null, h('div.top-tools', this.tools)].filter(Boolean));
    this.body.replaceChildren(...[c].flat(9).filter(Boolean));
    this.body.classList.toggle('full', !!this.body.querySelector(':scope > .split, :scope > .week, :scope > .chart-page'));
    this.body.scrollTop = top;
    if (kept) for (const e of this.body.querySelectorAll('[data-scroll]')) if (!/detail/.test(e.dataset.scroll)) e.scrollTop = kept.get(e.dataset.scroll) || 0;
    if (key) this.body.querySelector(`[data-key="${CSS.escape(key)}"]`)?.focus({ preventScroll: true });
    this.shown = this.page;
    this.ready?.(); this.ready = null;
  }
  names(ids) { return (ids || []).map(id => this.o.access.find(a => a.id === id)?.name || app.field.positions.find(p => p.id === id)?.name || id).join(', '); }
  again() { this.drawn = false; this.load(); }

  // --- Home --------------------------------------------------------------

  /** What comes next, and what waits for an answer. */
  home(o) {
    const s = app.state.shift, offer = o.offers[0], due = o.cases.filter(c => c.state === 'awaiting_report'), fresh = o.inbox.filter(m => !m.read), news = o.bulletin.slice(0, 4), last = o.sessions[0];
    const lesson = o.mode !== 'sandbox' && (o.next?.missing || []).map(m => /^lesson (\S+)$/.exec(m)).filter(Boolean).map(m => o.lessons.find(l => l.id === m[1])).find(Boolean);
    const next = s ? ['On duty', s.positions.filter(p => p.mine && !p.into).map(p => p.name).join(', ') || 'Watching', `${s.kind === 'practice' ? 'Practice' : 'Shift'} at ${zulu(s.now)}Z in the simulation`, h('a.button.main', { href: '#/work' }, 'Back to the shift')]
      : o.pending ? ['Shift in progress', this.names(o.pending.positions), `Saved while it was going on, from ${when(o.pending.start)}`, h('button.main', { type: 'button', onclick: () => this.resume() }, 'Resume')]
        : offer ? ['Next shift', kindName[offer.kind], `${when(offer.from)} · ${offer.hours} hours · about ${offer.traffic} flights`, h('button.main', { type: 'button', onclick: () => this.take(offer) }, 'Start the shift')]
          : lesson ? ['Next step', lesson.title, `Lesson, ${lesson.minutes} minutes, toward ${plainStep(o.next.title)}`, h('a.button.main', { href: '#/office/lessons/' + lesson.id }, 'Open the lesson')]
            : o.next?.ready ? ['Next step', 'Check: ' + plainStep(o.next.title), 'Everything before it is done.', h('a.button.main', { href: '#/office/career/' + o.next.id }, 'Go to the check')]
              : ['Nothing is planned', 'Practice a position', 'Made-up traffic at the rate you choose.', h('a.button.main', { href: '#/office/control' }, 'Choose a position')];
    return h('div.home', h('section.next', { 'aria-label': 'Next' }, h('small', next[0]), h('h2', next[1]), h('p', next[2]), h('div.row', next[3], s || o.pending || !offer && !lesson ? null : h('a.button', { href: '#/office/control' }, 'Practice instead'))),
      app.state.voice && !app.state.voice.loading && !app.state.voice.listens ? h('p.notice', h('b', 'You cannot talk to pilots yet.'), ' Speech is not set up on this copy. ', h('a', { href: '#/office/settings/speech' }, 'Set up speech')) : null,
      h('div.home-cols', h('div',
        due.length ? panel('Your report is due', null, h('div.rows', due.map(c => line('#/office/reviews/' + c.id, false, 'Review ' + c.id, day(c.at), cutTo(c.text, 130), 'new')))) : null,
        panel('Messages', h('a', { href: '#/office/messages' }, 'All'), o.inbox.length ? h('div.rows', (fresh.length ? fresh : o.inbox).slice(0, 3).map(m => line('#/office/messages/' + m.id, false, capital(m.from), day(m.at), cutTo(m.text, 130), m.read ? '' : 'new'))) : h('p.none', 'No messages.')),
        panel('Aviation News', h('a', { href: '#/office/news' }, 'All'), news.length ? h('div.rows', news.map(i => line('#/office/news/' + i.id, false, i.title, day(i.at), cutTo(i.text, 130), i.read ? '' : 'new'))) : h('p.none', 'Nothing has happened yet.'))),
      h('div',
        o.mode === 'sandbox' ? null : panel('Qualification', h('a', { href: '#/office/career' }, 'Career'), o.next ? [h('p.strong', plainStep(o.next.title)), this.needs(o.next, true)] : h('p.none', 'You hold every qualification.')),
        o.mode === 'sandbox' ? null : panel('Upcoming shifts', h('a', { href: '#/office/schedule' }, 'Schedule'), o.offers.length ? h('div.rows', o.offers.slice(0, 3).map(x => line('#/office/schedule', false, kindName[x.kind], x.hours + ' h', when(x.from)))) : h('p.none', 'Shifts are offered once you may work a position.')),
        panel('Last shift', h('a', { href: '#/office/records' }, 'Records'), last ? h('div.rows', line('#/office/sessions/' + last.id, false, this.names(last.positions) || 'Watching', last.rated ? last.score + ' of 100' : 'not rated', `${capital(last.kind)}, ${when(last.start)}`)) : h('p.none', 'You have not worked yet.')),
        panel('On duty now', h('a', { href: '#/office/facility' }, 'Facility'), o.roster.length ? h('ul.plain', o.roster.slice(0, 5).map(p => h('li', h('span', p.name), h('small', roleName(p))))) : h('p.none', 'Nobody.')))));
  }
  /** Goes on with a shift. It is played again up to where it was; if the
   *  airport has been drawn anew by a later version, that cannot work out. */
  resume() {
    return busy('Going back to where it was…', () => this.enter('resume', {}).catch(async e => {
      if (e.code !== 'replay_differs') throw e;
      if (await confirmed('This shift cannot go on', 'It was begun with an earlier version, and the airport or the traffic has changed since. Your career is not affected. Drop the shift? It counts neither for you nor against you.', 'Drop it')) await api('abandon');
    }));
  }
  take(x) { return busy('Going to the start of the shift…', () => this.enter('begin', { kind: 'shift', positions: [this.o.access.find(a => a.kind === x.kind).id], minutes: Math.round(x.hours * 60), at: x.from, relief: true })); }

  // --- Schedule ----------------------------------------------------------

  /** A week: the shifts that are offered and those that were worked. */
  schedule(o) {
    const now = new Date(o.now).getTime(), monday = t => { const d = new Date(t); d.setUTCHours(0, 0, 0, 0); return d.getTime() - (d.getUTCDay() + 6) % 7 * DAY; };
    this.week ??= monday(now);
    const from = this.week, px = 44, free = !app.state.shift && !o.pending;
    const all = [...o.offers.map((x, i) => ({ id: 'o' + i, at: new Date(x.from).getTime(), h: x.hours, kind: 'offer', name: kindName[x.kind], x })), ...o.sessions.filter(s => s.kind !== 'practice').map(s => ({ id: s.id, at: new Date(s.start).getTime(), h: (s.seconds || 0) / 3600, kind: 'done', name: [...new Set((s.positions || []).map(id => kindName[o.access.find(a => a.id === id)?.kind] || id))].join(', ') || 'Watching', s })), ...(o.pending ? [{ id: 'pending', at: new Date(o.pending.start).getTime(), h: o.pending.hours || 0, kind: 'open', name: this.names(o.pending.positions), p: o.pending }] : [])];
    const pick = all.find(e => e.id === this.picked) || all.find(e => e.kind !== 'done');
    const cols = Array.from({ length: 7 }, (_, d) => {
      const a = from + d * DAY, list = all.filter(e => e.at < a + DAY && e.at + e.h * HOUR > a), lanes = [];
      return h('div.day' + (now >= a && now < a + DAY ? '.today' : ''), list.sort((x, y) => x.at - y.at).map(e => {
        let n = lanes.findIndex(end => end <= e.at); if (n < 0) n = lanes.length; lanes[n] = e.at + Math.max(e.h, .5) * HOUR;
        const top = Math.max(0, (e.at - a) / HOUR), tall = Math.min(24 - top, e.h - Math.max(0, (a - e.at) / HOUR));
        return h('button.event.' + e.kind + (tall < .8 ? '.short' : '') + (e === pick ? '.on' : ''), { type: 'button', 'data-key': 'e' + e.id + d, style: `top:${top * px}px;height:${Math.max(24, tall * px - 2)}px;left:${n * 34}%;right:${n ? 2 : 4}px`, onclick: () => { this.picked = e.id; this.load(); } }, h('b', e.name), h('span', zulu(e.at) + 'Z'));
      }), now >= a && now < a + DAY ? h('i.now', { style: `top:${(now - a) / HOUR * px}px` }) : null);
    });
    const move = n => { this.week = n ? this.week + n * 7 * DAY : monday(now); this.load(); }, end = from + 6 * DAY, month = t => new Date(t).toLocaleDateString('en-US', { month: 'long', year: 'numeric', timeZone: 'UTC' });
    this.tools = [h('b', month(from) === month(end) ? month(from) : month(from).replace(/ \d+$/, '') + ' – ' + month(end)), h('button.icon-button', { type: 'button', 'data-key': 'wback', 'aria-label': 'The week before', onclick: () => move(-1) }, icon('back')), h('button', { type: 'button', 'data-key': 'wnow', onclick: () => move(0) }, 'This week'), h('button.icon-button', { type: 'button', 'data-key': 'wnext', 'aria-label': 'The week after', onclick: () => move(1) }, icon('next'))];
    this.ready = () => { const g = this.body.querySelector('.week-grid'); if (this.scrolledTo !== from) { this.scrolledTo = from; g.scrollTop = Math.max(0, ((pick && pick.at >= from && pick.at < from + 7 * DAY ? pick.at : now) % DAY / HOUR - 2) * px); } };
    const x = pick?.x, s = pick?.s;
    return h('div.week', h('div.week-main.wide', h('div.week-days', h('span', 'UTC'), Array.from({ length: 7 }, (_, d) => { const t = from + d * DAY; return h('span' + (now >= t && now < t + DAY ? '.today' : ''), new Date(t).toLocaleDateString('en-US', { weekday: 'short', timeZone: 'UTC' }), ' ', h('b', new Date(t).getUTCDate())); })),
      h('div.week-grid', { 'data-scroll': 'week' }, h('div.hours', Array.from({ length: 24 }, (_, i) => h('span', i ? String(i).padStart(2, '0') + ':00' : ''))), cols)),
    h('aside.side-pane', x ? [h('small', 'Suggested shift'), h('h2', kindName[x.kind]), facts([['Start', when(x.from)], ['Length', x.hours + ' hours'], ['Traffic', `about ${x.traffic} flights`]]), h('p', sentence(x.why)), free ? h('button.main', { type: 'button', onclick: () => this.take(x) }, 'Start this shift') : h('p.none', 'Finish the shift that is going on first.')]
      : s ? [h('small', 'Worked'), h('h2', pick.name), facts([['Start', when(s.start)], ['End', s.seconds ? when(new Date(s.start).getTime() + s.seconds * 1e3) : 'unknown'], ['Length', lasted(s.seconds)], ['On position', lasted(s.worked)], ['Result', s.rated ? s.score + ' of 100' : 'not rated']]), h('a.button', { href: '#/office/sessions/' + s.id }, 'Open the debriefing')]
        : pick ? [h('small', 'In progress'), h('h2', pick.name), h('button.main', { type: 'button', onclick: () => this.resume() }, 'Resume')]
          : empty('No shifts to choose from', 'Shifts are suggested once you may work a position. Practice is always open.', h('a.button', { href: '#/office/control' }, 'Practice')),
    free ? h('section.pass', h('h3', 'Let time pass'), h('p', 'Flights, weather and news go on without you. It never counts against you.'), h('div.row', [1, 6, 12, 24].map(n => h('button', { type: 'button', onclick: async () => { const r = await busy('Time passes…', () => api('away', { hours: n })); if (r) note(r.text || 'Done.', 'good'); } }, n + ' h')))) : null));
  }

  // --- Control -----------------------------------------------------------

  control(o) {
    if (app.state.shift) return empty('A shift is going on', this.names(app.state.shift.positions.filter(p => p.mine).map(p => p.id)) || 'You are watching.', h('a.button.main', { href: '#/work' }, 'Back to the shift'));
    if (o.pending) return empty('A shift is waiting for you', `The ${o.pending.kind} at ${this.names(o.pending.positions)} from ${when(o.pending.start)} was saved in progress.`,
      h('div.row', h('button.main', { type: 'button', onclick: () => this.resume() }, 'Resume'), h('button', { type: 'button', onclick: async () => { if (await confirmed('Drop the shift?', 'It will count neither for you nor against you.', 'Drop it')) attempt(() => api('abandon')); } }, 'Drop it')));
    const f = this.form ||= { kind: o.mode === 'sandbox' || !o.access.some(a => a.ok) ? 'practice' : 'shift', pos: new Set(), minutes: 60, rate: 20, relief: o.mode === 'professional', calm: false, quiet: false, below: o.mode === 'virtual', role: 'controller' };
    if (!f.pos.size) { const a = o.access.find(a => a.ok) || o.access[0]; f.pos.add(a.id); f.at = a.facility; }
    const box = h('div');
    const draw = () => {
      const work = f.kind === 'shift', blocked = work && [...f.pos].some(id => !o.access.find(a => a.id === id).ok), here = o.access.filter(a => a.facility === f.at), places = [...new Set(o.access.map(a => a.facility))];
      const ground = places.filter(n => !/CENTER/.test(n)), centers = places.filter(n => /CENTER/.test(n));
      const place = n => h('label.pick' + (n === f.at ? '.on' : ''), h('input', { type: 'radio', name: 'at', 'data-key': 'f' + n, checked: n === f.at, onchange: () => { f.at = n; const l = o.access.filter(a => a.facility === n); f.pos = new Set([(l.find(a => a.ok) || l[0]).id]); draw(); } }), h('span', title(n).replace(/^Washington Center, /, '')));
      const pickLine = (label, el) => h('label.opt', h('span', label), el), tick = (label, on, set) => h('label.opt', h('span', label), h('input', { type: 'checkbox', checked: on, onchange: e => set(e.target.checked) }));
      mount(box, JSON.stringify([f.kind, f.at, [...f.pos], blocked]), () => h('form.begin', { onsubmit: e => { e.preventDefault(); this.begin(f, blocked); } },
        h('fieldset.kinds', [['shift', 'Career shift', 'The ongoing world: its flights, weather and people. It counts.'], ['practice', 'Practice', 'Made-up traffic at the rate you choose. Nothing counts.']].map(([v, t, d]) => h('label.pick' + (f.kind === v ? '.on' : ''), h('input', { type: 'radio', name: 'kind', 'data-key': 'k' + v, checked: f.kind === v, onchange: () => { f.kind = v; draw(); } }), h('b', t), h('small', d)))),
        h('div.begin-cols', h('fieldset.panel', h('legend', 'Facility'), h('h3', 'Tower and approach'), ground.map(place), h('h3', 'Washington Center'), centers.map(place)),
          h('fieldset.panel', h('legend', 'Positions'), here.map(a => h('label.pick.position' + (f.pos.has(a.id) ? '.on' : ''), h('input', { type: 'checkbox', 'data-key': 'p' + a.id, checked: f.pos.has(a.id), onchange: e => { e.target.checked ? f.pos.add(a.id) : f.pos.size > 1 && f.pos.delete(a.id); draw(); } }), h('b', a.kind === 'center' ? a.name.replace(/^Washington Center, /, '') : kindName[a.kind]), h('small', !work ? a.kind === 'center' ? 'Washington Center' : a.name : a.ok ? a.training ? 'As a trainee, with a mentor' : a.not_current ? 'Qualified, but not current' : 'Qualified' : 'Not qualified yet'), work && !a.ok ? icon('lock') : null))),
          h('div.panel.options', h('h2', here.filter(a => f.pos.has(a.id)).map(a => a.kind === 'center' ? a.name.replace(/^Washington Center, /, '') : kindName[a.kind]).join(' + ')),
            pickLine('Length', h('select', { onchange: e => f.minutes = +e.target.value }, [30, 60, 120, 240, 480].map(m => h('option', { value: m, selected: m === f.minutes }, m < 60 ? m + ' minutes' : m / 60 + (m === 60 ? ' hour' : ' hours'))))),
            work ? null : pickLine('Flights an hour', h('select', { 'data-key': 'flow', onchange: e => f.rate = +e.target.value }, [6, 10, 14, 20, 30, 40].map(r => h('option', { value: r, selected: r === f.rate }, r)))),
            pickLine('Your role', h('select', { onchange: e => f.role = e.target.value }, [['controller', 'Controller'], ['observer', 'Observer, only watches'], ['instructor', 'Instructor'], ['supervisor', 'Supervisor']].map(([v, t]) => h('option', { value: v, selected: v === f.role }, t)))),
            tick('Relief briefing at the start', f.relief, v => f.relief = v), o.mode === 'professional' ? null : tick('Work the positions below too', f.below, v => f.below = v), work ? null : tick('Calm and clear weather', f.calm, v => f.calm = v), work ? null : tick('Start with an empty airport', f.quiet, v => f.quiet = v),
            blocked ? h('p.notice', 'You are not qualified for this yet. You can work it, but the shift will not count. ', h('a', { href: '#/office/career' }, 'What is missing')) : null,
            h('button.main', { type: 'submit' }, blocked ? 'Start without the qualification' : work ? 'Start the shift' : 'Start practice')))));
    };
    draw();
    return box;
  }
  begin(f, override) { return busy('Filling the sky…', () => this.enter('begin', { kind: f.kind, positions: [...f.pos], minutes: f.minutes, rate: f.kind === 'practice' ? f.rate : 0, relief: f.relief, calm: f.calm, quiet: f.quiet, top_down: f.below && this.o.mode !== 'professional', role: f.role, override })); }
  // The answer may be here before the state that has the shift in it, and
  // without a shift there is no position to show.
  async enter(verb, body) {
    await api(verb, body);
    if (!app.state.shift) await new Promise(done => { const on = () => { if (app.state.shift) { app.listeners.delete(on); done(); } }; app.listeners.add(on); });
    location.hash = '#/work';
  }

  // --- Career ------------------------------------------------------------

  /** What a qualification takes, each with whether it is done. */
  needs(s, brief) {
    const o = this.o, open = new Set(s.missing || []), more = [...open].map(m => /^([\d.]+) more hours/.exec(m)).find(Boolean);
    const rows = [...(s.requires || []).map(id => [plainStep(o.ladder.find(x => x.id === id)?.title || id), s.held || !!o.ladder.find(x => x.id === id)?.held, '#/office/career/' + id, 'Qualification']),
      ...(s.lessons || []).map(id => { const l = o.lessons.find(l => l.id === id); return [l?.title || id, s.held || !open.has('lesson ' + id), '#/office/lessons/' + id, `Lesson, ${l?.minutes || '?'} min`]; }),
      s.hours ? [`${s.hours} hours on position`, s.held || !more, '', more ? `${more[1]} to go` : 'Done'] : null, s.check ? ['Check with an examiner', s.held, '', s.held ? 'Passed' : s.ready ? 'Ready' : 'After the rest'] : null].filter(Boolean);
    return h('ul.needs', (brief ? rows.filter(r => !r[1]).slice(0, 4) : rows).map(([t, ok, href, sub]) => h('li' + (ok ? '.done' : ''), icon(ok ? 'check' : 'dot'), href ? h('a', { href }, t) : h('span', t), h('small', sub))));
  }
  career(o) {
    if (!o.ladder.length) return empty('Nothing to earn here', 'In the sandbox every position is open.', h('a.button.main', { href: '#/office/control' }, 'Choose a position'));
    const depth = s => s.requires?.length ? 1 + Math.max(...s.requires.map(id => { const r = o.ladder.find(x => x.id === id); return r ? depth(r) : 0; })) : 0, cols = [];
    for (const s of o.ladder) (cols[depth(s)] ||= []).push(s);
    const rows = Math.max(...cols.map(c => c.length)), at = {}, sel = o.ladder.find(s => s.id === this.item) || o.next && o.ladder.find(s => s.id === o.next.id) || o.ladder.at(-1);
    cols.forEach((c, i) => c.forEach((s, j) => { at[s.id] = [(i + .5) / cols.length * 100, (j + .5) / rows * 100]; }));
    const NS = 'http://www.w3.org/2000/svg', svg = document.createElementNS(NS, 'svg');
    svg.setAttribute('viewBox', '0 0 100 100'); svg.setAttribute('preserveAspectRatio', 'none'); svg.setAttribute('aria-hidden', 'true');
    for (const s of o.ladder) for (const r of s.requires || []) if (at[r]) { const [x, y] = at[r], [u, v] = at[s.id], p = document.createElementNS(NS, 'path'), m = (x + u) / 2; p.setAttribute('d', `M${x} ${y}C${m} ${y} ${m} ${v} ${u} ${v}`); if (o.ladder.find(q => q.id === r).held) p.setAttribute('class', 'held'); svg.append(p); }
    const state = s => s.held ? ['held', 'Held', 'check'] : s.ready ? ['ready', 'Ready for the check', 'dot'] : s.id === o.next?.id ? ['going', `${(s.missing || []).length} to go`, 'dot'] : ['shut', 'Locked', 'lock'];
    const [cls, said] = state(sel), start = sel.ready && !sel.held && sel.check && !app.state.shift && !o.pending;
    return h('div.career', facts([['Hours on position', o.hours.toFixed(1)], ['Held', o.ladder.filter(s => s.held).length + ' of ' + o.ladder.length], ['Mode', MODES[o.mode]?.[0]]]),
      h('nav.tree', { 'aria-label': 'Qualifications', style: `height:${rows * 92}px` }, svg, o.ladder.map(s => { const [c, t, i] = state(s); return h('a.' + c + (s === sel ? '.on' : ''), { href: '#/office/career/' + s.id, 'data-key': 'q' + s.id, 'aria-current': s === sel ? 'true' : undefined, style: `left:${at[s.id][0]}%;top:${at[s.id][1]}%` }, h('i', icon(i)), h('b', plainStep(s.title)), h('small', t)); })),
      h('div.cols', panel(sel.title, h('em.' + cls, said), this.needs(sel), sel.like ? h('p.src', 'Modeled on the network’s ' + sel.like + '. It is a qualification in this game only.') : h('p.src', 'A qualification in this game only. It certifies nothing.'),
        start ? h('button.main', { type: 'button', onclick: () => busy('Setting up the check…', () => this.enter('begin', { kind: 'check', exercise: sel.check })) }, 'Take the check') : null),
      h('div', o.training.length ? panel('Training you were given', null, h('ul.plain', o.training.map(t => h('li', h('span', h('b', t.case), ' ', [(t.lessons || []).length ? 'lessons ' + t.lessons.join(', ') : '', t.check ? 'check ' + t.check : ''].filter(Boolean).join('; ')), h('small', t.done && !t.done.startsWith('0001') ? 'done' : 'to do'))))) : null,
        o.coach.length ? panel('Suggested practice', h('a', { href: '#/office/training' }, 'Training'), h('ul.plain', o.coach.map(d => h('li', h('span', h('b', d.title || o.lessons.find(l => l.id === d.lesson)?.title || d.lesson), h('br'), sentence(d.why)), d.lesson ? h('a', { href: '#/office/lessons/' + d.lesson }, 'Lesson') : null)))) : null,
        panel('Lessons', h('a', { href: '#/office/lessons' }, 'All'), h('p', `${o.lessons.filter(l => l.passed).length} of ${o.lessons.length} passed`), h('progress', { max: o.lessons.length, value: String(o.lessons.filter(l => l.passed).length), 'aria-label': 'Lessons passed' })))));
  }
  async training(o) {
    const all = this.scenarios ||= await attempt(() => api('scenarios')) || [], open = !app.state.shift && !o.pending, x = all.find(x => x.id === this.item) || all[0];
    if (!x) return empty('No scenarios', 'None came with this copy.');
    const kinds = [...new Set(all.map(x => x.kind))], tip = o.coach.find(d => d.scenario === x.id);
    return split('Scenarios', kinds.map(k => [h('h3', kindName[k]), all.filter(x => x.kind === k).map(y => line('#/office/training/' + y.id, y === x, y.title, y.minutes + ' min', '', o.coach.some(d => d.scenario === y.id) ? 'new' : ''))]),
      h('article.reading', h('small', kindName[x.kind]), h('h2', x.title), h('p', x.story), facts([['Length', x.minutes + ' minutes'], ['Traffic', x.rate ? x.rate + ' flights an hour' : 'as in the story'], x.goals?.score ? ['Aim', x.goals.score + ' points or more'] : null, ['Subjects', (x.subjects || []).map(words).join(', ')]]), tip ? h('p.notice', h('b', 'Suggested for you. '), sentence(tip.why)) : null,
        h('div.row', open ? h('button.main', { type: 'button', 'data-key': 'sc' + x.id, onclick: () => busy('Setting up the scenario…', () => this.enter('begin', { kind: 'practice', scenario: x.id, positions: [o.access.find(a => a.kind === x.kind).id], minutes: x.minutes })) }, 'Start the scenario') : h('p.none', 'Finish the shift that is going on first.')), h('p.src', 'Training counts for nothing in your career.')));
  }
  async lessons(o) {
    const first = o.lessons.find(l => l.id === this.item) || o.lessons.find(l => !l.passed) || o.lessons[0];
    return split('Lessons', o.lessons.map(l => line('#/office/lessons/' + l.id, l.id === first.id, l.title, l.minutes + ' min', l.passed ? `✓ Passed, ${Math.round(l.best * 100)}%` : l.tries ? `Best ${Math.round(l.best * 100)}%` : 'Not started')), await this.lesson(first.id));
  }
  async lesson(id) {
    const l = await attempt(() => api('lesson', { id }));
    if (!l) return empty('There is no such lesson', 'Choose another one from the list.');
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
    return h('article.reading', h('h2', l.title), l.body.map(p => h('p', p)), l.limits ? h('p.notice', h('b', 'In this simulation: '), l.limits) : null, l.rules.length ? h('p.src', 'Rules: ', l.rules.map((r, i) => [i ? ', ' : '', h('a', { href: '#/office/library/' + r.id }, r.title)])) : null, h('h3', 'Test'), form);
  }
  async library(o) {
    const q = h('input', { type: 'search', 'aria-label': 'Search', placeholder: 'Search procedures' }), status = h('select', { 'aria-label': 'Status' }, [['', 'Any status'], ['verified', 'Verified'], ['simplified', 'Simplified here'], ['unverified', 'Not verified'], ['game', "The game's own"]].map(([v, t]) => h('option', { value: v }, t)));
    const marks = new Set(o.bookmarks), kinds = { verified: ['good', 'Verified in the cited edition'], simplified: ['plain', 'Simplified in this simulation'], unverified: ['warn', 'Source not read: for reference only'], game: ['plain', "The game's own rule"] };
    const view = split('Procedures', [], [], [q, status]), list = view.querySelector('.rows'), detail = view.querySelector('.split-detail');
    let rules = [], at = this.item;
    const draw = () => {
      const r = rules.find(r => r.id === at) || rules[0];
      list.replaceChildren(...rules.map(x => { const a = line('#/office/library/' + x.id, x === r, x.title, marks.has(x.id) ? '★' : '', `${x.source}${x.section ? ' ' + x.section : ''}`); a.addEventListener('click', e => { if (e.ctrlKey || e.metaKey) return; e.preventDefault(); at = x.id; history.replaceState(null, '', a.getAttribute('href')); draw(); }); return a; }));
      detail.replaceChildren(r ? h('article.reading', h('small', `${r.source}${r.section ? ' ' + r.section : ''}${r.edition ? ', edition ' + r.edition : ''}`), h('h2', r.title), h('p', r.summary), facts([['Status', h('em.' + (kinds[r.status]?.[0] || 'plain'), kinds[r.status]?.[1] || r.status)], ['In shifts', { observed: 'Checked', partial: 'Partly checked', not_observed: 'Not checked' }[r.observability]], r.sees ? ['What is looked at', sentence(r.sees)] : null]), r.enforced && !r.graded ? h('p.notice', 'Not scored now: ' + r.why) : null,
        h('div.row', h('button', { type: 'button', 'aria-pressed': String(marks.has(r.id)), onclick: async () => { const on = !marks.has(r.id); if (await attempt(() => api('bookmark', { rule: r.id, on }))) { on ? marks.add(r.id) : marks.delete(r.id); draw(); } } }, marks.has(r.id) ? '★ Bookmarked' : 'Bookmark'), r.url ? h('a.button', { href: r.url, target: '_blank', rel: 'noopener noreferrer' }, 'Open the source') : null), h('p.src', 'A summary in our own words. The source is what counts, and only for real controllers.')) : empty('Nothing found', 'Try another word or status.'));
    };
    const load = async () => { const rs = await attempt(() => api('library', { query: q.value, status: status.value })); if (rs) { rules = rs; draw(); } };
    let t; q.addEventListener('input', () => { clearTimeout(t); t = setTimeout(load, 200); }); status.addEventListener('change', load);
    await load();
    return view;
  }

  // --- News and messages -------------------------------------------------

  news(o) {
    const all = o.bulletin, item = this.item && all.find(i => i.id === this.item), mark = i => { if (i && !i.read) setTimeout(() => attempt(() => api('read', { items: [i.id] })), 1200); };
    if (!all.length) return empty('Nothing has happened yet', 'News comes from what happens in the simulated world. Work a shift or let time pass.', h('a.button', { href: '#/office/schedule' }, 'Let time pass'));
    const scope = i => i.scope === 'local' ? 'Richmond' : capital(i.scope), tease = i => h('a.story' + (i.read ? '' : '.new'), { href: '#/office/news/' + i.id, 'data-key': 'n' + i.id }, h('small', `${scope(i)} · ${when(i.at)}`), h('b', i.title));
    if (item) {
      mark(item);
      return h('div.paper', h('article.reading', h('small.kicker', scope(item)), h('h2.headline', item.title), h('p.src', `${when(item.at)} · Simulated news`), item.text.split('\n\n').map(p => h('p', p)), h('p.src', 'It happened in the simulated world only.')), h('aside', h('h3', 'Latest'), all.filter(i => i !== item).slice(0, 7).map(tease)));
    }
    const f = this.scope || '', list = all.filter(i => !f || i.scope === f), [lead, ...rest] = list;
    this.tools = segments('Section', [['', 'All'], ['local', 'Richmond'], ['national', 'National']], f, v => { this.scope = v; this.load(); });
    if (!lead) return empty('Nothing in this section', 'Choose another one.');
    return h('div.paper', h('div', h('a.lead' + (lead.read ? '' : '.new'), { href: '#/office/news/' + lead.id, 'data-key': 'n' + lead.id }, h('small.kicker', scope(lead)), h('h2.headline', lead.title), h('p', lead.text), h('small', when(lead.at))),
      h('div.stories', rest.slice(0, 12).map(i => h('a.story' + (i.read ? '' : '.new'), { href: '#/office/news/' + i.id, 'data-key': 'n' + i.id }, h('small', `${scope(i)} · ${when(i.at)}`), h('b', i.title), h('p', cutTo(i.text, 170))))), h('p.src', 'All of this happened in the simulated world. None of it is real.')),
    h('aside', h('h3', 'Around Richmond'), all.filter(i => i.scope === 'local' && i !== lead).slice(0, 6).map(tease), all.some(i => i.scope === 'local' && i !== lead) ? null : h('p.none', 'Nothing local.')));
  }
  messages(o) {
    const box = this.inbox || '', find = (this.find || '').toLowerCase(), all = o.inbox.filter(m => (!box || !m.read) && (m.from + m.text).toLowerCase().includes(find)).sort((a, b) => a.at < b.at ? 1 : -1), m = o.inbox.find(m => String(m.id) === this.item) || all[0];
    if (!o.inbox.length) return empty('No messages', 'Your trainers, supervisors and coworkers write to you here.');
    if (m && !m.read && this.marked !== m.id) { this.marked = m.id; setTimeout(() => attempt(() => api('read', { messages: [m.id] })), 1200); }
    const from = m && o.roster.find(p => p.name === m.from), about = m?.ref && o.cases.some(c => c.id === m.ref) ? ['Open the review', '#/office/reviews/' + m.ref] : m?.ref && o.sessions.some(s => s.id === m.ref) ? ['Open the debriefing', '#/office/sessions/' + m.ref] : m?.ref && o.inquiries.some(q => q.id === m.ref) ? ['Open the pilot deviation', '#/office/inquiries/' + m.ref] : null;
    return split('Messages', all.length ? all.map(x => line('#/office/messages/' + x.id, x === m, capital(x.from), day(x.at), cutTo(x.text, 96), x.read ? '' : 'new')) : h('p.none', 'Nothing matches.'),
      m ? h('article.reading.mail', h('header', h('i.face', { 'aria-hidden': 'true' }, m.from.split(' ').map(w => w[0]).slice(0, 2).join('').toUpperCase()), h('div', h('h2', capital(m.from)), h('small', from ? roleName(from) : 'To you')), h('time', when(m.at))), m.text.split('\n').map(p => h('p', p)), about ? h('div.row', h('a.button', { href: about[1] }, about[0])) : null) : empty('No message selected', 'Choose one from the list.'),
      [h('input', { type: 'search', 'aria-label': 'Search messages', placeholder: 'Search', 'data-key': 'find', value: this.find || '', oninput: e => { this.find = e.target.value; clearTimeout(this.wait); this.wait = setTimeout(() => this.load(), 250); } }), segments('Which', [['', 'All'], ['new', 'Unread']], box, v => { this.inbox = v; this.load(); })]);
  }

  // --- The facility ------------------------------------------------------

  facility(o) {
    const f = app.field, which = this.flow || '', by = this.sort || 'at', list = o.flights.filter(x => !which || (which === 'in') === x.arrives).sort((a, b) => a[by] < b[by] ? -1 : a[by] > b[by] ? 1 : 0);
    this.name = title(f.name || 'Facility');
    const map = f.runways.length ? new Surface(f, { pad: { left: 20, right: 20, top: 18, bottom: 18 }, tags: false, plain: true }) : null;
    if (map) { this.views.push(map); map.update([], { runways: [] }, 0); }
    const head = (k, t) => h('th', { 'aria-sort': by === k ? 'ascending' : undefined }, h('button.quiet', { type: 'button', 'data-key': 'sort' + k, onclick: () => { this.sort = k; this.load(); } }, t));
    return h('div.facility', h('div', facts([['Airport', f.airport || f.id], ['Runways', f.runways.map(r => r.id).join(', ') || 'none'], ['Elevation', f.elevation_ft ? Math.round(f.elevation_ft) + ' ft' : 'unknown'], ['Next 12 hours', `${o.flights.filter(x => x.arrives).length} arrivals, ${o.flights.filter(x => !x.arrives).length} departures`]]),
      panel('Traffic', segments('Flights', [['', 'All'], ['in', 'Arrivals'], ['out', 'Departures']], which, v => { this.flow = v; this.load(); }), h('div.table', { 'data-scroll': 'flights', tabindex: 0, 'aria-label': 'Flights' }, h('table.pickable.flights', h('thead', h('tr', head('at', 'Time'), h('th', 'Planned'), head('cs', 'Flight'), head('other', 'From or to'), head('type', 'Type'), head('stage', 'Now'))), h('tbody', list.flatMap(x => {
        const late = Math.round((new Date(x.at) - new Date(x.sched)) / 6e4), on = this.open === x.cs + x.arrives, t = (n, v) => v ? h('span', n + ' ', h('b', zulu(v) + 'Z')) : null;
        return [h('tr' + (on ? '.on' : ''), { onclick: () => { this.open = on ? '' : x.cs + x.arrives; this.load(); } }, h('td', zulu(x.at) + 'Z'), h('td' + (late >= 15 ? '.warn' : ''), zulu(x.sched) + 'Z'), h('td', h('button.quiet', { type: 'button', 'data-key': 'f' + x.cs + x.arrives, 'aria-expanded': String(on) }, h('b', x.cs))), h('td', (x.arrives ? 'from ' : 'to ') + bare(x.other)), h('td', x.type), h('td', capital(x.stage), late >= 15 ? h('small', x.because || 'late') : null)),
          on ? h('tr.more', h('td', { colspan: 6 }, h('p', `${capital(x.kind)} · ${x.tail}${x.tries > 1 ? ` · left the gate ${x.tries} times` : ''}${late >= 5 ? ` · ${late} minutes behind plan` : late < 0 ? ` · ${-late} minutes early` : ''}${x.because && late >= 5 ? ': ' + x.because : ''}`), h('p.oooi', t('Out', x.out), t('Off', x.off), t('On', x.on), t('In', x.in)),
            (x.turn || []).length ? h('ol.turn', x.turn.map(a => h('li' + (new Date(a.to) <= new Date(o.now) ? '.done' : new Date(a.from) <= new Date(o.now) ? '.now' : '') + (a.snag ? '.warn' : ''), h('time', zulu(a.from) + '–' + zulu(a.to)), h('span', capital(a.what) + (a.snag ? ' (takes longer)' : ''))))) : null)) : null].filter(Boolean);
      })))), h('p.src', o.traffic))),
    h('div', map ? h('section.panel.map', map.canvas) : null,
      panel('On duty', null, o.roster.length ? h('ul.people', o.roster.map(p => h('li', h('i.face', { 'aria-hidden': 'true' }, p.name.split(' ').map(w => w[0]).join('')), h('div', h('b', p.name), h('small', `${roleName(p)} · ${p.years} years`)), h('small', `until ${zulu(p.to)}Z`, h('br'), `trust ${p.trust}`)))) : h('p.none', 'Nobody.')),
      f.notice ? h('details.panel', h('summary', 'Where the map is from'), h('ul.plain', (f.sources || []).map(x => h('li', h('span', h('b', x.title), h('br'), capital(x.covers)), h('small', { official: 'published', 'chart-derived': 'from the chart' }[x.verification] || 'approximate')))), h('p.src', f.notice)) : null));
  }

  // --- Records -----------------------------------------------------------

  records(o) {
    const f = this.only || '', list = o.sessions.filter(s => !f || (f === 'practice') === (s.kind === 'practice'));
    if (!o.sessions.length) return empty('No shifts yet', 'Every shift and practice you finish is kept here, with a debriefing and a replay.', h('a.button.main', { href: '#/office/control' }, 'Start one'));
    this.tools = segments('Show', [['', 'All'], ['shift', 'Career'], ['practice', 'Practice']], f, v => { this.only = v; this.load(); });
    const scored = o.sessions.filter(s => s.rated && s.kind !== 'practice');
    return h('div.records', facts([['Hours on position', o.hours.toFixed(1)], ['Career shifts and checks', String(o.sessions.filter(s => s.kind !== 'practice').length)], ['Practice', String(o.sessions.filter(s => s.kind === 'practice').length)], ['Average score', scored.length ? Math.round(scored.reduce((n, s) => n + s.score, 0) / scored.length) : 'none yet']]),
      h('section.panel', h('div.wide', h('table.pickable', h('thead', h('tr', ['Date', 'Length', 'Position', 'Kind', 'Result', 'Review'].map(t => h('th', t)))), h('tbody', list.map(s => h('tr', { onclick: e => { if (!e.target.closest('a')) location.hash = '#/office/sessions/' + s.id; } }, h('td', h('a', { href: '#/office/sessions/' + s.id }, when(s.start))), h('td', lasted(s.seconds)), h('td', this.names(s.positions) || 'Watching'), h('td', capital(s.kind)), h('td', s.rated ? s.score + ' of 100' : 'Not rated', s.passed === true ? ', passed' : s.passed === false ? ', not passed' : ''), h('td', (s.cases || []).map(id => h('a', { href: '#/office/reviews/' + id }, id)))))))), list.length ? null : h('p.none', 'None of this kind.')));
  }
  session() { return debriefing(this).then(d => d || empty('There is no such shift', 'It may belong to another career.')); }
  reviews(o) { return o.cases.length ? h('section.panel', h('p.src', 'A review looks at what led to an event. It is not about blame.'), h('div.rows', o.cases.map(c => line('#/office/reviews/' + c.id, false, c.id + ' · ' + capital(words(c.state)), day(c.at), c.text, c.state === 'awaiting_report' ? 'new' : '')))) : empty('No reviews', 'When something goes wrong on a shift, a review looks at what led to it. It is not about blame.'); }
  inquiries(o) { return o.inquiries.length ? h('section.panel', h('div.rows', o.inquiries.map(q => line('#/office/inquiries/' + q.id, false, q.cs + ' · ' + capital(words(q.state)), day(q.at), q.text)))) : empty('No pilot deviations', 'When a crew does not do what it was cleared to do, the facility finds out why.'); }
  async review() {
    const k = await attempt(() => api('case', { id: this.item }));
    if (!k) return h('p', 'There is no such review.');
    const again = f => async e => { e.preventDefault(); if (await attempt(f)) { this.drawn = false; this.load(); } };
    const text = h('textarea', { rows: 5, required: true, 'aria-label': 'Your report' });
    const factors = ['workload', 'misunderstanding', 'coordination', 'distraction', 'equipment', 'traffic', 'none'].map(f => h('label.check', h('input', { type: 'checkbox', value: f }), f));
    const show = (t, d) => d ? h('section.card', h('h2', t), h('p', `${d.by}: cause ${words(d.cause)}, remedy ${words(d.remedy)}.`), h('ul', (d.reasons || []).map(x => h('li', sentence(x)))), d.lesson ? h('a', { href: '#/office/lessons/' + d.lesson }, 'The lesson') : null) : null;
    this.name = 'Review ' + k.id;
    return h('div.reading', h('h2', k.text), h('p.src', `${when(k.opened)}, ${words(k.state)}, `, h('a', { href: '#/office/library/' + k.rule }, 'the rule'), ', ', h('a', { href: '#/office/sessions/' + k.session }, 'the session')),
      h('section', h('h2', 'What is known'), h('p', `${k.evidence.aircraft} aircraft on your frequencies. Weather: ${k.evidence.weather || 'none recorded'}.`), (k.evidence.doubts || []).length ? h('p', 'Doubts: ' + k.evidence.doubts.join('; ') + '.') : null, h('ol.transcript', (k.evidence.transcript || []).map(l => h('li', l))), known(k.evidence.known)),
      k.form ? h('section.card', h('h2', 'Your report'), h('p', k.form.text), k.form.factors?.length ? h('p.src', k.form.factors.join(', ')) : null) : null,
      k.state === 'awaiting_report' ? h('form', { onsubmit: e => again(() => api('report', { id: k.id, text: text.value, factors: factors.map(l => l.firstChild).filter(i => i.checked).map(i => i.value) }))(e) }, h('h2', 'Your view'), h('p', 'Say what happened and why, in your own words.'), text, h('fieldset', h('legend', 'What played a part'), factors), h('button.main', { type: 'submit' }, 'Hand in')) : null,
      show('Decision', k.decision), k.appeal ? h('section.card', h('h2', 'Your appeal'), h('p', k.appeal.text)) : null, show('Second review', k.second),
      k.state === 'decided' && !k.appeal ? h('form', { onsubmit: e => again(() => api('appeal', { id: k.id, text: text.value }))(e) }, h('p', 'You can accept the decision, or have somebody else look at it.'), text, h('div.row', h('button.main', { type: 'button', onclick: e => again(() => api('accept', { id: k.id }))(e) }, 'Accept'), h('button', { type: 'submit' }, 'Appeal'))) : null);
  }

  async inquiry() {
    const q = await attempt(() => api('inquiry', { id: this.item }));
    if (!q) return h('p', 'There is no such inquiry.');
    const text = h('textarea', { rows: 4, required: true, 'aria-label': 'Your statement' }), r = q.outcome;
    this.name = 'Pilot deviation ' + q.id;
    return h('div.reading', h('h2', q.text), h('p.src', `${when(q.opened)}, ${words(q.state)}, `, h('a', { href: '#/office/sessions/' + q.session }, 'the shift')),
      h('section', h('h2', 'On the radio'), h('ol.transcript', (q.evidence.transcript || []).map(l => h('li', l))), known(q.evidence.known)),
      (q.statements || []).length ? h('section', h('h2', 'Statements'), h('ul.list', q.statements.map(x => h('li', h('b', x.by || x.from), h('span', x.text))))) : null,
      r ? h('section.card', h('h2', 'What was found'), h('p', `${r.by}: cause ${words(r.cause)}.`), h('ul', (r.findings || []).map(x => h('li', sentence(x)))), h('p', sentence(r.action || '')), r.lesson ? h('a', { href: '#/office/lessons/' + r.lesson }, 'A lesson about it') : null)
        : h('form', { onsubmit: async e => { e.preventDefault(); if (await attempt(() => api('state', { id: q.id, text: text.value }))) { this.drawn = false; this.load(); } } }, h('h2', 'Your statement'), h('p', 'Say what you said, heard and saw.'), text, h('button.main', { type: 'submit' }, 'Hand in')));
  }

  // --- Settings ----------------------------------------------------------

  settings() {
    const parts = [['sound', 'Radio and sound'], ['speech', 'Speech'], ['appearance', 'Appearance'], ['displays', 'Displays'], ['keys', 'Keyboard'], ['about', 'About']], at = parts.find(p => p[0] === this.item)?.[0] || 'sound', l = looks(), again = (k, v) => { look(k, v); this.again(); };
    const body = {
      sound: () => h('div.set', soundSettings(), h('h3', 'Push to talk'), h('p', 'Hold the space bar, or the PTT key in the bar of a display, while you speak. Let go when you are done.')),
      speech: () => h('div.set', speechSetup(() => this.gone || this.page !== 'settings' || this.item !== 'speech')),
      appearance: () => h('div.set', h('h3', 'Appearance'), h('div.themes', [['light', 'Light'], ['dark', 'Dark'], ['system', 'As the system']].map(([v, t]) => h('button.theme.' + v + (l.theme === v ? '.on' : ''), { type: 'button', 'data-key': 'theme' + v, 'aria-pressed': String(l.theme === v), onclick: () => again('theme', v) }, h('i', { 'aria-hidden': 'true' }), t))), h('p.src', 'The displays of a shift stay dark.'), h('h3', 'Size of these pages'), segments('Size', [['1', 'Normal'], ['1.12', 'Larger'], ['1.25', 'Largest']], l.size, v => again('size', v))),
      displays: () => h('div.set', h('h3', 'Displays'), h('p', 'Each position keeps its own maps, windows, brightness and sizes. Change them at the position; “View, Reset this workspace” there puts everything back.')),
      keys: () => h('div.set', h('h3', 'On duty'), h('dl.keys', KEYS.map(([k, t]) => h('div', h('dt', k), h('dd', t))))),
      about: () => h('div.set', h('h3', 'Air Traffic Command'), h('p', NOTICE), h('p', 'It is not connected with the FAA, VATSIM or any airline, and awards no real credential. The displays follow the conventions of real ones and are not copies of them.'), h('p', 'Built on VICE, under the GNU General Public License, version 3. The licenses of everything in it are in the folder “licenses”.'), h('h3', 'Report a problem'), h('p', 'This makes a file with how the program ran and what was said and done in this shift, or in the last one. It has no sound recordings and leaves out your name. It stays on your computer until you give it to somebody.'), h('p', h('a.button', { href: '/api/diagnostics', download: '' }, 'Save a diagnostic file'))),
    }[at]();
    return split('Settings', parts.map(([id, t]) => line('#/office/settings/' + id, id === at, t)), h('div.reading', h('h2', parts.find(p => p[0] === at)[1]), body));
  }
}

// The academy is a file of its own; getters keep working this way.
Object.defineProperties(Office.prototype, Object.getOwnPropertyDescriptors(academy));
