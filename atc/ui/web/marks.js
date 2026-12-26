// What an instructor or a student draws over a chart, a map or the screen. It
// is a layer of its own: nothing under it changes, and it can be switched off.

const COLORS = { instructor: '#ff7ad1', student: '#4fc3ff' };
export const FEET = 6076.12;

/** Draws marks on a canvas. at(mark) has the points of one on the screen. */
export function drawMarks(g, marks, at, size = [0, 0]) {
  g.save();
  g.setLineDash([]); g.lineJoin = g.lineCap = 'round'; g.textBaseline = 'middle'; g.textAlign = 'left';
  g.font = '700 14px "B612", "Segoe UI", sans-serif';
  for (const m of marks) {
    const ps = at(m);
    if (!ps?.length || ps.some(p => !p || !isFinite(p[0]))) continue;
    const c = COLORS[m.by] || COLORS.instructor, [x, y] = ps[0];
    // Everything is drawn twice, first wider and dark, so that it can be seen on any ground.
    const twice = (path, w = 3) => { for (const [s, l] of [['rgba(0,0,0,.65)', w + 3], [c, w]]) { g.strokeStyle = s; g.lineWidth = l; g.beginPath(); path(); g.stroke(); } };
    const poly = () => ps.forEach((p, i) => g[i ? 'lineTo' : 'moveTo'](...p));
    let lx = x + 24, ly = y - 24;
    if (m.shape === 'segments') { twice(() => { for (let i = 0; i + 1 < ps.length; i += 2) { g.moveTo(...ps[i]); g.lineTo(...ps[i + 1]); } }, 5); [lx, ly] = middle(ps); lx += 12; ly -= 18; }
    else if (['line', 'stroke'].includes(m.shape) && ps.length > 1) { twice(poly, m.shape === 'line' ? 5 : 3); [lx, ly] = middle(ps); lx += 12; ly -= 18; }
    else if (m.shape === 'arrow' && ps.length > 1) { twice(poly); head(g, twice, ps.at(-2), ps.at(-1)); [lx, ly] = ps[0]; ly -= 14; }
    else if (m.shape === 'arrow') { twice(() => { g.moveTo(x + 62, y - 62); g.lineTo(x + 12, y - 12); }); head(g, twice, [x + 62, y - 62], [x + 10, y - 10]); lx = x + 66; ly = y - 66; }
    else if (m.shape === 'box') {
      const q = ps[1] || [x + 40, y + 30], r = ps[1] ? [Math.min(x, q[0]), Math.min(y, q[1]), Math.abs(q[0] - x), Math.abs(q[1] - y)] : [x - 26, y - 20, 52, 40];
      twice(() => g.rect(...r)); lx = r[0]; ly = r[1] - 14;
    } else if (m.shape === 'pin') { g.fillStyle = c; g.beginPath(); g.arc(x, y, 6, 0, 7); g.fill(); twice(() => g.arc(x, y, 6, 0, 7), 1); lx = x + 14; ly = y; }
    else if (m.shape !== 'text') { const q = ps[1], r = q ? Math.max(16, Math.hypot(q[0] - x, q[1] - y) / 2) : 26, cx = q ? (x + q[0]) / 2 : x, cy = q ? (y + q[1]) / 2 : y; twice(() => g.arc(cx, cy, r, 0, 7)); lx = cx + r * .8; ly = cy - r * .8 - 8; }
    if (m.label) {
      const w = g.measureText(m.label).width + 12;
      if (size[0]) { lx = Math.min(Math.max(2, lx), size[0] - w - 2); ly = Math.min(Math.max(12, ly), size[1] - 12); }
      g.fillStyle = 'rgba(12,14,16,.88)'; g.fillRect(lx, ly - 11, w, 22);
      g.fillStyle = c; g.fillText(m.label, lx + 6, ly + 1);
    }
  }
  g.restore();
}
/** The two short lines at the end of an arrow. */
function head(g, twice, from, to) {
  const a = Math.atan2(to[1] - from[1], to[0] - from[0]), leg = d => [to[0] - 14 * Math.cos(a + d), to[1] - 14 * Math.sin(a + d)];
  twice(() => { g.moveTo(...leg(.45)); g.lineTo(...to); g.lineTo(...leg(-.45)); });
}
const middle = ps => ps[Math.floor(ps.length / 2)];

/** Lets somebody draw on a canvas: a sheet over it takes the pointer. done
 *  gets the points of a stroke on the canvas. */
export function pen(host, done) {
  const c = document.createElement('canvas'), g = c.getContext('2d');
  c.className = 'pen';
  let ps = null;
  const fit = () => { const r = host.getBoundingClientRect(); c.width = r.width; c.height = r.height; }, at = e => { const r = c.getBoundingClientRect(); return [e.clientX - r.left, e.clientY - r.top]; };
  host.append(c); fit();
  const size = new ResizeObserver(fit); size.observe(host);
  c.addEventListener('pointerdown', e => { if (e.button) return; c.setPointerCapture(e.pointerId); ps = [at(e)]; });
  c.addEventListener('pointermove', e => { if (!ps) return; const p = at(e), q = ps.at(-1); if (Math.hypot(p[0] - q[0], p[1] - q[1]) < 3) return; ps.push(p); g.strokeStyle = COLORS.student; g.lineWidth = 3; g.lineCap = 'round'; g.beginPath(); g.moveTo(...q); g.lineTo(...p); g.stroke(); });
  const up = () => { if (!ps) return; const all = ps; ps = null; g.clearRect(0, 0, c.width, c.height); done(all.length > 1 ? thin(all) : all); };
  c.addEventListener('pointerup', up); c.addEventListener('pointercancel', () => { ps = null; g.clearRect(0, 0, c.width, c.height); });
  return () => { size.disconnect(); c.remove(); };
}
const thin = ps => ps.length < 600 ? ps : ps.filter((_, i) => i % Math.ceil(ps.length / 600) === 0);

// Where the parts of the screen are that a lesson points at.
const ELEMENTS = {
  strips: '.rack', strip: '.strip.on', plan: '.detail', map: '.display > canvas', scope: '.display > canvas', clock: '.clock', weather: '.win.weather, .ops, .detail .metar', atis: '.info, .detail [data-teach=atis]', ptt: '.ptt', captions: '.win.captions', phone: '.win.events',
  lesson: '.teacher', references: '.teacher .rule', runways: '.win.field', tower: '[data-key$=_TWR]', charts: '.chart-view, [data-key=charts]', handoff: '.win.events', sectors: '[data-key=dcbSECTORS]',
};
/** Frames around parts of the screen. */
export class Frames {
  constructor() { this.el = document.createElement('div'); this.el.className = 'teach-frames'; document.body.append(this.el); this.marks = []; this.beat = setInterval(() => this.draw(), 250); }
  set(marks) { this.marks = marks; this.draw(true); }
  find(m) {
    const strip = m.callsign && m.element === 'strip' && document.querySelector(`.strip[data-cs="${CSS.escape(m.callsign)}"]`);
    if (strip) return strip;
    return [...document.querySelectorAll(m.element.startsWith('plan-') ? `[data-teach="${m.element}"]` : ELEMENTS[m.element] || `[data-teach="${m.element}"]`)].find(e => e.offsetWidth || e.getClientRects().length);
  }
  draw(first) {
    const now = this.marks.map(m => { const e = this.find(m), r = e?.getBoundingClientRect(); if (first && e && m.element.startsWith('plan-')) e.scrollIntoView({ block: 'nearest' }); return r && r.width ? [m, r] : null; }).filter(Boolean), sig = JSON.stringify(now.map(([m, r]) => [m.id, r.x, r.y, r.width, r.height]));
    if (sig === this.sig) return;
    this.sig = sig;
    this.el.replaceChildren(...now.map(([m, r]) => { const d = document.createElement('div'); d.className = 'frame-' + m.by + (r.y < 40 ? ' low' : ''); d.style.cssText = `left:${r.x - 4}px;top:${r.y - 4}px;width:${r.width + 8}px;height:${r.height + 8}px`; if (m.label) { const b = document.createElement('b'); b.textContent = m.label; d.append(b); } return d; }));
  }
  close() { clearInterval(this.beat); this.el.remove(); }
}
