// Uses the displays the way a person does, in a real browser, and checks them.
// Instructions are spoken: a synthetic voice takes the place of the
// microphone, and goes through the page's own push-to-talk to the recognizer.
//
//   node scripts/ui_test.js [delivery] [ground] [tower] [landing] [approach]
//        [academy] [handover] [steps] [editing] [teaching] [exams] [sizes] [center] [releases] [windows] [cab] [cabvirtual] [pages] [dense] [frames]
//
// All parts run, one after the other, if none is named; "dense" and
// "frames", which measure drawing, go last. It needs Playwright with Chromium and dist/atc (or
// ATC_EXE). The parts that talk need a program built with -tags speech and the
// speech models; "academy", "editing", "teaching", "exams", "sizes", "releases", "windows", "cab", "pages", "dense" and "frames" do not. Pictures go to the directory in
// ATC_PICTURES, if that is set.
'use strict';
const { chromium } = require('playwright');
const { spawn } = require('child_process');
const fs = require('fs'), os = require('os'), path = require('path');

const root = path.join(__dirname, '..');
const exe = process.env.ATC_EXE || path.join(root, 'dist', process.platform === 'win32' ? 'atc.exe' : 'atc');
const pictures = process.env.ATC_PICTURES;

function must(ok, what) { if (!ok) throw new Error(what); }

// The controller's mouth: one process that turns sentences into audio.
let mouth, spoken = 0;
const mouthDir = fs.mkdtempSync(path.join(os.tmpdir(), 'atc-voice-'));
function synthesize(words) {
  if (!mouth) {
    const program = spawn(exe, ['synthesize'], { cwd: root, stdio: ['pipe', 'pipe', 'inherit'] });
    const waiting = new Map();
    let buffered = '';
    program.stdout.on('data', d => {
      buffered += d;
      for (let i; (i = buffered.indexOf('\n')) >= 0; buffered = buffered.slice(i + 1)) {
        const line = buffered.slice(0, i).trim();
        waiting.get(line)?.();
        waiting.delete(line);
      }
    });
    mouth = { program, waiting };
  }
  const file = path.join(mouthDir, `${spoken++}.pcm`);
  return new Promise((done, fail) => {
    const timer = setTimeout(() => fail(new Error('no voice for: ' + words)), 60000);
    mouth.waiting.set(file, () => { clearTimeout(timer); done(fs.readFileSync(file).toString('base64')); });
    mouth.program.stdin.write(file + '\t' + words + '\n');
  });
}

// ears runs in the page before anything else: the microphone becomes what
// window.atcSay plays.
function ears() {
  let context, mouth;
  navigator.mediaDevices.getUserMedia = async () => {
    context ||= new AudioContext();
    mouth = context.createMediaStreamDestination();
    return mouth.stream;
  };
  window.atcSay = async b64 => {
    await context.resume();
    const bytes = Uint8Array.from(atob(b64), c => c.charCodeAt(0)), pcm = new Int16Array(bytes.buffer);
    const buffer = context.createBuffer(1, pcm.length, 16000), data = buffer.getChannelData(0);
    for (let i = 0; i < pcm.length; i++) data[i] = pcm[i] / 32768;
    const source = context.createBufferSource();
    source.buffer = buffer;
    source.connect(mouth);
    await new Promise(done => { source.onended = done; source.start(); });
  };
}

async function start(name) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'atc-ui-'));
  const program = spawn(exe, ['-saves', path.join(dir, 'saves.db'), '-browser=false', 'ui'], { cwd: root });
  const gone = new Promise(r => program.on('exit', r));
  let out = '';
  for (const s of [program.stdout, program.stderr]) s.on('data', d => { out += d; });
  for (let i = 0; !/http:\S+/.test(out); i++) { must(i < 600, 'it did not start: ' + out); await sleep(50); }
  const browser = await chromium.launch({ args: ['--autoplay-policy=no-user-gesture-required'] });
  const context = await browser.newContext({ viewport: { width: 1600, height: 1000 }, deviceScaleFactor: pictures ? 2 : 1 });
  await context.addInitScript(ears);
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
    heardBy: [], misheard: [], repeats: 0,
    // talk holds the space bar, speaks, lets go and returns what the page
    // then shows. A call that was not understood is said again, as on the air.
    talk: async (words, tries = 3) => {
      await t.until('the speech models', () => true, 1);
      await page.waitForSelector('[data-key=ptt]:not([disabled])', { timeout: 90000 });
      const audio = await synthesize(words);
      for (let i = 1; ; i++) {
        await page.keyboard.down('Space');
        await page.waitForSelector('.ptt.down', { timeout: 8000 });
        await page.evaluate(a => window.atcSay(a), audio);
        const released = Date.now();
        await page.keyboard.up('Space');
        await page.waitForFunction(() => /^(Heard|Say again)/.test(document.querySelector('.heard').textContent), null, { timeout: 30000 });
        const shown = await page.textContent('.heard');
        t.heardBy.push({ words, shown, ms: Date.now() - released });
        if (shown.startsWith('Heard')) return shown;
        t.repeats++; t.misheard.push(`"${words}" as ${shown}`);
        must(i < tries, `not understood ${tries} times: ${words}\n  ${JSON.stringify(shown).replace(/[^ -~]/g, c => '\\u' + c.charCodeAt(0).toString(16))}`);
      }
    },
    // heard waits for a caption on the page, from a pilot or the controller.
    heard: (who, re) => page.waitForFunction(([who, s]) => [...document.querySelectorAll('.captions li')].some(e => e.querySelector('b')?.textContent === who && new RegExp(s, 'i').test(e.querySelector('span').textContent)), [who, re.source], { timeout: 60000 }),
    // select picks an aircraft by its strip, or at a radar in the list.
    select: async cs => {
      if (!await page.isVisible(`[data-key="s${cs}"]`)) await page.keyboard.press('s');
      await t.click('s' + cs);
    },
    picture: async n => { if (pictures) { if (!await page.isVisible('.win.captions')) await page.keyboard.press('t'); fs.mkdirSync(pictures, { recursive: true }); await page.screenshot({ path: path.join(pictures, `${name}-${n}.png`) }); } },
    shot: async n => { if (pictures) { fs.mkdirSync(pictures, { recursive: true }); await page.screenshot({ path: path.join(pictures, `${name}-${n}.png`) }); } },
    stop: async () => { await browser.close(); program.kill('SIGINT'); await gone; fs.rmSync(dir, { recursive: true, force: true }); },
  };
  return t;
}

const sleep = ms => new Promise(r => setTimeout(r, ms));

// enter makes a save and stays in the office.
async function enter(t, mode = 'sandbox') {
  const p = t.page;
  await p.fill('.start input[type=text]', 'Test');
  await p.check(`input[value=${mode}]`);
  await p.click('.start button[type=submit]');
  await p.waitForSelector('.office-grid nav');
}

// begin makes a save and starts a practice shift with the forms of the pages.
async function begin(t, ids, mode = 'sandbox') {
  const p = t.page;
  await p.fill('.start input[type=text]', 'Test');
  await p.check(`input[value=${mode}]`);
  await p.click('.start button[type=submit]');
  await p.click('[data-key=control]');
  await p.waitForSelector('.begin');
  await p.check('[data-key=kpractice]');
  if (!await p.$(`[data-key="p${ids[0]}"]`)) for (const v of await p.$$eval('.begin input[name=at]', os => os.map(o => o.dataset.key))) {
    await p.click(`[data-key="${v}"]`);
    if (await p.$(`[data-key="p${ids[0]}"]`)) break;
  }
  for (const id of ids) await p.check(`[data-key="p${id}"]`);
  for (const id of ['RIC_DEL', 'RIC_GND', 'RIC_TWR', 'PCT_RIC']) if (!ids.includes(id) && await p.$(`[data-key="p${id}"]`)) await p.uncheck(`[data-key="p${id}"]`);
  await p.selectOption('.begin label:has-text("Flights an hour") select', '30');
  await p.click('.begin button[type=submit]');
  await p.waitForSelector('.desk', { timeout: 30000 });
  // What the earlier screens had for giving instructions is not there.
  must(!await p.$('.desk .panel, .desk .say, .desk [data-key=do], .desk input[type=text], .desk .hint'), 'there is still a panel or a text box');
}

const asks = (id, need) => s => s.flights.find(f => f.owner === id && f.wants === need);
const flight = (s, f) => s.flights.find(x => x.cs === f.cs) || {};

const report = t => {
  const ms = t.heardBy.map(h => h.ms).sort((a, b) => a - b);
  return `${ms.length} calls spoken, ${t.repeats} to be repeated; from letting go to understood: median ${(ms[ms.length >> 1] / 1000).toFixed(1)} s, worst ${(ms.at(-1) / 1000).toFixed(1)} s` + t.misheard.map(m => '\n  repeated: ' + m).join('');
};

// nexts presses Next, as somebody who has understood, until f is true.
const nexts = async (t, what, f, seconds = 90, each = null) => {
  for (const end = Date.now() + seconds * 1000; ;) {
    const s = await t.state(), l = s.lesson, v = l && f(l, s);
    if (v) return v;
    must(Date.now() < end, `not within ${seconds} s: ${what}; ${JSON.stringify(l?.walk)}`);
    if (l?.walk?.waits === 'next') {
      if (each) await each(l);
      await t.click('i-next').catch(async e => { const now = (await t.state()).lesson; if (now?.revision === l.revision) throw new Error(`${e.message.split('\n')[0]} ${JSON.stringify(now.walk)} ${await t.page.innerHTML('.moves')}`); });
      const step = l => l?.lines.at(-1).n + ' ' + l?.walk?.at;
      for (let i = 0; i < 60 && step((await t.state()).lesson) === step(l); i++) await sleep(50);
    } else await sleep(100);
  }
};
const waits = S => async (what, f, seconds = 40) => { for (const end = Date.now() + seconds * 1000; ;) { const s = await S(), v = s.lesson && f(s.lesson, s); if (v) return v; must(Date.now() < end, `not within ${seconds} s: ${what}`); await sleep(80); } };

const parts = {
  // The instructor shows clearance delivery; the student takes over at once and
  // talks to the instructor on a key of its own.
  async handover(t) {
    const p = t.page, S = () => t.state(), wait = waits(S);
    const aside = async words => { const audio = await synthesize(words), n = (await S()).lesson.lines.at(-1)?.n || 0; await p.waitForSelector('[data-key=itt]:not([disabled])', { timeout: 90000 }); await p.keyboard.down('i'); await p.waitForSelector('.itt.down'); must(!await p.$('.ptt.down') && !/Transmitting/.test(await p.textContent('.heard')), 'it looks as if one were on the radio'); await p.evaluate(a => window.atcSay(a), audio); const at = Date.now(); await p.keyboard.up('i'); await wait('an answer to: ' + words, l => l.lines.some(x => x.n > n && x.who === 'instructor')); return Date.now() - at; };
    await enter(t);
    await p.evaluate(() => { location.hash = '#/office/courses/del-plan'; });
    await t.click('go-demonstration');
    await p.waitForSelector('.controls-banner b', { timeout: 30000 });
    must(/has the controls/.test(await p.textContent('.controls-banner')), 'it does not say who has the controls');
    await nexts(t, 'the instructor does something', (l, s) => s.shift.radio.some(r => r.from === 'RDU_DEL'));
    await t.shot('demonstration');
    // The radio is not the student's now.
    const radio = (await S()).shift.radio.length;
    await p.waitForSelector('[data-key=ptt]:not([disabled])', { timeout: 90000 });
    const began = Date.now();
    await t.click('i-take');
    await wait('the controls back', l => l.control === 'student', 5);
    const back = Date.now() - began;
    must(back < 1500, `the controls came back after ${back} ms`);
    // The instructor hears a question on the other key, and nothing of it is on the radio.
    const before = (await S()).shift.radio.filter(r => !r.pilot).length, ms = await aside('what is the readback rule');
    must((await S()).shift.radio.filter(r => !r.pilot).length === before, 'the question went out on the radio');
    await t.shot('asked');
    await t.click('i-end'); await p.click('dialog[open] .main');
    await p.waitForSelector('.debriefing');
    must(/helped/.test(await p.textContent('.debriefing .verdict')), 'the debriefing does not say that there was help');
    return `controls back in ${back} ms; an answer to a spoken question began after ${ms} ms`;
  },
  // A plan with a mistake, step by step: the instructor shows where to click and
  // tells the pilot, with nothing going on before Next. Then the student does the
  // same, with the mouse in the editor and by voice.
  async steps(t) {
    const p = t.page, S = () => t.state(), wait = waits(S), seen = [];
    await enter(t);
    await p.evaluate(() => { location.hash = '#/office/courses/del-chart'; });
    await t.click('go-demonstration');
    await p.waitForSelector('.teacher .walk li.on', { timeout: 30000 });
    const at = (await S()).shift.elapsed_s;
    await sleep(2500);
    must((await S()).shift.elapsed_s === at && (await S()).lesson.walk.at === 1, 'it goes on before Next is pressed');
    const shown = async l => {
      const name = l.walk.steps[l.walk.at - 1], frames = await p.$$eval('.teach-frames > div', es => es.map(e => e.textContent));
      seen.push(name);
      if (name === 'Put in the right one') must(await p.$eval('[data-key=fp-sid]', e => e.value) === l.walk.draft.sid && await p.isVisible('.f-sid.changed'), 'the editor does not show the choice');
      if (name === 'Write why') must(await p.$eval('[data-key=fp-why]', e => e.value) === l.walk.draft.why, 'the reason is not in the editor');
      if (['Open the field', 'Write why', 'Press Amend', 'Say it'].includes(name)) must(frames.length, `nothing is pointed at in "${name}"`);
      await sleep(250);
      if (pictures && !l.walk.yours) await t.shot(String(seen.length).padStart(2, '0') + '-' + name.toLowerCase().replace(/[^a-z]+/g, '-'));
    };
    // The whole of it is shown: from the mistake to the confirmed readback.
    await nexts(t, 'the student has a turn', l => l.walk?.yours, 150, shown);
    for (const s of ['See what is wrong', 'Check the chart', 'Open the field', 'Put in the right one', 'Write why', 'Press Amend', 'Check that it is in', 'Tell the pilot', 'Say it', 'Check the answer']) must(seen.includes(s), `"${s}" was not shown: ${seen}`);
    must((await S()).lesson.control === 'student' && await p.isVisible('.walk em'), 'it does not say whose turn it is');
    // Now the student, with the mouse.
    // If another flight is first, it gets its clearance.
    for (let i = 0; i < 6; i++) {
      const l = await nexts(t, 'something for the student to do', l => l.walk?.yours && l.walk.waits === 'you' && l, 60);
      if (l.walk.steps[l.walk.at - 1] === 'Change the field') break;
      await t.talk(l.walk.words);
      await wait('it was heard', x => x.walk?.at !== l.walk.at || x.walk.title !== l.walk.title, 60);
    }
    const cs = (await S()).lesson.walk.callsign, plan = () => S().then(s => s.shift.flights.find(f => f.cs === cs).plan), before = await plan();
    const said = (await S()).lesson.lines.at(-1).n;
    await t.shot('turn-field');
    const right = await p.evaluate(async plan => { const l = await (await import('/core.js')).api('procedures'); const first = plan.route.split(' ')[0]; return l.sids.find(s => s.rnav && s.exits?.includes(first))?.id || l.sids.find(s => s.id.replace(/\d$/, '') === plan.sid.replace(/\d$/, '')).id; }, before);
    const wrong = await p.$eval('[data-key=fp-sid]', (e, r) => [...e.options].map(o => o.value).find(v => v && v !== r && v !== e.value), right);
    await p.selectOption('[data-key=fp-sid]', wrong);
    await wait('the instructor says that it is the wrong one', l => l.lines.at(-1).n > said && /Not that one/.test(l.lines.at(-1).text), 8);
    await p.selectOption('[data-key=fp-sid]', right);
    await wait('the next step', l => l.walk?.steps[l.walk.at - 1] === 'Reason, then Amend', 8);
    must(await p.$eval('[data-key=fp-why]', e => e.value) === '', 'the reason of the instructor is still in the editor');
    await p.fill('[data-key=fp-why]', 'fits the route');
    await t.shot('turn-amend');
    await t.click('fp-amend');
    await wait('it is entered', l => l.walk?.steps[l.walk.at - 1] === 'Check that it is in', 8);
    must((await plan()).sid === right && (await plan()).amended.at(-1).why === 'fits the route', 'the plan has not been amended');
    // And tells the pilot, by voice.
    const l = await nexts(t, 'the pilot is to be told', l => l.walk?.yours && l.walk.words && l.walk.waits === 'you' && l, 60, l => seen.push(l.walk.steps[l.walk.at - 1]));
    must(seen.includes('The change is in it'), 'it is not said that the change is in the clearance');
    must(l.walk.words.includes(right) && !/ \d{5}\b/.test(l.walk.words) && (await p.textContent('.words p')) === l.walk.words, 'the words are not on the screen: ' + l.walk.words);
    await t.shot('turn-say');
    await t.talk(l.walk.words);
    await wait('the readback was heard', l => l.walk?.steps[l.walk.at - 1] === 'Check the answer' && l.walk.waits === 'next', 60);
    must((await plan()).given, 'the crew has no clearance');
    await t.shot('turn-readback');
    // Going on by itself is a choice.
    await t.click('i-auto');
    const n = (await S()).lesson.lines.at(-1).n;
    await wait('the next step by itself', l => l.lines.at(-1).n > n, 45);
    return `${seen.length} steps shown, then ${cs}: ${before.sid} became ${right}; ` + report(t);
  },
  // Guided practice at delivery: a wrong flight plan is corrected in the editor,
  // the clearance goes by data link, and the student goes back to an earlier
  // moment and gets a debriefing.
  async editing(t) {
    const p = t.page, S = () => t.state(), wait = waits(S);
    await enter(t);
    await p.evaluate(() => { location.hash = '#/office/courses/del-chart'; });
    await t.click('go-guided');
    await p.waitForSelector('.desk .teacher', { timeout: 30000 });
    await t.click('i-pause');
    await wait('it begins', (l, s) => l.mode === 'guided' && s.shift.flights.some(f => f.plan && f.wants), 60);
    // A plan whose procedure is not the current one is corrected in the editor.
    const ids = await p.evaluate(async () => (await (await import('/core.js')).api('procedures')).sids.map(s => s.id));
    const bad = await wait('a plan with an old procedure', (l, s) => s.shift.flights.find(f => f.plan?.rules === 'IFR' && f.plan.sid && !ids.includes(f.plan.sid)), 90);
    await p.fill('[data-key=fp-find]', bad.cs); await p.press('[data-key=fp-find]', 'Enter');
    await p.waitForSelector('.fp');
    const now = ids.find(x => x.replace(/\d$/, '') === bad.plan.sid.replace(/\d$/, ''));
    must(now, 'no current one like ' + bad.plan.sid);
    await p.selectOption('[data-key=fp-sid]', now);
    await p.fill('[data-key=fp-why]', 'current chart');
    await t.shot('editor');
    await t.click('fp-amend');
    await wait('the amendment', (l, s) => s.shift.flights.find(f => f.cs === bad.cs).plan.amended.some(a => a.field === 'sid' && a.to === now && a.why === 'current chart'), 5);
    must((await p.textContent('.amended')).includes(now), 'the history does not have it');
    await t.click('fp-chart'); await p.waitForSelector('.chart-view:not([hidden])'); await sleep(500);
    await t.shot('chart');
    await t.click('chart-close');
    if ((await S()).shift.flights.find(f => f.cs === bad.cs).wants) {
      await t.click('fp-pdc');
      await wait('the clearance by data link', (l, s) => s.shift.flights.find(f => f.cs === bad.cs)?.plan?.given, 10);
    }
    const said = (await S()).lesson.lines.at(-1).n;
    await t.click('i-hint');
    await wait('help', l => l.lines.at(-1).n > said, 10);
    // Back to the beginning: what was done since is done no more.
    await t.click('i-rewind'); await p.click('.popup button >> nth=-1');
    await wait('the moment before', (l, s) => s.shift.flights.find(f => f.cs === bad.cs) ? !s.shift.flights.find(f => f.cs === bad.cs).plan?.amended.length : s.shift.elapsed_s < 30, 40);
    await t.shot('rewound');
    await t.click('i-end'); await p.click('dialog[open] .main');
    await p.waitForSelector('.debriefing .timeline, .debriefing .none');
    await p.fill('[data-key=discuss]', 'what should I practice'); await p.press('[data-key=discuss]', 'Enter');
    await p.waitForSelector('.answers .asked');
    await t.shot('debriefing');
    return `${bad.cs}: ${bad.plan.sid} became ${now}`;
  },
  // What is pointed out on the maps, at ground and on the radar.
  async teaching(t) {
    const p = t.page, S = () => t.state();
    await enter(t);
    const seen = [];
    for (const [id, layer] of [['gnd-taxi', 'map'], ['twr-departures', 'map'], ['dep-basics', 'screen'], ['app-final', 'chart'], ['ctr-sector', 'screen']]) {
      await p.evaluate(id => { location.hash = '#/office/courses/' + id; }, id);
      await t.click('go-classroom');
      await p.waitForSelector('.desk .teacher', { timeout: 30000 });
      let n = 0;
      for (let i = 0; i < 30; i++) {
        const l = (await S()).lesson;
        if (l.walk?.yours) break; // that is practice
        if (l.walk && l.walk.waits !== 'next') { await sleep(300); continue; }
        if (l.marks.some(m => m.layer === layer)) { n++; await sleep(500); await t.shot(id + '-' + l.step); }
        if (l.step >= l.steps) break;
        await t.click('i-next');
        for (let k = 0; k < 50 && (await S()).lesson.revision === l.revision; k++) await sleep(50);
      }
      must(n, 'nothing is pointed out in ' + id);
      seen.push(`${id} ${n}`);
      await t.click('i-end'); await p.waitForSelector('.office-grid .reading');
    }
    return 'steps with marks: ' + seen.join(', ');
  },
  // The academy's pages, light and dark, on a small screen and on a large one.
  async sizes(t) {
    const p = t.page, go = h => p.evaluate(h => { location.hash = h; }, '#/office/' + h), wrong = [];
    await enter(t);
    const look = async (what, n) => { await sleep(500); for (const x of await p.evaluate(inspect)) wrong.push(what + ': ' + x); await t.shot(n); };
    for (const theme of ['light', 'dark']) for (const [width, height] of [[1280, 720], [2560, 1440]]) {
      await p.setViewportSize({ width, height });
      await go('settings/appearance'); await t.click('theme' + theme);
      for (const h of ['academy', 'courses', 'courses/del-chart', 'courses/s1-written', 'progress', 'notebook', 'library2/chart:AD']) { await go(h); await p.waitForSelector('.page'); await look(`${h}, ${theme}, ${width}x${height}`, `${h.replace(/\W/g, '-')}-${theme}-${width}`); }
    }
    for (const [width, height] of [[1280, 720], [2560, 1440]]) {
      await p.setViewportSize({ width, height });
      await go('courses/del-chart'); await t.click('go-classroom'); await p.waitForSelector('.desk .teacher', { timeout: 30000 });
      for (let i = 0; i < 6; i++) { const l = (await t.state()).lesson; if (l.marks.some(m => m.layer === 'chart')) break; if (l.asked) { await t.click('opt0'); await sleep(200); } await t.click('i-next').catch(() => {}); await sleep(400); }
      await look(`the lesson, ${width}x${height}`, `lesson-${width}`);
      const b = await p.evaluate(() => [...document.querySelectorAll('.teacher, .chart-view:not([hidden])')].map(e => { const r = e.getBoundingClientRect(); return [r.left, r.top, r.right, r.bottom].map(Math.round); }));
      must(b.every(r => r[0] >= -1 && r[1] >= -1 && r[2] <= width + 1 && r[3] <= height + 1), `out of the screen at ${width}x${height}: ` + JSON.stringify(b));
      await t.click('i-end'); await p.waitForSelector('.office-grid .reading');
    }
    must(!wrong.length, wrong.slice(0, 16).join('\n  '));
    must(!t.errors.length, t.errors.join('\n'));
    return '7 pages and a lesson, light and dark, at 1280x720 and 2560x1440';
  },
  // Examinations in the student's own words and at the position, a session by
  // oneself, and what is said about it afterwards.
  async exams(t) {
    const p = t.page, L = () => t.state().then(s => s.lesson), open = id => p.evaluate(id => { location.hash = '#/office/courses/' + id; }, id);
    const quiet = async what => { for (const k of ['i-hint', 'i-give', 'i-take2', 'i-teach', 'i-next', 'i-auto', 'i-pen', 'i-rewind']) must(!await p.isVisible(`[data-key=${k}]`), `${k} is offered in ${what}`); };
    await enter(t);
    await open('s1-oral'); await t.click('take'); await p.waitForSelector('.says');
    await quiet('an oral examination');
    await t.shot('oral');
    const of = (await L()).paper.of;
    for (let i = 0; i < of; i++) {
      must((await L()).paper.answered === i, 'the answers are not counted');
      await p.fill('[data-key=i-words]', i ? 'read back the runway and hold short, then correct what was wrong' : 'what is the answer?'); await t.click('i-send');
      for (let k = 0; k < 100 && (await L())?.paper?.answered === i; k++) await sleep(50);
    }
    await p.waitForSelector('.next h2');
    must(/Passed|Not passed/.test(await p.textContent('.next h2')), 'the oral examination has no result');
    // At the position: no coaching, nothing to look at, and no answers.
    await open('s1-del-check'); await t.click('take'); await p.waitForSelector('.desk .teacher', { timeout: 30000 });
    await quiet('a practical examination');
    must(!(await L()).marks.length && !(await L()).desk.rule, 'something is pointed out');
    must(!await p.isVisible('[data-key=i-words]'), 'the examiner can be asked');
    await t.shot('practical');
    must(!/\d+ (of 100|points|%)/i.test(await p.textContent('.teacher')), 'a score is shown');
    await t.click('i-end'); await p.click('dialog button.main');
    await p.waitForSelector('.debriefing', { timeout: 20000 });
    await t.shot('practical-end');
    // By oneself: nobody speaks unless asked, and help is written down.
    await open('del-plan'); await t.click('go-independent'); await p.waitForSelector('.desk .teacher', { timeout: 30000 });
    await p.click('.teacher .main').catch(() => {});
    await t.until('the clock', s => s.elapsed_s > 5);
    const said = (await L()).lines.length;
    await sleep(4000);
    must((await L()).lines.length <= said + 1, 'the instructor speaks unasked');
    await p.fill('[data-key=i-words]', 'help'); await t.click('i-send');
    for (let k = 0; k < 60 && !(await L()).assisted; k++) await sleep(50);
    must((await L()).assisted, 'help is not written down');
    await t.shot('independent');
    await t.click('i-end'); await p.click('dialog button.main').catch(() => {});
    await p.waitForSelector('.debriefing', { timeout: 20000 });
    await p.fill('[data-key=discuss]', 'What should I practice?'); await p.keyboard.press('Enter');
    await p.waitForSelector('.answers p:nth-child(2)'); must(/First /.test(await p.textContent('.answers')), 'no answer to what to practice');
    await t.shot('debrief');
    must(!t.errors.length, t.errors.join('\n'));
    return `an oral examination of ${of} questions, a practical one, and a session alone`;
  },
  // The academy without a position: a lesson in the classroom with its chart,
  // questions, an examination, notes, and what is kept.
  async academy(t) {
    const p = t.page, lesson = () => t.state().then(s => s.lesson), wait = async (what, f, seconds = 20) => { for (const end = Date.now() + seconds * 1000; ;) { const l = await lesson(), v = f(l); if (v) return v; must(Date.now() < end, `not within ${seconds} s: ${what}; ` + JSON.stringify(l && { step: l.step, rev: l.revision, desk: l.desk, asked: l.asked })); await sleep(80); } };
    await enter(t);
    await p.click('[data-key=academy]');
    await p.waitForSelector('[data-key=next-session]');
    await t.shot('overview');
    await p.click('[data-key=subcourses]');
    await p.click('[data-key="#/office/courses/s1"]'); await p.click('[data-key="#/office/courses/del-chart"]');
    await p.waitForSelector('[data-key=go-classroom]');
    await t.shot('module');
    await t.click('go-classroom');
    await p.waitForSelector('.desk .teacher', { timeout: 30000 });
    // Every step is shown before it is said, and questions stop the lesson.
    let charts = 0, marks = 0, asked = 0, seen = new Set();
    for (let i = 0; i < 60; i++) {
      const l = await lesson();
      if (l.step >= l.steps && !l.asked) break;
      await wait('the page says it is shown', x => x.saying && x.lines.length);
      if (l.desk.chart) { charts++; await p.waitForSelector('.chart-view:not([hidden]) canvas'); }
      if (l.marks.some(m => m.layer === 'chart') && !seen.has(l.step)) { seen.add(l.step); marks++; await sleep(300); await t.shot('chart-' + l.step); }
      if (l.asked) {
        asked++;
        const was = l.revision;
        await p.click('[data-key=opt0]');
        await wait('an answer to the answer', x => x.revision !== was || x.lines.length !== l.lines.length);
      }
      const at = (await lesson()).step;
      if (!(await lesson()).asked) { await t.click('i-next'); await wait('the next step', x => x.step !== at || x.asked || x.step >= x.steps); }
    }
    must(charts && marks, `no chart (${charts}) or nothing pointed out on one (${marks})`);
    const l = await lesson();
    must(l.step === l.steps, `the lesson stops at ${l.step} of ${l.steps}`);
    // Annotations of one's own, and a note with them.
    await t.click('chart-draw');
    const b = await p.locator('.sheet .pen').boundingBox();
    await p.mouse.move(b.x + 100, b.y + 100); await p.mouse.down(); await p.mouse.move(b.x + 180, b.y + 160, { steps: 8 }); await p.mouse.up();
    await wait('the stroke of the student', x => x.marks.some(m => m.by === 'student' && m.layer === 'chart' && m.points.length >= 4));
    await t.click('chart-draw');
    await t.click('i-note'); await p.fill('[data-key=note-text]', 'Read the transition route first'); await t.click('note-keep');
    // Typed questions are answered from the rules, without a language model.
    await p.fill('[data-key=i-words]', 'what is the rule about readback'); await t.click('i-send');
    await wait('an answer', x => x.lines.at(-1).who === 'instructor' && x.lines.some(y => y.who === 'student'));
    await t.shot('classroom-end');
    await t.click('i-done');
    await p.waitForSelector('.reading .button.main');
    await p.click('.reading .button.main');
    await p.waitForSelector('[data-key=quiz-in]');
    for (const f of await p.locator('.quiz fieldset').all()) await f.locator('input').first().check();
    await t.click('quiz-in');
    await p.waitForSelector('.quiz .card');
    // The examination: no help, no answers, and the result at the end.
    await p.click('[data-key="#/office/courses/obs"]'); await p.click('.inside [data-key^="#/office/courses/"]:last-child');
    await t.shot('exam-page');
    await t.click('take');
    await p.waitForSelector('.exam');
    const x = await lesson();
    must(x.mode === 'exam' && x.paper.questions.length === x.paper.of && !JSON.stringify(x.paper).includes('"right"'), 'the paper is not complete, or tells the answers');
    must(!await p.isVisible('[data-key=i-hint]') && !await p.isVisible('[data-key=i-give]'), 'help is offered in an examination');
    await t.shot('exam');
    for (const f of await p.locator('.exam fieldset').all()) await f.locator('input').first().check();
    await t.click('hand-in');
    await p.waitForSelector('.next h2');
    must(/Passed|Not passed/.test(await p.textContent('.next h2')), 'there is no result');
    await t.shot('result');
    await p.click('[data-key=subnotebook]');
    await p.waitForSelector('.notes-list li');
    must((await p.textContent('.notes-list')).includes('transition route'), 'the note is gone');
    await t.shot('notes');
    await p.click('[data-key=sublibrary2]'); await p.waitForSelector('.chart-page canvas'); await sleep(500);
    await p.selectOption('[data-key=chart-pick]', { index: 4 }); await sleep(500);
    await t.shot('charts');
    must(!t.errors.length, t.errors.join('\n'));
    return `${asked} questions, ${charts} steps with a chart`;
  },
  async delivery(t) {
    await begin(t, ['RIC_DEL']);
    await t.click('rate8');
    const f = await t.until('a request for a clearance', asks('RIC_DEL', 'clearance'));
    await t.click('rate1');
    await t.select(f.cs);
    const s = (await t.state()).shift, freq = k => s.positions.find(p => p.kind === k).freq;
    await t.talk(`${f.said}, cleared to ${f.to_name} airport via the ${f.sid} departure, maintain ${f.alt}, departure frequency ${freq('approach')}, squawk ${f.sq}.`);
    await t.heard('Richmond Clearance', /cleared to/);
    await t.heard(f.said, /squawk/);
    await t.page.waitForFunction(() => window.atcSpoken > 0, null, { timeout: 60000 }); // the readback is heard
    await t.picture('readback');
    await t.until('the readback to confirm', s => flight(s, f).cleared, 60);
    // A second window shows the same shift, at another position.
    const second = await t.page.context().newPage();
    await second.goto(new URL('/#/work/RIC_GND', t.page.url()).href);
    await second.waitForSelector('.desk');
    await second.click('[data-key=tabRIC_DEL]');
    await second.waitForSelector(`.captions li:has-text("squawk")`, { state: 'attached' });
    must(new URL(t.page.url()).hash === '#/work/RIC_DEL', 'the windows are not independent');
    await second.close();
    await t.talk(`${f.said}, readback correct, contact ground ${freq('ground')}.`);
    await t.until('the flight going to ground', s => flight(s, f).owner === 'RIC_GND');
    const sheet = await t.talk('Speedbird nine, stand by.', 1).catch(e => e.message);
    must(/not understood/.test(sheet) && /Say again/.test(sheet), 'a call to nobody: ' + sheet);
    t.repeats--; t.heardBy.pop();
    return 'a clearance given, read back aloud, confirmed, sent to ground; a call to nobody refused. ' + report(t);
  },
  async ground(t) {
    await begin(t, ['RIC_GND']);
    await t.click('rate8');
    const f = await t.until('a request to push', asks('RIC_GND', 'push'), 90);
    await t.click('rate1');
    await t.select(f.cs);
    await t.talk(`${f.said}, pushback approved.`);
    await t.heard(f.said, /push/);
    await t.click('rate4');
    await t.until('a request to taxi', s => flight(s, f).wants === 'taxi', 150).catch(async e => { e.message += ' of ' + JSON.stringify(flight((await t.state()).shift, f)); throw e; });
    await t.click('rate1');
    await t.talk(`${f.said}, taxi to runway ${f.rwy}.`);
    await t.heard(f.said, /which taxiways/);
    const way = { 2: 'Alpha 3, Uniform, Uniform 4', 20: 'Alpha, Victor, Uniform, Uniform 1', 34: 'Alpha 3, Uniform, Echo, Lima', 16: 'Alpha, Victor, Uniform, Uniform 1' }[f.rwy];
    await t.talk(`${f.said}, runway ${f.rwy}, taxi via ${way}.`);
    await t.heard(f.said, /taxi via/);
    await t.page.waitForFunction(() => window.atcSpoken > 0, null, { timeout: 60000 });
    await t.until('it taxiing', s => flight(s, f).ground === 'taxiing');
    await t.picture('readback');
    return 'a pushback and a taxi clearance spoken and followed; a taxi clearance without the way questioned. ' + report(t);
  },
  async tower(t) {
    await begin(t, ['RIC_TWR']);
    await t.click('rate8');
    // Arrivals are cleared to land while a departure is awaited, as the job is.
    const landed = new Set();
    let f;
    for (const end = Date.now() + 180000; !f;) {
      const s = (await t.state()).shift;
      const a = s.flights.find(x => x.owner === 'RIC_TWR' && x.wants === 'landing' && !landed.has(x.cs));
      f = s.runways.every(r => !r.occupied.length) && s.flights.find(x => x.owner === 'RIC_TWR' && x.awaits === 'takeoff');
      if (!f && a) {
        await t.click('rate1');
        landed.add(a.cs);
        // It may go around before it can be cleared, and leave the frequency.
        await t.talk(`${a.said}, runway ${a.rwy}, cleared to land.`).catch(async e => {
          if ((await t.state()).shift.flights.some(x => x.cs === a.cs && x.owner === 'RIC_TWR')) throw e;
          t.repeats -= t.heardBy.splice(t.heardBy.findIndex(h => h.words.startsWith(a.said + ','))).length;
        });
        await t.click('rate8');
      }
      must(Date.now() < end, 'no departure came to the runway');
      await sleep(100);
    }
    await t.click('rate1');
    await t.select(f.cs);
    await t.talk(`${f.said}, runway ${f.rwy}, cleared for takeoff.`);
    await t.heard(f.said, /cleared for takeoff/);
    await t.until('the takeoff roll', s => flight(s, f).ground === 'takeoff_roll');
    await t.picture('roll');
    // The telephone: ring ground and talk on the line.
    await t.click('menu');
    await t.page.selectOption('dialog [data-key=ring-to]', 'RIC_GND');
    await t.page.click('dialog button:has-text("Ring")');
    await t.page.waitForSelector('[data-key^=line]', { timeout: 60000 });
    await t.page.click('[data-key^=line]');
    await t.page.waitForSelector('.card.phone.on');
    must((await t.page.textContent('.line')).startsWith('Telephone'), 'the key is not on the telephone');
    await t.talk('Ground, tower. Request information.');
    await t.picture('telephone');
    return 'a takeoff clearance spoken, read back and followed; a call made on the telephone. ' + report(t);
  },
  async landing(t) {
    await begin(t, ['RIC_TWR']);
    await t.click('showcab'); await t.page.waitForSelector('.desk.cab'); // spoken from the Tower Cab; "tower" is spoken from the map
    await t.click('rate8');
    const f = await t.until('an arrival on the frequency', asks('RIC_TWR', 'landing'), 90);
    await t.click('rate1');
    await t.select(f.cs);
    await t.talk(`${f.said}, runway ${f.rwy}, cleared to land.`);
    await t.heard(f.said, /cleared to land/);
    await t.picture('readback');
    await t.click('rate4');
    await t.until('it off the runway', s => flight(s, f).ground === 'clear_of_runway', 120).catch(async e => { const s = (await t.state()).shift; e.message += ' of ' + JSON.stringify(flight(s, f)) + s.radio.filter(c => c.from === f.cs || c.text.includes(f.said)).map(c => c.text).join(' | '); throw e; });
    await t.click('rate1');
    const ground = (await t.state()).shift.positions.find(p => p.kind === 'ground').freq;
    await t.talk(`${f.said}, contact ground ${ground}.`);
    await t.until('ground having it', s => flight(s, f).owner === 'RIC_GND', 60);
    return 'a landing clearance spoken, read back and followed, then sent to ground. ' + report(t);
  },
  async approach(t) {
    await begin(t, ['PCT_RIC']);
    await t.click('rate8');
    let a;
    for (const end = Date.now() + 120000; !a;) {
      const offer = await t.page.$('[data-key^=of], [data-key^=ho]');
      if (offer) await offer.click({ timeout: 500 }).catch(() => {});
      const s = (await t.state()).shift;
      a = s.elapsed_s > 60 && s.targets.find(x => x.ours && !x.departure && !x.cleared && x.alt > 5000);
      must(Date.now() < end, 'no arrival to vector');
      await sleep(150);
    }
    await t.click('rate1');
    await t.select(a.cs);
    await t.talk(`${a.said}, turn left heading two seven zero.`);
    const was = []; // what it was set to meanwhile, for when this fails
    await t.until('the heading', s => { const x = s.targets.find(x => x.cs === a.cs); if (was.at(-1)?.[1] !== x?.assigned_heading) was.push([s.now, x?.assigned_heading, x?.hdg]); return x?.assigned_heading === 270; }).catch(async e => { e.message += ' ' + JSON.stringify(was) + ' of ' + JSON.stringify((await t.state()).shift.targets.find(x => x.cs === a.cs)); throw e; });
    await t.talk(`${a.said}, descend and maintain four thousand.`);
    await t.until('the descent', s => s.targets.find(x => x.cs === a.cs)?.assigned_ft === 4000);
    await t.talk(`${a.said}, reduce speed to two one zero.`);
    await t.until('the speed', s => s.targets.find(x => x.cs === a.cs)?.assigned_kt === 210);
    await t.page.waitForFunction(() => window.atcSpoken > 0, null, { timeout: 60000 });
    await t.picture('readback');
    return 'heading, altitude and speed spoken, read back and flown. ' + report(t);
  },

  // One sector of Washington Center.
  async center(t) {
    await begin(t, ['ZDC_32']);
    must((await t.state()).shift.facility === 'ZDC32', 'the shift is not at the sector');
    await t.click('rate8');
    let a;
    for (const end = Date.now() + 120000; !a;) {
      const offer = await t.page.$('[data-key^=of]');
      if (offer) await offer.click({ timeout: 500 }).catch(() => {});
      const s = (await t.state()).shift;
      a = s.elapsed_s > 90 && s.targets.find(x => x.ours && x.alt > 27000 && x.alt < 34000 && s.radio.some(c => c.from === x.cs));
      must(Date.now() < end, 'nobody to talk to');
      await sleep(150);
    }
    await t.click('rate1');
    await t.select(a.cs);
    await t.talk(`${a.said}, turn left heading one two zero.`);
    await t.until('the heading', s => s.targets.find(x => x.cs === a.cs)?.assigned_heading === 120);
    await t.talk(`${a.said}, descend and maintain flight level two five zero.`);
    await t.until('the descent', s => s.targets.find(x => x.cs === a.cs)?.assigned_ft === 25000);
    await t.page.waitForFunction(() => window.atcSpoken > 0, null, { timeout: 60000 });
    await t.picture('readback');
    return 'a sector of Washington Center worked by itself; heading and altitude spoken and flown. ' + report(t);
  },

  // In the virtual career a go-around stops the releases of departures. The
  // tower calls approach for them; nobody clears the first arrival to land.
  async releases(t) {
    await begin(t, ['RIC_TWR'], 'virtual');
    await t.click('tabRIC_TWR');
    await t.click('rate8');
    await t.until('a go-around that stops the releases', s => s.releases_stopped, 120);
    await t.click('rate1');
    await t.page.waitForSelector('.ev:has-text("Departures stopped")');
    await t.picture('stopped');
    await t.click('rate4');
    for (const end = Date.now() + 120000; (await t.state()).shift.releases_stopped;) {
      must(Date.now() < end, 'no release');
      await t.page.click('[data-key=release]', { timeout: 300 }).catch(() => {}); // a no is asked again
      await sleep(200);
    }
    await t.page.waitForSelector('.ev:has-text("Departures stopped")', { state: 'detached' });
    const s = (await t.state()).shift;
    must(s.calls.some(c => c.topic === 'release'), 'it ended without a call');
    return 'a go-around stops departures, the tower calls approach, approach releases them';
  },
  // The Tower Cab: a workspace of its own beside the surface map.
  async cab(t, mode = 'professional') {
    const p = t.page;
    // With two pixels to one, as for pictures, the browser halves the turns of the wheel that it is sent.
    const turn = (x, y) => p.mouse.wheel(x * (pictures ? 2 : 1), y * (pictures ? 2 : 1));
    await begin(t, ['RIC_GND', 'RIC_TWR'], mode);
    await t.click('rate8');
    await t.until('aircraft', s => s.surface.length > 4 && s.targets.some(x => x.final < 8), 120);
    await t.click('rate0');
    const got = []; p.on('response', r => { if (r.url().includes('/imagery/')) got.push([r.url(), r.status()]); });
    await p.evaluate(async () => { const { Cab } = await import('/cab.js'), was = Cab.prototype.draw; Cab.prototype.draw = function (g) { window.cab = this; return was.call(this, g); }; });
    // A tower position has both displays; the map is the first.
    await t.click('tabRIC_TWR');
    await p.waitForSelector('.desk.tower .tools', { timeout: 5000 });
    must(await p.evaluate(() => location.hash) === '#/work/RIC_TWR', 'the surface map is not the first display');
    await t.click('showcab');
    await p.waitForFunction(() => window.cab?.photo && location.hash === '#/cab/RIC_TWR' && window.cab.still, null, { timeout: 15000 });
    await sleep(1500);
    must(got.some(([u]) => u.endsWith('.webp')) && got.every(([, c]) => c === 200), 'the photograph did not come: ' + JSON.stringify(got.slice(0, 3)));
    const area = await p.evaluate(() => { const r = document.querySelector('.display > canvas').getBoundingClientRect(); return r.width * r.height / innerWidth / innerHeight; });
    must(area > .95, 'the view has only ' + Math.round(area * 100) + '% of the window');
    must(await p.$$eval('.win:not([hidden]):not(.events)', l => l.length) === 0, 'a window is open in the cab from the start');
    // It is a photograph and not a map: thousands of colors.
    const colors = await p.evaluate(() => { const c = document.querySelector('.display > canvas'), d = c.getContext('2d').getImageData(0, 0, c.width, c.height).data, s = new Set(); for (let i = 0; i < d.length; i += 404) s.add(d[i] >> 2 << 12 | d[i + 1] >> 2 << 6 | d[i + 2] >> 2); return s.size; });
    must(colors > 800, 'only ' + colors + ' colors');
    await t.picture('field');

    // Zooming keeps what is under the pointer, turning and moving work, 0 goes back.
    const cam = () => p.evaluate(() => { const v = window.cab; return { x: v.x, y: v.y, k: v.scale, rot: v.rot, at: v.un(500, 400) }; }), quiet = () => sleep(pictures ? 900 : 200).then(() => p.waitForFunction(() => { const v = window.cab; return !v.goal && v.spin == null && !v.glide && !v.moving; }, null, { timeout: 8000 }));
    const box = await (await p.$('.display > canvas')).boundingBox(), far = (a, b) => Math.hypot(a[0] - b[0], a[1] - b[1]);
    const first = await cam();
    await p.mouse.move(box.x + 500, box.y + 400);
    for (let i = 0; i < 4; i++) await turn(0, -200);
    await quiet(); const near = await cam();
    must(near.k > first.k * 3 && far(near.at, first.at) < 3, `the wheel zoomed ${(near.k / first.k).toFixed(1)} times and moved the point by ${far(near.at, first.at).toFixed(0)} ft`);
    await p.keyboard.down('Shift'); await turn(0, 300); await p.keyboard.up('Shift'); await quiet();
    const turned = await cam(); must(Math.abs(turned.rot - near.rot) > .2 && turned.k === near.k, 'Shift and the wheel did not turn it');
    await p.mouse.move(box.x + 900, box.y + 700); await p.mouse.down({ button: 'right' }); await p.mouse.move(box.x + 1000, box.y + 640, { steps: 5 }); await sleep(120); await p.mouse.up({ button: 'right' }); await quiet();
    const moved = await cam(); must(Math.abs(far([moved.x, moved.y], [turned.x, turned.y]) * moved.k - Math.hypot(100, 60)) < 3, 'dragging did not move it');
    must(!await p.$('.popup'), 'dragging with the right button opened a menu');
    // Where it was left is where it is found again.
    await t.click('showwork'); await p.waitForSelector('.tools'); await p.keyboard.press('c'); await p.waitForFunction(() => location.hash === '#/cab/RIC_TWR'); await sleep(600);
    const again = await cam(); must(Math.abs(again.k / moved.k - 1) < .01 && Math.abs(again.rot - moved.rot) < .01 && far([again.x, again.y], [moved.x, moved.y]) < 5, 'the view was not kept');
    await p.keyboard.press('0'); await sleep(400);
    const home = await cam(); must(home.rot === 0 && Math.abs(home.k / first.k - 1) < .02, '0 did not show the field');

    // Aircraft have the outlines and headings of what they are.
    const marks = await p.evaluate(async () => { const { shape } = await import('/aircraft.js'), s = (await import('/core.js')).app.state.shift; return { odd: s.surface.filter(m => { const v = window.cab.marks.get(m.cs); return !v || v.hdg !== m.hdg || !(shape(m.type, m.cwt).span > 15); }).map(m => m.cs), c172: shape('C172').span, b738: shape('B738').span, turn: s.targets.filter(x => window.cab.marks.get(x.cs)?.air).map(x => Math.round(x.hdg - window.cab.marks.get(x.cs).hdg)) }; });
    must(!marks.odd.length && marks.c172 === 36.1 && marks.b738 === 117.4, 'wrong outlines: ' + JSON.stringify(marks));
    must(marks.turn.length && new Set(marks.turn).size === 1, 'headings in the air are not true: ' + marks.turn);

    // Data blocks: shown by a click, moved by hand, put around the aircraft by the digits.
    // One that has arrived and is parked has no strip any more; it can be clicked all the same.
    const done = await p.evaluate(async () => { const v = window.cab, s = (await import('/core.js')).app.state.shift, h = v.hits.find(([x, y, cs]) => x > 60 && y > 80 && x < v.w - 60 && y < v.h - 60 && v.icon(x, y) === cs && !v.block(x, y) && !s.flights.some(f => f.cs === cs) && !s.targets.some(t => t.cs === cs)); return h && { x: h[0], y: h[1], cs: h[2] }; });
    if (done) { await p.mouse.click(box.x + done.x, box.y + done.y); await sleep(1500); must(await p.evaluate(cs => window.cab.info.selected === cs && window.cab.boxes.some(b => b.cs === cs), done.cs), 'no data block for a parked aircraft without a strip: ' + done.cs); }
    const one = await p.evaluate(done => { const v = window.cab, h = v.hits.find(([x, y, cs]) => x > 60 && y > 80 && x < v.w - 60 && y < v.h - 60 && v.icon(x, y) === cs && !v.block(x, y) && cs !== done); return h && { x: h[0], y: h[1], cs: h[2] }; }, done?.cs);
    must(one, 'no aircraft to click');
    const blk = () => p.evaluate(cs => window.cab.boxes.find(b => b.cs === cs), one.cs);
    await p.mouse.click(box.x + one.x, box.y + one.y); await sleep(250);
    must(await blk(), 'no data block for the selected aircraft ' + JSON.stringify([one, await p.evaluate(([x, y]) => [document.elementFromPoint(x, y).outerHTML.slice(0, 200), window.cab.boxes.map(b => b.cs), window.cab.info.selected, window.cab.shows(window.cab.marks.get(window.cab.info.selected) || {})], [box.x + one.x, box.y + one.y])]));
    await p.mouse.click(box.x + one.x, box.y + one.y); await sleep(250); must(!await blk(), 'a second click did not hide the data block');
    await p.mouse.click(box.x + one.x, box.y + one.y); await sleep(250);
    let b = await blk();
    await p.mouse.move(box.x + b.x + 8, box.y + b.y + 8); await p.mouse.down(); await p.mouse.move(box.x + b.x + 98, box.y + b.y + 68, { steps: 4 }); await p.mouse.up(); await sleep(250);
    const put = await blk(); must(Math.abs(put.x - b.x - 90) < 2 && Math.abs(put.y - b.y - 60) < 2, 'the data block did not follow: ' + JSON.stringify([b, put]));
    must(Math.abs((await cam()).x - home.x) < 1, 'dragging a data block moved the view');
    await p.keyboard.press('4'); await sleep(250); b = await blk(); must(b.x + b.w < one.x, '4 did not put it on the left');
    await p.keyboard.press('6'); await sleep(250); b = await blk(); must(b.x > one.x, '6 did not put it on the right');
    await p.mouse.click(box.x + one.x, box.y + one.y, { button: 'right' }); await p.waitForSelector('.popup'); must(/data block/.test(await p.textContent('.popup')), 'no menu of the aircraft'); await p.keyboard.press('Escape');
    await p.keyboard.press('Escape');

    // The weather: who is beyond what can be seen, or in the clouds, is not shown.
    const wx = (w, clear) => p.evaluate(([w, clear]) => { const v = window.cab; v.p.clear = clear; const i = { ...v.info, weather: { ...v.info.weather, ...w } }, m = [...v.marks.values()].map(({ from, t0, dt, spot, ...m }) => m); m.push({ cs: 'TEST1', type: 'B738', air: true, seen: true, alt: 1500, hdg: 0, x: v.tower[0], y: v.tower[1] }, { cs: 'TEST2', type: 'B738', phase: 'taxi_out', hdg: 0, x: v.tower[0] + 4500, y: v.tower[1] }); v.update(m, i, 200); v.reach = v.want; v.dirty = true; }, [w, clear]).then(() => sleep(300)).then(() => p.evaluate(() => ['TEST1', 'TEST2'].filter(c => window.cab.seen.has(c)).join()));
    must(await wx({ visibility_sm: 10, ceiling_ft: 0 }) === 'TEST1,TEST2', 'not all are seen on a clear day');
    must(await wx({ visibility_sm: 10, ceiling_ft: 800 }) === 'TEST2', 'an aircraft above the ceiling is seen');
    must(await wx({ visibility_sm: .5, ceiling_ft: 3000 }) === 'TEST1', 'an aircraft beyond the visibility is seen');
    await t.picture('fog');
    must(await wx({ visibility_sm: .5, ceiling_ft: 200 }, true) === 'TEST1,TEST2', 'unlimited visibility does not work');
    await p.evaluate(() => { window.cab.p.clear = false; });

    // How it is set up, and that it is kept.
    await p.keyboard.press('Control+d'); await p.waitForSelector('.win.look:not([hidden]) [data-key=cab-photo]');
    for (const [w, h] of [[1280, 720], [1600, 1000]]) { await p.setViewportSize({ width: w, height: h }); await sleep(400); const bad = await p.evaluate(inspect); must(!bad.length, `at ${w}: ` + bad.slice(0, 8).join('; ')); }
    await t.picture('setup');
    await p.selectOption('[data-key=cab-diagram]', 'off'); await p.click('[data-key=cab-photo]'); await sleep(400);
    const plain = await p.evaluate(() => [...document.querySelector('.display > canvas').getContext('2d').getImageData(300, 600, 1, 1).data].slice(0, 3).join());
    must(plain === '38,52,47', 'without photograph and diagram it is not plain: ' + plain);
    await p.selectOption('[data-key=cab-status]', 'bottom'); must(await p.$('.cab-line.bottom'), 'the status line did not move');
    await t.click('metar'); must((await p.textContent('.cab-line')).includes('METAR KRIC'), 'no whole report');
    await sleep(1000); // it is kept a moment later
    await p.reload(); await p.waitForSelector('.cab-line.bottom', { timeout: 8000 }); must(await p.evaluate(() => location.hash) === '#/cab/RIC_TWR', 'it did not come back to the cab');
    must(await p.isVisible('.win.look') && !await p.isChecked('[data-key=cab-photo]'), 'the settings were not kept');
    await t.click('cab-default'); await sleep(300); must(await p.isChecked('[data-key=cab-photo]') && await p.$('.cab-line.top'), 'Set back did not');
    await p.keyboard.press('d');

    // Strips, radar and map when they are wanted, and notes shared with the map.
    await p.keyboard.press('s'); await p.waitForSelector('.dock .strip');
    const note = '.dock .strip .notes button', cs = await p.$eval('.dock .strip', e => e.dataset.cs);
    await p.click(note); await p.keyboard.type('hs'); await p.keyboard.press('Enter');
    for (const what of ['Radar', 'Surface map']) { await p.click('.bar button:has-text("View")'); await p.click(`.popup :text("${what}")`); await p.keyboard.press('Escape'); }
    await sleep(600); must(await p.isVisible('.win.radar canvas') && await p.isVisible('.win.map canvas'), 'no radar or map in the cab');
    const bad = await p.evaluate(inspect); must(!bad.length, 'with windows: ' + bad.slice(0, 8).join('; '));
    await t.picture('windows');
    await t.click('showwork'); must((await p.textContent(`.dock .strip[data-cs="${cs}"] .notes`)).includes('HS'), 'a note made in the cab is not on the strip at the map');
    // In a window of its own, for another monitor, and from the cab the radar.
    const [own] = await Promise.all([p.waitForEvent('popup'), p.click('.bar button:has-text("View")').then(() => p.click('.popup :text("Tower Cab in its own window")'))]);
    await own.waitForSelector('.only.cab .display > canvas', { timeout: 15000 }); await sleep(1200);
    must(await own.evaluate(() => { const c = document.querySelector('.display > canvas'); return c.width * c.height > 600000; }), 'the cab does not fill its window'); await own.close();
    await t.click('showcab'); await p.waitForSelector('.win.map');
    const [apart] = await Promise.all([p.waitForEvent('popup'), p.click('.win.map [aria-label^="Open"]')]); await apart.waitForSelector('.only-map .win.map canvas', { timeout: 15000 }); await sleep(600);
    must(await apart.evaluate(() => { const r = document.querySelector('.win.map canvas').getBoundingClientRect(); return r.width * r.height / innerWidth / innerHeight; }) > .85, 'the map does not fill its own window'); await apart.close();
    // From cab to cab.
    await t.click('tabRIC_GND'); await p.waitForFunction(() => location.hash === '#/cab/RIC_GND');
    return `${mode}: ${got.length} parts of the photograph, ${colors} colors; camera, outlines, data blocks, weather, settings, strips, windows`;
  },
  async cabvirtual(t) { return parts.cab(t, 'virtual'); },

  // Every page at five sizes, with nothing cut off; back; the keyboard; names.
  async pages(t) {
    const p = t.page;
    // On a busy computer the answer to begin is here before the state that has
    // the shift in it. The display must open all the same.
    await p.route('**/api/begin', async (r, q) => {
      const late = sleep(1500).then(() => p.request.post(q.url(), { headers: { ...q.headers() }, data: q.postData() }));
      await r.fulfill({ contentType: 'application/json', body: '{}' });
      await late;
    });
    await begin(t, ['RIC_GND']);
    await p.unroute('**/api/begin');
    await t.click('rate8');
    await t.until('some traffic', s => s.elapsed_s > 120);
    await t.click('rate0');
    const wrong = [], go = async h => { await p.evaluate(h => { location.hash = h; }, '#/' + h); await sleep(200); };
    const look = async where => { for (const x of await p.evaluate(inspect)) wrong.push(where + ': ' + x); };
    const sizes = [[1920, 1080], [1280, 720], [1024, 700], [700, 900], [390, 844]];
    for (const id of ['RIC_DEL', 'RIC_GND', 'RIC_TWR', 'PCT_RIC']) {
      await go('work/' + id);
      const strip = await p.$('.strip');
      if (strip) await strip.click();
      for (const k of ['LIST', 'PLAN']) { const b = await p.$(`button:has-text("${k}")[aria-pressed=false]`); if (b) await b.click(); }
      for (const [width, height] of sizes) { await p.setViewportSize({ width, height }); await sleep(150); await look(`${id} at ${width}`); }
    }
    await p.setViewportSize({ width: 1600, height: 1000 });

    await go('work/RIC_GND'); await go('work/RIC_TWR'); await p.goBack(); await sleep(200);
    must(await p.evaluate(() => location.hash) === '#/work/RIC_GND', 'back did not go back');
    for (const [key, hash] of [['Alt+1', 'RIC_DEL'], ['Alt+4', 'PCT_RIC'], ['Alt+2', 'RIC_GND']]) {
      await p.keyboard.press(key); await sleep(150);
      must(await p.evaluate(() => location.hash) === '#/work/' + hash, key + ' did not go to ' + hash);
    }
    const seen = new Set();
    for (let i = 0; i < 40; i++) {
      await p.keyboard.press('Tab');
      const at = await p.evaluate(() => { const a = document.activeElement, s = getComputedStyle(a); return a === document.body ? null : { key: a.dataset.key || a.tagName, ring: s.outlineStyle !== 'none' }; });
      if (!at) continue;
      seen.add(at.key);
      if (!at.ring) wrong.push('no focus ring on ' + at.key);
    }
    for (const k of ['tabRIC_TWR', 'rate1', 'windows', 'menu', 'settings', 'end', 'CANVAS', 'strips']) must(seen.has(k), 'Tab never reached ' + k);
    await t.click('menu'); await p.waitForSelector('dialog[open]'); await look('facility');
    await p.keyboard.press('Escape'); await sleep(150);
    must(!await p.$('dialog[open]'), 'Escape did not close the dialog');
    must(await p.evaluate(() => document.activeElement.dataset.key) === 'menu', 'the focus did not come back from the dialog');

    await t.click('end'); await p.click('dialog button.main');
    await p.waitForSelector('.replay', { timeout: 60000 }); await look('debriefing');
    for (const id of ['home', 'control', 'schedule', 'career', 'training', 'lessons', 'lessons/tower', 'library', 'facility', 'messages', 'news', 'records', 'reviews', 'inquiries', 'settings']) {
      await go('office/' + id); await sleep(200);
      for (const [width, height] of [[1600, 1000], [390, 844]]) { await p.setViewportSize({ width, height }); await sleep(100); await look(`${id} at ${width}`); }
    }
    must(!wrong.length, wrong.slice(0, 12).join('\n  '));
    return '4 positions at 5 sizes, 15 pages at 2; back, keys, focus, names and contrast';
  },

  // Windows, strips and settings: what is put somewhere stays there, on
  // another visit too, and nothing of it takes the push-to-talk key away.
  async windows(t) {
    const p = t.page;
    await begin(t, ['RIC_DEL', 'RIC_GND', 'RIC_TWR', 'PCT_RIC']);
    await t.click('rate8');
    await t.until('strips at delivery', s => s.flights.filter(f => f.owner === 'RIC_DEL' && f.wants).length > 2, 150);
    await t.click('rate0');
    const go = async id => { await t.click('tab' + id); await p.waitForFunction(id => location.hash === '#/work/' + id, id); };
    await go('RIC_DEL');
    // At work nothing but the display is there at first.
    must(!await p.isVisible('.win.captions'), 'the transcript is open from the start');
    const area = await p.evaluate(() => { const r = document.querySelector('.desk main').getBoundingClientRect(); return r.width * r.height / innerWidth / innerHeight; });
    must(area > .9, 'the strips have only ' + Math.round(area * 100) + '% of the window');
    // Writing on a strip.
    const ids = () => p.$$eval('.bay:first-child .strip', l => l.map(e => e.dataset.cs)), first = (await ids())[0];
    const box = `.strip[data-cs="${first}"] .notes button`;
    await p.click(box); await p.keyboard.type('w1 x'); await p.keyboard.press('Enter');
    must(await p.textContent(box) === 'W1 X', 'the note is not on the strip');
    // The order of strips, by dragging and with the keyboard.
    const second = (await ids())[1];
    await p.dragAndDrop(`.strip[data-cs="${second}"] .id`, `.strip[data-cs="${first}"] .id`, { targetPosition: { x: 20, y: 2 } });
    must((await ids())[0] === second, 'dragging a strip did not move it');
    await p.focus(`[data-key="s${second}"]`); await p.keyboard.press('Alt+ArrowDown');
    must((await ids())[0] === first, 'Alt and the arrow did not move the strip');
    // Moving and writing said nothing to anybody. The plan of a flight is
    // beside the strips once its strip is selected.
    must(!(await t.state()).shift.transcript?.some(l => /cleared to/i.test(l.text)), 'moving a strip gave a clearance');
    await t.click('s' + first); must((await p.textContent('.detail')).includes(first) && await p.isVisible('.detail .craft'), 'no flight plan'); await t.click('s' + first); must(!await p.$('.detail .craft'), 'the flight plan stays');

    await go('PCT_RIC');
    await p.waitForSelector('.display > canvas');
    const covered = await p.evaluate(() => { const r = document.querySelector('.display canvas').getBoundingClientRect(); return r.width * r.height / innerWidth / innerHeight; });
    must(covered > .85, 'the radar has only ' + Math.round(covered * 100) + '% of the window');
    must(await p.$$eval('.win:not([hidden]):not(.bare):not(.events)', l => l.length) === 0, 'a window is open on the radar from the start');
    const range = () => p.textContent('[data-key=dcbRANGE] b');
    await p.click('[data-key=dcbRANGE]'); const wide = await range();
    await p.click('[data-key=dcbRANGE]', { button: 'right' }); must(await range() !== wide, 'a right click did not go back');
    await p.click('[data-key=dcbRANGE]');
    await p.keyboard.press('s'); await p.waitForSelector('.win.list:not([hidden])');
    const head = await (await p.$('.win.list header')).boundingBox();
    await p.mouse.move(head.x + 30, head.y + 8); await p.mouse.down(); await p.mouse.move(400, 400, { steps: 5 }); await p.mouse.up();
    const put = await (await p.$('.win.list')).boundingBox();
    must(Math.abs(put.x + 30 - 400) < 4 && Math.abs(put.y + 8 - 400) < 6, 'the window did not follow the mouse');
    // A handoff is taken and a data block moved with nothing but the radar.
    await p.keyboard.press('s'); must(!await p.isVisible('.win.list'), 'the list did not close');
    await p.keyboard.press('t'); await p.waitForSelector('.win.captions:not([hidden])');

    // All of it is as it was after the page is opened again.
    await sleep(900);
    await p.goto(p.url().replace(/#.*/, '') + '?again=1#/work/PCT_RIC'); await p.waitForSelector('[data-key=dcbRANGE]');
    await p.waitForFunction(w => document.querySelector('[data-key=dcbRANGE] b').textContent === w, wide, { timeout: 5000 });
    must(await p.isVisible('.win.captions') && !await p.isVisible('.win.list'), 'the windows are not as they were left');
    await p.keyboard.press('s'); const again = await (await p.$('.win.list')).boundingBox();
    must(Math.abs(again.x - put.x) < 4 && Math.abs(again.y - put.y) < 4, 'the window is somewhere else');
    await go('RIC_DEL'); must(await p.textContent(box) === 'W1 X', 'the note is gone');

    // A window of its own for another monitor.
    await go('RIC_TWR');
    const [other] = await Promise.all([p.context().waitForEvent('page'), p.click('.win.radar button[title*="own window"]')]);
    await other.waitForSelector('.win.radar canvas'); must(await other.evaluate(() => document.querySelector('.win.radar').getBoundingClientRect().width > innerWidth * .9), 'the radar does not fill its window');
    must(!await p.isVisible('.win.radar'), 'the radar is still on the map as well'); await other.close();
    await p.keyboard.press('Alt+2'); await p.waitForSelector('[data-key=tabRIC_GND][aria-current]'); must(await p.isVisible('.dock'), 'no strips'); await p.keyboard.press('s'); must(!await p.isVisible('.dock'), 'the strips stay');

    // The simulation goes on where it was when it is stopped and run.
    const at = (await t.state()).shift.elapsed_s; await sleep(1200); must((await t.state()).shift.elapsed_s === at, 'the clock goes on while it is stopped');
    await t.click('rate1'); await t.until('the clock', s => s.elapsed_s > at, 5);
    // Ending asks first.
    await t.click('end'); await p.waitForSelector('dialog[open]'); await p.keyboard.press('Escape'); must((await t.state()).shift, 'the shift ended without being asked');
    return `strips written on and moved, windows moved, closed, kept and on another monitor; the radar has ${Math.round(covered * 100)}% of the window`;
  },

  // The light and the dark look, a layout from before this one, setting a
  // position back, and somebody who only watches.
  async looks(t) {
    const p = t.page, call = (v, q) => p.evaluate(async ([v, q]) => (await import('/core.js')).api(v, q), [v, q]);
    // What the first alpha kept: a window far out, and a note on a strip.
    await begin(t, ['RIC_GND', 'PCT_RIC'], 'virtual');
    await call('prefer', { key: 'PCT_RIC', value: { win: { captions: { open: true, x: 9, y: 9 } }, rings: 5, notes: { AAL1: ['A'] } } });
    await p.goto(p.url().replace(/#.*/, '') + '?old=1#/work/PCT_RIC'); await p.waitForSelector('[data-key=dcbRANGE]');
    must(!await p.isVisible('.win.captions'), 'a layout of the first alpha is still used');
    await p.keyboard.press('t'); await p.keyboard.press('s'); await sleep(900);
    await t.click('settings'); await t.click('reset'); await sleep(1500); await p.waitForSelector('[data-key=dcbRANGE]');
    must(!await p.isVisible('.win.captions') && !await p.isVisible('.win.list'), 'the workspace was not set back');
    must((await call('prefs', {})).PCT_RIC?.notes?.AAL1?.[0] === 'A', 'setting back lost what was written on a strip');
    await t.click('end'); await p.click('dialog button.main'); await p.waitForSelector('.replay', { timeout: 60000 });
    const back = () => p.evaluate(() => getComputedStyle(document.querySelector('.page')).backgroundColor), go = h => p.evaluate(h => { location.hash = h; }, '#/office/' + h);
    await go('settings/appearance'); await t.click('themelight'); const light = await back(); await t.click('themedark'); must(await back() !== light, 'dark is as light'); await sleep(600);
    const wrong = [];
    for (const h of ['home', 'control', 'schedule', 'career', 'training', 'lessons', 'library', 'facility', 'messages', 'news', 'records', 'settings']) { await go(h); await sleep(250); for (const x of await p.evaluate(inspect)) wrong.push(h + ', dark: ' + x); }
    must(!wrong.length, wrong.slice(0, 12).join('\n  '));
    // Somebody who only watches cannot do anything.
    await call('begin', { kind: 'practice', positions: [], minutes: 30, rate: 40, role: 'observer' }); await p.evaluate(() => { location.hash = '#/work/PCT_RIC'; }); await p.waitForSelector('.desk'); await t.click('tabPCT_RIC');
    must(await p.isDisabled('[data-key=ptt]'), 'an observer can talk'); await t.click('rate8');
    await t.until('a handoff', s => s.targets.length > 3, 60); must(!await p.$('.acts button:not(:disabled):not([data-key^=see])'), 'an observer can act');
    must(/OBSERVER/.test(await p.textContent('.where')), 'nothing says that one only watches');
    return 'an older layout is replaced and its notes kept, setting back, light and dark on 12 pages, an observer cannot act';
  },

  // More traffic than there ever is: what the program sends is multiplied on
  // the way to the page, to 120 aircraft on radar and 60 on the ground.
  async dense(t) {
    const p = t.page;
    await begin(t, ['RIC_DEL', 'RIC_GND', 'RIC_TWR', 'PCT_RIC']);
    await t.click('rate8');
    await t.until('traffic', s => s.targets.length > 6 && s.surface.length > 4, 120);
    await t.click('rate1');
    await p.evaluate(() => {
      const parse = JSON.parse, many = (l, n, change) => { const out = [...l]; for (let i = 0; out.length < n && l.length; i++) out.push(change({ ...l[i % l.length] }, i)); return out; };
      JSON.parse = (...a) => {
        const v = parse(...a), s = v?.shift;
        if (s?.targets && s.surface) {
          s.targets = many(s.targets, 120, (x, i) => ({ ...x, cs: 'SIM' + (100 + i), lat: 37.505 + Math.sin(i * 2.4) * (.05 + i / 220), lon: -77.32 + Math.cos(i * 2.4) * (.06 + i / 180), alt: 1500 + i * 130 }));
          s.surface = many(s.surface, 60, (x, i) => ({ ...x, cs: 'GND' + (100 + i), phase: i % 3 ? 'taxiing' : x.phase, x: x.x + Math.sin(i * 2.4) * i * 60, y: x.y + Math.cos(i * 2.4) * i * 60 }));
        }
        return v;
      };
    });
    await t.until('all of them', s => s.targets.length >= 120 && s.surface.length >= 60, 10);
    const said = [], wrong = [];
    for (const [width, height] of [[1280, 720], [2560, 1440]]) {
      await p.setViewportSize({ width, height });
      for (const to of ['work/RIC_GND', 'work/RIC_TWR', 'work/PCT_RIC', 'cab/RIC_TWR']) {
        const id = to.replace('work/', '').replace('/', ' ');
        await p.evaluate(h => { location.hash = h; }, '#/' + to);
        await p.waitForSelector('.display > canvas');
        await p.evaluate(() => { window.atcPerf.draw.length = window.atcPerf.frame.length = 0; });
        await sleep(5000);
        for (const b of await p.evaluate(inspect)) wrong.push(`${id} at ${width}: ${b}`);
        const over = await p.evaluate(() => {
          const b = document.querySelector('.display > canvas').blocks || [];
          let worst = 0, n = 0;
          b.forEach((p, i) => b.slice(i + 1).forEach(q => { const a = Math.max(0, Math.min(p[0] + p[2], q[0] + q[2]) - Math.max(p[0], q[0])) * Math.max(0, Math.min(p[1] + p[3], q[1] + q[3]) - Math.max(p[1], q[1])) / Math.min(p[2] * p[3], q[2] * q[3]); if (a > .12) n++; worst = Math.max(worst, a); }));
          return b.length ? [b.length, n, worst] : null;
        });
        if (over) { said.push(`${over[0]} data blocks, ${over[1]} pairs overlap`); if (over[1] > over[0] * .05) wrong.push(`${id} at ${width}: ${over[1]} of ${over[0]} data blocks cover another by up to ${Math.round(over[2] * 100)} %`); }
        const { draw, frame } = await p.evaluate(() => window.atcPerf), q = (a, x) => [...a].sort((p, q) => p - q)[Math.floor(a.length * x)];
        must(draw.length, 'nothing was drawn at ' + id);
        said.push(`${id} ${width}: drawing p50 ${q(draw, .5).toFixed(1)} p95 ${q(draw, .95).toFixed(1)}, frames p95 ${q(frame, .95).toFixed(0)}`);
        if (q(draw, .95) > 16) wrong.push(`${id} at ${width}: drawing takes ${q(draw, .95).toFixed(1)} ms`);
        await t.picture(`${id}-${width}`);
      }
    }
    must(!wrong.length, wrong.slice(0, 12).join('\n  '));
    return '120 on radar, 60 on the ground; ms: ' + said.join('; ');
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
      await sleep(until - Date.now());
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
  for (const w of document.querySelectorAll('.win:not([hidden])')) {
    const room = w.offsetParent?.clientWidth - 12, inner = w.querySelector('.flights') || w;
    if (w.offsetWidth < room && inner.scrollWidth > inner.clientWidth + 1 && getComputedStyle(w).resize === 'none') bad.add('a window narrower than what is in it: ' + w.getAttribute('aria-label'));
  }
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
    const at = /ui_test\.js:(\d+)/.exec(e.stack), said = await t?.state().then(s => s?.shift?.radio.slice(-8).map(r => `${r.from}: ${r.text}`)).catch(() => 0);
    if (at) result += ` (line ${at[1]})`;
    if (said) result += '\n  on the radio: ' + said.join('\n    ');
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
  // One at a time: each starts a program and a browser, and two together ran out of memory.
  const oks = [];
  for (const n of names.filter(n => n !== 'frames')) oks.push(await run(n));
  if (names.includes('frames')) oks.push(await run('frames'));
  mouth?.program.stdin.end();
  fs.rmSync(mouthDir, { recursive: true, force: true });
  process.exit(oks.every(Boolean) ? 0 : 1);
})();
