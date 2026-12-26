// The controller's radio: a push-to-talk microphone and the voices that
// answer. Sound is only kept while the button is held, goes to the program on
// this computer and nowhere else, and is forgotten once it is recognized.

import { app } from './core.js';
import { keep, prefs } from './prefs.js';

const RATE = 16000;            // what the recognizer wants
const LONGEST = 29;            // seconds in one transmission
const TAIL = 0.2;              // people let go a little early
const WAITING = 3;             // voices that may queue; older ones are read only

/** What is set about sound, for every display. */
export const sound = {
  get all() { return prefs('sound', { voices: true, effect: true, strength: .65, volume: 1, station: 1, phone: 1, instructor: 1, mic: '', out: '' }); },
  get(k) { return this.all[k]; },
  set(k, v) { const a = this.all; a[k] = v; keep('sound'); window.dispatchEvent(new CustomEvent('sound', { detail: k })); },
};

/** Whether anything would be heard of a voice on the radio or the telephone. */
const heard = level => sound.get('voices') && sound.get('volume') > 0 && sound.get(level) > 0;
let told;
/** Tells the program whether voices are heard: it makes none otherwise. */
function tellVoices(again) {
  const on = heard('station') ? 1 : 0;
  if (on === told && !again) return;
  told = on;
  fetch('/api/voices?on=' + on, { method: 'POST' }).catch(() => { told = undefined; });
}
window.addEventListener('sound', () => tellVoices());
window.addEventListener('connected', () => tellVoices(true));

export class Radio {
  /** changed is called when what there is to show has changed. */
  constructor(changed) {
    this.changed = changed;
    this.down = false;
    this.state = '';           // 'listening', 'working' or ''
    this.result = null;        // {heard, ok, why} of the last transmission
    this.air = { clips: [] }; this.line = { clips: [] }; this.aside = { clips: [] }; // aside is the instructor
    this.played = new Set();
    this.heard = e => { // the settings were changed
      if (e.detail === 'mic') { this.opening?.then(({ stream, ctx }) => { stream.getTracks().forEach(t => t.stop()); ctx.close(); }).catch(() => {}); this.opening = null; this.open().catch(() => {}); }
      if (e.detail === 'volume' && this.gain) this.gain.gain.value = sound.get('volume');
      if (['station', 'phone', 'instructor'].includes(e.detail)) this.levels();
      if (e.detail === 'out') this.route();
    };
    window.addEventListener('sound', this.heard);
    this.spoken = 0;           // clips played, for tests
  }

  /** Opens the microphone, so that the first word is not lost later. */
  open() {
    this.opening ||= (async () => {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true, ...(sound.get('mic') ? { deviceId: { ideal: sound.get('mic') } } : {}) } });
      const ctx = new AudioContext();
      await ctx.audioWorklet.addModule('capture.js');
      const node = new AudioWorkletNode(ctx, 'capture');
      node.port.onmessage = e => {
        if (!this.chunks || this.length > LONGEST * ctx.sampleRate) return;
        this.chunks.push(e.data);
        this.length += e.data.length;
      };
      ctx.createMediaStreamSource(stream).connect(node);
      node.connect(ctx.destination); // it writes nothing, but must be drawn from
      if (this.closed) { stream.getTracks().forEach(t => t.stop()); ctx.close(); throw new Error('closed'); }
      return { stream, ctx };
    })();
    this.opening.catch(e => { this.opening = null; if (!this.closed) this.fail(microphone(e)); });
    return this.opening;
  }

  /** Begins to transmit on the telephone line call, or on the radio if it is
   *  0. With session it is neither: it goes to the instructor of it. What is said goes there, whatever happens meanwhile. */
  async press(call = 0, session = '') {
    if (this.down) return;
    this.down = true;
    const at = { id: Date.now().toString(36) + Math.random().toString(36).slice(2, 8), call, session };
    this.hush();
    let mic;
    try { mic = await this.open(); } catch { this.down = false; return; }
    if (mic.ctx.state === 'suspended') await mic.ctx.resume();
    if (!this.down || this.closed) return;
    this.chunks = [];
    this.length = 0;
    this.on = at;
    if (!session) fetch(`/api/key?down=1&capture=${at.id}&call=${call}`, { method: 'POST' }).catch(() => {});
    this.state = 'listening';
    if (session) this.answer = null; else this.result = null;
    this.changed();
  }

  /** Ends the transmission. */
  async release() {
    if (!this.down) return;
    this.down = false;
    if (this.state !== 'listening') return;
    this.state = 'working';
    this.changed();
    await new Promise(r => setTimeout(r, TAIL * 1000));
    const on = this.on, chunks = this.chunks, length = this.length, { ctx } = await this.opening;
    this.chunks = null;
    try {
      const pcm = await resample(chunks, length, ctx.sampleRate);
      const r = await fetch(on.session ? '/api/instructor_voice?session=' + on.session : `/api/radio?capture=${on.id}&call=${on.call}`, { method: 'POST', headers: { 'Content-Type': 'application/octet-stream' }, body: pcm });
      const v = await r.json();
      this[on.session ? 'answer' : 'result'] = r.ok ? v : { heard: '', ok: false, why: v.error };
      if (on.session) this.answered?.(this.answer);
    } catch {
      this[on.session ? 'answer' : 'result'] = { heard: '', ok: false, why: 'the program does not answer' };
    }
    if (!this.down) this.state = '';
    this.changed();
  }

  fail(why) {
    this.state = '';
    this.result = { heard: '', ok: false, why };
    this.changed();
  }

  /** Plays what has just begun to be said by others. captions are those of
   *  the frequencies shown; mine tells which of them this player speaks on. */
  hear(captions, mine) {
    for (const c of captions) {
      if (!c.now || !c.speech || !c.pilot && mine(c.ch)) continue;
      this.say(this.air, c.ch + '|' + c.from + '|' + c.at, { who: c.voice || c.from, text: c.speech, tone: c.tone || '', blocked: !!c.blocked, ...this.through() });
    }
  }
  through() { return { clear: !sound.get('effect'), effect: Math.max(.05, sound.get('strength')) }; }
  /** Plays the recorded information, as a crew hears it. */
  broadcast(a) { this.say(this.line, 'atis|' + a.letter + a.at + '|' + Date.now(), { who: 'ATIS', text: a.text, tone: '', ...this.through() }); }
  /** Plays what others say on the telephone, in the other ear as it were: it
   *  has a queue of its own, and the radio is turned down for it. */
  phone(call, line, who) { this.say(this.line, 'call|' + call + '|' + line.at + line.text, { who, text: line.text, tone: '', phone: sound.get('effect'), clear: !sound.get('effect') }); }

  /** The instructor, who sits next to the student: no radio, and only once the
   *  radio is quiet. */
  tell(who, n, text, pace) { this.hushAside(); this.say(this.aside, 'aside|' + n + '|' + text, { who, text, tone: '', clear: true, pace }); }
  hushAside() { stop(this.aside); }
  get telling() { return !!this.aside.playing; }

  say(q, key, what) {
    if (!app.state.voice?.speaks || !heard(q === this.line ? 'phone' : q === this.aside ? 'instructor' : 'station') || this.played.has(key)) return;
    this.played.add(key);
    if (this.played.size > 400) this.played.delete(this.played.values().next().value);
    if (this.down) return; // one cannot listen while transmitting
    const off = new AbortController();
    q.clips.push(Object.assign(fetch('/api/speak', { signal: off.signal, method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(what) })
      .then(r => r.ok ? { rate: +r.headers.get('X-Rate'), body: r.body.getReader() } : null).catch(() => null), { off }));
    while (q.clips.length > WAITING) q.clips.shift().off.abort();
    this.play(q);
  }

  async play(q) {
    if (q.playing) return;
    q.playing = true;
    for (let i = 0; q === this.aside && this.air.playing && i < 150 && q.clips.length; i++) await new Promise(r => setTimeout(r, 100));
    this.levels(this.low);
    while (q.clips.length && !this.closed) {
      const next = q.clips.shift();
      q.off = next.off;
      const clip = await next;
      if (!clip || this.down) continue;
      if (!this.out) {
        this.out = new AudioContext();
        this.gain = this.out.createGain(); this.gain.gain.value = sound.get('volume'); this.gain.connect(this.out.destination);
        for (const x of [this.air, this.line, this.aside]) { x.gain = this.out.createGain(); x.gain.connect(this.gain); }
        this.levels();
        this.route();
      }
      if (this.out.state === 'suspended') await this.out.resume();
      this.spoken++;
      window.atcSpoken = (window.atcSpoken || 0) + 1;
      if (q === this.line) this.levels(0.3);
      await this.stream(clip, q);
      if (q === this.line) this.levels();
    }
    q.playing = false;
    this.levels(this.low);
    if (q === this.aside) this.changed();
  }

  /** How loud the radio and the telephone are; the radio is turned down while
   *  somebody talks on the telephone. */
  levels(low) { this.low = low; if (this.air.gain) { this.air.gain.gain.value = sound.get('station') * (low || 1); this.line.gain.gain.value = sound.get('phone'); this.aside.gain.gain.value = sound.get('instructor') * (this.air.playing || this.line.playing ? .3 : 1); } }

  /** Plays a transmission while it is still being made: each piece begins
   *  where the one before it ends. */
  async stream({ rate, body }, q) {
    const sources = q.sources = new Set();
    let at = 0, odd = null, last = Promise.resolve();
    for (;;) {
      const { done, value } = await body.read().catch(() => ({ done: true }));
      if (done || q.sources !== sources) break;
      let bytes = value;
      if (odd) { bytes = new Uint8Array(odd.length + value.length); bytes.set(odd); bytes.set(value, odd.length); }
      odd = bytes.length % 2 ? bytes.slice(-1) : null;
      const pcm = new Int16Array(bytes.slice(0, bytes.length - bytes.length % 2).buffer);
      if (!pcm.length) continue;
      const buffer = this.out.createBuffer(1, pcm.length, rate), data = buffer.getChannelData(0);
      for (let i = 0; i < data.length; i++) data[i] = pcm[i] / 32768;
      const source = this.out.createBufferSource();
      source.buffer = buffer;
      source.connect(q.gain);
      sources.add(source);
      last = new Promise(r => { source.onended = r; });
      at = Math.max(at, this.out.currentTime + 0.02);
      source.start(at);
      at += buffer.duration;
    }
    if (q.sources !== sources) body.cancel().catch(() => {});
    else await last;
  }

  /** Stops the voices at once. */
  hush() {
    for (const q of [this.air, this.line, this.aside]) stop(q);
  }

  /** Sends the voices to the headset that was chosen, if there is one. */
  // Only to another device than the one it is on: some browsers stop the
  // sound for a moment, or for good, when they are told to use the same.
  route() { const to = sound.get('out') || ''; if (this.out && to !== (this.out.sinkId || '')) this.out.setSinkId?.(to).catch(() => {}); }

  close() {
    this.closed = true;
    window.removeEventListener('sound', this.heard);
    this.down = false;
    this.hush();
    this.out?.close();
    this.opening?.then(({ stream, ctx }) => { stream.getTracks().forEach(t => t.stop()); ctx.close(); }).catch(() => {});
  }
}

function stop(q) { // what is still being made is not wanted either
  for (const c of q.clips) c.off.abort();
  q.off?.abort();
  q.off = null;
  q.clips.length = 0;
  const playing = q.sources;
  q.sources = null;
  playing?.forEach(s => { try { s.stop(); } catch { /* it had ended */ } });
}

function microphone(e) {
  if (e.name === 'NotAllowedError') return 'the browser was not allowed to use the microphone; allow it for this page';
  if (e.name === 'NotFoundError') return 'no microphone was found';
  return 'the microphone could not be opened: ' + e.message;
}

/** Turns the pieces from the microphone into 16 kHz, 16 bit samples. */
async function resample(chunks, length, from) {
  if (!length) return new Int16Array(0);
  const all = new Float32Array(length);
  let at = 0;
  for (const c of chunks) { all.set(c, at); at += c.length; }
  const off = new OfflineAudioContext(1, Math.ceil(length * RATE / from), RATE);
  const buffer = off.createBuffer(1, length, from);
  buffer.copyToChannel(all, 0);
  const source = off.createBufferSource();
  source.buffer = buffer;
  source.connect(off.destination);
  source.start();
  const out = (await off.startRendering()).getChannelData(0), pcm = new Int16Array(out.length);
  for (let i = 0; i < out.length; i++) pcm[i] = Math.max(-32768, Math.min(32767, Math.round(out[i] * 32767)));
  return pcm;
}
