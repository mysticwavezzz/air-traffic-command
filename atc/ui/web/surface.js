// The airport surface display: runways, taxiways, stands and what moves on
// them, drawn from the facility's own graph.

import { View, Labels, colors } from './view.js';


export class Surface extends View {
  constructor(field, options = {}) {
    super('Map of the airport. Arrow keys move it, plus and minus zoom, 0 shows all of it.');
    this.f = field;
    this.o = options; // select(cs), wide: include the ramps' stands
    this.node = new Map(field.nodes.map(n => [n.id, n]));
    this.c = colors('field-grass', 'field-ramp', 'field-taxi', 'field-runway', 'field-line', 'field-hold', 'field-label', 'field-label-bg', 'field-closed', 'field-building',
      'dep', 'arr', 'ink', 'dim', 'pick', 'warn', 'bad', 'route', 'font-mono');
    this.marks = new Map();
    this.min = 0.01; this.max = 0.9;
    this.byName = new Map();
    this.lines = new Map(); // the way from one place to the next, bends and all
    for (const e of field.edges) { this.lines.set(e.from + ' ' + e.to, e.line); this.lines.set(e.to + ' ' + e.from, [...e.line].reverse()); }
    for (const e of field.edges) if (e.name) this.byName.set(e.name, [...(this.byName.get(e.name) || []), e]);
  }
  home() {
    const b = [Infinity, Infinity, -Infinity, -Infinity];
    for (const n of this.f.nodes) { b[0] = Math.min(b[0], n.x); b[1] = Math.min(b[1], n.y); b[2] = Math.max(b[2], n.x); b[3] = Math.max(b[3], n.y); }
    const pad = this.o.pad || { left: 24, right: 24, top: 48, bottom: 30 };
    this.scale = Math.min((this.w - pad.left - pad.right) / (b[2] - b[0]), (this.h - pad.top - pad.bottom) / (b[3] - b[1]));
    this.x = (b[0] + b[2]) / 2 + (pad.right - pad.left) / 2 / this.scale;
    this.y = (b[1] + b[3]) / 2 + (pad.top - pad.bottom) / 2 / this.scale;
  }
  /** Takes a new state: what is on the surface and how long the next one
   *  will take to come. */
  update(marks, info, interval) {
    const now = performance.now();
    const next = new Map();
    for (const m of marks) {
      const was = this.marks.get(m.cs), p = was && this.place(was, now);
      const far = p && Math.hypot(p[0] - m.x, p[1] - m.y) > 900;
      next.set(m.cs, { ...m, from: p && !far ? p : [m.x, m.y, m.hdg], t0: now, dt: interval });
    }
    this.marks = next;
    this.info = info; // closed taxiways, runways, selected, wants
    this.dirty = true;
    this.until = now + interval;
  }
  place(m, now) {
    const t = m.dt ? Math.min(1, (now - m.t0) / m.dt) : 1;
    const turn = ((m.hdg - m.from[2] + 540) % 360) - 180;
    return [m.from[0] + (m.x - m.from[0]) * t, m.from[1] + (m.y - m.from[1]) * t, m.from[2] + turn * t];
  }
  width(e) { return e.kind === 'ramp' ? 150 : e.kind === 'runway' ? 0 : 78; }
  base() { // what does not move, drawn once per zoom and place
    const key = [this.x, this.y, this.scale, this.w, this.h, this.dpr, (this.info?.closed || []).join(), JSON.stringify(this.info?.runways?.map(r => r.closed))].join();
    if (this.still?.key === key) return this.still;
    const cv = this.still?.canvas || document.createElement('canvas');
    cv.width = this.canvas.width; cv.height = this.canvas.height;
    const g = cv.getContext('2d'), c = this.c, k = this.scale;
    g.setTransform(this.dpr, 0, 0, this.dpr, 0, 0);
    g.fillStyle = c.field_grass; g.fillRect(0, 0, this.w, this.h);
    g.lineCap = 'round'; g.lineJoin = 'round';
    const line = (a, b) => { g.beginPath(); g.moveTo(...this.px(a.x, a.y)); g.lineTo(...this.px(b.x, b.y)); g.stroke(); };
    const at = id => this.node.get(id);
    const along = e => { g.beginPath(); e.line.forEach((p, i) => g[i ? 'lineTo' : 'moveTo'](...this.px(...p))); g.stroke(); };
    const area = shapes => { g.beginPath(); for (const s of shapes) { s.forEach((p, i) => g[i ? 'lineTo' : 'moveTo'](...this.px(...p))); g.closePath(); } };
    const drawn = this.f.pavement.length > 0;
    if (drawn) { // the aprons, and the taxiways as far as there is pavement
      area(this.f.pavement); g.fillStyle = c.field_ramp; g.fill('evenodd');
      g.save(); g.clip('evenodd');
      g.strokeStyle = c.field_taxi;
      for (const e of this.f.edges) if (e.kind === 'taxiway' || e.kind === 'protected') { g.lineWidth = Math.max(3, 95 * k); along(e); }
      g.restore();
      area(this.f.buildings); g.fillStyle = c.field_building; g.fill('evenodd'); g.strokeStyle = c.field_taxi; g.lineWidth = 1; g.stroke();
    } else for (const kind of ['ramp', 'taxiway', 'protected']) {
      g.strokeStyle = kind === 'ramp' ? c.field_ramp : c.field_taxi;
      for (const e of this.f.edges) if (e.kind === kind) { g.lineWidth = Math.max(kind === 'ramp' ? 2 : 3, this.width(e) * k); along(e); }
    }
    for (const e of this.f.edges) if (e.name && this.info?.closed?.includes(e.name)) { g.strokeStyle = c.field_closed; g.lineWidth = Math.max(3, 30 * k); g.setLineDash([6, 6]); along(e); g.setLineDash([]); }
    // Centerlines.
    g.strokeStyle = c.field_line; g.lineWidth = 1; g.globalAlpha = 0.35;
    if (k > 0.05) for (const e of this.f.edges) if (e.kind !== 'runway') along(e);
    g.globalAlpha = 1;
    // Runways.
    const ends = [];
    g.lineCap = 'butt';
    for (const r of this.f.runways) {
      const a = at(r.ends[0].node), b = at(r.ends[1].node), closed = this.info?.runways?.find(x => x.id === r.id)?.closed;
      g.strokeStyle = c.field_line; g.lineWidth = Math.max(7, r.width_ft * k + 2); line(a, b);
      g.strokeStyle = c.field_runway; g.lineWidth = Math.max(5, r.width_ft * k); line(a, b);
      g.strokeStyle = closed ? c.bad : c.field_line; g.lineWidth = 1; g.setLineDash(closed ? [2, 6] : [Math.max(4, 120 * k), Math.max(3, 80 * k)]); line(a, b); g.setLineDash([]);
      const [ax, ay] = this.px(a.x, a.y), [bx, by] = this.px(b.x, b.y), l = Math.hypot(bx - ax, by - ay) || 1;
      r.ends.forEach((e, i) => {
        const s = i ? 1 : -1;
        let x = (i ? bx : ax) + s * (bx - ax) / l * 14, y = (i ? by : ay) + s * (by - ay) / l * 14;
        while (ends.some(([p, q]) => Math.abs(p - x) < 26 && Math.abs(q - y) < 16)) { x += s * (bx - ax) / l * 6; y += s * (by - ay) / l * 6; if (Math.abs((bx - ax) / l) < 0.6) x += 8 * (Math.sign(x - ends[0][0]) || 1); }
        ends.push([x, y]);
        g.font = `700 14px ${c.font_mono}`; g.textAlign = 'center'; g.textBaseline = 'middle';
        g.fillStyle = closed ? c.bad : c.ink; g.fillText(e.id, x, y);
      });
    }
    // Hold lines.
    for (const n of this.f.nodes) if (n.kind === 'hold') {
      const e = this.f.edges.find(e => (e.from === n.id || e.to === n.id) && e.kind === 'protected');
      if (!e) continue;
      const o = this.lines.get(n.id + ' ' + (e.from === n.id ? e.to : e.from))[1], [x, y] = this.px(n.x, n.y), [ox, oy] = this.px(...o), l = Math.hypot(ox - x, oy - y) || 1;
      const nx = -(oy - y) / l, ny = (ox - x) / l, half = Math.max(4, 55 * k);
      g.strokeStyle = c.field_hold; g.lineWidth = 2; g.beginPath(); g.moveTo(x - nx * half, y - ny * half); g.lineTo(x + nx * half, y + ny * half); g.stroke();
    }
    // Names.
    const lb = new Labels();
    for (const [x, y] of ends) lb.block(x - 12, y - 9, 24, 18);
    g.font = `400 11px ${c.font_mono}`;
    const many = k > 0.045;
    for (const [name, es] of this.byName) {
      if (!many && name.length > 1) continue;
      const long = es.filter(e => e.kind !== 'runway').sort((a, b) => b.length - a.length || len(this, b) - len(this, a)).sort((a, b) => len(this, b) - len(this, a));
      const e = long[0];
      if (!e) continue;
      const [x, y] = this.px(...middle(e.line)), w = g.measureText(name).width + 8;
      if (lb.taken.some(([p, q, r, s]) => x - w / 2 < p + r && x + w / 2 > p && y - 8 < q + s && y + 8 > q)) continue;
      lb.block(x - w / 2, y - 8, w, 16);
      g.fillStyle = c.field_label_bg; g.fillRect(x - w / 2, y - 7.5, w, 15);
      g.fillStyle = c.field_label; g.fillText(name, x, y + 0.5);
    }
    if (k > 0.11) for (const n of this.f.nodes) if (n.kind === 'parking' && n.label) {
      const [x, y] = this.px(n.x, n.y), t = short(n.label);
      g.fillStyle = c.dim; g.font = `400 10px ${c.font_mono}`;
      const w = g.measureText(t).width + 4;
      if (lb.taken.some(([p, q, r, s]) => x - w / 2 < p + r && x + w / 2 > p && y + 8 < q + s && y + 20 > q)) continue;
      lb.block(x - w / 2, y + 8, w, 12);
      g.fillText(t, x, y + 14);
    }
    return this.still = { key, canvas: cv, labels: lb.taken };
  }
  route(g, nodes, color, dash) {
    if (!nodes || nodes.length < 2) return;
    g.strokeStyle = color; g.lineWidth = 3; g.lineJoin = 'round'; g.setLineDash(dash); g.beginPath();
    nodes.forEach((id, i) => { for (const p of i ? this.lines.get(nodes[i - 1] + ' ' + id) || [] : []) g.lineTo(...this.px(...p)); if (!i) { const n = this.node.get(id); if (n) g.moveTo(...this.px(n.x, n.y)); } });
    g.stroke(); g.setLineDash([]);
  }
  draw(g) {
    const now = performance.now(), c = this.c, still = this.base(), info = this.info || {};
    this.moving = now < (this.until || 0);
    g.setTransform(1, 0, 0, 1, 0, 0); g.drawImage(still.canvas, 0, 0); g.setTransform(this.dpr, 0, 0, this.dpr, 0, 0);
    // Runways that are occupied.
    for (const r of info.runways || []) if (r.occupied.length) {
      const d = this.f.runways.find(x => x.id === r.id), a = this.node.get(d.ends[0].node), b = this.node.get(d.ends[1].node);
      g.strokeStyle = c.warn; g.globalAlpha = 0.5; g.lineWidth = Math.max(5, d.width_ft * this.scale) + 4; g.beginPath(); g.moveTo(...this.px(a.x, a.y)); g.lineTo(...this.px(b.x, b.y)); g.stroke();
      g.globalAlpha = 1; g.strokeStyle = c.field_runway; g.lineWidth = Math.max(5, d.width_ft * this.scale); g.stroke();
    }
    const sel = this.marks.get(info.selected);
    if (sel?.path?.length > 1) { const p = this.place(sel, now); g.beginPath(); g.moveTo(...this.px(p[0], p[1])); this.route(g, sel.path, c.route, []); }
    const lb = new Labels();
    lb.taken = [...still.labels];
    const list = [...this.marks.values()].map(m => ({ m, p: this.place(m, now) })).map(o => ({ ...o, s: this.px(o.p[0], o.p[1]) }));
    const size = Math.max(14, Math.min(26, 90 * this.scale));
    this.hits = [];
    for (const { m, p, s } of list) {
      const picked = m.cs === info.selected, idle = m.phase === 'at_stand' && !picked && !info.wants?.has(m.cs);
      g.globalAlpha = idle ? 0.45 : 1;
      plane(g, s[0], s[1], p[2], idle ? size * 0.8 : size, m.dep ? c.dep : c.arr, picked ? c.pick : null);
      g.globalAlpha = 1;
      lb.block(s[0] - size * 0.6, s[1] - size * 0.6, size * 1.2, size * 1.2);
      this.hits.push([s[0], s[1], m.cs]);
    }
    g.textAlign = 'left'; g.textBaseline = 'top';
    for (const { m, s } of list) {
      const picked = m.cs === info.selected, want = info.wants?.get(m.cs);
      if (!picked && !want && (m.phase === 'at_stand' || this.o.tags === false)) continue;
      const l1 = m.cs, l2 = [m.type, want ? want.toUpperCase() : m.kt >= 40 ? m.kt + ' kt' : ''].filter(Boolean).join(' ');
      g.font = `700 12px ${c.font_mono}`; const w1 = g.measureText(l1).width;
      g.font = `400 10.5px ${c.font_mono}`; const w = Math.max(w1, g.measureText(l2).width) + 9;
      const [x, y, i] = lb.place(s[0], s[1], w, 28, size * 0.75, m.spot || 0);
      m.spot = i;
      g.strokeStyle = m.dep ? c.dep : c.arr; g.globalAlpha = 0.7; g.lineWidth = 1; g.beginPath(); g.moveTo(...s); g.lineTo(Math.max(x, Math.min(x + w, s[0])), Math.max(y, Math.min(y + 28, s[1]))); g.stroke(); g.globalAlpha = 1;
      g.fillStyle = c.field_label_bg; g.fillRect(x, y, w, 28);
      g.strokeStyle = picked ? c.pick : want ? c.warn : m.dep ? c.dep : c.arr; g.lineWidth = picked ? 2 : 1; g.strokeRect(x + 0.5, y + 0.5, w - 1, 27);
      g.fillStyle = c.ink; g.font = `700 12px ${c.font_mono}`; g.fillText(l1, x + 5, y + 3);
      g.fillStyle = want ? c.warn : c.dim; g.font = `400 10.5px ${c.font_mono}`; g.fillText(l2, x + 5, y + 16);
      this.hits.push([x + w / 2, y + 14, m.cs, w / 2, 14]);
    }
  }
  click(px, py) {
    let best, d = 16;
    for (const [x, y, cs, w, hh] of this.hits || []) {
      const e = w ? (Math.abs(px - x) <= w && Math.abs(py - y) <= hh ? 0 : 99) : Math.hypot(px - x, py - y);
      if (e < d) { d = e; best = cs; }
    }
    if (best) return this.o.select?.(best);
    this.o.select?.(null);
  }
}

const len = (s, e) => { const a = s.node.get(e.from), b = s.node.get(e.to); return Math.hypot(a.x - b.x, a.y - b.y); };

/** The point halfway along a line. */
function middle(line) {
  const d = line.slice(1).map((p, i) => Math.hypot(p[0] - line[i][0], p[1] - line[i][1]));
  let left = d.reduce((a, b) => a + b, 0) / 2;
  for (let i = 0; i < d.length; i++) {
    if (left <= d[i]) { const t = left / (d[i] || 1); return [line[i][0] + (line[i + 1][0] - line[i][0]) * t, line[i][1] + (line[i + 1][1] - line[i][1]) * t]; }
    left -= d[i];
  }
  return line[0];
}

/** A stand's name as it fits on the map: Terminal stand 6 as T6. */
const short = l => { const m = /^(.*?)(?: stand)? (\d+)$/.exec(l); return m ? m[1].split(' ').map(w => w[0].toUpperCase()).join('') + m[2] : l; };

/** Draws an aircraft seen from above. */
export function plane(g, x, y, heading, size, color, ring) {
  g.save(); g.translate(x, y);
  if (ring) { g.strokeStyle = ring; g.lineWidth = 2; g.beginPath(); g.arc(0, 0, size * 0.85, 0, 7); g.stroke(); }
  g.rotate(heading * Math.PI / 180); g.scale(size / 20, size / 20);
  g.fillStyle = color; g.beginPath();
  g.moveTo(0, -10); g.quadraticCurveTo(1.7, -8, 1.7, -4); g.lineTo(9.5, 2); g.lineTo(9.5, 4); g.lineTo(1.7, 1.6); g.lineTo(1.4, 6.5); g.lineTo(4, 8.6); g.lineTo(4, 10); g.lineTo(0, 9);
  g.lineTo(-4, 10); g.lineTo(-4, 8.6); g.lineTo(-1.4, 6.5); g.lineTo(-1.7, 1.6); g.lineTo(-9.5, 4); g.lineTo(-9.5, 2); g.lineTo(-1.7, -4); g.quadraticCurveTo(-1.7, -8, 0, -10);
  g.fill(); g.restore();
}
