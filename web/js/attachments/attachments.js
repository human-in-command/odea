
import { tp } from '../i18n/i18n-pure.js';
import { clear, h } from '../core/core.js';
import { recordImages } from '../viewer/viewer.js';
import { detectAttachmentReader } from '../readers/readers-pure.js';
import { inlineReaderCard, openReaderAttachment } from '../readers/readers.js';
import { lineKind, label, archivedLabel, lineLabel, rendered, readableSize,
  lineHead } from './attachments-pure.js';
import { icon, pinIcon, download, videoReader, audioReader, cutLesMedia, TEXT_MAX,
  wireMarkdown, textReader, zoneVideo, enlargeImage, imageFrame, readPreview,
  thumbnail, readPdf } from './attachments-media.js';
import { fileCard } from './attachments-cards.js';
import { readPreference, displayGroup, attachmentsZone, filesAttach,
  forbidOpeningFile, wireRepo } from './attachments-composer.js';

/** @typedef {import('./attachments-types-pure.js').Attachment} Attachment */
/** @typedef {import('./attachments-carrier-pure.js').ThreadMessage} ThreadMessage */
/**
 * @typedef {ThreadMessage & { id: number, thread_id: number }} CardMessage
 * @typedef {CardMessage & { attachment: NonNullable<CardMessage['attachment']> }} LineMessage
 */

export {
  icon, pinIcon, download, videoReader, audioReader, TEXT_MAX, wireMarkdown,
  textReader, zoneVideo, enlargeImage, imageFrame, readPreview, thumbnail, readPdf,
  fileCard, readPreference, displayGroup, attachmentsZone, filesAttach,
  forbidOpeningFile, wireRepo,
};

/**
 * @param {CardMessage} m
 * @returns {HTMLElement | null}
 */
export function attachmentEl(m) {
  const p = m.attachment;
  if (p && p.archived) {
    return h('div', { class: 'attachment-archived', role: 'note', title: tp('pieces.archived_tip') },
      icon('archive', '14'), h('span', { text: archivedLabel(p) }));
  }
  const kind = rendered(p);
  if (!p || !kind) return null;
  const status = h('div', { class: 'attachment-stat', role: 'status' });
  const dl = h('button', { class: 'chip', type: 'button', text: tp('de.download'),
    title: tp('pieces.save_file', { nom: p.name }) });
  dl.addEventListener('click', (/** @type {Event} */ ev) => { ev.stopPropagation(); download(m.thread_id, p, status); });
  const readingInfo = detectAttachmentReader(p);
  const openViewer = (/** @type {Event | undefined} */ ev) => {
    if (ev) ev.stopPropagation();
    openReaderAttachment(m.thread_id, { ...p, auteur: m.author, created_at: m.created_at },
      { telecharger: () => download(m.thread_id, p, status) });
  };
  const readBtn = readingInfo ? h('button', { class: 'chip poser', type: 'button', text: readingInfo.action,
    title: `${readingInfo.action} — ${p.name}`, onclick: openViewer }) : null;
  const footer = h('div', { class: 'attachment-footer' },
    h('span', { class: 'attachment-lib', text: label(p) }), readBtn, dl);
  if (kind === 'video') {
    return h('div', { class: 'piece piece-video' }, zoneVideo(m.thread_id, p), footer, status);
  }
  if (kind === 'audio') {
    // Native bar fits in the card without thumbnail; nothing auto-plays.
    return h('div', { class: 'piece piece-audio' }, audioReader(m.thread_id, p), footer, status);
  }
  if (kind !== 'image' && readingInfo) {
    return h('div', { class: 'piece attachment-reader-host' },
      inlineReaderCard(m.thread_id, { ...p, auteur: m.author, created_at: m.created_at }, {
        telecharger: (/** @type {Element | undefined} */ st) => download(m.thread_id, p, st || status),
      }),
      status);
  }
  if (kind === 'pdf') {
    const icEl = h('span', { class: 'attachment-ic', 'aria-hidden': 'true', text: 'PDF' });
    return h('div', { class: 'piece piece-pdf' }, icEl, footer, status);
  }
  if (kind === 'archive' || kind === 'fichier') {
    const icEl = h('span', { class: 'attachment-ic', 'aria-hidden': 'true' }, icon(kind, '22'));
    return h('div', { class: `piece piece-pdf piece-${kind}` }, icEl, footer, status);
  }
  if (kind === 'texte') {
    // Text is read escaped; filename only picks Markdown vs plain pre.
    const zone = h('div', { class: 'piece-texte' });
    textReader(m.thread_id, p).then((el) => clear(zone).appendChild(el));
    return h('div', { class: 'piece attachment-text-host' }, zone, footer, status);
  }
  // Register thread images so the viewer steps across them.
  recordImages(m.thread_id, [{ ...p, message_id: m.id, auteur: m.author, created_at: m.created_at }]);
  return h('div', { class: 'piece piece-image' }, imageFrame(m.thread_id, p), footer, status);
}

/** @type {Record<string, string>} */
const LINE_ICON = { image: 'image', pdf: 'pdf', archive: 'archive', fichier: 'fichier',
  video: 'video', audio: 'audio', texte: 'texte' };
/** @type {Record<string, string>} */
const OPEN = {
  get image() { return tp('pieces.open_image'); },
  get pdf() { return tp('pieces.read_pdf'); },
  get archive() { return tp('pieces.open_archive'); },
  get fichier() { return tp('de.download'); },
  get video() { return tp('pieces.play_video'); },
  get audio() { return tp('pieces.play_audio'); },
  get texte() { return tp('pieces.read_text'); },
};

/**
 * @param {LineMessage} m
 * @param {Element} status
 * @param {HTMLElement} hostName
 * @param {Element} button
 */
function openAttachment(m, status, hostName, button) {
  const tid = m.thread_id;
  const p = m.attachment;
  const dl = (/** @type {Element | undefined} */ st) => download(tid, p, st || status);
  const kind = lineKind(p);
  const readingInfo = detectAttachmentReader(p);
  if (kind === 'image') {
    enlargeImage(tid, p, { telecharger: (/** @type {Attachment} */ x) => download(tid, x, status) });
  } else if (kind === 'video' || kind === 'audio' || readingInfo || kind === 'archive' || kind === 'texte') {
    const opened = !hostName.hidden && hostName.dataset.piece === String(p.id);
    const line = hostName.parentElement;
    for (const b of line ? line.querySelectorAll('[aria-expanded]') : []) b.setAttribute('aria-expanded', 'false');
    cutLesMedia(hostName);
    clear(hostName).hidden = opened;
    if (!opened) {
      hostName.dataset.piece = String(p.id);
      if (kind === 'video') {
        hostName.appendChild(videoReader(tid, p, { play: true }));
      } else if (kind === 'audio') {
        hostName.appendChild(audioReader(tid, p));
      } else if (readingInfo) {
        // readingInfo already matched this attachment, so inlineReaderCard returns a node.
        hostName.appendChild(/** @type {HTMLElement} */ (inlineReaderCard(tid, { ...p, auteur: m.author, created_at: m.created_at }, {
          telecharger: dl,
        })));
      } else if (kind === 'archive') {
        hostName.appendChild(fileCard(tid, p, { sheet: () => attachmentEl({ ...m, display: 'large' }) }));
      } else {
        hostName.appendChild(h('p', { class: 'faint pfc-text-waiting', role: 'status',
          text: tp('pieces.text_loading') }));
        textReader(tid, p).then((el) => {
          if (hostName.firstChild && hostName.dataset.piece === String(p.id)) clear(hostName).appendChild(el);
        });
      }
      button.setAttribute('aria-expanded', 'true');
    }
  } else {
    dl();
  }
}

/**
 * @param {number} tid
 * @param {Pick<Attachment, 'id'>} p
 */
function thumbnailMini(tid, p) {
  const ic = icon('video', '15');
  // Keep kind icon when server thumbnail is unavailable.
  thumbnail(tid, p.id, 's').then((url) => {
    ic.replaceWith(h('img', { class: 'pl-thumb-img', alt: '', src: url }));
  }, () => {});
  return ic;
}

/**
 * @param {number} tid
 * @param {LineMessage[]} ms
 * @param {HTMLElement} hostName
 * @param {Element} button
 */
function videosGrid(tid, ms, hostName, button) {
  const grid = h('div', { class: 'pl-grid', role: 'group', 'aria-label': tp('pieces.msg_videos') });
  ms.forEach((m) => {
    const p = m.attachment;
    const card = h('button', { class: 'pl-gv', type: 'button',
      title: `${OPEN.video} — ${p.name}` },
      thumbnailMini(tid, p), h('span', { class: 'pl-gv-name', text: p.name }));
    card.addEventListener('click', (/** @type {Event} */ ev) => {
      ev.stopPropagation();
      cutLesMedia(hostName);
      const close = h('button', { class: 'btn small', type: 'button', text: tp('pieces.close_player'),
        title: tp('pieces.stop_close') });
      close.addEventListener('click', (/** @type {Event} */ ev2) => {
        ev2.stopPropagation();
        cutLesMedia(hostName);
        clear(hostName).hidden = true;
        button.setAttribute('aria-expanded', 'false');
      });
      clear(hostName).append(videoReader(tid, p, { play: true }), close);
      hostName.hidden = false;
    });
    grid.appendChild(card);
  });
  return grid;
}

/** @param {LineMessage[]} ms */
export function lineEl(ms) {
  const m0 = ms[0];
  if (ms.length === 1 && m0.attachment && m0.attachment.archived) return attachmentEl(m0);
  const tid = m0.thread_id;
  const attachments = ms.map((m) => m.attachment);
  const kinds = new Set(attachments.map(lineKind));
  const kind = kinds.size === 1 ? [...kinds][0] : 'fichier';
  // Register thread images so the viewer steps across them.
  const images = ms.filter((m) => lineKind(m.attachment) === 'image')
    .map((m) => ({ ...m.attachment, message_id: m.id, auteur: m.author, created_at: m.created_at }));
  if (images.length) recordImages(tid, images);
  const status = h('div', { class: 'attachment-stat', role: 'status' });
  const hostName = h('div', { class: 'pl-host', hidden: true });
  /** @param {HTMLElement} b @param {LineMessage} m */
  const wire = (b, m) => {
    const g = lineKind(m.attachment);
    if (g === 'archive' || g === 'video' || g === 'audio' || g === 'texte') {
      b.setAttribute('aria-expanded', 'false');
    }
    b.addEventListener('click', (ev) => { ev.stopPropagation(); openAttachment(m, status, hostName, b); });
    return b;
  };
  const head = h('span', { class: 'pl-head', text: `${lineHead(attachments)} :` });
  let body;
  if (ms.length === 1) {
    const p = attachments[0];
    const dl = h('button', { class: 'pl-dl', type: 'button', title: tp('pieces.download_file', { nom: p.name }), 'aria-label': tp('pieces.download_file', { nom: p.name }) },
      icon('telecharger', '14'));
    dl.addEventListener('click', (/** @type {Event} */ ev) => { ev.stopPropagation(); download(tid, p, status); });
    const alone = kind === 'video';
    body = [wire(h('button', { class: 'pl-b', type: 'button', title: `${OPEN[kind]} — ${p.name}` },
      alone ? thumbnailMini(tid, p) : icon(LINE_ICON[kind], '15'), head,
      h('span', { class: 'pl-name', text: p.name }),
      h('span', { class: 'pl-t', text: readableSize(p.size) })), m0), dl];
  } else {
    const names = h('span', { class: 'pl-names' });
    ms.forEach((m, i) => {
      if (i) names.appendChild(document.createTextNode(', '));
      names.appendChild(wire(h('button', { class: 'pl-name-b', type: 'button', text: m.attachment.name,
        title: `${OPEN[lineKind(m.attachment)]} — ${m.attachment.name} · ${readableSize(m.attachment.size)}` }), m));
    });
    // Group head opens a thumbnail grid when multiple videos arrive together; names still play individually.
    if (ms.length > 1 && kind === 'video' && kinds.size === 1) {
      const bHead = h('button', { class: 'pl-b pl-head-b', type: 'button',
        title: tp('pieces.msg_videos_tip'), 'aria-expanded': 'false' },
        icon(LINE_ICON[kind], '15'), head);
      bHead.addEventListener('click', (/** @type {Event} */ ev) => {
        ev.stopPropagation();
        const opened = !hostName.hidden && hostName.dataset.piece === 'grille';
        cutLesMedia(hostName);
        clear(hostName).hidden = opened;
        bHead.setAttribute('aria-expanded', String(!opened));
        if (!opened) {
          hostName.dataset.piece = 'grille';
          hostName.appendChild(videosGrid(tid, ms, hostName, bHead));
        }
      });
      body = [bHead, names];
    } else {
      body = [wire(h('button', { class: 'pl-b pl-head-b', type: 'button', title: `${OPEN[lineKind(attachments[0])]} — ${attachments[0].name}` },
        icon(LINE_ICON[kind], '15'), head), m0), names];
    }
  }
  return h('div', { class: `attachment-line pl-${kind}`, role: 'group', 'aria-label': lineLabel(attachments) },
    h('div', { class: 'pl-l' }, ...body), status, hostName);
}
