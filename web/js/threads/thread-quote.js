/*
 * Odea v2 — thread-quote.js:
 * What the composer of a thread replies to: an image, a quoted passage or a message. The
 * pending reply per thread, its banner above the writing area, the "quote" button on a text
 * selection, and the events that prepare a reply.
 *
 * Native ES module, no build tool; imported by thread-composer.js.
 */

import { $$, clear, h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { authorName } from '../messages/messages.js';
import { excerpt, passageOf, QUOTABLE_SELECTOR, quickReplyState } from '../composer/quote-pure.js';
import { onAnswer } from '../viewer/viewer.js';

/** @typedef {Parameters<typeof quickReplyState>[0]} QuotedMessage */
/** @typedef {Parameters<typeof authorName>[0]} Author */
/** @typedef {Parameters<typeof passageOf>[0]} Passage */
/**
 * The reply pending in one composer.
 * @typedef {object} PendingReply
 * @property {number} message_id
 * @property {number|null} [file_id] the file of that message replied to
 * @property {string|null} [nom] the image replied to
 * @property {Passage} [citation] the quoted passage
 * @property {string|null} [author]
 * @property {string|null} [preview]
 */
/**
 * A composer on screen: the thread it writes in is in `data-fil`.
 * @typedef {HTMLElement & {__updateReply: () => void, __targetAuthor?: (author: Author) => void}} ReplyZone
 */

/** @type {Map<number, PendingReply>} */
const pendingReplies = new Map();

/**
 * The composer of thread `tid`, if it is on screen.
 * @param {number} tid
 * @returns {ReplyZone|undefined}
 */
function composerOf(tid) {
  return /** @type {ReplyZone[]} */ ($$('.composer')).find((z) => z.dataset.fil === String(tid));
}

/**
 * Shows the reply in the composer and brings the writing area to the user.
 * @param {number} tid
 * @param {Author|null} [author] whom to target, when the reply answers a message
 */
function showReply(tid, author) {
  const zone = composerOf(tid);
  if (!zone) return;
  zone.__updateReply();
  if (zone.__targetAuthor && author) zone.__targetAuthor(author);
  const ta = /** @type {HTMLElement|null} */ (zone.querySelector('.cmp-text'));
  zone.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
  if (ta) ta.focus({ preventScroll: true });
}

/**
 * Prepares the reply to a message carrying `attachment` in the composer of thread `tid`.
 * @param {number|string} tid
 * @param {import('../viewer/viewer-pure.js').ViewerImage} attachment
 */
export function prepareAnswerImage(tid, attachment) {
  // The viewer hands over the thread id it was given: a number, as every thread id here.
  const threadId = /** @type {number} */ (tid);
  // Answered from the viewer: the image is one of a message, so its message id and name are set.
  pendingReplies.set(threadId, { message_id: /** @type {number} */ (attachment.message_id), nom: /** @type {string} */ (attachment.name),
    file_id: Number(attachment.id) });
  showReply(threadId);
}
onAnswer(prepareAnswerImage);

/**
 * @param {number} tid
 * @param {number} mid
 * @param {Passage} crossing
 * @param {{author?: Author|null}|null} [message]
 */
function prepareQuote(tid, mid, crossing, message = null) {
  if (!passageOf(crossing)) return;
  pendingReplies.set(tid, { message_id: mid, citation: crossing });
  showReply(tid, message && message.author);
}

/**
 * @param {number} tid
 * @param {NonNullable<QuotedMessage> & {author?: Author|null}} m
 */
function prepareReplyMessage(tid, m) {
  const state = quickReplyState(m, authorName(m.author || undefined));
  if (!state) return;
  pendingReplies.set(tid, /** @type {PendingReply} */ (state));
  showReply(tid, m.author);
}

/**
 * The composer that serves the thread of a message card.
 * @param {HTMLElement} msg
 * @returns {HTMLElement|null}
 */
function messageZone(msg) {
  for (let p = msg.parentElement; p; p = p.parentElement) {
    const z = /** @type {HTMLElement|null} */ (p.querySelector('.composer[data-fil]'));
    if (z) return z;
  }
  return null;
}

addEventListener('odea:citer', (ev) => {
  const { el, tid, mid, message, passage: crossing } = /** @type {CustomEvent} */ (ev).detail || {};
  if (tid != null && mid != null && crossing) {
    prepareQuote(Number(tid), Number(mid), crossing, message || null);
    return;
  }
  // Without a thread id (UI message payloads do not always carry `thread_id`), the thread is
  // found from the message card: the given element if still attached, else the live card.
  const attached = el && el.isConnected && el.closest ? el.closest('.msg[data-mid]') : null;
  const msg = attached || (mid != null
    ? /** @type {HTMLElement|null} */ (document.querySelector(`.msg[data-mid="${Number(mid)}"]`)) : null);
  const zone = msg && messageZone(msg);
  if (zone) prepareQuote(Number(zone.dataset.fil), Number(msg.dataset.mid), crossing, message || null);
});

/**
 * A quotable selection: the thread and message it comes from, the text, where it is drawn.
 * @typedef {{tid: number, mid: number, passage: string, rect: DOMRect, top: number}} QuoteTarget
 */

/** @type {HTMLButtonElement|null} */
let quoteButton = null;
/** @type {QuoteTarget|null} */
let quoteTarget = null;

/** @returns {QuoteTarget|null} */
function quotableSelection() {
  const s = getSelection();
  if (!s || s.isCollapsed || !s.rangeCount) return null;
  const r = s.getRangeAt(0);
  const node = r.commonAncestorContainer;
  const element = node.nodeType === 1 ? /** @type {Element} */ (node) : node.parentElement;
  const body = element?.closest(QUOTABLE_SELECTOR);
  const msg = body && /** @type {HTMLElement|null} */ (body.closest('.msg[data-mid]'));
  if (!msg || msg.classList.contains('msg-deleted')) return null;
  const zone = messageZone(msg);
  if (!zone) return null;
  const crossing = s.toString();
  if (!passageOf(crossing)) return null;
  const rectList = r.getClientRects();
  const rect = rectList.length ? rectList[rectList.length - 1] : r.getBoundingClientRect();
  return { tid: Number(zone.dataset.fil), mid: Number(msg.dataset.mid), passage: crossing, rect,
    top: (rectList.length ? rectList[0] : rect).top };
}

function createQuoteButton() {
  const button = /** @type {HTMLButtonElement} */ (h('button', { class: 'btn small primary quoted-answer',
    type: 'button', title: tp('fil.quote_reply_tip') }, tp('fil.quote_reply')));
  button.addEventListener('mousedown', (/** @type {MouseEvent} */ ev) => ev.preventDefault());
  button.addEventListener('click', () => {
    const cc = quoteTarget;
    button.hidden = true;
    if (!cc) return;
    getSelection()?.removeAllRanges();
    prepareQuote(cc.tid, cc.mid, cc.passage);
  });
  document.body.appendChild(button);
  return button;
}

function placeButtonQuote() {
  const c = quotableSelection();
  quoteTarget = c;
  if (!c) { if (quoteButton) quoteButton.hidden = true; return; }
  if (!quoteButton) quoteButton = createQuoteButton();
  quoteButton.hidden = false;
  const finger = matchMedia('(pointer: coarse)').matches;
  const bw = quoteButton.offsetWidth || 100;
  const bh = quoteButton.offsetHeight || 30;
  let top = finger ? c.rect.bottom + 28 : c.top - bh - 6;
  if (top < 4) top = c.rect.bottom + 6;
  if (top + bh > innerHeight - 4) top = Math.max(4, c.top - bh - 6);
  const left = Math.min(Math.max(4, c.rect.right - bw / 2), innerWidth - bw - 4);
  quoteButton.style.top = `${Math.round(top)}px`;
  quoteButton.style.left = `${Math.round(left)}px`;
}

/** @type {ReturnType<typeof setTimeout>|number} */
let quoteWaiting = 0;
const followSelection = () => {
  clearTimeout(quoteWaiting);
  quoteWaiting = setTimeout(placeButtonQuote, 120);
};
document.addEventListener('selectionchange', followSelection);
addEventListener('scroll', () => { if (quoteButton && !quoteButton.hidden) placeButtonQuote(); },
  { capture: true, passive: true });
addEventListener('resize', followSelection);
addEventListener('odea:reponse-image', (ev) => {
  const { tid, piece: attachment } = /** @type {CustomEvent} */ (ev).detail || {};
  if (tid && attachment) prepareAnswerImage(tid, attachment);
});
addEventListener('odea:repondre-message', (ev) => {
  const { tid, message } = /** @type {CustomEvent} */ (ev).detail || {};
  if (tid && message) prepareReplyMessage(tid, message);
});

/**
 * The label of a pending reply in the banner.
 * @param {PendingReply} r
 */
function replyText(r) {
  if (r.citation != null) {
    return h('span', { class: 'cmp-answer-t cmp-quote', title: passageOf(r.citation) },
      tp('fil.reply_to_n', { n: r.message_id }), h('q', { text: excerpt(r.citation) }));
  }
  if (r.nom != null) return h('span', { class: 'cmp-answer-t' }, tp('fil.reply_to_image'), h('strong', { text: r.nom }));
  return h('span', { class: 'cmp-answer-t cmp-quote', title: r.preview || `#${r.message_id}` },
    tp('fil.reply_to_agent', { nom: r.author || `#${r.message_id}`, n: r.message_id }),
    r.preview ? h('span', { class: 'cmp-reply-preview', text: ` — ${r.preview}` }) : null);
}

/**
 * The reply banner of the composer of thread `tid`: what it replies to, and the way out of it.
 * @param {number} tid
 * @param {HTMLElement} ta the writing area, focused again when the reply is dropped
 * @returns {{el: HTMLElement, update: () => void, current: () => PendingReply|undefined, drop: () => void}}
 */
export function replyBanner(tid, ta) {
  const el = h('div', { class: 'cmp-answer', hidden: true });
  const update = () => {
    const r = pendingReplies.get(tid);
    clear(el);
    el.hidden = !r;
    if (!r) return;
    const withdraw = h('button', { class: 'cmp-attachment-x', type: 'button', text: '×',
      'aria-label': r.citation != null ? tp('fil.stop_quoting')
        : r.nom != null ? tp('fil.stop_replying_image')
          : tp('fil.stop_replying_message'),
      title: tp('fil.remove_btn') });
    withdraw.addEventListener('click', () => { pendingReplies.delete(tid); update(); ta.focus(); });
    el.append(replyText(r), withdraw);
  };
  return { el, update, current: () => pendingReplies.get(tid),
    drop: () => { pendingReplies.delete(tid); update(); } };
}
