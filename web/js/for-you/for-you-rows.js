// @ts-check

import { $, errorBox, h } from '../core/core.js';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.js';
import { formatDayMonth, formatHourMinute } from '../core/formats-pure.js';
import { t } from '../i18n/i18n.js';
import { plainDecks } from './for-you-deck-pure.js';
import { pastCard } from './for-you-past-card.js';
import { PHONE, doIcon, ptReadDraft, ptState, readLater, writeLater } from './for-you-shared.js';
import { SYSTEM_SECTIONS, URGENT, dayMark, distance, emphasis, isToday, permissionRows, projectColor } from './for-you-frieze-pure.js';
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
 * @param {number} slot
 * @param {number} width
 * @param {(key: string) => void} onOpen
 */
export function buildPeekNode(row, slot, width, onOpen) {
  const node = /** @type {HTMLButtonElement} */ (h('button', {
    class: 'p2-peek', type: 'button', onclick: () => { if (node.dataset.key) onOpen(node.dataset.key); },
  }));
  syncPeekNode(node, row, slot, width);
  return node;
}

/** @param {Row} row */
function peekTag(row) {
  if (row.kind !== 'past') return row.deck ? tp('frise.deck_mark') : tp('frise.group_waiting');
  if (row.by === 'withdrawn') return tp('frise.withdrawn_tag');
  if (row.by === 'closed' || row.by === 'closed_by_you') return tp('frise.closed_tag');
  return row.deck ? tp('frise.deck_mark') : tp('frise.settled_tag');
}

/** @param {Row} row */
function peekFooter(row) {
  if (row.deck) {
    const n = row.deckBlocks || 0;
    const text = n > 0 ? tp(n === 1 ? 'frise.peek_doc_one' : 'frise.peek_doc_many', { n }) : (row.answer || tp('pt.deck_pill'));
    return h('span', { class: 'p2-peek-foot' }, h('span', { class: `p2-peek-pill by-${row.by || 'other'}`, text }));
  }
  if (row.kind === 'past') {
    const unchosen = row.by === 'withdrawn' || row.by === 'closed' || row.by === 'closed_by_you';
    const text = row.answer || tp(unchosen ? (row.by === 'withdrawn' ? 'frise.by_withdrawn' : 'frise.by_closed') : 'frise.answered');
    return h('span', { class: 'p2-peek-foot' }, h('span', { class: `p2-peek-pill by-${row.by || 'other'}`, text }));
  }
  const opts = row.optionsPreview || [];
  if (!opts.length) return h('span', { class: 'p2-peek-foot' }, h('span', { class: 'p2-peek-pill', text: tp('pt.your_opinion') }));
  const more = (row.optionCount || opts.length) - opts.length;
  return h('span', { class: 'p2-peek-foot' },
    opts.map((opt) => h('span', { class: 'p2-peek-opt', text: opt })),
    more > 0 ? h('span', { class: 'p2-peek-more', text: tp('frise.peek_options_count', { n: row.optionCount }) }) : null);
}

/** @param {HTMLButtonElement} node @param {Row} row @param {number} slot @param {number} width */
function syncPeekNode(node, row, slot, width) {
  const pose = carouselPeekPose(slot, width);
  const depth = Math.abs(slot) || 1;
  const side = pose.band === 'narrow' ? 'stack' : (slot < 0 ? 'left' : 'right');
  const kindCls = row.kind === 'past' ? 'p2-peek-past' : row.kind === 'end' ? 'p2-peek-end' : 'p2-peek-pending';
  node.className = `p2-peek p2-peek-d${depth} p2-peek-${side} ${kindCls}${row.by ? ` by-${row.by}` : ''}`;
  node.dataset.key = row.key;
  node.dataset.side = side;
  node.setAttribute('aria-label', row.kind === 'end' ? t('pt.nothing') : (row.title || row.subject));
  const style = `--p2-x:${pose.x}px;--p2-y:${pose.y}px;--p2-scale:${pose.scale};--p2-op:${pose.opacity};`
    + (pose.strip ? `--p2-peek-strip:${pose.strip}px;` : '') + tint(row.color);
  node.style.removeProperty?.('--p2-peek-strip');
  for (const decl of style.split(';')) {
    const i = decl.indexOf(':');
    if (i > 0) node.style.setProperty(decl.slice(0, i).trim(), decl.slice(i + 1).trim());
  }
  const contentSig = JSON.stringify([row.kind, row.by || '', row.subject, row.author, row.answer || '',
    row.title, row.excerpt || '', row.optionsPreview || null, row.deckBlocks || 0, row.at]);
  if (node.dataset.contentSig === contentSig) return;
  node.dataset.contentSig = contentSig;
  if (row.kind === 'end') {
    node.replaceChildren(h('span', { class: 'p2-peek-body' },
      h('span', { class: 'p2-peek-tag', text: tp('pt.pile_all_done') }),
      h('span', { class: 'p2-peek-main' }, h('span', { class: 'p2-peek-sub', text: t('pt.nothing') }),
        h('span', { class: 'p2-peek-title', text: t('pt.hero_empty') }))));
    return;
  }
  const at = row.at ? new Date(row.at) : null;
  const when = at ? (isToday(row.at, new Date()) ? formatHourMinute(at, currentAppLanguage()) : formatDayMonth(at, currentAppLanguage())) : '';
  node.replaceChildren(h('span', { class: 'p2-peek-body' },
    h('span', { class: 'p2-peek-tag', text: peekTag(row) }),
    h('span', { class: 'p2-peek-head' }, h('i', { class: 'p2-peek-diamond', 'aria-hidden': 'true' }),
      h('span', { class: 'p2-peek-sub', text: row.subject || row.title })),
    (row.author || when) ? h('span', { class: 'p2-peek-author', text: [row.author, when].filter(Boolean).join(' · ') }) : null,
    h('span', { class: 'p2-peek-main' },
      h('span', { class: 'p2-peek-title', text: row.title }),
      row.excerpt ? h('span', { class: 'p2-peek-excerpt', text: row.excerpt }) : null),
    peekFooter(row)));
}

/**
 * Reconciles peek nodes in place by (key, side) so adjacent cards glide smoothly on step.
 * @param {HTMLElement} container
 * @param {{ row: Row, slot: number, side: string }[]} items
 * @param {number} width
 * @param {(key: string) => void} onOpen
 * @param {boolean} [animateNew]
 */
export function reconcilePeeks(container, items, width, onOpen, animateNew = false) {
  const existing = /** @type {HTMLButtonElement[]} */ ([...container.children]);
  /** @type {Map<string, HTMLButtonElement>} */
  const byId = new Map();
  for (const child of existing) {
    const id = `${child.dataset?.key || ''}:${child.dataset?.side || ''}`;
    if (child.dataset?.key) byId.set(id, child);
  }
  const wanted = new Set(items.map((it) => `${it.row.key}:${it.side}`));
  for (const child of existing) {
    const id = `${child.dataset?.key || ''}:${child.dataset?.side || ''}`;
    if (!wanted.has(id)) child.remove();
  }
  for (const item of items) {
    const id = `${item.row.key}:${item.side}`;
    const reused = byId.get(id);
    if (reused) syncPeekNode(reused, item.row, item.slot, width);
    else {
      const created = buildPeekNode(item.row, item.slot, width, onOpen);
      if (animateNew) {
        created.classList.add('p2-peek-appear');
        created.addEventListener('animationend', () => created.classList.remove('p2-peek-appear'), { once: true });
      }
      container.appendChild(created);
    }
  }
}

/**
 * @param {{ laterIds: number[], doneCount: number, hasPrev: boolean, hasNext: boolean,
 *   onMove: (step: number) => void, onResumeLater: () => void }} opts
 * @returns {HTMLElement}
 */
export function buildEndCard({ laterIds, doneCount, hasPrev, hasNext, onMove, onResumeLater }) {
  const laterCount = laterIds.length;
  const title = laterCount || doneCount ? tp(laterCount ? 'pt.pile_done_now' : 'pt.pile_all_done') : t('pt.nothing');
  const desc = laterCount ? '' : t('pt.hero_empty');
  return h('article', { class: 'pt-card p2-card p2-end-card', 'aria-label': title },
    (hasPrev || hasNext) ? h('div', { class: 'pt-actions p2-end-nav' },
      h('button', { class: 'pt-g prec', type: 'button', disabled: !hasPrev || null, onclick: () => onMove(-1) },
        h('span', { text: tp('visio.prev_img') })),
      h('button', { class: 'pt-g suiv', type: 'button', disabled: !hasNext || null, onclick: () => onMove(1) },
        h('span', { text: t('pt.next_card') }))) : null,
    h('div', { class: 'p2-end-body' },
      h('span', { class: 'pt-end-halo', 'aria-hidden': 'true' }, doIcon('coche')),
      h('h2', { class: 'pt-end-t', text: title }),
      desc ? h('p', { class: 'pt-end-p', text: desc }) : null,
      laterCount ? h('button', { class: 'btn pt-end-resume', type: 'button',
        text: t('pt.resume_later', { quoi: t(laterCount === 1 ? 'pt.later_q_phrase_one' : 'pt.later_q_phrase_many', { n: laterCount }) }),
        onclick: () => {
          const ids = readLater();
          writeLater([]);
          if (ids[0] != null) ptState.current = ids[0];
          onResumeLater();
        } }) : null));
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
 * @param {{ inCarousel: boolean, hasPrev: boolean, hasNext: boolean, histPast: { key: string }[],
 *   onBack: () => void, onOpen: (key: string) => void, onMove: (step: number) => void }} nav
 */
export function attachAuxNav(card, row, { inCarousel, hasPrev, hasNext, histPast, onBack, onOpen, onMove }) {
  /** @type {Element[]} */
  const kept = [];
  for (const old of card.querySelectorAll(':scope > .pt-actions')) {
    for (const child of [...old.children]) {
      if (!child.classList.contains('p2-back-list') && !child.classList.contains('prec') && !child.classList.contains('suiv')) {
        kept.push(child);
      }
    }
    old.remove();
  }
  if (row.kind === 'past' && !inCarousel) {
    const idx = histPast.findIndex((r) => r.key === row.key);
    const prev = idx > 0 ? histPast[idx - 1] : null;
    const next = idx >= 0 && idx + 1 < histPast.length ? histPast[idx + 1] : null;
    card.appendChild(h('div', { class: 'pt-actions' }, ...kept,
      h('button', { class: 'pt-g p2-back-list', type: 'button', onclick: onBack }, h('span', { text: tp('te.back_list') })),
      h('button', { class: 'pt-g prec', type: 'button', disabled: !prev || null, onclick: () => { if (prev) onOpen(prev.key); } },
        h('span', { text: tp('visio.prev_img') })),
      h('button', { class: 'pt-g suiv', type: 'button', disabled: !next || null, onclick: () => { if (next) onOpen(next.key); } },
        h('span', { text: t('pt.next_card') }))));
    return;
  }
  card.appendChild(h('div', { class: 'pt-actions' }, ...kept,
    h('button', { class: 'pt-g prec', type: 'button', disabled: !hasPrev || null, onclick: () => onMove(-1) },
      h('span', { text: tp('visio.prev_img') })),
    h('button', { class: 'pt-g suiv', type: 'button', disabled: !hasNext || null, onclick: () => onMove(1) },
      h('span', { text: t('pt.next_card') }))));
}

/**
 * Binds horizontal trackpad wheel (with anti-burst lock) and touch swipe on the stage.
 * @param {HTMLElement} stage
 * @param {(step: number) => void} onMove
 */
export function bindCarouselGestures(stage, onMove) {
  if (stage.dataset.p2Gestures === '1' || typeof stage.addEventListener !== 'function') return;
  stage.dataset.p2Gestures = '1';
  let wheelLockUntil = 0;
  let ptrStart = /** @type {{ id: number, x: number, y: number } | null} */ (null);
  const skipTarget = (/** @type {EventTarget | null} */ tEl) => /** @type {Element | null} */ (tEl)?.closest?.(
    'input, textarea, select, [contenteditable], pre, code, table');

  stage.addEventListener('wheel', (/** @type {WheelEvent} */ ev) => {
    if (skipTarget(ev.target)) return;
    if (Math.abs(ev.deltaX) < 24 || Math.abs(ev.deltaX) <= Math.abs(ev.deltaY) * 1.3) return;
    ev.preventDefault();
    const now = Date.now();
    if (now < wheelLockUntil) return;
    wheelLockUntil = now + 340;
    onMove(ev.deltaX > 0 ? 1 : -1);
  }, { passive: false });

  stage.addEventListener('pointerdown', (/** @type {PointerEvent} */ ev) => {
    if (ev.pointerType === 'mouse' || skipTarget(ev.target)) { ptrStart = null; return; }
    if (PHONE.matches && /** @type {Element | null} */ (ev.target)?.closest?.('.pt-stack .pt-card')) { ptrStart = null; return; }
    ptrStart = { id: ev.pointerId, x: ev.clientX, y: ev.clientY };
  }, { passive: true });

  stage.addEventListener('pointerup', (/** @type {PointerEvent} */ ev) => {
    if (!ptrStart || ev.pointerId !== ptrStart.id) return;
    const dx = ev.clientX - ptrStart.x;
    const dy = ev.clientY - ptrStart.y;
    ptrStart = null;
    if (Math.abs(dx) >= 48 && Math.abs(dx) > Math.abs(dy) * 1.3) onMove(dx < 0 ? 1 : -1);
  }, { passive: true });
  stage.addEventListener('pointercancel', () => { ptrStart = null; }, { passive: true });
}

/** @returns {boolean} */
export function hasCardDraft() {
  const card = $('#view-pourtoi .pt-stack .pt-card.above');
  if (!card) return false;
  const fields = /** @type {HTMLInputElement[]} */ ([...card.querySelectorAll('textarea, input[type="text"], input[type="checkbox"]')]);
  return fields.some((f) => (f.type === 'checkbox' ? f.checked : !!(f.value && f.value.trim())) || f === document.activeElement);
}

/** @param {Row} row */
export function sysSectionOf(row) {
  const target = row.target ? $(`#view-pourtoi ${row.target}`) : null;
  return target && target.closest('.pt-steps > *, .pt-sides > *, .pt-main > .pt-assemblages, .pt-main > .pt-pinv-list');
}

/** @param {HTMLElement} node */
export function unshowSysSection(node) {
  node.classList.remove('pt-fr-shown', 'pt-oc', 'p2-card');
  for (const nav of node.querySelectorAll(':scope > .p2-sys-nav')) nav.remove();
}

/**
 * @param {HTMLElement} stage
 * @param {HTMLElement} zone
 * @param {{ laterIds: number[], doneCount: number, hasPrev: boolean, hasNext: boolean,
 *   prevSig: string, onMove: (step: number) => void, onResumeLater: () => void }} opts
 * @returns {string}
 */
export function syncEndCardSlot(stage, zone, { laterIds, doneCount, hasPrev, hasNext, prevSig, onMove, onResumeLater }) {
  const sig = JSON.stringify([laterIds, doneCount, hasPrev, hasNext, currentAppLanguage()]);
  const existing = $('.p2-end-card', stage);
  if (existing && sig === prevSig) return sig;
  if (existing) existing.remove();
  zone.before(buildEndCard({ laterIds, doneCount, hasPrev, hasNext, onMove, onResumeLater }));
  return sig;
}

/**
 * @param {HTMLElement} section
 * @param {{ hasPrev: boolean, hasNext: boolean }} bounds
 * @param {number} trackLen
 * @param {(step: number) => void} onMove
 */
export function syncSysNav(section, bounds, trackLen, onMove) {
  section.classList.add('pt-fr-shown', 'pt-oc', 'p2-card');
  for (const old of section.querySelectorAll(':scope > .p2-sys-nav')) old.remove();
  if (trackLen < 2) return;
  section.appendChild(h('div', { class: 'pt-actions p2-sys-nav' },
    h('button', { class: 'pt-g prec', type: 'button', disabled: !bounds.hasPrev || null, onclick: () => onMove(-1) },
      h('span', { text: tp('visio.prev_img') })),
    h('button', { class: 'pt-g suiv', type: 'button', disabled: !bounds.hasNext || null, onclick: () => onMove(1) },
      h('span', { text: t('pt.next_card') }))));
}

/**
 * @param {HTMLElement} card
 * @param {-1 | 0 | 1} navDir
 */
export function applyNavEnter(card, navDir) {
  if (!navDir) return;
  const cls = navDir < 0 ? 'p2-enter-left' : 'p2-enter-right';
  card.classList.remove('p2-enter-left', 'p2-enter-right');
  card.classList.add(cls);
  card.addEventListener('animationend', () => card.classList.remove(cls), { once: true });
}

/**
 * @param {HTMLElement} stage
 * @param {HTMLElement} zone
 * @param {Row} row
 * @param {ReturnType<typeof import('./for-you-frieze-pure.js').selectedPastPayload>} payload
 */
export function syncPastSlot(stage, zone, row, payload) {
  const shown = $('.pt-fr-past', stage);
  const sig = payload ? JSON.stringify(payload) : '';
  const same = shown && payload && shown.dataset.key === row.key && shown.dataset.sig === sig;
  if (shown && !same) shown.remove();
  if (!payload || same) return;
  const card = pastCard(payload);
  card.dataset.key = row.key;
  card.dataset.sig = sig;
  zone.before(card);
}

/**
 * @param {HTMLElement | null} host
 * @param {Row | undefined} row
 * @param {string | null} project
 */
export function syncOutsideFilter(host, row, project) {
  for (const old of document.querySelectorAll('#view-pourtoi .pt-fr-outside')) old.remove();
  if (!host || !row || !project || row.kind === 'system' || row.kind === 'permission'
    || row.project === project || row.projects?.includes(project)) return;
  const line = h('p', { class: 'pt-fr-outside', role: 'status', text: tp('frise.outside_filter') });
  const textBox = $('.pt-oc-text', host);
  if (textBox) textBox.prepend(line);
  else host.prepend(line);
}

/**
 * @param {{ posEl: HTMLElement | null, presentBtn: HTMLButtonElement, histBtn: HTMLButtonElement,
 *   mode: 'decisions' | 'history', openedHistory: string | null,
 *   pos: { index: number, total: number }, inPending: boolean, pendingCount: number,
 *   bounds: { atPast: boolean, awayFromPresent: number, presentKey: string | null } }} opts
 */
export function syncToolsUI({ posEl, presentBtn, histBtn, mode, openedHistory, pos, inPending, pendingCount, bounds }) {
  if (posEl) {
    posEl.hidden = !(inPending && pendingCount > 0);
    posEl.textContent = posEl.hidden ? '' : `${pos.index} / ${pos.total}`;
  }
  const showPresent = mode === 'decisions' && !openedHistory && bounds.atPast && !!bounds.presentKey;
  presentBtn.hidden = !showPresent;
  if (showPresent && bounds.presentKey) {
    presentBtn.dataset.key = bounds.presentKey;
    presentBtn.textContent = bounds.awayFromPresent > 1
      ? `${tp('frise.back_present')} (${bounds.awayFromPresent})` : tp('frise.back_present');
  }
  histBtn.hidden = false;
  histBtn.textContent = mode === 'history' && pendingCount > 0 ? tp('te.back_list') : tp('repos.tab_history');
  histBtn.setAttribute('aria-pressed', String(mode === 'history'));
}

/**
 * @param {HTMLElement | null} stage
 * @param {Parameters<typeof errorBox>[0] | null} failed
 * @param {() => void} onRetry
 */
export function syncFailureBanner(stage, failed, onRetry) {
  const layout = stage?.parentElement?.parentElement;
  if (!layout) return;
  const old = $('.pt-fr-failed', layout);
  if (old) old.remove();
  if (!failed) return;
  stage?.before(h('div', { class: 'pt-fr-failed', role: 'status' },
    h('b', { text: tp('frise.history_failed') }), errorBox(failed),
    h('button', { class: 'btn small', type: 'button', text: tp('frise.retry'), onclick: onRetry })));
}

/**
 * @param {Record<string, any> | null} rawData
 * @param {(p: any) => string} permKey
 * @param {(p: any) => string} sessionName
 * @param {(p: any) => string} permTitle
 * @returns {Row[]}
 */
export function buildSystemRows(rawData, permKey, sessionName, permTitle) {
  const data = /** @type {Record<string, any>} */ (rawData || {});
  const row = (/** @type {string} */ key, /** @type {string} */ title, /** @type {string} */ subject, /** @type {string} */ target) => (
    /** @type {Row} */ ({ key, kind: 'system', rid: null, title, author: subject, subject: '', at: '', target }));
  /** @type {Row[]} */
  const out = SYSTEM_SECTIONS.filter(([k]) => (data[k] || []).length)
    .map(([k, title, target]) => ({ ...row(`sys-${k}`, tp(title), String(data[k].length), target), urgent: URGENT.has(k) }));
  const perms = (data.permissions || []).filter((/** @type {any} */ p) => !ptState.permSettled.has(permKey(p)));
  out.push(...permissionRows(perms, sessionName, permTitle));
  for (const d of plainDecks(data)) {
    const projects = Array.isArray(d.context_projects) ? d.context_projects.filter(Boolean) : [];
    out.push({ ...row(`doc-${d.id}`, d.title, d.thread_subject, `[data-doc="${d.id}"]`),
      deck: true, project: d.project_name || projects[0] || '', projects, color: projectColor(d.color_slot, d.color_hex) });
  }
  return out;
}
