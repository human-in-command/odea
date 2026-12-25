// @ts-check
// A row of the list of "For You": its hour, its project mark, who asks what, and what became of it.

import { h } from '../core/core.js';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.js';
import { formatDayMonth, formatHourMinute } from '../core/formats-pure.js';
import { ptReadDraft } from './for-you-shared.js';
import { dayMark, distance, emphasis } from './for-you-frieze-pure.js';
import { tint } from './for-you-shape.js';

/** @typedef {import('./for-you-frieze-pure.js').Row} Row */

/** @param {Row} row */
function rowMeta(row) {
  if (row.kind === 'system') return /^\d+$/.test(row.author) ? tp('frise.sys_count', { n: row.author }) : row.author;
  if (row.kind === 'past') {
    const who = row.by === 'you' ? tp('frise.you') : row.by === 'auto' ? tp('frise.auto') : null;
    return [who && h('b', { class: `pt-fr-by by-${row.by}`, text: who }),
      who ? ' · ' : null, row.answer || tp(row.by === 'you' || row.by === 'other' ? 'frise.answered' : `frise.by_${row.by}`)];
  }
  return [row.kind === 'later' && tp('frise.later_mark'), row.deck && tp('frise.deck_mark'),
    row.rid != null && ptReadDraft(row.rid) && tp('frise.draft_mark')].filter(Boolean).join(' · ');
}

/** The hour of a row, with its day only where the day changes. @param {Row} row @param {Row | undefined} above */
function timeNode(row, above) {
  if (!row.at) return h('time', { class: 'pt-fr-time' });
  const mark = dayMark(row.at, above ? above.at : '', new Date());
  const at = new Date(row.at);
  const lang = currentAppLanguage();
  return h('time', { class: 'pt-fr-time', datetime: row.at },
    mark && h('b', { text: mark === 'yesterday' ? tp('frise.yesterday') : formatDayMonth(at, lang) }),
    formatHourMinute(at, lang));
}

/**
 * @param {Row} row
 * @param {number} index
 * @param {{ rows: Row[], selected: string | null }} list
 */
export function rowNode(row, index, { rows, selected }) {
  if (row.kind === 'head') return h('div', { class: 'pt-fr-head', dataset: { key: row.key }, role: 'presentation', text: row.title });
  const chosen = row.key === selected;
  const at = rows.findIndex((r) => r.key === selected);
  // a request of the system says what it is, then how many
  const named = row.kind === 'permission' || (row.kind !== 'system' && !!row.author);
  return h('div', { class: `pt-fr-row ${row.kind} step-${emphasis(index, at)}` + (row.by ? ` by-${row.by}` : ''),
    style: `--away:${distance(index, at)};${tint(row.color)}`,
    role: 'option', id: `pt-fr-${row.key}`, 'aria-selected': String(chosen), dataset: { key: row.key } },
  timeNode(row, rows[index - 1]),
  h('span', { class: 'pt-fr-mark', 'aria-hidden': 'true' }, h('i', {})),
  h('span', { class: 'pt-fr-text' },
    h('span', { class: 'pt-fr-who' }, named ? row.subject : row.title, named && row.author ? h('small', { text: row.author }) : null),
    h('span', { class: 'pt-fr-q', text: named ? row.title : '' }),
    h('span', { class: 'pt-fr-meta' }, rowMeta(row))));
}
