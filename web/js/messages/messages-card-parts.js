/*
 * Odea v2 — messages-card-parts.js:
 * The parts of a message card read from the message itself, with no card context: the read-only
 * question options and their selected answers, the command evidence block, the file grids of a
 * message, the standalone carrier capsule, the request options and the stakes line.
 *
 * Native ES module, no build tool; used by messages-card.js.
 */

import { api, doSessionName, h, when } from '../core/core.js';
import { icon as attachmentIcon, enlargeImage, lineEl, thumbnail } from '../attachments/attachments.js';
import { attachmentPath, lineKind, messageFiles, readableSize, rendered as attachmentRendered,
  tokenPath } from '../attachments/attachments-pure.js';
import { currentAppLanguage, tn, tp } from '../i18n/i18n-pure.js';
import { optionConfidenceText, stakesKey } from './card-signals-pure.js';
import { recordImages } from '../viewer/viewer.js';

/** @typedef {import('./messages-card.js').CardMessage} CardMessage */
/** @typedef {ReturnType<typeof messageFiles>[number]} CarriedFile */
/** @typedef {ReturnType<typeof import('./messages-markdown.js').createMarkdownEngine>} MarkdownEngine */

/** @param {Parameters<typeof doSessionName>[0]} a */
function authorName(a) { return doSessionName(a); }

/**
 * The option labels of a question, or null when the message is not a question with options.
 * @param {CardMessage | null | undefined} m
 * @returns {string[] | null}
 */
export function questionOptionTexts(m) {
  if (!m || m.kind !== 'request') return null;
  /** @type {unknown[] | null} */
  const opts = (m.request && Array.isArray(m.request.options) && m.request.options.length)
    ? m.request.options
    : (Array.isArray(m.options) && m.options.length ? m.options : null);
  if (!opts) return null;
  return opts.map((o) => {
    if (typeof o === 'string') return o.trim();
    // An option is a string or an object with a label, text or title; the object form is read here after the string case above.
    const named = /** @type {{ label?: string, text?: string, title?: string } | null} */ (o);
    return String((named && (named.label || named.text || named.title)) || o).trim();
  });
}

/**
 * Which option texts a reply matches: the whole reply made of option parts, or an option
 * contained in it.
 * @param {string | null | undefined} content
 * @param {string[] | null | undefined} optTexts
 * @returns {{ matched: Set<number>, pure: boolean }}
 */
export function matchReplyOptions(content, optTexts) {
  const matched = new Set();
  if (!content || !optTexts || !optTexts.length) return { matched, pure: false };
  const raw = String(content).trim();
  if (!raw) return { matched, pure: false };
  const parts = raw.split(/\s+—\s+|\n+/).map((s) => s.trim()).filter(Boolean);
  let allPartsMatched = parts.length > 0;
  for (const part of parts) {
    const idx = optTexts.findIndex((t) => t === part);
    if (idx >= 0) matched.add(idx);
    else allPartsMatched = false;
  }
  if (matched.size === 0) {
    for (let i = 0; i < optTexts.length; i++) {
      if (optTexts[i] && raw.includes(optTexts[i])) matched.add(i);
    }
  }
  return { matched, pure: allPartsMatched && matched.size > 0 };
}

/**
 * The option indexes chosen in the replies to a question.
 * @param {CardMessage} m
 * @param {Map<number, CardMessage>} byId
 * @returns {Set<number>}
 */
function selectedOptionsForQuestion(m, byId) {
  const optTexts = questionOptionTexts(m);
  const chosen = new Set();
  if (!optTexts || !byId) return chosen;
  for (const cand of byId.values()) {
    if (!cand || cand.reply_to !== m.id || cand.deleted_at || cand.hidden_at) continue;
    const { matched } = matchReplyOptions(cand.content, optTexts);
    for (const idx of matched) chosen.add(idx);
  }
  return chosen;
}

/**
 * Is the message a reply that is only the text of one option of its question?
 * @param {CardMessage} m
 * @param {Map<number, CardMessage>} byId
 */
export function isPureChoiceReply(m, byId) {
  if (!m || m.kind !== 'message' || !m.reply_to || !byId) return false;
  const parent = byId.get(m.reply_to);
  const optTexts = questionOptionTexts(parent);
  if (!optTexts) return false;
  return matchReplyOptions(m.content, optTexts).pure;
}

/**
 * The pill linking to the document a message is about.
 * @param {CardMessage} m
 */
export function pillDoc(m) {
  const title = m.viewed_doc_title || `#${m.viewed_doc}`;
  return h('a', { class: 'doc-ref', href: `/threads/${m.thread_id}/doc/d${m.viewed_doc}`,
    title: tp('msg.see_doc_n', { n: m.viewed_doc }) },
  h('span', { class: 'doc-ref-t' }, tp('msg.on_the_document'), h('strong', { text: tp('ev.quoted', { texte: title }) })),
  h('span', { class: 'doc-sign lire', text: tp('msg.to_read') }));
}

/**
 * The evidence of a command a message ran: host, time, exit code, command and output.
 * @param {import('../../../tests/front/types/api.generated.js').Apiv3MessageEvidence} e
 */
export function evidenceEl(e) {
  return h('div', { class: 'ev' },
    h('div', { class: 'ev-head',
      text: [tp('msg.measure'), e.host, e.ran_at ? when(e.ran_at) : null,
        e.exit_code !== null && e.exit_code !== undefined ? tp('msg.exit_code', { n: e.exit_code }) : null,
        e.truncated ? tp('msg.truncated') : null].filter(Boolean).join(' · ') }),
    h('pre', { text: '$ ' + e.command }),
    e.output ? h('pre', { class: 'out', text: e.output }) : null);
}

/**
 * The image record of a file of a message, as the viewer reads it.
 * @param {CardMessage} m
 * @param {CarriedFile} f
 */
function imageRecord(m, f) {
  // `auteur` is the key the viewer reads (viewer-register.js): not renamed here.
  return { ...f, message_id: f.message_id || m.id, auteur: m.author, created_at: m.created_at };
}

/**
 * The files of a message below its text: image thumbnails in a grid, the others as lines.
 * @param {CardMessage} m
 * @param {CarriedFile[]} files
 */
export function messageFilesEl(m, files) {
  const tid = m.thread_id;
  const images = files.filter((f) => !f.archived && attachmentRendered(f) === 'image');
  const others = files.filter((f) => f.archived || attachmentRendered(f) !== 'image');
  if (images.length) {
    recordImages(tid, images.map((f) => imageRecord(m, f)));
  }
  const grid = images.length
    ? h('div', { class: 'msg-files-grid', role: 'group', 'aria-label': tn('ev.n_files', images.length) },
      images.map((f) => {
        const img = h('img', { class: 'msg-file-thumb-img', alt: f.name, loading: 'lazy' });
        thumbnail(tid, f.id, 's').then((url) => { img.src = url; }).catch(() => {});
        const btn = h('button', {
          class: 'msg-file-thumb',
          type: 'button',
          title: `${f.name} · ${readableSize(f.size)}`,
          'aria-label': f.name,
        }, img);
        btn.addEventListener('click', (/** @type {Event} */ ev) => {
          ev.stopPropagation();
          enlargeImage(tid, imageRecord(m, f));
        });
        return btn;
      }))
    : null;
  const rows = others.map((f) => lineEl([{ ...m, attachment: f }]));
  return h('div', { class: 'msg-files' }, grid, ...rows);
}

/**
 * The standalone capsule of a message that only carries one file.
 * @param {CardMessage} m
 */
export function carrierCapsuleEl(m) {
  const files = messageFiles(m);
  const f = files[0];
  const who = authorName(m.author);
  const tid = m.thread_id;
  const isImage = !!(f && !f.archived && attachmentRendered(f) === 'image');
  if (isImage) {
    recordImages(tid, [imageRecord(m, f)]);
  }
  let preview = null;
  if (isImage) {
    const img = h('img', { class: 'msg-capsule-thumb-img', alt: f.name, loading: 'lazy' });
    thumbnail(tid, f.id, 's').then((url) => { img.src = url; }).catch(() => {});
    preview = h('span', { class: 'msg-capsule-thumb' }, img);
  } else if (f) {
    preview = h('span', { class: 'msg-capsule-ic', 'aria-hidden': 'true' }, attachmentIcon(lineKind(f) === 'fichier' ? 'fichier' : lineKind(f), '14'));
  }
  const extraCount = files.length > 1 ? ` (+${files.length - 1})` : '';
  const openCapsule = async (/** @type {Event} */ ev) => {
    ev.stopPropagation();
    if (!f || f.archived) return;
    if (isImage) {
      enlargeImage(tid, imageRecord(m, f));
    } else {
      try {
        const r = await api('GET', tokenPath(tid, f.id));
        if (r && r.token) {
          window.open(`${attachmentPath(tid, f.id)}?token=${encodeURIComponent(r.token)}`, '_blank', 'noopener');
        }
      } catch (e) {
        if (e && e.status === 401) return;
      }
    }
  };
  const pill = h('button', {
    class: 'msg-sys-pill msg-capsule-btn',
    type: 'button',
    title: f ? `${f.name} · ${readableSize(f.size)}` : '',
    onclick: openCapsule,
  },
  preview,
  h('span', { class: 'msg-sys-x' },
    h('b', { class: 'msg-sys-who', text: who }),
    ' · ',
    h('span', { class: 'msg-capsule-name', text: (f ? f.name : '') + extraCount }),
    f && f.size ? h('span', { class: 'msg-capsule-size', text: ` · ${readableSize(f.size)}` }) : null),
  h('span', { class: 'msg-sys-t', text: when(m.created_at) }));
  return h('div', { class: 'msg-sys msg-file-capsule', dataset: { mid: m.id }, role: 'note' },
    h('span', { class: 'msg-sys-rang' }, pill));
}

/**
 * Read-only options of a question: the recommended one marked, the chosen ones ticked, and
 * the agent's confidence in each one when the card carries it. `refNodes` renders the label.
 * @param {CardMessage} m
 * @param {Map<number, CardMessage>} byId
 * @param {MarkdownEngine['refNodes']} refNodes
 */
export function requestOptionsEl(m, byId, refNodes) {
  const optTexts = questionOptionTexts(m);
  if (!optTexts) return null;
  const reco = (m.request && typeof m.request.recommended === 'number')
    ? m.request.recommended
    : (typeof m.recommended === 'number' ? m.recommended : -1);
  const chosen = selectedOptionsForQuestion(m, byId);
  const answered = chosen.size > 0;
  return h('div', { class: 'msg-options-ro' + (answered ? ' answered' : ''), role: 'list' },
    optTexts.map((label, i) => {
      const isReco = reco === i;
      const isChosen = chosen.has(i);
      return h('div', { class: 'msg-opt-ro' + (isChosen ? ' chosen' : '') + (isReco ? ' reco' : ''), role: 'listitem' },
        h('span', { class: 'msg-opt-k', text: isChosen ? '✓' : String.fromCharCode(65 + i) }),
        h('span', { class: 'msg-opt-t' }, refNodes(label)),
        optionConfidenceEl(m, i),
        isReco ? h('span', { class: 'msg-opt-reco', text: tp('pt.recommended_badge') }) : null);
    }));
}

/**
 * The agent's confidence in option `i` of a card, next to its label; null without a figure.
 * @param {{ confidences?: number[]|null }} m
 * @param {number} i
 */
function optionConfidenceEl(m, i) {
  const text = optionConfidenceText(m.confidences, i, currentAppLanguage());
  return text ? h('span', { class: 'msg-opt-conf', title: tp('card.confidence_tip'), text }) : null;
}

/**
 * The stakes a card declares, as one line; null when it declares none.
 * @param {{ stakes?: string|null }} m
 */
export function stakesEl(m) {
  const key = stakesKey(m.stakes);
  return key ? h('div', { class: 'msg-stakes' }, tp('card.stakes_label'), ' ', tp(key)) : null;
}

/**
 * The header of a message: author, role, owner, target, tags and time, then the delete control.
 * @param {CardMessage} m
 * @param {HTMLElement | null} [deleteBtn]
 */
