// The radar display.

import { View, Labels, colors } from './view.js';

const RAD = Math.PI / 180;

export class Scope extends View {
  /** options: select(cs), vector(cs, heading), range in miles, small. */
  constructor(field, chart, options = {}) {
    super('Radar display. Arrow keys move it, plus and minus change the range, 0 goes back to the airport.');
    this.f = field; this.chart = chart; this.o = options;
    this.range = options.range || 40;
    this.min = 0.8; this.max = 90;
    this.kx = 60 * Math.cos(chart.lat * RAD);
    this.maps = new Map(); // id -> lines
    this.show = { rings: true, finals: true, fixes: !options.small, trails: true, lines: 1, ...options.show };
    this.trail = new Map();
    this.targets = [];
    this.c = colors('scope', 'scope-ring', 'scope-map', 'scope-final', 'scope-fix', 'scope-own', 'scope-other', 'scope-vfr', 'scope-trail', 'pick', 'warn', 'bad', 'ink', 'dim', 'font-mono');
  }
  home() { this.x = this.y = 0; this.scale = Math.min(this.w, this.h) / 2 / this.range; }
  zoomed() { this.o.zoomed?.(this.miles()); }
  miles() { return Math.min(this.w, this.h) / 2 / this.scale; }
  setRange(nm) { this.range = nm; this.scale = Math.min(this.w, this.h) / 2 / nm; this.dirty = true; this.zoomed(); }
  xy(lat, lon) { return [(lon - this.chart.lon) * this.kx, (lat - this.chart.lat) * 60]; }
  setMap(id, lines) {
    if (!lines) this.maps.delete(id);
    else {
      const paths = new Path2D();
      for (const l of lines) for (let i = 0; i < l.length; i += 2) { const [x, y] = this.xy(l[i], l[i + 1]); paths[i ? 'lineTo' : 'moveTo'](x, -y); }
      this.maps.set(id, paths);
    }
    this.still = null; this.dirty = true;
  }
  update(targets, info, now) {
    const t = new Date(now).getTime(), seen = new Set();
    for (const a of targets) {
      seen.add(a.cs);
      let h = this.trail.get(a.cs);
      if (!h) this.trail.set(a.cs, h = []);
      const last = h[h.length - 1];
      if (last && t < last.t) h.length = 0;
      if (!last || t - last.t >= 5000 || !h.length) { h.push({ t, p: this.xy(a.lat, a.lon), alt: a.alt }); if (h.length > 7) h.shift(); }
      const old = h[Math.max(0, h.length - 3)];
      a.trend = a.alt - old.alt > 60 ? 1 : a.alt - old.alt < -60 ? -1 : 0;
    }
    for (const cs of this.trail.keys()) if (!seen.has(cs)) this.trail.delete(cs);
    this.targets = targets; this.info = info; this.dirty = true;
  }
  base() {
    const key = [this.x, this.y, this.scale, this.w, this.h, this.dpr, JSON.stringify(this.show), [...this.maps.keys()].join(), (this.info?.use || []).join()].join();
    if (this.still?.key === key) return this.still;
    const cv = this.still?.canvas || document.createElement('canvas');
    cv.width = this.canvas.width; cv.height = this.canvas.height;
    const g = cv.getContext('2d'), c = this.c, k = this.scale;
    g.setTransform(this.dpr, 0, 0, this.dpr, 0, 0);
    g.fillStyle = c.scope; g.fillRect(0, 0, this.w, this.h);
    const [ox, oy] = this.px(0, 0);
    g.save(); g.translate(ox, oy); g.scale(k, k);
    g.strokeStyle = c.scope_map; g.lineWidth = 1 / k;
    for (const p of this.maps.values()) g.stroke(p);
    g.restore();
    if (this.show.rings) {
      const step = this.miles() > 45 ? 20 : this.miles() > 18 ? 10 : this.miles() > 9 ? 5 : 2;
      g.strokeStyle = c.scope_ring; g.fillStyle = c.scope_ring; g.lineWidth = 1; g.font = `400 10px ${c.font_mono}`; g.textAlign = 'center'; g.textBaseline = 'middle';
      for (let r = step; r <= 100; r += step) {
        if (r * k > Math.hypot(this.w, this.h)) break;
        g.beginPath(); g.arc(ox, oy, r * k, 0, 7); g.stroke();
        g.fillText(r, ox + r * k * Math.sin(0.35), oy - r * k * Math.cos(0.35) - 7);
      }
    }
    if (this.show.finals) for (const a of this.chart.approaches) {
      if (!a.straight || this.info?.use && !this.info.use.includes(a.runway)) continue;
      const [x, y] = this.xy(a.lat, a.lon), dx = -Math.sin(a.course_true * RAD), dy = -Math.cos(a.course_true * RAD);
      g.strokeStyle = c.scope_final; g.lineWidth = 1; g.beginPath();
      const far = Math.max(12, a.gate_nm + 2);
      g.moveTo(...this.px(x, y)); g.lineTo(...this.px(x + dx * far, y + dy * far)); g.stroke();
      for (let d = 1; d <= far; d++) {
        const t = (d % 5 ? 0.12 : 0.3) * Math.min(1.4, 12 / k + 0.4), mx = x + dx * d, my = y + dy * d;
        g.beginPath(); g.moveTo(...this.px(mx - dy * t, my + dx * t)); g.lineTo(...this.px(mx + dy * t, my - dx * t)); g.stroke();
      }
    }
    // The airport's runways.
    g.strokeStyle = c.ink; g.lineWidth = 2;
    for (const r of this.f.runways) { g.beginPath(); g.moveTo(...this.px(...this.xy(r.ends[0].lat, r.ends[0].lon))); g.lineTo(...this.px(...this.xy(r.ends[1].lat, r.ends[1].lon))); g.stroke(); }
    const lb = new Labels();
    if (this.show.fixes) {
      g.font = `400 10px ${c.font_mono}`; g.textAlign = 'left'; g.textBaseline = 'middle';
      const gates = new Set(this.chart.approaches.filter(a => a.straight).map(a => a.gate));
      for (const f of [...this.chart.fixes].sort((a, b) => gates.has(b.name) - gates.has(a.name))) {
        const [x, y] = this.px(...this.xy(f.lat, f.lon));
        if (x < 0 || y < 0 || x > this.w || y > this.h) continue;
        const w = f.name.length * 6.2 + 8;
        if (lb.taken.some(([p, q, r, s]) => x < p + r && x + w > p && y - 7 < q + s && y + 7 > q)) continue;
        lb.block(x - 4, y - 7, w + 6, 14);
        g.strokeStyle = g.fillStyle = gates.has(f.name) ? c.scope_final : c.scope_fix; g.lineWidth = 1;
        g.beginPath(); g.moveTo(x, y - 4); g.lineTo(x + 4, y + 3); g.lineTo(x - 4, y + 3); g.closePath(); g.stroke(); g.fillText(f.name, x + 7, y);
      }
    }
    return this.still = { key, canvas: cv };
  }
  draw(g) {
    const c = this.c, info = this.info || {}, still = this.base(), k = this.scale, small = this.o.small;
    g.setTransform(1, 0, 0, 1, 0, 0); g.drawImage(still.canvas, 0, 0); g.setTransform(this.dpr, 0, 0, this.dpr, 0, 0);
    const lb = new Labels();
    this.hits = [];
    const list = [];
    for (const a of this.targets) {
      const s = this.px(...this.xy(a.lat, a.lon));
      if (s[0] < -30 || s[1] < -30 || s[0] > this.w + 30 || s[1] > this.h + 30) continue;
      list.push({ a, s });
      lb.block(s[0] - 5, s[1] - 5, 10, 10);
      this.hits.push([s[0], s[1], a.cs]);
    }
    const mag = this.f.magnetic_variation_west || 0;
    for (const { a, s } of list) {
      const own = a.mine || a.ours || small && a.tower;
      const color = a.alert ? c.bad : own ? c.scope_own : a.vfr ? c.scope_vfr : c.scope_other;
      if (this.show.trails) {
        const h = this.trail.get(a.cs) || [];
        h.forEach((q, i) => { g.globalAlpha = 0.2 + 0.5 * i / h.length; g.fillStyle = c.scope_trail; const [x, y] = this.px(...q.p); g.beginPath(); g.arc(x, y, 1.8, 0, 7); g.fill(); });
        g.globalAlpha = 1;
      }
      if (this.show.lines && a.kt > 40) {
        const d = a.kt / 60 * this.show.lines, t = (a.hdg - mag) * RAD, [x, y] = this.xy(a.lat, a.lon);
        g.strokeStyle = color; g.globalAlpha = 0.65; g.lineWidth = 1; g.beginPath(); g.moveTo(...s); g.lineTo(...this.px(x + d * Math.sin(t), y + d * Math.cos(t))); g.stroke(); g.globalAlpha = 1;
      }
      g.fillStyle = color; g.strokeStyle = color;
      if (own) { g.fillRect(s[0] - 3.5, s[1] - 3.5, 7, 7); } else { g.lineWidth = 1.4; g.strokeRect(s[0] - 3, s[1] - 3, 6, 6); }
      if (a.cs === info.selected) { g.strokeStyle = c.pick; g.lineWidth = 2; g.beginPath(); g.arc(s[0], s[1], 11, 0, 7); g.stroke(); }
      if (a.alert) { g.strokeStyle = c.bad; g.lineWidth = 1.5; g.beginPath(); g.arc(s[0], s[1], 3 * k / 2, 0, 7); g.stroke(); }
    }
    g.textBaseline = 'top'; g.textAlign = 'left';
    const lh = small ? 12 : 14;
    for (const { a, s } of list.sort((p, q) => (q.a.mine || q.a.ours ? 1 : 0) - (p.a.mine || p.a.ours ? 1 : 0))) {
      const own = a.mine || a.ours || small && a.tower, color = a.alert ? c.bad : own ? c.scope_own : a.vfr ? c.scope_vfr : c.scope_other;
      const alt = String(Math.round(a.alt / 100)).padStart(3, '0'), arrow = ['↓', ' ', '↑'][a.trend + 1];
      const lines = [];
      if (a.vfr) { if (small && this.miles() > 14) continue; lines.push(alt + ' ' + Math.round(a.kt / 10)); }
      else {
        lines.push(a.cs + (a.offered ? ' H/O' : a.alert ? ' CA' : ''));
        const to = !small && a.mine && a.assigned_ft && Math.abs(a.assigned_ft - a.alt) > 150 ? String(a.assigned_ft / 100).padStart(3, '0') : '';
        lines.push((alt + arrow + to + ' ' + a.kt).replace(/ +/g, ' '));
        if (own && !small) lines.push([a.type, a.departure ? a.exit : a.cleared ? 'APP ' + (a.rwy || '') : a.assigned_heading ? 'H' + String(a.assigned_heading).padStart(3, '0') : a.direct || (a.to || '').replace(/^K/, '')].filter(Boolean).join(' '));
        else if (small) lines[1] += ' ' + a.type;
      }
      const font = b => `${b ? 700 : 400} ${small ? 10.5 : 12.5}px ${c.font_mono}`;
      g.font = font(true);
      const w = Math.max(...lines.map(l => g.measureText(l).width)), hh = lines.length * lh;
      const [x, y, i] = lb.place(s[0], s[1], w, hh, small ? 9 : 16, a.spot ?? this.spots?.get(a.cs) ?? 0);
      (this.spots ||= new Map()).set(a.cs, i);
      g.strokeStyle = color; g.globalAlpha = 0.6; g.lineWidth = 1; g.beginPath(); g.moveTo(...s); g.lineTo(Math.max(x - 2, Math.min(x + w + 2, s[0])), Math.max(y, Math.min(y + hh, s[1]))); g.stroke(); g.globalAlpha = 1;
      if (a.cs === info.selected || a.offered) { g.fillStyle = c.scope; g.fillRect(x - 4, y - 3, w + 8, hh + 4); g.strokeStyle = a.offered ? c.warn : c.pick; g.lineWidth = 1.5; g.strokeRect(x - 4, y - 3, w + 8, hh + 4); }
      else { g.globalAlpha = 0.72; g.fillStyle = c.scope; g.fillRect(x - 2, y - 2, w + 4, hh + 2); g.globalAlpha = 1; }
      g.fillStyle = a.offered ? c.warn : color;
      lines.forEach((l, j) => { g.font = font(!j); g.fillText(l, x, y + j * lh); });
      this.hits.push([x + w / 2, y + hh / 2, a.cs, w / 2 + 3, hh / 2 + 2]);
    }
    const v = this.vector;
    if (v) {
      const a = this.targets.find(t => t.cs === v.cs);
      if (a) {
        const s = this.px(...this.xy(a.lat, a.lon)), t = (v.hdg - mag) * RAD, r = v.len || 90;
        g.strokeStyle = c.pick; g.lineWidth = 1.5; g.setLineDash([6, 4]); g.beginPath(); g.moveTo(...s); g.lineTo(s[0] + r * Math.sin(t), s[1] - r * Math.cos(t)); g.stroke(); g.setLineDash([]);
        const label = String(v.hdg).padStart(3, '0') + '°', x = s[0] + (r + 16) * Math.sin(t), y = s[1] - (r + 16) * Math.cos(t);
        g.font = `700 13px ${c.font_mono}`; g.textAlign = 'center'; g.textBaseline = 'middle'; g.fillStyle = c.scope; g.fillRect(x - 20, y - 9, 40, 18); g.fillStyle = c.pick; g.fillText(label, x, y);
      }
    }
  }
  hit(px, py) {
    let best = null, d = 14;
    for (const [x, y, cs, w, hh] of this.hits || []) {
      const e = w ? (Math.abs(px - x) <= w && Math.abs(py - y) <= hh ? 1 : 99) : Math.hypot(px - x, py - y) / 1.3;
      if (e < d) { d = e; best = cs; }
    }
    return best;
  }
  click(px, py) { this.o.select?.(this.hit(px, py)); }
  // Pulling at an aircraft that is on the frequency draws a heading for it.
  grab(px, py) { const cs = this.o.vector && this.hit(px, py); return cs && this.targets.find(a => a.cs === cs)?.ours ? cs : null; }
  pulled(cs, px, py, done) {
    const a = this.targets.find(t => t.cs === cs);
    if (!a) return;
    const s = this.px(...this.xy(a.lat, a.lon));
    let hdg = Math.round((Math.atan2(px - s[0], s[1] - py) / RAD + (this.f.magnetic_variation_west || 0)) / 5) * 5;
    hdg = ((hdg % 360) + 360) % 360 || 360;
    this.vector = { cs, hdg, len: Math.hypot(px - s[0], py - s[1]) };
    this.dirty = true;
    if (done) this.o.vector(cs, hdg);
  }
}
