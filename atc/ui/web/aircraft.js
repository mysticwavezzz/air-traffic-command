// What aircraft look like from above, each type with its own wingspan, length,
// sweep, engines and tail. The sizes are the real ones; the outlines are drawn
// here from them.

import { TYPES } from './types.js';

// Helicopters are not in the database: rotor and length in feet.
const MORE = { H60: 'H1 53.7 64.8', UH60: 'H1 53.7 64.8', H47: 'H2 60 99', R22: 'H1 25.2 28.8', R44: 'H1 33 38', R66: 'H1 33 38', B06: 'H1 33.3 39', B06T: 'H1 37 42', B407: 'H1 35 41.7', B429: 'H1 36 42', EC30: 'H1 35 41', EC35: 'H1 33.5 40', EC45: 'H1 36 42.7', AS50: 'H1 35 42.5', AS65: 'H1 39 45', H64: 'H1 48 58', S76: 'H1 44 52.5', A139: 'H1 45 54.7' };
// For types that nobody knows, by wake category.
const BY = { A: 'J4 261.7 238.6', B: 'J2 200 209', C: 'J2 170 180', D: 'J2 156 180', E: 'J2 125 155', F: 'J2 117.4 129.5', G: 'J2 94 106', H: 'R2t 70 70', I: 'P1 36.1 27.2' };
const known = new Map();

/** The span and length of a type in feet, and its outline: a Path2D around
 *  its middle, nose up, one unit to the foot. */
export function shape(type, cwt) {
  const key = TYPES[type] || MORE[type] ? type : '?' + cwt;
  if (!known.has(key)) known.set(key, build(TYPES[type] || MORE[type] || BY[cwt] || BY.F));
  return known.get(key);
}

function build(text) {
  const [kind, span, length] = text.split(' '), S = +span / 2, L = +length, f = kind[0], n = +kind[1], high = kind[2] === 't', p = new Path2D(), detail = new Path2D();
  const at = v => v * L - L / 2; // a place along it, 0 the nose
  const wide = f === 'F' ? L * .055 : f === 'P' ? (n === 1 ? L * .062 : L * .05) : f === 'R' ? L * .042 : f === 'H' ? L * .075 : Math.min(L * .058, S * .1 + 1.2);
  // The fuselage: a rounded nose, straight sides, a tail that runs out.
  const body = (nose, tail, r = wide) => {
    p.moveTo(0, at(nose)); p.bezierCurveTo(r * .75, at(nose) + r * .25, r, at(nose) + r * 1.4, r, at(nose) + r * 2.6);
    p.lineTo(r, at(tail) - L * .24); p.quadraticCurveTo(r * .85, at(tail) - L * .08, r * .22, at(tail));
    p.lineTo(-r * .22, at(tail)); p.quadraticCurveTo(-r * .85, at(tail) - L * .08, -r, at(tail) - L * .24);
    p.lineTo(-r, at(nose) + r * 2.6); p.bezierCurveTo(-r, at(nose) + r * 1.4, -r * .75, at(nose) + r * .25, 0, at(nose)); p.closePath();
  };
  // A pair of wings: [part of the half span, front, back] from the root out.
  const wings = pts => { for (const s of [1, -1]) {
    const round = [...pts.map(([x, a]) => [s * x, a]), ...[...pts].reverse().map(([x, , b]) => [s * x, b])];
    (s > 0 ? round : round.reverse()).forEach((q, i) => p[i ? 'lineTo' : 'moveTo'](...q)); p.closePath(); // all go round the same way, so that nothing is cut out where they overlap
  } };
  const engine = (x, y, r, l) => { for (const s of [1, -1]) { p.moveTo(s * x + r, y + r * .5); p.lineTo(s * x + r * .75, y + l); p.lineTo(s * x - r * .75, y + l); p.lineTo(s * x - r, y + r * .5); p.quadraticCurveTo(s * x, y - r * .35, s * x + r, y + r * .5); p.closePath(); } };
  const swept = (root, chord, back, tip, kink = .36) => wings([[0, root, root + chord], [S * kink, root + (S * kink) * back, root + chord * .98], [S * .97, root + S * .97 * back, root + S * .97 * back + tip], [S, root + S * back + tip * .35, root + S * back + tip]]);
  const tail = (y, half, chord, back) => wings([[0, y, y + chord], [half * .97, y + half * back, y + half * back + chord * .42], [half, y + half * back + chord * .15, y + half * back + chord * .42]]);
  if (f === 'H') {
    body(.12, .98, wide);
    p.rect(-L * .09, at(.9), L * .18, L * .035);
    for (const a of [.6, .6 + Math.PI / 2]) for (const s of [1, -1]) detail.moveTo(0, at(.4)), detail.lineTo(Math.cos(a) * S * s, at(.4) + Math.sin(a) * S * s);
    detail.moveTo(S, at(.4)); detail.arc(0, at(.4), S, 0, 7);
  } else if (f === 'F') {
    body(0, .96); wings([[0, at(.3), at(.8)], [S * .3, at(.45), at(.8)], [S, at(.68), at(.78)]]); tail(at(.82), S * .62, L * .13, .6);
  } else if (f === 'P') {
    const c = 2 * S * (n === 1 && L < 35 ? .148 : n === 4 ? .115 : .125), y = n === 1 ? at(.27) : at(.36);
    body(n === 1 ? .015 : 0, 1);
    wings([[0, y, y + c], [S * .5, y + c * .02, y + c * .98], [S * .95, y + c * .16, y + c * .8], [S, y + c * .32, y + c * .72]]);
    tail(at(high ? .9 : .87), S * (n === 1 ? .34 : .33), L * .105, .12);
    if (n > 1) { const r = Math.max(1.3, S * .035); engine(S * (n === 4 ? .28 : .31), y - c * .75, r, c * 1.5); if (n === 4) engine(S * .56, y - c * .65, r, c * 1.4); }
    const props = n === 1 ? [[0, at(.02)]] : [S * (n === 4 ? .28 : .31), ...(n === 4 ? [S * .56] : [])].flatMap(x => [[x, y - c * .78], [-x, y - c * .78]]), r = n === 1 ? 3.3 : Math.max(3.6, S * .11);
    for (const [x, py] of props) { detail.moveTo(x - r, py); detail.lineTo(x + r, py); }
  } else if (f === 'R') {
    const c = L < 75 ? L * .17 : L * .15, y = at(L > 90 ? .47 : .42);
    body(0, 1); swept(y, c, L < 60 ? .22 : .42, c * .32, .3);
    engine(wide + Math.max(1.6, L * .021), at(L > 90 ? .74 : .68), Math.max(1.5, L * .019), L * .135);
    if (n === 3) p.rect(-wide * .5, at(.8), wide, L * .1);
    tail(at(.905), S * (L > 90 ? .36 : .4), L * .085, .42);
  } else {
    const c = L * .17, y = at(L > 170 ? .33 : .345), back = n >= 4 || L > 170 ? .62 : .5, r = Math.max(2.6, S * (n >= 4 ? .038 : .05)), l = S * .23;
    body(0, 1); swept(y, c, back, c * .24);
    const e = x => engine(S * x, y + S * x * back - l * .72, r, l);
    e(n >= 4 ? .36 : .33); if (n >= 4) e(.66);
    if (f === 'T') p.rect(-r * .8, at(.86), r * 1.6, L * .13);
    tail(at(.86), S * (n >= 4 ? .33 : .37), L * .095, .55);
  }
  return { span: +span, length: L, path: p, detail };
}
