export type SessionEnd = import('../../../tests/front/types/api.generated.js').UiForYouSessionEndJSON;
export type SessionEndStep = SessionEnd['connector_step'];

const ENDING_KEYS: Partial<Record<SessionEndStep, string>> = {
  none: 'se.ending_requested',
  requested: 'se.ending_requested',
  in_progress: 'se.ending_in_progress',
  done: 'se.ending_done',
};

const STALLED_KEYS: Partial<Record<SessionEndStep, string>> = {
  none: 'se.stalled_none',
  failed: 'se.stalled_failed',
  rejected: 'se.stalled_rejected',
  cancelled: 'se.stalled_cancelled',
};

export function sessionEndCanAnswer(card: SessionEnd): boolean {
  return card.state === 'pending';
}

export function sessionEndStatusKey(card: SessionEnd): string {
  if (card.state === 'pending') return 'se.status_pending';
  if (card.state === 'ending') return ENDING_KEYS[card.connector_step] ?? 'se.ending_requested';
  return STALLED_KEYS[card.connector_step] ?? 'se.stalled_generic';
}

export function sessionEndThreadName(card: SessionEnd): string {
  if (card.thread_subject) return card.thread_subject;
  return card.thread_id === null ? '' : `#${card.thread_id}`;
}

export function sessionEndsSignature(list: SessionEnd[]): string {
  return JSON.stringify(list.map((card) => ({ ...card, last_activity_at: null })));
}
