/*
 * Odea v2 — the user's interface, attachments-cards.js:
 * preview cards for PDF, ZIP archives, video, audio, text and generic file attachments
 * (`fileCard`), rendered inline in review decks and unfolded message lines.
 *
 * Imports `attachments-media.js`; never imports `attachments.js` or `attachments-composer.js`.
 */

import { tp } from '../i18n/i18n-pure.js';
import { clear, h } from '../core/core.js';
import { detectAttachmentReader } from '../readers/readers-pure.js';
import { inlineReaderCard, openReaderAttachment } from '../readers/readers.js';
import { hasPreview, showablePreview, zipTree, brief, isMarkdown, SEEN_FILES,
  filesLabel, pagesLabel, entryMarks, fileCount, rendered, zipSummary,
  readableSize } from './attachments-pure.js';
import { audioReader, download, icon, readPdf, readPreview, textReader,
  thumbnail, zoneVideo } from './attachments-media.js';

/** @typedef {import('./attachments-types-pure.js').Attachment} Attachment */
/** @typedef {import('./attachments-pure.js').Preview} Preview */
/** @typedef {number | string} Id a thread or attachment number, as a route takes it */
/**
 * What a card says besides the file: the block number and its own caption.
 * @typedef {{ num?: number | string, caption?: string }} CardOptions
 */

/**
 * @param {Id} tid
 * @param {Attachment} p
 * @param {Element} status
 */
function downloadButton(tid, p, status) {
  const b = h('button', { class: 'btn small pfc-b', type: 'button', title: tp('pieces.save_file', { nom: p.name }) },
    icon('telecharger', '14'), h('span', { text: tp('de.download') }));
  b.addEventListener('click', (/** @type {Event} */ ev) => { ev.stopPropagation(); download(tid, p, status); });
  return b;
}

/**
 * A PDF: its page 1 as a thumbnail, its number of pages, "Read the PDF" (its pages as images
 * in the viewer) and "Download".
 * @param {Id} tid
 * @param {Attachment} p
 * @param {Preview & Required<Pick<Preview, 'pdf'>>} a
 * @param {CardOptions} options
 */
function pdfCard(tid, p, a, { num, caption }) {
  const n = a.pdf.pages;
  const status = h('div', { class: 'attachment-stat', role: 'status' });
  const img = h('img', { class: 'pfc-img', alt: '' });
  const thumb = h('button', { class: 'pfc-thumb', type: 'button', 'aria-label': tp('pieces.read_pdf_aria', { nom: p.name, pages: pagesLabel(n) }), title: tp('pieces.read_pdf') },
    h('span', { class: 'pfc-thumb-ic', 'aria-hidden': 'true', text: 'PDF' }), img);
  thumbnail(tid, p.id, 'm').then((u) => { img.src = u; thumb.classList.add('pret'); }, () => {});
  const read = h('button', { class: 'btn small pfc-b', type: 'button' }, icon('ouvrir', '14'), h('span', { text: tp('pieces.read_pdf') }));
  for (const x of [thumb, read]) x.addEventListener('click', (/** @type {Event} */ ev) => { ev.stopPropagation(); readPdf(tid, p, n); });
  return h('div', { class: 'pfc pfc-pdf' }, thumb,
    h('div', { class: 'pfc-c' },
      h('div', { class: 'pfc-t' }, h('span', { class: 'pfc-type', text: 'PDF' }), h('b', { class: 'pfc-name', text: p.name, title: p.name })),
      h('div', { class: 'pfc-m', text: [pagesLabel(n), readableSize(p.size), num ? `#${num}` : null].filter(Boolean).join(' · ') }),
      caption ? h('p', { class: 'pfc-leg', text: caption }) : null,
      h('div', { class: 'pfc-a' }, read, downloadButton(tid, p, status)), status));
}

/** A line of an archive list. @param {import('./attachments-pure.js').TreeFile} f */
function zipLine(f, cls = '') {
  const m = entryMarks(f);
  return h('li', { class: `pfc-f${cls}${m.length ? ' alerte' : ''}`, title: f.name },
    icon('fichier', '13'), h('span', { class: 'n', text: f.name }),
    m.length ? h('span', { class: 'pfc-mark', text: m.join(' · ') }) : null,
    h('span', { class: 't', text: readableSize(f.size) }));
}

/** The files of a folder: the first ones, then "… N others" which unfolds. @param {import('./attachments-pure.js').TreeFile[]} files */
function zipFiles(files) {
  const ul = h('ul', { class: 'pfc-fs' });
  ul.append(...files.slice(0, SEEN_FILES).map((f) => zipLine(f)));
  const remainder = files.length - SEEN_FILES;
  if (remainder > 1) {
    const more = h('button', { class: 'pfc-more', type: 'button', text: tp('pieces.zip_others', { n: remainder }) });
    more.addEventListener('click', (/** @type {Event} */ ev) => {
      ev.stopPropagation();
      more.parentElement.replaceWith(...files.slice(SEEN_FILES).map((f) => zipLine(f)));
    });
    ul.appendChild(h('li', { class: 'pfc-f' }, more));
  } else if (remainder === 1) ul.appendChild(zipLine(files[SEEN_FILES]));
  return ul;
}

/**
 * An archive: the number of its files, their list per folder (foldable when long;
 * "truncated" when the server cut it), encrypted and suspicious paths flagged, and
 * "Download".
 * @param {Id} tid
 * @param {Attachment} p
 * @param {Preview & Required<Pick<Preview, 'zip'>>} a
 * @param {CardOptions} options
 */
function zipCard(tid, p, a, { num, caption }) {
  const z = a.zip;
  const status = h('div', { class: 'attachment-stat', role: 'status' });
  const { folders, root } = zipTree(z.list);
  const total = fileCount(z);
  const long = total > SEEN_FILES + 2;
  const tree = h('div', { class: 'pfc-tree' });
  folders.forEach((d, i) => {
    const det = h('details', { class: 'pfc-d', open: !long || i === 0 },
      h('summary', {}, icon('dossier', '13'), h('span', { class: 'n', text: d.name }), h('span', { class: 't', text: filesLabel(d.n) })),
      zipFiles(d.files));
    det.addEventListener('click', (/** @type {Event} */ ev) => ev.stopPropagation());
    tree.appendChild(det);
  });
  if (root.length) tree.appendChild(zipFiles(root));
  if (z.truncated) {
    tree.appendChild(h('p', { class: 'pfc-trunc', text: tp('pieces.zip_truncated', { n: z.entries }) }));
  }
  const explore = h('button', { class: 'btn small primary pfc-b', type: 'button',
    onclick: (/** @type {Event} */ ev) => { ev.stopPropagation(); openReaderAttachment(tid, p, { telecharger: () => download(tid, p, status) }); } },
    icon('ouvrir', '14'), h('span', { text: tp('pieces.browse_archive') }));
  return h('div', { class: 'pfc pfc-zip' },
    h('span', { class: 'pfc-ic', 'aria-hidden': 'true' }, icon('archive', '22')),
    h('div', { class: 'pfc-c' },
      h('div', { class: 'pfc-t' }, h('span', { class: 'pfc-type', text: 'ZIP' }), h('b', { class: 'pfc-name', text: p.name, title: p.name })),
      h('div', { class: 'pfc-m', text: [zipSummary(z, p.size), num ? `#${num}` : null].filter(Boolean).join(' · ') }),
      caption ? h('p', { class: 'pfc-leg', text: caption }) : null,
      h('div', { class: 'pfc-a' }, explore, downloadButton(tid, p, status)), status),
    total || root.length || folders.length ? tree : null);
}

/**
 * A generic file (neither image, PDF nor archive): its icon, name, size, "Download"; no
 * preview requested.
 * @param {Id} tid
 * @param {Attachment} p
 * @param {CardOptions} options
 */
function genericCard(tid, p, { num, caption }) {
  const status = h('div', { class: 'attachment-stat', role: 'status' });
  const readingInfo = detectAttachmentReader(p);
  const read = readingInfo ? h('button', { class: 'btn small primary pfc-b', type: 'button',
    onclick: (/** @type {Event} */ ev) => { ev.stopPropagation(); openReaderAttachment(tid, p, { telecharger: () => download(tid, p, status) }); } },
    icon('ouvrir', '14'), h('span', { text: readingInfo.action })) : null;
  return h('div', { class: 'pfc pfc-gen' },
    h('span', { class: 'pfc-ic', 'aria-hidden': 'true' }, icon('fichier', '22')),
    h('div', { class: 'pfc-c' },
      h('div', { class: 'pfc-t' }, h('span', { class: 'pfc-type', text: readingInfo ? readingInfo.etiquette : tp('pieces.badge_file') }), h('b', { class: 'pfc-name', text: p.name, title: p.name })),
      h('div', { class: 'pfc-m', text: [readableSize(p.size || 0), num ? `#${num}` : null].filter(Boolean).join(' · ') }),
      caption ? h('p', { class: 'pfc-leg', text: caption }) : null,
      h('div', { class: 'pfc-a' }, read, downloadButton(tid, p, status)), status));
}

/**
 * A video: its thumbnail (the server's, a frame around 1 s) with a play button; the player
 * takes its place on click, `preload="metadata"`, nothing starts by itself; "Download".
 * @param {Id} tid
 * @param {Attachment} p
 * @param {CardOptions} options
 */
function videoCard(tid, p, { num, caption }) {
  const status = h('div', { class: 'attachment-stat', role: 'status' });
  return h('div', { class: 'pfc pfc-video' },
    zoneVideo(tid, p),
    h('div', { class: 'pfc-c' },
      h('div', { class: 'pfc-t' }, h('span', { class: 'pfc-type', text: tp('pieces.badge_video') }),
        h('b', { class: 'pfc-name', text: p.name, title: p.name })),
      h('div', { class: 'pfc-m', text: [brief(p.type), readableSize(p.size || 0),
        num ? `#${num}` : null].filter(Boolean).join(' · ') }),
      caption ? h('p', { class: 'pfc-leg', text: caption }) : null,
      h('div', { class: 'pfc-a' }, downloadButton(tid, p, status)), status));
}

/**
 * Audio: its native bar right in the card (nothing starts by itself) and "Download". No
 * preview requested: the server derives nothing.
 * @param {Id} tid
 * @param {Attachment} p
 * @param {CardOptions} options
 */
function audioCard(tid, p, { num, caption }) {
  const status = h('div', { class: 'attachment-stat', role: 'status' });
  return h('div', { class: 'pfc pfc-audio' },
    audioReader(tid, p),
    h('div', { class: 'pfc-c' },
      h('div', { class: 'pfc-t' }, h('span', { class: 'pfc-type', text: tp('pieces.badge_audio') }),
        h('b', { class: 'pfc-name', text: p.name, title: p.name })),
      h('div', { class: 'pfc-m', text: [brief(p.type), readableSize(p.size || 0),
        num ? `#${num}` : null].filter(Boolean).join(' · ') }),
      caption ? h('p', { class: 'pfc-leg', text: caption }) : null,
      h('div', { class: 'pfc-a' }, downloadButton(tid, p, status)), status));
}

/**
 * Text: read in the card, escaped (a `.md` goes through the message engine, wired by
 * messages.js). No preview requested: the server derives nothing.
 * @param {Id} tid
 * @param {Attachment} p
 * @param {CardOptions} options
 */
function textCard(tid, p, { num, caption }) {
  const status = h('div', { class: 'attachment-stat', role: 'status' });
  const readingInfo = detectAttachmentReader(p);
  const openLarge = readingInfo ? h('button', { class: 'btn small pfc-b', type: 'button',
    onclick: (/** @type {Event} */ ev) => { ev.stopPropagation(); openReaderAttachment(tid, p, { telecharger: () => download(tid, p, status) }); } },
    icon('ouvrir', '14'), h('span', { text: readingInfo.action })) : null;
  const zone = h('div', { class: 'pfc-text' });
  textReader(tid, p).then((el) => clear(zone).appendChild(el));
  return h('div', { class: 'pfc pfc-texte-carte' },
    zone,
    h('div', { class: 'pfc-c' },
      h('div', { class: 'pfc-t' }, h('span', { class: 'pfc-type', text: readingInfo ? readingInfo.etiquette : tp('pieces.badge_text') }),
        h('b', { class: 'pfc-name', text: p.name, title: p.name })),
      h('div', { class: 'pfc-m', text: [isMarkdown(p.name) ? 'Markdown' : null,
        readableSize(p.size || 0), num ? `#${num}` : null].filter(Boolean).join(' · ') }),
      caption ? h('p', { class: 'pfc-leg', text: caption }) : null,
      h('div', { class: 'pfc-a' }, openLarge, downloadButton(tid, p, status)), status));
}

/**
 * A PDF, an archive or a video as a preview card. `sheet()`: what shows while waiting and,
 * without a preview (older server, "unavailable", Office), in its place. `num`: the block
 * number; `caption`: its own, in the card. A generic file has its card right away, without a
 * preview requested.
 * @param {Id} tid
 * @param {Attachment} p
 * @param {CardOptions & { sheet?: () => Node | null }} [opts]
 */
export function fileCard(tid, p, { sheet, num, caption } = {}) {
  void sheet;
  if (rendered(p) === 'video') return videoCard(tid, p, { num, caption });
  if (rendered(p) === 'audio') return audioCard(tid, p, { num, caption });
  const info = detectAttachmentReader(p);
  if (info) {
    return inlineReaderCard(tid, p, {
      num,
      legende: caption,
      telecharger: (/** @type {Element | undefined} */ st) => download(tid, p, st || h('div')),
    });
  }
  if (rendered(p) === 'texte') return textCard(tid, p, { num, caption });
  if (!hasPreview(p)) return genericCard(tid, p, { num, caption });
  const hostName = h('div', { class: 'pfc-hote' }, sheet ? sheet() : null);
  readPreview(tid, p.id).then((a) => {
    if (!a || !showablePreview(a)) return;
    const { pdf, zip } = a;
    if (pdf) clear(hostName).appendChild(pdfCard(tid, p, { ...a, pdf }, { num, caption }));
    else if (zip) clear(hostName).appendChild(zipCard(tid, p, { ...a, zip }, { num, caption }));
  });
  return hostName;
}
