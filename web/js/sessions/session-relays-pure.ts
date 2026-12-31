import type {
  UiHistoryLife as HistoryLife,
  UiOverviewSession as OverviewSession,
} from '../../../tests/front/types/api.generated.js';

export type LifeKey = number | string;

export const lifeKey = (life: HistoryLife): LifeKey => life.session_id ?? life.session_code;

export function successorKey(life: HistoryLife): LifeKey | null {
  return life.successor_session_id ?? life.successor_code;
}

export function relayKeys(head: OverviewSession, lives: Map<LifeKey, HistoryLife>): LifeKey[] {
  if (typeof lives.keys().next().value !== 'number') return [...(head.handoff_codes || []), head.code];
  return [...(head.handoff_session_ids || []), head.session_id];
}

export function formerCodes(session: OverviewSession): string[] {
  return [...new Set(session.handoff_codes || [])].filter((code) => code !== session.code);
}

const isOpen = (session: OverviewSession) => !session.ended_at && session.state !== 'ended';

function outranks(one: OverviewSession, other: OverviewSession): boolean {
  if (isOpen(one) !== isOpen(other)) return isOpen(one);
  return one.session_id > other.session_id;
}

export function sessionsByCode(sessions: OverviewSession[]): Map<string, OverviewSession> {
  const byCode: Map<string, OverviewSession> = new Map();
  for (const session of sessions) {
    const held = byCode.get(session.code);
    if (!held || outranks(session, held)) byCode.set(session.code, session);
  }
  return byCode;
}
