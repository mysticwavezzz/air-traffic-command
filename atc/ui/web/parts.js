// Pieces that the pages outside of a shift are made of.

import { attempt, h } from './core.js';

// Line icons, drawn for this program: 20 by 20, one and a half wide.
const ICONS = {
  home: 'M3 9.5 10 3.5l7 6V17h-4.5v-4.5h-5V17H3z', control: 'M10 10m-7 0a7 7 0 1 0 14 0a7 7 0 1 0-14 0M10 10m-3 0a3 3 0 1 0 6 0a3 3 0 1 0-6 0M10 10l5-5', schedule: 'M3 5h14v12H3zM3 8.5h14M7 3v3.5M13 3v3.5',
  career: 'M4 16h3v-4h3V8h3V4h4', academy: 'M2 7.5 10 4l8 3.5-8 3.5zM5.5 9.2V13c2.5 2 6.500 2 9 0V9.2M18 7.500V12', facility: 'M8 17V9h4v8M6.5 5h7l-1 4h-5zM10 5V2.5M4 17h12', messages: 'M3 5h14v10.5H3zM3 5.5l7 5.5 7-5.5', news: 'M3 4h11v12.5H4.5A1.5 1.5 0 0 1 3 15zM14 8h3v7a1.5 1.5 0 0 1-3 0M5.5 7h6M5.5 10h6M5.5 13h4',
  records: 'M10 10m-7 0a7 7 0 1 0 14 0a7 7 0 1 0-14 0M10 6v4.2l2.8 1.8', settings: 'M3 6h8M15 6h2M3 14h2M9 14h8M13 6m-2 0a2 2 0 1 0 4 0a2 2 0 1 0-4 0M7 14m-2 0a2 2 0 1 0 4 0a2 2 0 1 0-4 0',
  back: 'M12.5 4.5 7 10l5.5 5.5', next: 'M7.5 4.5 13 10l-5.5 5.5', side: 'M3 4h14v12H3zM8 4v12', check: 'M4 10.5 8 14.5 16 6', lock: 'M5 9h10v8H5zM7 9V6.5a3 3 0 0 1 6 0V9', dot: 'M10 10m-3 0a3 3 0 1 0 6 0a3 3 0 1 0-6 0', close: 'M5 5l10 10M15 5 5 15',
};
export function icon(name) {
  const NS = 'http://www.w3.org/2000/svg', s = document.createElementNS(NS, 'svg'), p = document.createElementNS(NS, 'path');
  s.setAttribute('viewBox', '0 0 20 20'); s.setAttribute('class', 'icon'); s.setAttribute('aria-hidden', 'true'); p.setAttribute('d', ICONS[name]); s.append(p);
  return s;
}

/** A row of choices of which one is on. */
export const segments = (label, list, on, pick) => h('div.segments', { role: 'group', 'aria-label': label }, list.map(([v, t]) => h('button' + (v === on ? '.on' : ''), { type: 'button', 'data-key': 'seg' + v, 'aria-pressed': String(v === on), onclick: () => pick(v) }, t)));

/** A list beside what is selected in it. */
export const split = (label, list, detail, tools) => h('div.split', h('div.split-list', tools ? h('div.split-tools', tools) : null, h('nav.rows', { 'aria-label': label, 'data-scroll': label }, list)), h('div.split-detail', { 'data-scroll': label + ' detail' }, detail));

/** A line in such a list. */
export const line = (href, on, top, right, text, state) => h('a.line' + (on ? '.on' : '') + (state ? '.' + state : ''), { href, 'data-key': href, 'aria-current': on ? 'true' : undefined }, h('b', top), right ? h('small', right) : null, text ? h('span', text) : null);

export const empty = (title, text, action) => h('div.nothing', h('b', title), h('p', text), action || null);
export const facts = list => h('dl.facts', list.filter(Boolean).map(([k, v]) => h('div', h('dt', k), h('dd', v))));
export const panel = (title, more, ...body) => h('section.panel', title ? h('header', h('h2', title), more || null) : null, body);

/** Covers the page while something takes a moment. */
export async function busy(text, f) {
  const el = h('div.cover', { role: 'alert' }, h('p', text));
  document.body.append(el);
  try { return await attempt(f); } finally { el.remove(); }
}
