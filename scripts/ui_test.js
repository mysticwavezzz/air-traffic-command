// Uses the displays the way a person does, in a real browser, and checks them.
//
//   node scripts/ui_test.js [delivery] [ground] [tower] [landing] [approach] [pages] [frames]
//
// All parts run side by side if none is named, except for "frames", which
// measures drawing and goes last. It needs dist/atc and Playwright with
// Chromium. Pictures go to the directory in ATC_PICTURES, if that is set.
'use strict';
const { chromium } = require('playwright');
const { spawn } = require('child_process');
const fs = require('fs'), os = require('os'), path = require('path');

const root = path.join(__dirname, '..');
const exe = path.join(root, 'dist', process.platform === 'win32' ? 'atc.exe' : 'atc');
const pictures = process.env.ATC_PICTURES;

function must(ok, what) { if (!ok) throw new Error(what); }

async function start(name) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'atc-ui-'));
  const program = spawn(exe, ['-saves', path.join(dir, 'saves.db'), '-browser=false', 'ui'], { cwd: root });
  const gone = new Promise(r => program.on('exit', r));
  let out = '';
  for (const s of [program.stdout, program.stderr]) s.on('data', d => { out += d; });
  for (let i = 0; !/http:\S+/.test(out); i++) { must(i < 600, 'it did not start: ' + out); await sleep(50); }
  const browser = await chromium.launch();
  const context = await browser.newContext({ viewport: { width: 1600, height: 1000 }, deviceScaleFactor: pictures ? 2 : 1 });
  const page = await context.newPage(), errors = [], address = out.match(/http:\S+/)[0], host = new URL(address).host;
  page.on('console', m => { if (m.type() === 'error') errors.push(m.text()); });
  page.on('pageerror', e => errors.push(e.stack));
  page.on('request', r => { if (!r.url().startsWith('http://' + host) && !/^(data|blob|about):/.test(r.url())) errors.push('asked for ' + r.url()); });
  await page.goto(address);
  const t = {
    page, errors,
    state: () => page.evaluate(async () => (await import('/core.js')).app.state),
    // until waits for something in what the program sends to the page.
    until: async (what, f, seconds = 60) => {
      for (const end = Date.now() + seconds * 1000; ;) {
        const s = await t.state(), v = s?.shift && f(s.shift);
        if (v) return v;
        must(Date.now() < end, 'not within ' + seconds + ' s: ' + what);
        await sleep(100);
      }
    },
    click: k => page.click(`[data-key="${k}"]`, { timeout: 8000 }),
    press: text => page.click(`.panel button:has-text("${text}")`, { timeout: 8000 }),
    draft: re => page.waitForFunction(s => new RegExp(s).test(document.querySelector('.draft .words')?.textContent), re.source, { timeout: 8000 }),
    // heard waits for a caption on the page, from a pilot or the controller.
    heard: (who, re) => page.waitForFunction(([who, s]) => [...document.querySelectorAll('.captions li')].some(e => e.querySelector('b')?.textContent === who && new RegExp(s, 'i').test(e.querySelector('span').textContent)), [who, re.source], { timeout: 60000 }),
    picture: async n => { if (pictures) { fs.mkdirSync(pictures, { recursive: true }); await page.screenshot({ path: path.join(pictures, `${name}-${n}.png`) }); } },
    // follow does what is suggested until something is true.
    follow: async (what, f, seconds = 60) => {
      for (const end = Date.now() + seconds * 1000; ;) {
        const v = f((await t.state()).shift);
        if (v) return v;
        must(Date.now() < end, 'not within ' + seconds + ' s: ' + what);
        const b = await page.$('[data-key=do]');
        if (b) await b.click({ timeout: 500 }).catch(() => {});
        await sleep(100);
      }
    },
    stop: async () => { await browser.close(); program.kill('SIGINT'); await gone; fs.rmSync(dir, { recursive: true, force: true }); },
  };
  return t;
}

const sleep = ms => new Promise(r => setTimeout(r, ms));

// begin makes a save and starts a practice shift with the forms of the pages.
async function begin(t, ids) {
  const p = t.page;
  await p.fill('.start input[type=text]', 'Test');
  await p.check('input[value=sandbox]');
  await p.click('.start button[type=submit]');
  await p.waitForSelector('.begin');
  for (const id of ids) await p.check(`[data-key="p${id}"]`);
  for (const id of ['RIC_DEL', 'RIC_GND', 'RIC_TWR', 'PCT_RIC']) if (!ids.includes(id)) await p.uncheck(`[data-key="p${id}"]`);
  await p.selectOption('.begin label:has-text("Flights an hour") select', '30');
  await p.click('.begin button[type=submit]');
  await p.waitForSelector('.desk', { timeout: 30000 });
}

const asks = (id, need) => s => s.flights.find(f => f.owner === id && f.wants === need);
const flight = (s, f) => s.flights.find(x => x.cs === f.cs) || {};

const parts = {
  async delivery(t) {
    await begin(t, ['RIC_DEL']);
    await t.click('rate8');
    const f = await t.until('a request for a clearance', asks('RIC_DEL', 'clearance'));
    await t.click('rate4');
    await t.click('s' + f.cs);
    await t.press('Clear to destination');
    await t.draft(/squawk \d{4}/);
    await t.picture('draft');
    // A second window shows the same shift, at another position.
    const second = await t.page.context().newPage();
    await second.goto(new URL('/#/work/RIC_GND', t.page.url()).href);
    await second.waitForSelector('.desk');
    await second.click('[data-key=tabRIC_DEL]');
    await t.click('send');
    await t.heard('Richmond Clearance', new RegExp('cleared to .*squawk ' + f.sq));
    await t.heard(f.said, new RegExp('cleared to .*squawk ' + f.sq));
    await t.picture('readback');
    await second.waitForSelector(`.captions li:has-text("squawk ${f.sq}")`);
    must(new URL(t.page.url()).hash === '#/work/RIC_DEL', 'the windows are not independent');
    await second.close();
    await t.press('Readback correct, contact ground');
    await t.until('the flight going to ground', s => flight(s, f).owner === 'RIC_GND');
    // By typing: what names nobody goes nowhere, and the rest goes out.
    const say = async text => { await t.page.fill('[data-key=say]', text); await t.page.press('[data-key=say]', 'Enter'); };
    await t.page.keyboard.press('Escape');
    const g = await t.until('another request', asks('RIC_DEL', 'clearance'), 90);
    if (await t.page.$('.panel [aria-label=Deselect]')) await t.page.click('.panel [aria-label=Deselect]');
    await say('nobody 99, stand by');
    await t.page.waitForSelector('text=Nothing was transmitted');
    await say(g.said + ', stand by');
    await t.heard('Richmond Clearance', new RegExp(g.said + ', stand by'));
    return 'a clearance given, read back, confirmed, sent to ground; a typed call sent and an unclear one refused';
  },
  async ground(t) {
    await begin(t, ['RIC_GND']);
    await t.click('rate8');
    const f = await t.until('a request to push', asks('RIC_GND', 'push'), 90);
    await t.click('s' + f.cs);
    await t.press('Pushback approved');
    await t.until('a request to taxi', s => flight(s, f).wants === 'taxi', 90);
    await t.click('rate4');
    await t.press('Taxi to the runway');
    await t.draft(/taxi via/);
    await t.picture('draft');
    await t.click('send');
    await t.heard(f.said, /runway .*taxi via/);
    await t.picture('readback');
    await t.until('it taxiing', s => flight(s, f).ground === 'taxiing');
    return 'a pushback and a taxi clearance given and followed';
  },
  async tower(t) {
    await begin(t, ['RIC_TWR']);
    await t.click('rate8');
    const f = await t.follow('a departure at the runway', s => s.flights.find(f => f.owner === 'RIC_TWR' && f.awaits === 'takeoff') && s.runways.every(r => !r.occupied.length) && s.flights.find(f => f.awaits === 'takeoff'), 90);
    await t.click('rate4');
    await t.click('s' + f.cs);
    await t.press('Cleared for takeoff');
    await t.heard(f.said, /cleared for takeoff/);
    await t.picture('readback');
    await t.until('the takeoff roll', s => flight(s, f).ground === 'takeoff_roll');
    await t.picture('roll');
    return 'a takeoff clearance given, read back and followed';
  },
  async landing(t) {
    await begin(t, ['RIC_TWR']);
    await t.click('rate8');
    const f = await t.until('an arrival on the frequency', asks('RIC_TWR', 'landing'), 90);
    await t.click('s' + f.cs);
    await t.press('Cleared to land');
    await t.heard(f.said, /cleared to land/);
    await t.picture('readback');
    await t.until('it off the runway', s => flight(s, f).ground === 'clear_of_runway', 90);
    await t.press('Contact ground');
    await t.until('ground having it', s => flight(s, f).owner === 'RIC_GND', 60);
    return 'a landing clearance given, read back and followed, then sent to ground';
  },
  async approach(t) {
    await begin(t, ['PCT_RIC']);
    await t.click('rate8');
    const a = await t.follow('an arrival to vector', s => s.elapsed_s > 100 && s.targets.find(x => x.ours && !x.departure && !x.cleared && x.alt > 5000));
    await t.click('rate2');
    await t.click('s' + a.cs);
    await t.click('t10');
    await t.click('altD40');
    await t.click('spdS210');
    await t.draft(/heading \d{3}.*maintain 4,000.*210 knots/);
    await t.picture('draft');
    await t.click('send');
    await t.heard('Potomac Approach', new RegExp(a.said + ', fly heading .*4,000.*210 knots'));
    await t.heard(a.said, /4,000.*210|210.*4,000/);
    await t.picture('readback');
    await t.until('the descent', s => s.targets.find(x => x.cs === a.cs)?.assigned_ft === 4000);
    return 'heading, altitude and speed in one transmission, read back and flown';
  },

  // Every page at five sizes, with nothing cut off; back; the keyboard; names.
  async pages(t) {
    const p = t.page;
    await begin(t, ['RIC_GND']);
    await t.click('rate8');
    await t.follow('some traffic', s => s.elapsed_s > 120);
    await t.click('rate0');
    const wrong = [], go = async h => { await p.evaluate(h => { location.hash = h; }, '#/' + h); await sleep(200); };
    const look = async where => { for (const x of await p.evaluate(inspect)) wrong.push(where + ': ' + x); };
    const sizes = [[1920, 1080], [1280, 720], [1024, 700], [700, 900], [390, 844]];
    for (const id of ['RIC_DEL', 'RIC_GND', 'RIC_TWR', 'PCT_RIC']) {
      await go('work/' + id);
      const strip = await p.$('.strip');
      if (strip) await strip.click();
      for (const [width, height] of sizes) { await p.setViewportSize({ width, height }); await sleep(150); await look(`${id} at ${width}`); }
    }
    await p.setViewportSize({ width: 1600, height: 1000 });

    await go('work/RIC_GND'); await go('work/RIC_TWR'); await p.goBack(); await sleep(200);
    must(await p.evaluate(() => location.hash) === '#/work/RIC_GND', 'back did not go back');
    for (const [key, hash] of [['Alt+1', 'RIC_DEL'], ['Alt+4', 'PCT_RIC'], ['Alt+2', 'RIC_GND']]) {
      await p.keyboard.press(key); await sleep(150);
      must(await p.evaluate(() => location.hash) === '#/work/' + hash, key + ' did not go to ' + hash);
    }
    await p.keyboard.press('/');
    must(await p.evaluate(() => document.activeElement.dataset.key) === 'say', '/ did not go to the radio');
    await p.keyboard.press('Escape');
    const seen = new Set();
    for (let i = 0; i < 40; i++) {
      await p.keyboard.press('Tab');
      const at = await p.evaluate(() => { const a = document.activeElement, s = getComputedStyle(a); return a === document.body ? null : { key: a.dataset.key || a.tagName, ring: s.outlineStyle !== 'none' }; });
      if (!at) continue;
      seen.add(at.key);
      if (!at.ring) wrong.push('no focus ring on ' + at.key);
    }
    for (const k of ['tabRIC_TWR', 'rate1', 'menu', 'end', 'CANVAS', 'say']) must(seen.has(k), 'Tab never reached ' + k);
    await t.click('menu'); await p.waitForSelector('dialog[open]'); await look('facility');
    await p.keyboard.press('Escape'); await sleep(150);
    must(!await p.$('dialog[open]'), 'Escape did not close the dialog');
    must(await p.evaluate(() => document.activeElement.dataset.key) === 'menu', 'the focus did not come back from the dialog');

    await t.click('end'); await p.click('dialog button.main');
    await p.waitForSelector('.replay', { timeout: 60000 }); await look('debriefing');
    for (const id of ['work', 'career', 'lessons', 'lessons/tower', 'library', 'news', 'messages', 'airport', 'sessions', 'reviews']) {
      await go('office/' + id); await sleep(200);
      for (const [width, height] of [[1600, 1000], [390, 844]]) { await p.setViewportSize({ width, height }); await sleep(100); await look(`${id} at ${width}`); }
    }
    must(!wrong.length, wrong.slice(0, 12).join('\n  '));
    return '4 positions at 5 sizes, 11 pages at 2; back, keys, focus, names and contrast';
  },

  // How long drawing takes with every position worked at eight times the speed.
  async frames(t) {
    await begin(t, ['RIC_DEL', 'RIC_GND', 'RIC_TWR', 'PCT_RIC']);
    await t.click('rate8');
    const ids = ['RIC_GND', 'RIC_TWR', 'PCT_RIC'];
    let i = 0;
    for (const end = Date.now() + 30000; Date.now() < end; i++) {
      await t.page.evaluate(h => { location.hash = h; }, '#/work/' + ids[i % 3]);
      const until = Date.now() + 3000;
      await t.follow('', () => Date.now() > until, 10);
    }
    const s = (await t.state()).shift, { draw, frame } = await t.page.evaluate(() => window.atcPerf);
    const q = (a, x) => [...a].sort((p, q) => p - q)[Math.floor(a.length * x)].toFixed(1);
    must(draw.length > 100, 'only ' + draw.length + ' drawings');
    must(q(frame, .95) < 50, 'frames take ' + q(frame, .95) + ' ms');
    return `${s.targets.length} on radar, ${s.surface.length} on the ground; drawing p50 ${q(draw, .5)} p95 ${q(draw, .95)} ms; from frame to frame p50 ${q(frame, .5)} p95 ${q(frame, .95)} ms (without a graphics card)`;
  },
};

// inspect runs in the page. It lists what is cut off, has no name for a
// screen reader, or is hard to read.
function inspect() {
  const bad = new Set(), name = e => (e.textContent || e.dataset.key || e.tagName).trim().slice(0, 30);
  if (document.documentElement.scrollWidth > innerWidth + 1) bad.add('scrolls sideways');
  const light = c => { const v = c.map(x => (x /= 255) <= .04045 ? x / 12.92 : ((x + .055) / 1.055) ** 2.4); return .2126 * v[0] + .7152 * v[1] + .0722 * v[2]; };
  const rgb = s => { const m = s.match(/[\d.]+/g).map(Number); return m.length > 3 && m[3] < 1 ? null : m.slice(0, 3); };
  for (const e of document.querySelectorAll('button,a,input,select,textarea,canvas,h1,h2,p,span,b,small,label,time,em')) {
    const r = e.getBoundingClientRect();
    if (!r.width || !e.checkVisibility({ opacityProperty: true })) continue;
    if ((r.right > innerWidth + 1 || r.left < -1) && !e.closest('.wide,nav')) bad.add('beyond the edge: ' + name(e));
    if (e.matches('button:not(.strip)') && e.scrollWidth > e.clientWidth + 2) bad.add('cut off: ' + name(e));
    if (e.matches('button,a,canvas') && !(e.textContent.trim() || e.getAttribute('aria-label') || e.title)) bad.add('no name: ' + name(e));
    if (e.matches('input,select,textarea') && !(e.labels?.length || e.getAttribute('aria-label'))) bad.add('no label: ' + (e.dataset.key || e.type));
    if ([...e.childNodes].some(n => n.nodeType === 3 && n.data.trim()) && !e.closest(':disabled,canvas')) {
      let b = null;
      for (let x = e; x && !b; x = x.parentElement) { const c = getComputedStyle(x).backgroundColor; if (c !== 'rgba(0, 0, 0, 0)') b = rgb(c); }
      const f = rgb(getComputedStyle(e).color);
      if (b && f) { const [x, y] = [light(f), light(b)].sort((p, q) => q - p), k = (x + .05) / (y + .05); if (k < 4.5) bad.add(`contrast ${k.toFixed(1)}: ${name(e)}`); }
    }
  }
  return [...bad];
}

async function run(name) {
  const began = Date.now();
  let t, result, ok = true;
  try {
    t = await start(name);
    result = await parts[name](t);
    must(!t.errors.length, 'in the browser: ' + t.errors.slice(0, 5).join('\n  '));
  } catch (e) {
    ok = false; result = e.message;
    if (t?.errors.length) result += '\n  in the browser: ' + t.errors.slice(0, 5).join('\n  ');
    if (t) await t.picture('failed').catch(() => {});
  }
  if (t) await t.stop();
  console.log(`${ok ? 'ok  ' : 'FAIL'} ${name.padEnd(9)} ${((Date.now() - began) / 1000).toFixed(0).padStart(3)} s  ${result}`);
  return ok;
}

(async () => {
  const names = process.argv.slice(2).length ? process.argv.slice(2) : Object.keys(parts);
  for (const n of names) if (!parts[n]) { console.error('no part ' + n); process.exit(2); }
  const oks = await Promise.all(names.filter(n => n !== 'frames').map(run));
  if (names.includes('frames')) oks.push(await run('frames'));
  process.exit(oks.every(Boolean) ? 0 : 1);
})();
