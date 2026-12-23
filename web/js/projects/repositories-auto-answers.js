/*
 * Odea v2 — repositories-auto-answers.js:
 * the automatic answer threshold of a project, on its sheet: the threshold that governs its cards
 * (its own, or the global one it follows), the choice that changes it, and the figures of the
 * project. Owner only: the server refuses anyone else, and the card then stays hidden. The card
 * shows only what the server confirmed.
 *
 * Native ES module, no build tool; imported by repositories.js.
 */

/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
/** @typedef {import('./repositories.js').RepositoriesCtx} Ctx */
/** @typedef {import('./repositories-pure.js').ProjectView} ProjectView */
/** @typedef {Reply<'GET /api/v3/ui/projects/{repo_id}/auto-answers'>} AutoAnswers */


import { api, h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { figuresRows, thresholdLabel } from '../for-you/auto-answers-pure.js';
import { PROJECT_CHOICES, projectChoice, projectRequest } from './project-auto-answers-pure.js';

/**
 * A read older than this is repeated when the sheet is drawn again, so a global change made on
 * "For You" shows here without a reload.
 */
const READ_TTL_MS = 30000;

/**
 * The last answer per project: `data` is the server's, `at` the read time in ms, `failed` a read
 * the server refused (the card then stays hidden).
 * @type {Map<number, { data: AutoAnswers | null, at: number, loading: boolean, failed: boolean }>}
 */
const reads = new Map();

/**
 * Creates the automatic answer card renderer bound to the Projects controller.
 * @param {Pick<Ctx, 'render' | 'setFeedback'>} ctx the Projects controller
 */
export function createRepositoriesAutoAnswers(ctx) {
  /**
   * Reads the project's threshold and figures, then draws the screen again.
   * @param {ProjectView} repo
   */
  async function read(repo) {
    const entry = reads.get(repo.id) || { data: null, at: 0, loading: false, failed: false };
    reads.set(repo.id, entry);
    if (entry.loading) return;
    entry.loading = true;
    try {
      entry.data = await /** @type {Promise<Reply<'GET /api/v3/ui/projects/{repo_id}/auto-answers'>>} */ (api('GET', `/api/v3/ui/projects/${repo.id}/auto-answers`));
      entry.failed = false;
    } catch (e) {
      entry.failed = true;
    } finally {
      entry.at = Date.now();
      entry.loading = false;
      ctx.render();
    }
  }

  /**
   * The label of a choice: "same" names the global threshold the project follows.
   * @param {string} choice
   * @param {AutoAnswers['global'] | null | undefined} global the global setting of the server
   * @returns {string}
   */
  function choiceLabel(choice, global) {
    if (choice === 'same') return tp('repos.aa_same', { threshold: thresholdLabel(global && global.threshold) });
    return thresholdLabel(choice);
  }

  /**
   * Writes the chosen threshold. The card changes only when the server answers with it.
   * @param {ProjectView} repo
   * @param {string} choice
   */
  async function write(repo, choice) {
    const body = projectRequest(choice);
    if (!body) return;
    try {
      const data = await /** @type {Promise<Reply<'PUT /api/v3/ui/projects/{repo_id}/auto-answers'>>} */ (api('PUT', `/api/v3/ui/projects/${repo.id}/auto-answers`, body));
      reads.set(repo.id, { data, at: Date.now(), loading: false, failed: false });
      ctx.setFeedback('', 'ok');
    } catch (e) {
      ctx.setFeedback((e.body && e.body.why) || e.message, 'bad');
    }
    ctx.render();
  }

  /**
   * The sheet card: the choice of the threshold, then the figures of the project.
   * @param {ProjectView} repo
   * @returns {HTMLElement | null}
   */
  function renderAutoAnswerCard(repo) {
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
      onchange: (/** @type {Event} */ ev) => { void write(repo, /** @type {HTMLSelectElement} */ (ev.currentTarget).value); },
      onkeydown: (/** @type {Event} */ ev) => ev.stopPropagation(),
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
