import { tp } from '../i18n/i18n-pure.js';
import { clear, errorBox, h, readFile, doSessionName, when } from '../core/core.ts';
import { openDialog } from '../core/dialog.ts';
import { attachmentAuthor, attachmentName, attachmentPath, attachmentSize, readableSize } from '../attachments/attachments-pure.js';
import { detectAttachmentReader } from './readers-pure.ts';
import { wireMarkdownReader } from './readers-shared.ts';
import { mountDocx, mountPdf, mountSpreadsheet } from './readers-office.ts';
import { mountPptx } from './readers-pptx.ts';
import {
  mountCode, mountDiff, mountEpub, mountJson, mountMarkdownRich, mountOdf, mountSvg,
  mountZip,
} from './readers-text-archives.ts';

import type { ReaderInfo } from './readers-pure.ts';
import type { ReaderContext } from './readers-shared.ts';

export type ReaderAttachment = {
  id?: number | string;
  name?: string;
  nom?: string;
  type?: string;
  content_type?: string;
  size?: number;
  author?: unknown;
  auteur?: unknown;
  created_at?: string | null;
};

export type InlineOptions = {
  num?: number | string;
  compact?: boolean;
  legende?: string;
  telecharger?: (status: HTMLElement) => void;
};

export type OpenOptions = {
  telecharger?: ((attachment: ReaderAttachment) => void) | null;
};

export { wireMarkdownReader };

const bytesCache = new Map<string, Promise<ArrayBuffer>>();
const BYTES_CACHE_MAX = 24;

function readBytesAttachment(tid: number | string, id: number | string | undefined): Promise<ArrayBuffer> {
  const key = `${tid}/${id}`;
  let p = bytesCache.get(key);
  if (!p) {
    if (bytesCache.size >= BYTES_CACHE_MAX) {
      const keyFirst = bytesCache.keys().next().value;
      if (keyFirst !== undefined) bytesCache.delete(keyFirst);
    }
    // Both callers pass the attachment's own id, the same id the cache key is built from.
    p = readFile(attachmentPath(tid, id as number | string)).then((b) => b.arrayBuffer());
    bytesCache.set(key, p);
    p.catch(() => bytesCache.delete(key));
  }
  return p;
}

async function mountModeReader(info: ReaderInfo, fileName: string, buffer: ArrayBuffer, ctx: ReaderContext): Promise<(() => void) | null | undefined> {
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

export function inlineReaderCard(tid: number | string, attachment: ReaderAttachment, opts: InlineOptions = {}): HTMLElement | null {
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
    onclick: (ev: Event) => {
      ev.stopPropagation();
      openReaderAttachment(tid, attachment, { telecharger: dl ? () => dl() : null });
    },
  });
  const btnDl = dl ? h('button', {
    class: 'btn small', type: 'button', text: tp('de.download'),
    title: tp('pieces.save_file', { nom: fileName }),
    onclick: (ev: Event) => { ev.stopPropagation(); dl(); },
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
  let obsVis: IntersectionObserver | null = null;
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

let openReader: { fermer: () => void } | null = null;

export async function openReaderAttachment(tid: number | string, attachment: ReaderAttachment, opts: OpenOptions = {}): Promise<boolean> {
  const info = detectAttachmentReader(attachment);
  if (!info) return false;
  if (openReader) openReader.fermer();

  const fileName = attachmentName(attachment);
  const fileSize = attachmentSize(attachment);
  const fileAuthor = attachmentAuthor(attachment);

  const focusBefore = document.activeElement as HTMLElement | null;
  let alive = true;
  let cleanMode: (() => void) | null | undefined = null;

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
  let dlg: ReturnType<typeof openDialog> | null = null;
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
