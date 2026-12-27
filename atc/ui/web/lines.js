// The lines painted on the ground. The server says where each one is and what
// it is for (atc/facility/marks.go); this says how one of that kind looks.
// Widths, dashes and distances are in feet.

const YELLOW = '#e8b02c';
export const LINES = {
  centerline: { name: 'Taxiway centerline', color: YELLOW, width: 1, rank: 1 },
  turn: { name: 'Turn onto another taxiway', color: YELLOW, width: 1, rank: 1 },
  lead: { name: 'Lead-on and lead-off line of a runway', color: YELLOW, width: 1, rank: 1 },
  enhanced: { name: 'Enhanced centerline before a runway hold', color: YELLOW, width: .6, dash: [9, 3], rank: 3 },
  taxilane: { name: 'Taxilane on an apron', color: YELLOW, width: 1, rank: 2 },
  stand_lead: { name: 'Lead-in line of a stand', color: YELLOW, width: 1, rank: 2 },
  edge: { name: 'Taxiway edge, not to be crossed', color: YELLOW, width: .5, offsets: [-.5, .5], rank: 2 },
  edge_dashed: { name: 'Taxiway edge by an apron, may be crossed', color: YELLOW, width: .5, offsets: [-.5, .5], dash: [15, 25], rank: 2 },
  hold: { name: 'Runway holding position', color: YELLOW, width: 1, offsets: [-4.5, -1.5], dashed: [1.5, 4.5], dash: [3, 3], rank: 1 },
  intermediate: { name: 'Intermediate holding position', color: YELLOW, width: 1, dash: [3, 3], rank: 3 },
  closed: { name: 'Closed', color: '#ffd21f', width: 5, cross: 30, rank: 2 },
  unpainted: { name: 'No line painted: the way aircraft go', color: YELLOW, width: 1, rank: 2 },
};

/** The same line some feet to the right. */
const beside = (line, d) => !d ? line : line.map(([x, y], i) => {
  const a = line[Math.max(0, i - 1)], b = line[Math.min(line.length - 1, i + 1)], l = Math.hypot(b[0] - a[0], b[1] - a[1]) || 1;
  return [x + (b[1] - a[1]) / l * d, y - (b[0] - a[0]) / l * d];
});

/** Paths in feet (y down) for each purpose: { key, style, solid, dashed }. */
export function paths(marks) {
  const all = new Map();
  for (const m of marks) {
    const style = LINES[m.purpose] || LINES.unpainted;
    if (!all.has(m.purpose)) all.set(m.purpose, { key: m.purpose, style, solid: new Path2D(), dashed: new Path2D() });
    const o = all.get(m.purpose), put = (p, line) => line.forEach(([x, y], i) => p[i ? 'lineTo' : 'moveTo'](x, -y));
    if (style.cross) { const [x, y] = m.line[0], r = style.cross; put(o.solid, [[x - r, y - r], [x + r, y + r]]); put(o.solid, [[x - r, y + r], [x + r, y - r]]); continue; }
    for (const d of style.offsets || [0]) put(style.dash && !style.dashed ? o.dashed : o.solid, beside(m.line, d));
    for (const d of style.dashed || []) put(o.dashed, beside(m.line, d));
  }
  return [...all.values()].sort((a, b) => b.style.rank - a.style.rank);
}

/**
 * Draws them on a canvas that is set up in feet. scale is pixels to a foot.
 * Every way to taxi looks the same: one solid line, as bright and as bold as the
 * next one, whether its paint was seen on the photograph or not. With the zoom
 * they only get bolder, little by little; nothing comes, goes or changes color.
 */
export function strokeLines(g, all, scale, { least = 1.1, dim = 1, color } = {}) {
  g.save(); g.lineCap = 'round'; g.lineJoin = 'round';
  least *= 1 + 1.4 * Math.min(1, Math.max(0, Math.log2(scale / .03) / 4.5)); // from afar to close in
  if (!color) { // a dark rim, to be read on light concrete
    g.strokeStyle = '#0c0e0f'; g.globalAlpha = .45 * dim;
    for (const { style: s, key, solid } of all) if (key !== 'hold' && !s.cross && !s.offsets) { g.lineWidth = Math.max(s.width, least / scale) + 1.4 / scale; g.stroke(solid); }
  }
  g.globalAlpha = dim;
  for (const { style: s, key, solid, dashed } of all) {
    g.strokeStyle = color || s.color; g.lineWidth = Math.max(s.width, (key === 'hold' ? Math.max(least * 1.5, 1) : least) / scale);
    g.lineCap = key === 'hold' || s.cross ? 'butt' : 'round';
    // Four lines closer together than a pixel look like one.
    g.stroke(solid);
    if (s.dash) { g.lineCap = 'butt'; const k = Math.max(1, 2.5 / scale / s.dash[0]); g.setLineDash(s.dash.map(v => v * k)); g.stroke(dashed); g.setLineDash([]); }
  }
  g.restore();
}

/** How many pixels to a foot are close: from there on one looks at single
 *  taxiways and not at the airport. */
export const CLOSE = .11;

/** Whether a sign so large would lie on a runway, for the places where they are on
 *  the screen. A name on a runway is hard to read, and names the wrong thing. */
export function onRunways(field, px, k) {
  const at = id => field.nodes.find(n => n.id === id);
  const all = field.runways.map(r => { const a = at(r.ends[0].node), b = at(r.ends[1].node); return [...px(a.x, a.y), ...px(b.x, b.y), Math.max(7, r.width_ft * k + 2) / 2]; });
  return (x, y, w, h) => all.some(([ax, ay, bx, by, half]) => {
    const l = Math.hypot(bx - ax, by - ay) || 1, ux = (bx - ax) / l, uy = (by - ay) / l, s = (x - ax) * ux + (y - ay) * uy;
    const across = Math.abs((x - ax) * uy - (y - ay) * ux), wide = (w * Math.abs(uy) + h * Math.abs(ux)) / 2;
    return s > -w && s < l + w && across < half + wide;
  });
}

/**
 * Where the names of taxiways go when one is close: one on every taxiway that
 * is in sight, and another only far along the same one. px turns feet into
 * pixels, taken are places that are in use. [name, x, y, width]
 */
export function signs(g, edges, px, w, h, taken = [], runway = () => false) {
  const all = [], out = [], took = [...taken];
  for (const e of edges) {
    if (!e.name || e.kind === 'runway' || e.kind === 'ramp') continue;
    const ps = e.line.map(p => px(...p)), wide = g.measureText(e.name).width + 9;
    let best = null, seen = 0;
    for (let i = 1; i < ps.length; i++) {
      const [ax, ay] = ps[i - 1], [bx, by] = ps[i], l = Math.hypot(bx - ax, by - ay), n = Math.max(1, Math.ceil(l / 40));
      for (let j = 0; j < n; j++) {
        const x = ax + (bx - ax) * (j + .5) / n, y = ay + (by - ay) * (j + .5) / n;
        if (x < 30 || y < 50 || x > w - 30 || y > h - 20) continue;
        seen += l / n;
        const off = Math.hypot(x - w / 2, y - h / 2) + (runway(x, y, wide, 20) ? 1e5 : 0);
        if (!best || off < best[2]) best = [x, y, off];
      }
    }
    if (best && seen > 24) all.push([e.name, best[0], best[1], seen, best[2] >= 1e5]);
  }
  for (const [name, x, y, , on] of all.sort((a, b) => a[4] - b[4] || b[3] - a[3] || (a[0] < b[0] ? -1 : 1))) {
    const wide = g.measureText(name).width + 9;
    if (on && out.some(o => o[0] === name)) continue; // it has one that lies better
    if (out.some(o => o[0] === name && Math.hypot(o[1] - x, o[2] - y) < 420)) continue;
    if (took.some(([p, q, r, s]) => x - wide / 2 < p + r && x + wide / 2 > p && y - 10 < q + s && y + 10 > q)) continue;
    took.push([x - wide / 2, y - 10, wide, 20]); out.push([name, x, y, wide]);
  }
  return out;
}

/**
 * The names of the taxiways when one looks at the whole airport: where the FAA's
 * airport diagram prints them, each as often as there. Where the screen is too
 * small for all of them, a name that stands somewhere else as well gives way,
 * and one that does not is moved a little. Returns [name, x, y, width].
 */
export function charted(g, field, px, w, h, taken = []) {
  const all = (field.labels || []).map(l => [l.name, ...px(l.x, l.y), g.measureText(l.name).width + 5]).filter(([, x, y]) => x > 0 && y > 0 && x < w && y < h);
  const free = (x, y, wide) => !out.some(([, p, q, r]) => Math.abs(p - x) < (wide + r) / 2 && Math.abs(q - y) < 13) && !taken.some(([p, q, r, s]) => x - wide / 2 < p + r && x + wide / 2 > p && y - 6 < q + s && y + 6 > q);
  const out = [], has = new Set(), left = [];
  const often = new Map();
  for (const [n] of all) often.set(n, (often.get(n) || 0) + 1);
  // Those that the diagram has only once come first.
  for (const l of all.sort((a, b) => often.get(a[0]) - often.get(b[0]))) if (free(l[1], l[2], l[3])) { out.push(l); has.add(l[0]); } else left.push(l);
  for (const [n, x, y, wide] of left) {
    if (has.has(n)) continue;
    find: for (let r = 6; r <= 30; r += 6) for (let a = 0; a < 8; a++) {
      const u = x + r * Math.cos(a * Math.PI / 4), v = y + r * Math.sin(a * Math.PI / 4);
      if (free(u, v, wide)) { out.push([n, u, v, wide]); has.add(n); break find; }
    }
  }
  return out;
}

const spans = new WeakMap();
/** Whether one looks at the whole airport, or nearly so, as after a reset: then
 *  the names stand as on the diagram, however small the airport is. */
export function asCharted(field, w, h, scale) {
  if (!field.labels?.length) return false;
  if (!spans.has(field)) { const xs = field.nodes.map(n => n.x), ys = field.nodes.map(n => n.y); spans.set(field, [Math.max(...xs) - Math.min(...xs), Math.max(...ys) - Math.min(...ys)]); }
  const [x, y] = spans.get(field);
  return scale <= Math.max(CLOSE, 1.3 * Math.min(w / x, h / y));
}
