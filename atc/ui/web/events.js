// What happens and wants to be seen: aircraft too close, handoffs, telephone
// calls, stopped releases. One narrow list at the edge of the display, never
// over the traffic. Acknowledging a line only takes it off the list; what it
// is about stays marked on the display for as long as it lasts.

import { api, app, attempt, bare, capital, h, mount, words } from './core.js';

export const events = {
  events() {
    const s = this.s, at = this.here, mine = this.mine;
    const calls = s.calls.filter(c => (at.includes(c.to) || at.includes(c.from)) && c.state !== 'ended' && c.state !== 'missed');
    const inbound = s.handoffs.filter(x => x.state === 'offered' && at.includes(x.to)), outbound = s.handoffs.filter(x => x.state === 'offered' && at.includes(x.from) && !at.includes(x.to)), offered = this.kind === 'approach' ? this.offers(at) : [];
    const rel = s.reliefs.filter(r => at.includes(r.position) || r.on === s.player || r.into === this.id);
    const learns = s.kind === 'practice' || !!s.mentor; // at work one hears of small things afterwards
    const mis = s.findings.filter(f => f.mine && (learns || f.severity === 'major') && at.includes(f.position) && this.nowMs - new Date(f.at) < 45000 && !this.quiet.has(f.at + f.text)).slice(-3);
    const cap = !mine && this.pos.open && !this.pos.into && s.role !== 'observer' && !rel.length, ap = s.positions.find(p => p.kind === 'approach');
    const close = this.kind === 'approach' ? s.targets.filter(t => t.alert && t.cs < t.alert).map(t => [t.cs, t.alert]) : [];
    if (this.line && !calls.some(c => c.id === this.line)) this.line = 0;
    if (mine && !this.only) for (const c of calls) {
      if (c.state !== 'talking' && !(c.state === 'ringing' && at.includes(c.to))) continue;
      const other = at.includes(c.from) ? c.to : c.from, p = s.positions.find(p => p.id === other), l = c.transcript?.at(-1);
      if (c.state === 'talking' && l?.text && !at.includes(l.who) && l.who !== s.player) this.radio.phone(c.id, l, p?.staff || other);
    }
    const short = id => this.name(id).replace(/^(Richmond|Potomac|Washington) /, '').replace(/ \(.*/, '');
    const what = cs => { const t = this.target(cs); return t ? `${t.alt == null ? 'XXX' : String(Math.round(t.alt / 100)).padStart(3, '0')} ${bare(t.to)}` : ''; };
    const see = cs => h('button.cs', { type: 'button', 'data-key': 'see' + cs, title: 'Show it on the display', onclick: () => { this.select(cs); this.scope?.locate(cs); } }, cs);
    const button = (key, text, title, f, main) => h('button' + (main ? '.go' : ''), { type: 'button', 'data-key': key, title, disabled: !mine, onclick: f }, text);
    const row = (kind, tag, body, ...acts) => h('div.ev' + (kind ? '.' + kind : ''), h('b.tag', tag), h('div', body), acts.some(Boolean) ? h('span.acts', acts) : null);
    const stopped = s.releases_stopped && !this.only && ap && (at.includes(ap.id) || at.some(id => this.kindOf(id) === 'tower'));
    mount(this.el.events, JSON.stringify([calls, inbound, outbound, offered.map(cs => [cs, what(cs)]), close, rel, mis, mine, cap, app.state.trouble, !app.state.rate, this.line, s.staffing, stopped]), () => {
      const rows = [
        app.state.rate || app.state.lesson?.mode === 'classroom' ? null : row('', 'SIM', 'Stopped', h('button.go', { type: 'button', 'data-key': 'run', onclick: () => attempt(() => api('rate', { rate: 1 })) }, 'RUN')),
        app.state.trouble ? row('bad', 'ERR', app.state.trouble) : null,
        close.map(([a, b]) => row('bad', 'CA', [see(a), ' ', see(b)])),
        mis.map(f => row(f.severity === 'major' ? 'bad' : 'warn', f.severity === 'major' ? 'ALRT' : 'NOTE', capital(f.text), h('button', { type: 'button', title: 'Take it off this list', onclick: () => { this.quiet.add(f.at + f.text); this.events(); } }, 'ACK'))),
        stopped ? row('warn', 'REL', at.includes(ap.id) ? 'Departures stopped until you release them' : ['Departures stopped', h('small', 'after a go-around; ' + short(ap.id) + ' releases')],
          !at.includes(ap.id) && !calls.some(c => c.topic === 'release') ? button('release', 'CALL', 'Call ' + ap.name + ' for a release', () => this.act({ kind: 'ring', from: at.find(id => this.kindOf(id) === 'tower'), to: ap.id, topic: 'release', text: 'Request release of departures' }), true) : null) : null,
        calls.map(c => this.call(c, at.includes(c.to), mine)),
        inbound.map(x => row('in', 'H/O', [see(x.callsign), h('small', 'from ' + short(x.from))], button('ho' + x.callsign, 'ACPT', 'Accept the handoff', () => this.act({ kind: 'accept', callsign: x.callsign }), true))),
        offered.map(cs => row('in', 'H/O', [see(cs), h('small', what(cs))], button('of' + cs, 'ACPT', 'Accept the handoff from ' + (this.enroute ? 'another sector' : 'the center'), () => this.act({ kind: 'accept', callsign: cs }), true))),
        outbound.map(x => row('', 'OUT', [see(x.callsign), h('small', 'to ' + short(x.to))], button('back' + x.callsign, 'RCL', 'Take the handoff back', () => this.act({ kind: 'recall', callsign: x.callsign })))),
        cap ? row('', 'POS', 'You may take over this position', h('button.go', { type: 'button', 'data-key': 'takeover', onclick: () => this.takeOver() }, 'BRIEF')) : null,
        rel.map(r => row('', 'RLF', 'Briefing for ' + short(r.position), r.on === s.player ? h('button.go', { type: 'button', 'data-key': 'brief' + r.id, onclick: () => this.brief(r.id) }, 'GO ON') : null)),
        s.staffing && s.role !== 'observer' && !this.only ? row('', 'STF', h('span', { title: s.staffing.text }, s.staffing.text.split(/(?<=\.) (?=[A-Z])/).at(-1)), h('button', { type: 'button', 'data-key': 'staffing', onclick: () => this.act({ kind: 'reconfigure', changes: s.staffing.changes }) }, 'DO IT')) : null,
      ].flat(9).filter(Boolean);
      return rows.length ? rows : [h('p.none', 'Nothing waits')];
    });
    this.wins.events?.el.classList.toggle('empty', !!this.el.events.querySelector('.none'));
  },
  call(c, incoming, mine) {
    const other = this.name(incoming ? c.from : c.to), act = kind => this.act({ kind, id: c.id }), on = this.line === c.id;
    return h('div.ev.card.phone' + (on ? '.on' : ''), h('b.tag', 'TEL'), h('div', h('b', incoming ? other : 'To ' + other), h('small', `${words(c.topic)}${c.subject ? ', ' + c.subject : ''}${c.state === 'hold' ? ', on hold' : c.state === 'ringing' && !incoming ? ', ringing' : ''}`), c.transcript?.length ? h('ul', c.transcript.slice(-4).map(l => h('li', l.text || ''))) : null,
      mine && c.state === 'talking' && on ? h('small', 'The key is on this line. End with “approved”, “unable” or “roger”.') : null),
    !mine ? null : h('span.acts', c.state === 'ringing' ? (incoming ? h('button.go', { type: 'button', 'data-key': 'call' + c.id, onclick: async () => { if (await act('answer')) { this.line = c.id; this.update(); } } }, 'ANSWER') : null)
      : c.state === 'hold' ? h('button', { type: 'button', onclick: () => act('unhold') }, 'RESUME')
        : [h('button' + (on ? '' : '.go'), { type: 'button', 'data-key': 'line' + c.id, 'aria-pressed': String(on), title: on ? 'Back to the radio' : 'Talk on this line', onclick: () => { this.line = on ? 0 : c.id; this.update(); } }, on ? 'RADIO' : 'TALK'),
          h('button', { type: 'button', onclick: () => { this.line = 0; act('hold'); } }, 'HOLD')]));
  },
};
