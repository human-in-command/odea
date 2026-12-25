
import { appendAll, clear, h } from '../core/core.js';
import { LIVELINESS, tierAge } from './network-pure.js';
import { repoColor } from './network-palette.js';
import { chooseRepoColor } from './network-repo-colors.js';
import { graph as sharedGraph } from './network-graph.js';
import { rendered } from './network-renders.js';
import { hasActiveSharing } from '../threads/share-pure.js';
import { tp } from '../i18n/i18n-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewSession} OverviewSession */
/**
 * @typedef {{dernierOv: import('../../../tests/front/types/api.generated.js').UiOverviewResponse|null,
 *   dernieresSessions?: OverviewSession[],
 *   thr: Partial<import('../../../tests/front/types/api.generated.js').UiOverviewThresholds>|null,
 *   legendAct: HTMLElement, legendPause: HTMLElement, legendRepos?: HTMLElement,
 *   legendDepotsSig?: string,
 *   legendTeam?: HTMLElement, legendForest?: HTMLElement}} CaptionGraph
 */

// Cast through unknown because network-graph.js initializes legend fields lazily.
const graph = /** @type {CaptionGraph} */ (/** @type {unknown} */ (sharedGraph));

/**
 * @param {OverviewSession[]} [sessions]
 * @param {Parameters<typeof hasActiveSharing>[0]} [ov]
 */
export function updateCaption(sessions, ov = graph.dernierOv) {
  if (!graph.legendAct) return;
  if (sessions) graph.dernieresSessions = sessions;
  const thr = graph.thr || {};
  const fmt = (/** @type {number|null|undefined} */ m) => (m != null && m >= 60 && m % 60 === 0)
    ? `≤ ${m / 60} h` : `≤ ${m != null ? m : '?'} min`;
  // Age at which recency alone crosses each liveliness threshold.
  const act = thr.thread_active_min != null ? thr.thread_active_min : 10;
  const idle = thr.thread_idle_min != null ? thr.thread_idle_min : 60;
  graph.legendAct.textContent = fmt(Math.round(tierAge(LIVELINESS.actif, act, idle)));
  graph.legendPause.textContent = fmt(Math.round(tierAge(LIVELINESS.pause, act, idle)));
  updateCaptionRepos(sessions || []);
  if (graph.legendTeam) graph.legendTeam.hidden = !hasActiveSharing(ov);
  const forestLine = graph.legendForest;
  if (forestLine) forestLine.hidden = !rendered().forest;
}

function updateCaptionRepos(/** @type {OverviewSession[]} */ sessions) {
  if (!graph.legendRepos) return;
  /** @type {Map<string, string>} */
  const byRepo = new Map();
  for (const s of sessions) if (s.repo && !byRepo.has(s.repo)) byRepo.set(s.repo, repoColor(s.color_slot, s.color_hex));
  const repos = [...byRepo.keys()].sort();
  const sig = repos.map((r) => `${r}:${byRepo.get(r)}`).join('|');
  if (sig === graph.legendDepotsSig) return;
  graph.legendDepotsSig = sig;
  appendAll(clear(graph.legendRepos), repos.map((repo) => {
    const b = h('button', { class: 'lg-repo', type: 'button', title: tp('net.repo_color_tip', { repo }) },
      h('span', { class: 'lg-dot', 'aria-hidden': 'true', style: `background:${byRepo.get(repo)}` }), repo);
    b.addEventListener('click', () => { const r = b.getBoundingClientRect(); chooseRepoColor(repo, r.left + r.width / 2, r.bottom); });
    return b;
  }));
}
