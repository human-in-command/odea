/*
 * Odea v2 — the user's interface, goal-pure.js:
 * pure helpers for the thread goal card (staleness status line, confirmation
 * eligibility, and refresh fingerprint). Zero DOM, zero network, tested by
 * `node --test tests/front/threads/goal.test.mjs`.
 */

// @ts-check

/**
 * A thread detail as served (GET /api/v3/threads/{id}): the goal card fields.
 * @typedef {object} ThreadGoal
 * @property {string|null} [goal]
 * @property {boolean} [goal_stale]
 * @property {string|null} [goal_date]
 * @property {number} [goal_messages_since]
 * @property {number} [goal_reminders]
 * @property {string} [state]
 */

/**
 * Formats the sober staleness line displayed under a stale thread goal, or
 * returns null when the thread has no goal or its goal is fresh.
 *
 * @param {ThreadGoal} t - Thread detail payload from GET /api/v3/threads/{id}
 * @param {(key: string, vars?: Record<string, unknown>) => string} tp - Translation helper (key, params) => string
 * @returns {string|null}
 */
export function goalStaleLine(t, tp) {
  if (!t || !t.goal || !t.goal_stale) return null;
  const date = typeof t.goal_date === 'string' && t.goal_date.trim() ? t.goal_date.trim() : '';
  const count = Number.isInteger(t.goal_messages_since) && Number(t.goal_messages_since) >= 0
    ? t.goal_messages_since
    : null;
  if (date && count !== null) {
    return tp('fil.goal_stale_detail', {
      date,
      n: count,
      messages: count === 1 ? tp('fil.goal_msg_one') : tp('fil.goal_msg_many'),
    });
  }
  if (date) {
    return tp('fil.goal_stale_date', { date });
  }
  return tp('fil.goal_stale');
}

/**
 * The line saying how often the pilot was reminded of a stale goal, or null
 * when the goal is fresh or nobody was reminded.
 *
 * @param {ThreadGoal} t
 * @param {(base: string, n: number) => string} tn - Plural translation helper
 * @returns {string|null}
 */
export function goalReminderLine(t, tn) {
  if (!t || !t.goal || !t.goal_stale) return null;
  const n = t.goal_reminders;
  return typeof n === 'number' && n > 0 ? tn('fil.goal_reminded', n) : null;
}

/**
 * Reports whether the one-click "Confirm" action should be shown on the thread
 * goal card.
 */
/** @param {ThreadGoal|null|undefined} t @returns {boolean} */
export function canConfirmGoal(t) {
  return Boolean(t && t.goal && t.goal_stale && t.state !== 'archived');
}

/**
 * Stable fingerprint of the goal card so heartbeat and SSE refreshes redraw
 * the card whenever the goal text, staleness, review date, message count,
 * reminder count, or archive state changes.
 */
/** @param {ThreadGoal|null|undefined} t @returns {string} */
export function goalCardSig(t) {
  if (!t) return '[]';
  return JSON.stringify([
    t.goal || null,
    Boolean(t.goal_stale),
    t.goal_date || null,
    Number.isInteger(t.goal_messages_since) ? t.goal_messages_since : null,
    Number.isInteger(t.goal_reminders) ? t.goal_reminders : null,
    t.state || null,
  ]);
}
