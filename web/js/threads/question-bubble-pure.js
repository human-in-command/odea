// @ts-check

// The bubble that leads back to a question off screen. The question lives only once in the
// thread, whole and answerable where it is; when it leaves the message viewport, a small
// round bubble is placed on the right edge, at the height where the question sits in the
// scroll (like a mark in the scrollbar). Clicking scrolls back up to it. Pure: geometry in,
// bubbles out.

import { tp } from '../i18n/i18n-pure.js';

/**
 * @typedef {object} QuestionCard
 * @property {number} rid
 * @property {number} top
 * @property {number} height
 *
 * @typedef {object} BubbleWindow
 * @property {number} [scrollTop]
 * @property {number} [clientHeight]
 * @property {number} [scrollHeight]
 *
 * @typedef {object} QuestionBubble
 * @property {number[]} rids
 * @property {number} y
 * @property {string} direction
 */

/** How much of a question must be visible for it to count as "on screen" (px). */
const SEEN_MIN = 48;
/** Two bubbles closer than this become one, with the count (px). */
const MERGE = 34;
/** Top and bottom margin of the bubble in the viewport (px). */
export const MARGIN = 18;

/**
 * `cards`: [{ rid, top, height }], `top` in the content frame (scrollTop + offset to the
 * top of the viewport). `win`: { scrollTop, clientHeight, scrollHeight }. Returns the
 * bubbles to place, top to bottom: [{ rids, y, direction }]: `y` in the viewport (px from its
 * top), `direction` 'haut' (the question is above) or 'bas'. A sufficiently visible question has
 * no bubble.
 * @param {QuestionCard[]|null|undefined} cards
 * @param {BubbleWindow|null|undefined} win
 * @returns {QuestionBubble[]}
 */
export function questionBubbles(cards, win) {
  const { scrollTop = 0, clientHeight = 0, scrollHeight = 0 } = win || {};
  if (!clientHeight || !scrollHeight) return [];
  const bottom = scrollTop + clientHeight;
  /** @type {QuestionBubble[]} */
  const out = [];
  const sorted = (cards || []).filter((c) => c && c.height > 0)
    .slice().sort((a, b) => a.top - b.top);
  for (const c of sorted) {
    const seen = Math.min(c.top + c.height, bottom) - Math.max(c.top, scrollTop);
    if (seen >= Math.min(c.height, SEEN_MIN)) continue;
    const middle = (c.top + Math.min(c.height, 120) / 2) / scrollHeight;
    const y = Math.round(Math.max(MARGIN, Math.min(clientHeight - MARGIN, middle * clientHeight)));
    const direction = c.top < scrollTop ? 'haut' : 'bas';
    const der = out[out.length - 1];
    if (der && der.direction === direction && y - der.y < MERGE) der.rids.push(c.rid);
    else out.push({ rids: [c.rid], y, direction: direction });
  }
  return out;
}

/**
 * The label of a bubble (tooltip and screen reader). Pure.
 * @param {number} n
 * @param {string} direction
 * @returns {string}
 */
export function bubbleLabel(n, direction) {
  const ou = direction === 'bas' ? tp('bulle.below') : tp('bulle.above');
  return n > 1 ? tp('bulle.wait_many', { n, ou }) : tp('bulle.wait_one', { ou });
}

/**
 * Tells whether at least one other pending question remains at the same height or lower in
 * the thread than the one just answered (`answeredTop`, `otherTops` in px in the same
 * frame).
 * @param {number} answeredTop
 * @param {unknown} otherTops
 * @returns {boolean}
 */
export function pendingQuestionBelow(answeredTop, otherTops) {
  if (!Number.isFinite(answeredTop) || !Array.isArray(otherTops)) return false;
  return otherTops.some((h) => Number.isFinite(h) && h >= answeredTop - 2);
}

/**
 * Should the stream stay pinned to the bottom right after sending an inline answer to a
 * question in the thread (`.pt-q-fil`)?
 *  - If at least one unanswered question remains lower: never (`false`), even if the stack
 *    of questions touched the bottom of the stream (avoids `ResizeObserver` or the answer
 *    message sliding the stack).
 *  - Otherwise (single question or last of the stack): only keep the current state
 *    (`wasStuck`), without ever forcing a jump if the user was reading higher up.
 * @param {{wasStuck?: boolean, questionBelow?: boolean}} [input]
 * @returns {boolean}
 */
export function stickAfterThreadResponse({ wasStuck = false, questionBelow = false } = {}) {
  if (questionBelow) return false;
  return Boolean(wasStuck);
}

/**
 * Should we stick to the bottom when new messages arrive in `suivreFil`?
 *  - Already stuck to the bottom: yes.
 *  - Inline answer to a thread question that froze the height (`threadReplyInFlight`): no (the
 *    `HUMAN_TYPE` message created by `/api/v3/ui/answer` must not scroll all the way down
 *    again).
 *  - Free message from the human (composer / other tab): yes.
 * @param {{wasStuck?: boolean, messages?: Array<{author?: {agent_type?: string}|null}|null>, humanType?: string, threadReplyInFlight?: boolean}} [input]
 * @returns {boolean}
 */
export function stickAfterNewMessages({
  wasStuck = false,
  messages: messageList = [],
  humanType: humanKind = 'human',
  threadReplyInFlight = false,
} = {}) {
  if (wasStuck) return true;
  if (threadReplyInFlight) return false;
  return (messageList || []).some((m) => Boolean(m && m.author && m.author.agent_type === humanKind));
}
