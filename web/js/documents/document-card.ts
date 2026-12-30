
import { tp } from '../i18n/i18n-pure.ts';
import { svgIcon } from '../core/core.ts';
import { thumbnail } from '../attachments/attachments.ts';
import { documentVersionBadge } from '../decks/decks-pure.ts';

export type CardProgress = { decided: number, total: number, pct: number, label?: string };
export type CardBadge = { label: string, cls?: string, title?: string | null };
export type CardOptions = {
  id?: number | null;
  threadId?: number | string | null;
  title?: string;
  tooltip?: string;
  href?: string | null;
  onOpen?: ((ev: Event) => void) | null;
  isNew?: boolean;
  showDot?: boolean;
  newAriaLabel?: string | null;
  isSingleDoc?: boolean;
  checked?: boolean;
  cursor?: boolean;
  pinned?: boolean;
  filed?: boolean;
  underCopy?: boolean;
  versionMax?: number | null;
  round?: number | null;
  draft?: boolean;
  inPreparation?: boolean;
  signLabel?: string;
  signClass?: string;
  extraBadges?: CardBadge[];
  excerpt?: string;
  previewIds?: number[];
  metaParts?: string[];
  whatsNew?: string;
  timestamp?: string;
  progress?: CardProgress | null;
  leading?: HTMLElement | null;
  actions?: Array<HTMLElement | null | undefined>;
};

const ICON_PATHS = {
  text: ['M4 1.5h5.5l3 3v10h-8.5z', 'M9.5 1.5v3h3', 'M6 8h4.5', 'M6 10.5h4.5'],
  blocks: ['M3.5 2.5h9v4h-9z', 'M3.5 9.5h9v4h-9z'],
  check: ['M3.5 8.5l3 3 6-7'],
};

const MAX_STRIP_THUMBS = 4;

function el(tag: string, attrs: Record<string, unknown> | null | undefined, ...children: unknown[]): HTMLElement {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v == null || v === false) continue;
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

export function cardIcon(kind: keyof typeof ICON_PATHS, size: number = 16) {
  return svgIcon(ICON_PATHS[kind] || ICON_PATHS.blocks, { viewBox: '0 0 16 16', size, strokeWidth: 1.25 });
}

function buildLeadVisual(threadId: number | string | null, previewIds: number[], isSingleDoc: boolean): HTMLElement {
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

function buildThumbStrip(threadId: number | string | null, previewIds: number[]): HTMLElement | null {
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

function buildProgress(progress: CardProgress | null): HTMLElement | null {
  if (!progress) return null;
  const label = progress.label || tp('docs.progress_decided', { n: progress.decided, m: progress.total });
  const fill = el('span', { class: 'docs-r-prog-fill' });
  fill.style.width = `${progress.pct}%`; // CSP forbids inline style attributes.
  return el('span', { class: 'docs-r-prog', title: label },
    el('span', { class: 'docs-r-prog-track' }, fill),
    el('span', { class: 'docs-r-prog-label', text: label }));
}

export function buildDocumentCard(opts?: CardOptions | null): HTMLElement {
  const o: CardOptions = opts || {};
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
    inPreparation = false,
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
  if (inPreparation) classes.push('is-preparation');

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
  const mainAttrs: Record<string, string | null> = {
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
