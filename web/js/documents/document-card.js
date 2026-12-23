/*
 * Odea v2 — document-card.js: shared unified document card and preview renderer used by
 * both the global Documents tab (all-documents.js) and the thread Documents layer
 * (documents-screen.js).
 *
 * Renders a consistent, readable card with a large lead thumbnail (or document icon),
 * multi-image thumbnail strip, 2-line clamped text excerpt, version/round/draft/status
 * badges, progress bar, metadata line, and view-specific leading/trailing actions.
 */

import { tp } from '../i18n/i18n-pure.js';
import { svgIcon } from '../core/core.js';
import { thumbnail } from '../attachments/attachments.js';
import { documentVersionBadge } from '../decks/decks-pure.js';

/**
 * @typedef {{ decided: number, total: number, pct: number }} CardProgress
 * @typedef {{ label: string, cls?: string, title?: string | null }} CardBadge
 * @typedef {object} CardOptions
 * @property {number | null} [id]
 * @property {number | string | null} [threadId]
 * @property {string} [title]
 * @property {string} [tooltip]
 * @property {string | null} [href]
 * @property {((ev: Event) => void) | null} [onOpen]
 * @property {boolean} [isNew]
 * @property {boolean} [showDot]
 * @property {string | null} [newAriaLabel]
 * @property {boolean} [isSingleDoc]
 * @property {boolean} [checked]
 * @property {boolean} [cursor]
 * @property {boolean} [pinned]
 * @property {boolean} [filed]
 * @property {boolean} [underCopy]
 * @property {number | null} [versionMax]
 * @property {number | null} [round]
 * @property {boolean} [draft]
 * @property {string} [signLabel]
 * @property {string} [signClass]
 * @property {CardBadge[]} [extraBadges]
 * @property {string} [excerpt]
 * @property {number[]} [previewIds]
 * @property {string[]} [metaParts]
 * @property {string} [whatsNew]
 * @property {string} [timestamp]
 * @property {CardProgress | null} [progress]
 * @property {HTMLElement | null} [leading]
 * @property {Array<HTMLElement | null | undefined>} [actions]
 */

const ICON_PATHS = {
  text: ['M4 1.5h5.5l3 3v10h-8.5z', 'M9.5 1.5v3h3', 'M6 8h4.5', 'M6 10.5h4.5'],
  blocks: ['M3.5 2.5h9v4h-9z', 'M3.5 9.5h9v4h-9z'],
  check: ['M3.5 8.5l3 3 6-7'],
};

const MAX_STRIP_THUMBS = 4;

/**
 * Creates an element with its attributes and children; a null child is skipped.
 * @param {string} tag
 * @param {Record<string, unknown> | null | undefined} attrs
 * @param {...unknown} children
 * @returns {HTMLElement}
 */
function el(tag, attrs, ...children) {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v == null || v === false) continue;
    // className and textContent convert their value to text anyway: String() makes it explicit.
    if (k === 'class') node.className = String(v);
    else if (k === 'text') node.textContent = String(v);
    else if (v === true) node.setAttribute(k, '');
    else node.setAttribute(k, String(v));
  }
  for (const c of children) {
    if (c == null || c === false) continue;
    node.appendChild(c instanceof Node ? c : document.createTextNode(String(c)));
  }
  return node;
}

/**
 * The icon of a card, from the closed list of its paths.
 * @param {keyof typeof ICON_PATHS} kind
 * @param {number} [size]
 */
export function cardIcon(kind, size = 16) {
  return svgIcon(ICON_PATHS[kind] || ICON_PATHS.blocks, { viewBox: '0 0 16 16', size, strokeWidth: 1.25 });
}

/**
 * Builds the lead visual for a document card: a readable thumbnail when the document
 * carries preview images, or a clean document/deck icon otherwise.
 * @param {number | string | null} threadId
 * @param {number[]} previewIds
 * @param {boolean} isSingleDoc
 * @returns {HTMLElement}
 */
function buildLeadVisual(threadId, previewIds, isSingleDoc) {
  if (previewIds.length && threadId) {
    const box = el('span', { class: 'docs-r-thumb', 'aria-hidden': 'true' },
      cardIcon(isSingleDoc ? 'text' : 'blocks', 18));
    thumbnail(threadId, previewIds[0], 's').then((url) => {
      if (url && box.isConnected) {
        box.replaceChildren(el('img', { class: 'docs-r-thumb-img', alt: '', loading: 'lazy', src: url }));
      }
    }).catch(() => {});
    return box;
  }
  return el('span', { class: `doc-l-ic doc-card-ic${isSingleDoc ? ' lire' : ''}`, 'aria-hidden': 'true' },
    cardIcon(isSingleDoc ? 'text' : 'blocks', 16));
}

/**
 * Builds a thumbnail strip for multi-image documents (images after the lead thumbnail).
 * @param {number | string | null} threadId
 * @param {number[]} previewIds
 * @returns {HTMLElement | null}
 */
function buildThumbStrip(threadId, previewIds) {
  if (!threadId || previewIds.length <= 1) return null;
  const rest = previewIds.slice(1);
  const shown = rest.slice(0, MAX_STRIP_THUMBS);
  const extra = rest.length - shown.length;
  const cells = shown.map((attId) => {
    const cell = el('span', { class: 'docs-r-strip-cell', 'aria-hidden': 'true' });
    thumbnail(threadId, attId, 's').then((url) => {
      if (url && cell.isConnected) {
        cell.replaceChildren(el('img', { class: 'docs-r-strip-img', alt: '', loading: 'lazy', src: url }));
      }
    }).catch(() => {});
    return cell;
  });
  return el('span', { class: 'docs-r-strip', 'aria-hidden': 'true' },
    ...cells,
    extra > 0 ? el('span', { class: 'docs-r-strip-more', text: `+${extra}` }) : null);
}

/**
 * Builds a compact progress indicator for `to_decide` documents.
 * @param {CardProgress | null} progress
 * @returns {HTMLElement | null}
 */
function buildProgress(progress) {
  if (!progress) return null;
  const label = tp('docs.progress_decided', { n: progress.decided, m: progress.total });
  const fill = el('span', { class: 'docs-r-prog-fill' });
  fill.style.width = `${progress.pct}%`;   // the CSP refuses a style attribute
  return el('span', { class: 'docs-r-prog', title: label },
    el('span', { class: 'docs-r-prog-track' }, fill),
    el('span', { class: 'docs-r-prog-label', text: label }));
}

/**
 * Renders a unified document card shared by the global Documents tab and the thread
 * Documents layer.
 *
 * Options:
 * - id: numeric document ID (optional, sets `data-id`)
 * - threadId: numeric thread ID (used for thumbnail loading)
 * - title: document title
 * - tooltip: title attribute on the main link/button
 * - href: URL for anchor navigation (global view); omit to render a button with `onOpen`
 * - onOpen: click handler when rendered as a button (thread view)
 * - isNew: highlights the card as unread/new
 * - showDot: renders the unread dot slot (defaults to true)
 * - newAriaLabel: accessible label for the unread dot
 * - isSingleDoc: true for single-file/reading document icon styling
 * - checked: checked state (global view)
 * - cursor: keyboard cursor state (global view)
 * - pinned: pinned state (thread view)
 * - filed: filed/muted state (thread view)
 * - underCopy: nested previous-version styling (global view)
 * - versionMax: integer > 1 for `vN` badge
 * - round: integer > 1 for `Version N` badge (replaces the compact `vN` badge)
 * - draft: boolean for draft badge
 * - signLabel: primary status badge text
 * - signClass: primary status badge CSS modifier
 * - extraBadges: optional array of `{ label, cls, title? }`
 * - excerpt: plain-text 2-line preview
 * - previewIds: array of image attachment IDs
 * - metaParts: array of metadata strings joined with ` · `
 * - whatsNew: optional highlighted change summary appended to metadata
 * - timestamp: optional trailing timestamp text
 * - progress: `{ decided, total, pct }` or null
 * - leading: optional leading DOM node (e.g. checkbox wrapper)
 * - actions: optional array of trailing action DOM nodes
 * @param {CardOptions | null} [opts]
 * @returns {HTMLElement}
 */
export function buildDocumentCard(opts) {
  /** @type {CardOptions} */
  const o = opts || {};
  const {
    id = null,
    threadId = null,
    title = '',
    tooltip = '',
    href = null,
    onOpen = null,
    isNew = false,
    showDot = true,
    newAriaLabel = null,
    isSingleDoc = false,
    checked = false,
    cursor = false,
    pinned = false,
    filed = false,
    underCopy = false,
    versionMax = null,
    round = null,
    draft = false,
    signLabel = '',
    signClass = '',
    extraBadges = [],
    excerpt = '',
    previewIds = [],
    metaParts = [],
    whatsNew = '',
    timestamp = '',
    progress = null,
    leading = null,
    actions = [],
  } = o;

  const classes = ['docs-r', 'doc-card'];
  if (isNew) classes.push('neuf');
  if (checked) classes.push('coche');
  if (cursor) classes.push('curseur');
  if (pinned) classes.push('epinglee');
  if (filed) classes.push('row-line');
  if (underCopy) classes.push('docs-r-under');

  const node = el('div', {
    class: classes.join(' '),
    'data-id': id != null ? id : null,
    role: 'listitem',
  });

  const leadVisual = buildLeadVisual(threadId, previewIds, isSingleDoc);
  const strip = buildThumbStrip(threadId, previewIds);
  const excerptEl = excerpt ? el('span', { class: 'docs-r-excerpt', text: excerpt }) : null;
  const progEl = buildProgress(progress);

  const metaEl = el('span', { class: 'docs-r-m' });
  const cleanMeta = (metaParts || []).filter(Boolean);
  if (cleanMeta.length) metaEl.appendChild(document.createTextNode(cleanMeta.join(' · ')));
  if (whatsNew) {
    metaEl.appendChild(el('span', { class: 'docs-r-nv', text: `${cleanMeta.length ? ' · ' : ''}${whatsNew}` }));
  }
  if (timestamp) {
    metaEl.appendChild(el('span', { class: 'doc-card-dt', text: `${(cleanMeta.length || whatsNew) ? ' · ' : ''}${timestamp}` }));
  }

  const verBadge = documentVersionBadge({ versionMax, round });
  const badgeNodes = [
    verBadge ? el('span', { class: `doc-sign ${verBadge.cls}`, text: verBadge.text }) : null,
    draft ? el('span', { class: 'doc-sign draft', text: tp('docs.state_draft') }) : null,
    signLabel ? el('span', { class: `doc-sign ${signClass}`.trim(), text: signLabel }) : null,
    ...(extraBadges || []).filter((b) => b && b.label).map((b) => el('span', {
      class: `doc-sign ${b.cls || ''}`.trim(),
      text: b.label,
      title: b.title || null,
    })),
  ].filter(Boolean);

  const bodyCol = el('span', { class: 'docs-r-n' },
    el('span', { class: 'docs-r-t' },
      el('span', { class: 'docs-r-title', text: title }),
      ...badgeNodes),
    excerptEl,
    strip,
    (cleanMeta.length || whatsNew || timestamp || progEl)
      ? el('span', { class: 'doc-card-foot' },
        (cleanMeta.length || whatsNew || timestamp) ? metaEl : null,
        progEl)
      : null);

  const mainTag = href ? 'a' : (onOpen ? 'button' : 'span');
  /** @type {Record<string, string | null>} */
  const mainAttrs = {
    class: `docs-r-link${mainTag === 'button' ? ' doc-card-open' : ''}`,
    title: tooltip || null,
  };
  if (mainTag === 'a') mainAttrs.href = href;
  if (mainTag === 'button') mainAttrs.type = 'button';

  const mainEl = el(mainTag, mainAttrs, leadVisual, bodyCol);
  if (mainTag === 'button' && onOpen) {
    mainEl.addEventListener('click', onOpen);
  }

  if (leading) node.appendChild(leading);
  if (showDot) {
    node.appendChild(el('span', { class: 'docs-r-pt', 'aria-label': isNew ? newAriaLabel : null }));
  }
  node.appendChild(mainEl);

  const validActions = (actions || []).filter((a) => a != null);
  if (validActions.length === 1) {
    node.appendChild(validActions[0]);
  } else if (validActions.length > 1) {
    node.appendChild(el('span', { class: 'doc-card-actions' }, ...validActions));
  }

  return node;
}
