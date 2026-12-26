// @ts-check

import { h } from '../core/core.js';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.js';
import { formatDayMonth, formatHourMinute } from '../core/formats-pure.js';
import { t } from '../i18n/i18n.js';
import { doIcon, ptReadDraft, ptState, readLater, writeLater } from './for-you-shared.js';
import { dayMark, distance, emphasis } from './for-you-frieze-pure.js';
import { carouselPeekPose } from './for-you-shape-pure.js';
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
  const named = row.kind === 'permission' || (row.kind !== 'system' && !!row.author);
  const sysCount = row.kind === 'system' && /^\d+$/.test(row.author) ? row.author : '';
  return h('div', { class: `pt-fr-row ${row.kind} step-${emphasis(index, at)}` + (row.by ? ` by-${row.by}` : ''),
    style: `--away:${distance(index, at)};${tint(row.color)}`,
    role: 'option', id: `pt-fr-${row.key}`, 'aria-selected': String(chosen), dataset: { key: row.key } },
  timeNode(row, rows[index - 1]),
  h('span', { class: 'pt-fr-mark', 'aria-hidden': 'true' }, h('i', {})),
  h('span', { class: 'pt-fr-text' },
    h('span', { class: 'pt-fr-who' }, named ? row.subject : row.title,
      named && row.author ? h('small', { text: row.author }) : null,
      sysCount ? h('span', { class: 'pt-fr-sys-count', text: sysCount }) : null),
    h('span', { class: 'pt-fr-q', text: named ? row.title : '' }),
    h('span', { class: 'pt-fr-meta' }, rowMeta(row))));
}

/**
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

/** @param {Row} row @param {Row | undefined} above */
function historyTime(row, above) {
  if (!row.at) return '';
  const lang = currentAppLanguage();
  const at = new Date(row.at);
  const mark = dayMark(row.at, above ? above.at : '', new Date());
  const day = mark === 'yesterday' ? tp('frise.yesterday') : mark === 'date' ? formatDayMonth(at, lang) : '';
  return [day, formatHourMinute(at, lang)].filter(Boolean).join(' · ');
}

/** @param {Row} row */
function historyMeta(row) {
  if (row.kind === 'later') return tp('frise.later_mark');
  const who = row.by === 'you' ? tp('frise.you') : row.by === 'auto' ? tp('frise.auto') : null;
  const body = row.answer || tp(row.by === 'you' || row.by === 'other' ? 'frise.answered' : `frise.by_${row.by || 'closed'}`);
  return [who ? h('b', { class: `pt-fr-by by-${row.by}`, text: who }) : null, who ? ' · ' : null, body,
    row.rid != null && ptReadDraft(row.rid) ? ` · ${tp('frise.draft_mark')}` : null];
}

/**
 * @param {Row} row
 * @param {number} depth
 * @param {boolean} wide
 * @param {(key: string) => void} onOpen
 */
export function buildPeekNode(row, depth, wide, onOpen) {
  const pose = carouselPeekPose(depth, wide);
  const style = `--p2-x:${pose.x}px;--p2-y:${pose.y}px;--p2-scale:${pose.scale};--p2-op:${pose.opacity};${tint(row.color)}`;
  return h('button', { class: `p2-peek p2-peek-d${depth}`, type: 'button', style,
    'aria-label': row.title || row.subject, onclick: () => onOpen(row.key) },
  h('span', { class: 'p2-peek-head' }, h('i', { class: 'p2-peek-diamond', 'aria-hidden': 'true' }),
    h('span', { class: 'p2-peek-sub', text: row.subject || row.title }),
    row.author ? h('span', { class: 'p2-peek-author', text: row.author }) : null),
  h('span', { class: 'p2-peek-title', text: row.title }));
}

/**
 * @param {{ pendingCount: number, laterIds: number[], doneCount: number, histRows: Row[],
 *   hasMore: boolean, reading: boolean, onResumeLater: () => void,
 *   onOpenRow: (key: string) => void, onLoadMore: () => void }} opts
 * @returns {HTMLElement[]}
 */
export function buildHistoryNodes({ pendingCount, laterIds, doneCount, histRows, hasMore, reading, onResumeLater, onOpenRow, onLoadMore }) {
  /** @type {HTMLElement[]} */
  const children = [];
  const laterCount = laterIds.length;
  if (pendingCount === 0 && (laterCount > 0 || doneCount > 0 || !histRows.length)) {
    const title = laterCount || doneCount ? tp(laterCount ? 'pt.pile_done_now' : 'pt.pile_all_done') : t('pt.nothing');
    const desc = laterCount || doneCount ? '' : t('pt.hero_empty');
    children.push(h('div', { class: 'p2-empty-banner pt-end' },
      h('div', { class: 'p2-empty-main' }, h('span', { class: 'pt-end-halo', 'aria-hidden': 'true' }, doIcon('coche')),
        h('div', { class: 'p2-empty-copy' }, h('h2', { class: 'pt-end-t', text: title }),
          desc ? h('p', { class: 'pt-end-p', text: desc }) : null)),
      laterCount ? h('button', { class: 'btn pt-end-resume', type: 'button',
        text: t('pt.resume_later', { quoi: t(laterCount === 1 ? 'pt.later_q_phrase_one' : 'pt.later_q_phrase_many', { n: laterCount }) }),
        onclick: () => {
          const ids = readLater();
          writeLater([]);
          if (ids[0] != null) ptState.current = ids[0];
          onResumeLater();
        } }) : null));
  }
  if (histRows.length) {
    children.push(h('div', { class: 'p2-hist-list', role: 'list', 'aria-label': tp('repos.tab_history') },
      histRows.map((row, i) => h('button', {
        class: `p2-hist-row ${row.kind}` + (row.by ? ` by-${row.by}` : ''), type: 'button', role: 'listitem',
        style: tint(row.color), onclick: () => onOpenRow(row.key) },
      h('span', { class: 'p2-hist-top' }, h('i', { class: 'p2-hist-dot', 'aria-hidden': 'true' }),
        h('span', { class: 'p2-hist-sub', text: row.subject || row.title }),
        row.author ? h('span', { class: 'p2-hist-author', text: row.author }) : null,
        h('time', { class: 'p2-hist-time', datetime: row.at, text: historyTime(row, histRows[i - 1]) })),
      h('span', { class: 'p2-hist-title', text: row.author ? row.title : '' }),
      h('span', { class: 'p2-hist-meta' }, historyMeta(row))))));
  }
  if (hasMore) {
    children.push(h('button', { class: 'btn p2-hist-more', type: 'button', disabled: reading || null,
      text: tp('frise.filter_more'), onclick: onLoadMore }));
  }
  return children;
}

/**
 * @param {HTMLElement} card
 * @param {{ kind: string, key: string }} row
 * @param {{ histPast: { key: string }[], pendingCount: number, onBack: () => void,
 *   onOpen: (key: string) => void, onMove: (step: number) => void }} nav
 */
export function attachAuxNav(card, row, { histPast, pendingCount, onBack, onOpen, onMove }) {
  for (const old of card.querySelectorAll(':scope > .pt-actions')) old.remove();
  if (row.kind === 'past') {
    const idx = histPast.findIndex((r) => r.key === row.key);
    const prev = idx > 0 ? histPast[idx - 1] : null;
    const next = idx >= 0 && idx + 1 < histPast.length ? histPast[idx + 1] : null;
    card.appendChild(h('div', { class: 'pt-actions' },
      h('button', { class: 'pt-g p2-back-list', type: 'button', onclick: onBack }, h('span', { text: tp('te.back_list') })),
      h('button', { class: 'pt-g prec', type: 'button', disabled: !prev || null, onclick: () => { if (prev) onOpen(prev.key); } },
        h('span', { text: tp('visio.prev_img') })),
      h('button', { class: 'pt-g suiv', type: 'button', disabled: !next || null, onclick: () => { if (next) onOpen(next.key); } },
        h('span', { text: t('pt.next_card') }))));
    return;
  }
  const off = pendingCount < 2;
  card.appendChild(h('div', { class: 'pt-actions' },
    h('button', { class: 'pt-g prec', type: 'button', disabled: off || null, onclick: () => onMove(-1) },
      h('span', { text: tp('visio.prev_img') })),
    h('button', { class: 'pt-g suiv', type: 'button', disabled: off || null, onclick: () => onMove(1) },
      h('span', { text: t('pt.next_card') }))));
}
