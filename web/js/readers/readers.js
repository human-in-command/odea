/*
 * Odea v2 — the user's interface, readers.js:
 * 100% pure front-end universal viewer entry point for rich attachments (`inlineReaderCard`,
 * `openReaderAttachment`, `wireMarkdownReader`).
 *
 * Format-specific mounters live in `readers-office.js` (PDF, Word, Spreadsheets, PowerPoint)
 * and `readers-text-archives.js` (ODF, EPUB, ZIP, code, diff, JSON, SVG, Markdown); vendored
 * script loaders and strict DOM sanitization live in `readers-shared.js`.
 */

import { tp } from '../i18n/i18n-pure.js';
import { clear, errorBox, h, readFile, doSessionName, when } from '../core/core.js';
import { openDialog } from '../core/dialog.js';
import { attachmentAuthor, attachmentName, attachmentPath, attachmentSize, readableSize } from '../attachments/attachments-pure.js';
import { detectAttachmentReader } from './readers-pure.js';
import { wireMarkdownReader } from './readers-shared.js';
import { mountDocx, mountPdf, mountSpreadsheet } from './readers-office.js';
import { mountPptx } from './readers-pptx.js';
import {
  mountCode, mountDiff, mountEpub, mountJson, mountMarkdownRich, mountOdf, mountSvg,
  mountZip,
} from './readers-text-archives.js';

/**
 * @typedef {import('./readers-shared.js').ReaderContext} ReaderContext
 * @typedef {import('./readers-pure.js').ReaderInfo} ReaderInfo
 */

/**
 * An attachment as the readers see it: the fields of its server record that they use.
 * @typedef {{
 *   id?: number | string, name?: string, nom?: string, type?: string, content_type?: string,
 *   size?: number, author?: unknown, auteur?: unknown, created_at?: string | null
 * }} ReaderAttachment
 */

/**
 * Options of `inlineReaderCard`: `num` the attachment's number in the thread, `compact` a
 * smaller card without the date and author, `legende` its caption, `telecharger` its download.
 * @typedef {{
 *   num?: number | string, compact?: boolean, legende?: string,
 *   telecharger?: (status: HTMLElement) => void
 * }} InlineOptions
 */

/**
 * Options of `openReaderAttachment`: `telecharger` the download of the attachment, if offered.
 * @typedef {{ telecharger?: ((attachment: ReaderAttachment) => void) | null }} OpenOptions
 */

export { wireMarkdownReader };

// ==================== UNIVERSAL ENTRY POINT ====================

/** @type {Map<string, Promise<ArrayBuffer>>} */
const bytesCache = new Map();
const BYTES_CACHE_MAX = 24;

/**
 * The bytes of an attachment, read once and kept for the last 24 attachments.
 * @param {number | string} tid
 * @param {number | string | undefined} id
 * @returns {Promise<ArrayBuffer>}
 */
function readBytesAttachment(tid, id) {
  const key = `${tid}/${id}`;
  let p = bytesCache.get(key);
  if (!p) {
    if (bytesCache.size >= BYTES_CACHE_MAX) {
      const keyFirst = bytesCache.keys().next().value;
      if (keyFirst !== undefined) bytesCache.delete(keyFirst);
    }
    // Both callers pass the attachment's own id, the same id the cache key is built from.
    p = readFile(attachmentPath(tid, /** @type {number | string} */ (id))).then((b) => b.arrayBuffer());
    bytesCache.set(key, p);
    p.catch(() => bytesCache.delete(key));
  }
  return p;
}

/**
 * Mounts the reader of the detected mode, and resolves with its cleanup (or null).
 * @param {ReaderInfo} info
 * @param {string} fileName
 * @param {ArrayBuffer} buffer
 * @param {ReaderContext} ctx
 * @returns {Promise<(() => void) | null | undefined>}
 */
async function mountModeReader(info, fileName, buffer, ctx) {
  if (info.mode === 'pdf') return mountPdf(buffer, ctx);
  if (info.mode === 'docx') return mountDocx(buffer, ctx);
  if (info.mode === 'tableur') return mountSpreadsheet(buffer, fileName, ctx);
  if (info.mode === 'pptx') return mountPptx(buffer, ctx);
  if (info.mode === 'odf') return mountOdf(buffer, ctx);
  if (info.mode === 'epub') return mountEpub(buffer, ctx);
  if (info.mode === 'zip') return mountZip(buffer, ctx);
  const text = new TextDecoder('utf-8', { fatal: false }).decode(buffer);
  if (info.mode === 'svg') return mountSvg(buffer, text, ctx);
  if (info.mode === 'json') return mountJson(text, info, ctx);
  if (info.mode === 'diff') return mountDiff(text, ctx);
  if (info.mode === 'markdown') return mountMarkdownRich(text, ctx);
  return mountCode(text, info, ctx);
}

/**
 * Renders directly in place (`inline: true`) the full interactive reader of an attachment,
 * already open without a prior click, with an "⤢ Agrandir" button to switch to a full-screen
 * modal if wanted.
 * @param {number | string} tid
 * @param {ReaderAttachment} attachment
 * @param {InlineOptions} [opts]
 * @returns {HTMLElement | null}
 */
export function inlineReaderCard(tid, attachment, opts = {}) {
  const info = detectAttachmentReader(attachment);
  if (!info) return null;

  const fileName = attachmentName(attachment);
  const fileSize = attachmentSize(attachment);
  const fileAuthor = attachmentAuthor(attachment);

  const status = h('div', { class: 'attachment-stat', role: 'status' });
  const tools = h('div', { class: 'lct-tools' });
  const body = h('div', { class: 'lct-inline-body' },
    h('div', { class: 'lct-state', role: 'status', text: tp('lect.loading_file', { nom: fileName }) }));

  const chunksMeta = [
    readableSize(fileSize),
    opts.num ? `#${opts.num}` : null,
    !opts.compact && fileAuthor ? doSessionName(fileAuthor) : null,
    !opts.compact && attachment.created_at ? when(attachment.created_at) : null,
  ].filter(Boolean).join(' · ');

  const download = opts.telecharger;
  const dl = download ? () => download(status) : null;
  const enlargeBtn = h('button', {
    class: 'btn small', type: 'button', text: tp('lect.enlarge'),
    title: tp('lect.open_fullscreen', { nom: fileName }),
    onclick: (/** @type {Event} */ ev) => {
      ev.stopPropagation();
      openReaderAttachment(tid, attachment, { telecharger: dl ? () => dl() : null });
    },
  });
  const btnDl = dl ? h('button', {
    class: 'btn small', type: 'button', text: tp('de.download'),
    title: tp('pieces.save_file', { nom: fileName }),
    onclick: (/** @type {Event} */ ev) => { ev.stopPropagation(); dl(); },
  }) : null;

  const top = h('header', { class: 'lct-inline-top' },
    h('div', { class: 'lct-info' },
      h('span', { class: 'lct-badge', text: info.etiquette }),
      h('div', { class: 'lct-titles' },
        h('div', { class: 'lct-name', text: fileName, title: fileName }),
        chunksMeta ? h('div', { class: 'lct-meta', text: chunksMeta }) : null)),
    tools,
    h('div', { class: 'lct-actions' }, enlargeBtn, btnDl));

  const root = h('section', {
    class: `lct-inline${opts.compact ? ' compact' : ''}`,
    dataset: { mode: info.mode },
    'aria-label': `${info.etiquette} ${fileName}`,
  },
  top,
  opts.legende ? h('p', { class: 'pfc-leg lct-inline-leg', text: opts.legende }) : null,
  body,
  status);

  let gone = false;
  /** @type {IntersectionObserver | null} */
  let obsVis = null;
  const startUp = async () => {
    if (gone) return;
    gone = true;
    if (obsVis) { obsVis.disconnect(); obsVis = null; }
    try {
      const buffer = await readBytesAttachment(tid, attachment.id);
      await mountModeReader(info, fileName, buffer, {
        tools,
        body,
        isOpen: () => true,
        inline: true,
      });
    } catch (e) {
      clear(body).appendChild(h('div', { class: 'lct-state' }, errorBox(e)));
    }
  };

  if (typeof IntersectionObserver !== 'undefined') {
    obsVis = new IntersectionObserver((entries) => {
      if (entries.some((e) => e.isIntersecting)) startUp();
    }, { rootMargin: '1200px 0px' });
    obsVis.observe(root);
    if (typeof requestAnimationFrame === 'function') {
      requestAnimationFrame(() => {
        if (!gone && root.isConnected) {
          const r = root.getBoundingClientRect();
          if (r.top < (window.innerHeight || 900) + 1200) startUp();
        }
      });
    }
  } else {
    startUp();
  }

  return root;
}

/**
 * The reader currently open in the full-screen viewer, if any: its `fermer` closes it.
 * @type {{ fermer: () => void } | null}
 */
let openReader = null;

/**
 * Opens `attachment` in the full-screen viewer suited to its format.
 * @param {number | string} tid
 * @param {ReaderAttachment} attachment
 * @param {OpenOptions} [opts]
 * @returns {Promise<boolean>} false when the attachment has no rich reader
 */
export async function openReaderAttachment(tid, attachment, opts = {}) {
  const info = detectAttachmentReader(attachment);
  if (!info) return false;
  if (openReader) openReader.fermer();

  const fileName = attachmentName(attachment);
  const fileSize = attachmentSize(attachment);
  const fileAuthor = attachmentAuthor(attachment);

  const focusBefore = /** @type {HTMLElement|null} */ (document.activeElement);
  let alive = true;
  /** @type {(() => void) | null | undefined} */
  let cleanMode = null;

  const tools = h('div', { class: 'lct-tools' });
  const body = h('div', { class: 'lct-body' },
    h('div', { class: 'lct-state', role: 'status', text: tp('lect.opening_file', { nom: fileName }) }));

  const chunksMeta = [
    readableSize(fileSize),
    fileAuthor ? doSessionName(fileAuthor) : null,
    attachment.created_at ? when(attachment.created_at) : null,
  ].filter(Boolean).join(' · ');

  const download = opts.telecharger;
  const btnDl = download ? h('button', {
    class: 'btn small', type: 'button', text: tp('de.download'),
    title: tp('pieces.save_file', { nom: fileName }),
    onclick: () => download(attachment),
  }) : null;
  const closeBtn = h('button', {
    class: 'btn small', type: 'button', text: tp('lect.close_x'),
    title: tp('lect.close_viewer'),
  });

  const top = h('header', { class: 'lct-top' },
    h('div', { class: 'lct-info' },
      h('span', { class: 'lct-badge', text: info.etiquette }),
      h('div', { class: 'lct-titles' },
        h('div', { class: 'lct-name', text: fileName, title: fileName }),
        chunksMeta ? h('div', { class: 'lct-meta', text: chunksMeta }) : null)),
    tools,
    h('div', { class: 'lct-actions' }, btnDl, closeBtn));

  const frame = h('div', { class: 'lct-frame' }, top, body);
  /** @type {ReturnType<typeof openDialog> | null} */
  let dlg = null;
  const close = () => {
    if (!alive) return;
    alive = false;
    openReader = null;
    if (cleanMode) { try { cleanMode(); } catch (e) { /* ignore */ } }
    if (dlg) dlg.close({ restoreFocus: true });
  };

  closeBtn.addEventListener('click', close);
  openReader = { fermer: close };
  dlg = openDialog({
    role: 'dialog',
    modal: true,
    label: fileName,
    backdropClass: 'lct-veil',
    panelEl: frame,
    rootClass: 'lct-open',
    returnFocus: focusBefore,
    initialFocus: () => closeBtn,
    closeOnBackdrop: false,
    onClose: () => {
      if (!alive) return;
      alive = false;
      openReader = null;
      if (cleanMode) { try { cleanMode(); } catch (e) { /* ignore */ } }
    },
  });

  try {
    const buffer = await readBytesAttachment(tid, attachment.id);
    if (!alive) return true;
    cleanMode = await mountModeReader(info, fileName, buffer, { tools, body, isOpen: () => alive, inline: false });
  } catch (e) {
    if (alive) clear(body).appendChild(h('div', { class: 'lct-state' }, errorBox(e)));
  }
  return true;
}
