// The debriefing: what was scored, and the shift once more on a map and a radar.

import { api, app, capital, h, sentence, when, zulu } from './core.js';
import { busy, panel } from './parts.js';
import { SCOPE, Scope } from './scope.js';
import { Surface } from './surface.js';

/** The debriefing of a shift, with a replay on both displays. `page` is the
 *  Office that shows it; what is drawn there is closed with it. */
export async function debriefing(page) {
    const d = await busy('Playing it back…', () => api('debrief', { id: page.item }));
    if (!d) return h('p', 'There is no such session.');
    const own = page.token, gone = () => page.gone || page.token !== own;
    const r = d.report, tape = d.tape, ref = app.field, start = new Date(tape.start).getTime();
    const north = 60 * 6076.12, east = north * Math.cos(ref.ref_lat * Math.PI / 180);
    const map = new Surface(ref, { plain: true, select: cs => pick(cs) }), scope = new Scope(ref, { lat: ref.ref_lat, lon: ref.ref_lon, approaches: [], fixes: [] }, 'approach', { ...structuredClone(SCOPE.approach), range: 25 }, { select: cs => pick(cs) });
    page.views.push(map, scope);
    let tick = 0, sel = null, timer = null;
    const clock = h('time'), slide = h('input', { type: 'range', min: 0, max: tape.frames.length - 1, value: 0, 'aria-label': 'Moment', oninput: e => at(+e.target.value) });
    const cap = h('p.replay-cap', { role: 'status' });
    const radio = d.timeline.filter(m => m.kind === 'radio');
    const list = h('ol.timeline'), only = h('select', { 'aria-label': 'Show', onchange: () => fill() }, [['', 'Everything'], ...[...new Set(d.timeline.map(m => m.kind))].map(k => [k, capital(k)])].map(([v, t]) => h('option', { value: v }, t)));
    const pick = cs => { sel = cs; at(tick); };
    const seen = h('button', { type: 'button', 'aria-pressed': 'false', title: 'Change between where the aircraft were and what the displays showed at the time', onclick: () => { seen.setAttribute('aria-pressed', String(seen.getAttribute('aria-pressed') !== 'true')); at(tick); } }, 'As displayed');
    seen.hidden = !tape.frames.some(f => f.v);
    const at = i => {
      tick = Math.max(0, Math.min(tape.frames.length - 1, i)); slide.value = tick;
      let f = tape.frames[tick]; const now = start + f.t * 1000;
      clock.textContent = zulu(now, true) + 'Z';
      if (seen.getAttribute('aria-pressed') === 'true') f = { t: f.t, m: (f.v || []).map(k => ({ c: k.c || '#' + k.n, a: k.a, o: k.o, h: k.f ? k.h ?? null : 0, d: k.d, s: k.s, q: k.q, st: k.t || 'associated', f: k.f })) };
      const low = m => m.f ? false : m.f === false || !m.h || m.h < (ref.elevation_ft || 0) + 60;
      map.update(f.m.filter(low).map(m => ({ cs: m.c, x: (m.o - ref.ref_lon) * east, y: (m.a - ref.ref_lat) * north, hdg: m.d, kt: m.s || 0, phase: m.p || '', type: '', dep: false })), { selected: sel, runways: [] }, timer ? 220 : 0);
      scope.update(f.m.filter(m => !low(m)).map(m => ({ cs: m.c, lat: m.a, lon: m.o, alt: m.h, kt: m.s || 0, hdg: m.d + (ref.magnetic_variation_west || 0), type: '', ours: true, state: m.st, code: m.q })), { selected: sel, own: () => true }, now);
      const said = radio.filter(m => m.tick <= f.t && m.tick > f.t - 12).at(-1);
      cap.textContent = said ? said.text : '';
    };
    const play = h('button.main', { type: 'button', onclick: () => { if (timer) { clearInterval(timer); timer = null; play.textContent = 'Play'; } else { play.textContent = 'Stop'; timer = setInterval(() => { if (gone() || tick >= tape.frames.length - 1) { clearInterval(timer); timer = null; play.textContent = 'Play'; } else at(tick + 1); }, 220); } } }, 'Play');
    const fill = () => list.replaceChildren(...d.timeline.filter(m => !only.value || m.kind === only.value).slice(0, 1500).map(m => h('li', h('button', { type: 'button', onclick: () => { let i = tape.frames.findIndex(f => f.t >= m.tick); at(i < 0 ? tape.frames.length - 1 : i); } }, h('time', zulu(m.at, true)), h('em.' + (m.kind === 'finding' ? 'warn' : 'plain'), m.kind), h('span', m.text)))));
    fill();
    setTimeout(() => at(0));
    const rated = r.rated;
    const marks = h('div.marks', { 'aria-hidden': 'true' }, d.timeline.filter(m => m.kind === 'finding').slice(0, 80).map(m => h('i', { style: `left:${Math.max(0, Math.min(100, (m.tick - (tape.frames[0]?.t || 0)) / Math.max(1, (tape.frames.at(-1)?.t || 1) - (tape.frames[0]?.t || 0)) * 100))}%` })));
    page.name = 'Shift ' + d.setup.id;
    return h('div.debrief', h('div.verdict', h('div.score' + (rated ? r.score >= 75 ? '.good' : '.fair' : ''), h('b', rated ? r.score : '–'), h('span', rated ? 'of 100' : 'not rated')),
      h('div', h('h2', page.names(d.setup.positions) || 'Watching'), h('p', `${when(d.setup.start)} · ${Math.round(d.ticks / 60)} minutes · ${d.setup.kind === 'shift' ? 'career shift' : d.setup.kind}`),
        d.passed !== undefined ? h('p.' + (d.passed ? 'good' : 'warn'), (d.passed ? 'The check was passed. ' : 'The check was not passed. ') + (d.notes || []).map(sentence).join(' ')) : rated ? null : h('p', 'Too little was done to rate it.'),
        r.rules ? h('p.src', `Judged by rule set ${r.rules.revision}, in force since ${r.rules.from.slice(0, 10)}.` + (r.noted ? ` ${r.noted} more ${r.noted === 1 ? 'thing was' : 'things were'} noted and not scored.` : '')) : null, (d.cases || []).map(id => h('p', h('a', { href: '#/office/reviews/' + id }, 'A review was opened: ' + id))))),
      h('section.panel.player', h('header', h('h2', 'Replay'), clock), h('div.replay', h('div', map.canvas), h('div', scope.canvas)), cap, h('div.scrub', play, seen, h('div.track', marks, slide))),
      h('div.cols', panel('How it went', null, (r.parts || []).length ? h('ul.parts', r.parts.map(p => h('li', h('b', capital(p.name)), h('meter', { min: 0, max: 100, value: String(p.score), 'aria-label': p.name }), h('span', String(p.score)), h('small', sentence(p.text))))) : h('p.none', 'Nothing was scored.'),
        (r.advice || []).length ? [h('h3', 'To take away'), h('ul.advice', r.advice.map(a => h('li', h('em.' + (a.good ? 'good' : 'warn'), a.good ? 'Well done' : 'Improve'), h('span', a.text, a.lesson ? [' ', h('a', { href: '#/office/lessons/' + a.lesson }, 'Lesson')] : null))))] : null),
        panel('Events', h('label', only), list)));
}
