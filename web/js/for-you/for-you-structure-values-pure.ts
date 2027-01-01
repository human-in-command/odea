import { currentAppLanguage, tp } from '../i18n/i18n-pure.ts';
import { documentName, duration, levelRange, limitText, partyName, wakeupLabel } from '../structures/structure-model-pure.ts';
import type { Documents, Plan, PlanThread, Seat } from '../structures/structure-model-pure.ts';

export const listed = (names: readonly string[]): string =>
  new Intl.ListFormat(currentAppLanguage(), { type: 'conjunction' }).format(names);

const joined = (names: readonly string[]): string => (names.length ? listed(names) : tp('structures.none'));
const yesNo = (value: boolean): string => tp(value ? 'structures.yes' : 'structures.no');
const seatNames = (keys: readonly string[], plan: Plan): string[] =>
  keys.map((seat) => partyName({ party: 'seat', seat, entry: 'present' }, plan));

function openingText(seat: Seat, plan: Plan): string {
  const opening = seat.opens_threads;
  if (opening?.total === 0) return tp('structures.opens_never');
  const templates = (opening?.templates || []).map((entry) => {
    const name = plan.templates?.find((thread) => thread.key === entry.template)?.name || entry.template;
    return tp(entry.at_most === undefined ? 'structures.template_free' : 'structures.template_most', { name, count: entry.at_most });
  });
  const requesters = (opening?.on_request_of || []).map((party) => tp(`structures.party_${party}`));
  return [limitText(opening?.total ?? 'unlimited'), ...templates,
    requesters.length ? tp('structures.opens_for', { names: requesters.join(', ') }) : ''].filter(Boolean).join(' · ');
}

const SEAT: Record<string, (seat: Seat, plan: Plan) => string> = {
  name: (seat) => seat.name,
  place: (seat, plan) => (seat.above ? seatNames([seat.above], plan)[0] || seat.above : tp('structures.party_owner')),
  brief: (seat) => seat.brief || '—',
  levels: (seat) => levelRange(seat.levels).text,
  held_by: (seat) => limitText(seat.held_by),
  reinforce_at: (seat) => (seat.reinforce_at === undefined ? tp('structures.boost_none') : tp('structures.boost', { count: seat.reinforce_at })),
  sessions_under: (seat) => (seat.sessions_under === undefined ? tp('structures.unlimited') : String(seat.sessions_under)),
  opens_threads: openingText,
  questions_owner: (seat) => yesNo(seat.questions_owner),
  answer_within: (seat) => duration(seat.answer_within),
  sessions_end: (seat) => tp(seat.sessions_end === 'when_delivered' ? 'structures.end_delivered_short' : 'structures.end_stopped_short'),
};

function endText(thread: PlanThread, plan: Plan): string {
  if (thread.end.kind !== 'after_answer') return tp(`structures.end_${thread.end.kind}`);
  const names = seatNames(thread.end.seats || [], plan);
  if (thread.end.owner) names.push(tp('structures.party_owner'));
  return tp('structures.end_after_answer', { names: names.join(', ') });
}

const THREAD: Record<string, (thread: PlanThread, plan: Plan, documents: Documents) => string> = {
  name: (thread) => thread.name,
  goal: (thread) => thread.goal || '—',
  participants: (thread, plan) => joined(thread.participants.map((participant) => (participant.entry === 'may_enter'
    ? tp('structures.req_may_enter', { name: partyName(participant, plan) }) : partyName(participant, plan)))),
  woken_by_all: (thread, plan) => joined(thread.participants.filter((participant) => participant.woken_by_all)
    .map((participant) => partyName(participant, plan))),
  wakeups: (thread, plan) => joined((thread.wakeups || []).map((wakeup) => `${wakeupLabel(wakeup, plan)} · ${wakeup.text}`)),
  documents: (thread, _plan, documents) => joined((thread.documents || []).map((key) => documentName(key, documents))),
  end: endText,
};

const SETTINGS_OF_NEW: Record<'seat' | 'thread', readonly string[]> = {
  seat: ['place', 'brief', 'levels', 'held_by', 'reinforce_at', 'sessions_under', 'opens_threads', 'questions_owner', 'answer_within', 'sessions_end'],
  thread: ['goal', 'participants', 'woken_by_all', 'wakeups', 'documents', 'end'],
};

export type Subject = 'seat' | 'thread' | 'template';

export function settingsOfNew(object: Subject): readonly string[] {
  return SETTINGS_OF_NEW[object === 'seat' ? 'seat' : 'thread'];
}

export function settingText(version: { plan: Plan; documents: Documents } | undefined, object: string, key: string | undefined, field: string): string | undefined {
  if (!version) return undefined;
  const { plan, documents } = version;
  if (object === 'seat') {
    const seat = plan.seats.find((item) => item.key === key);
    return seat && SEAT[field]?.(seat, plan);
  }
  if (object !== 'thread' && object !== 'template') return undefined;
  const thread = (object === 'thread' ? plan.threads : plan.templates)?.find((item) => item.key === key);
  return thread && THREAD[field]?.(thread, plan, documents);
}
