// @ts-check

import { api, h } from '../core/core.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { action } from '../machines/machines.js';
import { refreshPlans } from '../plans/plans.js';
import { chooseModel, levelRows, restoreLevel } from '../plans/subscription-models-pure.js';
import { isMultiQuota, quotaKeysOf, quotaName } from '../plans/subscription-quotas-pure.js';

/** @typedef {import('../plans/account-quota-pure.js').SubscriptionAccount} SubscriptionAccount */
/** @typedef {import('../../../tests/front/types/api.generated.js').OrchestrationLevelsPanelJSON} PanelView */

/** @type {Set<string>} */
const adding = new Set();

/**
 * @param {SubscriptionAccount} c
 * @param {PanelView | null} view
 * @param {HTMLElement} msg
 * @param {() => Promise<void>} onReload
 * @param {import('../plans/subscription-models-pure.js').QuotaView | null} quota
 * @returns {HTMLElement | null}
 */
function levelModels(c, view, msg, onReload, quota) {
  if (!view) return h('div', { class: 'sp-levels faint', text: tp('abonnements.models_failed') });
  const tool = c.preferred_tool || '';
  const provider = c.provider || '';
  const quotaKey = quota ? quota.key : '';
  const scopeKey = `${provider}|${tool}|${quotaKey}`;
  const { rows, missing, options, more, others } = levelRows(view.models, provider, tool, view.choices || [], quota);
  if (!options.length && !more.length) return null;
  /** @param {HTMLElement} control @param {ReturnType<typeof chooseModel> | ReturnType<typeof restoreLevel>} choices */
  // cast: `control` is a select or a button, and `action` only sets their `disabled`
  const send = (control, choices) => action([/** @type {HTMLButtonElement} */ (control)], msg, async () => {
    await /** @type {Promise<import('../../../tests/front/types/api.generated.js').Reply<'PUT /api/v3/ui/model-selection/levels'>>} */ (api('PUT', '/api/v3/ui/model-selection/levels', { choices }));
    refreshPlans();
  }, onReload);
  /** @param {{key: string, name: string}} o */
  const option = (o) => h('option', { value: o.key, text: o.name });
  /** @param {{rank: number, label: string, own: boolean}} r @param {string} current */
  const line = (r, current) => {
    const id = `sp-${c.id}-${r.rank}${quotaKey ? `-${quotaKey}` : ''}`;
    const sel = h('select', { id, class: `sp-model${current ? '' : ' none'}`, 'aria-label': tp('abonnements.level_model', { level: r.label }) },
      h('option', { value: '', text: tp('abonnements.no_model') }), options.map(option),
      more.length ? h('optgroup', { label: tp('abonnements.other_models') }, more.map(option)) : null);
    sel.value = current;
    sel.addEventListener('change', () => {
      adding.delete(scopeKey);
      sel.blur();
      send(sel, chooseModel(view.models, provider, r.rank, sel.value, tool, quotaKey));
    });
    const restore = r.own ? h('button', { class: 'sp-link', type: 'button', text: tp('abonnements.restore') }) : null;
    if (restore) restore.addEventListener('click', () => send(restore, restoreLevel(view.models, provider, r.rank, tool, quotaKey)));
    return h('div', { class: 'sp-l' }, h('label', { for: id, class: 'sp-lv', text: r.label }), sel,
      restore ? h('span', { class: 'sp-own' }, `${tp('abonnements.own')} · `, restore) : null);
  };
  const shown = [...rows.map((r) => ({ ...r, value: r.current })),
    ...missing.filter((r) => r.own || adding.has(scopeKey)).map((r) => ({ ...r, value: '' }))]
    .sort((a, b) => a.rank - b.rank);
  const addable = adding.has(scopeKey) ? [] : missing.filter((r) => !r.own);
  const add = addable.length ? h('button', { class: 'sp-link', type: 'button',
    text: tp('abonnements.add_model', { levels: addable.map((r) => r.label.toLocaleLowerCase()).join(', ') }) }) : null;
  const box = h('div', { class: 'sp-levels' },
    quota ? null : h('span', { class: 'sp-h', text: tp('abonnements.levels_title') }),
    shown.map((r) => line(r, r.value)),
    add,
    others ? h('span', { class: 'sp-o', text: tn('abonnements.others', others) }) : null);
  if (add) add.addEventListener('click', () => {
    adding.add(scopeKey);
    // Non-null invariant: same view always redraws the box.
    const next = /** @type {HTMLElement} */ (levelModels(c, view, msg, onReload, quota));
    box.replaceWith(next);
    const first = /** @type {HTMLElement | null} */ (next.querySelector('.sp-model.none'));
    if (first) first.focus();
  });
  return box;
}

/**
 * @param {SubscriptionAccount} c
 * @param {PanelView | null} view
 * @param {HTMLElement} msg
 * @param {() => Promise<void>} onReload
 * @returns {HTMLElement | null}
 */
export function levelBoxes(c, view, msg, onReload) {
  if (!view || !isMultiQuota(c)) return levelModels(c, view, msg, onReload, null);
  const quotas = quotaKeysOf(c).map((key) => {
    const box = levelModels(c, view, msg, onReload, { key, accountId: c.id ?? null, slots: view?.level_slots ?? null });
    return box ? h('div', { class: 'sp-levels-quota' },
      h('span', { class: 'sp-levels-quota-h', text: quotaName(key) }), box) : null;
  }).filter(Boolean);
  if (!quotas.length) return null;
  return h('div', { class: 'sp-levels-quotas' },
    h('span', { class: 'sp-h', text: tp('abonnements.levels_title') }),
    quotas);
}
