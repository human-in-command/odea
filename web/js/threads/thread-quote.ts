
import { $$, clear, h } from '../core/core.ts';
import { ptPost } from '../for-you/for-you-post.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { authorName } from '../messages/messages.ts';
import { excerpt, passageOf, QUOTABLE_SELECTOR, quickReplyState } from '../composer/quote-pure.ts';
import { onAnswer } from '../viewer/viewer.ts';

export type QuotedMessage = Parameters<typeof quickReplyState>[0];
export type Author = Parameters<typeof authorName>[0];
export type Passage = Parameters<typeof passageOf>[0];
export type PendingReply = {
  message_id: number;
  citation?: Passage;
  author?: string|null;
  preview?: string|null;
};
export type ReplyZone = HTMLElement & {__updateReply: () => void, __targetAuthor?: (author: Author) => void};

const pendingReplies: Map<number, PendingReply> = new Map();

function composerOf(tid: number): ReplyZone|undefined {
  return ($$('.composer') as ReplyZone[]).find((z) => z.dataset.fil === String(tid));
}

function showReply(tid: number, author?: Author|null) {
  const zone = composerOf(tid);
  if (!zone) return;
  zone.__updateReply();
  if (zone.__targetAuthor && author) zone.__targetAuthor(author);
  const ta = (zone.querySelector('.cmp-text') as HTMLElement|null);
  zone.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
  if (ta) ta.focus({ preventScroll: true });
}

onAnswer(async (tid, image, text, status) => !!await ptPost(Number(tid), text, status, null, null,
  image.message_id, null, Number(image.id)));

function prepareQuote(tid: number, mid: number, crossing: Passage, message: {author?: Author|null}|null = null) {
  if (!passageOf(crossing)) return;
  pendingReplies.set(tid, { message_id: mid, citation: crossing });
  showReply(tid, message && message.author);
}

function prepareReplyMessage(tid: number, m: NonNullable<QuotedMessage> & {author?: Author|null}) {
  const state = quickReplyState(m, authorName(m.author || undefined));
  if (!state) return;
  pendingReplies.set(tid, (state as PendingReply));
  showReply(tid, m.author);
}

function messageZone(msg: HTMLElement): HTMLElement|null {
  for (let p = msg.parentElement; p; p = p.parentElement) {
    const z = (p.querySelector('.composer[data-fil]') as HTMLElement|null);
    if (z) return z;
  }
  return null;
}

addEventListener('odea:citer', (ev) => {
  const { el, tid, mid, message, passage: crossing } = (ev as CustomEvent).detail || {};
  if (tid != null && mid != null && crossing) {
    prepareQuote(Number(tid), Number(mid), crossing, message || null);
    return;
  }
  // UI message payloads may omit thread_id; resolve it from the live message card.
  const attached = el && el.isConnected && el.closest ? el.closest('.msg[data-mid]') : null;
  const msg = attached || (mid != null
    ? (document.querySelector(`.msg[data-mid="${Number(mid)}"]`) as HTMLElement|null) : null);
  const zone = msg && messageZone(msg);
  if (zone) prepareQuote(Number(zone.dataset.fil), Number(msg.dataset.mid), crossing, message || null);
});

export type QuoteTarget = {tid: number, mid: number, passage: string, rect: DOMRect, top: number};

let quoteButton: HTMLButtonElement|null = null;
let quoteTarget: QuoteTarget|null = null;

function quotableSelection(): QuoteTarget|null {
  const s = getSelection();
  if (!s || s.isCollapsed || !s.rangeCount) return null;
  const r = s.getRangeAt(0);
  const node = r.commonAncestorContainer;
  const element = node.nodeType === 1 ? (node as Element) : node.parentElement;
  const body = element?.closest(QUOTABLE_SELECTOR);
  const msg = body && (body.closest('.msg[data-mid]') as HTMLElement|null);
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
  const button = (h('button', { class: 'btn small primary quoted-answer',
    type: 'button', title: tp('fil.quote_reply_tip') }, tp('fil.quote_reply')) as HTMLButtonElement);
  button.addEventListener('mousedown', (ev: MouseEvent) => ev.preventDefault());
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

let quoteWaiting: ReturnType<typeof setTimeout>|number = 0;
const followSelection = () => {
  clearTimeout(quoteWaiting);
  quoteWaiting = setTimeout(placeButtonQuote, 120);
};
document.addEventListener('selectionchange', followSelection);
addEventListener('scroll', () => { if (quoteButton && !quoteButton.hidden) placeButtonQuote(); },
  { capture: true, passive: true });
addEventListener('resize', followSelection);
addEventListener('odea:repondre-message', (ev) => {
  const { tid, message } = (ev as CustomEvent).detail || {};
  if (tid && message) prepareReplyMessage(tid, message);
});

function replyText(r: PendingReply) {
  if (r.citation != null) {
    return h('span', { class: 'cmp-answer-t cmp-quote', title: passageOf(r.citation) },
      tp('fil.reply_to_n', { n: r.message_id }), h('q', { text: excerpt(r.citation) }));
  }
  return h('span', { class: 'cmp-answer-t cmp-quote', title: r.preview || `#${r.message_id}` },
    tp('fil.reply_to_agent', { nom: r.author ? (r.author.startsWith('@') ? r.author : `@${r.author}`) : `#${r.message_id}`, n: r.message_id }),
    r.preview ? h('span', { class: 'cmp-reply-preview', text: ` — ${r.preview}` }) : null);
}

export function replyBanner(tid: number, ta: HTMLElement): {el: HTMLElement, update: () => void, current: () => PendingReply|undefined, drop: () => void} {
  const el = h('div', { class: 'cmp-answer', hidden: true });
  const update = () => {
    const r = pendingReplies.get(tid);
    clear(el);
    el.hidden = !r;
    if (!r) return;
    const withdraw = h('button', { class: 'cmp-attachment-x', type: 'button', text: '×',
      'aria-label': r.citation != null ? tp('fil.stop_quoting') : tp('fil.stop_replying_message'),
      title: tp('fil.remove_btn') });
    withdraw.addEventListener('click', () => { pendingReplies.delete(tid); update(); ta.focus(); });
    el.append(replyText(r), withdraw);
  };
  return { el, update, current: () => pendingReplies.get(tid),
    drop: () => { pendingReplies.delete(tid); update(); } };
}
