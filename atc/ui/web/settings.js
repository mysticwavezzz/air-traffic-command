// Settings that are the same on duty and off duty: sound, and the speech
// models, which are fetched once.

import { api, app, attempt, h } from './core.js';
import { keep, prefs } from './prefs.js';
import { sound } from './radio.js';

/** How the pages outside of a shift look. The displays of a shift stay dark. */
export const looks = () => prefs('look', { theme: 'system', size: '1', side: true });
export function theme() { const l = looks(); document.documentElement.dataset.theme = l.theme; document.documentElement.dataset.size = l.size; }
export function look(k, v) { looks()[k] = v; keep('look'); theme(); }

export const KEYS = [['Space', 'talk while it is held'], ['I', 'talk to the instructor while it is held'], ['Alt+1 to 4', 'another position'], ['H', 'charts, where there are some'], ['T', 'transcript'], ['S', 'strips, or the list of aircraft'], ['M', 'measure on the radar'], ['C', 'surface map or Tower Cab, at ground and tower'], ['D', 'display of the Tower Cab'], ['+ − 0 and arrows', 'zoom, show all of it, move'], ['Alt+↑ ↓ on a strip', 'move it in its bay'], ['Esc', 'deselect, or stop measuring']];

export function soundSettings(quiet = () => {}) {
  const list = kind => h('select', { 'data-key': kind, onchange: e => sound.set(kind, e.target.value) }, h('option', { value: '' }, 'As the system has it'));
  const mics = list('mic'), outs = list('out');
  navigator.mediaDevices?.enumerateDevices().then(ds => {
    for (const [el, kind, k] of [[mics, 'audioinput', 'mic'], [outs, 'audiooutput', 'out']]) el.append(...ds.filter(d => d.kind === kind && d.deviceId && d.deviceId !== 'default').map((d, i) => h('option', { value: d.deviceId, selected: d.deviceId === sound.get(k) }, d.label || `Device ${i + 1}`)));
  }).catch(() => {});
  return [h('h3', 'Sound'), h('div.fields', h('label', 'Microphone', mics), 'setSinkId' in AudioContext.prototype ? h('label', 'Headset or speaker', outs) : h('p.none', 'This browser plays sound where the system does.'),
    h('label', 'Volume of the voices', h('input', { type: 'range', min: 0, max: 100, value: Math.round(sound.get('volume') * 100), oninput: e => sound.set('volume', e.target.value / 100) })),
    h('label', 'Radio', h('input', { type: 'range', min: 0, max: 100, 'data-key': 'station', value: Math.round(sound.get('station') * 100), oninput: e => sound.set('station', e.target.value / 100) })),
    h('label', 'Telephone and ATIS', h('input', { type: 'range', min: 0, max: 100, 'data-key': 'phone', value: Math.round(sound.get('phone') * 100), oninput: e => sound.set('phone', e.target.value / 100) })),
    h('label', 'Instructor', h('input', { type: 'range', min: 0, max: 100, 'data-key': 'instructor', value: Math.round(sound.get('instructor') * 100), oninput: e => sound.set('instructor', e.target.value / 100) })),
    h('label', 'Strength of the radio effect', h('input', { type: 'range', min: 5, max: 100, 'data-key': 'strength', value: Math.round(sound.get('strength') * 100), oninput: e => sound.set('strength', e.target.value / 100) }))),
  h('label.check', h('input', { type: 'checkbox', 'data-key': 'voices', checked: sound.get('voices'), onchange: e => { sound.set('voices', e.target.checked); if (!e.target.checked) quiet(); } }), 'Pilots and controllers can be heard'),
  h('label.check', h('input', { type: 'checkbox', 'data-key': 'effect', checked: sound.get('effect'), onchange: e => sound.set('effect', e.target.checked) }), 'They sound as on a radio; off, the voices are clear')];
}

/** What there is of speech recognition and voices, and the button that
 *  fetches them. stopped tells when nobody looks any more. */
export function speechSetup(stopped) {
  const box = h('div.speech-setup');
  const mb = n => Math.round(n / 1e6).toLocaleString('en-US') + ' MB';
  const draw = async () => {
    const s = await attempt(() => api('speech'));
    if (!s || stopped()) return;
    const v = app.state.voice || {}, need = s.models.filter(m => !m.installed && !m.optional), size = need.reduce((n, m) => n + m.bytes, 0);
    box.replaceChildren(...[h('h2', 'Speech'), h('p', v.loading ? 'Speech is being loaded.' : v.listens && v.speaks ? 'Speech recognition and voices work. Both run on this computer; nothing you say leaves it.' + (need.length ? ` Not all of it is here yet: ${need.map(m => m.title).join('; ')}, ${mb(size)}.` : '')
      : !s.built ? 'This copy of the program was built without speech.' : need.length ? `You talk to pilots with a microphone. For that, the program needs ${need.length === 1 ? 'one speech model' : need.length + ' speech models'}, ${mb(size)} to download, once.` : 'The speech models are here but did not load: ' + (v.why || 'no reason was given') + '.'),
    s.getting ? h('div', h('progress', { max: s.total || 1, value: String(s.got), 'aria-label': 'Download' }), h('p', `${s.model}: ${mb(s.got)} of ${mb(s.total)}`), h('button', { type: 'button', 'data-key': 'stop-speech', onclick: () => attempt(() => api('stop_speech')) }, 'Stop')) : null,
    s.error ? h('p.bad', { role: 'alert' }, `The download did not finish: ${s.error}. What has been downloaded is kept, and the next try goes on from there.`) : null,
    s.built && need.length && !s.getting ? h('button.main', { type: 'button', 'data-key': 'get-speech', onclick: async () => { await attempt(() => api('get_speech')); draw(); } }, s.error ? 'Try again' : 'Download the speech models') : null,
    h('details', h('summary', 'What they are and who made them'), h('ul.list', s.models.map(m => h('li', h('b', m.title), h('span', `${m.credit}. License: ${m.license}. From ${new URL(m.url).host}.`), h('small', m.installed ? 'installed' : m.optional ? 'optional' : mb(m.bytes))))))].filter(Boolean));
    if (s.getting || v.loading) setTimeout(() => { if (!stopped()) draw(); }, 700);
  };
  draw();
  return box;
}
