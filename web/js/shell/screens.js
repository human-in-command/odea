/*
 * Odea v2 — the user's interface, screens.js:
 * Screen loader registry mapping each registered screen id (`screens-pure.js`) to its
 * module entry point (static for boot views, literal dynamic `import()` for deferred
 * secondary views) and screen-level lifecycle helpers.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { $, api, clear, h } from '../core/core.js';
import { POLL_DELAY_MS } from '../core/core-pure.js';
import { isRecentReadingAnswer } from './screens-pure.js';
import { current } from './state.js';
import { BADGE_PATH as DOCUMENTS_BADGE_PATH, badge as badgeDocuments } from '../documents/all-documents-pure.js';
import { tn } from '../i18n/i18n-pure.js';
import { refreshForYou } from '../for-you/for-you.js';
import { loadThreads, refreshThreads } from '../threads/thread-list.js';
import { loadMachineScreen } from '../machines/machines.js';
import { loadSubscriptions } from '../subscriptions/subscriptions.js';
import { measureRenderedView } from '../core/telemetry.js';

const POLL_DELAY = { delayMs: POLL_DELAY_MS };

/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */

/** @typedef {typeof import('../network/network-scene.js')} SceneModule */
/** @typedef {typeof import('../network/network-pure.js')} NetPureModule */
/** @typedef {typeof import('../documents/documents-screen.js')} DocsModule */
/** @typedef {typeof import('../admin/admin-console.js')} AdminModule */
/** @typedef {ReturnType<typeof import('../documents/all-documents.js').mount>} DocumentsView */

/** @type {SceneModule | null} */
let sceneMod = null;
/** @type {NetPureModule | null} */
let netPureMod = null;
/** @type {Promise<SceneModule> | null} */
let sceneP = null;
/** @type {DocsModule | null} */
let docsMod = null;
/** @type {Promise<DocsModule> | null} */
let docsP = null;
/** @type {AdminModule | null} */
let adminMod = null;
/** @type {Promise<AdminModule> | null} */
let adminP = null;
/** @type {DocumentsView | null} */
let documentsView = null;
/** @type {Promise<void> | null} */
let documentsP = null;
/** @type {Parameters<typeof import('../projects/repositories.js').askProject>[0] | undefined} */
let pendingProjectTarget = undefined;
/** @type {ReturnType<NetPureModule['createReading']> | null} */
let networkReading = null;

/**
 * Queues the repository target parsed from `/projects/...` before lazy module load.
 * @param {Parameters<typeof import('../projects/repositories.js').askProject>[0]} target
 */
export function setProjectsTarget(target) {
  pendingProjectTarget = target;
}

/**
 * Lazy-loads the 3D network scene and its pure activity reader.
 * @returns {Promise<SceneModule>}
 */
function loadSceneMod() {
  return sceneP || (sceneP = Promise.all([import('../network/network-scene.js'), import('../network/network-pure.js')]).then(
    ([s, p]) => {
      netPureMod = p;
      networkReading = networkReading || p.createReading();
      return (sceneMod = s);
    },
    (/** @type {unknown} */ e) => { sceneP = null; throw e; },
  ));
}

/**
 * Lazy-loads the thread document layer module.
 * @returns {Promise<DocsModule>}
 */
function loadDocsMod() {
  return docsP || (docsP = import('../documents/documents-screen.js').then(
    (m) => (docsMod = m),
    (/** @type {unknown} */ e) => { docsP = null; throw e; },
  ));
}

/**
 * Lazy-loads the cloisonned platform administration console module.
 * @returns {Promise<AdminModule>}
 */
function loadAdminMod() {
  return adminP || (adminP = import('../admin/admin-console.js').then(
    (m) => (adminMod = m),
    (/** @type {unknown} */ e) => { adminP = null; throw e; },
  ));
}

/**
 * Syncs admin tab and menu entry visibility once the session role is known.
 * @param {{platform_admin?: boolean} | null | undefined} user
 */
export function syncAdminRole(user) {
  if ((user && user.platform_admin !== false) || adminMod || adminP) {
    void loadAdminMod().then((m) => m.syncAdminChrome(user || null)).catch(() => {});
  }
}

export function parkThreadsDocsLayer() {
  if (docsMod) docsMod.parkLayer();
}

/**
 * Updates the open document layer inside the Threads screen.
 * @param {{tid?: number, ref?: unknown} | null | undefined} arg
 */
export function syncThreadsDocsLayer(arg) {
  if (arg?.ref || docsMod || docsP) {
    void loadDocsMod().then((m) => {
      if (current === 'threads') m.updateLayerDocument(arg);
    }).catch(() => {});
  }
}

/**
 * Syncs the 3D network scene state (active, paused, or dialog closed) on view change.
 * @param {string} view
 */
export function syncNetworkScene(view) {
  if (view !== 'reseau' && sceneMod) sceneMod.closeDialogOneForOne();
  if (view === 'reseau') {
    void loadSceneMod().then((m) => {
      if (current === 'reseau') {
        m.resumeScene();
        m.loadBundle3d();
      }
    }).catch(() => {});
  } else if (sceneMod) {
    sceneMod.pauseScene();
  }
}

/**
 * Whether the 3D network scene graph is currently mounted and ready for activity ticks.
 * @returns {boolean}
 */
export function hasNetworkGraph() {
  return !!(sceneMod && sceneMod.graph.G);
}

/**
 * Fetches recent network activity and feeds the 3D scene if mounted.
 * @param {((rev: unknown) => void) | undefined} [onActivityRev]
 */
export async function followNetworkActivity(onActivityRev) {
  if (!hasNetworkGraph() || !netPureMod || !sceneMod) return;
  const reading = netPureMod.prepareReading(networkReading, Date.now());
  /** @type {Reply<'GET /api/v3/ui/recent'>} */
  let r;
  try {
    r = await api('GET', `/api/v3/ui/recent?${reading.params.join('&')}`, undefined, POLL_DELAY);
  } catch (e) { return; }
  // An empty answer is ignored (#2020): the next read starts again from the same point.
  if (!isRecentReadingAnswer(r)) return;
  netPureMod.recordReading(networkReading, r, Date.now());
  if (r.activity_rev !== undefined && onActivityRev) onActivityRev(r.activity_rev);
  sceneMod.networkActivity(r, reading.reprise);
}

/**
 * Updates the Documents tab badge count.
 * @param {number} n
 */
function setBadgeDocuments(n) {
  const tab = $('.nav .tab[data-view="documents"]');
  if (!tab) return;
  let b = $('[data-docs-badge]', tab);
  if (!b) tab.append(b = h('span', { class: 'badge docs-badge', 'data-docs-badge': '' }));
  b.textContent = String(n);
  b.hidden = !n;
  b.title = n ? tn('app.badge_new_for_you', n) : '';
}

/**
 * Refreshes the Documents tab badge count from the server.
 * @returns {Promise<void>}
 */
export async function refreshBadgeDocuments() {
  try {
    setBadgeDocuments(badgeDocuments(await api('GET', DOCUMENTS_BADGE_PATH, undefined, POLL_DELAY)));
  } catch (e) { /* the badge will wait */ }
}

/**
 * @param {boolean} full
 * @param {ReadOptions} [opts]
 */
function loadDocuments(full, opts) {
  const el = $('#view-documents');
  if (!el) return;
  if (!documentsView) {
    if (!documentsP) {
      documentsP = import('../documents/all-documents.js').then((m) => {
        clear(el);
        // lire and envoyer take a path the documents module builds: api() has no route key for it,
        // so their answers stay untyped here; the documents module types them.
        documentsView = m.mount(el, {
          lire: (/** @type {string} */ filePath, /** @type {ReadOptions} */ options) => api('GET', filePath, undefined, options),
          envoyer: (/** @type {string} */ filePath, /** @type {unknown} */ body) => api('POST', filePath, body),
          surComptes: (/** @type {unknown} */ accounts) => setBadgeDocuments(badgeDocuments({ counts: accounts })),
        });
      }, (/** @type {unknown} */ e) => { documentsP = null; throw e; });
    }
    return documentsP;
  }
  return documentsView.relire(full ? undefined : opts);
}

/**
 * @param {ReadOptions} [opts]
 */
function loadProjects(opts) {
  return import('../projects/repositories.js').then((m) => {
    const target = pendingProjectTarget;
    pendingProjectTarget = undefined;
    if (target !== undefined) m.askProject(target);
    return m.loadRepositories(opts);
  });
}

/** @typedef {import('../core/core-pure.js').ReadOptions} ReadOptions */

/**
 * Loader map keyed by registered screen id (`screens-pure.js`).
 * @type {Record<string, (ctx: {full: boolean, opts?: ReadOptions, ready?: unknown}) => unknown>}
 */
export const SCREEN_LOADERS = {
  pourtoi: ({ full, opts, ready }) => refreshForYou(full, opts, ready),
  documents: ({ full, opts }) => loadDocuments(full, opts),
  reseau: ({ opts }) => import('../network/network.js').then((m) => m.loadNetwork(opts)),
  threads: ({ full, opts }) => (full ? loadThreads() : refreshThreads(opts)),
  admin: ({ opts }) => loadAdminMod().then((m) => m.loadAdminConsole(opts)),
  postes: ({ opts }) => loadMachineScreen(opts),
  // the route context carries the read options of api() (or none): typed for the loader
  abonnements: ({ opts }) => loadSubscriptions(/** @type {import('../core/core-pure.js').ReadOptions | undefined} */ (opts)),
  depots: ({ opts }) => loadProjects(opts),
  // The loader table hands its options on untyped: they are the read options of api().
  sessions: ({ full, opts }) => import('../sessions/sessions.js').then((m) => m.loadSessions(full,
    /** @type {import('../core/core-pure.js').ReadOptions|undefined} */ (opts))),
  consommation: ({ full, opts }) => import('../usage/usage.js').then((m) => m.loadUsage(full, opts)),
  personnes: ({ opts }) => import('../people/people.js').then((m) => m.loadPeople(opts)),
  connexions: ({ opts }) => import('../admin/admin.js').then((m) => m.loadLogins(opts)),
};

/**
 * Loads or refreshes a screen by id, recording first-paint telemetry on full navigation.
 * @param {string} view
 * @param {boolean} full
 * @param {ReadOptions} [opts]
 * @param {unknown} [ready]
 */
export function loadScreen(view, full, opts = undefined, ready = undefined) {
  const loader = SCREEN_LOADERS[view];
  if (!loader) return undefined;
  if (!full) return loader({ full, opts, ready });
  return measureRenderedView(view, () => loader({ full, opts, ready }));
}
