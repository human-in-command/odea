/*
 * Odea v2 — the user's interface, for-you-deck.js:
 * the card of a deck in the "For You" pile: its question and, for a deck of one decision, its
 * choices, the remark field and one "Send", as the answer column of the deck screen; a deck of
 * several is opened.
 *
 * Imports `for-you-shared.js`; never imports `for-you.js` or sibling `for-you-*.js` DOM modules.
 */

import { ago, api, clear, errorBox, h, navigate } from '../core/core.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { initials } from '../core/formats-pure.js';
import {
  answerCount, answerLabels, answerOutcome, answerAction, recommendedKey, sendDeckAnswer, unsentAnswer,
} from '../decks/decks-answer-pure.js';
import { blockChoices, clickStatus, statusClass } from '../decks/decks-choices-pure.js';
import { pendingRemarkCount, roundAfterRemark } from '../decks/decks-round-pure.js';
import { remarkBody } from '../decks/decks-remarks-pure.js';
import { remarkPath } from '../decks/decks-merge-pure.js';
import { documentFeedbackPath, drafts } from '../decks/decks-review-pure.js';
import { decisionBlock, deckCardMode, deckDoneKey } from './for-you-deck-pure.js';
import { forYouCorner, ptState, threadBut } from './for-you-shared.js';

/** @typedef {import('./for-you-deck-pure.js').DeckEntry} DeckEntry */
/** @typedef {import('./for-you-deck-pure.js').Deck} Deck */
/** @typedef {import('../decks/decks-blocks-pure.js').DeckBlock} DeckBlock */
/**
 * @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R
 * @typedef {import('../../../tests/front/types/api.generated.js').Routes[R]} Reply
 */
/** @typedef {Reply<'GET /api/v3/ui/threads/{thread_id}/decks/{document_id}'>} DeckDetail */
/** @typedef {Error & { status?: number, body?: { why?: string } }} Failure */

/** The remark already stored by a "Send" that was then refused: a retry does not post it twice. */
const posted = /** @type {Map<number, string>} */ (new Map());

/** @returns {Storage | undefined} */
function storage() {
  try { return window.localStorage; } catch (e) { return undefined; }
}

/** @param {string} path */
function openButton(path) {
  return h('button', { class: 'btn pt-dk-open', type: 'button', text: tp('msg.open'), onclick: () => navigate(path) });
}

/**
 * What the answer of one card holds: the deck as read, the panels, and the nodes.
 * @typedef {{
 *   entry: DeckEntry, stat: HTMLElement, sent: () => void, drafted: ReturnType<typeof drafts>,
 *   doc: DeckDetail | null, blocks: DeckBlock[], verdicts: number, busy: boolean,
 *   choices: HTMLElement, field: HTMLTextAreaElement, send: HTMLButtonElement, outcome: HTMLElement,
 * }} Answer
 */

/** A 401 is the lock screen's to say. @param {Answer} card @param {Failure} e */
function refused(card, e) {
  if (e.status !== 401) clear(card.stat).appendChild(errorBox(e));
}

/** The count and the line under "Send", which follow the field as it is typed. @param {Answer} card */
function drawSend({ doc, blocks, verdicts, busy, drafted, entry, field, send, outcome }) {
  const draft = drafted.readDocument(entry.deck.id);
  const remarks = pendingRemarkCount(doc);
  // after a refused "Send" the remark is already in the count, though the field still shows it
  const n = answerCount({ verdicts, remarks, draft: posted.get(entry.deck.id) === draft.trim() ? '' : draft });
  send.textContent = n ? `${tp('te.answer_send')} · ${n}` : tp('te.answer_send');
  send.disabled = busy || !doc;
  outcome.textContent = doc ? answerOutcome(answerAction({ remarks, draft, blocks }), doc) : '';
  field.classList.toggle('mine', !!draft.trim());
}

/** @param {Answer} card */
function draw(card) {
  const { doc, choices } = card;
  if (!doc) return;
  const block = decisionBlock(card.blocks);
  const advised = recommendedKey(block);
  const unsent = unsentAnswer(doc, card.verdicts);
  const held = /** @type {HTMLElement | null} */ (choices.contains(document.activeElement) ? document.activeElement : null);
  clear(choices).append(...(block ? blockChoices(block) : []).map((c) => {
    const on = !!block && block.status === c.key;
    const reco = c.key === advised;
    return h('button', { class: `trv-ans-choice st-${statusClass(c.key)}${reco ? ' reco' : ''}${on ? ' on' : ''}${on && unsent ? ' mine' : ''}`,
      type: 'button', 'aria-pressed': String(on), disabled: card.busy, dataset: { choice: c.key },
      onclick: () => choose(card, c.key) },
    h('span', { class: 'trv-ans-label', text: c.label }),
    reco ? h('span', { class: 'trv-ans-reco', text: tp('te.recommended') }) : null);
  }));
  if (held) /** @type {HTMLElement | null} */ (choices.querySelector(`[data-choice="${held.dataset.choice}"]`))?.focus({ preventScroll: true });
  drawSend(card);
}

/** @param {Answer} card */
async function load(card) {
  const { deck } = card.entry;
  try {
    card.doc = await api('GET', `/api/v3/ui/threads/${deck.thread_id}/decks/${deck.id}`);
    card.blocks = /** @type {DeckBlock[]} */ (/** @type {unknown} */ ((card.doc && card.doc.blocks) || []));
    const labels = answerLabels(card.doc);
    card.field.placeholder = labels.placeholder;
    card.field.setAttribute('aria-label', labels.ariaLabel);
    draw(card);
  } catch (e) {
    refused(card, /** @type {Failure} */ (e));
  }
}

/**
 * Holds the card still while a call is out: the pile is not redrawn under it.
 * @param {Answer} card
 * @param {() => Promise<void>} call
 */
async function holding(card, call) {
  if (card.busy || !card.doc) return;
  card.busy = true;
  ptState.sends.add(`deck:${card.entry.deck.id}`);
  clear(card.stat);
  draw(card);
  try {
    await call();
  } catch (e) {
    refused(card, /** @type {Failure} */ (e));
    // the deck may have moved under the card: read it again, the typed text stays
    if (/** @type {Failure} */ (e).status === 409) await load(card);
  }
  card.busy = false;
  ptState.sends.delete(`deck:${card.entry.deck.id}`);
  draw(card);
}

/**
 * Saved without waking the author, as on the deck screen; shown once the server confirms.
 * @param {Answer} card
 * @param {string} key
 */
function choose(card, key) {
  return holding(card, async () => {
    const block = decisionBlock(card.blocks);
    const status = block ? clickStatus(block.status, key) : null;
    if (!block || !status) return;
    /** @type {Reply<'POST /api/v3/ui/threads/{thread_id}/blocks/{block_id}/status'>} */
    const r = await api('POST', `/api/v3/ui/threads/${card.entry.thread_id}/blocks/${block.id}/status`,
      { status, version: block.version, silent: true });
    const changed = /** @type {DeckBlock} */ (/** @type {unknown} */ (r.block));
    card.blocks = card.blocks.map((b) => (b.id === block.id ? changed : b));
    card.verdicts += 1;
  });
}

/** @param {Answer} card */
function sendAnswer(card) {
  const { deck } = card.entry;
  const tid = deck.thread_id;
  return holding(card, async () => {
    await sendDeckAnswer({
      draft: card.field.value,
      blocks: card.blocks,
      postRemark: async (text) => {
        if (posted.get(deck.id) === text) return;
        /** @type {import('../../../tests/front/types/api.generated.js').ContentGlobalRemarkCreatedResponse} */
        const r = await api('POST', remarkPath(tid, deck.id, null), remarkBody(text, null, { silent: true }));
        posted.set(deck.id, text);
        // the pure rule returns the deck it is given, typed by the fields it changes
        card.doc = /** @type {DeckDetail} */ (/** @type {unknown} */ (
          roundAfterRemark(/** @type {import('../decks/decks-round-pure.js').RoundDoc} */ (/** @type {unknown} */ (card.doc)), r.remark.id)));
      },
      remarks: () => pendingRemarkCount(card.doc),
      postFeedback: (action) => api('POST', documentFeedbackPath(tid, deck.id), { action }),
    });
    posted.delete(deck.id);
    card.drafted.keepDocument(deck.id, '');
    card.field.value = '';
    card.sent();
  });
}

/**
 * The choices, the remark field and "Send" of a deck of one decision.
 * @param {DeckEntry} entry
 * @param {HTMLElement} stat where a refusal is said
 * @param {() => void} sent the server has the answer
 * @returns {HTMLElement}
 */
function answerPanel(entry, stat, sent) {
  /** @type {Answer} */
  const card = {
    entry, stat, sent, drafted: drafts(storage()), doc: null, blocks: [], verdicts: 0, busy: false,
    choices: h('div', { class: 'trv-ans-choices', role: 'group' }),
    field: /** @type {HTMLTextAreaElement} */ (h('textarea', { class: 'trv-ans-text', rows: '3' })),
    send: /** @type {HTMLButtonElement} */ (h('button', { class: 'btn primary sends-agent trv-ans-send', type: 'button' })),
    outcome: h('p', { class: 'trv-ans-outcome faint', role: 'status' }),
  };
  const id = entry.deck.id;
  card.field.value = card.drafted.readDocument(id);
  card.send.addEventListener('click', () => sendAnswer(card));
  card.field.addEventListener('input', () => { card.drafted.keepDocument(id, card.field.value); drawSend(card); });
  card.field.addEventListener('keydown', (ev) => {
    if (ev.key === 'Enter' && (ev.ctrlKey || ev.metaKey)) { ev.preventDefault(); sendAnswer(card); }
  });
  drawSend(card);
  load(card);
  return h('div', { class: 'pt-dk-answer' }, card.choices, card.field, card.send, card.outcome);
}

/**
 * A deck as a card of the pile: who delivered it, since when, in which thread, and its
 * question; then its answer, or the number of its decisions and "Open". It leaves once the
 * server has its answer.
 * @param {DeckEntry} entry
 */
export function deckCard(entry) {
  const { deck } = entry;
  const sent = () => ptState.callbacks.ptWithdrawnHere(entry.request_id, deckDoneKey(deck));
  const tid = deck.thread_id;
  const path = `/threads/${tid}/doc/t${deck.id}`;
  const stat = h('div', { class: 'pt-qstat', role: 'alert' });
  const author = deck.author || tp('pt.an_agent');
  return h('article', { class: 'pt-card above pt-dk', dataset: { rid: String(entry.request_id) }, 'aria-label': deck.question },
    h('div', { class: 'pt-stamp tard', 'aria-hidden': 'true', text: tp('pt.later') }),
    h('div', { class: 'pt-stamp suiv', 'aria-hidden': 'true', text: tp('pt.next_card') }),
    h('div', { class: 'pt-stamp ok', 'aria-hidden': 'true', text: tp('pt.stamp_sent') }),
    h('div', { class: 'pt-cwho' },
      h('span', { class: 'pt-av', 'aria-hidden': 'true', text: initials(author) }),
      h('b', { class: 'pt-cname', text: author }),
      h('button', { class: 'pt-cfil', type: 'button', title: threadBut(tid),
        text: `· ${deck.thread_subject || `#${tid}`}`, onclick: () => navigate(`/threads/${tid}`) }),
      forYouCorner(deck, h('span', { class: 'pt-cage', text: ago(entry.created_at) }))),
    h('h2', { class: 'pt-ctitle', text: deck.question }),
    h('p', { class: 'pt-dk-name faint', text: deck.title }),
    deckCardMode(deck) === 'answer'
      ? [answerPanel(entry, stat, sent), h('button', { class: 'link pt-dk-link', type: 'button', text: tp('msg.open'), onclick: () => navigate(path) })]
      : [h('p', { class: 'pt-dk-count', text: tn('pt.deck_decisions', deck.decisions) }), openButton(path)],
    stat);
}
