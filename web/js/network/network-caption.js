/*
 * Odea v2 — the user's interface, network-caption.js:
 * the legend of the Network view: thresholds and repository dots. Owner of the legend elements (`graph.legend*`).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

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
 * What the legend reads and writes in `graph`. The elements are set together by
 * `network-toolbar.js`, before `legendAct` is tested.
 * @typedef {{dernierOv: import('../../../tests/front/types/api.generated.js').UiOverviewResponse|null,
 *   dernieresSessions?: OverviewSession[],
 *   thr: Partial<import('../../../tests/front/types/api.generated.js').UiOverviewThresholds>|null,
 *   legendAct: HTMLElement, legendPause: HTMLElement, legendDepots?: HTMLElement,
 *   legendDepotsSig?: string,
 *   legendEquipe?: HTMLElement, legendForest?: HTMLElement}} CaptionGraph
 */

// `network-graph.js` does not declare what the legend adds to the scene state
// (through `unknown`: its own fields start at `null`)
const graph = /** @type {CaptionGraph} */ (/** @type {unknown} */ (sharedGraph));

/**
 * Recenters the legend: the real thresholds of window.thresholds, and the dots of
 * repositories present in the period.
 *
 * @param {OverviewSession[]} [sessions]
 * @param {Parameters<typeof hasActiveSharing>[0]} [ov]
 */
export function updateCaption(sessions, ov = graph.dernierOv) {
  if (!graph.legendAct) return;
  if (sessions) graph.dernieresSessions = sessions;
  const thr = graph.thr || {};
  const fmt = (/** @type {number|null|undefined} */ m) => (m != null && m >= 60 && m % 60 === 0)
    ? `≤ ${m / 60} h` : `≤ ${m != null ? m : '?'} min`;
  // the age at which recency alone passes each liveliness threshold.
  const act = thr.thread_active_min != null ? thr.thread_active_min : 10;
  const idle = thr.thread_idle_min != null ? thr.thread_idle_min : 60;
  graph.legendAct.textContent = fmt(Math.round(tierAge(LIVELINESS.actif, act, idle)));
  graph.legendPause.textContent = fmt(Math.round(tierAge(LIVELINESS.pause, act, idle)));
  updateCaptionRepos(sessions || []);
  if (graph.legendEquipe) graph.legendEquipe.hidden = !hasActiveSharing(ov);
  const forestLine = graph.legendForest;
  if (forestLine) forestLine.hidden = !rendered().forest;
}

/**
 * The "color = repository" dots: one per present repository, in its scene color. A click opens
 * the choice of its color, the same as on its plate.
 */
function updateCaptionRepos(/** @type {OverviewSession[]} */ sessions) {
  if (!graph.legendDepots) return;
  /** @type {Map<string, string>} */
  const byRepo = new Map();
  for (const s of sessions) if (s.repo && !byRepo.has(s.repo)) byRepo.set(s.repo, repoColor(s.color_slot, s.color_hex));
  const repos = [...byRepo.keys()].sort();
  const sig = repos.map((r) => `${r}:${byRepo.get(r)}`).join('|');
  if (sig === graph.legendDepotsSig) return;
  graph.legendDepotsSig = sig;
  appendAll(clear(graph.legendDepots), repos.map((repo) => {
    const b = h('button', { class: 'lg-repo', type: 'button', title: tp('net.repo_color_tip', { repo }) },
      h('span', { class: 'lg-dot', 'aria-hidden': 'true', style: `background:${byRepo.get(repo)}` }), repo);
    b.addEventListener('click', () => { const r = b.getBoundingClientRect(); chooseRepoColor(repo, r.left + r.width / 2, r.bottom); });
    return b;
  }));
}
