// The Tower Cab: the airport and its surroundings from straight above, as the
// controllers see them out of the window. It shows an aerial photograph, a
// diagram drawn over it, and the aircraft that can be seen in the weather there
// is. Nothing comes from a radar: what is behind clouds is not shown.
//
// The photograph is a part of the program (see resources/atc/imagery) and is
// never fetched from anywhere else.

import { shape } from './aircraft.js';
import { CLOSE, paths, signs, onRunways, strokeLines, charted, asCharted } from './lines.js';
import { Surface } from './surface.js';
import { Labels, View, colors } from './view.js';

const MILE = 5280, RAD = Math.PI / 180;
/** What a cab shows until somebody wants it otherwise. */
export const CAB = {
  photo: true, bright: 80, ground: '#26342f', diagram: 'full', names: true,
  blocks: true, id: 'callsign', type: true, asks: true, parked: false, goes: false, text: 12, dir: 1, leader: 2, apart: true, ink: '#5dff6b',
  plane: '#ffffff', size: 1,
  status: 'top', statusText: 13, metar: false, lock: false, clear: false,
};
// The places of a data block as on a numeric keypad, as eighths of a turn from north.
const PAD = { 1: 5, 2: 4, 3: 3, 4: 6, 5: 1, 6: 2, 7: 7, 8: 0, 9: 1 };

const tiles = new Map(); // address to {map, used} once it is here
const sheets = new Map(); // what there is for each airport
const own = new Map(); // how single data blocks were set: {at, dir, leader, show}
let going = 0;
const queue = [];

export class Cab extends View {
  /** p holds the settings, see CAB. options: select(cs), menu(cs, x, y),
   *  changed(), pad. */
  constructor(field, p, options) {
    super('The airport seen from above. Arrow keys move it, plus and minus zoom, Shift with the arrow keys turns it, 0 shows all of it. The digits put data blocks around aircraft as on a numeric keypad.');
    this.f = field; this.p = p; this.o = options;
    this.min = .004; this.max = 1.6;
    this.c = colors('pick', 'warn', 'bad', 'font-mono');
    this.marks = new Map();
    this.node = new Map(field.nodes.map(n => [n.id, n]));
    this.tower = [0, 0];
    this.reach = 10 * MILE;
    this.calm = matchMedia('(prefers-reduced-motion: reduce)').matches;
    this.drawn = field.pavement.length > 0; // from the chart; otherwise the layout is made up
    this.lines = this.trace();
    this.rot = p.cam?.rot || 0;
    this.canvas.addEventListener('contextmenu', e => {
      e.preventDefault();
      if (this.panned) return;
      const at = this.at(e), cs = this.hit(...at);
      if (cs) { this.o.select?.(cs); this.o.menu?.(cs, e.clientX, e.clientY); }
    });
    this.sheet();
  }
  async sheet() {
    const id = (this.f.airport || this.f.id).toLowerCase();
    if (!sheets.has(id)) sheets.set(id, fetch(`/imagery/${id}/index.json`).then(r => r.ok ? r.json() : null).then(s => { for (const l of s?.levels || []) l.have = new Set(l.tiles.map(t => t.join('_'))); return s; }).catch(() => null));
    const s = await sheets.get(id);
    if (this.gone || !s) { this.none = true; this.dirty = true; return; }
    this.photo = s; this.url = `/imagery/${id}/`; this.tower = s.tower;
    this.dirty = true;
  }
  home() {
    if (!this.placed && this.p.cam) { this.placed = this.touched = true; ({ x: this.x, y: this.y, scale: this.scale } = this.p.cam); this.scale *= Math.min(this.w, this.h) / (this.p.cam.of || Math.min(this.w, this.h)); return; }
    this.placed = true; this.p.cam = null;
    Surface.prototype.home.call(this);
  }
  reset() { this.goal = this.spin = this.glide = null; this.rot = 0; super.reset(); this.o.changed?.(); }
  keepPlace() { this.p.cam = { x: Math.round(this.x), y: Math.round(this.y), scale: this.scale, rot: this.rot, of: Math.min(this.w, this.h) }; this.o.changed?.(); }

  // --- The camera --------------------------------------------------------

  /** Zooms about a point of the screen, and takes a moment for it. */
  zoom(by, px = this.w / 2, py = this.h / 2) {
    this.glide = null;
    if (this.calm) { super.zoom(by, px, py); this.keepPlace(); return; }
    const to = Math.min(this.max, Math.max(this.min, (this.goal?.scale || this.scale) * by));
    this.goal = { scale: to, px, py, at: this.un(px, py) };
    this.touched = this.dirty = true;
  }
  turn(by) {
    this.touched = this.dirty = true;
    if (this.calm) { this.rot = (this.rot + by) % (2 * Math.PI); this.keepPlace(); return; }
    this.spin = (this.spin ?? this.rot) + by;
  }
  north() { const r = Math.PI * 2; this.rot = ((this.rot % r) + r) % r; if (this.rot > Math.PI) this.rot -= r; this.spin = null; this.turn(-this.rot); }
  /** Moves the camera on by dt milliseconds. Returns whether it is under way. */
  drive(dt) {
    const part = 1 - Math.exp(-dt / 65);
    let on = false;
    if (this.goal) {
      const g = this.goal;
      this.scale *= Math.pow(g.scale / this.scale, part);
      if (Math.abs(Math.log(g.scale / this.scale)) < .002) { this.scale = g.scale; this.goal = null; }
      const [x, y] = this.un(g.px, g.py);
      this.x += g.at[0] - x; this.y += g.at[1] - y;
      on = true;
    }
    if (this.spin != null) {
      this.rot += (this.spin - this.rot) * part;
      if (Math.abs(this.spin - this.rot) < .0008) { this.rot = this.spin; this.spin = null; }
      on = true;
    }
    if (this.glide) {
      this.x += this.glide[0] * dt; this.y += this.glide[1] * dt;
      const slow = Math.exp(-dt / 130); this.glide = this.glide.map(v => v * slow);
      if (Math.hypot(...this.glide) * this.scale < .02) this.glide = null;
      on = true;
    }
    if (on && !this.goal && this.spin == null && !this.glide) this.keepPlace();
    return on;
  }
  down(e) {
    const at = this.at(e), block = e.button === 0 && this.block(...at);
    this.glide = null; this.panned = false;
    if (block) {
      this.canvas.focus({ preventScroll: true }); this.canvas.setPointerCapture(e.pointerId);
      const m = this.marks.get(block.cs);
      this.carry = { cs: block.cs, m, dx: at[0] - block.x, dy: at[1] - block.y, from: at };
      return;
    }
    super.down(e);
  }
  move(e) {
    const at = this.at(e);
    if (this.carry) {
      const c = this.carry, s = this.seen?.get(c.cs);
      if (!s || !c.far && Math.hypot(at[0] - c.from[0], at[1] - c.from[1]) < 4) return;
      c.far = true;
      this.set(c.cs, { at: [at[0] - c.dx - s[0], at[1] - c.dy - s[1]] });
      return;
    }
    if (this.p.lock && this.drag) return;
    const was = [this.x, this.y], t = performance.now();
    super.move(e);
    if (this.drag?.far) {
      this.panned = true; this.goal = null;
      const dt = Math.max(4, t - (this.last || t - 16));
      this.pace = [(this.x - was[0]) / dt, (this.y - was[1]) / dt];
    } else if (!this.drag) this.canvas.classList.toggle('hand', !!this.hit(...at));
    this.last = t;
  }
  up(e) {
    if (this.carry) { const c = this.carry; this.carry = null; if (!c.far) this.pick(c.cs, false); return; }
    const far = this.drag?.far, right = e.button === 2;
    if (right && this.drag) this.drag.far = true; // it only moves the map
    super.up(e);
    if (far) { if (!this.calm && this.pace && performance.now() - this.last < 60) this.glide = this.pace; else this.keepPlace(); this.pace = null; }
  }
  wheel(e) {
    e.preventDefault();
    const d = e.deltaY || e.deltaX; // with Shift some systems turn the wheel sideways
    if (this.p.lock) return;
    if (e.shiftKey) this.turn(-d * .0012); else this.zoom(Math.exp(-d * .0018), ...(e.altKey ? [] : this.at(e)));
  }
  key(e) {
    if (e.ctrlKey && e.key === 'Home') { e.preventDefault(); this.reset(); return; }
    if (e.ctrlKey || e.altKey || e.metaKey) return;
    if (e.shiftKey && /^Arrow(Left|Right)$/.test(e.key)) { e.preventDefault(); this.turn((e.key === 'ArrowLeft' ? -1 : 1) * Math.PI / 18); return; }
    if (e.key === '/') { e.preventDefault(); this.slash = performance.now(); return; }
    if (/^[0-9]$/.test(e.key) && this.slash && performance.now() - this.slash < 3000) { // the length of the leader lines
      this.slash = 0;
      if (+e.key <= 5) this.arrange({ leader: +e.key });
      return;
    }
    if (/^[1-9]$/.test(e.key)) { e.preventDefault(); this.arrange({ dir: PAD[e.key] }); return; }
    const was = [this.x, this.y];
    super.key(e);
    if (was[0] !== this.x || was[1] !== this.y) this.keepPlace();
  }
  /** Sets the side or length for the selected aircraft, or for all. */
  arrange(v) {
    if (this.info?.selected && this.marks.has(this.info.selected)) { this.set(this.info.selected, { ...v, at: null }); return; }
    Object.assign(this.p, v);
    for (const o of own.values()) for (const k of ['at', ...Object.keys(v)]) delete o[k];
    for (const m of this.marks.values()) m.spot = undefined;
    this.dirty = true; this.o.changed?.();
  }
  set(cs, v) { own.set(cs, { ...own.get(cs), ...v }); const m = this.marks.get(cs); if (m && 'dir' in v) m.spot = undefined; this.dirty = true; }
  placed_(cs) { const o = own.get(cs); return !!(o && (o.at || o.dir !== undefined || o.leader !== undefined)); }
  back(cs) { const o = own.get(cs); own.set(cs, { show: o?.show }); const m = this.marks.get(cs); if (m) m.spot = undefined; this.dirty = true; }
  shows(m) {
    const o = own.get(m.cs)?.show;
    if (o !== undefined && o !== null) return o;
    return this.p.blocks && (m.cs === this.info.selected || this.p.parked || m.phase !== 'at_stand' || this.p.asks && this.info.wants.has(m.cs));
  }

  // --- State -------------------------------------------------------------

  /** Takes a new state. marks are the aircraft on the ground and in the air,
   *  in feet from the middle, with fl in hundreds of feet for the latter. */
  update(marks, info, interval) {
    const now = performance.now(), next = new Map();
    for (const m of marks) {
      const was = this.marks.get(m.cs), p = was && this.place(was, now), far = p && Math.hypot(p[0] - m.x, p[1] - m.y) > (m.air ? 7000 : 900);
      next.set(m.cs, { ...m, spot: was?.spot, from: p && !far ? p : [m.x, m.y, m.hdg], t0: now, dt: interval });
    }
    for (const cs of own.keys()) if (!next.has(cs) && this.marks.has(cs)) own.delete(cs); // it is gone, and may come back another day
    this.marks = next; this.info = info;
    const w = info.weather, vis = this.p.clear ? 0 : w.visibility_sm;
    this.want = (vis && vis < 10 ? Math.max(.15, vis) : 10) * MILE;
    if (!this.weathered || this.calm) { this.weathered = true; this.reach = this.want; }
    this.ceiling = !this.p.clear && w.ceiling_ft || Infinity;
    this.dirty = true; this.until = now + interval;
  }
  place(m, now) { return Surface.prototype.place.call(this, m, now); }
  /** How well an aircraft is seen, from 0 to 1. */
  sight(m, x, y) {
    if (m.air && !m.seen || m.air && m.alt - this.f.elevation_ft > this.ceiling) return 0;
    const d = Math.hypot(x - this.tower[0], y - this.tower[1]) / this.reach;
    return Math.max(0, Math.min(1, (1 - d) / .08));
  }

  // --- The picture -------------------------------------------------------

  /** A tile, if it is here; otherwise it is sent for. */
  tile(l, i, j) {
    const name = `${l}/${i}_${j}`, t = tiles.get(this.url + name);
    if (t) { t.used = performance.now(); return t.map; }
    const url = this.url + name + '.webp', key = this.url + name;
    tiles.set(key, { map: null, used: performance.now() });
    queue.push({ key, url, done: () => { this.fresh = (this.fresh || 0) + 1; this.dirty = true; } });
    next();
    return null;
  }
  photograph(g, moving) {
    const s = this.photo, k = this.scale, want = 1 / (k * this.dpr);
    let l = s.levels.findLastIndex(v => v.ft <= want * 1.35);
    if (l < 0) l = 0;
    g.imageSmoothingQuality = moving ? 'low' : 'medium';
    const c = Math.abs(Math.cos(this.rot)), n = Math.abs(Math.sin(this.rot)), hw = (this.w * c + this.h * n) / 2 / k, hh = (this.w * n + this.h * c) / 2 / k, step = s.size * s.levels[l].ft, over = .7 / k, far = step * .7072, rx = this.w / 2 / k + far, ry = this.h / 2 / k + far;
    for (let i = Math.floor((this.x - hw) / step); i * step < this.x + hw; i++) for (let j = Math.floor((this.y - hh) / step); j * step < this.y + hh; j++) {
      // Where the map is turned, the corners of that square are not seen.
      const dx = ((i + .5) * step - this.x), dy = (this.y - (j + .5) * step), co = Math.cos(this.rot), si = Math.sin(this.rot);
      if (Math.abs(dx * co - dy * si) > rx || Math.abs(dx * si + dy * co) > ry) continue;
      for (let m = l, a = i, b = j, parts = 1; m < s.levels.length; m++) {
        const t = s.levels[m].have.has(a + '_' + b) && this.tile(m, a, b);
        if (t) {
          const w = s.size / parts, u = (i - a * parts) * w, v = ((b + 1) * parts - 1 - j) * w;
          g.drawImage(t, u, v, w, w, i * step, -(j + 1) * step, step + over, step + over);
          break;
        }
        a = Math.floor(a / 2); b = Math.floor(b / 2); parts *= 2;
      }
    }
  }
  /** The drawing of the airport as paths in feet, made once. */
  trace() {
    const f = this.f, area = shapes => { const p = new Path2D(); for (const s of shapes) { s.forEach(([x, y], i) => p[i ? 'lineTo' : 'moveTo'](x, -y)); p.closePath(); } return p; };
    const along = (p, line) => line.forEach(([x, y], i) => p[i ? 'lineTo' : 'moveTo'](x, -y));
    const o = { pavement: area([...f.pavement]), taxi: new Path2D(), ramp: new Path2D(), marks: paths(f.marks), signs: new Map(), buildings: area(f.buildings) };
    for (const e of f.edges) if (e.kind !== 'runway') along(e.kind === 'ramp' ? o.ramp : o.taxi, e.line);
    for (const e of f.edges) if (e.name && e.kind !== 'runway') { const l = o.signs.get(e.name); if (!l || e.length > l.length) o.signs.set(e.name, e); }
    o.runways = f.runways.map(r => {
      const a = this.node.get(r.ends[0].node), b = this.node.get(r.ends[1].node), L = Math.hypot(b.x - a.x, b.y - a.y), W = r.width_ft / 2, paint = new Path2D();
      // In the runway's own measure: along from its first end, and across.
      const box = (s, c, l, w) => paint.rect(s, c - w / 2, l, w), n = r.width_ft >= 150 ? 6 : 4;
      for (const end of [0, 1]) {
        const at = (s, l) => end ? L - s - l : s;
        for (const side of [1, -1]) {
          for (let i = 0; i < n; i++) box(at(20, 150), side * (6 + i * (W - 10) / n), 150, 5.75);
          box(at(1020, 150), side * (W - 28), 150, 26); // the aiming point
          for (const [s, c] of L > 5000 ? [[500, 3], [1500, 2], [2000, 1], [2500, 1]] : []) for (let i = 0; i < c; i++) box(at(s, 75), side * (W - 20 - i * 9), 75, 6);
        }
      }
      for (let s = 330; s < L - 450; s += 200) box(s, 0, 120, 3);
      for (const side of [1, -1]) box(0, side * (W - 1.5), L, 3);
      return { r, x: a.x, y: a.y, L, W, turn: Math.atan2(-(b.y - a.y), b.x - a.x), paint };
    });
    return o;
  }
  diagram(g) {
    const o = this.lines, k = this.scale, full = this.p.diagram === 'full', thin = w => Math.max(w, 1 / k);
    g.lineCap = 'butt'; g.lineJoin = 'round';
    if (full) {
      g.fillStyle = g.strokeStyle = '#666a6c';
      // The photograph has the real paint, a few feet beside the line that is
      // drawn or worn away in places. Without its color there is one yellow line.
      if (this.drawn && this.photo && this.p.photo) { g.save(); g.globalCompositeOperation = 'saturation'; g.fillStyle = '#777'; g.fill(o.pavement, 'evenodd'); g.restore(); }
      // With the photograph, the pavement is see-through, so the gates can be checked against it.
      if (this.drawn) { if (this.photo && this.p.photo) { g.save(); g.globalAlpha = .4; g.fill(o.pavement, 'evenodd'); g.restore(); } else g.fill(o.pavement, 'evenodd'); } else { g.lineWidth = 170; g.lineCap = 'round'; g.stroke(o.ramp); g.lineWidth = 80; g.stroke(o.taxi); g.lineCap = 'butt'; }
      if (this.drawn && !this.photo) { g.fillStyle = '#8b9194'; g.fill(o.buildings); }
    }
    for (const w of o.runways) {
      const shut = this.info?.runways?.find(x => x.id === w.r.id)?.closed;
      g.save(); g.translate(w.x, -w.y); g.rotate(w.turn);
      if (full) { g.fillStyle = '#4b4e50'; g.fillRect(-5, -w.W - 5, w.L + 10, w.W * 2 + 10); }
      g.fillStyle = '#f2f4f4';
      if (k > .02) g.fill(w.paint); else { g.strokeStyle = '#f2f4f4'; g.lineWidth = 1 / k; g.strokeRect(0, -w.W, w.L, w.W * 2); }
      if (k > .03) w.r.ends.forEach((e, i) => { // the number, read by who lands there
        g.save(); g.translate(i ? w.L - 240 : 240, 0); g.rotate(i ? -Math.PI / 2 : Math.PI / 2); g.font = '700 76px "B612 Mono", monospace'; g.textAlign = 'center'; g.textBaseline = 'middle'; g.fillText(e.id, 0, 0); g.restore();
      });
      if (shut) for (const s of [260, w.L - 260]) { g.strokeStyle = '#ffd21f'; g.lineWidth = thin(16); g.beginPath(); g.moveTo(s - 70, -62); g.lineTo(s + 70, 62); g.moveTo(s - 70, 62); g.lineTo(s + 70, -62); g.stroke(); }
      g.restore();
    }
    strokeLines(g, o.marks, k); // whole: cut at the edge of the pavement they had gaps where that edge is rough
    g.strokeStyle = '#ffd21f'; g.lineWidth = thin(5);
    for (const e of this.f.edges) if (e.name && e.kind !== 'runway' && this.info?.closed.includes(e.name)) { const [x, y] = half(e.line); g.beginPath(); g.moveTo(x - 32, -y - 32); g.lineTo(x + 32, -y + 32); g.moveTo(x - 32, -y + 32); g.lineTo(x + 32, -y - 32); g.stroke(); }
  }
  /** The ring of cloud that ends what can be seen. */
  clouds(g) {
    const R = this.reach * this.scale, [cx, cy] = this.px(...this.tower), far = Math.max(...[[0, 0], [this.w, 0], [0, this.h], [this.w, this.h]].map(([x, y]) => Math.hypot(x - cx, y - cy)));
    if (far < R * .7) return;
    const near = Math.max(0, R * .72), haze = g.createRadialGradient(cx, cy, near, cx, cy, R * 1.04);
    haze.addColorStop(0, 'rgba(188,197,202,0)'); haze.addColorStop(.6, 'rgba(188,197,202,.42)'); haze.addColorStop(1, 'rgba(190,198,203,.98)');
    g.fillStyle = haze; g.fillRect(0, 0, this.w, this.h);
    const puff = cloud(), n = 84;
    for (let ring = 0; ring < 2; ring++) for (let i = 0; i < n; i++) {
      const u = noise(i * 7 + ring * 311), v = noise(i * 13 + 5 + ring * 97), a = (i + u * .8) / n * 2 * Math.PI + this.rot, d = R * (1.015 + ring * .09 + v * .06), s = R * (.17 + u * .11), x = cx + Math.cos(a) * d, y = cy + Math.sin(a) * d;
      if (x + s < 0 || y + s < 0 || x - s > this.w || y - s > this.h) continue;
      g.globalAlpha = .55 + v * .4;
      g.drawImage(puff, x - s, y - s, s * 2, s * 2);
    }
    g.globalAlpha = 1;
  }
  /** What does not move by itself. */
  scene(g, moving) {
    const d = this.dpr, k = this.scale * d, c = Math.cos(this.rot) * k, s = Math.sin(this.rot) * k;
    g.setTransform(d, 0, 0, d, 0, 0);
    g.fillStyle = this.p.ground; g.fillRect(0, 0, this.w, this.h);
    // From here on one unit is a foot, x to the east and y to the south.
    g.setTransform(c, s, -s, c, this.w * d / 2 - this.x * c - this.y * s, this.h * d / 2 - this.x * s + this.y * c);
    const matrix = g.getTransform();
    if (this.photo && this.p.photo) {
      this.photograph(g, moving);
      g.setTransform(d, 0, 0, d, 0, 0); g.fillStyle = `rgba(6,10,12,${(1 - this.p.bright / 100) * .85})`; g.fillRect(0, 0, this.w, this.h);
      g.setTransform(matrix);
    }
    if (this.p.diagram !== 'off') this.diagram(g);
    g.setTransform(d, 0, 0, d, 0, 0);
    const chart = asCharted(this.f, this.w, this.h, this.scale);
    if (this.scale > CLOSE && !chart && this.p.diagram !== 'off') { // close in one has to know which taxiway it is
      g.font = `700 13px ${this.c.font_mono}`; g.textAlign = 'center'; g.textBaseline = 'middle';
      for (const [name, x, y, w] of signs(g, this.f.edges, (x, y) => this.px(x, y), this.w, this.h, [], onRunways(this.f, (x, y) => this.px(x, y), this.scale))) { g.fillStyle = '#111'; g.fillRect(x - w / 2, y - 9, w, 18); g.fillStyle = '#ffd43a'; g.fillText(name, x, y + .5); }
    } else if (this.p.names && chart) { // as on the FAA's airport diagram
      g.font = `700 11px ${this.c.font_mono}`; g.textAlign = 'center'; g.textBaseline = 'middle';
      for (const [name, x, y, w] of charted(g, this.f, (x, y) => this.px(x, y), this.w, this.h)) { g.fillStyle = '#111'; g.fillRect(x - w / 2, y - 6.5, w, 13); g.fillStyle = '#ffd43a'; g.fillText(name, x, y + .5); }
    } else if (this.p.names && this.scale > .02) {
      g.font = `700 11px ${this.c.font_mono}`; g.textAlign = 'center'; g.textBaseline = 'middle';
      const took = [];
      for (const [name, e] of [...this.lines.signs].sort((a, b) => a[0].length - b[0].length)) {
        const [x, y] = this.px(...half(e.line)), w = g.measureText(name).width + 7;
        if (took.some(([p, q, r]) => Math.abs(p - x) < (w + r) / 2 + 2 && Math.abs(q - y) < 17)) continue;
        took.push([x, y, w]);
        g.fillStyle = '#111'; g.fillRect(x - w / 2, y - 7.5, w, 15); g.fillStyle = '#ffd43a'; g.fillText(name, x, y + .5); // as the signs beside a taxiway
      }
    }
    this.clouds(g);
  }
  draw(g) {
    const now = performance.now(), dt = Math.min(50, now - (this.drewAt || now - 16));
    this.drewAt = now;
    let live = this.drive(dt);
    if (this.want && Math.abs(this.want - this.reach) > 5) { this.reach += (this.want - this.reach) * (1 - Math.exp(-dt / 1200)); live = true; if (Math.abs(this.want - this.reach) <= 5) this.reach = this.want; }
    const p = this.p, moving = live || !!this.drag?.far;
    const key = [this.x, this.y, this.scale, this.rot, this.w, this.h, this.dpr, this.fresh, this.reach, !!this.photo, p.photo, p.bright, p.ground, p.diagram, p.names, this.info?.closed.join(), this.info?.runways.map(r => r.closed).join()].join();
    if (moving) { this.scene(g, true); this.still = null; } // drawn anew each time, so it goes straight to the screen
    else {
      if (this.still !== key) {
        this.back_ ||= document.createElement('canvas');
        if (this.back_.width !== this.canvas.width || this.back_.height !== this.canvas.height) { this.back_.width = this.canvas.width; this.back_.height = this.canvas.height; }
        this.scene(this.back_.getContext('2d'), false);
        this.still = key;
      }
      g.setTransform(1, 0, 0, 1, 0, 0); g.drawImage(this.back_, 0, 0);
    }
    g.setTransform(this.dpr, 0, 0, this.dpr, 0, 0);
    this.moving = moving && (live || !!this.drag) || now < (this.until || 0);
    if (live && now >= (this.until || 0)) this.dirty = true;
    this.traffic(g, now);
  }
  traffic(g, now) {
    this.seen = new Map(); this.boxes = []; this.hits = [];
    if (!this.info) return;
    const p = this.p, c = this.c, k = this.scale, lb = new Labels(), list = [];
    for (const m of this.marks.values()) {
      const [x, y, hdg] = this.place(m, now), a = this.sight(m, x, y), [sx, sy] = this.px(x, y);
      if (!a || sx < -80 || sy < -80 || sx > this.w + 80 || sy > this.h + 80) continue;
      const s = shape(m.type, m.cwt);
      // True to scale as soon as that is large enough to be recognized, larger ones always larger.
      const span = Math.max(s.span * k, (11 + 13 * Math.min(1.4, s.span / 120)) * p.size), f = span / s.span;
      list.push({ m, s, a, f, sx, sy, hdg, r: Math.max(span, s.length * f) / 2 });
      this.seen.set(m.cs, [sx, sy]);
    }
    list.sort((a, b) => (a.m.alt || 0) - (b.m.alt || 0));
    for (const { m, s, a, f, sx, sy, hdg, r } of list) {
      g.globalAlpha = a;
      if (m.air) { // its shadow, farther off the higher it is
        const h = Math.max(3, Math.min(16, (m.alt - this.f.elevation_ft) / 160));
        g.save(); g.translate(sx + h, sy + h); g.rotate(hdg * RAD + this.rot); g.scale(f, f); g.fillStyle = 'rgba(0,0,0,.32)'; g.fill(s.path); g.restore();
      }
      g.save(); g.translate(sx, sy); g.rotate(hdg * RAD + this.rot); g.scale(f, f);
      g.lineJoin = 'round'; g.strokeStyle = 'rgba(8,12,14,.8)'; g.lineWidth = 2 / f; g.stroke(s.path);
      g.fillStyle = p.plane; g.fill(s.path);
      g.strokeStyle = p.plane; g.lineWidth = 1 / f; g.stroke(s.detail);
      g.restore();
      if (m.cs === this.info.selected) { g.strokeStyle = c.pick; g.lineWidth = 1.5; g.beginPath(); g.arc(sx, sy, r + 5, 0, 7); g.stroke(); }
      lb.block(sx - r * .7, sy - r * .7, r * 1.4, r * 1.4);
      this.hits.push([sx, sy, m.cs, Math.max(12, r)]);
    }
    g.globalAlpha = 1; g.textAlign = 'left'; g.textBaseline = 'top';
    const big = p.text, font = `700 ${big}px ${c.font_mono}`, high = Math.round(big * 1.12);
    g.font = font;
    const em = g.measureText('M').width;
    // Blocks that were put somewhere by hand stand first; the others make room.
    for (const { m, a, sx, sy, r } of list.sort((x, y) => !!own.get(y.m.cs)?.at - !!own.get(x.m.cs)?.at)) {
      if (!this.shows(m)) continue;
      const o = own.get(m.cs) || {}, want = p.asks && this.info.wants.get(m.cs), picked = m.cs === this.info.selected;
      const lines = [p.id === 'none' ? '' : p.id === 'airline' ? (/^[A-Z]{3}\d/.test(m.cs) ? m.cs.slice(0, 3) : m.cs) : m.cs, p.type ? m.type + (m.air ? ' ' + String(Math.round(m.alt / 100)).padStart(3, '0') : '') : '', p.goes ? m.goes : ''].filter(Boolean);
      if (want) lines.push('*' + want.toUpperCase());
      if (!lines.length) continue;
      const w = Math.max(...lines.map(l => l.length)) * em + 6, h = lines.length * high + 3, far = r * .72 + 5 + (o.leader ?? p.leader) * 11;
      let x, y;
      if (o.at || !p.apart) [x, y] = o.at ? [sx + o.at[0], sy + o.at[1]] : lb.settle(sx, sy, w, h, far, 0, fixed(o.dir ?? p.dir, far, w, h));
      else { const q = lb.settle(sx, sy, w, h, far, m.spot ?? o.dir ?? p.dir); [x, y] = q; m.spot = q[2]; }
      if (o.at) lb.block(x, y, w, h);
      g.globalAlpha = Math.min(1, a * 3); // to be read for as long as the aircraft can be made out
      const tx = Math.max(x, Math.min(x + w, sx)), ty = Math.max(y, Math.min(y + h, sy)), l = Math.hypot(tx - sx, ty - sy);
      if (l > r * .7) { g.strokeStyle = p.ink; g.lineWidth = 1; g.beginPath(); g.moveTo(sx + (tx - sx) / l * r * .55, sy + (ty - sy) / l * r * .55); g.lineTo(tx, ty); g.stroke(); }
      g.fillStyle = picked ? 'rgba(0,0,0,.86)' : 'rgba(8,12,13,.66)'; g.fillRect(x, y, w, h);
      if (picked) { g.strokeStyle = c.pick; g.lineWidth = 1; g.strokeRect(x - .5, y - .5, w + 1, h + 1); }
      lines.forEach((t, i) => { g.fillStyle = want && i === lines.length - 1 ? c.warn : p.ink; g.fillText(t, x + 3, y + 2 + i * high); });
      this.boxes.push({ cs: m.cs, x, y, w, h });
    }
    g.globalAlpha = 1;
  }

  // --- The mouse ---------------------------------------------------------

  block(x, y) { return this.boxes?.findLast(b => x >= b.x && x <= b.x + b.w && y >= b.y && y <= b.y + b.h); }
  icon(x, y) { let best, least = 1; for (const [a, b, cs, r] of this.hits || []) { const d = Math.hypot(x - a, y - b) / r; if (d < least) { least = d; best = cs; } } return best; }
  hit(x, y) { return this.block(x, y)?.cs || this.icon(x, y); }
  click(x, y) { const cs = this.icon(x, y); if (cs) this.pick(cs, true); else this.o.select?.(null); }
  /** Selects an aircraft. Clicking one that is selected hides its data block,
   *  or shows it. */
  pick(cs, icon) {
    const m = this.marks.get(cs);
    if (icon && m && cs === this.info?.selected) this.set(cs, { show: !this.shows(m) });
    this.o.select?.(cs);
  }
}

function fixed(dir, far, w, h) {
  const a = dir * Math.PI / 4, dx = Math.sin(a) * far, dy = -Math.cos(a) * far, e = far * .3;
  return [dx > e ? dx : dx < -e ? dx - w : -w / 2, dy < -e ? dy - h : dy > e ? dy : -h / 2];
}
function half(line) {
  const d = line.slice(1).map((p, i) => Math.hypot(p[0] - line[i][0], p[1] - line[i][1]));
  let left = d.reduce((a, b) => a + b, 0) / 2;
  for (let i = 0; i < d.length; i++) { if (left <= d[i]) { const t = left / (d[i] || 1); return [line[i][0] + (line[i + 1][0] - line[i][0]) * t, line[i][1] + (line[i + 1][1] - line[i][1]) * t]; } left -= d[i]; }
  return line[0];
}

/** Sends for the tile that was asked for last, eight at a time, and forgets
 *  those that nobody has looked at for longest. */
function next() {
  while (going < 8 && queue.length) {
    const { key, url, done } = queue.pop();
    going++;
    fetch(url).then(r => r.ok ? r.blob() : Promise.reject(new Error(r.statusText))).then(createImageBitmap).then(map => {
      tiles.set(key, { map, used: performance.now() });
      if (tiles.size > 150) for (const [k, t] of [...tiles].filter(([, t]) => t.map).sort((a, b) => a[1].used - b[1].used).slice(0, 30)) { t.map.close(); tiles.delete(k); }
      done();
    }).catch(() => { setTimeout(() => tiles.delete(key), 3000); }).finally(() => { going--; next(); });
  }
}

const noise = n => { const v = Math.sin(n * 127.1 + 311.7) * 43758.5453; return v - Math.floor(v); };
let puffed;
/** One tuft of cloud, made of many soft spots. */
function cloud() {
  if (puffed) return puffed;
  puffed = document.createElement('canvas'); puffed.width = puffed.height = 256;
  const g = puffed.getContext('2d');
  for (let i = 0; i < 46; i++) {
    const a = noise(i) * 7, d = noise(i + 50) * 62, x = 128 + Math.cos(a) * d, y = 128 + Math.sin(a) * d, r = 24 + noise(i + 90) * 34, t = 205 + Math.round(noise(i + 130) * 34), f = g.createRadialGradient(x, y, 0, x, y, r);
    f.addColorStop(0, `rgba(${t},${t + 5},${t + 8},.34)`); f.addColorStop(1, `rgba(${t},${t + 5},${t + 8},0)`);
    g.fillStyle = f; g.fillRect(x - r, y - r, r * 2, r * 2);
  }
  return puffed;
}
