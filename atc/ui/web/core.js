// What every page uses: talking to the server, the latest state, and
// building elements.

/** The latest state from the server. */
export const app = { state: { office: -1 }, field: null, listeners: new Set(), online: true };

/** Asks the server for something. Throws an Error that can be shown. */
export async function api(verb, body = {}) {
  let r;
  try {
    r = await fetch('/api/' + verb, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
  } catch {
    throw new Error('The program does not answer. Is it still running?');
  }
  const text = await r.text();
  let v;
  try { v = JSON.parse(text); } catch { throw new Error(text.trim() || r.statusText); }
  if (!r.ok) throw Object.assign(new Error(sentence(v.error || r.statusText)), { code: v.code });
  return v;
}

/** Follows the state. */
export function follow() {
  const es = new EventSource('/api/stream');
  es.onmessage = e => {
    app.state = JSON.parse(e.data);
    app.at = performance.now();
    setOnline(true);
    for (const f of [...app.listeners]) f(app.state);
  };
  es.onopen = () => window.dispatchEvent(new CustomEvent('connected'));
  es.onerror = () => setOnline(false);
}

function setOnline(on) {
  if (app.online === on) return;
  app.online = on;
  document.body.classList.toggle('offline', !on);
  if (!on) note('The program does not answer. The displays show the last known state.', 'bad');
}

/** Builds an element: h('p.note', {onclick}, 'text', child). */
export function h(what, attrs, ...children) {
  const [tag, ...classes] = what.split('.');
  const el = document.createElement(tag || 'div');
  if (classes.length) el.className = classes.join(' ');
  if (attrs && (attrs instanceof Node || typeof attrs !== 'object' || Array.isArray(attrs))) { children.unshift(attrs); attrs = null; }
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === undefined || v === null || v === false) continue;
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'style') el.style.cssText = v; // set so, it is allowed without inline styles
    else if (k === 'value' || k === 'checked' || k === 'disabled') el[k] = v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  el.append(...children.flat(9).filter(c => c !== null && c !== undefined && c !== false));
  return el;
}

/** Rebuilds the inside of an element, but only if sig has changed, and
 *  keeps the keyboard focus on what has the same data-key. */
export function mount(el, sig, build) {
  if (el._sig === sig) return false;
  el._sig = sig;
  const active = document.activeElement;
  const key = active && el.contains(active) ? active.dataset.key : null;
  const at = key && 'selectionStart' in active ? [active.selectionStart, active.selectionEnd] : null;
  const top = el.scrollTop;
  el.replaceChildren(...[build()].flat(9).filter(Boolean));
  el.scrollTop = top;
  if (key) {
    const to = el.querySelector(`[data-key="${CSS.escape(key)}"]`);
    if (to) {
      to.focus({ preventScroll: true });
      if (at && at[0] !== null) try { to.setSelectionRange(...at); } catch { /* not a text field */ }
    }
  }
  return true;
}

let noteTimer;
/** Shows a short message. */
export function note(text, kind = '') {
  const el = document.getElementById('notes');
  el.replaceChildren(h('p' + (kind ? '.' + kind : ''), text));
  clearTimeout(noteTimer);
  noteTimer = setTimeout(() => el.replaceChildren(), kind === 'bad' ? 7000 : 3500);
}

/** Runs something and shows what goes wrong. Returns undefined then. */
export async function attempt(f) {
  try { return await f(); } catch (e) { note(e.message, 'bad'); }
}

/** Shows a dialog and resolves when it is closed. build(close) returns its
 *  contents. Escape closes it. */
export function dialog(title, build) {
  return new Promise(done => {
    const d = h('dialog', { 'aria-label': title });
    const close = v => { d.returnedValue = v; d.close(); };
    d.append(h('header', h('h2', title), h('button.quiet', { type: 'button', onclick: () => close(), 'aria-label': 'Close' }, '×')), h('div.body', build(close, d)));
    d.addEventListener('close', () => { d.remove(); done(d.returnedValue); });
    document.getElementById('dialogs').append(d);
    d.showModal();
  });
}

export const confirmed = (title, text, yes) => dialog(title, close => [h('p', text), h('div.row.end',
  h('button', { type: 'button', onclick: () => close(false) }, 'Cancel'),
  h('button.main', { type: 'button', onclick: () => close(true) }, yes))]);

export const sentence = t => t ? t[0].toUpperCase() + t.slice(1) + (/[.!?]$/.test(t) ? '' : '.') : '';
export const bare = id => (id || '').replace(/^K(?=...$)/, ''); // KRIC as RIC
// A stand, as short as on a strip: T6, NGA 2.
export const stand = s => { const m = /^(.*?)(?: stand)? (\d+)$/.exec(s || ''); return !m ? s || '' : m[1] === 'Terminal' ? 'T' + m[2] : m[1].split(' ').map(w => w[0].toUpperCase()).join('') + ' ' + m[2]; };
export const words = t => (t || '').replaceAll('_', ' ');
export const capital = t => t ? t[0].toUpperCase() + t.slice(1) : '';
const two = n => String(n).padStart(2, '0');
export const zulu = (t, sec) => { const d = new Date(t); return two(d.getUTCHours()) + ':' + two(d.getUTCMinutes()) + (sec ? ':' + two(d.getUTCSeconds()) : ''); };
export const day = t => new Date(t).toLocaleDateString('en-US', { weekday: 'short', month: 'short', day: 'numeric', timeZone: 'UTC' });
export const when = t => day(t) + ', ' + zulu(t) + 'Z';
export const span = s => { s = Math.max(0, Math.round(s)); return Math.floor(s / 60) + ':' + two(s % 60); };
export const css = name => getComputedStyle(document.documentElement).getPropertyValue(name).trim();
export const kindName = { delivery: 'Clearance Delivery', ground: 'Ground', tower: 'Tower', approach: 'Approach', center: 'Center' };

/** How long each draw and each frame took, for tests. */
export const perf = window.atcPerf = { draw: [], frame: [], last: 0 };
export function timed(draw) {
  const t = performance.now();
  draw();
  perf.draw.push(performance.now() - t);
  if (perf.draw.length > 5000) perf.draw.shift();
}

/** What is wrong with a track, in words. */
export const doubts = t => [t.state === 'coasting' ? 'Not seen now: its place is estimated' : t.state === 'primary' ? 'Only an echo: no transponder' : '',
  ...(t.notes || []).map(n => ({ wrong_code: `Sends ${t.code} instead of ${t.squawk || 'its own code'}`, duplicate_code: `Somebody else sends ${t.code} too`, no_altitude: 'Reports no altitude', limited: 'Seen from the tower only: its transponder is off' })[n])].filter(Boolean);
