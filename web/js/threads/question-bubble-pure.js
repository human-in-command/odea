// @ts-check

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

const SEEN_MIN = 48;
const MERGE = 34;
export const MARGIN = 18;

/**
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
 * @param {number} n
 * @param {string} direction
 * @returns {string}
 */
export function bubbleLabel(n, direction) {
  const ou = direction === 'bas' ? tp('bulle.below') : tp('bulle.above');
  return n > 1 ? tp('bulle.wait_many', { n, ou }) : tp('bulle.wait_one', { ou });
}

/**
 * @param {number} answeredTop
 * @param {unknown} otherTops
 * @returns {boolean}
 */
export function pendingQuestionBelow(answeredTop, otherTops) {
  if (!Number.isFinite(answeredTop) || !Array.isArray(otherTops)) return false;
  return otherTops.some((h) => Number.isFinite(h) && h >= answeredTop - 2);
}

/**
 * Never stick when another question remains below, so ResizeObserver/answer does not scroll down.
 * @param {{wasStuck?: boolean, questionBelow?: boolean}} [input]
 * @returns {boolean}
 */
export function stickAfterThreadResponse({ wasStuck = false, questionBelow = false } = {}) {
  if (questionBelow) return false;
  return Boolean(wasStuck);
}

/**
 * Keep scroll frozen while inline thread reply is in flight so /answer does not jump down.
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
