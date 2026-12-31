
import { appendAll, clear, h } from '../core/core.ts';
import { repoColor } from './network-palette.ts';
import { chooseRepoColor } from './network-repo-colors.ts';
import { graph as sharedGraph } from './network-graph.ts';
import { tp } from '../i18n/i18n-pure.ts';
import type { UiOverviewSession } from '../../../tests/front/types/api.generated.js';

interface CaptionGraph {
  dernieresSessions?: UiOverviewSession[];
  legendRepos?: HTMLElement;
  legendDepotsSig?: string;
}

// Cast through unknown because network-graph.ts initializes legend fields lazily.
const graph = sharedGraph as unknown as CaptionGraph;

export function updateCaption(sessions?: UiOverviewSession[]) {
  if (!graph.legendRepos) return;
  if (sessions) graph.dernieresSessions = sessions;
  updateCaptionRepos(sessions || []);
}

function updateCaptionRepos(sessions: UiOverviewSession[]) {
  if (!graph.legendRepos) return;
  const byRepo: Map<string, string> = new Map();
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
