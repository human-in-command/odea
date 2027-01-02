import { tn, tp } from '../i18n/i18n-pure.ts';

export interface Attention {
  kind: string;
  next_step: string;
  since: string;
  crew_id: number;
  crew_name: string;
  seat?: string;
  thread_id?: number;
  thread_subject?: string;
  message_id?: number;
  agreement_id?: number;
  count?: number;
  gesture?: string;
  constraint?: string;
  wait_cause?: string;
}

export interface AttentionSource {
  structure: number;
  name: string;
  attention: readonly Attention[];
  seats: readonly { key: string; name: string; above?: string }[];
  pausedCrews?: ReadonlySet<number>;
}

export interface AttentionAct {
  label: string;
  target: { seat: string; crew: number } | { thread: number } | { crew: number; lift_pause: true } | { crew: number; fill_crew: true };
}

export interface AttentionLine {
  structure: number;
  title: string;
  where: string;
  act: AttentionAct | null;
  secondary?: AttentionAct | null;
}

const TITLES: Record<string, string> = {
  seat_empty: 'structures.attention_seat_empty',
  seat_overloaded: 'structures.attention_seat_overloaded',
  request_late: 'structures.attention_request_late',
  agreement_late: 'structures.attention_agreement_late',
  gesture_repeated: 'structures.attention_gesture_repeated',
  thread_crowded: 'structures.attention_thread_crowded',
  handoff_waiting: 'structures.attention_handoff_waiting',
  crew_paused: 'structures.attention_crew_paused',
};

const GESTURES = ['open_thread', 'enter_thread', 'leave_thread', 'launch_session', 'question_owner', 'close_thread',
  'wake', 'rename_thread', 'reopen_thread', 'change_level', 'reply', 'alert_above'];

const RULES = ['place', 'brief', 'levels', 'held_by', 'reinforce_at', 'sessions_under', 'opens_threads', 'questions_owner',
  'answer_within', 'sessions_end', 'goal', 'participants', 'woken_by_all', 'wakeups', 'documents', 'end'];

const named = (known: readonly string[], prefix: string, value = ''): string => (known.includes(value) ? tp(`structures.${prefix}_${value}`) : value);

const SEAT_STEPS: Record<string, string> = {
  place_session: 'structures.attention_place',
  launch_session: 'structures.launch_agent',
  change_structure: 'structures.attention_change',
};

const THREAD_STEPS = ['open_thread', 'answer_agreement'];

const MINUTE = 60_000;

export function sinceText(since: string, now: Date): string {
  const minutes = Math.floor((now.getTime() - new Date(since).getTime()) / MINUTE);
  if (!(minutes >= 1)) return tp('structures.since_now');
  if (minutes < 60) return tp('structures.since_minutes', { n: minutes });
  if (minutes < 60 * 24) return tp('structures.since_hours', { n: Math.floor(minutes / 60) });
  return tn('structures.since_days', Math.floor(minutes / (60 * 24)));
}

function actOf(found: Attention, editable: boolean): AttentionAct | null {
  if (found.next_step === 'lift_pause') {
    return { label: tp('structures.attention_lift_pause'), target: { crew: found.crew_id, lift_pause: true } };
  }
  if (THREAD_STEPS.includes(found.next_step)) {
    return found.thread_id ? { label: tp('structures.attention_open_thread'), target: { thread: found.thread_id } } : null;
  }
  const label = SEAT_STEPS[found.next_step];
  if (!label || !found.seat || (found.next_step === 'change_structure' && !editable)) return null;
  return { label: tp(label), target: { seat: found.seat, crew: found.crew_id } };
}

const isPaused = (found: Attention, source: AttentionSource): boolean =>
  Boolean(source.pausedCrews?.has(found.crew_id)) || source.attention.some((item) => item.kind === 'crew_paused' && item.crew_id === found.crew_id);

function secondaryActOf(found: Attention, source: AttentionSource, editable: boolean): AttentionAct | null {
  if (found.next_step === 'lift_pause' && found.seat && editable) {
    return { label: tp('structures.attention_lower_minimum'), target: { seat: found.seat, crew: found.crew_id } };
  }
  if (found.kind === 'seat_empty' && !isPaused(found, source)) {
    return { label: tp('structures.fill'), target: { crew: found.crew_id, fill_crew: true } };
  }
  return null;
}

function lineOf(found: Attention, source: AttentionSource, now: Date, editable: boolean, all: boolean): AttentionLine {
  const seatObj = found.seat ? source.seats.find((held) => held.key === found.seat) : undefined;
  const seat = seatObj?.name || found.seat || '';
  const aboveKey = seatObj?.above || '';
  const above = aboveKey ? source.seats.find((held) => held.key === aboveKey)?.name || aboveKey : '';
  const rule = named(RULES, 'rule', found.constraint);
  const kind = found.kind === 'gesture_repeated' && rule
    ? 'structures.attention_gesture_ruled'
    : found.kind === 'handoff_waiting' && found.wait_cause === 'levels_unread'
      ? 'structures.attention_handoff_levels_unread'
      : found.kind === 'crew_paused' && above
        ? 'structures.attention_crew_paused_above'
        : TITLES[found.kind];
  const thread = found.kind === 'thread_crowded' ? found.thread_subject || '' : '';
  const title = tp((thread ? 'structures.attention_thread_named' : kind) || 'structures.attention_other', { seat, above, rule, thread, gesture: named(GESTURES, 'gesture', found.gesture), count: found.count || 0 });
  const unnamed = title.includes(seat) ? '' : seat;
  const secondary = secondaryActOf(found, source, editable);
  return {
    structure: source.structure,
    title,
    where: [all ? source.name : '', unnamed, found.crew_name, sinceText(found.since, now)].filter(Boolean).join(' · '),
    act: actOf(found, editable),
    ...(secondary ? { secondary } : {}),
  };
}

export function attentionLines(sources: readonly AttentionSource[], now: Date, editable: boolean, all: boolean): AttentionLine[] {
  return sources
    .flatMap((source) => source.attention.map((found) => ({ found, source })))
    .sort((one, other) => one.found.since.localeCompare(other.found.since))
    .map(({ found, source }) => lineOf(found, source, now, editable, all));
}

export const markedBlocks = (attention: readonly Attention[]): Set<string> =>
  new Set(attention.flatMap((found) => (found.seat ? [`seat:${found.seat}`] : [])));
