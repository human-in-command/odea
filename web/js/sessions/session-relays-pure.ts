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

export const refKey = (number: number | null | undefined, code: string): string => number ? `#${number}` : code;

export const lineKey = (line: { session_id?: number | null, code: string }): string => refKey(line.session_id, line.code);

export function memberKeys(thread: { members?: string[] | null, member_session_ids?: number[] }): string[] {
  return (thread.members || []).map((code, rank) => refKey(thread.member_session_ids?.[rank], code));
}

export function keptMembers<T extends { members?: string[] | null, member_session_ids?: number[] }>(thread: T, keep: (key: string) => boolean): { members: string[], member_session_ids?: number[] } {
  const stays = memberKeys(thread).map(keep);
  const members = (thread.members || []).filter((_, rank) => stays[rank]);
  if (!thread.member_session_ids) return { members };
  return { members, member_session_ids: thread.member_session_ids.filter((_, rank) => stays[rank]) };
}

type Keyed = { session_id?: number | null, code: string };

export const sessionKeys = (session: Keyed): string[] => [...new Set([lineKey(session), session.code])];

export type Relayed = { number?: number | null, code?: string | null, formerNumbers?: number[] | null, formerCodes?: string[] | null, open?: boolean };

export function relayBook<T>(items: T[], read: (item: T) => Relayed) {
  const numbers: Map<number, T> = new Map();
  const codes: Map<string, T> = new Map();
  const ranked = items.map((item) => ({ item, ref: read(item) })).sort((one, other) =>
    (Number(one.ref.open ?? false) - Number(other.ref.open ?? false)) || ((one.ref.number || 0) - (other.ref.number || 0)));
  for (const { item, ref } of ranked) {
    for (const former of ref.formerNumbers || []) numbers.set(former, item);
    for (const former of ref.formerCodes || []) codes.set(former, item);
  }
  for (const { item, ref } of ranked) {
    if (ref.number) numbers.set(ref.number, item);
    if (ref.code) codes.set(ref.code, item);
  }
  return {
    find: (number: number | null | undefined, code: string | null | undefined): T | undefined =>
      (number ? numbers.get(number) : undefined) ?? (code ? codes.get(code) : undefined),
  };
}

type Told = Pick<OverviewSession, 'code' | 'handoff_codes' | 'handoff_session_ids'> & { session_id?: number | null, state?: string, ended_at?: string | null };

export const relayOf = (session: Told): Relayed => ({
  number: session.session_id, code: session.code, open: !session.ended_at && session.state !== 'ended',
  formerNumbers: session.handoff_session_ids, formerCodes: session.handoff_codes,
});

export const sessionBook = <T extends Told>(sessions: T[]) => relayBook(sessions, relayOf);
