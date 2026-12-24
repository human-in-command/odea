// @ts-check
/*
 * Odea v2 — the user's interface, decks-screen-content.js:
 * one renderer per kind of file a deck can carry (`classifyDeckAttachment`), in one table that
 * every display draws from: the page, the phone, the panel window, and the file of a section.
 * The table is typed by the closed list of kinds: a new kind without a renderer does not check.
 *
 * Native ES module, no build tool; imported by decks-screen-card.js and decks-screen.js.
 */

import { clear, h } from '../core/core.js';
import { renderMermaid } from '../messages/messages.js';
import { imageFrame, fileCard, videoReader, audioReader, download } from '../attachments/attachments.js';
import { classifyDeckAttachment, fileOf } from './decks-pure.js';
import { tp } from '../i18n/i18n-pure.js';

/** @typedef {import('./decks-blocks-pure.js').DeckBlock} DeckBlock */
/** @typedef {import('./decks-blocks-pure.js').DeckAttachment} DeckAttachment */
/** @typedef {import('../attachments/attachments-pure.js').Attachment} Attachment */
/** @typedef {import('./decks-attachments-pure.js').ContentKind} ContentKind */
/** @typedef {Pick<import('./decks-screen-shared.js').DeckDeps, 'tid' | 'renderedText' | 'mediaViewer'>} ContentContext */
/**
 * @typedef {object} Shown the file being drawn
 * @property {ContentContext} ctx
 * @property {DeckBlock} b
 * @property {DeckAttachment} p
 * @property {Attachment} attachment
 * @property {'m' | 'l'} size
 * @property {ContentContext['renderedText']} write
 */

/** @param {DeckBlock} b */
const num = (b) => h('span', { class: 'trv-num', text: `#${b.id}` });

/** @param {Shown} s @param {string} badge */
function header({ ctx, b, p, attachment }, badge) {
  const size = !p.size ? '' : p.size < 1024 ? `${p.size} B` : p.size < 1048576 ? `${(p.size / 1024).toFixed(1)} KB` : `${(p.size / 1048576).toFixed(1)} MB`;
  return h('div', { class: 'trv-att-head' }, num(b),
    h('span', { class: 'trv-att-name', text: p.name || 'File' }),
    h('span', { class: 'trv-att-badge', text: badge }),
    size ? h('span', { class: 'trv-att-size', text: size }) : null,
    h('button', { class: 'trv-att-dl', type: 'button', title: p.name || 'Download', text: '↓',
      onclick: (/** @type {Event} */ ev) => { ev.stopPropagation(); download(ctx.tid, attachment, h('div')); } }));
}

/** @param {Shown} s */
function image({ ctx, b, attachment, size }) {
  // one click opens one thing: the image full screen
  return h('div', { class: 'trv-img' },
    imageFrame(ctx.tid, attachment, { size, viewer: () => ctx.mediaViewer(b) }), num(b));
}

/**
 * A text read in the card: Markdown rendered, HTML in a sandboxed frame, anything else as code.
 * @param {Shown} s
 * @param {'markdown' | 'html' | 'text'} kind
 */
function readInCard(s, kind) {
  const { ctx, b, p, write } = s;
  const bodyBox = h('div', { class: 'trv-att-body faint', text: '…' });
  fetch(`/api/v3/threads/${ctx.tid}/attachments/${p.id}`, { credentials: 'same-origin', headers: { 'X-Odea-Interface': '1' } })
    .then((r) => (r.ok ? r.text() : Promise.reject(new Error(String(r.status)))))
    .then((txt) => {
      bodyBox.classList.remove('faint');
      if (kind === 'markdown') {
        clear(bodyBox).appendChild(write(b.id, txt, 'msg-body trv-md'));
        renderMermaid();
      } else if (kind === 'html') {
        const iframe = h('iframe', { class: 'trv-html-frame', sandbox: 'allow-scripts', referrerpolicy: 'no-referrer',
          title: p.name || 'HTML preview' });
        iframe.srcdoc = txt;
        clear(bodyBox).appendChild(iframe);
      } else {
        const code = h('code', { text: txt.length > 60000 ? `${txt.slice(0, 60000)}\n…` : txt });
        clear(bodyBox).appendChild(h('pre', { class: 'trv-code-att' }, code));
      }
    })
    .catch(() => { bodyBox.textContent = p.name || 'Unable to load attachment'; });
  return h('div', { class: `trv-att-card trv-att-${kind}` },
    header(s, kind === 'html' ? 'HTML' : kind === 'markdown' ? 'Markdown' : 'Text'), bodyBox);
}

/** @param {Shown} s */
function file(s) {
  const { ctx, b, attachment } = s;
  // without a preview the sheet stays: it must still give the file
  const sheet = () => h('div', { class: 'trv-att-card' }, header(s, tp('pieces.badge_file')));
  return h('div', { class: 'trv-file' }, fileCard(ctx.tid, attachment, { sheet, num: b.id, caption: b.caption || undefined }));
}

/** @type {Record<ContentKind, (s: Shown) => HTMLElement>} */
const RENDERERS = {
  image,
  video: (s) => h('div', { class: 'trv-att-card trv-att-video' }, header(s, 'Video'), videoReader(s.ctx.tid, s.attachment)),
  audio: (s) => h('div', { class: 'trv-att-card trv-att-audio' }, header(s, 'Audio'), audioReader(s.ctx.tid, s.attachment)),
  markdown: (s) => readInCard(s, 'markdown'),
  html: (s) => readInCard(s, 'html'),
  text: (s) => readInCard(s, 'text'),
  file,
  // a deleted file keeps its place and says so
  deleted: ({ b }) => h('div', { class: 'trv-img' }, h('div', { class: 'trv-sheet-card faint', text: tp('te.file_deleted') }), num(b)),
};

/**
 * The file of a block, drawn: the same in every display. `size`: the image thumbnail.
 * @param {ContentContext} ctx
 * `write`: how a Markdown file is written; a display beside the page gives its own, so as not
 * to take the page's kept element.
 * @returns {{ content: (b: DeckBlock, size: 'm' | 'l', write?: ContentContext['renderedText']) => HTMLElement }}
 */
export function createDeckContent({ tid, renderedText, mediaViewer }) {
  const ctx = { tid, renderedText, mediaViewer };
  const content = (/** @type {DeckBlock} */ b, /** @type {'m' | 'l'} */ size, write = renderedText) => {
    // an attachment block carries its file; the empty object only guards a malformed one
    const p = /** @type {DeckAttachment} */ (b.attachment || {});
    const attachment = /** @type {Attachment} */ (fileOf(p));
    return RENDERERS[b.attachment ? classifyDeckAttachment(p) : 'deleted']({ ctx, b, p, attachment, size, write });
  };
  return { content };
}
