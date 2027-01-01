import { $, api, clear, h } from '../core/core.ts';
import { POLL_DELAY_MS } from '../core/core-pure.ts';
import { isRecentReadingAnswer } from './screens-pure.ts';
import { current } from './state.ts';
import { BADGE_PATH as DOCUMENTS_BADGE_PATH, badge as badgeDocuments } from '../documents/all-documents-pure.ts';
import { tn } from '../i18n/i18n-pure.ts';
import { refreshForYou } from '../for-you/for-you.ts';
import { loadThreads, refreshThreads } from '../threads/thread-list.ts';
import { loadMachineScreen } from '../machines/machines.ts';
import { loadSubscriptions } from '../subscriptions/subscriptions.ts';
import { measureRenderedView } from '../core/telemetry.ts';
import type { ReadOptions } from '../core/core-pure.ts';
import type { Reply, Routes } from '../../../tests/front/types/api.generated.js';

const POLL_DELAY = { delayMs: POLL_DELAY_MS };

type SceneModule = typeof import('../network/network-scene.ts');
type NetPureModule = typeof import('../network/network-pure.ts');
type DocsModule = typeof import('../documents/documents-screen.ts');
type AdminModule = typeof import('../admin/admin-console.ts');
type DocumentsView = ReturnType<typeof import('../documents/all-documents.ts').mount>;

let sceneMod: SceneModule | null = null;
let netPureMod: NetPureModule | null = null;
let sceneP: Promise<SceneModule> | null = null;
let docsMod: DocsModule | null = null;
let docsP: Promise<DocsModule> | null = null;
let adminMod: AdminModule | null = null;
let adminP: Promise<AdminModule> | null = null;
let documentsView: DocumentsView | null = null;
let documentsP: Promise<void> | null = null;
let pendingProjectTarget: Parameters<typeof import('../projects/repositories.ts').askProject>[0] | undefined = undefined;
let networkReading: ReturnType<NetPureModule['createReading']> | null = null;

export function setProjectsTarget(target: Parameters<typeof import('../projects/repositories.ts').askProject>[0]): void {
  pendingProjectTarget = target;
}

function loadSceneMod(): Promise<SceneModule> {
  return sceneP || (sceneP = Promise.all([import('../network/network-scene.ts'), import('../network/network-pure.ts')]).then(
    ([s, p]) => {
      netPureMod = p;
      networkReading = networkReading || p.createReading();
      return (sceneMod = s);
    },
    (e: unknown) => { sceneP = null; throw e; },
  ));
}

function loadDocsMod(): Promise<DocsModule> {
  return docsP || (docsP = import('../documents/documents-screen.ts').then(
    (m) => (docsMod = m),
    (e: unknown) => { docsP = null; throw e; },
  ));
}

function loadAdminMod(): Promise<AdminModule> {
  return adminP || (adminP = import('../admin/admin-console.ts').then(
    (m) => (adminMod = m),
    (e: unknown) => { adminP = null; throw e; },
  ));
}

export function syncAdminRole(user: { platform_admin?: boolean; kind?: string } | null | undefined): void {
  if ((user && (user.platform_admin !== false || user.kind === 'administration')) || adminMod || adminP) {
    void loadAdminMod().then((m) => m.syncAdminChrome(user || null)).catch(() => {});
  }
}

export function parkThreadsDocsLayer(): void {
  if (docsMod) docsMod.parkLayer();
}

export function syncThreadsDocsLayer(arg: { tid?: number; ref?: unknown } | null | undefined): void {
  if (arg?.ref || docsMod || docsP) {
    void loadDocsMod().then((m) => {
      if (current === 'threads') m.updateLayerDocument(arg);
    }).catch(() => {});
  }
}

export function syncNetworkScene(view: string): void {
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

export function hasNetworkGraph(): boolean {
  return !!(sceneMod && sceneMod.graph.G);
}

export async function followNetworkActivity(onActivityRev?: (rev: unknown) => void): Promise<void> {
  if (!hasNetworkGraph() || !netPureMod || !sceneMod) return;
  const reading = netPureMod.prepareReading(networkReading, Date.now());
  let r: Reply<'GET /api/v3/ui/recent' & keyof Routes>;
  try {
    r = await api('GET', `/api/v3/ui/recent?${reading.params.join('&')}`, undefined, POLL_DELAY);
  } catch (e) { return; }
  // An empty answer is ignored (#2020): the next read starts again from the same point.
  if (!isRecentReadingAnswer(r)) return;
  netPureMod.recordReading(networkReading, r, Date.now());
  if (r.activity_rev !== undefined && onActivityRev) onActivityRev(r.activity_rev);
  sceneMod.networkActivity(r, reading.reprise);
}

function setBadgeDocuments(n: number): void {
  const tab = $('.nav .tab[data-view="documents"]');
  if (!tab) return;
  let b = $('[data-docs-badge]', tab);
  if (!b) tab.append(b = h('span', { class: 'badge docs-badge', 'data-docs-badge': '' }));
  b.textContent = String(n);
  b.hidden = !n;
  b.title = n ? tn('app.badge_new_for_you', n) : '';
}

export async function refreshBadgeDocuments(): Promise<void> {
  try {
    setBadgeDocuments(badgeDocuments(await api('GET', DOCUMENTS_BADGE_PATH, undefined, POLL_DELAY)));
  } catch (e) {}
}

function loadDocuments(full: boolean, opts?: ReadOptions) {
  const el = $('#view-documents');
  if (!el) return;
  if (!documentsView) {
    if (!documentsP) {
      documentsP = import('../documents/all-documents.ts').then((m) => {
        clear(el);
        // lire and envoyer take a path the documents module builds: api() has no route key for it,
        // so their answers stay untyped here; the documents module types them.
        documentsView = m.mount(el, {
          read: (filePath: string, options?: unknown) => api('GET', filePath, undefined, options as ReadOptions | undefined),
          send: (filePath: string, body: unknown) => api('POST', filePath, body),
          onAccounts: (accounts: unknown) => setBadgeDocuments(badgeDocuments({ counts: accounts })),
        });
      }, (e: unknown) => { documentsP = null; throw e; });
    }
    return documentsP;
  }
  return documentsView.relire(full ? undefined : opts);
}

function loadProjects(opts?: ReadOptions) {
  return import('../projects/repositories.ts').then((m) => {
    const target = pendingProjectTarget;
    pendingProjectTarget = undefined;
    if (target !== undefined) m.askProject(target);
    return m.loadRepositories(opts);
  });
}

export const SCREEN_LOADERS: Record<string, (ctx: { full: boolean; opts?: ReadOptions; ready?: unknown }) => unknown> = {
  pourtoi: ({ full, opts, ready }) => refreshForYou(full, opts, ready),
  documents: ({ full, opts }) => loadDocuments(full, opts),
  reseau: ({ opts }) => import('../network/network.ts').then((m) => m.loadNetwork(opts)),
  threads: ({ full, opts }) => (full ? loadThreads() : refreshThreads(opts)),
  admin: ({ opts }) => loadAdminMod().then((m) => m.loadAdminConsole(opts)),
  postes: ({ opts }) => loadMachineScreen(opts),
  abonnements: ({ full, opts }) => loadSubscriptions(opts, full),
  depots: ({ opts }) => loadProjects(opts),
  sessions: ({ full, opts }) => import('../sessions/sessions.ts').then((m) => m.loadSessions(full, opts)),
  consommation: ({ full, opts }) => import('../usage/usage.ts').then((m) => m.loadUsage(full, opts)),
  personnes: ({ opts }) => import('../people/people.ts').then((m) => m.loadPeople(opts)),
  structures: () => import('../structures/structures.ts').then((m) => m.loadStructures()),
  account: ({ opts }) => import('../account/account.ts').then((m) => m.loadAccount(opts)),
};

export function loadScreen(view: string, full: boolean, opts: ReadOptions | undefined = undefined, ready: unknown = undefined) {
  const loader = SCREEN_LOADERS[view];
  if (!loader) return undefined;
  if (!full) return loader({ full, opts, ready });
  return measureRenderedView(view, () => loader({ full, opts, ready }));
}
