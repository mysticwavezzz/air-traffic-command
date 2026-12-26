// The radar display. It has three looks: a terminal radar for approach, an en
// route one for a center, and a small repeater for the tower. They share where
// things are and differ in what is written about them.

import { View, Labels, colors } from './view.js';

const RAD = Math.PI / 180;
const FL = ft => ft == null ? 'XXX' : String(Math.max(0, Math.round(ft / 100))).padStart(3, '0'); // XXX: no altitude is reported

/** How a display is set until somebody changes it. */
export const SCOPE = {
  approach: { range: 42, rings: 10, history: 5, ptl: 0, leader: 1, dir: 1, size: 13, low: 0, high: 600, share: true, finals: true, fixes: false, rose: true, maps: {}, bright: { map: 6, blocks: 10, others: 8, rings: 3, history: 8 } },
  center: { range: 90, rings: 0, history: 5, ptl: 1, leader: 1, dir: 1, size: 13, low: 0, high: 600, share: false, finals: false, fixes: false, sectors: true, maps: {}, bright: { map: 6, blocks: 10, others: 7, rings: 3, history: 6 } },
  tower: { range: 12, rings: 5, history: 3, ptl: 1, leader: 1, dir: 1, size: 11, low: 0, high: 100, share: false, finals: true, fixes: false, maps: {}, bright: { map: 6, blocks: 10, others: 8, rings: 5, history: 5 } },
};

export class Scope extends View {
  /** look is approach, center or tower. p holds the settings, see SCOPE.
   *  options: select(cs), menu(cs, x, y), changed(). */
  constructor(field, chart, look, p, options = {}) {
    super('Radar display. Arrow keys move it, plus and minus change the range, 0 centers it again.');
    this.f = field; this.chart = chart; this.look = look; this.p = p; this.o = options;
    this.min = 0.8; this.max = 90;
    this.kx = 60 * Math.cos(chart.lat * RAD);
    this.maps = new Map(); // id -> lines
    this.trail = new Map();
    this.at = new Map();      // where each was drawn last, to move on from
    this.targets = [];
    this.tags = new Map();    // where somebody has put a data block
    this.spots = new Map();   // which side of the target it is on
    this.paths = new Map();   // routes shown on demand
    this.rulers = [];
    const k = look === 'center' ? 'eram' : 'stars';
    const c = colors(...['bg', 'ring', 'map', 'final', 'fix', 'own', 'other', 'vfr', 'trail', 'target', 'sector', 'point'].map(n => k + '-' + n), 'pick', 'warn', 'bad', 'good', 'route', 'font-mono');
    this.c = Object.fromEntries(Object.entries(c).map(([n, v]) => [n.replace(k + '_', ''), v]));
    this.still_ = matchMedia('(prefers-reduced-motion: reduce)').matches;
    this.canvas.addEventListener('contextmenu', e => {
      e.preventDefault();
      const cs = this.hit(...this.pointer(e));
      if (cs) { this.o.select?.(cs); this.o.menu?.(cs, e.clientX, e.clientY); }
    });
  }
  pointer(e) { const r = this.canvas.getBoundingClientRect(); return [e.clientX - r.left, e.clientY - r.top]; }
  home() {
    this.x = this.y = 0;
    const own = (this.chart.sectors || []).filter(s => this.o.here?.includes(s.position)).flatMap(s => s.outline.map(p => this.xy(...p)));
    if (own.length) { // a center looks at its own sector
      const [x0, x1, y0, y1] = [0, 1].flatMap(i => [Math.min(...own.map(p => p[i])), Math.max(...own.map(p => p[i]))]);
      this.x = (x0 + x1) / 2; this.y = (y0 + y1) / 2;
      if (!this.p.fitted) { this.p.fitted = true; this.p.range = Math.max(40, Math.min(200, Math.max(y1 - y0, (x1 - x0) * this.h / this.w) * .6)); }
    }
    this.scale = Math.min(this.w, this.h) / 2 / this.p.range;
  }
  zoomed() { this.p.range = this.miles(); this.o.changed?.(); }
  miles() { return Math.min(this.w, this.h) / 2 / this.scale; }
  setRange(nm) { this.scale = Math.min(this.w, this.h) / 2 / nm; this.dirty = true; this.zoomed(); }
  /** Where something of a lesson is on the screen. */
  teach(m) {
    if (m.callsign) { const a = this.at.get(m.callsign); return a ? [this.px(...this.place(a, performance.now()))] : null; }
    const at = (lat, lon) => this.px(...this.xy(lat, lon));
    return m.points?.length ? Array.from({ length: m.points.length / 2 }, (_, i) => at(m.points[2 * i + 1], m.points[2 * i])) : [at(m.lat, m.lon)];
  }
  /** The place under a point of the screen, as longitude and latitude. */
  ground(p) { const [x, y] = this.un(...p); return [this.chart.lon + x / this.kx, this.chart.lat + y / 60]; }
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
  /** Takes the next radar picture. Between two of them the symbols glide,
   *  while the history keeps the places that radar has measured. */
  update(targets, info, now, interval = 0) {
    const t = new Date(now).getTime(), seen = new Set(), frame = performance.now();
    for (const a of targets) {
      seen.add(a.cs);
      const p = this.xy(a.lat, a.lon), was = this.at.get(a.cs), from = was && this.place(was, frame);
      const far = !from || Math.hypot(from[0] - p[0], from[1] - p[1]) > 1.5;
      this.at.set(a.cs, { p, from: far ? p : from, t0: frame, dt: far ? 0 : interval });
      let h = this.trail.get(a.cs);
      if (!h) this.trail.set(a.cs, h = []);
      const last = h[h.length - 1];
      if (last && t < last.t) h.length = 0;
      if (!last || t - last.t >= 5000 || !h.length) { h.push({ t, p, alt: a.alt }); if (h.length > 11) h.shift(); }
      const old = h[Math.max(0, h.length - 3)];
      a.trend = a.alt - old.alt > 60 ? 1 : a.alt - old.alt < -60 ? -1 : 0;
    }
    for (const m of [this.trail, this.at, this.tags, this.spots, this.paths]) for (const cs of m.keys()) if (!seen.has(cs)) m.delete(cs);
    this.rulers = this.rulers.filter(r => r.every(e => typeof e !== 'string' || seen.has(e)));
    this.targets = targets; this.info = info; this.dirty = true;
    this.simNow = t;
    this.until = frame + interval;
  }
  place(m, now) {
    const t = m.dt ? Math.min(1, (now - m.t0) / m.dt) : 1;
    return [m.from[0] + (m.p[0] - m.from[0]) * t, m.from[1] + (m.p[1] - m.from[1]) * t];
  }
  /** Whether it is drawn. What is worked here, offered here or too close to
   *  another is, whatever the filter says. */
  shown(a) { return a.alert || a.offered || a.toMe || a.cs === this.info?.selected || this.info?.own(a) || a.alt == null || a.alt >= this.p.low * 100 && a.alt <= this.p.high * 100; }

  base() {
    const p = this.p, info = this.info || {};
    const key = [this.x, this.y, this.scale, this.w, this.h, this.dpr, p.rings, p.finals, p.fixes, p.rose, p.sectors, p.size, JSON.stringify(p.bright), [...this.maps.keys()].join(), (info.use || []).join(), (info.here || []).join(), JSON.stringify(info.storms || [])].join();
    if (this.still?.key === key) return this.still;
    const cv = this.still?.canvas || document.createElement('canvas');
    cv.width = this.canvas.width; cv.height = this.canvas.height;
    const g = cv.getContext('2d'), c = this.c, k = this.scale, b = p.bright;
    g.setTransform(this.dpr, 0, 0, this.dpr, 0, 0);
    g.fillStyle = c.bg; g.fillRect(0, 0, this.w, this.h);
    const [ox, oy] = this.px(0, 0);
    // Precipitation lies under everything else.
    for (const w of info.storms || []) {
      const [x, y] = this.px(...this.xy(w.lat, w.lon)), r = w.radius_nm * k;
      g.fillStyle = 'rgba(70,95,110,.38)'; g.beginPath(); g.arc(x, y, r, 0, 7); g.fill();
      g.fillStyle = 'rgba(150,120,60,.45)'; g.beginPath(); g.arc(x, y, r * .5, 0, 7); g.fill();
    }
    g.save(); g.translate(ox, oy); g.scale(k, k);
    g.globalAlpha = b.map / 10; g.strokeStyle = c.map; g.lineWidth = 1 / k;
    for (const l of this.maps.values()) g.stroke(l);
    g.restore();
    const font = (bold, less = 0) => `${bold ? 700 : 400} ${Math.max(10, p.size - less)}px ${c.font_mono}`;
    if (p.sectors) for (const s of this.chart.sectors || []) {
      const own = info.here?.includes(s.position);
      g.globalAlpha = Math.min(1, b.map / 10 + (own ? .3 : 0));
      g.strokeStyle = own ? c.sector : c.map; g.lineWidth = own ? 2 : 1.2; g.setLineDash(own ? [] : [9, 5]);
      g.beginPath(); let cx = 0, cy = 0;
      s.outline.forEach(([lat, lon], i) => { const q = this.px(...this.xy(lat, lon)); g[i ? 'lineTo' : 'moveTo'](...q); cx += q[0]; cy += q[1]; });
      g.closePath(); g.stroke(); g.setLineDash([]);
      g.font = font(true, own ? -6 : -3); g.textAlign = 'center'; g.textBaseline = 'middle'; g.fillStyle = own ? c.sector : c.map;
      g.globalAlpha = own ? .5 : .6 * b.map / 7;
      g.fillText(s.id, cx / s.outline.length, cy / s.outline.length);
    }
    if (p.rings) {
      g.globalAlpha = b.rings / 10; g.strokeStyle = c.ring; g.lineWidth = 1;
      for (let r = p.rings; r * k < Math.hypot(this.w, this.h) + Math.hypot(ox - this.w / 2, oy - this.h / 2) && r <= 250; r += p.rings) { g.beginPath(); g.arc(ox, oy, r * k, 0, 7); g.stroke(); }
    }
    if (p.rose) this.rose(g, font(false, 2), b.rings / 10 + .15);
    g.globalAlpha = Math.min(1, b.map / 10 + .1);
    if (p.finals) for (const a of this.chart.approaches) {
      if (!a.straight || info.use && !info.use.includes(a.runway)) continue;
      const [x, y] = this.xy(a.lat, a.lon), dx = -Math.sin(a.course_true * RAD), dy = -Math.cos(a.course_true * RAD), far = Math.max(12, a.gate_nm + 2);
      // Dashes of a mile, so that distance can be read off the final.
      g.strokeStyle = c.final; g.lineWidth = 1;
      for (let d = 0; d < far; d += 2) { g.beginPath(); g.moveTo(...this.px(x + dx * d, y + dy * d)); g.lineTo(...this.px(x + dx * (d + 1), y + dy * (d + 1))); g.stroke(); }
      const gx = x + dx * a.gate_nm, gy = y + dy * a.gate_nm, [sx, sy] = this.px(gx, gy);
      g.beginPath(); g.moveTo(sx, sy - 4); g.lineTo(sx + 4, sy + 3); g.lineTo(sx - 4, sy + 3); g.closePath(); g.stroke();
      if (a.gate) { g.font = font(false, 3); g.fillStyle = c.final; g.textAlign = 'left'; g.textBaseline = 'middle'; g.fillText(a.gate, sx + 7, sy); }
    }
    g.strokeStyle = c.final; g.lineWidth = 2;
    for (const r of this.f.runways) { g.beginPath(); g.moveTo(...this.px(...this.xy(r.ends[0].lat, r.ends[0].lon))); g.lineTo(...this.px(...this.xy(r.ends[1].lat, r.ends[1].lon))); g.stroke(); }
    if (p.fixes) {
      const lb = new Labels();
      g.font = font(false, 3); g.textAlign = 'left'; g.textBaseline = 'middle'; g.strokeStyle = g.fillStyle = c.fix; g.lineWidth = 1;
      for (const f of this.chart.fixes) {
        const [x, y] = this.px(...this.xy(f.lat, f.lon));
        if (x < 0 || y < 0 || x > this.w || y > this.h) continue;
        const w = f.name.length * 6.2 + 8;
        if (lb.taken.some(([q, r, s, t]) => x < q + s && x + w > q && y - 7 < r + t && y + 7 > r)) continue;
        lb.block(x - 4, y - 7, w + 6, 14);
        g.beginPath(); g.moveTo(x, y - 4); g.lineTo(x + 4, y + 3); g.lineTo(x - 4, y + 3); g.closePath(); g.stroke(); g.fillText(f.name, x + 7, y);
      }
    }
    g.globalAlpha = 1;
    return this.still = { key, canvas: cv };
  }

  /** The compass along the edges, as bearings from the middle of the display. */
  rose(g, font, alpha) {
    const c = this.c, mag = this.f.magnetic_variation_west || 0, w = this.w / 2, h = this.h / 2;
    g.globalAlpha = Math.min(1, alpha); g.strokeStyle = g.fillStyle = c.ring; g.lineWidth = 1; g.font = font; g.textAlign = 'center'; g.textBaseline = 'middle';
    for (let d = 5; d <= 360; d += 5) {
      const t = (d - mag) * RAD, sx = Math.sin(t), sy = -Math.cos(t), k = Math.min(w / Math.abs(sx || 1e-9), h / Math.abs(sy || 1e-9)), long = d % 10 ? 4 : 8;
      g.beginPath(); g.moveTo(w + sx * k, h + sy * k); g.lineTo(w + sx * (k - long), h + sy * (k - long)); g.stroke();
      if (d % 10 === 0) g.fillText(String(d).padStart(3, '0'), w + sx * k - Math.max(-1, Math.min(1, sx * k / w)) * 22, h + sy * k - Math.max(-1, Math.min(1, sy * k / h)) * 16);
    }
    g.globalAlpha = 1;
  }

  /** What a data block says, line by line. The first is the callsign. */
  block(a, own, flip) {
    const lines = this.block_(a, own, flip), n = a.notes || [];
    // What is wrong with the track, in the place of its own that a controller looks at.
    const doubt = a.state === 'coasting' ? 'CST' : n.includes('ident') ? 'ID' : n.includes('duplicate_code') ? 'DUPE ' + a.code : n.includes('wrong_code') ? 'WC ' + a.code : '';
    if (doubt) lines.push(doubt);
    return lines;
  }
  block_(a, own, flip) {
    if (a.state === 'primary') return ['PRI'];
    if (a.cs[0] === '#' && !a.vfr) return [a.code || '----', FL(a.alt)];
    const trend = ['↓', '', '↑'][(a.trend ?? 0) + 1], to = (a.departure ? a.exit || a.to : a.to || '').replace(/^K(?=...$)/, '');
    if (this.look === 'center') {
      if (!own) return a.vfr && !a.tower ? [FL(a.alt)] : [a.cs, FL(a.alt) + trend];
      const at = a.assigned_ft || 0, level = !at || a.alt != null && Math.abs(at - a.alt) < 250 ? FL(at || a.alt) + 'C' : FL(at) + (at > a.alt ? '↑' : '↓') + FL(a.alt);
      return [a.cs, level, (a.offered || a.toMe ? 'H-IN' : a.handing ? 'H-' + a.handing : a.type) + ' ' + a.kt, to || '---'];
    }
    if (a.vfr && !a.tower) return [FL(a.alt)];
    if (!own) return this.look === 'tower' ? [a.cs, FL(a.alt) + trend + ' ' + Math.round(a.kt / 10)] : [a.cs, FL(a.alt) + trend];
    if (this.look === 'tower') return [a.cs, FL(a.alt) + ' ' + Math.round(a.kt / 10) + ' ' + a.type];
    // Two readings take turns: how high and fast, and what it is and where to.
    const speed = String(Math.round(a.kt / 10)).padStart(2, '0');
    const one = FL(a.alt) + trend + ' ' + speed + (a.cwt || ''), other = (a.cleared ? 'I' + (a.rwy || '') : a.departure ? a.exit || to : a.rwy || to || '').slice(0, 5).padEnd(3) + ' ' + a.type;
    const lines = [a.cs, this.p.share ? (flip ? other : one) : one];
    if (!this.p.share) lines.push(other);
    if (a.cs === this.info?.selected && a.assigned_ft && Math.abs(a.assigned_ft - a.alt) > 150) lines.push('A' + FL(a.assigned_ft));
    if (a.handing) lines[0] += ' ' + a.handing;
    return lines;
  }

  draw(g) {
    const c = this.c, p = this.p, info = this.info || { own: () => false }, still = this.base(), k = this.scale, now = performance.now(), b = p.bright, size = p.size;
    const flash = this.still_ || Math.floor(now / 500) % 2 === 0, flip = Math.floor((this.simNow || 0) / 4000) % 2 === 1;
    let blinks = false;
    g.setTransform(1, 0, 0, 1, 0, 0); g.drawImage(still.canvas, 0, 0); g.setTransform(this.dpr, 0, 0, this.dpr, 0, 0);
    const mag = this.f.magnetic_variation_west || 0, lb = new Labels(), list = [];
    this.hits = [];
    for (const a of this.targets) {
      const xy = this.place(this.at.get(a.cs), now), s = this.px(...xy);
      if (s[0] < -60 || s[1] < -60 || s[0] > this.w + 60 || s[1] > this.h + 60 || !this.shown(a)) continue;
      const own = info.own(a), tone = a.alert ? c.bad : a.notes?.includes('ident') ? c.point : own || a.offered || a.toMe ? c.own : a.vfr ? c.vfr : c.other;
      list.push({ a, s, xy, own, tone, alpha: (own ? b.blocks : b.others) / 10 });
      lb.block(s[0] - 5, s[1] - 5, 10, 10);
      this.hits.push([s[0], s[1], a.cs]);
    }
    for (const [cs, path] of this.paths) {
      const o = list.find(o => o.a.cs === cs);
      if (!o || !path.length) continue;
      g.strokeStyle = g.fillStyle = c.route; g.globalAlpha = .85; g.lineWidth = 1.5; g.font = `400 ${size - 2}px ${c.font_mono}`; g.textAlign = 'left'; g.textBaseline = 'middle';
      g.beginPath(); g.moveTo(...o.s);
      const at = path.map(f => this.px(...this.xy(f.lat, f.lon)));
      at.forEach(q => g.lineTo(...q)); g.stroke();
      path.forEach((f, i) => { if (f.name) { g.beginPath(); g.arc(...at[i], 2.5, 0, 7); g.fill(); g.fillText(f.name, at[i][0] + 6, at[i][1] + 8); } });
      g.globalAlpha = 1;
    }
    for (const { a, s, xy, own, tone, alpha } of list) {
      const h = this.trail.get(a.cs) || [];
      g.fillStyle = g.strokeStyle = c.trail; g.lineWidth = 1;
      h.slice(-p.history - 1, -1).forEach((q, i, all) => {
        g.globalAlpha = b.history / 10 * (0.3 + 0.7 * (i + 1) / all.length);
        const [x, y] = this.px(...q.p);
        g.beginPath();
        if (this.look === 'center') { const t = (a.hdg - mag) * RAD; g.moveTo(x - 3.5 * Math.cos(t), y - 3.5 * Math.sin(t)); g.lineTo(x + 3.5 * Math.cos(t), y + 3.5 * Math.sin(t)); g.stroke(); } // a bar across the track
        else { g.arc(x, y, 1.4 + (i + 1) / all.length, 0, 7); g.fill(); }
      });
      g.globalAlpha = alpha; g.strokeStyle = g.fillStyle = tone;
      if (p.ptl && a.kt > 40 && (own || this.look === 'center')) {
        const d = a.kt / 60 * p.ptl, t = (a.hdg - mag) * RAD;
        g.lineWidth = 1; g.beginPath(); g.moveTo(...s); g.lineTo(...this.px(xy[0] + d * Math.sin(t), xy[1] + d * Math.cos(t))); g.stroke();
      }
      this.symbol(g, s, a, own);
      if (a.cs === info.selected) { g.globalAlpha = 1; g.strokeStyle = c.pick; g.lineWidth = 1.5; g.beginPath(); g.arc(s[0], s[1], 10, 0, 7); g.stroke(); }
      if (a.alert) { g.globalAlpha = 1; g.strokeStyle = c.bad; g.lineWidth = 1.5; g.beginPath(); g.arc(s[0], s[1], (this.look === 'center' ? 5 : 3) * k / 2, 0, 7); g.stroke(); }
      g.globalAlpha = 1;
    }
    // Data blocks: those that are worked here choose their place first.
    g.textBaseline = 'top'; g.textAlign = 'left';
    const lh = Math.round(size * 1.15), pull = 14 + 12 * p.leader;
    for (const { a, s, own, tone, alpha } of list.sort((q, r) => (r.own ? 1 : 0) - (q.own ? 1 : 0) || (q.a.cs < r.a.cs ? -1 : 1))) {
      const lines = this.block(a, own, flip), tag = this.tags.get(a.cs), bell = a.offered || a.toMe;
      if (a.alert) lines.unshift('CA');
      const font = i => `${own && lines[i] === a.cs ? 700 : 400} ${own ? size : size - 1}px ${c.font_mono}`;
      let w = 0;
      lines.forEach((l, i) => { g.font = font(i); w = Math.max(w, g.measureText(l).width); });
      const hh = lines.length * lh;
      const [x, y, spot] = lb.settle(s[0], s[1], w, hh, own ? pull : 14, this.spots.get(a.cs) ?? p.dir, tag);
      if (!tag) this.spots.set(a.cs, spot);
      g.globalAlpha = alpha; g.strokeStyle = g.fillStyle = tone;
      if (own || tag || bell) { g.lineWidth = 1; g.beginPath(); g.moveTo(...s); g.lineTo(Math.max(x - 2, Math.min(x + w + 2, s[0])), Math.max(y, Math.min(y + hh, s[1]))); g.globalAlpha *= .7; g.stroke(); g.globalAlpha = alpha; }
      if (a.cs === info.selected) { g.globalAlpha = .85; g.fillStyle = c.bg; g.fillRect(x - 3, y - 2, w + 6, hh + 2); g.globalAlpha = 1; g.strokeStyle = c.pick; g.strokeRect(x - 3.5, y - 2.5, w + 7, hh + 3); }
      lines.forEach((l, i) => {
        const hot = l === 'CA' || bell && l.startsWith(a.cs) || this.look === 'center' && l.startsWith('H-');
        if (hot) blinks = true;
        if (hot && !flash && l !== a.cs) return;
        g.globalAlpha = hot && !flash ? .45 : a.cs === info.selected ? 1 : alpha;
        g.fillStyle = l === 'CA' ? c.bad : bell && hot ? c.point : tone;
        if (this.look === 'center' && own && i === lines.length - 1) g.globalAlpha *= .62; // where it goes, less bright
        g.font = font(i); g.fillText(l, x, y + i * lh);
      });
      g.globalAlpha = 1;
      this.hits.push([x + w / 2, y + hh / 2, a.cs, w / 2 + 3, hh / 2 + 2, x, y]);
    }
    this.measure(g, now);
    this.moving = now < (this.until || 0) || blinks && !this.still_;
  }

  symbol(g, [x, y], a, own) {
    const c = this.c;
    if (this.look === 'center') { // a diamond for a track that is worked here, a slash for others
      g.lineWidth = 1.4; g.beginPath();
      if (own) { g.moveTo(x, y - 5); g.lineTo(x + 5, y); g.lineTo(x, y + 5); g.lineTo(x - 5, y); g.closePath(); }
      else if (a.vfr) { g.moveTo(x - 3, y - 4); g.lineTo(x, y + 3); g.lineTo(x + 3, y - 4); }
      else { g.moveTo(x - 3.5, y + 3.5); g.lineTo(x + 3.5, y - 3.5); }
      g.stroke();
      return;
    }
    // The radar return, and on it the letter of whoever has the track.
    if (a.state === 'primary') { g.lineWidth = 2; g.beginPath(); g.moveTo(x - 4, y); g.lineTo(x + 4, y); g.moveTo(x, y - 4); g.lineTo(x, y + 4); g.stroke(); return; }
    const letter = a.state === 'coasting' ? '×' : a.vfr ? 'V' : own ? 'R' : a.tower ? 'T' : a.departure || a.tracker ? 'C' : '*';
    const was = g.globalAlpha;
    g.globalAlpha = 1; g.fillStyle = c.target; g.beginPath(); g.arc(x, y, 5.5, 0, 7); g.fill(); g.globalAlpha = was;
    g.fillStyle = a.alert ? c.bad : own ? c.own : a.vfr ? c.vfr : c.other;
    g.font = `700 ${Math.max(10, this.p.size - 1)}px ${c.font_mono}`; g.textAlign = 'center'; g.textBaseline = 'middle'; g.fillText(letter, x, y + .5);
    g.textAlign = 'left'; g.textBaseline = 'top';
  }

  // --- The ruler: bearing, distance and time between two places ----------

  end(e, now) { if (typeof e !== 'string') return e; const m = this.at.get(e); return m ? this.place(m, now) : null; }
  measure(g, now) {
    const c = this.c, list = [...this.rulers];
    if (this.ruling?.from && this.mouse) list.push([this.ruling.from, this.un(...this.mouse)]);
    for (const [p, q] of list) {
      const a = this.end(p, now), b = this.end(q, now);
      if (!a || !b) continue;
      const nm = Math.hypot(b[0] - a[0], b[1] - a[1]), brg = (Math.atan2(b[0] - a[0], b[1] - a[1]) / RAD + (this.f.magnetic_variation_west || 0) + 360) % 360;
      const t = this.targets.find(t => t.cs === p) || this.targets.find(t => t.cs === q), s = this.px(...a), e = this.px(...b);
      g.strokeStyle = g.fillStyle = c.point; g.lineWidth = 1; g.beginPath(); g.moveTo(...s); g.lineTo(...e); g.stroke();
      g.font = `400 ${this.p.size}px ${c.font_mono}`; g.textBaseline = 'middle';
      g.fillText(`${String(Math.round(brg) || 360).padStart(3, '0')}/${nm.toFixed(1)}${t?.kt > 40 ? ' ' + Math.round(nm / t.kt * 60) + 'm' : ''}`, e[0] + 9, e[1]);
    }
  }
  /** Starts a measurement, or takes all of them away. */
  rule(on = !this.ruling) { this.ruling = on ? {} : null; this.canvas.classList.toggle('ruling', !!on); this.dirty = true; this.o.changed?.(); }
  hover(x, y) { if (this.ruling) { this.mouse = [x, y]; this.dirty = true; } }

  /** Shows a target, and moves there if it is not in sight. */
  locate(cs) {
    const m = this.at.get(cs);
    if (!m) return;
    const [x, y] = this.px(...m.p);
    if (x < 40 || y < 40 || x > this.w - 40 || y > this.h - 40) { [this.x, this.y] = m.p; this.touched = true; this.o.changed?.(); }
    this.dirty = true;
  }

  // --- The mouse ---------------------------------------------------------

  hit(px, py, label) {
    let best = null, d = 14;
    for (const [x, y, cs, w, hh] of this.hits || []) {
      if (label && !w) continue;
      const e = w ? (Math.abs(px - x) <= w && Math.abs(py - y) <= hh ? 1 : 99) : Math.hypot(px - x, py - y) / 1.3;
      if (e < d) { d = e; best = cs; }
    }
    return best;
  }
  down(e) {
    const at = this.pointer(e), cs = !e.button && !this.ruling && this.hit(...at, true);
    super.down(e);
    if (!cs || this.pointers.size > 1) return;
    const h = this.hits.find(h => h[2] === cs && h[3]);
    this.carry = { cs, dx: h[5] - at[0], dy: h[6] - at[1], from: at };
  }
  move(e) {
    const m = this.carry, at = this.pointer(e);
    if (!m || !this.pointers.has(e.pointerId)) return super.move(e);
    if (!m.far && Math.hypot(at[0] - m.from[0], at[1] - m.from[1]) < 5) return;
    m.far = true;
    const s = this.px(...this.place(this.at.get(m.cs) || { from: [0, 0], p: [0, 0] }, performance.now()));
    this.tags.set(m.cs, [at[0] + m.dx - s[0], at[1] + m.dy - s[1]]);
    this.dirty = true;
  }
  up(e) {
    const m = this.carry;
    this.carry = null;
    if (m?.far) { this.pointers.delete(e.pointerId); this.drag = null; return; }
    super.up(e);
  }
  click(px, py) {
    if (this.placing) { [this.x, this.y] = this.un(px, py); this.placing = false; this.touched = this.dirty = true; this.canvas.classList.remove('ruling'); this.o.changed?.(); return; }
    const cs = this.hit(px, py);
    if (this.ruling) {
      const end = cs || this.un(px, py);
      if (!this.ruling.from) this.ruling.from = end;
      else { this.rulers.push([this.ruling.from, end]); this.rule(false); }
      this.dirty = true;
      return;
    }
    this.o.select?.(cs, true);
  }
}
