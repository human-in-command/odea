import { $, $$, api, call, h, inResumption, navigate, reopenApi, replayUncoveredStreamChanges } from './core/core.ts';
import { loadCatalog } from './core/catalog.ts';
import { listenProjectColor, setProjectPalette } from './projects/project-catalog.ts';
import { repoColor, repoSlot, SLOT_COLORS } from './network/network-palette.ts';
import { appEl, busy, current, getAccountKind, POLL_MS, setAccountKind, setBadge,
  switchesAccountKind, setCurrent, setCurrentUser, setDocRef, setPlatformAdmin, setThreadId, threadId } from './shell/state.ts';
import { registerPoll, unregisterPoll } from './core/poll.ts';
import { viewNeedsFastBeat } from './core/poll-pure.ts';
import { setSseAccount, signOutSse, startSse } from './core/sse.ts';
import { accountKeyOfUser } from './core/sse-shared-pure.ts';
import { createGuard, POLL_DELAY_MS, pollZone, resumeTargets, set } from './core/core-pure.ts';
import { setInstanceTimeZone } from './core/formats-pure.ts';
import { startUp } from './shell/startup-pure.ts';
import type { SessionAnswer } from './shell/startup-pure.ts';
import { canonicalPath, innerPath, isWindowFrame, pathFromHash, pathParts } from './core/paths-pure.ts';
import { isSameThreadPath } from './core/anchor-pure.ts';
import { parseGoPath, resolvedPath, resolvePath } from './core/refs-pure.ts';
import { refreshForYou } from './for-you/for-you.ts';
import { armNotification } from './for-you/for-you-alerts.ts';
import { openThread } from './threads/thread-list.ts';
import { followThread, setHuman } from './threads/thread.ts';
import { refFromPath } from './documents/documents-screen-pure.ts';
import { refreshPlans, startPlans } from './plans/plans.ts';
import { followRevisionActivity, startActivity } from './activity/activity.ts';
import { startSuccessorAuto } from './sessions/auto-handoff.ts';
import { startContextFilter, syncContextFilterView } from './core/context-filter.ts';
import { namesHidden, showNames } from './core/names-hidden.ts';
import { startTelemetry } from './core/telemetry.ts';
import { askMachines } from './machines/machines.ts';
import { projectsTarget } from './projects/repositories-pure.ts';
import { noMachine } from './shell/first-day-pure.ts';
import { initLanguage, setLanguageServer } from './i18n/i18n.ts';
import { tp } from './i18n/i18n-pure.ts';
import { forbidOpeningFile } from './attachments/attachments.ts';
import { cutLesMedia } from './attachments/attachments-media.ts';
import { initAuth } from './shell/app-auth.ts';
import { initChrome } from './shell/app-chrome.ts';
import { redirectForAccount, routeOfScreen, viewForPathHead } from './shell/screens-pure.ts';
import { followNetworkActivity, hasNetworkGraph, loadScreen, refreshBadgeDocuments,
  setProjectsTarget, syncAdminRole, syncNetworkScene, syncThreadsDocsLayer, parkThreadsDocsLayer } from './shell/screens.ts';
import './composer/composer.ts';
import './participants/participants.ts';
import './messages/messages.ts';
import type { DomainAccountKind } from '../../tests/front/types/api.generated.js';

setProjectPalette({ colorOf: repoColor, slotCount: SLOT_COLORS.length, slotColor: repoSlot });

type AppUser = { kind?: DomainAccountKind; platform_admin?: boolean; login?: string; email?: string; id?: number | null; user_id?: number | null };

// state.ts keeps current/threadId untyped until shell is typed.
const currentView = (): string | null => current;
const openThreadId = (): number | null => threadId;
const isAdministration = (): boolean => getAccountKind() === 'administration';

let chromeApi: ReturnType<typeof initChrome> | null = null;
const auth = initAuth({
  showApp: (user?: unknown, ready?: unknown) => showApp(user as AppUser | null | undefined, ready),
  stopPolling: () => stopPolling(),
  stopSse: signOutSse,
  closeMenu: () => { if (chromeApi) chromeApi.closeMenu(); },
});

addEventListener('odea:navigation', () => { cutLesMedia(appEl); if (!appEl.hidden) route(); });
addEventListener('popstate', () => { cutLesMedia(appEl); if (!appEl.hidden) route(); });

forbidOpeningFile();

document.addEventListener('click', (ev) => {
  if (ev.defaultPrevented || ev.button !== 0 || ev.metaKey || ev.ctrlKey || ev.shiftKey || ev.altKey) return;
  const target = ev.target as Element;
  const a = (target.closest && target.closest('a[href]')) as HTMLAnchorElement | null;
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

let lastScreen: string | null = null;
async function followRef(ref: ReturnType<typeof parseGoPath>): Promise<void> {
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

function route(ready?: unknown): void {
  const renamed = canonicalPath(location.pathname);
  if (renamed !== null) history.replaceState(null, '', renamed + location.search + location.hash);
  const allowed = redirectForAccount(getAccountKind(), location.pathname);
  if (allowed !== null) history.replaceState(null, '', allowed);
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
  if (namesHidden() && view !== 'reseau') { showNames(); return; }
  if (view === 'depots') setProjectsTarget(projectsTarget(shares.slice(1)));
  if (view === 'postes') askMachines(shares.slice(1), currentView() === 'postes');
  const prevView = currentView();
  const prevThreadId = openThreadId();
  setThreadId(view === 'threads' && /^\d+$/.test(sub || '') ? Number(sub) : null);
  if (prevThreadId !== null && openThreadId() !== prevThreadId) unregisterPoll('thread-delegations');
  setCurrent(view);
  document.documentElement.classList.toggle('frame-window', view === 'threads' && isWindowFrame(location.search));
  syncContextFilterView();
  $$('.tab, .menu-item[data-view]').forEach((t) => t.classList.toggle('on', t.dataset.view === view));
  if (chromeApi) {
    chromeApi.markMore(view);
    chromeApi.closeMore();
  }
  $$('.view').forEach((v) => v.classList.toggle('on', v.id === 'view-' + view));
  const openId = openThreadId();
  const layerRef = view === 'threads' && openId !== null ? refFromPath(shares) : null;
  setDocRef(layerRef && /^d\d+$/.test(layerRef) ? { fil: openId, doc: Number(layerRef.slice(1)) } : null);
  if (view === 'threads') syncThreadsDocsLayer(openId !== null ? { tid: openId, ref: layerRef } : null);
  else parkThreadsDocsLayer();
  syncNetworkScene(view);
  if (view === 'threads' && prevView === 'threads') return openThread({ prevView, prevThreadId });
  loadScreen(view, true, undefined, ready);
  if (ready && view !== 'pourtoi' && !isAdministration()) refreshForYou(undefined, undefined, ready);
}

const PT_POLL_MS = 5000;
const POLL_DELAY = { delayMs: POLL_DELAY_MS };
const viewsGuard = createGuard();
const forYouGuard = createGuard();
const recentsGuard = createGuard();
const versionGuard = createGuard();

function startPolling(): void {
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
    if (currentView() !== 'documents' && !isAdministration()) refreshBadgeDocuments();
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
    when: () => !appEl.hidden && !isAdministration(),
  });
}

function updateServiceWorker(): Promise<ServiceWorkerRegistration | null> {
  if (!('serviceWorker' in navigator)) return Promise.resolve(null);
  return navigator.serviceWorker.getRegistration()
    .then((reg) => (reg ? reg.update().then(() => reg) : null))
    .catch(() => null);
}

async function reloadWithFreshWorker(): Promise<void> {
  try {
    const reg = await updateServiceWorker();
    const pending = reg && (reg.installing || reg.waiting);
    if (pending && pending.state !== 'activated' && pending.state !== 'redundant') {
      await new Promise((resolve: (value?: unknown) => void) => {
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

let viewVersion: string | null = null;
async function verifyVersion(): Promise<void> {
  let v: string;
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

async function followMessages(): Promise<void> {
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

function stopPolling(): void {
  unregisterPoll('thread-delegations');
  unregisterPoll('views-fast');
  unregisterPoll('views');
  unregisterPoll('for-you');
}

const RESUME_COVERED_KEYS = ['pourtoi', 'fil', 'liste', 'sessions', 'consommation', 'reseau'];

function backFromDowntime(): void {
  const shown = currentView();
  if (isAdministration()) {
    if (shown && !busy($('#view-' + shown))) loadScreen(shown, false);
    return;
  }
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

function applyRole(user: AppUser | null | undefined): void {
  setPlatformAdmin(!user || user.platform_admin !== false);
  setCurrentUser(user || null);
  setAccountKind(user?.kind || 'person');
  appEl.classList.toggle('administration-account', isAdministration());
  setHuman(user && user.login);
  syncAdminRole(user);
  setSseAccount(user);
}

async function refreshBadge(): Promise<void> {
  if (isAdministration()) return;
  try {
    const p = await api('GET', '/api/v3/admin/enrollments?limit=1', undefined, POLL_DELAY);
    setBadge(p.total);
  } catch (e) {}
}

addEventListener('odea:lang', () => {
  const view = currentView();
  if (!appEl.hidden && view) loadScreen(view, true);
});

function showApp(user?: AppUser | null, ready?: unknown): void {
  reopenApi();
  if (accountKeyOfUser(user) !== null) { openApp(user, ready); return; }
  call('GET', '/api/v3/ui/session').then((s) => {
    if (s.timezone) setInstanceTimeZone(s.timezone);
    openApp(s.user || user, ready);
  }, () => openApp(user, ready));
}

function openApp(user: AppUser | null | undefined, ready: unknown): void {
  if (user && switchesAccountKind(user.kind || 'person')) { location.assign('/'); return; }
  if (user) applyRole(user);
  verifyVersion();
  auth.lock.hidden = true;
  appEl.hidden = false;
  route(ready);
  startPolling();
  if (!isAdministration()) startWork();
}

function startWork(): void {
  void loadCatalog();
  listenProjectColor();
  refreshBadge();
  if (currentView() !== 'documents') refreshBadgeDocuments();
  startPlans();
  startActivity();
  startSuccessorAuto();
  startContextFilter();
  startTelemetry();
  followMachines();
  startSse();
  armNotification();
}

function followMachines(): void {
  registerPoll('machines', () => { readMachines(); }, {
    intervalMs: 60000,
    sse: 'keep',
    respectHidden: true,
    when: () => !appEl.hidden,
  });
  readMachines();
}

async function readMachines(): Promise<void> {
  let d;
  try { d = await api('GET', '/api/v3/machines', undefined, POLL_DELAY); } catch (e) { return; }
  const without = noMachine(d);
  appEl.classList.toggle('without-machine', without);
  if (!without) unregisterPoll('machines');
}

function invitationCode(): string | null {
  const m = /^#invitation(?:=([^&]*))?$/.exec(location.hash || '');
  if (!m) return null;
  history.replaceState(null, '', location.pathname + location.search);
  return decodeURIComponent(m[1] || '');
}

const bootWatch = () => (window as unknown as { odeaBoot?: { failed(): void; started(): void } }).odeaBoot;

function bootDone(): void {
  $('#boot')?.remove();
  bootWatch()?.started();
}

type StartAnswer = SessionAnswer & {
  user?: AppUser;
  lang?: string;
  timezone?: string;
  passkeys?: unknown;
  login_required?: boolean;
  setup_required?: boolean;
  code_defined?: boolean;
  locked_for_s?: number;
};

async function start(): Promise<void> {
  await initLanguage();
  chromeApi = initChrome({
    lock: auth.lock,
    onGuestArrival: (code: string, connected: null) => arrival(code, connected),
  });
  $$('.tab[data-view], .menu-item[data-view]').forEach((t) => t.addEventListener('click', () => {
    navigate('/' + routeOfScreen(t.dataset.view));
  }));
  const converti = pathFromHash(location.hash);
  if (converti !== null && location.pathname === '/') history.replaceState(null, '', converti);
  const invitationData = invitationCode();
  const openingLink = auth.openAccessLink();
  let s: StartAnswer;
  try {
    s = await startUp(() => call('GET', '/api/v3/ui/session'),
      () => call('GET', '/api/v3/ui/for-you'),
      invitationData === null && !openingLink ? (answer, ready) => {
        const a = answer as StartAnswer;
        const launch = () => showApp(a.user, ready);
        if (a.lang) void setLanguageServer(a.lang).then(launch, launch);
        else launch();
      } : null) as StartAnswer;
  } catch (e) {
    bootDone();
    auth.lock.hidden = false;
    auth.setLockMsg((e as { body: { why?: string } }).body.why || tp('lock.unreachable'), true);
    return;
  }
  // Keep #boot until people.js mounts for invitations so the page does not flash blank.
  if (invitationData === null) bootDone();
  if (s.lang) await setLanguageServer(s.lang);
  if (s.timezone) setInstanceTimeZone(s.timezone);
  auth.showPasskey(s.passkeys);
  auth.showLogin(s.login_required);
  if (invitationData !== null) {
    if (s.authenticated) applyRole(s.user);
    arrival(invitationData, s.authenticated ? s.user : null);
    return;
  }
  if (s.authenticated || openingLink) return;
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

function arrival(code: string, connected: AppUser | null | undefined): void {
  void import('./people/people.ts').then((m) => {
    bootDone();
    // Hide lock only after people.js loads so the page is never left blank.
    auth.lock.hidden = true;
    appEl.hidden = true;
    m.openInvitation(code, connected, (r: { new_user?: boolean }) => {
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
