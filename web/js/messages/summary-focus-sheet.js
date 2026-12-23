/*
 * Odea v2 — summary-focus-sheet.js:
 * Focus reading sheet (Hybrid A + C) for long agent messages with a summary, plus shared
 * monochrome Editorial SVG icons used by the inline summary accordion (`messages-card.js`).
 *
 * Opens a centered editorial reading dialog (`z-index: 95`, strictly below `viewer.js`
 * fullscreen Mermaid/image lightbox at `z-index: 100`), renders full Markdown + lazy
 * Mermaid/KaTeX blocks, supports "Quote in thread" on any selected passage inside the
 * sheet, and honours 2-stage Escape (closes fullscreen lightbox first, then Focus sheet).
 *
 * Native ES module, zero bundler, DOM-node construction only, zero emojis.
 */

import { h, sessionStyle } from '../core/core.js';
import { openDialog } from '../core/dialog.js';
import { tp } from '../i18n/i18n-pure.js';
import { excerpt, passageOf } from '../composer/quote-pure.js';

/**
 * @typedef {ReturnType<typeof openDialog>} DialogHandle
 */

/**
 * The sheet as the caller opens it: the message, its body and the labels of its head.
 * @typedef {{
 *   message: { id?: number | string, author?: { session_code?: string | null, repo?: string | null } | null, summary?: unknown } | null,
 *   bodyText: string, renderText: (text: string) => unknown[], renderLazyBlocks: (el: Element) => void,
 *   authorLabel?: string | null, roleLabel?: string | null, timeLabel?: string | null,
 *   canReply?: boolean, onReply?: (() => void) | null, onQuote?: ((passage: string) => void) | null,
 *   returnFocusEl?: HTMLElement | null
 * }} FocusSheetOptions
 */

/**
 * The quote part of the sheet: its footer, the selection it shows, and the passage kept.
 * @typedef {{
 *   canQuote: boolean, bodyEl: HTMLElement, footEl: HTMLElement | null, quoteHint: HTMLElement | null,
 *   quotePreview: HTMLElement | null, quoteBtn: HTMLElement | null, selectedPassage: string
 * }} QuoteState
 */

const NS_SVG = 'http://www.w3.org/2000/svg';

/**
 * @param {number} size
 * @param {string} cls
 * @param {string[]} paths
 * @returns {SVGSVGElement}
 */
function makeSvg(size, cls, paths) {
  /** @type {SVGSVGElement} */
  const svg = document.createElementNS(NS_SVG, 'svg');
  for (const [k, v] of [['viewBox', '0 0 16 16'], ['width', String(size)], ['height', String(size)],
    ['fill', 'none'], ['stroke', 'currentColor'], ['stroke-width', '1.5'],
    ['stroke-linecap', 'round'], ['stroke-linejoin', 'round'], ['aria-hidden', 'true'],
    ['class', cls]]) {
    svg.setAttribute(k, v);
  }
  for (const d of paths) {
    const p = document.createElementNS(NS_SVG, 'path');
    p.setAttribute('d', d);
    svg.appendChild(p);
  }
  return svg;
}

/** Monochrome chevron-down SVG for expanding a collapsed summary card. */
export const chevronDownIcon = () => makeSvg(13, 'ic-acc-chev', ['M4 6l4 4 4-4']);

/** Monochrome chevron-up SVG for collapsing an expanded accordion back to summary. */
export const chevronUpIcon = () => makeSvg(13, 'ic-acc-chev', ['M4 10l4-4 4 4']);

/** Monochrome diagonal expand (`⤢`) SVG for opening the Focus reading sheet. */
export const focusExpandIcon = () => makeSvg(13, 'ic-focus', [
  'M9.5 2.5h4v4',
  'M13.5 2.5L8.8 7.2',
  'M6.5 13.5h-4v-4',
  'M2.5 13.5l4.7-4.7',
]);

const replyArrowIcon = () => makeSvg(14, 'ic-sfs-reply', [
  'M6.5 3.5L2.5 7.5l4 4',
  'M2.5 7.5h7a4 4 0 0 1 4 4v1',
]);

const quoteMarksIcon = () => makeSvg(14, 'ic-sfs-quote', [
  'M3.5 8.5h3v3h-3z',
  'M3.5 8.5c0-2.2 1.1-3.6 3-4.2',
  'M9.5 8.5h3v3h-3z',
  'M9.5 8.5c0-2.2 1.1-3.6 3-4.2',
]);

const closeCrossIcon = () => makeSvg(15, 'ic-sfs-close', ['M4 4l8 8', 'M12 4l-8 8']);

/** @type {{ veil: HTMLElement, sheet: HTMLElement, close: (o?: { restoreFocus?: boolean }) => void } | null} */
let activeSheet = null;

/**
 * Extracts a cleaned non-empty passage from the browser's current Selection when that
 * selection lies inside `container`; returns `''` otherwise.
 * @param {Element} container
 * @returns {string}
 */
function selectionInside(container) {
  if (!container || typeof window === 'undefined' || typeof window.getSelection !== 'function') return '';
  const sel = window.getSelection();
  if (!sel || sel.isCollapsed || !sel.rangeCount) return '';
  const range = sel.getRangeAt(0);
  if (!container.contains(range.commonAncestorContainer)) return '';
  return passageOf(sel.toString());
}

/**
 * The head of the sheet: the author (in the session's color), the role, the time, and the
 * actions (reply, close).
 * @param {{ authorLabel?: string | null, roleLabel?: string | null, timeLabel?: string | null,
 *   col: string | null, replyBtn: HTMLElement | null, closeBtn: HTMLElement }} parts
 * @returns {HTMLElement}
 */
function buildFocusHead({ authorLabel, roleLabel, timeLabel, col, replyBtn, closeBtn }) {
  return h('header', { class: 'sfs-head' },
    h('div', { class: 'sfs-who' },
      col ? h('span', { class: 'sess-dot', style: col, 'aria-hidden': 'true' }) : null,
      h('div', { class: 'sfs-ident' },
        h('div', { class: 'sfs-title-row' },
          h('h2', { id: 'sfs-title', class: 'sfs-author', style: col || null, text: authorLabel || '—' }),
          roleLabel ? h('span', { class: 'sfs-role', text: roleLabel }) : null),
        timeLabel ? h('span', { class: 'sfs-time', text: timeLabel }) : null)),
    h('div', { class: 'sfs-head-actions' }, replyBtn, closeBtn));
}

/**
 * The quote footer: a hint, then the preview and button once a passage is selected.
 * @returns {{ footEl: HTMLElement, quoteHint: HTMLElement, quotePreview: HTMLElement, quoteBtn: HTMLElement }}
 */
function buildQuoteFooter() {
  const quoteHint = h('span', { class: 'sfs-quote-hint' },
    quoteMarksIcon(),
    h('span', { text: tp('msg.focus_quote_hint') }));
  const quotePreview = h('span', { class: 'sfs-quote-preview', hidden: true });
  const quoteBtn = h('button', {
    class: 'btn small primary sfs-quote-btn',
    type: 'button',
    hidden: true,
    title: tp('msg.focus_quote_tip'),
  }, quoteMarksIcon(), h('span', { text: tp('msg.focus_quote_btn') }));
  // Keep browser selection intact until click runs (mouse & touch).
  quoteBtn.addEventListener('mousedown', (/** @type {Event} */ ev) => ev.preventDefault());
  const footEl = h('footer', { class: 'sfs-foot' }, quoteHint, quotePreview, quoteBtn);
  return { footEl, quoteHint, quotePreview, quoteBtn };
}

/**
 * Shows the current selection in the quote footer, or the hint when there is none.
 * @param {QuoteState} Q
 */
function syncSelection(Q) {
  if (!Q.canQuote || !Q.footEl) return;
  const text = selectionInside(Q.bodyEl);
  Q.selectedPassage = text;
  const has = !!text;
  Q.footEl.classList.toggle('has-selection', has);
  if (Q.quoteHint) Q.quoteHint.hidden = has;
  if (Q.quotePreview) Q.quotePreview.hidden = !has;
  if (Q.quoteBtn) Q.quoteBtn.hidden = !has;
  if (has && Q.quotePreview) {
    Q.quotePreview.textContent = `« ${excerpt(text, 92)} »`;
    Q.quotePreview.title = text;
  }
}

/**
 * Whether a fullscreen lightbox (the viewer) is above the sheet.
 * @returns {boolean}
 */
function isLightboxAbove() {
  return document.documentElement.classList.contains('video-open')
    || document.querySelectorAll('.video-view').length > 0;
}

/**
 * Opens the editorial Focus reading sheet for a long message with a summary.
 * Only one Focus sheet can be open at a time (reopening replaces any previous sheet).
 * @param {FocusSheetOptions} options
 */
export function openFocusSheet({
  message,
  bodyText,
  renderText,
  renderLazyBlocks,
  authorLabel,
  roleLabel,
  timeLabel,
  canReply = false,
  onReply = null,
  onQuote = null,
  returnFocusEl = null,
}) {
  if (activeSheet) activeSheet.close({ restoreFocus: false });

  // activeElement is typed Element; the focus-return target is an HTMLElement.
  const prevFocus = /** @type {HTMLElement | null} */ (returnFocusEl || (typeof document !== 'undefined' ? document.activeElement : null));
  const a = message && message.author;
  const col = a && a.session_code ? sessionStyle(a.session_code, a.repo) : null;
  const summaryText = message && typeof message.summary === 'string' ? message.summary.trim() : '';

  const closeBtn = h('button', {
    class: 'sfs-icon-btn sfs-close',
    type: 'button',
    'aria-label': tp('msg.focus_close_aria'),
    title: tp('msg.focus_close_tip'),
  }, closeCrossIcon());
  const replyBtn = canReply && typeof onReply === 'function'
    ? h('button', {
      class: 'sfs-btn sfs-reply',
      type: 'button',
      title: tp('msg.focus_reply_tip'),
    }, replyArrowIcon(), h('span', { text: tp('msg.focus_reply') }))
    : null;
  const head = buildFocusHead({ authorLabel, roleLabel, timeLabel, col, replyBtn, closeBtn });

  const bodyEl = h('div', { class: 'sfs-body msg-body' }, renderText(bodyText));
  const scrollEl = h('div', { class: 'sfs-scroll' },
    summaryText ? h('div', { class: 'sfs-summary' },
      h('span', { class: 'sfs-summary-lbl', text: tp('msg.summary_label') }),
      h('p', { class: 'sfs-summary-txt', text: summaryText })) : null,
    bodyEl);

  const canQuote = canReply && typeof onQuote === 'function';
  /** @type {QuoteState} */
  const Q = { canQuote, bodyEl, footEl: null, quoteHint: null, quotePreview: null, quoteBtn: null, selectedPassage: '' };
  if (canQuote) Object.assign(Q, buildQuoteFooter());

  const sheet = h('section', {
    class: 'sfs-sheet',
    style: col || null,
    dataset: message && message.id != null ? { mid: String(message.id) } : null,
  }, head, scrollEl, Q.footEl);

  /** @type {DialogHandle | null} */
  let dlg = null;
  const onSelectionChange = () => syncSelection(Q);
  const cleanup = () => {
    if (activeSheet && activeSheet.sheet === sheet) activeSheet = null;
    if (canQuote) {
      document.removeEventListener('selectionchange', onSelectionChange);
      bodyEl.removeEventListener('mouseup', onSelectionChange);
      bodyEl.removeEventListener('keyup', onSelectionChange);
    }
  };
  /** @param {{ restoreFocus?: boolean }} [opts] */
  const close = ({ restoreFocus = true } = {}) => {
    if (!dlg || !dlg.isOpen()) return;
    dlg.close({ restoreFocus, reason: 'close' });
  };

  if (canQuote) {
    document.addEventListener('selectionchange', onSelectionChange);
    bodyEl.addEventListener('mouseup', onSelectionChange);
    bodyEl.addEventListener('keyup', onSelectionChange);
  }

  dlg = openDialog({
    role: 'dialog',
    modal: true,
    labelledBy: 'sfs-title',
    backdropClass: 'sfs-veil',
    panelEl: sheet,
    rootClass: 'sfs-open',
    returnFocus: prevFocus,
    initialFocus: () => closeBtn,
    shouldIgnoreKey: () => isLightboxAbove(),
    onClose: cleanup,
  });

  closeBtn.addEventListener('click', () => close({ restoreFocus: true }));
  if (replyBtn && onReply) {
    replyBtn.addEventListener('click', () => {
      close({ restoreFocus: false });
      onReply();
    });
  }
  if (Q.quoteBtn && onQuote) {
    Q.quoteBtn.addEventListener('click', () => {
      const passage = Q.selectedPassage || selectionInside(bodyEl);
      if (!passage) return;
      if (typeof window !== 'undefined' && typeof window.getSelection === 'function') {
        window.getSelection()?.removeAllRanges();
      }
      close({ restoreFocus: false });
      onQuote(passage);
    });
  }

  activeSheet = { veil: dlg.backdrop, sheet, close };
  if (typeof renderLazyBlocks === 'function') renderLazyBlocks(bodyEl);
  return activeSheet;
}
