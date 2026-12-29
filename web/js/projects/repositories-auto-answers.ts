import type { Reply } from '../../../tests/front/types/api.generated.js';
export type Ctx = import('./repositories.ts').RepositoriesCtx;
export type ProjectView = import('./repositories-pure.ts').ProjectView;
export type AutoAnswers = Reply<'GET /api/v3/ui/projects/{repo_id}/auto-answers'>;


import { api, h } from '../core/core.ts';
import { errorWhy } from '../core/core-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { figuresRows, thresholdLabel } from '../for-you/auto-answers-pure.ts';
import { PROJECT_CHOICES, projectChoice, projectRequest } from './project-auto-answers-pure.ts';

// Re-read after 30s so global changes made on For You appear without reload.
const READ_TTL_MS = 30000;

/** `failed` marks owner-only server refusals so the card stays hidden. */
const reads: Map<number, { data: AutoAnswers | null, at: number, loading: boolean, failed: boolean }> = new Map();

export function createRepositoriesAutoAnswers(ctx: Pick<Ctx, 'render' | 'setFeedback'>) {
  async function read(repo: ProjectView) {
    const entry = reads.get(repo.id) || { data: null, at: 0, loading: false, failed: false };
    reads.set(repo.id, entry);
    if (entry.loading) return;
    entry.loading = true;
    try {
      entry.data = await ((api('GET', `/api/v3/ui/projects/${repo.id}/auto-answers`)) as Promise<Reply<'GET /api/v3/ui/projects/{repo_id}/auto-answers'>>);
      entry.failed = false;
    } catch (e) {
      entry.failed = true;
    } finally {
      entry.at = Date.now();
      entry.loading = false;
      ctx.render();
    }
  }

  function choiceLabel(choice: string, global: AutoAnswers['global'] | null | undefined): string {
    if (choice === 'same') return tp('repos.aa_same', { threshold: thresholdLabel(global && global.threshold) });
    return thresholdLabel(choice);
  }

  /** Ground truth: update card only from confirmed server reply. */
  async function write(repo: ProjectView, choice: string) {
    const body = projectRequest(choice);
    if (!body) return;
    try {
      const data = await ((api('PUT', `/api/v3/ui/projects/${repo.id}/auto-answers`, body)) as Promise<Reply<'PUT /api/v3/ui/projects/{repo_id}/auto-answers'>>);
      reads.set(repo.id, { data, at: Date.now(), loading: false, failed: false });
      ctx.setFeedback('', 'ok');
    } catch (e) {
      ctx.setFeedback(errorWhy(e), 'bad');
    }
    ctx.render();
  }

  function renderAutoAnswerCard(repo: ProjectView): HTMLElement | null {
    const entry = reads.get(repo.id);
    if (!entry || (!entry.loading && Date.now() - entry.at > READ_TTL_MS)) void read(repo);
    if (entry && entry.failed) return null;
    const head = h('div', { class: 'rp-card-head' }, h('div', { class: 'rp-detail-sub' },
      h('h3', { text: tp('repos.aa_title') })));
    if (!entry || !entry.data) {
      return h('section', { class: 'rp-card rp-auto-answers-card' }, head,
        h('p', { class: 'rp-muted', text: tp('repos.aa_loading') }));
    }
    const data = entry.data;
    const current = projectChoice(data.setting && data.setting.threshold);
    const select = h('select', {
      class: 'rp-select', 'aria-label': tp('repos.aa_label'), title: tp('repos.aa_tip'),
      onchange: (ev: Event) => { void write(repo, (ev.currentTarget as HTMLSelectElement).value); },
      onkeydown: (ev: Event) => ev.stopPropagation(),
    }, ...PROJECT_CHOICES.map((c) => h('option', {
      value: c, text: choiceLabel(c, data.global), selected: c === current,
    })));
    const rows = figuresRows(data.figures);
    return h('section', { class: 'rp-card rp-auto-answers-card' }, head,
      h('div', { class: 'rp-field' },
        h('span', { class: 'rp-field-label', text: tp('repos.aa_label') }), select),
      h('p', { class: 'rp-muted', text: tp('repos.aa_fig_intro') }),
      rows.length
        ? h('ul', { class: 'rp-aa-figures' }, ...rows.map((r) => h('li', {
          text: tp('aa.fig_line', { threshold: thresholdLabel(r.threshold), option1: r.option1, other: r.other, text: r.textOnly }),
        })))
        : h('p', { class: 'rp-muted', text: tp('aa.fig_empty') }));
  }

  return { renderAutoAnswerCard };
}
