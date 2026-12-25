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

/**
 * Renders and manages the temporary "later / Undo" row (under the card) or floating bar
 * (on small phones, end-of-pile, or wide screens).
 * @param {{ geometry: () => { stacked: boolean, below: number, bottom: number, stageTop: number },
 *   list: () => HTMLElement | null, openCard: () => HTMLElement | null,
 *   findRow: (rid: number) => Row | undefined, restore: (row: Row) => void }} host
 */
export function createLaterUndo(host) {
  const UNDO_MS = 6000;
  /** @type {{ row: Row, opening: boolean, timer: ReturnType<typeof setTimeout> } | null} */
  let pending = null;

  function paint() {
    const list = host.list();
    const layout = list?.parentElement;
    if (!layout) return;
    for (const old of layout.querySelectorAll(':scope > .pt-fr-undo-bar')) old.remove();
    if (list) {
      for (const old of list.querySelectorAll(':scope > .pt-fr-undo')) old.remove();
      const older = /** @type {HTMLElement | null} */ (list.querySelector(':scope > .pt-fr-older'));
      const g = host.geometry();
      if (older) older.hidden = Boolean(pending && g.stacked && g.below > 0 && host.openCard());
    }
    if (!pending) return;
    const g = host.geometry();
    if (!g.stacked) return;
    const undoRow = pending.row;
    const card = host.openCard();
    const label = undoRow.author ? undoRow.subject : undoRow.title;
    const text = h('span', { class: 'pt-fr-text pt-fr-undo-text' },
      h('span', { class: 'pt-fr-who', text: label }),
      h('span', { class: 'pt-fr-undo-mark', text: tp('frise.later_mark') }));
    const btn = h('button', { class: 'pt-fr-undo-btn', type: 'button', text: tp('pt.undo'), onclick: undo });
    const mark = h('span', { class: 'pt-fr-mark', 'aria-hidden': 'true' }, h('i', {}));
    if (g.stacked && g.below > 0 && card && list) {
      const y = g.bottom + g.below / 2 - g.stageTop;
      list.appendChild(h('div', {
        class: 'pt-fr-row pt-fr-older pt-fr-undo', role: 'status',
        style: `transform:translate3d(0,${y.toFixed(1)}px,0);${tint(undoRow.color)}`,
      }, timeNode(undoRow, undefined), mark, text, btn));
    } else {
      layout.appendChild(h('div', {
        class: 'pt-fr-undo-bar', role: 'status', style: tint(undoRow.color),
      }, mark, text, btn));
    }
  }

  function clear() {
    if (!pending) return;
    clearTimeout(pending.timer);
    pending = null;
    paint();
  }

  function undo() {
    if (!pending) return;
    const { row } = pending;
    clear();
    host.restore(row);
  }

  return {
    paint,
    clear,
    /** @param {number} rid */
    offer(rid) {
      if (!host.geometry().stacked) return;
      const row = host.findRow(rid);
      if (!row) return;
      if (pending) clearTimeout(pending.timer);
      pending = { row, opening: true, timer: setTimeout(clear, UNDO_MS) };
    },
    /** @param {boolean} [clearIfOpen] */
    consumeOpening(clearIfOpen = true) {
      if (!pending) return;
      if (pending.opening) pending.opening = false;
      else if (clearIfOpen) clear();
    },
  };
}
