// @ts-check
/*
 * Odea — usage-models.js: the table comparing models by launch level (#836),
 * over the period of the Explorer. Pure view-model in `usage-models-pure.js`.
 */

import { api, clear, h } from '../core/core.js';
import { isAbortError } from '../core/core-pure.js';
import { unreadSentence } from '../core/unread-pure.js';
import { currentAppLanguage, normalizeLanguage } from '../i18n/i18n-pure.js';
import { t as tr } from '../i18n/i18n.js';
import { buildUsageModelsTable, buildUsageModelsUrl } from './usage-models-pure.js';

/** @typedef {import('./usage-models-pure.js').UsageModelsResponse} UsageModelsResponse */

const COLUMNS = ['level', 'model', 'plan', 'launches', 'share', 'requests', 'duration', 'handoffs', 'ran_out', 'incidents'];

/** @param {HTMLElement} slot */
export function mountUsageModels(slot) {
  /** @type {UsageModelsResponse | null} */
  let data = null;
  let url = '';
  /** @type {AbortController | null} */
  let pending = null;

  function render() {
    const lang = normalizeLanguage(currentAppLanguage()) || 'en';
    const table = buildUsageModelsTable(data, lang);
    clear(slot);
    slot.hidden = !table;
    if (!table) return;
    const body = table.rows.map((r) => h('tr', { class: r.tooFew ? 'um-few' : '' },
      ...[r.level, r.model, r.plan, r.launches, r.share, r.requests, r.duration, r.handoffs, r.ranOut, r.incidents]
        .map((text) => h('td', { text }))));
    const unread = unreadSentence(data?.unread, lang);
    slot.appendChild(h('section', { class: 'ut-card' },
      h('h2', { class: 'ut-card-title', text: tr('usage.models_title') }),
      unread ? h('div', { class: 'error-line', role: 'status', text: unread }) : null,
      body.length
        ? h('div', { class: 'um-scroll' }, h('table', { class: 'um-table' },
          h('thead', null, h('tr', null, ...COLUMNS.map((c) => h('th', { scope: 'col', text: tr(`usage.models_col_${c}`) })))),
          h('tbody', null, ...body)))
        : unread ? null : h('p', { class: 'ut-meta', text: tr('usage.models_empty') }),
      ...table.notes.map((text) => h('p', { class: 'ut-meta', text }))));
  }

  function abort() {
    if (pending) pending.abort();
    pending = null;
  }

  /** @param {Parameters<typeof buildUsageModelsUrl>[0]} filter */
  async function load(filter) {
    const next = buildUsageModelsUrl(filter);
    if (next !== url) {
      // Another period: the previous figures would be read as its own.
      data = null;
      render();
    }
    url = next;
    abort();
    const ac = new AbortController();
    pending = ac;
    try {
      const res = /** @type {UsageModelsResponse} */ (await api('GET', next, undefined, { signal: ac.signal }));
      if (ac.signal.aborted) return;
      data = res;
    } catch (e) {
      if (ac.signal.aborted || isAbortError(e)) return;
      data = null;
    }
    render();
  }

  return { load, abort, redraw: render };
}
