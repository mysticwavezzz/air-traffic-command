// The airport surface display: runways, taxiways, stands and what moves on
// them, drawn from the facility's own graph.

import { CLOSE, paths, signs, onRunways, strokeLines, charted, asCharted } from './lines.js';
import { View, Labels, colors } from './view.js';

export class Surface extends View {
  constructor(field, options = {}) {
    super('Map of the airport. Arrow keys move it, plus and minus zoom, 0 shows all of it.');
    this.f = field;
    this.o = options; // select(cs), pad, tags ('auto', 'all' or 'off'), rot, moved(): a block was put somewhere, and near: only the stands of that area
    this.rot = options.rot || 0;
    this.node = new Map(field.nodes.map(n => [n.id, n]));
    this.c = colors('field-grass', 'field-ramp', 'field-taxi', 'field-runway', 'field-line', 'field-hold', 'field-label', 'field-label-bg', 'field-closed', 'field-building', 'field-name', 'field-dep', 'field-arr',
      'dep', 'arr', 'ink', 'dim', 'pick', 'warn', 'bad', 'route', 'font-mono');
    this.marks = new Map();
    this.put = new Map(); // where somebody has put a data block, from the aircraft
    this.side = new Map(); // the side each block is on, which it keeps
    this.min = 0.01; this.max = 0.9;
    this.byName = new Map();
    this.paint = paths(field.marks);
    this.lines = new Map(); // the way from one place to the next, bends and all
    for (const e of field.edges) { this.lines.set(e.from + ' ' + e.to, e.line); this.lines.set(e.to + ' ' + e.from, [...e.line].reverse()); }
    for (const e of field.edges) if (e.name) this.byName.set(e.name, [...(this.byName.get(e.name) || []), e]);
  }
  /** Where something of a lesson is on the screen. */
  teach(m) {
    if (m.callsign) { const a = this.marks.get(m.callsign); if (!a) return null; const p = this.place(a, performance.now()); return [this.px(p[0], p[1])]; }
    const at = (lat, lon) => this.px((lon - this.f.ref_lon) * 60 * 6076.12 * Math.cos(this.f.ref_lat * Math.PI / 180), (lat - this.f.ref_lat) * 60 * 6076.12);
    return m.points?.length ? Array.from({ length: m.points.length / 2 }, (_, i) => at(m.points[2 * i + 1], m.points[2 * i])) : [at(m.lat, m.lon)];
  }
  /** The place under a point of the screen, as longitude and latitude. */
  ground(p) { const [x, y] = this.un(...p); return [this.f.ref_lon + x / (60 * 6076.12 * Math.cos(this.f.ref_lat * Math.PI / 180)), this.f.ref_lat + y / (60 * 6076.12)]; }
  home() {
    // Everything there is, turned as the map is, and as large as it fits.
    const c = Math.cos(this.rot), s = Math.sin(this.rot), b = [Infinity, Infinity, -Infinity, -Infinity], pad = (typeof this.o.pad === 'function' ? this.o.pad(this.w, this.h) : this.o.pad) || { left: 24, right: 24, top: 40, bottom: 24 };
    let ps = this.f.nodes.filter(n => !this.o.near || n.kind === 'parking' && (n.area === this.o.near || n.label?.startsWith('Terminal')));
    if (this.o.near && ps.length > 2) { // the main terminal, where a small one stands far from it
      const by = (n, d) => ps.filter(m => Math.hypot(m.x - n.x, m.y - n.y) < d), mid = ps.reduce((a, n) => { const k = by(n, 2000).length; return k > a[0] ? [k, n] : a; }, [0, null])[1];
      ps = by(mid, 4000);
    }
    for (const n of ps) {
      const u = n.x * c + n.y * s, v = n.x * s - n.y * c;
      b[0] = Math.min(b[0], u); b[1] = Math.min(b[1], v); b[2] = Math.max(b[2], u); b[3] = Math.max(b[3], v);
    }
    const w = Math.max(120, this.w - pad.left - pad.right), h = Math.max(120, this.h - pad.top - pad.bottom), more = this.o.near ? 700 : 0;
    this.scale = Math.min(w / (b[2] - b[0] + more), h / (b[3] - b[1] + more));
    const u = (b[0] + b[2]) / 2 - (pad.left - pad.right) / 2 / this.scale, v = (b[1] + b[3]) / 2 - (pad.top - pad.bottom) / 2 / this.scale;
    this.x = u * c + v * s; this.y = u * s - v * c;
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
    for (const m of [this.put, this.side]) for (const cs of m.keys()) if (!next.has(cs)) m.delete(cs);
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
    const key = [this.x, this.y, this.scale, this.rot, this.w, this.h, this.dpr, (this.info?.closed || []).join(), JSON.stringify(this.info?.runways?.map(r => [r.closed, r.use]))].join();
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
      g.fillStyle = c.field_building; for (const b of this.f.buildings) { area([b]); g.fill(); } // one by one: outlines that overlap would take each other out
    } else for (const kind of ['ramp', 'taxiway', 'protected']) {
      g.strokeStyle = kind === 'ramp' ? c.field_ramp : c.field_taxi;
      for (const e of this.f.edges) if (e.kind === kind) { g.lineWidth = Math.max(kind === 'ramp' ? 2 : 3, this.width(e) * k); along(e); }
    }
    for (const e of this.f.edges) if (e.name && this.info?.closed?.includes(e.name)) { g.strokeStyle = c.field_closed; g.lineWidth = Math.max(5, 80 * k); g.setLineDash([2, 5]); along(e); g.setLineDash([]); }
    // Runways.
    const ends = [], active = new Set((this.info?.runways || []).flatMap(r => r.use || []));
    g.lineCap = 'butt';
    for (const r of this.f.runways) {
      const a = at(r.ends[0].node), b = at(r.ends[1].node), closed = this.info?.runways?.find(x => x.id === r.id)?.closed;
      g.strokeStyle = c.field_line; g.lineWidth = Math.max(7, r.width_ft * k + 2); line(a, b);
      g.strokeStyle = c.field_runway; g.lineWidth = Math.max(5, r.width_ft * k); line(a, b);
      g.strokeStyle = closed ? c.bad : c.field_line; g.lineWidth = 1; g.setLineDash(closed ? [2, 6] : [Math.max(5, 120 * k), Math.max(4, 80 * k)]); line(a, b); g.setLineDash([]);
      const [ax, ay] = this.px(a.x, a.y), [bx, by] = this.px(b.x, b.y), l = Math.hypot(bx - ax, by - ay) || 1;
      r.ends.forEach((e, i) => {
        const s = i ? 1 : -1;
        let x = (i ? bx : ax) + s * (bx - ax) / l * 14, y = (i ? by : ay) + s * (by - ay) / l * 14;
        while (ends.some(([p, q]) => Math.abs(p - x) < 26 && Math.abs(q - y) < 16)) { x += s * (bx - ax) / l * 6; y += s * (by - ay) / l * 6; if (Math.abs((bx - ax) / l) < 0.6) x += 8 * (Math.sign(x - ends[0][0]) || 1); }
        ends.push([x, y]);
        g.font = `700 14px ${c.font_mono}`; g.textAlign = 'center'; g.textBaseline = 'middle';
        g.fillStyle = closed ? c.bad : active.has(e.id) ? c.ink : c.dim; g.fillText(e.id, x, y);
        if (active.has(e.id) && !closed) { // the end in use: an arrow the way the traffic goes
          const ux = -s * (bx - ax) / l, uy = -s * (by - ay) / l, qx = (i ? bx : ax) + ux * 16, qy = (i ? by : ay) + uy * 16;
          g.fillStyle = c.field_dep; g.beginPath(); g.moveTo(qx + ux * 9, qy + uy * 9); g.lineTo(qx - uy * 4.5, qy + ux * 4.5); g.lineTo(qx + uy * 4.5, qy - ux * 4.5); g.closePath(); g.fill();
        }
      });
    }
    // The painted lines, each as it is painted.
    g.save();
    { const [ox, oy] = this.px(0, 0), [ux, uy] = this.px(1, 0), [vx, vy] = this.px(0, -1); g.transform(ux - ox, uy - oy, vx - ox, vy - oy, ox, oy); }
    strokeLines(g, this.paint, k, { dim: .75 });
    g.restore();
    // Names.
    const lb = new Labels();
    for (const [x, y] of ends) lb.block(x - 12, y - 9, 24, 18);
    g.font = `400 11px ${c.font_mono}`;
    const many = k > 0.045, runway = onRunways(this.f, (x, y) => this.px(x, y), k);
    const chart = asCharted(this.f, this.w, this.h, k);
    if (k > CLOSE && !chart) { // close in, those in sight are named
      g.font = `600 13px ${c.font_mono}`;
      for (const [name, x, y, w] of signs(g, this.f.edges, (x, y) => this.px(x, y), this.w, this.h, lb.taken, onRunways(this.f, (x, y) => this.px(x, y), k))) {
        lb.block(x - w / 2, y - 9, w, 18);
        g.fillStyle = c.field_label_bg; g.fillRect(x - w / 2, y - 9, w, 18);
        g.fillStyle = c.field_label; g.fillText(name, x, y + .5);
      }
    } else if (chart) { // as on the FAA's airport diagram
      g.font = `600 11px ${c.font_mono}`;
      for (const [name, x, y, w] of charted(g, this.f, (x, y) => this.px(x, y), this.w, this.h, lb.taken)) {
        lb.block(x - w / 2, y - 7, w, 14);
        g.fillStyle = c.field_label_bg; g.fillRect(x - w / 2, y - 6.5, w, 13);
        g.fillStyle = c.field_label; g.fillText(name, x, y + .5);
      }
    } else for (const [name, es] of this.byName) {
      if (!many && name.length > 1) continue;
      const long = es.filter(e => e.kind !== 'runway').sort((a, b) => b.length - a.length || len(this, b) - len(this, a)).sort((a, b) => len(this, b) - len(this, a));
      if (!long.length) continue;
      // On the longest part, unless that is where a runway is.
      const w = g.measureText(name).width + 8, spots = long.flatMap(e => [.5, .3, .7].map(s => this.px(...middle(e.line, s))));
      const [x, y] = spots.find(([x, y]) => !runway(x, y, w, 14)) || spots[0];
      if (lb.taken.some(([p, q, r, s]) => x - w / 2 < p + r && x + w / 2 > p && y - 8 < q + s && y + 8 > q)) continue;
      lb.block(x - w / 2, y - 8, w, 16);
      g.fillStyle = c.field_label_bg; g.fillRect(x - w / 2 + 1, y - 7, w - 2, 14);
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
    if (k <= 0.11) { // what each ramp is, while its stands are too close together to be named
      const areas = new Map();
      for (const n of this.f.nodes) if (n.kind === 'parking' && n.label) { const a = ramp(n.label), l = areas.get(a) || []; l.push(n); areas.set(a, l); }
      g.font = `400 10.5px ${c.font_mono}`; g.fillStyle = c.field_name;
      for (const [a, all] of this.o.plain ? [] : areas) {
        const first = this.px(all[0].x, all[0].y), l = all.some(n => Math.hypot(this.px(n.x, n.y)[0] - first[0], this.px(n.x, n.y)[1] - first[1]) > 150) && !/^(TERMINAL|GATES)/.test(a) ? [all[0]] : all;
        const at = l.map(n => this.px(n.x, n.y)), left = Math.min(...at.map(q => q[0])), w = g.measureText(a).width, y = at.reduce((t, q) => t + q[1], 0) / at.length;
        const mid = at.reduce((t, q) => t + q[0], 0) / at.length;
        const gates = /^GATES (.+)/.exec(a);
        if (gates) { // on the middle of the concourse, one under the other: concourses stand close together
          if (lb.taken.some(([p, q, r, s]) => mid - 16 < p + r && mid + 16 > p && y - 13 < q + s && y + 13 > q)) continue;
          lb.block(mid - 16, y - 13, 32, 26); g.fillStyle = c.field_label;
          g.font = `400 9px ${c.font_mono}`; g.fillText('GATES', mid, y - 7); g.font = `600 14px ${c.font_mono}`; g.fillText(gates[1], mid, y + 5);
          g.font = `400 10.5px ${c.font_mono}`; g.fillStyle = c.field_name; continue;
        }
        for (const [x, yy] of [[left - w / 2 - 14, y], [Math.max(...at.map(q => q[0])) + w / 2 + 14, y], [left + w / 2, Math.min(...at.map(q => q[1])) - 14]]) {
          if (lb.taken.some(([p, q, r, s]) => x - w / 2 < p + r && x + w / 2 > p && yy - 7 < q + s && yy + 7 > q)) continue;
          lb.block(x - w / 2, yy - 7, w, 14); g.fillText(a, x, yy); break;
        }
      }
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
      g.strokeStyle = c.warn; g.globalAlpha = 0.9; g.lineWidth = Math.max(5, d.width_ft * this.scale) + 4; g.beginPath(); g.moveTo(...this.px(a.x, a.y)); g.lineTo(...this.px(b.x, b.y)); g.stroke();
      g.globalAlpha = 1; g.strokeStyle = c.field_runway; g.lineWidth = Math.max(5, d.width_ft * this.scale); g.stroke();
      g.strokeStyle = c.field_line; g.lineWidth = 1; g.setLineDash([Math.max(5, 120 * this.scale), Math.max(4, 80 * this.scale)]); g.stroke(); g.setLineDash([]);
    }
    const sel = this.marks.get(info.selected);
    if (sel?.path?.length > 1) { const p = this.place(sel, now); g.beginPath(); g.moveTo(...this.px(p[0], p[1])); this.route(g, sel.path, c.route, []); }
    const lb = new Labels();
    lb.taken = [...still.labels];
    const list = [...this.marks.values()].map(m => ({ m, p: this.place(m, now) })).map(o => ({ ...o, s: this.px(o.p[0], o.p[1]) }));
    const size = Math.max(13, Math.min(34, 110 * this.scale));
    this.hits = [];
    for (const { m, p, s } of list) {
      if (m.phase === 'vehicle') { // a square, and no strip
        g.fillStyle = c.warn; g.save(); g.translate(s[0], s[1]); g.rotate((p[2] + this.rot * 180 / Math.PI) * Math.PI / 180); g.fillRect(-4, -5, 8, 10); g.restore();
        g.font = `700 11px ${c.font_mono}`; g.textAlign = 'left'; g.textBaseline = 'middle'; g.fillText(m.cs, s[0] + 9, s[1]); lb.block(s[0] - 6, s[1] - 7, 52, 14); continue;
      }
      const picked = m.cs === info.selected, idle = m.phase === 'at_stand' && !picked && !info.wants?.has(m.cs);
      g.globalAlpha = idle ? 0.45 : 1;
      plane(g, s[0], s[1], p[2] + this.rot * 180 / Math.PI, idle ? size * 0.85 : size, idle ? c.ink : m.dep ? c.field_dep : c.field_arr, picked ? c.pick : null, m.eyes && !idle);
      g.globalAlpha = 1;
      lb.block(s[0] - size * 0.6, s[1] - size * 0.6, size * 1.2, size * 1.2);
      this.hits.push([s[0], s[1], m.cs]);
    }
    g.textAlign = 'left'; g.textBaseline = 'top';
    // The ones that matter most are placed first, so that the others give way:
    // who is selected, then who has been put somewhere, who wants something, and
    // who moves. Within each the order never changes, so that nothing jumps.
    const mode = this.o.tags === false ? 'off' : this.o.tags === true || !this.o.tags ? 'auto' : this.o.tags;
    const rank = m => m.cs === info.selected ? 0 : this.put.has(m.cs) ? 1 : info.wants?.has(m.cs) ? 2 : m.phase === 'at_stand' ? 4 : 3;
    const shown = list.filter(({ m }) => m.phase !== 'vehicle' && (rank(m) < 2 || !m.mute && mode !== 'off' && (m.phase !== 'at_stand' || info.wants?.has(m.cs) || mode === 'all' || this.o.near))).map(o => ({ ...o, rank: rank(o.m) })).sort((a, b) => a.rank - b.rank || (a.m.cs < b.m.cs ? -1 : 1));
    const inside = shown.filter(({ s }) => s[0] > 0 && s[1] > 0 && s[0] < this.w && s[1] < this.h).length, full = this.w * this.h / 21000;
    const crowded = mode === 'auto' && inside > full;
    for (const { m, s, rank } of shown) {
      const picked = !rank, want = info.wants?.get(m.cs), brief = crowded && rank > 1 && !(rank === 2 && inside < full * 1.6), l1 = m.cs + (brief && want ? '*' : ''), l2 = brief ? '' : [m.type, m.goes, m.kt >= 40 ? m.kt + 'KT' : ''].filter(Boolean).join(' '), l3 = want && !brief ? '*' + want.toUpperCase() : m.phase === 'at_stand' ? '' : m.notes?.includes('wrong_code') ? 'WC ' + m.code : m.eyes ? 'NO XPDR' : '', tall = l3 ? 39 : l2 ? 27 : 15, tone = picked ? c.pick : m.dep ? c.field_dep : c.field_arr;
      g.font = `700 12px ${c.font_mono}`; const w1 = g.measureText(l1).width;
      g.font = `400 10.5px ${c.font_mono}`; const w = Math.max(w1, g.measureText(l2).width, g.measureText(l3).width) + 6;
      const tag = this.put.get(m.cs), [x, y, i] = lb.settle(s[0], s[1], w, tall, size * 0.75 + 7, this.side.get(m.cs) ?? 1, tag);
      if (!tag) this.side.set(m.cs, i);
      const ex = Math.max(x, Math.min(x + w, s[0])), ey = Math.max(y, Math.min(y + tall, s[1]));
      if (Math.hypot(ex - s[0], ey - s[1]) > 4) { g.strokeStyle = tone; g.globalAlpha = 0.75; g.lineWidth = 1; g.beginPath(); g.moveTo(...s); g.lineTo(ex, ey); g.stroke(); g.globalAlpha = 1; }
      g.fillStyle = c.field_label_bg; g.fillRect(x, y, w, tall);
      if (picked) { g.strokeStyle = c.pick; g.strokeRect(x - .5, y - .5, w + 1, tall + 1); }
      g.fillStyle = tone; g.font = `700 12px ${c.font_mono}`; g.fillText(l1, x + 3, y + 2);
      g.font = `400 10.5px ${c.font_mono}`; g.fillText(l2, x + 3, y + 15);
      if (l3) { g.fillStyle = c.warn; g.font = `700 10.5px ${c.font_mono}`; g.fillText(l3, x + 3, y + 27); }
      this.hits.push([x + w / 2, y + tall / 2, m.cs, w / 2, tall / 2]);
    }
    this.canvas.blocks = this.hits.filter(h => h[3]).map(([x, y, cs, w, h]) => [x - w, y - h, w * 2, h * 2, cs]); // for tests
  }
  /** The data block at a place, for moving it. */
  block(px, py) { return (this.hits || []).findLast(h => h[3] && Math.abs(px - h[0]) <= h[3] && Math.abs(py - h[1]) <= h[4]); }
  down(e) {
    const at = this.at(e), b = this.block(...at);
    super.down(e);
    if (b && this.drag) this.held = { cs: b[2], dx: b[0] - b[3] - at[0], dy: b[1] - b[4] - at[1], from: at };
  }
  move(e) {
    const o = this.held;
    if (!o) { if (!this.pointers.size) this.canvas.style.cursor = this.block(...this.at(e)) ? 'grab' : ''; return super.move(e); }
    const at = this.at(e), m = this.marks.get(o.cs);
    if (!m || !o.far && Math.hypot(at[0] - o.from[0], at[1] - o.from[1]) < 5) return;
    o.far = this.drag.far = true;
    const p = this.place(m, performance.now()), s = this.px(p[0], p[1]);
    this.put.set(o.cs, [at[0] + o.dx - s[0], at[1] + o.dy - s[1]]);
    this.dirty = true;
  }
  up(e) { this.held = null; super.up(e); }
  /** Gives the blocks their own places again. */
  tidy() { this.put.clear(); this.side.clear(); this.dirty = true; }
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
function middle(line, part = .5) {
  const d = line.slice(1).map((p, i) => Math.hypot(p[0] - line[i][0], p[1] - line[i][1]));
  let left = d.reduce((a, b) => a + b, 0) * part;
  for (let i = 0; i < d.length; i++) {
    if (left <= d[i]) { const t = left / (d[i] || 1); return [line[i][0] + (line[i + 1][0] - line[i][0]) * t, line[i][1] + (line[i + 1][1] - line[i][1]) * t]; }
    left -= d[i];
  }
  return line[0];
}

/** A stand's name as it fits on the map: Terminal stand 6 as T6. */
// The ramp that a stand is on: GATES A for Gate A12, NORTH APRON for North apron stand 3.
const ramp = l => { const gate = /^Gate ([A-Z]*)\d*[A-Z]?$/.exec(l); return gate ? ('GATES ' + gate[1]).trim() : l.replace(/(?: stand)? \d+$/, '').toUpperCase(); };
// What a stand is called on the map: A12 for Gate A12, NA3 for North apron stand 3.
const short = l => { const gate = /^Gate (\w+)$/.exec(l); if (gate) return gate[1]; const m = /^(.*?)(?: stand)? (\d+)$/.exec(l); return m ? m[1].split(' ').map(w => w[0].toUpperCase()).join('') + m[2] : l; };

/** Draws an aircraft seen from above. */
export function plane(g, x, y, heading, size, color, ring, hollow) {
  g.save(); g.translate(x, y);
  if (ring) { g.strokeStyle = ring; g.lineWidth = 2; g.beginPath(); g.arc(0, 0, size * 0.85, 0, 7); g.stroke(); }
  g.rotate(heading * Math.PI / 180); g.scale(size / 20, size / 20);
  g.fillStyle = color; g.beginPath();
  g.moveTo(0, -10); g.quadraticCurveTo(1.7, -8, 1.7, -4); g.lineTo(9.5, 2); g.lineTo(9.5, 4); g.lineTo(1.7, 1.6); g.lineTo(1.4, 6.5); g.lineTo(4, 8.6); g.lineTo(4, 10); g.lineTo(0, 9);
  g.lineTo(-4, 10); g.lineTo(-4, 8.6); g.lineTo(-1.4, 6.5); g.lineTo(-1.7, 1.6); g.lineTo(-9.5, 4); g.lineTo(-9.5, 2); g.lineTo(-1.7, -4); g.quadraticCurveTo(-1.7, -8, 0, -10);
  if (hollow) { g.closePath(); g.strokeStyle = color; g.lineWidth = 1.6; g.stroke(); } else g.fill(); // its transponder is off
  g.restore();
}
