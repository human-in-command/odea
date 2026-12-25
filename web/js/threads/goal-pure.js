// @ts-check

/**
 * @typedef {object} ThreadGoal
 * @property {string|null} [goal]
 * @property {boolean} [goal_stale]
 * @property {string|null} [goal_date]
 * @property {number} [goal_messages_since]
 * @property {number} [goal_reminders]
 * @property {string} [state]
 */

/**
 * @param {ThreadGoal} t
 * @param {(key: string, vars?: Record<string, unknown>) => string} tp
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
 * @param {ThreadGoal} t
 * @param {(base: string, n: number) => string} tn
 * @returns {string|null}
 */
export function goalReminderLine(t, tn) {
  if (!t || !t.goal || !t.goal_stale) return null;
  const n = t.goal_reminders;
  return typeof n === 'number' && n > 0 ? tn('fil.goal_reminded', n) : null;
}

/** @param {ThreadGoal|null|undefined} t @returns {boolean} */
export function canConfirmGoal(t) {
  return Boolean(t && t.goal && t.goal_stale && t.state !== 'archived');
}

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
