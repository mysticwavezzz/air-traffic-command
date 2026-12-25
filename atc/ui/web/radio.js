// The controller's radio: a push-to-talk microphone and the voices that
// answer. Sound is only kept while the button is held, goes to the program on
// this computer and nowhere else, and is forgotten once it is recognized.

import { app } from './core.js';

const RATE = 16000;            // what the recognizer wants
const LONGEST = 29;            // seconds in one transmission
const TAIL = 0.2;              // people let go a little early
const WAITING = 3;             // voices that may queue; older ones are read only

export class Radio {
  /** changed is called when what there is to show has changed. */
  constructor(changed) {
    this.changed = changed;
    this.down = false;
    this.state = '';           // 'listening', 'working' or ''
    this.result = null;        // {heard, ok, why} of the last transmission
    this.queue = [];
    this.played = new Set();
    this.voices = localStorage.getItem('voices') !== 'off';
    this.spoken = 0;           // clips played, for tests
  }

  /** Opens the microphone, so that the first word is not lost later. */
  open() {
    this.opening ||= (async () => {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true } });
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

  async press() {
    if (this.down) return;
    this.down = true;
    this.hush();
    let mic;
    try { mic = await this.open(); } catch { this.down = false; return; }
    if (mic.ctx.state === 'suspended') await mic.ctx.resume();
    if (!this.down || this.closed) return;
    this.chunks = [];
    this.length = 0;
    fetch('/api/key?down=1', { method: 'POST' }).catch(() => {});
    this.state = 'listening';
    this.result = null;
    this.changed();
  }

  /** Ends the transmission; call is the telephone line it is on, or 0. */
  async release(call = 0) {
    if (!this.down) return;
    this.down = false;
    if (this.state !== 'listening') return;
    this.state = 'working';
    this.changed();
    await new Promise(r => setTimeout(r, TAIL * 1000));
    const chunks = this.chunks, length = this.length, { ctx } = await this.opening;
    this.chunks = null;
    try {
      const pcm = await resample(chunks, length, ctx.sampleRate);
      const r = await fetch('/api/radio' + (call ? '?call=' + call : ''), { method: 'POST', headers: { 'Content-Type': 'application/octet-stream' }, body: pcm });
      const v = await r.json();
      this.result = r.ok ? v : { heard: '', ok: false, why: v.error };
    } catch {
      this.result = { heard: '', ok: false, why: 'the program does not answer' };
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
    if (!app.state.voice?.speaks || !this.voices) return;
    for (const c of captions) {
      if (!c.now || c.blocked || !c.speech || !c.pilot && mine(c.ch)) continue;
      const key = c.ch + '|' + c.from + '|' + c.at;
      if (this.played.has(key)) continue;
      this.played.add(key);
      if (this.played.size > 400) this.played.delete(this.played.values().next().value);
      if (this.down) continue; // one cannot listen while transmitting
      this.queue.push(fetch('/api/speak', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ who: c.from, text: c.speech }) })
        .then(r => r.ok ? { rate: +r.headers.get('X-Rate'), body: r.body.getReader() } : null).catch(() => null));
      while (this.queue.length > WAITING) this.queue.shift();
      this.play();
    }
  }

  async play() {
    if (this.playing) return;
    this.playing = true;
    while (this.queue.length && !this.closed) {
      const clip = await this.queue.shift();
      if (!clip || this.down) continue;
      this.out ||= new AudioContext();
      if (this.out.state === 'suspended') await this.out.resume();
      this.spoken++;
      window.atcSpoken = (window.atcSpoken || 0) + 1;
      await this.stream(clip);
    }
    this.playing = false;
  }

  /** Plays a transmission while it is still being made: each piece begins
   *  where the one before it ends. */
  async stream({ rate, body }) {
    const sources = this.sources = new Set();
    let at = 0, odd = null, last = Promise.resolve();
    for (;;) {
      const { done, value } = await body.read().catch(() => ({ done: true }));
      if (done || this.sources !== sources) break;
      let bytes = value;
      if (odd) { bytes = new Uint8Array(odd.length + value.length); bytes.set(odd); bytes.set(value, odd.length); }
      odd = bytes.length % 2 ? bytes.slice(-1) : null;
      const pcm = new Int16Array(bytes.slice(0, bytes.length - bytes.length % 2).buffer);
      if (!pcm.length) continue;
      const buffer = this.out.createBuffer(1, pcm.length, rate), data = buffer.getChannelData(0);
      for (let i = 0; i < data.length; i++) data[i] = pcm[i] / 32768;
      const source = this.out.createBufferSource();
      source.buffer = buffer;
      source.connect(this.out.destination);
      sources.add(source);
      last = new Promise(r => { source.onended = r; });
      at = Math.max(at, this.out.currentTime + 0.02);
      source.start(at);
      at += buffer.duration;
    }
    if (this.sources !== sources) body.cancel().catch(() => {});
    else await last;
  }

  hush() {
    this.queue.length = 0;
    const playing = this.sources;
    this.sources = null;
    playing?.forEach(s => { try { s.stop(); } catch { /* it had ended */ } });
  }

  setVoices(on) {
    this.voices = on;
    localStorage.setItem('voices', on ? 'on' : 'off');
    if (!on) this.hush();
  }

  close() {
    this.closed = true;
    this.down = false;
    this.hush();
    this.out?.close();
    this.opening?.then(({ stream, ctx }) => { stream.getTracks().forEach(t => t.stop()); ctx.close(); }).catch(() => {});
  }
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
