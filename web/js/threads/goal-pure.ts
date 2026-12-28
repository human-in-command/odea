type ThreadGoal = {
  goal?: string|null;
  goal_stale?: boolean;
  goal_date?: string|null;
  goal_messages_since?: number;
  goal_reminders?: number;
  state?: string;
};

export function goalStaleLine(t: ThreadGoal, tp: (key: string, vars?: Record<string, unknown>) => string): string|null {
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

export function goalReminderLine(t: ThreadGoal, tn: (base: string, n: number) => string): string|null {
  if (!t || !t.goal || !t.goal_stale) return null;
  const n = t.goal_reminders;
  return typeof n === 'number' && n > 0 ? tn('fil.goal_reminded', n) : null;
}

export function canConfirmGoal(t: ThreadGoal|null|undefined): boolean {
  return Boolean(t && t.goal && t.goal_stale && t.state !== 'archived');
}

export function goalCardSig(t: ThreadGoal|null|undefined): string {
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
