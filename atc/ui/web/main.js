// Shows the page that the address names. The browser's back button works
// because every page has its own address.

import { api, app, attempt, follow, h } from './core.js';
import { Desk } from './work.js';
import { Office, Start } from './office.js';
import { Room } from './teach.js';
import { ChartPage } from './charts.js';
import { loadPrefs, prefs } from './prefs.js';
import { theme } from './settings.js';

const root = document.getElementById('app');
let page = null, at = '';

// The facility changes when a shift at another one begins or ends.
let loading = false;
function moved() {
  const at = app.state.shift?.facility;
  if (!at || at === app.field.id) return false;
  if (!loading) {
    loading = true;
    attempt(() => api('facility')).then(f => { loading = false; if (f) { app.field = f; show(); } });
  }
  return true;
}

function show() {
  if (moved()) return;
  const s = app.state, path = location.hash.replace(/^#\//, '').split('/').map(decodeURIComponent);
  let want;
  if (!s.save) want = ['start'];
  else if (path[0] === 'chart' && path[2]) want = path.slice(0, 3);
  else if (path[0] === 'class' && s.lesson && !s.shift) want = ['class'];
  else if (path[0] === 'window' && s.shift && app.field.positions.some(p => p.id === path[1])) want = path.slice(0, 4);
  else if (path[0] === 'work' && s.shift && app.field.positions.some(p => p.id === path[1] && (p.kind !== 'center' || app.field.airspace?.enroute))) want = path.slice(0, 2);
  else if (path[0] === 'cab' && s.shift && app.field.positions.some(p => p.id === path[1] && (p.kind === 'ground' || p.kind === 'tower')) && !app.field.airspace?.enroute) want = path.slice(0, 2);
  else if (s.shift && path[0] !== 'office') want = ['work', s.shift.positions.find(p => p.mine && !p.into)?.id || s.shift.positions.find(p => p.open)?.id || 'RIC_TWR'];
  else want = ['office', ...(path[0] === 'office' && path[1] ? path.slice(1) : ['home'])];
  // Whoever left the displays at the Tower Cab comes back to it.
  if (want[0] === 'work' && !(path[0] === 'work' && path[1]) && prefs('all', {}).cab && ['ground', 'tower'].includes(app.field.positions.find(p => p.id === want[1])?.kind)) want[0] = 'cab';
  const key = want.join('/');
  if (key === at) return;
  at = key;
  if (location.hash !== '#/' + key) history.replaceState(null, '', '#/' + key);
  if (want[0] === 'office' && page instanceof Office) return page.go(want[1], want[2]);
  page?.close();
  page = null;
  root.className = want[0] === 'window' || want[0] === 'chart' || want[0] === 'cab' ? 'work' : want[0];
  document.body.className = ['office', 'start', 'class'].includes(want[0]) ? 'off' : 'on';
  if (want[0] === 'work' || want[0] === 'window' || want[0] === 'cab') {
    page = new Desk(root, want[1], want[0] === 'window' ? want[2] : undefined, want[0] === 'cab' || want[2] === 'cab' || want[3] === 'cab');
    document.title = page.pos.name + (page.cab ? ' Tower Cab' : '') + ' - Air Traffic Command';
  } else if (want[0] === 'office') {
    page = new Office(root, want[1], want[2]);
    document.title = 'Air Traffic Command';
  } else if (want[0] === 'class') {
    page = new Room(root);
    document.title = 'Classroom - Air Traffic Command';
  } else if (want[0] === 'chart') page = new ChartPage(root, want[1], want[2]);
  else page = new Start(root);
}

app.listeners.add(show);
addEventListener('hashchange', show);

const field = await attempt(() => api('facility'));
if (field) {
  app.field = field;
  await loadPrefs();
  theme();
  follow();
} else root.replaceChildren(h('p.wait', 'The program does not answer. Start it again and open the address it prints.'));
