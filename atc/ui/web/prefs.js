// How the displays were left: ranges, maps, windows. The program keeps it,
// because the address of the pages is another one every time it is started.

import { api } from './core.js';

let all = {};
const waiting = new Map();

export async function loadPrefs() { try { all = await api('prefs'); } catch { all = {}; } }

/** The preferences under a key, with defaults for what is not set. */
export function prefs(key, defaults) { return all[key] = { ...structuredClone(defaults), ...all[key] }; }

/** Keeps what is under a key now, once nothing has changed for a moment. */
export function keep(key) {
  clearTimeout(waiting.get(key));
  waiting.set(key, setTimeout(() => api('prefer', { key, value: all[key] }).catch(() => {}), 600));
}

export function forget(key) {
  clearTimeout(waiting.get(key));
  delete all[key];
  return api('prefer', { key, value: null }).catch(() => {});
}
