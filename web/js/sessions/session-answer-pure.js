// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import { formatDateTime, formatHourMinute, parisDayKey } from '../core/formats-pure.js';

// Return null when absent or unreadable; never guess a time.
/**
 * @param {unknown} iso
 * @param {number} nowMs
 * @returns {string|null}
 */
export function answerMoment(iso, nowMs) {
  const ms = typeof iso === 'string' ? Date.parse(iso) : NaN;
  if (!Number.isFinite(ms)) return null;
  const at = new Date(ms);
  return parisDayKey(at) === parisDayKey(new Date(nowMs)) ? formatHourMinute(at) : formatDateTime(at);
}

/**
 * @param {{reason?: string}|null|undefined} answer
 * @returns {string|null}
 */
export function sessionAnswerState(answer) {
  if (!answer || typeof answer !== 'object') return null;
  switch (String(answer.reason || '')) {
    case 'subscription_suspended':
      return tp('ss.answer_suspended');
    case 'subscription_paused':
      return tp('ss.answer_paused');
    default:
      return null;
  }
}

// Unknown reason never renders as "will not answer" (#895).
/**
 * @param {{reason?: string, until?: string|null}|null|undefined} answer
 * @param {number} [nowMs]
 * @returns {string|null}
 */
export function sessionAnswerLine(answer, nowMs = Date.now()) {
  if (!answer || typeof answer !== 'object') return null;
  switch (String(answer.reason || '')) {
    case 'subscription_suspended':
      return tp('core.why_suspended');
    case 'subscription_paused': {
      const until = answerMoment(answer.until, nowMs);
      return until ? tp('core.why_paused', { quand: until }) : tp('core.why_paused_open');
    }
    default:
      return null;
  }
}
