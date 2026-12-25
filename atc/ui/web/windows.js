// Small windows on a display. They can be moved, closed, and put into a
// browser window of their own for another monitor.

import { h } from './core.js';

export class Win {
  /** state is kept by the owner: {open, x, y}, x and y as parts of the
   *  display, 1 being its far edge, so that a window which grows stays put. options: bare (no frame), fixed (cannot be closed),
   *  pop (a function that opens it elsewhere), changed. */
  constructor(id, title, body, state, options = {}) {
    this.id = id; this.state = state; this.o = options; this.body = body;
    const title_ = h('span', title);
    this.head = h('header', { tabindex: 0, 'data-key': 'win' + id, 'aria-label': title + ', arrow keys move it' }, title_,
      options.pop ? h('button', { type: 'button', 'aria-label': `Open ${title} in its own window`, title: 'Open in its own window', onclick: options.pop }, '⧉') : null,
      options.fixed ? null : h('button', { type: 'button', 'aria-label': 'Close ' + title, title: 'Close', onclick: () => this.show(false) }, '×'));
    this.el = h('section.win' + (options.bare ? '.bare' : '') + '.' + id, { 'aria-label': title }, this.head, body);
    this.head.addEventListener('pointerdown', e => this.grab(e));
    this.head.addEventListener('keydown', e => {
      const d = { ArrowLeft: [-12, 0], ArrowRight: [12, 0], ArrowUp: [0, -12], ArrowDown: [0, 12] }[e.key];
      if (!d) return;
      e.preventDefault();
      this.to(this.el.offsetLeft + d[0], this.el.offsetTop + d[1]);
    });
    this.sizes = new ResizeObserver(() => this.place());
    this.sizes.observe(this.el);
    this.el.hidden = !state.open;
    queueMicrotask(() => { if (this.el.offsetParent || this.el.parentElement) this.sizes.observe(this.el.parentElement); });
  }
  show(on = !this.state.open) {
    this.state.open = on;
    this.el.hidden = !on;
    if (on) this.place();
    this.o.changed?.(this.id, on);
  }
  // room is how far to the right and down it can go, and the size of the display.
  room() { const p = this.el.offsetParent; return p ? [Math.max(0, p.clientWidth - this.el.offsetWidth), Math.max(0, p.clientHeight - this.el.offsetHeight), Math.max(1, p.clientWidth), Math.max(1, p.clientHeight)] : null; }
  place() {
    const r = this.room();
    if (!r) return;
    this.el.style.left = Math.round(Math.min(r[0], r[2] * this.state.x)) + 'px';
    this.el.style.top = Math.round(Math.min(r[1], r[3] * this.state.y)) + 'px';
  }
  to(x, y) {
    const r = this.room();
    if (!r) return;
    this.state.x = x >= r[0] ? 1 : Math.max(0, x / r[2]); this.state.y = y >= r[1] ? 1 : Math.max(0, y / r[3]);
    this.place();
    this.o.changed?.(this.id, true);
  }
  grab(e) {
    if (e.button || e.target.closest('button')) return;
    const dx = e.clientX - this.el.offsetLeft, dy = e.clientY - this.el.offsetTop;
    this.head.setPointerCapture(e.pointerId);
    const move = m => this.to(m.clientX - dx, m.clientY - dy);
    const up = () => { this.head.removeEventListener('pointermove', move); this.head.removeEventListener('pointerup', up); this.head.removeEventListener('pointercancel', up); };
    this.head.addEventListener('pointermove', move); this.head.addEventListener('pointerup', up); this.head.addEventListener('pointercancel', up);
  }
  close() { this.sizes.disconnect(); }
}

/** A menu at a point; items are [text, action] or null for a line. */
export function popup(x, y, title, items) {
  document.querySelector('.popup')?.remove();
  const was = document.activeElement;
  const close = () => { el.remove(); document.removeEventListener('pointerdown', out, true); was?.focus?.({ preventScroll: true }); };
  const out = e => { if (!el.contains(e.target)) close(); };
  const el = h('div.popup', { role: 'menu', 'aria-label': title, onkeydown: e => {
    const all = [...el.querySelectorAll('button')], i = all.indexOf(document.activeElement);
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); close(); }
    else if (e.key === 'ArrowDown') { e.preventDefault(); all[(i + 1) % all.length].focus(); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); all[(i - 1 + all.length) % all.length].focus(); }
  } }, h('b', title), items.map(i => !i ? h('hr') : i instanceof Node ? i : h('button', { type: 'button', role: 'menuitem', disabled: !i[1], onclick: () => { close(); i[1](); } }, i[0])));
  document.body.append(el);
  el.style.left = Math.min(x, innerWidth - el.offsetWidth - 4) + 'px';
  el.style.top = Math.min(y, innerHeight - el.offsetHeight - 4) + 'px';
  document.addEventListener('pointerdown', out, true);
  el.querySelector('button')?.focus();
  return close;
}
