// The lines painted on the ground. The server says where each one is and what
// it is for (atc/facility/marks.go); this says how one of that kind looks.
// Widths, dashes and distances are in feet.

const YELLOW = '#e8b02c';
export const LINES = {
  centerline: { name: 'Taxiway centerline', color: YELLOW, width: 1, rank: 1 },
  turn: { name: 'Turn onto another taxiway', color: YELLOW, width: 1, rank: 1 },
  lead: { name: 'Lead-on and lead-off line of a runway', color: YELLOW, width: 1, rank: 1 },
  enhanced: { name: 'Enhanced centerline before a runway hold', color: YELLOW, width: .6, dash: [9, 3], rank: 3 },
  taxilane: { name: 'Taxilane on an apron', color: YELLOW, width: 1, rank: 2, alpha: .8 },
  stand_lead: { name: 'Lead-in line of a stand', color: YELLOW, width: .8, rank: 2, alpha: .65 },
  edge: { name: 'Taxiway edge, not to be crossed', color: YELLOW, width: .5, offsets: [-.5, .5], rank: 2, alpha: .7 },
  edge_dashed: { name: 'Taxiway edge by an apron, may be crossed', color: YELLOW, width: .5, offsets: [-.5, .5], dash: [15, 25], rank: 2, alpha: .8 },
  hold: { name: 'Runway holding position', color: YELLOW, width: 1, offsets: [-4.5, -1.5], dashed: [1.5, 4.5], dash: [3, 3], rank: 1 },
  intermediate: { name: 'Intermediate holding position', color: YELLOW, width: 1, dash: [3, 3], rank: 3 },
  closed: { name: 'Closed', color: '#ffd21f', width: 5, cross: 30, rank: 2 },
  unpainted: { name: 'No line painted: the way aircraft go', color: '#c9ced1', width: .6, dash: [4, 10], rank: 3, alpha: .5 },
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
 * Draws them on a canvas that is set up in feet. scale is pixels to a foot;
 * the lines get no thinner than they can be seen, and those that matter less
 * are left out from far away.
 */
export function strokeLines(g, all, scale, { least = 1, dim = 1, color } = {}) {
  g.save(); g.lineCap = 'butt'; g.lineJoin = 'round';
  for (const { style: s, key, solid, dashed } of all) {
    if (s.rank === 2 && scale < .045 || s.rank === 3 && scale < .12) continue;
    const thick = key === 'hold' ? Math.max(least * 1.5, 1) : s.rank === 1 ? least : least * .75;
    g.strokeStyle = color || s.color; g.globalAlpha = (s.alpha || 1) * dim; g.lineWidth = Math.max(s.width, thick / scale);
    // Four lines closer together than a pixel look like one.
    g.stroke(solid);
    if (s.dash) { const k = Math.max(1, 2.5 / scale / s.dash[0]); g.setLineDash(s.dash.map(v => v * k)); g.stroke(dashed); g.setLineDash([]); }
  }
  g.restore();
}
