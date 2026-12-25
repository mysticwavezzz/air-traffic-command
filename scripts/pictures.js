// Takes pictures of the pages and the positions, for a look at them and for
// reports. It needs what ui_test.js needs, but no speech.
//
//   node scripts/pictures.js DIRECTORY [office] [work]
'use strict';
const { chromium } = require('playwright');
const { spawn } = require('child_process');
const fs = require('fs'), os = require('os'), path = require('path');
const root = path.join(__dirname, '..'), exe = process.env.ATC_EXE || path.join(root, 'dist', process.platform === 'win32' ? 'atc.exe' : 'atc');
const [to, ...parts] = process.argv.slice(2), sleep = ms => new Promise(r => setTimeout(r, ms));
if (!to) { console.error('usage: node scripts/pictures.js DIRECTORY [office] [work]'); process.exit(2); }

(async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'atc-pictures-'));
  const program = spawn(exe, ['-saves', path.join(dir, 'saves.db'), '-browser=false', 'ui'], { cwd: root });
  let out = '';
  for (const s of [program.stdout, program.stderr]) s.on('data', d => { out += d; });
  while (!/http:\S+/.test(out)) await sleep(50);
  const browser = await chromium.launch(), page = await (await browser.newContext({ viewport: { width: 1600, height: 1000 }, deviceScaleFactor: 1 })).newPage();
  fs.mkdirSync(to, { recursive: true });
  const address = out.match(/http:\S+/)[0], shot = async n => { for (const [w, h] of [[1280, 720], [2560, 1440]]) { await page.setViewportSize({ width: w, height: h }); await sleep(600); await page.screenshot({ path: path.join(to, `${n}-${w}x${h}.png`) }); } };
  const api = (verb, body) => page.evaluate(async ([v, b]) => (await import('/core.js')).api(v, b), [verb, body]);
  const go = async p => { await page.goto(new URL('/#/' + p, address).href); await sleep(900); };
  const theme = v => page.evaluate(async x => { const m = await import('/settings.js'); m.looks().set?.('theme', x); document.documentElement.dataset.theme = x; }, v);
  const begin = o => api('begin', { kind: 'practice', minutes: 90, rate: 36, ...o });
  await page.goto(address);
  await page.waitForSelector('.start');
  await api('create', { name: 'Pat', mode: 'virtual' });
  if (!parts.length || parts.includes('office')) {
    await api('away', { hours: 24 }); await api('away', { hours: 24 }); await api('away', { hours: 24 });
    const o = await api('office'), long = [...o.bulletin].sort((a, b) => b.text.length - a.text.length).find(i => i.title.startsWith('Over')) || o.bulletin[0];
    for (const [n, p] of [['home', 'office/home'], ['news', 'office/news'], ['article', 'office/news/' + long.id], ['messages', 'office/messages'], ['training', 'office/training'], ['lesson', 'office/lessons/surveillance'],
      ['schedule', 'office/schedule'], ['flights', 'office/airport'], ['staff', 'office/staff'], ['settings', 'office/settings/sound'], ['settings-look', 'office/settings']]) { await go(p); await shot('office-' + n); }
  }
  if (!parts.length || parts.some(p => p.startsWith('work'))) for (const [n, ids, look] of [['ground', ['RIC_GND'], 'light'], ['tower', ['RIC_TWR'], 'dark'], ['approach', ['PCT_RIC'], 'dark'], ['delivery', ['RIC_DEL'], 'light'], ['center', ['ZDC_32'], 'dark']].filter(x => !parts.some(p => p.startsWith('work:')) || parts.includes('work:' + x[0]))) {
    await begin({ positions: ids });
    await go('work/' + ids[0]);
    await page.waitForSelector('.desk');
    await api('rate', { rate: 8 }); await sleep(60000 / 2.4); await api('rate', { rate: 0 });
    await theme(look);
    await shot('work-' + n);
    if (n === 'tower' || n === 'ground') { await page.keyboard.press('c'); await sleep(2500); await shot('work-' + n + '-cab'); }
    await api('end');
  }
  await browser.close();
  program.kill('SIGINT');
  await new Promise(r => program.on('exit', r));
  fs.rmSync(dir, { recursive: true, force: true });
})().catch(e => { console.error(e); process.exit(1); });
