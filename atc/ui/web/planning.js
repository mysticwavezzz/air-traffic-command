// The flight plan editor of clearance delivery: what is filed, what is wanted
// instead, who changed what and why, and the clearance by data link.

import { api, app, attempt, bare, capital, h, mount, note, zulu } from './core.js';
import { chartsOf } from './charts.js';

const NAMES = { rules: 'Rules', type: 'Type', equip: 'Equipment', to: 'Destination', cruise: 'Cruise', initial: 'Initial', sid: 'Departure', route: 'Route', sq: 'Squawk', remarks: 'Remarks', pattern: 'Pattern' };
const EQUIP = { A: 'DME, Mode C', B: 'DME, no Mode C', C: 'RNAV, no Mode C', D: 'DME, no transponder', G: 'GNSS, Mode C', I: 'RNAV, Mode C', L: 'GNSS, RVSM', N: 'no DME, no transponder', P: 'TACAN, Mode C', S: 'other, no RVSM', T: 'no DME, no Mode C', U: 'no DME, Mode C', V: 'GNSS, no Mode C', W: 'RVSM, no RNAV', X: 'no transponder', Z: 'RNAV, RVSM' };

export const planning = {
  /** The values that are written but not entered yet. */
  drafts(cs) { return (this.draft ||= {})[cs] ||= {}; },
  valueOf(f, k) { return k === 'cruise' || k === 'initial' ? String(f[k === 'initial' ? 'alt' : k] || '') : k === 'pattern' ? (f.plan.pattern ? 'yes' : '') : k === 'type' || k === 'sq' ? f[k] || '' : k === 'to' ? f.to || '' : f.plan[k] || ''; },
  changes(f) { const d = this.drafts(f.cs); return Object.keys(d).filter(k => d[k].trim().toUpperCase() !== this.valueOf(f, k).toUpperCase()); },
  async localRules() { if (this.local === undefined) { this.local = null; this.local = await api('procedures').catch(() => null); if (!this.gone) { this.el.detail._sig = null; this.detail(); } } },
  editor(f, line, field) {
    if (this.whyFor !== f.cs) { this.why = ''; this.whyFor = f.cs; }
    const d = this.drafts(f.cs), p = f.plan, vfr = (d.rules ?? p.rules) === 'VFR', may = this.mine, l = this.local, dep = this.changes(f);
    this.localRules();
    const mark = () => { const n = this.changes(f); for (const e of this.el.detail.querySelectorAll('[data-field]')) e.classList.toggle('changed', n.includes(e.dataset.field)); enter.disabled = !may || !n.length; this.teacher?.drafted(f.cs, d); undo.hidden = !n.length; enter.textContent = n.length ? `Amend ${n.length === 1 ? NAMES[n[0]].toLowerCase() : n.length + ' fields'}` : 'Amend'; };
    const wrap = (k, el, sub) => h('label.f-' + k, { 'data-field': k, 'data-teach': { to: 'plan-to', sid: 'plan-sid', route: 'plan-route', cruise: 'plan-cruise', initial: 'plan-initial', sq: 'plan-code', equip: 'plan-equip', type: 'plan-equip-type', rules: 'plan-rules' }[k] }, h('span', NAMES[k]), el, sub || null);
    const text = (k, more = {}) => h('input', { type: 'text', 'data-key': 'fp-' + k, value: d[k] ?? this.valueOf(f, k), disabled: !may, spellcheck: 'false', autocomplete: 'off', oninput: e => { d[k] = e.target.value; mark(); }, onkeydown: e => { if (e.key === 'Enter') { e.preventDefault(); send(); } if (e.key === 'Escape') { e.stopPropagation(); delete d[k]; e.target.value = this.valueOf(f, k); mark(); } }, ...more });
    const choose = (k, list) => h('select', { 'data-key': 'fp-' + k, disabled: !may, onchange: e => { d[k] = e.target.value; mark(); if (k === 'rules') this.redraw(); } }, list.map(([v, t]) => h('option', { value: v, selected: v === (d[k] ?? this.valueOf(f, k)) }, t)));
    const send = async () => {
      for (const k of this.changes(f)) { // each is an entry of its own in the history
        const v = d[k].trim().toUpperCase();
        if (!await this.act({ kind: 'amend', callsign: f.cs, to: k, text: v, outcome: why.value.trim() })) return;
        delete d[k];
      }
      this.why = '';
      this.redraw();
    };
    const why = h('input', { type: 'text', 'data-key': 'fp-why', 'data-teach': 'plan-why', maxlength: 80, placeholder: 'Reason (optional)', 'aria-label': 'Reason for the amendment', disabled: !may, value: this.why || '', oninput: e => { this.why = e.target.value; } });
    const enter = h('button.main', { type: 'button', 'data-key': 'fp-amend', 'data-teach': 'plan-amend', onclick: send }, 'Amend'), undo = h('button', { type: 'button', 'data-key': 'fp-undo', onclick: () => { delete this.draft[f.cs]; this.redraw(); } }, 'Undo');
    const sid = this.valueOf(f, 'sid'), known = l?.sids || [], sids = [['', vfr ? 'none (VFR)' : 'none'], ...(sid && !known.some(s => s.id === sid) ? [[sid, sid + ' (as filed)']] : []), ...known.map(s => [s.id, `${s.id}  ${s.name}${s.rnav ? ', RNAV' : ''}`])];
    const now = known.find(s => s.id === (d.sid ?? sid)), at = f.confirmed || f.owner && this.kindOf(f.owner) !== 'delivery' ? 4 : f.cleared ? 3 : f.wants ? 2 : 1;
    const show = { cruise: v => v, initial: v => v }, kv = c => `${NAMES[c.field] || c.field} ${c.from || 'none'} → ${c.to || 'none'}`;
    const out = [h('header', h('h2', f.cs), h('span', `“${f.said}”`), f.types ? h('i.types', { title: 'Receives voice, answers in writing' }, '/r') : null), h('p.type', `${f.type}${f.cwt ? ', category ' + f.cwt : ''}${f.stand ? ' · ' + f.stand : ''}${f.ready ? ' · P' + zulu(f.ready).replace(':', '') : ''}`),
      h('ol.steps', { 'data-teach': 'plan-steps' }, ['Filed', 'Requested', 'Cleared', 'Confirmed'].map((t, i) => h('li' + (i + 1 < at || at === 4 ? '.done' : i + 1 === at ? '.now' : ''), t))),
      h('form.fp', { 'data-teach': 'plan', onsubmit: e => { e.preventDefault(); send(); } },
        wrap('rules', choose('rules', [['IFR', 'IFR'], ['VFR', 'VFR']])), wrap('type', text('type', { maxlength: 4 })), wrap('equip', h('span.pair-in', text('equip', { maxlength: 1 }), h('small', EQUIP[(d.equip ?? p.equip).toUpperCase()] || ''))),
        wrap('to', text('to', { maxlength: 4 })), wrap('cruise', text('cruise', { maxlength: 5, inputmode: 'numeric' })), wrap('initial', text('initial', { maxlength: 5, inputmode: 'numeric' })),
        wrap('sid', choose('sid', sids), now?.chart ? h('button.link', { type: 'button', 'data-key': 'fp-chart', onclick: () => this.chart(now.chart) }, 'Chart') : null),
        wrap('route', h('textarea', { rows: 2, 'data-key': 'fp-route', disabled: !may, spellcheck: 'false', oninput: e => { d.route = e.target.value; mark(); } }, d.route ?? p.route)),
        wrap('sq', h('span.pair-in', text('sq', { maxlength: 4, inputmode: 'numeric' }), h('button', { type: 'button', 'data-key': 'fp-code', 'data-teach': 'plan-newcode', disabled: !may, title: 'A free code from the computer', onclick: () => this.act({ kind: 'amend', callsign: f.cs, to: 'sq', text: 'auto', outcome: why.value.trim() || 'new code' }) }, 'New code'))),
        vfr ? wrap('pattern', choose('pattern', [['', 'leaves the area'], ['yes', 'stays in the pattern']])) : null,
        p.remarks ? h('p.remarks', h('b', 'Remarks '), p.remarks) : null, h('div.fp-send', why, undo, enter)),
      p.given && p.stale.length ? h('div.compare.flag', h('b', 'The crew was cleared with an older plan'), p.stale.map(c => h('p', kv(c)))) : f.cleared && !f.confirmed ? h('p.flag', 'Check the readback, then confirm or correct it') : p.given && !f.cleared ? h('p.flag', 'Sent. The crew has not accepted it yet.') : p.given ? h('p.none', 'The clearance given agrees with the plan.') : null,
      h('div.send', { 'data-teach': 'plan-send' }, h('h3', 'Clearance'), h('dl.craft', line('Frequency', [...new Set(p.freqs)].join(' or '), 'departure'), line('Squawk', f.sq, '', true)),
        p.digital ? h('details.pdc', { open: this.pdcOpen, ontoggle: e => { this.pdcOpen = e.target.open; } }, h('summary', 'As text by data link'), h('pre', p.digital)) : null,
        h('div.row', p.digital ? h('button', { type: 'button', 'data-key': 'fp-pdc', 'data-teach': 'plan-pdc', disabled: !may || dep.length > 0 || !!p.given, title: p.given ? 'It has a clearance; a change is given by voice' : dep.length ? 'Enter or undo your changes first' : 'Send this clearance to the crew as text', onclick: () => this.act({ kind: 'digital', callsign: f.cs }).then(ok => ok && note('The clearance was sent to ' + f.cs + '.', 'good')) }, 'Send by data link') : null, h('span.none', 'or read it on the radio'))),
      f.told ? [h('h3', 'Last said'), h('p.told', f.told)] : null,
      h('div', { 'data-teach': 'plan-history' }, h('h3', 'Changes to the plan'), p.amended.length ? h('ol.amended', p.amended.map(a => h('li', h('time', zulu(a.at)), h('b', kv(a)), h('small', `${a.by === this.s.player ? 'you' : capital(a.by || 'the operator')}${a.why ? ': ' + a.why : ''}`)))) : h('p.none', 'As the operator filed it.')), field];
    queueMicrotask(mark);
    return out;
  },
  /** Shows what the instructor writes into the editor; without a draft, clears it. */
  writes(cs, draft) {
    const { why, ...fields } = draft || {};
    if (draft) Object.assign(this.drafts(cs), fields); else delete this.draft?.[cs];
    this.why = why || ''; this.whyFor = cs;
    if (this.selected === cs) this.redraw();
  },
  redraw() { this.el.detail._sig = null; this.detail(); },
  /** Finds a flight plan by its callsign, or by a part of it. */
  finder() {
    const x = h('input', { type: 'search', 'data-key': 'fp-find', placeholder: 'Callsign', 'aria-label': 'Find a flight plan by callsign', onkeydown: e => { if (e.key !== 'Enter') return; e.preventDefault(); const q = x.value.trim().toUpperCase(), f = q && (this.flight(q) || this.s.flights.find(f => f.dep && f.cs.includes(q))); if (f) { x.value = ''; this.select(f.cs); } else note(q ? 'There is no plan for ' + q + '.' : 'Which callsign?', 'bad'); } });
    return h('div.finder', x);
  },
};
