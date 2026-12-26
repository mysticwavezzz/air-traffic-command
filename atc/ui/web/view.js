// A canvas that can be moved and zoomed with a mouse, touch or the keyboard.

import { perf, timed } from './core.js';

export class View {
  /** scale is pixels per unit; units grow east and north. */
  constructor(label) {
    this.canvas = document.createElement('canvas');
    this.canvas.tabIndex = 0;
    this.canvas.setAttribute('role', 'application');
    this.canvas.setAttribute('aria-label', label);
    this.x = this.y = 0;
    this.scale = 1;
    this.rot = 0; // clockwise, in radians; 0 has north at the top
    this.min = 1e-4; this.max = 1e3;
    this.w = this.h = 0;
    this.dirty = true;
    this.moving = false; // set while something is animated
    this.pointers = new Map();
    this.resizer = new ResizeObserver(() => this.resize());
    this.resizer.observe(this.canvas);
    const c = this.canvas;
    c.addEventListener('wheel', e => this.wheel(e), { passive: false });
    c.addEventListener('pointerdown', e => this.down(e));
    c.addEventListener('pointermove', e => this.move(e));
    c.addEventListener('pointerup', e => this.up(e));
    c.addEventListener('pointercancel', e => { this.pointers.delete(e.pointerId); this.drag = null; this.dirty = true; });
    c.addEventListener('keydown', e => this.key(e));
    const loop = t => {
      if (this.gone) return;
      this.frame = requestAnimationFrame(loop);
      if (!c.isConnected) return;
      if (!this.dirty && !this.moving) { this.lastFrame = 0; return; }
      if (this.lastFrame) { perf.frame.push(t - this.lastFrame); if (perf.frame.length > 5000) perf.frame.shift(); }
      this.lastFrame = t;
      this.dirty = false;
      if (this.w) timed(() => { this.g.setTransform(this.dpr, 0, 0, this.dpr, 0, 0); this.draw(this.g); this.over?.(this.g); });
    };
    this.frame = requestAnimationFrame(loop);
  }
  close() { this.gone = true; this.resizer.disconnect(); cancelAnimationFrame(this.frame); }
  resize() {
    const r = this.canvas.getBoundingClientRect(), dpr = devicePixelRatio || 1;
    if (!r.width || !r.height) return;
    const first = !this.w, was = this.w && Math.min(this.w, this.h);
    this.w = r.width; this.h = r.height; this.dpr = dpr;
    this.canvas.width = Math.round(r.width * dpr); this.canvas.height = Math.round(r.height * dpr);
    this.g = this.canvas.getContext('2d');
    if (first || !this.touched) this.home(); else this.scale *= Math.min(this.w, this.h) / was;
    this.resized?.();
    this.dirty = true;
  }
  at(e) { const r = this.canvas.getBoundingClientRect(); return [e.clientX - r.left, e.clientY - r.top]; }
  px(x, y) {
    const a = (x - this.x) * this.scale, b = (this.y - y) * this.scale;
    if (!this.rot) return [this.w / 2 + a, this.h / 2 + b];
    const c = Math.cos(this.rot), s = Math.sin(this.rot);
    return [this.w / 2 + a * c - b * s, this.h / 2 + a * s + b * c];
  }
  un(px, py) { const [a, b] = this.by((px - this.w / 2), (py - this.h / 2)); return [this.x + a, this.y + b]; }
  /** A way on the screen as one on the ground. */
  by(dx, dy) { const c = Math.cos(this.rot), s = Math.sin(this.rot); return [(dx * c + dy * s) / this.scale, (dx * s - dy * c) / this.scale]; }
  zoom(by, px = this.w / 2, py = this.h / 2) {
    const [x, y] = this.un(px, py);
    this.scale = Math.min(this.max, Math.max(this.min, this.scale * by));
    const [nx, ny] = this.un(px, py);
    this.x += x - nx; this.y += y - ny;
    this.touched = this.dirty = true;
    this.zoomed?.();
  }
  wheel(e) { e.preventDefault(); this.zoom(Math.exp(-e.deltaY * 0.0015), ...this.at(e)); }
  reset() { this.touched = false; this.home(); this.dirty = true; this.zoomed?.(); }
  down(e) {
    this.canvas.focus({ preventScroll: true });
    this.canvas.setPointerCapture(e.pointerId);
    this.pointers.set(e.pointerId, this.at(e));
    if (this.pointers.size === 1) this.drag = { from: this.at(e), x: this.x, y: this.y, far: false };
  }
  move(e) {
    const p = this.at(e), was = this.pointers.get(e.pointerId);
    if (!was) { this.hover?.(...p); return; }
    if (this.pointers.size === 2) {
      const other = [...this.pointers].find(([id]) => id !== e.pointerId)[1];
      const d = (a, b) => Math.hypot(a[0] - b[0], a[1] - b[1]);
      this.zoom(d(p, other) / Math.max(1, d(was, other)), ...other);
      this.pointers.set(e.pointerId, p);
      this.drag = null;
      return;
    }
    this.pointers.set(e.pointerId, p);
    const g = this.drag;
    if (!g) return;
    const dx = p[0] - g.from[0], dy = p[1] - g.from[1];
    if (!g.far && Math.hypot(dx, dy) < 6) return;
    g.far = true;
    const [mx, my] = this.by(dx, dy);
    this.x = g.x - mx; this.y = g.y - my;
    this.touched = true;
    this.dirty = true;
  }
  up(e) {
    this.pointers.delete(e.pointerId);
    const g = this.drag;
    this.drag = null;
    if (!g) return;
    if (!g.far) this.click?.(...this.at(e));
    this.dirty = true;
  }
  key(e) {
    if (e.ctrlKey || e.altKey || e.metaKey) return;
    const go = (dx, dy) => { const [x, y] = this.by(dx, dy); this.x += x; this.y += y; };
    const act = { ArrowLeft: () => go(-60, 0), ArrowRight: () => go(60, 0), ArrowUp: () => go(0, -60), ArrowDown: () => go(0, 60),
      '+': () => this.zoom(1.25), '=': () => this.zoom(1.25), '-': () => this.zoom(0.8), '0': () => this.reset() }[e.key];
    if (!act) return;
    e.preventDefault();
    act();
    if (e.key !== '0') this.touched = true;
    this.dirty = true;
  }
}

/** Places labels so that they do not cover each other. */
export class Labels {
  constructor() { this.taken = []; }
  block(x, y, w, h) { this.taken.push([x, y, w, h]); }
  /** Tries places around a point and returns the best corner. */
  place(x, y, w, h, gap, prefer = 0) {
    const spots = [[gap, -h - gap * 0.6], [gap, gap * 0.6], [-w - gap, -h - gap * 0.6], [-w - gap, gap * 0.6], [gap * 2.4, -h / 2], [-w - gap * 2.4, -h / 2], [-w / 2, -h - gap * 1.6], [-w / 2, gap * 1.6],
      [gap * 3, -h - gap * 3], [gap * 3, gap * 3], [-w - gap * 3, -h - gap * 3], [-w - gap * 3, gap * 3]];
    let best, least = Infinity;
    for (let i = 0; i < spots.length; i++) {
      const [dx, dy] = spots[(i + prefer) % spots.length], a = x + dx, b = y + dy;
      let hit = i * 0.5;
      for (const [p, q, r, s] of this.taken) hit += Math.max(0, Math.min(a + w, p + r) - Math.max(a, p)) * Math.max(0, Math.min(b + h, q + s) - Math.max(b, q));
      if (hit < least) { least = hit; best = [a, b, (i + prefer) % spots.length]; }
      if (hit < 8) break;
    }
    this.block(best[0] - 2, best[1] - 2, w + 4, h + 4);
    return best;
  }
  /** Puts a data block on one of eight sides, clockwise from north. It stays
   *  on the side it is on unless something is in its way there, so that it
   *  does not jump about; tag is where somebody has put it by hand. */
  settle(x, y, w, h, gap, side, tag) {
    const at = (i, far) => {
      const a = i * Math.PI / 4, dx = Math.sin(a) * far, dy = -Math.cos(a) * far, e = far * 0.3;
      return [x + (dx > e ? dx : dx < -e ? dx - w : -w / 2), y + (dy < -e ? dy - h : dy > e ? dy : -h / 2)];
    };
    const over = ([a, b]) => { let n = 0; for (const [p, q, r, s] of this.taken) n += Math.max(0, Math.min(a + w, p + r) - Math.max(a, p)) * Math.max(0, Math.min(b + h, q + s) - Math.max(b, q)); return n; };
    let best = tag ? [x + tag[0], y + tag[1], side] : null;
    if (!best) {
      const first = at(side % 8, gap * [1, 2.2, 3.4, 4.8, 6.4][side >> 3]);
      best = [...first, side];
      let least = over(first);
      if (least > w * h * 0.06) for (let far = 0; far < 5; far++) for (let i = 0; i < 8; i++) {
        const q = at((side + i) % 8, gap * [1, 2.2, 3.4, 4.8, 6.4][far]), n = over(q) + (i + far * 3) * 2;
        if (n < least * 0.7) { least = n; best = [...q, (side + i) % 8 + far * 8]; }
      }
    }
    this.block(best[0] - 2, best[1] - 1, w + 4, h + 2);
    return best;
  }
}

/** Colors come from the style sheet, so that the look is set in one place. */
export function colors(...names) {
  const s = getComputedStyle(document.documentElement), c = {};
  for (const n of names) c[n.replaceAll('-', '_')] = s.getPropertyValue('--' + n).trim();
  return c;
}
