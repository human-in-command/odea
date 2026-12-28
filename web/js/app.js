
import { $, $$, api, call, h, inResumption, navigate, reopenApi, replayUncoveredStreamChanges } from './core/core.ts';
import { loadCatalog } from './core/catalog.ts';
import { listenProjectColor, setProjectPalette } from './projects/project-catalog.ts';
import { repoColor, repoSlot, SLOT_COLORS } from './network/network-palette.js';
import { appEl, busy, current, isPlatformAdmin, POLL_MS, setBadge,
  setCurrent, setCurrentUser, setDocRef, setPlatformAdmin, setThreadId, threadId } from './shell/state.js';
import { registerPoll, unregisterPoll } from './core/poll.ts';
import { viewNeedsFastBeat } from './core/poll-pure.ts';
import { startSse, stopSse } from './core/sse.ts';
import { createGuard, POLL_DELAY_MS, pollZone, resumeTargets, set } from './core/core-pure.ts';
import { setInstanceTimeZone } from './core/formats-pure.ts';
import { startUp } from './shell/startup-pure.js';
import { canonicalPath, innerPath, isWindowFrame, pathFromHash, pathParts } from './core/paths-pure.ts';
import { isSameThreadPath } from './core/anchor-pure.ts';
import { parseGoPath, resolvedPath, resolvePath } from './core/refs-pure.ts';
import { refreshForYou } from './for-you/for-you.js';
import { armNotification } from './for-you/for-you-alerts.js';
import { openThread } from './threads/thread-list.js';
import { followThread, setHuman } from './threads/thread.js';
import { refFromPath } from './documents/documents-screen-pure.ts';
import { refreshPlans, startPlans } from './plans/plans.ts';
import { followRevisionActivity, startActivity } from './activity/activity.ts';
import { startSuccessorAuto } from './sessions/auto-handoff.ts';
import { startContextFilter, syncContextFilterView } from './core/context-filter.ts';
import { startTelemetry } from './core/telemetry.ts';
import { askMachines } from './machines/machines.ts';
import { projectsTarget } from './projects/repositories-pure.ts';
import { noMachine } from './shell/first-day-pure.js';
import { setLanguageServer } from './i18n/i18n.js';
import { tp } from './i18n/i18n-pure.js';
import { forbidOpeningFile } from './attachments/attachments.js';
import { cutLesMedia } from './attachments/attachments-media.js';
import { initAuth } from './shell/app-auth.js';
import { initChrome } from './shell/app-chrome.js';
import { routeOfScreen, viewForPathHead } from './shell/screens-pure.js';
import { followNetworkActivity, hasNetworkGraph, loadScreen, refreshBadgeDocuments,
  setProjectsTarget, syncAdminRole, syncNetworkScene, syncThreadsDocsLayer, parkThreadsDocsLayer } from './shell/screens.js';
import './composer/composer.js';
import './participants/participants.ts';
import './messages/messages.js';

setProjectPalette({ colorOf: repoColor, slotCount: SLOT_COLORS.length, slotColor: repoSlot });

/** @typedef {{ platform_admin?: boolean, login?: string }} AppUser */

// state.js keeps current/threadId untyped until shell is typed.
/** @returns {string | null} */
const currentView = () => /** @type {string | null} */ (current);
/** @returns {number | null} */
const openThreadId = () => /** @type {number | null} */ (threadId);

/** @type {ReturnType<typeof initChrome>} */
let chromeApi;
const auth = initAuth({
  showApp: (/** @type {AppUser | null} */ user, /** @type {unknown} */ ready) => showApp(user, ready),
  stopPolling: () => stopPolling(),
  stopSse,
  closeMenu: () => { if (chromeApi) chromeApi.closeMenu(); },
});
chromeApi = initChrome({
  lock: auth.lock,
  onGuestArrival: (/** @type {string} */ code, /** @type {AppUser | null} */ connected) => arrival(code, connected),
});

$$('.tab[data-view], .menu-item[data-view]').forEach((t) => t.addEventListener('click', () => {
  navigate('/' + routeOfScreen(t.dataset.view));
}));

addEventListener('odea:navigation', () => { cutLesMedia(appEl); if (!appEl.hidden) route(); });
addEventListener('popstate', () => { cutLesMedia(appEl); if (!appEl.hidden) route(); });

forbidOpeningFile();

document.addEventListener('click', (ev) => {
  if (ev.defaultPrevented || ev.button !== 0 || ev.metaKey || ev.ctrlKey || ev.shiftKey || ev.altKey) return;
  const target = /** @type {Element} */ (ev.target);
  const a = /** @type {HTMLAnchorElement|null} */ (target.closest && target.closest('a[href]'));
  if (!a || (a.target && a.target !== '_self') || a.hasAttribute('download')) return;
  const filePath = innerPath(a.href, location.origin);
  if (filePath === null) return;
  ev.preventDefault();
  // Same-thread link: navigate() would be a no-op, so reveal the latest message.
  if (isSameThreadPath(location.pathname + location.search + location.hash, filePath)) {
    dispatchEvent(new Event('odea:thread-reveal'));
    return;
  }
  navigate(filePath);
});

/** @type {string | null} */
let lastScreen = null;
/** @param {ReturnType<typeof parseGoPath>} ref */
async function followRef(ref) {
  const lost = () => {
    navigate(lastScreen || '/', true);
    const note = h('div', { class: 'copy-notice refus', role: 'status', text: tp('ref.not_found') });
    document.body.appendChild(note);
    setTimeout(() => note.remove(), 3500);
  };
  if (!ref) { lost(); return; }
  try {
    const r = await api('GET', resolvePath(ref.kind, ref.id));
    const tid = r && Number(r.thread_id);
    if (tid > 0) navigate(resolvedPath(ref.kind, ref.id, tid), true); else lost();
  } catch (e) { lost(); }
}

/** @param {unknown} [ready] */
function route(ready) {
  const renamed = canonicalPath(location.pathname);
  if (renamed !== null) history.replaceState(null, '', renamed + location.search + location.hash);
  const shares = pathParts(location.pathname);
  const [head, sub] = shares;
  if (head === 'go') { followRef(parseGoPath(location.pathname)); return; }
  if (head === 'document') {
    const validDoc = /^\d+$/.test(shares[1] || '') && /^\d+$/.test(shares[2] || '');
    const opened = validDoc ? { fil: Number(shares[1]), doc: Number(shares[2]) } : null;
    setDocRef(opened);
    navigate(opened ? `/threads/${opened.fil}/doc/d${opened.doc}` : '/threads', true);
    return;
  }
  lastScreen = location.pathname + location.search + location.hash;
  const view = viewForPathHead(head);
  if (view === 'depots') setProjectsTarget(projectsTarget(shares.slice(1)));
  if (view === 'postes') askMachines(shares.slice(1), currentView() === 'postes');
  const prevView = currentView();
  const prevThreadId = openThreadId();
  setThreadId(view === 'threads' && /^\d+$/.test(sub || '') ? Number(sub) : null);
  setCurrent(view);
  document.documentElement.classList.toggle('frame-window', view === 'threads' && isWindowFrame(location.search));
  syncContextFilterView();
  $$('.tab, .menu-item[data-view]').forEach((t) => t.classList.toggle('on', t.dataset.view === view));
  chromeApi.markMore(view);
  chromeApi.closeMore();
  $$('.view').forEach((v) => v.classList.toggle('on', v.id === 'view-' + view));
  const openId = openThreadId();
  const layerRef = view === 'threads' && openId !== null ? refFromPath(shares) : null;
  setDocRef(layerRef && /^d\d+$/.test(layerRef) ? { fil: openId, doc: Number(layerRef.slice(1)) } : null);
  if (view === 'threads') syncThreadsDocsLayer(openId !== null ? { tid: openId, ref: layerRef } : null);
  else parkThreadsDocsLayer();
  syncNetworkScene(view);
  if (view === 'threads' && prevView === 'threads') return openThread({ prevView, prevThreadId });
  loadScreen(view, true, undefined, ready);
  if (ready && view !== 'pourtoi') refreshForYou(undefined, undefined, ready);
}

const PT_POLL_MS = 5000;
const POLL_DELAY = { delayMs: POLL_DELAY_MS };
const viewsGuard = createGuard();
const forYouGuard = createGuard();
const recentsGuard = createGuard();
const versionGuard = createGuard();

function startPolling() {
  stopPolling();
  const beatView = () => {
    const view = currentView();
    if (view === 'pourtoi' || view === null) return;
    const el = $('#view-' + view);
    const zone = pollZone(view);
    if (busy(zone ? $(zone, el) || el : el)) return;
    viewsGuard.passer(() => loadScreen(view, false, POLL_DELAY));
  };
  registerPoll('views', () => {
    refreshBadge();
    if (currentView() !== 'documents') refreshBadgeDocuments();
    beatView();
  }, {
    intervalMs: POLL_MS,
    sse: 'slow',
    respectHidden: true,
    respectResuming: true,
    when: () => !appEl.hidden,
  });
  registerPoll('views-fast', beatView, {
    intervalMs: POLL_MS,
    sse: 'keep',
    respectHidden: true,
    respectResuming: true,
    when: () => !appEl.hidden && viewNeedsFastBeat(String(currentView())),
  });
  registerPoll('for-you', () => {
    forYouGuard.passer(set(() => refreshForYou(undefined, POLL_DELAY),
      () => followThread()));
  }, {
    intervalMs: PT_POLL_MS,
    sse: 'slow',
    sseIntervalMs: 120000,
    respectHidden: true,
    respectResuming: true,
    when: () => !appEl.hidden,
  });
}

function updateServiceWorker() {
  if (!('serviceWorker' in navigator)) return Promise.resolve(null);
  return navigator.serviceWorker.getRegistration()
    .then((reg) => (reg ? reg.update().then(() => reg) : null))
    .catch(() => null);
}

async function reloadWithFreshWorker() {
  try {
    const reg = await updateServiceWorker();
    const pending = reg && (reg.installing || reg.waiting);
    if (pending && pending.state !== 'activated' && pending.state !== 'redundant') {
      await new Promise((/** @type {(value?: unknown) => void} */ resolve) => {
        const timer = setTimeout(resolve, 2500);
        pending.addEventListener('statechange', () => {
          if (pending.state === 'activated' || pending.state === 'redundant') {
            clearTimeout(timer);
            resolve();
          }
        });
      });
    }
  } catch (e) { /* SW update is best-effort; still reload */ }
  location.reload();
}

/** @type {string | null} */
let viewVersion = null;
async function verifyVersion() {
  let v;
  try { v = (await api('GET', '/api/v3/ui/version', undefined, POLL_DELAY)).version; } catch (e) { return; }
  if (viewVersion === null) { viewVersion = v; return; }
  if (v !== viewVersion && !$('#bandeau-version')) {
    updateServiceWorker();
    document.body.appendChild(h('div', { id: 'bandeau-version', class: 'version-banner', role: 'status' },
      tp('app.new_ui_version'),
      h('button', { class: 'btn small primary', type: 'button', text: tp('app.reload'),
        onclick: () => reloadWithFreshWorker() })));
  }
}
registerPoll('version', () => { versionGuard.passer(verifyVersion); }, {
  intervalMs: 60000,
  sse: 'keep',
  respectHidden: true,
  respectResuming: true,
});

async function followMessages() {
  if (currentView() !== 'reseau' || !hasNetworkGraph() || document.hidden || appEl.hidden || inResumption()) return;
  await followNetworkActivity(followRevisionActivity);
}
registerPoll('network-recent', () => { recentsGuard.passer(followMessages); }, {
  intervalMs: 2000,
  sse: 'keep',
  respectHidden: true,
  respectResuming: true,
  when: () => currentView() === 'reseau' && hasNetworkGraph() && !appEl.hidden,
});

function stopPolling() {
  unregisterPoll('views-fast');
  unregisterPoll('views');
  unregisterPoll('for-you');
}

const RESUME_COVERED_KEYS = ['pourtoi', 'fil', 'liste', 'sessions', 'consommation', 'reseau'];

function backFromDowntime() {
  // A closed stream (sleeping tab) or a missed frame is caught up from here (#2544, #2708).
  startSse();
  refreshForYou();
  refreshPlans();
  const view = currentView();
  if (!view) {
    replayUncoveredStreamChanges(RESUME_COVERED_KEYS);
    return;
  }
  const { openThread, screen } = resumeTargets(view);
  if (openThread) followThread(false, { catchUp: true });
  if (screen && !busy($('#view-' + view))) {
    refreshBadge();
    loadScreen(view, false);
  }
  replayUncoveredStreamChanges(RESUME_COVERED_KEYS);
}

window.addEventListener('odea:reprise', () => {
  if (appEl.hidden) return;
  verifyVersion();
  backFromDowntime();
});

document.addEventListener('visibilitychange', () => {
  if (document.hidden || appEl.hidden) return;
  backFromDowntime();
});

/** @param {AppUser | null | undefined} user */
function applyRole(user) {
  setPlatformAdmin(!user || user.platform_admin !== false);
  setCurrentUser(user || null);
  setHuman(user && user.login);
  syncAdminRole(user);
}

async function refreshBadge() {
  if (!isPlatformAdmin()) return;
  try {
    const p = await api('GET', '/api/v3/admin/enrollments?limit=1', undefined, POLL_DELAY);
    setBadge(p.total);
  } catch (e) {}
}

addEventListener('odea:lang', () => {
  const view = currentView();
  if (!appEl.hidden && view) loadScreen(view, true);
});

/**
 * @param {AppUser | null | undefined} user
 * @param {unknown} [ready]
 */
function showApp(user, ready) {
  reopenApi();
  void loadCatalog();
  listenProjectColor();
  if (user) applyRole(user);
  else call('GET', '/api/v3/ui/session').then((s) => { if (s.timezone) setInstanceTimeZone(s.timezone); applyRole(s.user); refreshBadge(); }, () => {});
  verifyVersion();
  auth.lock.hidden = true;
  appEl.hidden = false;
  route(ready);
  refreshBadge();
  if (currentView() !== 'documents') refreshBadgeDocuments();
  startPlans();
  startActivity();
  startSuccessorAuto();
  startContextFilter();
  startTelemetry();
  followMachines();
  startPolling();
  startSse();
  armNotification();
}

function followMachines() {
  registerPoll('machines', () => { readMachines(); }, {
    intervalMs: 60000,
    sse: 'keep',
    respectHidden: true,
    when: () => !appEl.hidden,
  });
  readMachines();
}

async function readMachines() {
  let d;
  try { d = await api('GET', '/api/v3/machines', undefined, POLL_DELAY); } catch (e) { return; }
  const without = noMachine(d);
  appEl.classList.toggle('without-machine', without);
  if (!without) unregisterPoll('machines');
}

function invitationCode() {
  const m = /^#invitation(?:=([^&]*))?$/.exec(location.hash || '');
  if (!m) return null;
  history.replaceState(null, '', location.pathname + location.search);
  return decodeURIComponent(m[1] || '');
}

const bootWatch = () => /** @type {{ odeaBoot?: { failed(): void, started(): void } }} */ (
  /** @type {unknown} */ (window)).odeaBoot;

function bootDone() {
  $('#boot')?.remove();
  bootWatch()?.started();
}

/**
 * @typedef {import('./shell/startup-pure.js').SessionAnswer & {user?: any, lang?: string,
 *   timezone?: string, passkeys?: any, login_required?: boolean, setup_required?: boolean,
 *   code_defined?: boolean, locked_for_s?: number}} StartAnswer
 */

async function start() {
  const converti = pathFromHash(location.hash);
  if (converti !== null && location.pathname === '/') history.replaceState(null, '', converti);
  const invitationData = invitationCode();
  /** @type {StartAnswer} */
  let s;
  try {
    s = await startUp(() => call('GET', '/api/v3/ui/session'),
      () => call('GET', '/api/v3/ui/for-you'),
      invitationData === null ? (answer, ready) => showApp(/** @type {StartAnswer} */ (answer).user, ready) : null);
  } catch (e) {
    bootDone();
    auth.lock.hidden = false;
    auth.setLockMsg(e.body.why || tp('lock.unreachable'), true);
    return;
  }
  // Keep #boot until people.js mounts for invitations so the page does not flash blank.
  if (invitationData === null) bootDone();
  if (s.lang) setLanguageServer(s.lang);
  if (s.timezone) setInstanceTimeZone(s.timezone);
  auth.showPasskey(s.passkeys);
  if (!s.authenticated) auth.showLogin(s.login_required);
  if (invitationData !== null) {
    if (s.authenticated) applyRole(s.user);
    arrival(invitationData, s.authenticated ? s.user : null);
    return;
  }
  if (s.authenticated) return;
  if (s.setup_required) {
    auth.showSetup();
    return;
  }
  auth.showLock('');
  if (!s.code_defined) {
    auth.setLockMsg(tp('lock.no_code_defined', { cmd: 'odea-server --set-ui-code' }), true);
  } else if (s.locked_for_s) {
    auth.countdown(s.locked_for_s);
  } else {
    auth.setLockMsg(tp('lock.enter_code'));
  }
}

/**
 * @param {string} code
 * @param {AppUser | null} connected
 */
function arrival(code, connected) {
  void import('./people/people.ts').then((m) => {
    bootDone();
    // Hide lock only after people.js loads so the page is never left blank.
    auth.lock.hidden = true;
    appEl.hidden = true;
    m.openInvitation(code, connected, (/** @type {{ new_user?: boolean }} */ r) => {
      navigate('/people');
      showApp(r.new_user ? { platform_admin: false } : null);
    }, () => { if (connected) showApp(connected); else auth.showLock(tp('lock.enter_code')); });
  }, (e) => {
    if (!$('#boot')) throw e; // Past startup: do not trigger boot-failure reload.
    // Restore #invitation= stripped by invitationCode() before bootWatch reloads.
    history.replaceState(null, '', '#invitation=' + encodeURIComponent(code));
    bootWatch()?.failed();
  });
}

start();
