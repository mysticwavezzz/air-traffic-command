// The charts of the airport, as they were published, with a layer over them
// for what is pointed out or drawn.

import { api, attempt, h, note } from './core.js';
import { drawMarks, pen } from './marks.js';
import { prefs, keep } from './prefs.js';
import { View } from './view.js';

const KINDS = { diagram: 'Airport', airport: 'Airport', hotspot: 'Airport', departure: 'Departures', arrival: 'Arrivals', approach: 'Approaches', minimums: 'Minimums' };
let lists = new Map();
/** The list of an airport's charts, or null if it has none. */
export async function chartsOf(id) {
  if (!lists.has(id)) lists.set(id, api('charts', { id }).then(v => v.charts.length ? v : null, () => null));
  return lists.get(id);
}

class Sheet extends View {
  constructor() { super('Chart. Drag it or use the arrow keys, plus and minus zoom, 0 shows all of it.'); this.marks = []; this.min = .05; this.max = 6; }
  show(img, c) { this.img = img; this.c = c; this.touched = false; if (this.w) this.home(); this.dirty = true; }
  home() { if (!this.c) return; this.x = this.c.width / 2; this.y = -this.c.height / 2; const over = Math.abs(Math.sin(this.rot)) > .5; this.scale = Math.min((this.w - 16) / (over ? this.c.height : this.c.width), (this.h - 16) / (over ? this.c.width : this.c.height)); }
  /** Points of the sheet, as shares of it, on the screen. */
  on(x, y) { return this.px(x * this.c.width, -y * this.c.height); }
  off(p) { const [x, y] = this.un(...p); return [x / this.c.width, -y / this.c.height]; }
  /** Makes sure that a part of the chart can be seen and read. */
  look(ms) {
    if (!this.w || !ms.length) return;
    const all = ms.flatMap(m => m.points?.length ? pairs(m.points) : [[m.x, m.y], [m.x + (m.w || 0), m.y + (m.h || 0)]]), xs = all.map(p => p[0]), ys = all.map(p => p[1]);
    // Close enough to read, and with all of them and what is around in view.
    this.scale = Math.min(1.7 * this.w / this.c.width, .7 * this.w / Math.max(1, (Math.max(...xs) - Math.min(...xs)) * this.c.width), .7 * this.h / Math.max(1, (Math.max(...ys) - Math.min(...ys)) * this.c.height));
    this.scale = Math.max(this.scale, Math.min(this.w / this.c.width, this.h / this.c.height) * .97); this.rot = 0;
    this.x = (Math.min(...xs) + Math.max(...xs)) / 2 * this.c.width; this.y = -(Math.min(...ys) + Math.max(...ys)) / 2 * this.c.height;
    // Not farther than the edge of the sheet.
    const hw = this.w / 2 / this.scale, hh = this.h / 2 / this.scale, W = this.c.width, H = this.c.height;
    this.x = W > 2 * hw ? Math.min(W - hw, Math.max(hw, this.x)) : W / 2; this.y = H > 2 * hh ? -Math.min(H - hh, Math.max(hh, -this.y)) : -H / 2;
    this.touched = this.dirty = true;
  }
  draw(g) {
    g.fillStyle = this.night ? '#101214' : '#8b9196'; g.fillRect(0, 0, this.w, this.h);
    if (!this.img) return;
    g.save(); g.translate(...this.on(0, 0)); g.rotate(this.rot);
    g.filter = this.night ? 'invert(1) hue-rotate(180deg) brightness(.92)' : 'none';
    g.drawImage(this.img, 0, 0, this.c.width * this.scale, this.c.height * this.scale);
    g.restore();
    drawMarks(g, this.marks.filter(m => m.chart === this.c.id), m => m.points?.length ? pairs(m.points).map(p => this.on(...p)) : [this.on(m.x, m.y), ...(m.w || m.h ? [this.on(m.x + m.w, m.y + m.h)] : [])], [this.w, this.h]);
  }
}
export const pairs = a => Array.from({ length: a.length / 2 }, (_, i) => [a[2 * i], a[2 * i + 1]]);

export class Charts {
  /** o: host, the element that it stands in; closed(); drawn(mark), if one may draw. */
  constructor(list, o = {}) {
    this.list = list; this.o = o; this.p = prefs('charts', { docked: null, night: false }); this.images = new Map();
    this.sheet = new Sheet(); this.sheet.night = this.p.night;
    const groups = Object.groupBy(list.charts, c => KINDS[c.kind] || 'Others'), button = (key, text, title, f) => h('button', { type: 'button', 'data-key': 'chart-' + key, title, 'aria-label': title, onclick: f }, text);
    this.pick = h('select', { 'aria-label': 'Chart', 'data-key': 'chart-pick', onchange: () => { this.open(this.pick.value); this.o.picked?.(this.pick.value); } }, Object.entries(groups).map(([k, cs]) => h('optgroup', { label: k }, cs.map(c => h('option', { value: c.id }, c.title)))));
    this.penKey = o.drawn ? button('draw', 'Draw', 'Draw on the chart', () => this.draw(!this.stop)) : null;
    this.dockKey = o.room ? null : button('dock', '◧', 'Beside the display, or over it', () => { this.p.docked = !this.docked; keep('charts'); this.place(); });
    this.sheetBox = h('div.sheet', this.sheet.canvas);
    this.el = h('section.chart-view', { 'aria-label': 'Charts', hidden: true }, h('header', this.pick, this.penKey, button('in', '+', 'Zoom in', () => this.sheet.zoom(1.3)), button('out', '−', 'Zoom out', () => this.sheet.zoom(1 / 1.3)), button('fit', 'Fit', 'Show the whole chart', () => this.sheet.reset()),
      button('turn', '↻', 'Turn the chart by 90 degrees', () => { this.sheet.rot = (this.sheet.rot + Math.PI / 2) % (2 * Math.PI); this.sheet.reset(); }), button('night', '◐', 'Dark or as printed', () => { this.sheet.night = this.p.night = !this.p.night; this.sheet.dirty = true; keep('charts'); }), this.dockKey, o.alone ? null : button('pop', '⧉', 'In its own window', () => { if (!window.open(`#/chart/${list.airport}/${this.id}`, 'atc-chart', 'popup,width=820,height=1050')) note('The browser did not open the window. Allow pop-ups for this page.', 'bad'); }),
      o.alone ? null : button('close', '×', 'Close the chart', () => this.close_())), this.sheetBox, h('footer', `Cycle ${list.cycle}, ${list.effective} to ${list.until}. Published by the ${list.publisher}. Not for navigation.`));
    this.place();
  }
  get docked() { return this.p.docked ?? innerWidth >= 1700; }
  place() { this.el.classList.toggle('docked', this.docked && !this.o.room); }
  get shown() { return !this.el.hidden; }
  /** Shows a chart, and resolves when it can be seen. */
  async open(id = this.id || this.list.charts[0].id) {
    const c = this.list.charts.find(c => c.id === id);
    if (!c) return;
    this.el.hidden = false; this.o.changed?.();
    if (this.id === id && this.sheet.img) return;
    this.id = id; this.pick.value = id;
    if (!this.images.has(id)) this.images.set(id, (async () => { const i = new Image(); i.src = `/charts/${this.list.airport.toLowerCase()}/${id}`; await i.decode(); return i; })());
    const img = await attempt(() => this.images.get(id));
    if (!img || this.id !== id) return;
    this.sheet.show(img, c); this.marks(this.all || []);
  }
  marks(all) {
    this.all = all;
    this.sheet.marks = all.filter(m => m.layer === 'chart'); this.sheet.dirty = true;
    const theirs = this.sheet.marks.filter(m => m.by === 'instructor' && m.chart === this.id), sig = theirs.map(m => m.id).join();
    if (theirs.length && sig !== this.looked && this.sheet.img) { this.looked = sig; if (!this.sheet.w) this.sheet.resize(); this.sheet.look(theirs); }
  }
  draw(on) {
    this.stop?.(); this.stop = null;
    this.penKey?.classList.toggle('on', on);
    if (on) this.stop = pen(this.sheetBox, ps => { if (this.sheet.c) this.o.drawn({ layer: 'chart', shape: ps.length > 1 ? 'stroke' : 'pin', chart: this.id, x: this.sheet.off(ps[0])[0], y: this.sheet.off(ps[0])[1], points: ps.length > 1 ? ps.flatMap(p => this.sheet.off(p)).map(v => +v.toFixed(5)) : [] }); });
  }
  /** Out of the way of a map that is talked about. */
  aside() { this.draw(false); this.el.hidden = true; this.o.changed?.(); }
  close_() { this.draw(false); this.el.hidden = true; this.o.changed?.(); this.o.picked?.(''); }
  close() { this.stop?.(); this.sheet.close(); this.el.remove(); }
}

/** One chart in a window of its own. */
export class ChartPage {
  constructor(root, airport, id) {
    chartsOf(airport).then(l => { if (this.gone || !l) return; this.c = new Charts(l, { alone: true, room: true }); root.replaceChildren(this.c.el); this.c.open(id); document.title = 'Charts of ' + airport; });
  }
  close() { this.gone = true; this.c?.close(); }
}
