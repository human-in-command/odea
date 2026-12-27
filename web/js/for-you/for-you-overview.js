// @ts-check

import { $, h } from '../core/core.js';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.js';
import { formatDayMonth, formatHourMinute } from '../core/formats-pure.js';
import { t } from '../i18n/i18n.js';
import { doIcon, ptReadDraft, ptState, readLater, writeLater } from './for-you-shared.js';
import { dayMark } from './for-you-frieze-pure.js';
import { OVERVIEW_GROUPS, carouselOverviewGroups, isCarouselPendingKind } from './for-you-shape-pure.js';
import { tint } from './for-you-shape.js';

/** @typedef {import('./for-you-frieze-pure.js').Row} Row */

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
  if (isCarouselPendingKind(row.kind)) {
    return [row.kind === 'permission' && tp('frise.sys_permissions'), row.deck && tp('frise.deck_mark'),
      row.rid != null && ptReadDraft(row.rid) && tp('frise.draft_mark')].filter(Boolean).join(' · ') || row.excerpt || '';
  }
  if (row.kind === 'later') {
    return [tp(row.asideOrigin === 'reminded' ? 'frise.reminded_waiting' : 'frise.later_mark'),
      row.rid != null && ptReadDraft(row.rid) && tp('frise.draft_mark')].filter(Boolean).join(' · ');
  }
  const who = row.by === 'you' ? tp('frise.you') : row.by === 'auto' ? tp('frise.auto') : null;
  const body = row.answer || tp(row.by === 'you' || row.by === 'other' ? 'frise.answered' : `frise.by_${row.by || 'closed'}`);
  return [who ? h('b', { class: `pt-fr-by by-${row.by}`, text: who }) : null, who ? ' · ' : null, body,
    row.rid != null && ptReadDraft(row.rid) ? ` · ${tp('frise.draft_mark')}` : null];
}

/** @param {Row} row */
function rowBadge(row) {
  if (isCarouselPendingKind(row.kind)) return h('span', { class: 'p2-hist-badge is-unanswered', text: tp('frise.badge_unanswered') });
  if (row.kind === 'later') {
    const rem = row.asideOrigin === 'reminded';
    return h('span', { class: `p2-hist-badge ${rem ? 'is-reminded' : 'is-later'}`,
      text: tp(rem ? 'frise.badge_aside_reminded' : 'frise.badge_aside_local') });
  }
  const tag = row.by === 'withdrawn' ? 'frise.withdrawn_tag'
    : (row.by === 'closed' || row.by === 'closed_by_you') ? 'frise.closed_tag' : 'frise.badge_answered';
  return h('span', { class: `p2-hist-badge is-answered${row.by ? ` by-${row.by}` : ''}`, text: tp(tag) });
}

/**
 * @param {{ laterIds: number[], remindedCount?: number, doneCount: number, hasPrev: boolean, hasNext: boolean,
 *   onMove: (step: number) => void, onResumeLater: () => void }} opts
 * @returns {HTMLElement}
 */
export function buildEndCard({ laterIds, remindedCount = 0, doneCount, hasPrev, hasNext, onMove, onResumeLater }) {
  const laterCount = laterIds.length;
  const hasAside = laterCount > 0 || remindedCount > 0;
  const title = hasAside || doneCount ? tp(hasAside ? 'pt.pile_done_now' : 'pt.pile_all_done') : t('pt.nothing');
  const desc = remindedCount > 0
    ? tp(remindedCount === 1 ? 'frise.end_reminded_one' : 'frise.end_reminded_many', { n: remindedCount })
    : (laterCount ? '' : t('pt.hero_empty'));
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
 * @param {HTMLElement} stage
 * @param {HTMLElement} zone
 * @param {{ laterIds: number[], remindedCount?: number, doneCount: number, hasPrev: boolean, hasNext: boolean,
 *   prevSig: string, onMove: (step: number) => void, onResumeLater: () => void }} opts
 * @returns {string}
 */
export function syncEndCardSlot(stage, zone, { laterIds, remindedCount = 0, doneCount, hasPrev, hasNext, prevSig, onMove, onResumeLater }) {
  const sig = JSON.stringify([laterIds, remindedCount, doneCount, hasPrev, hasNext, currentAppLanguage()]);
  const existing = $('.p2-end-card', stage);
  if (existing && sig === prevSig) return sig;
  if (existing) existing.remove();
  zone.before(buildEndCard({ laterIds, remindedCount, doneCount, hasPrev, hasNext, onMove, onResumeLater }));
  return sig;
}

/**
 * @param {{ pendingCount: number, laterIds: number[], doneCount: number, rows?: Row[], histRows: Row[],
 *   hasMore: boolean, reading: boolean, onResumeLater: () => void,
 *   onOpenRow: (key: string) => void, onLoadMore: () => void }} opts
 * @returns {HTMLElement[]}
 */
export function buildHistoryNodes({ pendingCount, laterIds, doneCount, rows, histRows, hasMore, reading, onResumeLater, onOpenRow, onLoadMore }) {
  /** @type {HTMLElement[]} */
  const children = [];
  const laterCount = laterIds.length;
  const groups = carouselOverviewGroups(rows || histRows);
  const remindedCount = groups.counts.asideReminded;
  const hasAside = laterCount > 0 || remindedCount > 0;
  const hasAny = groups.unanswered.length + groups.aside.length + groups.answered.length > 0;
  const resumeAll = () => {
    const ids = readLater();
    writeLater([]);
    if (ids[0] != null) ptState.current = ids[0];
    onResumeLater();
  };
  if (pendingCount === 0 && (hasAside || doneCount > 0 || !hasAny)) {
    const title = hasAside || doneCount ? tp(hasAside ? 'pt.pile_done_now' : 'pt.pile_all_done') : t('pt.nothing');
    const desc = remindedCount > 0
      ? tp(remindedCount === 1 ? 'frise.end_reminded_one' : 'frise.end_reminded_many', { n: remindedCount })
      : (laterCount || doneCount ? '' : t('pt.hero_empty'));
    children.push(h('div', { class: 'p2-empty-banner pt-end' },
      h('div', { class: 'p2-empty-main' }, h('span', { class: 'pt-end-halo', 'aria-hidden': 'true' }, doIcon('coche')),
        h('div', { class: 'p2-empty-copy' }, h('h2', { class: 'pt-end-t', text: title }),
          desc ? h('p', { class: 'pt-end-p', text: desc }) : null)),
      laterCount ? h('button', { class: 'btn pt-end-resume', type: 'button',
        text: t('pt.resume_later', { quoi: t(laterCount === 1 ? 'pt.later_q_phrase_one' : 'pt.later_q_phrase_many', { n: laterCount }) }),
        onclick: resumeAll }) : null));
  }
  for (const group of OVERVIEW_GROUPS) {
    const list = groups[group];
    if (!list.length) continue;
    const headId = `p2-ov-h-${group}`;
    children.push(h('section', { class: `p2-overview-section p2-overview-${group}`, dataset: { overviewGroup: group }, 'aria-labelledby': headId },
      h('div', { class: 'p2-overview-head' },
        h('h2', { class: 'p2-overview-title', id: headId },
          tp(`frise.group_${group}`),
          h('span', { class: 'p2-overview-count', text: String(list.length) })),
        group === 'aside' && groups.counts.asideLocal > 0
          ? h('button', { class: 'btn small p2-aside-resume', type: 'button', text: tp('frise.resume_all_later'), onclick: resumeAll })
          : null),
      h('div', { class: 'p2-hist-list', role: 'list', 'aria-labelledby': headId },
        list.map((row, i) => h('button', {
          class: `p2-hist-row ${row.kind}` + (row.by ? ` by-${row.by}` : '') + (row.asideOrigin ? ` is-${row.asideOrigin}` : ''),
          type: 'button', role: 'listitem', style: tint(row.color), onclick: () => onOpenRow(row.key) },
        h('span', { class: 'p2-hist-top' }, h('i', { class: 'p2-hist-dot', 'aria-hidden': 'true' }),
          h('span', { class: 'p2-hist-sub', text: row.subject || row.title }),
          row.author ? h('span', { class: 'p2-hist-author', text: row.author }) : null,
          rowBadge(row),
          h('time', { class: 'p2-hist-time', datetime: row.at, text: historyTime(row, list[i - 1]) })),
        h('span', { class: 'p2-hist-title', text: row.author ? row.title : '' }),
        h('span', { class: 'p2-hist-meta' }, historyMeta(row)))))));
  }
  if (hasMore) {
    children.push(h('button', { class: 'btn p2-hist-more', type: 'button', disabled: reading || null,
      text: tp('frise.filter_more'), onclick: onLoadMore }));
  }
  return children;
}

/**
 * @param {{ posEl: HTMLElement | null, presentBtn: HTMLButtonElement, histBtn: HTMLButtonElement,
 *   asideBtn?: HTMLButtonElement | null, asideCount?: number,
 *   overviewGroup?: import('./for-you-shape-pure.js').OverviewGroup | null,
 *   mode: 'decisions' | 'history', openedHistory: string | null,
 *   pos: { index: number, total: number }, inPending: boolean, pendingCount: number,
 *   bounds: { atPast: boolean, awayFromPresent: number, presentKey: string | null } }} opts
 */
export function syncToolsUI({ posEl, presentBtn, histBtn, asideBtn = null, asideCount = 0, overviewGroup = null,
  mode, openedHistory, pos, inPending, pendingCount, bounds }) {
  if (posEl) {
    posEl.hidden = !(pendingCount > 0);
    posEl.textContent = posEl.hidden ? '' : (inPending ? `${pos.index} / ${pos.total}` : tp('frise.unanswered_pill', { n: pendingCount }));
    posEl.setAttribute?.('aria-label', tp('frise.open_unanswered'));
    posEl.setAttribute?.('aria-pressed', String(mode === 'history' && !openedHistory && overviewGroup === 'unanswered'));
  }
  if (asideBtn) {
    const showAside = asideCount > 0;
    asideBtn.hidden = !showAside;
    if (showAside) {
      asideBtn.textContent = tp('frise.aside_pill', { n: asideCount });
      asideBtn.setAttribute('aria-label', tp('frise.open_aside'));
      asideBtn.setAttribute('aria-pressed', String(mode === 'history' && !openedHistory && overviewGroup === 'aside'));
    }
  }
  const showPresent = mode === 'decisions' && !openedHistory && bounds.atPast && !!bounds.presentKey;
  presentBtn.hidden = !showPresent;
  if (showPresent && bounds.presentKey) {
    presentBtn.dataset.key = bounds.presentKey;
    const label = tp(pendingCount > 0 ? 'frise.back_open' : 'frise.back_end');
    presentBtn.textContent = bounds.awayFromPresent > 1 ? `${label} (${bounds.awayFromPresent})` : label;
  }
  histBtn.hidden = false;
  histBtn.textContent = mode === 'history' && pendingCount > 0 ? tp('te.back_list') : tp('repos.tab_history');
  histBtn.setAttribute('aria-pressed', String(mode === 'history'));
}

/**
 * @param {{ presentBtn: HTMLButtonElement | null, asideBtn: HTMLButtonElement | null, histBtn: HTMLButtonElement | null }} state
 * @param {{ onPresent: (key: string) => void, onAside: () => void, onUnanswered: () => void, onHistory: () => void }} handlers
 */
export function ensureOverviewTools(state, { onPresent, onAside, onUnanswered, onHistory }) {
  const slot = $('#view-pourtoi .p2-hist-slot');
  const posEl = $('#view-pourtoi .p2-queue-pos');
  if (posEl && !posEl.dataset.p2Wired) {
    posEl.dataset.p2Wired = '1';
    posEl.addEventListener('click', onUnanswered);
  }
  if (!state.presentBtn) {
    state.presentBtn = /** @type {HTMLButtonElement} */ (h('button', {
      class: 'p2-present-btn', type: 'button', hidden: true,
      onclick: () => { if (state.presentBtn?.dataset.key) onPresent(state.presentBtn.dataset.key); },
    }));
  }
  if (!state.asideBtn) {
    state.asideBtn = /** @type {HTMLButtonElement} */ (h('button', {
      class: 'p2-aside-btn', type: 'button', hidden: true, onclick: onAside,
    }));
  }
  if (!state.histBtn) {
    state.histBtn = /** @type {HTMLButtonElement} */ (h('button', {
      class: 'p2-hist-btn', type: 'button', onclick: onHistory,
    }));
  }
  if (slot) {
    if (state.presentBtn.parentElement !== slot) slot.appendChild(state.presentBtn);
    if (state.asideBtn.parentElement !== slot) slot.appendChild(state.asideBtn);
    if (state.histBtn.parentElement !== slot) slot.appendChild(state.histBtn);
  }
  return { posEl, presentBtn: state.presentBtn, asideBtn: state.asideBtn, histBtn: state.histBtn };
}
