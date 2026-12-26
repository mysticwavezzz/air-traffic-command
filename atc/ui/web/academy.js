// The academy: what to do next, the courses with their lessons and
// examinations, what has been shown so far, and the student's notes. It is a
// part of the office.

import { api, app, attempt, capital, confirmed, day, h, kindName, note, sentence, when, words, zulu } from './core.js';
import { busy, empty, facts, icon, line, panel, segments, split } from './parts.js';
import { Charts, chartsOf } from './charts.js';
import { MODE, cardOf, initials, ruleCard } from './teach.js';

const STATE = { qualified: ['held', 'Qualified', 'check'], 'ready for check': ['ready', 'Ready for the check', 'dot'], 'in training': ['going', 'In training', 'dot'], open: ['going', 'Open', 'dot'], locked: ['shut', 'Locked', 'lock'], unavailable: ['shut', 'Unavailable', 'close'] };
const PART = { complete: ['held', 'Demonstrated by yourself', 'check'], demonstrated: ['going', 'Practiced with help', 'dot'], taught: ['going', 'Taught, not practiced', 'dot'], unavailable: ['shut', 'Unavailable', 'close'] };
const KIND = { written: 'Written examination', oral: 'Oral examination', practical: 'Practical examination' };
const RESULT = { satisfactory: ['good', 'Satisfactory'], unsatisfactory: ['bad', 'Not satisfactory'], incomplete: ['warn', 'Incomplete'] };
const HOWS = { classroom: 'Explained step by step, with charts and questions.', demonstration: 'The instructor works the position and tells you why. You can take over at any time.', guided: 'You work. The instructor helps when you ask or get stuck.', independent: 'You work alone. This is what counts as demonstrated.' };
const state = (map, v) => map[v] || ['going', capital(v || 'open'), 'dot'];
const tag = ([c, t]) => h('em.' + c, t);

/** Goes to a session: to its position if it has one, or to the classroom. */
async function go(text, verb, body) {
  return busy(text, async () => {
    const r = await api(verb, body), there = () => app.state.lesson?.id === r.id && (!r.shift || app.state.shift);
    if (!there()) await new Promise(done => { const on = () => { if (there()) { app.listeners.delete(on); done(); } }; app.listeners.add(on); });
    location.hash = r.shift ? '#/work/' + r.positions[0] : '#/class';
  });
}
const teach = (id, mode) => go(mode === 'classroom' ? 'Going to the classroom…' : 'Setting up the exercise…', 'teach', { module: id, mode });
const check = (course, c) => c.kind === 'practical' ? go('Setting up the examination…', 'check', { course: course.id, exercise: c.id }) : go('Preparing the questions…', 'paper', { id: c.id });
const modeNow = m => m.unavailable ? '' : !m.progress?.taught || m.progress.taught.startsWith('0001') ? 'classroom' : m.practice && !m.locked ? (m.demo && !m.progress.demo ? 'demonstration' : m.progress.guided ? 'independent' : 'guided') : 'classroom';

export const academy = {
  async academyData() { return this.ac = await attempt(() => api('academy')); },
  /** Whether a session can begin now. */
  get idle() { return !app.state.shift && !app.state.lesson && !this.o.pending; },
  back() { return app.state.lesson ? h('p.notice', h('b', 'A session with the instructor is going on. '), h('a', { href: app.state.shift ? '#/work' : '#/class' }, 'Back to it')) : app.state.shift || this.o.pending ? h('p.notice', 'Finish the shift that is going on before you begin a session.') : null; },

  async academy() {
    const a = await this.academyData();
    if (!a) return empty('The academy does not answer', 'Try again in a moment.');
    const n = a.next, c = n && a.courses.find(c => c.id === n.course), booked = a.booked.filter(b => b.state === 'booked'), solo = a.solos.filter(s => s.active), last = a.attempts.slice(0, 5), rated = a.held.filter(x => x.kind === 'rating').at(-1);
    return h('div.academy', this.back(),
      n ? h('section.next', { 'aria-label': 'Next session' }, h('small', 'Next session'), h('h2', n.title), h('p', `${n.exam ? 'Examination' : MODE[n.mode]} · ${c?.title || ''} · with ${n.exam ? c.examiner : c?.teacher}`), h('p.why', sentence(n.why)),
        h('div.row', h('button.main', { type: 'button', 'data-key': 'next-session', disabled: !this.idle, onclick: () => n.exam ? check(c, c.checks.find(x => x.id === n.exam) || { id: n.exam, kind: 'practical' }) : teach(n.module, n.mode) }, n.exam ? 'Take it' : 'Begin'), n.module ? h('a.button', { href: '#/office/courses/' + n.module }, 'About it') : null))
        : h('section.next', h('small', 'Next session'), h('h2', 'Everything offered is done'), h('p', 'Repeat what you like, or go on with your career.')),
      h('div.cols', h('div', panel('Ratings', h('a', { href: '#/office/courses' }, 'Courses'), h('ol.ladder', a.courses.filter(c => !c.optional).map(c => { const s = state(STATE, c.status); return h('li.' + s[0], h('i', icon(s[2])), h('a', { href: '#/office/courses/' + c.id }, h('b', c.title), h('small', c.missing.length && c.status !== 'locked' ? `${c.missing.length} to go` : c.status === 'locked' ? 'After ' + c.requires.map(r => a.courses.find(x => x.id === r)?.title.split(':')[0]).join(', ') : '')), tag(s)); })),
        h('p.src', a.notice)),
      panel('Endorsements', null, h('ul.plain', a.courses.filter(c => c.optional).map(c => { const s = c.unavailable ? STATE.unavailable : state(STATE, c.status); return h('li', h('a', { href: '#/office/courses/' + c.id }, c.title), tag(s[1] === 'Qualified' ? ['held', 'Complete'] : s)); })), this.solo(a, solo))),
      h('div', booked.length ? panel('Appointments', null, h('ul.plain', booked.map(b => h('li', h('span', h('b', a.titles[b.module]), h('br'), `${MODE[b.mode]} with ${b.with}`, h('br'), when(b.at)), h('span.row', h('button', { type: 'button', disabled: !this.idle, onclick: () => teach(b.module, b.mode) }, 'Begin now'), h('button', { type: 'button', onclick: async () => { if (await attempt(() => api('book', { cancel: b.id }))) this.again(); } }, 'Cancel')))))) : null,
        panel('Last sessions', h('a', { href: '#/office/progress' }, 'All'), last.length ? h('div.rows', last.map(t => this.tried(t))) : h('p.none', 'You have not had one yet.')),
        panel('Training department', null, h('ul.people', a.staff.map(p => h('li', h('span.face', initials(p.name)), h('span', h('b', p.name), p.text), h('small', capital(p.role))))), h('p.src', 'They are made up. No real controller or instructor is meant.')))));
  },
  solo(a, active) {
    const kinds = ['ground', 'tower', 'approach', 'center'];
    return h('div.solo', h('p', active.length ? active.map(s => `Solo endorsement for ${kindName[s.kind]}, until ${day(s.until)}.`).join(' ') : 'A solo endorsement lets you work one position by yourself for a month before the examination. It takes three satisfactory sessions alone on the position.'),
      h('div.row', (active.length ? active.map(s => s.kind) : kinds).map(k => h('button', { type: 'button', 'data-key': 'solo-' + k, onclick: async () => { if (await attempt(() => api('endorse', { kind: k }))) { note(active.length ? 'It is extended by a week.' : `You have a solo endorsement for ${kindName[k]}.`, 'good'); this.again(); } } }, active.length ? 'Extend it' : kindName[k]))));
  },
  tried(t) { const r = RESULT[t.outcome]; return line('#/office/progress/' + t.id, false, t.title, t.abandoned ? 'left early' : t.mode === 'classroom' ? '' : t.mode === 'demonstration' ? 'demonstration' : r ? `${r[1].toLowerCase()}, ${t.score}` : '', `${MODE[t.mode]}${t.assisted && t.mode !== 'guided' ? ', with help' : ''} · ${when(t.at)}`); },

  // --- Courses -------------------------------------------------------------

  async courses() {
    const a = await this.academyData();
    if (!a) return empty('The academy does not answer', 'Try again in a moment.');
    const all = a.courses.flatMap(c => [...c.modules, ...c.checks].map(x => [x, c])), [x, course] = all.find(([x]) => x.id === this.item) || [null, a.courses.find(c => c.id === this.item) || a.courses.find(c => c.id === a.next?.course) || a.courses[0]];
    const list = a.courses.map(c => { const s = c.unavailable ? STATE.unavailable : state(STATE, c.status); return [line('#/office/courses/' + c.id, !x && c === course, c.title, s[1] === 'Qualified' && !c.rating ? 'Complete' : s[1]), c === course ? h('div.inside', c.modules.map(m => { const p = state(PART, m.unavailable ? 'unavailable' : m.status); return line('#/office/courses/' + m.id, m === x, m.title, m.minutes + ' min', p[1] === 'Open' ? 'Not begun' : p[1]); }), c.checks.map(k => line('#/office/courses/' + k.id, k === x, KIND[k.kind], k.passed ? '✓ Passed' : k.questions ? k.questions + ' questions' : k.minutes + ' min', k.title))) : null]; });
    return split('Courses', list, !x ? this.course(a, course) : x.kind ? this.exam(a, course, x) : await this.module(a, course, x));
  },
  course(a, c) {
    const s = c.unavailable ? STATE.unavailable : state(STATE, c.status), award = c.rating;
    return h('article.reading', this.back(), h('h2', c.title), h('p', c.about), facts([['Status', tag(s)], ['Taught by', c.teacher], ['Examined by', c.examiner], c.facility ? ['Facility', c.facility.replace(/^K(?=...$)/, '')] : null]),
      c.unavailable ? h('p.notice', h('b', 'Not in this version. '), c.unavailable) : null,
      c.missing.length ? [h('h3', 'Still to do'), h('ul.needs', c.missing.map(m => h('li', icon('dot'), h('span', sentence(m)), h('small'))))] : null,
      award ? h('p.src', 'It ends with written, practical and oral examinations by somebody who has not taught you. What you hold then is a record in this game. It is no VATSIM rating and no FAA certificate.') : h('p.src', 'It gives no rating.'));
  },
  async module(a, c, m) {
    const d = await attempt(() => api('academy_module', { id: m.id }));
    if (!d) return empty('There is no such lesson', 'Choose another one from the list.');
    const p = m.progress || {}, may = this.idle && !m.unavailable, best = modeNow(m), sure = async (mode, hours) => { if (await attempt(() => api('book', { module: m.id, mode, hours }))) { note('It is with your appointments.', 'good'); this.again(); } };
    const modes = [['classroom', m.steps > 0, ''], ['demonstration', m.demo, m.locked], ['guided', m.practice, m.locked], ['independent', m.practice, m.locked]].filter(x => x[1]);
    return h('article.reading.module', this.back(), h('p.kicker', c.title), h('h2', m.title), h('p', m.goal), d.limits ? h('p.notice', h('b', 'In this simulation: '), d.limits) : null, m.unavailable ? h('p.notice', h('b', 'Not in this version. '), m.unavailable) : null,
      m.unavailable ? null : h('div.modes', modes.map(([mode, , locked]) => h('div' + (mode === best ? '.best' : ''), h('b', MODE[mode]), h('p', HOWS[mode]), h('div.row', h('button' + (mode === best ? '.main' : ''), { type: 'button', 'data-key': 'go-' + mode, disabled: !may || !!locked, title: locked ? sentence(locked) : '', onclick: () => teach(m.id, mode) }, mode === 'classroom' ? 'Begin' : mode === 'demonstration' ? 'Watch' : 'Practice'),
        mode === 'classroom' || locked ? null : h('button', { type: 'button', 'data-key': 'book-' + mode, title: 'Puts it on your list for tomorrow. Nothing keeps you from doing it now', onclick: () => sure(mode, 24) }, 'Book')), h('small', { classroom: p.taught && !p.taught.startsWith('0001') ? 'Done' : '', demonstration: p.demo ? 'Seen ' + p.demo + '×' : '', guided: p.guided ? 'Done ' + p.guided + '×' : '', independent: p.independent ? 'Satisfactory ' + p.independent + '×' : p.failed ? 'Not yet satisfactory' : '' }[mode])))),
      m.locked && m.practice ? h('p.src', sentence(m.locked)) : null,
      d.brief ? [h('h3', 'The exercise'), h('p', d.brief), facts([['Length', d.minutes + ' min'], ['Needed', d.score + ' of 100'], ['Difficulty', m.difficulty + ' of 5'], d.shows.length ? ['Has to be seen', d.shows.map(w => `${words(w.what)} ×${w.least}`).join(', ')] : null]), d.solutions ? h('p.src', d.solutions) : null] : null,
      d.charts.length ? [h('h3', 'Charts'), h('div.row', d.charts.map(id => h('a.button', { href: '#/office/library2/chart:' + id }, id)))] : null,
      d.rules.length ? h('details.rules', h('summary', `The rules behind it (${d.rules.length})`), d.rules.map(r => ruleCard(r))) : null,
      d.quiz.length ? [h('h3', 'Questions about it'), p.quiz ? h('p.src', `Best so far: ${p.quiz}%`) : null, this.quizOf(m.id, d.quiz)] : null);
  },
  quizOf(id, qs) {
    const result = h('div', { role: 'status' }), form = h('form.quiz', { onsubmit: async e => {
      e.preventDefault();
      const a = qs.map((_, i) => { const x = form.querySelector(`input[name=q${i}]:checked`); return x ? +x.value : -1; });
      if (a.includes(-1)) return note('Answer every question first.', 'bad');
      const r = await attempt(() => api('module_quiz', { module: id, answers: a }));
      if (!r) return;
      qs.forEach((_, i) => { const w = (r.wrong || {})[qs[i].id]; form.querySelectorAll('.why')[i].replaceChildren(h('p.' + (w === undefined ? 'good' : 'bad'), w === undefined ? 'Right.' : 'Not right. ' + (w || 'Look at it again in the lesson.'))); });
      result.replaceChildren(h('p.card.' + (r.passed ? 'good' : 'warn'), `${r.percent}%: ${r.passed ? 'passed.' : 'not passed; 80% are needed. Repeat the lesson and try once more.'}`));
    } }, qs.map((q, i) => h('fieldset', h('legend', `${i + 1} of ${qs.length}. ${q.text}`), (q.options || []).map((x, j) => h('label.check', h('input', { type: 'radio', name: 'q' + i, value: String(j) }), x)), h('div.why'))), h('button.main', { type: 'submit', 'data-key': 'quiz-in' }, 'Hand in'), result);
    return form;
  },
  exam(a, c, x) {
    const ready = ['ready for check', 'qualified', 'in training', 'open'].includes(c.status), rows = a.exams.filter(e => e.exam === x.id);
    return h('article.reading', this.back(), h('p.kicker', c.title), h('h2', x.title), h('p', x.kind === 'written' ? `${x.questions} questions from a larger set, ${x.pass}% are needed. You are told the subjects to look at again, not the answers.` : x.kind === 'oral' ? `${x.questions} questions that you answer in your own words. ${x.pass}% are needed.` : x.about),
      facts([['Examiner', c.examiner], x.minutes ? ['Length', x.minutes + ' min'] : null, ['Needed', x.kind === 'practical' ? x.pass + ' of 100, and no critical failure' : x.pass + '%'], ['Passed', x.passed ? 'yes' : 'no']]),
      h('p.notice', x.kind === 'practical' ? 'During the examination nobody helps, and no score is shown. The debriefing comes at the end.' : 'No help is given during the examination.'),
      c.missing.length && !x.passed ? h('details', h('summary', 'What has to be done first'), h('ul', c.missing.map(m => h('li', sentence(m))))) : null,
      h('div.row', h('button.main', { type: 'button', 'data-key': 'take', disabled: !this.idle || !ready, onclick: () => check(c, x) }, x.passed ? 'Take it again' : 'Take it')),
      rows.length ? [h('h3', 'Taken'), h('ul.plain', rows.map(e => this.sitting(e, a)))] : null);
  },
  sitting(e, a) { return h('li', h('span', h('b', a.titles[e.exam] || e.exam), h('br'), when(e.at), e.examiner ? ', ' + e.examiner : '', e.void ? [h('br'), sentence(e.void)] : null, e.wrong?.length ? [h('br'), 'Look again at: ', [...new Set(e.wrong)].map(w => this.nameOf(w)).join('; ')] : null), h('em.' + (e.void ? 'shut' : e.passed ? 'held' : 'bad'), e.void ? 'no result' : `${e.percent}%, ${e.passed ? 'passed' : 'not passed'}`)); },
  nameOf(id) { return this.ac?.titles[id] || capital(words(id.replaceAll('-', ' '))); },

  // --- Progress --------------------------------------------------------------

  async progress() {
    if (this.item && !['exams'].includes(this.item)) return this.debrief();
    const a = await this.academyData();
    if (!a) return empty('The academy does not answer', 'Try again in a moment.');
    const areas = Object.groupBy(a.skills, s => s.area), d = this.item === 'exams' && app.done?.sitting;
    return h('div.academy', d ? h('section.next', h('small', 'Result'), h('h2', d.void ? 'No result' : d.passed ? 'Passed' : 'Not passed'), h('p', `${a.titles[d.exam]}: ${d.percent}%`), app.done.text ? h('p', app.done.text) : null, h('div.row', h('a.button.main', { href: '#/office/academy' }, 'Go on'))) : null,
      a.held.length ? panel('Held', null, h('ul.plain', a.held.map(x => h('li', h('span', h('b', x.title), h('br'), x.how), h('small', day(x.at)))))) : null,
      h('div.cols', panel('What you have shown', null, a.skills.length ? Object.entries(areas).map(([k, l]) => [h('h3', capital(k)), h('ul.skills', l.map(s => h('li', h('span', s.title), h('span.dots', { title: 'The last sessions that had to do with it', 'aria-label': `${(s.recent || []).filter(Boolean).length} of the last ${(s.recent || []).length} went well` }, (s.recent || []).slice(-6).map(x => h('i.' + (x ? 'ok' : 'no'), x ? '●' : '○'))), h('small', `${s.shown} by yourself${s.assisted ? `, ${s.assisted} with help` : ''}${s.errors ? `, ${s.errors} errors` : ''}`))))]) : h('p.none', 'Practice something, and it is kept here what you did and did not do.')),
        h('div', panel('Sessions', null, a.attempts.length ? h('div.rows', a.attempts.map(t => this.tried(t))) : h('p.none', 'None yet.')), panel('Examinations', null, a.exams.length ? h('ul.plain', a.exams.map(e => this.sitting(e, a))) : h('p.none', 'None yet.')))));
  },
  /** What came of a session: the result, two or three things to work on, and
   *  what happened in the order it did. */
  async debrief() {
    const done = app.done, r = this.item === 'result' ? done && { attempt: done.attempt, title: done.attempt.title || '', competencies: {} } : await attempt(() => api('attempt', { id: this.item }));
    if (!r) return empty('There is no such session', 'It may have been deleted.');
    if (!this.ac) await this.academyData();
    const t = r.attempt, j = t.judged, mine = done?.attempt.id === t.id && done, out = RESULT[j?.outcome], title = r.title || this.ac?.titles[t.exercise] || this.ac?.titles[t.module] || '', name = id => r.competencies[id] || this.nameOf(id);
    this.name = 'Debriefing';
    if (t.mode === 'classroom' || !j) return h('article.reading', h('p.kicker', `${MODE[t.mode]} with ${t.with} · ${when(t.at)}`), h('h2', title), mine?.text ? h('p', mine.text) : null, t.abandoned ? h('p', sentence(t.abandoned)) : null, mine?.quiz?.length ? h('p.notice', 'There are questions about this lesson. They take a minute.') : null, h('div.row', h('a.button.main', { href: '#/office/courses/' + t.module }, mine?.quiz?.length ? 'To the questions' : 'Go on'), h('a.button', { href: '#/office/academy' }, 'Academy')));
    const show = this.show || 'all', of = { all: () => true, wrong: i => ['student error', 'not shown'].includes(i.status), good: i => ['passed', 'assisted'].includes(i.status), open: i => !['student error', 'not shown', 'passed', 'assisted'].includes(i.status) }, items = j.items.filter(of[show]);
    const answer = h('div.answers', { role: 'log' }), q = h('input', { type: 'text', maxlength: 400, 'data-key': 'discuss', placeholder: 'Why was that wrong? What should I practice?', 'aria-label': 'Ask the instructor about this session' });
    const parts = (j.report?.parts || []).filter(p => p.rated !== false);
    return h('div.debriefing', h('header', h('p.kicker', `${MODE[t.mode]} with ${t.with} · ${when(t.at)} · ${t.minutes} min`), h('h2', title)),
      h('div.verdict', t.mode === 'demonstration' ? null : h('div.score', t.judged.outcome === 'incomplete' ? [h('b', '–'), h('small', 'no result')] : [h('b', j.score), h('small', 'of 100')]), h('div', h('h2.' + (out?.[0] || ''), t.mode === 'demonstration' ? 'Demonstration' : out?.[1] || ''), h('p', mine?.text || (j.critical ? 'There was a critical failure.' : '')), mine?.awards?.length ? h('p.good', mine.awards.map(a => 'You have earned: ' + a).join('. ') + '.') : null, (t.spans || []).length ? h('p', `The instructor ${t.spans.some(s => s.what === 'demonstration') ? 'had the controls or helped' : 'helped'} ${t.spans.length}×. What was done with help is not counted as your own.`) : null)),
      j.deficient?.length && !j.priorities?.length ? panel('What has to be better', null, h('ul', j.deficient.map(d => h('li', sentence(d))))) : null,
      j.priorities?.length ? panel('Work on this first', null, h('ol.priorities', j.priorities.slice(0, 3).map(p => h('li', h('div', h('b', p.title), h('p', sentence(p.why))), p.module ? h('a.button', { href: '#/office/courses/' + p.module }, 'Lesson') : null)))) : null,
      h('div.row', t.exercise && t.mode !== 'exam' ? h('button.main', { type: 'button', 'data-key': 'repeat', disabled: !this.idle, onclick: () => teach(t.module, t.mode) }, 'Repeat it') : null, h('a.button', { href: '#/office/academy' }, 'Next session'), t.session ? h('a.button', { href: '#/office/sessions/' + t.session }, 'Replay') : null),
      panel('Ask the instructor', null, answer, h('form.write', { onsubmit: async e => { e.preventDefault(); const text = q.value.trim(); if (!text) return; q.value = ''; const v = await attempt(() => api('discuss', { attempt: t.id, text })); if (v) answer.append(h('p.asked', text), h('p', h('b', t.with.split(' ')[0] + ': '), v.text)); } }, q, h('button', { type: 'submit' }, 'Ask'))),
      panel('What happened', segments('Show', [['all', 'All'], ['wrong', 'To improve'], ['good', 'Done well'], ['open', 'Not judged']], show, v => { this.show = v; this.again(); }), items.length ? h('ol.timeline', items.map(i => h('li.' + (of.wrong(i) ? 'bad' : of.good(i) ? 'good' : 'open'), h('time', i.at && !i.at.startsWith('0001') ? zulu(i.at, true) : ''), h('div', h('b', i.callsign ? i.callsign + ' · ' : '', name(i.competency)), h('p', sentence(i.text)), i.rule ? h('details', { ontoggle: async e => { if (e.target.open && !e.target.dataset.got) { e.target.dataset.got = '1'; const c = await cardOf(i.rule); if (c) e.target.append(ruleCard(c)); } } }, h('summary', i.cite || 'The rule')) : null), h('em', i.status + (i.severity && of.wrong(i) ? ', ' + i.severity : ''))))) : h('p.none', 'Nothing of that kind.')),
      parts.length ? h('details', h('summary', 'How the points are made up'), h('ul.plain', parts.map(p => h('li', h('span', capital(words(p.name || p.what || p.id || ''))), h('small', String(p.score ?? '')))))) : null,
      h('div.row', h('button.quiet', { type: 'button', onclick: async () => { if (await confirmed('Delete this session?', 'It goes from your history. What you hold and have shown stays.', 'Delete it') && await attempt(() => api('forget', { what: 'attempt', id: t.id }))) location.hash = '#/office/progress'; } }, 'Delete from the history')));
  },

  // --- Notes and references --------------------------------------------------

  async notebook() {
    const a = await this.academyData();
    if (!a) return empty('The academy does not answer', 'Try again in a moment.');
    const save = async () => { const v = await attempt(() => api('academy_export')); if (!v) return; const url = URL.createObjectURL(new Blob([JSON.stringify(v, null, 1)], { type: 'application/json' })); h('a', { href: url, download: 'training-record.json' }).click(); setTimeout(() => URL.revokeObjectURL(url), 5000); };
    const t = h('textarea', { rows: 3, 'data-key': 'new-note', placeholder: 'A new note', 'aria-label': 'A new note', maxlength: 4000 });
    return h('div.academy', h('div.cols', panel('Your notes', null, h('form.note-form', { onsubmit: async e => { e.preventDefault(); if (t.value.trim() && await attempt(() => api('keep_note', { text: t.value, marks: false }))) this.again(); } }, t, h('div.row', h('button', { type: 'submit', 'data-key': 'keep-note' }, 'Keep it'))),
      a.notes.length ? h('ul.notes-list', a.notes.map(n => h('li', h('p', n.text), h('small', `${n.by} · ${when(n.at)}${n.module ? ' · ' : ''}`, n.module ? h('a', { href: '#/office/courses/' + n.module }, a.titles[n.module]) : null, n.chart ? [' · ', h('a', { href: '#/office/library2/chart:' + n.chart }, 'chart ' + n.chart)] : null, n.drawn?.length ? ` · ${n.drawn.length} marks` : ''), h('button.quiet', { type: 'button', onclick: async () => { if (await attempt(() => api('forget', { what: 'note', id: String(n.id) }))) this.again(); } }, 'Delete')))) : h('p.none', 'You can also keep notes, with what is drawn, while a session goes on.')),
    panel('Your training record', null, h('p', 'It is a part of this career and is kept only on this computer. No account and no network has it.'), h('div.row', h('button', { type: 'button', 'data-key': 'export', onclick: save }, 'Save a copy'), h('button', { type: 'button', 'data-key': 'forget-all', onclick: async () => { if (await confirmed('Delete the whole training record?', 'Lessons, examinations, ratings of the academy, notes and appointments are deleted. The rest of the career stays. This cannot be undone.', 'Delete all of it') && await attempt(() => api('forget', { what: 'everything', id: '' }))) { note('The training record is empty.', 'good'); this.again(); } } }, 'Delete all of it')))));
  },
  async library2() {
    const c = this.charts_ = await chartsOf('KRDU'), at = (this.item || '').startsWith('chart:') ? this.item.slice(6) : c?.charts[0]?.id;
    if (!c) return empty('No charts', 'None came with this copy.');
    const v = new Charts(c, { room: true, picked: id => { if (id) history.replaceState(null, '', '#/office/library2/chart:' + id); } });
    this.views.push(v); v.open(at);
    return h('div.chart-page', v.el);
  },
};
