// The instructor: a panel beside the display with what they say and what one
// can ask, and the room for lessons and examinations that need no position.
// Nothing here goes to the radio; the instructor has a key of their own.

import { api, app, attempt, capital, confirmed, dialog, h, mount, note, sentence, span, zulu } from './core.js';
import { Charts, chartsOf } from './charts.js';
import { Frames, drawMarks, pen } from './marks.js';
import { keep, prefs } from './prefs.js';
import { Radio } from './radio.js';
import { popup } from './windows.js';

export const MODE = { classroom: 'Classroom', demonstration: 'Demonstration', guided: 'Guided practice', independent: 'Independent practice', exam: 'Examination' };
const cards = new Map();
export const cardOf = id => { if (!cards.has(id)) cards.set(id, api('rule_card', { id }).catch(() => { cards.delete(id); return null; })); return cards.get(id); };
export const initials = n => (n || '?').split(' ').map(w => w[0]).join('').slice(0, 2);
const frames = () => new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done)));

/** A rule as a card, with where it stands and how sure that is. */
export function ruleCard(c, more) {
  return h('article.rule', { 'data-rule': c.id }, h('header', h('b', c.title), h('small', { title: c.status === 'verified' ? 'Read in the publication itself' : 'Not checked against the publication' }, c.status === 'verified' ? 'verified' : c.status.replaceAll('_', ' '))), h('p', c.text),
    h('footer', [c.source, c.section, c.edition].filter(Boolean).join(', '), c.in_force ? '' : ' · ' + (c.why || 'not in force now'), more || null));
}

export class Teacher {
  /** o: radio; stage, where the lesson itself is shown if not in the panel;
   *  view(), the map that is marked; open(panel), select(callsign) and
   *  charts(), which resolves to the chart viewer. */
  constructor(o) {
    this.o = o; this.seen = -1; this.said = 0; this.p = prefs('teacher', { small: false, marks: true, log: false });
    const b = (key, text, title, f, cls = '') => h('button' + cls, { type: 'button', 'data-key': 'i-' + key, title, onclick: f }, text);
    this.head = h('header'); this.now = h('div.now', { role: 'log', 'aria-live': 'polite' }); this.moves = h('div.moves'); this.log = h('ol.log'); this.foot = h('div.foot'); this.reply = h('p.reply', { role: 'status' });
    this.mic = h('button.itt', { type: 'button', 'data-key': 'itt', title: 'Hold this or the I key to talk to the instructor. It does not go to the radio', onpointerdown: e => { if (e.button === 0) { e.currentTarget.setPointerCapture(e.pointerId); this.press('pointer'); } }, onpointerup: () => this.release(), onpointercancel: () => this.release() }, h('i', { 'aria-hidden': 'true' }), h('span'));
    this.words = h('input', { type: 'text', maxlength: 500, 'data-key': 'i-words', placeholder: 'or write to the instructor', 'aria-label': 'Write to the instructor' });
    this.form = h('form.write', { onsubmit: e => { e.preventDefault(); const t = this.words.value.trim(); if (t) { this.words.value = ''; this.ask(t); } } }, this.words, h('button', { type: 'submit', 'data-key': 'i-send' }, 'Send'));
    this.more = h('details.log-box', { open: this.p.log, ontoggle: e => { this.p.log = e.target.open; keep('teacher'); } }, h('summary', 'What was said'), this.log);
    this.el = h('aside.teacher', { 'aria-label': 'Instructor' }, this.head, h('div.scroll', o.stage ? null : this.now, this.moves, h('div.talk-to', this.mic, this.form, this.reply), this.more), this.foot);
    if (o.stage) o.stage.append(this.now);
    this.banner = h('div.controls-banner', { role: 'alert', hidden: true });
    this.frames = new Frames();
    this.b = b;
    this.radio = o.radio;
    this.radio.answered = v => this.heard(v);
    this.el.classList.toggle('small', this.p.small && !o.stage);
  }
  get l() { return app.state.lesson; }
  close() { this.gone = true; this.frames.close(); this.stopPen?.(); this.el.remove(); this.banner.remove(); this.charts?.marks([]); const v = this.o.view?.(); if (v) { v.over = null; v.dirty = true; } }

  do(what, more = {}) { return attempt(() => api('instructor', { do: what, ...more })); }

  update() {
    const l = this.l;
    if (this.gone || !l) return;
    if (l.id !== this.id) { this.id = l.id; this.seen = -1; this.said = 0; this.desk = {}; this.radio.hushAside(); this.over = false; if (l.mode === 'demonstration' && app.state.shift.elapsed_s < 5) this.begin(l.id); }
    this.draw(l);
    if (l.revision !== this.seen) { this.seen = l.revision; this.set(l); }
    if (l.saying && l.saying.n !== this.said) { this.said = l.saying.n; if (!this.radio.down) this.radio.tell('instructor ' + l.with, l.saying.n, l.saying.text); }
    if (l.over && l.mode === 'exam' && !this.over) { this.over = true; this.finish(true); }
  }

  /** A demonstration begins by itself, once the instructor has said what it is. */
  async begin(id) {
    const still = () => !this.gone && this.l?.id === id && this.l.control === 'instructor' && !this.l.paused && !app.state.rate;
    for (let i = 0, quiet = 0; i < 150 && quiet < 8 && still(); i++) { await new Promise(r => setTimeout(r, 200)); quiet = i > 20 && !this.radio.telling && !this.radio.down ? quiet + 1 : 0; }
    if (still()) this.do('resume');
  }
  /** Puts on the screen what the lesson wants there, and then says that it is
   *  there: only then is it talked about. */
  async set(l) {
    const d = l.desk, was = this.desk || {}, at = l.revision;
    this.desk = { ...d };
    if (d.panel && d.panel !== was.panel && d.panel !== 'charts') this.o.open?.(d.panel);
    if (d.flight && d.flight !== was.flight) this.o.select?.(d.flight);
    if (d.chart && d.chart !== was.chart) { this.charts = await this.o.charts?.(); await this.charts?.open(d.chart); }
    else if (d.chart && ['map', 'scope'].includes(d.panel) && !this.charts?.docked && l.marks.some(m => m.layer === 'map' && m.by === 'instructor')) this.charts?.aside();
    this.mark(l);
    await frames();
    if (this.gone || this.l?.id !== l.id || this.l.revision !== at) return;
    api('instructor', { do: 'shown', revision: at }).catch(() => {});
  }
  mark(l = this.l) {
    const on = this.p.marks ? l.marks : [], v = this.o.view?.(), map = on.filter(m => m.layer === 'map');
    if (v) { v.over = map.length ? g => drawMarks(g, map, m => v.teach(m), [v.w, v.h]) : null; v.dirty = true; }
    this.charts?.marks(on);
    this.frames.set(on.filter(m => m.layer === 'screen'));
  }

  draw(l) {
    const exam = l.mode === 'exam', theirs = l.control === 'instructor', b = this.b, talks = this.radio.telling, last = l.lines.findLast(x => x.who === 'instructor');
    this.banner.hidden = !theirs && !l.over;
    mount(this.banner, JSON.stringify([theirs, l.with, l.over]), () => theirs ? [h('b', l.with + ' has the controls'), h('span', 'Your microphone and your buttons do nothing now.'), b('take', 'Take the controls back', 'At once, whatever is going on', () => this.take(), '.main')]
      : l.over ? [h('b', 'The time is up'), h('span', exam ? 'The examination ends now.' : 'Finish here, and look at how it went.'), exam ? null : b('finish', 'Finish', 'End the session and see the debriefing', () => this.finish(true), '.main')] : []);
    mount(this.head, JSON.stringify([l.with, l.mode, l.assisted, theirs, l.thinking, talks]), () => [h('span.face', { 'aria-hidden': 'true' }, initials(l.with)), h('div', h('b', l.with), h('small', (exam ? 'Examiner' : 'Instructor') + ' · ' + MODE[l.mode] + (l.assisted ? ', with help' : ''))),
      h('em.status' + (l.thinking ? '.thinking' : talks ? '.talks' : ''), l.thinking ? 'thinking' : talks ? 'speaking' : 'listening'), this.o.stage ? null : b('small', this.p.small ? '◂' : '▸', this.p.small ? 'Show the panel' : 'Make the panel small', () => { this.p.small = !this.p.small; keep('teacher'); this.el.classList.toggle('small', this.p.small); this.head._sig = null; this.draw(this.l); })]);
    // In an examination of questions the paper is the lesson.
    if (l.paper) this.paper(l);
    else {
      const rule = exam ? '' : l.desk.rule;
      if (mount(this.now, JSON.stringify([last?.n, last?.text, l.asked, rule, l.step, l.mode, this.gotRule === rule]), () => [
        h('p.kicker', l.title, l.mode === 'classroom' ? ` · ${l.step} of ${l.steps}` : ''), h('p.says', last?.text || ''),
        l.asked ? h('div.question', l.asked.options?.length ? l.asked.options.map((t, i) => h('button', { type: 'button', 'data-key': 'opt' + i, onclick: () => this.do('answer', { option: i }) }, h('b', i + 1), h('span', t))) : h('p.none', 'Answer in your own words: talk to the instructor or write.')) : null,
        rule && cards.get(rule)?.card ? ruleCard(cards.get(rule).card) : null,
        this.o.stage && l.limits ? h('p.limits', h('b', 'In this simulation: '), l.limits) : null].filter(Boolean))) this.now.scrollTop = 0;
      if (rule && !cards.get(rule)?.card) cardOf(rule).then(c => { if (c) { cards.get(rule).card = c; this.gotRule = rule; if (!this.gone && this.l) this.draw(this.l); } });
    }
    mount(this.moves, JSON.stringify([l.mode, l.step, l.steps, theirs, l.paused, !!app.state.rate, !!app.state.shift]), () => l.mode === 'classroom' ? [
      b('back', 'Back', 'The part before', () => this.do('back')), b('repeat', 'Repeat', 'Say it again', () => this.do('repeat')),
      l.step >= l.steps ? b('done', 'Finish the lesson', 'It is complete', () => this.finish(true), '.main') : b('next', 'Next', 'Go on (Enter)', () => this.do('next'), '.main')]
      : exam ? (app.state.shift && !app.state.rate && !l.paper ? [this.pauseKey(l)] : null) : theirs ? [b('take2', 'I have the controls', 'Take them back', () => this.take()), this.pauseKey(l)]
        : [b('hint', 'What now?', 'Where to look; asked again, what to say', () => this.do('hint')), b('give', 'Show me', 'The instructor takes the controls and does it', () => this.do('give')), this.pauseKey(l)]);
    const voice = app.state.voice || {}, r = this.radio, open = r.state && r.on?.session;
    this.mic.disabled = !voice.listens; this.mic.classList.toggle('down', open && r.state === 'listening');
    const text = !voice.listens ? 'No speech recognition' : open ? (r.state === 'listening' ? 'Listening…' : 'Recognizing…') : `Hold I to talk to ${l.with.split(' ')[0]}`;
    if (this.mic.lastChild.textContent !== text) this.mic.lastChild.textContent = text;
    this.form.hidden = this.mic.hidden = exam && l.paper?.kind !== 'oral'; this.more.hidden = this.form.hidden;
    this.words.placeholder = exam ? 'or write your answer' : 'or write to the instructor';
    if (this.more.open || this.o.stage) mount(this.log, JSON.stringify(l.lines.map(x => x.n)), () => l.lines.slice().reverse().map(x => h('li.' + x.who, h('time', zulu(x.at, true)), h('b', x.who === 'instructor' ? l.with.split(' ')[0] : x.who === 'student' ? 'You' : ''), h('span', capital(x.text), x.by === 'model' ? h('small', { title: 'Worded by the language model on this computer, from the rules that are cited' }, ' AI-worded') : null, ...(x.cite || []).filter(c => c).map(c => h('button.cite', { type: 'button', title: 'Show the rule', onclick: () => this.cite(c) }, '§'))))));
    mount(this.foot, JSON.stringify([l.mode, this.p.marks, l.marks.length, l.checkpoints.length, !!this.stopPen, !!l.paper]), () => [
      exam ? null : [b('marks', this.p.marks ? 'Marks on' : 'Marks off', 'Show or hide what is pointed out and drawn', () => { this.p.marks = !this.p.marks; keep('teacher'); this.mark(); this.draw(this.l); }), this.o.view?.() ? b('pen', 'Draw', 'Draw on the map', () => this.pen(), this.stopPen ? '.on' : '') : null,
        l.marks.some(m => m.by === 'student') ? b('erase', 'Erase', 'Take your own marks away', () => this.do('erase', { id: 0 })) : null, b('note', 'Note', 'Keep a note of this, with the marks', () => this.note()),
        l.checkpoints.length > 1 || l.mode !== 'classroom' && l.checkpoints.length ? b('rewind', 'Rewind', 'Go back to a moment and try again', e => this.rewind(e)) : null],
      b('end', l.paper ? 'Leave' : 'End session', 'End the session with the instructor', () => this.finish())]);
  }
  pauseKey(l) { const still = !app.state.rate; return this.b('pause', still ? (l.paused ? 'Resume' : 'Start') : 'Pause', 'Stop or start the clock of the exercise', () => this.do(still ? 'resume' : 'pause'), still ? '.main' : ''); }
  async cite(id) { const c = await cardOf(id); if (c) dialog('The rule', () => ruleCard(c)); }
  take() { this.radio.hushAside(); return this.do('take'); }
  hush() { if (this.radio.telling) { this.radio.hushAside(); api('instructor', { do: 'hush' }).catch(() => {}); } }

  // --- Talking -----------------------------------------------------------

  press(how) {
    if (!app.state.voice?.listens || this.radio.down || !this.l) return;
    this.held = how;
    if (this.radio.telling) api('instructor', { do: 'hush' }).catch(() => {});
    this.radio.press(0, this.l.id);
  }
  release() { if (!this.held) return; this.held = null; this.radio.release(); }
  async ask(text) {
    this.hush();
    this.reply.textContent = ''; this.reply.className = 'reply';
    const v = await attempt(async () => { const r = await fetch('/api/ask', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ text }) }), v = await r.json(); if (!r.ok) throw new Error(sentence(v.error)); return v; });
    if (v) this.heard(v, true);
  }
  heard(v, written) {
    this.took = v;
    const text = v.ok ? (written ? '' : `Heard: “${v.heard}”`) : `Say again: ${v.why}.`;
    this.reply.textContent = text; this.reply.classList.toggle('bad', !v.ok);
    if (v.done) this.result(v.done);
  }

  // --- Drawing, notes and moments ------------------------------------------

  pen() {
    if (this.stopPen) { this.stopPen(); this.stopPen = null; } else {
      const v = this.o.view();
      this.stopPen = pen(v.canvas.parentElement, ps => { const at = ps.map(p => v.ground(p)); this.do('draw', { mark: { layer: 'map', shape: ps.length > 1 ? 'stroke' : 'pin', lon: at[0][0], lat: at[0][1], points: ps.length > 1 ? at.flat().map(x => +x.toFixed(6)) : [] } }); });
    }
    this.draw(this.l);
  }
  note() {
    const l = this.l;
    dialog('Keep a note', close => { const t = h('textarea', { rows: 4, 'data-key': 'note-text', 'aria-label': 'Note', maxlength: 4000 }), m = h('input', { type: 'checkbox', checked: l.marks.length > 0, disabled: !l.marks.length }); setTimeout(() => t.focus());
      return h('form.note-form', { onsubmit: async e => { e.preventDefault(); if (await attempt(() => api('keep_note', { text: t.value, marks: m.checked }))) { note('It is with your notes in the academy.', 'good'); close(); } } }, t, h('label.check', m, 'With the marks that are on the screen'), h('div.row.end', h('button.main', { type: 'submit', 'data-key': 'note-keep' }, 'Keep it'))); });
  }
  rewind(e) {
    const r = e.currentTarget.getBoundingClientRect(), l = this.l;
    popup(r.left, r.top - 30 * l.checkpoints.length - 40, 'Go back to', l.checkpoints.slice().reverse().map(c => [`${zulu(c.at)}  ${c.title}`, async () => { note('Going back…'); this.radio.hush(); await this.do('rewind', { checkpoint: c.id }); }]));
  }

  // --- The end -------------------------------------------------------------

  async finish(sure) {
    const l = this.l;
    if (!sure && l.mode !== 'classroom' && !await confirmed(l.paper ? 'Leave the examination?' : 'End the session?', l.paper ? 'It is not handed in and is not marked. The next one has other questions.' : l.mode === 'exam' ? 'An examination that stops early has no result.' : 'It is looked at as far as it went.', l.paper ? 'Leave' : 'End it')) return;
    this.radio.hush();
    const d = await this.do('end');
    if (d) this.result(d);
  }
  result(d) {
    app.done = d;
    const to = '#/office/progress/' + (d.sitting && !d.attempt?.exercise ? 'exams' : d.attempt?.exercise ? d.attempt.id : 'result');
    if (location.hash === to) dispatchEvent(new HashChangeEvent('hashchange')); else location.hash = to;
  }

  // --- Examinations of questions -------------------------------------------

  paper(l) {
    const p = l.paper;
    if (p.kind === 'oral') { mount(this.now, JSON.stringify([p.id, p.answered]), () => [h('p.kicker', `${p.title} · question ${p.answered + 1} of ${p.of}`), h('p.says', p.questions[0]?.text || ''), h('p.none', 'Answer in your own words, by voice or in writing. You are told the result at the end.')]); return; }
    mount(this.now, p.id + l.id, () => {
      const form = h('form.exam', { onsubmit: async e => {
        e.preventDefault();
        const a = p.questions.map((_, i) => { const x = form.querySelector(`input[name=q${i}]:checked`); return x ? +x.value : -1; }), open = a.filter(x => x < 0).length;
        if (open && !await confirmed('Hand it in?', `${open} ${open === 1 ? 'question has' : 'questions have'} no answer and count as wrong.`, 'Hand it in')) return;
        const d = await attempt(() => api('hand_in', { answers: a }));
        if (d) this.result(d);
      } }, h('p.kicker', p.title), h('p', `${p.of} questions. ${p.pass} percent are needed. No help is given, and the answers are not shown afterwards; the subjects to look at again are.`),
      p.questions.map((q, i) => h('fieldset', h('legend', `${i + 1}. ${q.text}`), q.options.map((x, j) => h('label.check', h('input', { type: 'radio', name: 'q' + i, value: String(j) }), x)))), h('button.main', { type: 'submit', 'data-key': 'hand-in' }, 'Hand it in'));
      return form;
    });
  }
}

/** The classroom: a lesson that needs no position, or an examination. */
export class Room {
  constructor(root) {
    this.stage = h('section.stage'); this.main = h('main', this.stage);
    this.radio = new Radio(() => this.teacher?.l && this.teacher.draw(this.teacher.l));
    this.teacher = new Teacher({ radio: this.radio, stage: this.stage, charts: () => this.viewer(), view: () => null });
    root.replaceChildren(h('div.room', h('header.bar', h('b.name', 'Academy'), this.title = h('span'), h('a.button', { href: '#/office/academy', 'data-key': 'room-office' }, 'Office')), this.main));
    this.main.append(this.teacher.el);
    this.keys = e => {
      if (document.querySelector('dialog[open],.popup') || e.ctrlKey || e.altKey || e.metaKey) return;
      const typing = e.target.matches?.('input[type=text],select,textarea');
      if (e.code === 'KeyI' && !typing) { e.preventDefault(); if (!e.repeat) this.teacher.press('key'); }
      else if (!typing && this.teacher.l?.mode === 'classroom' && !e.target.closest?.('button,a,input,canvas,summary')) {
        if (e.key === 'Enter' || e.key === 'ArrowRight') this.teacher.do(this.teacher.l.step >= this.teacher.l.steps ? 'repeat' : 'next'); else if (e.key === 'ArrowLeft') this.teacher.do('back');
        else if (/^[1-4]$/.test(e.key) && this.teacher.l.asked?.options?.[e.key - 1]) this.teacher.do('answer', { option: e.key - 1 });
      }
    };
    this.ups = e => { if (e.code === 'KeyI') this.teacher.release(); };
    this.drop = () => this.teacher.release();
    document.addEventListener('keydown', this.keys); document.addEventListener('keyup', this.ups); window.addEventListener('blur', this.drop);
    this.listener = () => this.update();
    app.listeners.add(this.listener);
    this.update();
  }
  async viewer() {
    if (this.charts) return this.charts;
    const l = await chartsOf('KRDU');
    if (!l || this.gone) return null;
    this.charts ||= new Charts(l, { room: true, drawn: m => this.teacher.do('draw', { mark: m }), changed: () => this.main.classList.toggle('charted', this.charts?.shown) });
    this.main.prepend(this.charts.el);
    return this.charts;
  }
  update() {
    const l = app.state.lesson;
    if (this.gone || !l) return;
    if (this.title.textContent !== l.title) this.title.textContent = l.title;
    this.teacher.update();
    if (app.state.voice?.listens) this.radio.open().catch(() => {});
  }
  close() {
    this.gone = true; app.listeners.delete(this.listener);
    document.removeEventListener('keydown', this.keys); document.removeEventListener('keyup', this.ups); window.removeEventListener('blur', this.drop);
    this.teacher.close(); this.charts?.close(); this.radio.close();
  }
}
