import { tn, tp } from '../i18n/i18n-pure.ts';
import { nodeId, participantNodeId, sheetThreads } from './structure-placement-pure.ts';
import type { SheetLayout, SheetPlan, SheetThread, SheetParticipant } from './structure-placement-pure.ts';

export const LEVELS = ['basic', 'standard', 'advanced', 'expert', 'max'] as const;
export type Level = typeof LEVELS[number];

export interface Seat {
  key: string;
  name: string;
  above?: string;
  brief?: string;
  levels: { lowest?: Level; highest: Level };
  held_by: number | 'unlimited';
  reinforce_at?: number;
  sessions_under?: number;
  opens_threads?: { total?: number | 'unlimited' | null; templates?: { template: string; at_most?: number }[]; on_request_of?: ('owner_agents' | 'outside')[] };
  questions_owner: boolean;
  answer_within: string;
  sessions_end: 'when_stopped' | 'when_delivered';
}
export interface Participant extends SheetParticipant { woken_by_all: boolean }
export type Weekday = 'mon' | 'tue' | 'wed' | 'thu' | 'fri' | 'sat' | 'sun';
export interface Wakeup { after?: string; every?: string; days?: readonly Weekday[]; at?: string; seats: readonly string[]; text: string }
export interface PlanThread extends SheetThread {
  name: string;
  goal?: string;
  participants: readonly Participant[];
  wakeups?: readonly Wakeup[];
  documents?: readonly string[];
  end: { kind: 'never' | 'freely' | 'after_answer'; seats?: string[]; owner?: boolean };
}
export interface Plan extends SheetPlan { seats: readonly Seat[]; threads?: readonly PlanThread[]; templates?: readonly PlanThread[] }
export type Documents = Readonly<Record<string, { id: number; title?: string }>>;
export const documentName = (key: string, documents: Documents): string => documents[key]?.title || key;
export const WEEKDAYS: readonly Weekday[] = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'];

export interface Structure { name: string; purpose: string; plan: Plan; layout?: SheetLayout }
export interface StructureView { structure: Structure; state: 'draft' | 'validated'; holders?: Record<string, number> }

export interface Fact { id: 'threads' | 'under' | 'questions' | 'answer' | 'end'; icon: string; short: string; label: string; full: string }

export function levelRange(levels: Seat['levels']): { from: number; to: number; text: string } {
  const to = LEVELS.indexOf(levels.highest);
  const from = levels.lowest ? LEVELS.indexOf(levels.lowest) : 0;
  const name = (level: Level): string => tp(`structures.level_${level}`);
  if (!levels.lowest) return { from, to, text: `≤ ${name(levels.highest)}` };
  return { from, to, text: levels.lowest === levels.highest ? name(levels.highest) : `${name(levels.lowest)} → ${name(levels.highest)}` };
}

export function occupancy(seat: Seat, holders?: Record<string, number>): string {
  const most = seat.held_by === 'unlimited' ? '∞' : String(seat.held_by);
  return holders ? `${holders[seat.key] || 0}/${most}` : most;
}

export function duration(text: string): string {
  return text.replace(/(\d+)([dhm])/g, (_, count: string, unit: string) => `${count} ${tp(`structures.unit_${unit}`)} `).trim();
}

export function limitText(value: number | 'unlimited' | undefined): string {
  if (value === undefined) return '—';
  return value === 'unlimited' ? tp('structures.unlimited') : String(value);
}

export function seatFacts(seat: Seat): Fact[] {
  const opens = seat.opens_threads?.total ?? 'unlimited';
  const fact = (id: Fact['id'], short: string, label: string, full: string, icon: string = id): Fact => ({ id, icon, short, label, full });
  const threads = fact('threads', opens === 0 ? tp('structures.none') : limitText(opens), tp('structures.cell_threads'),
    opens === 0 ? tp('structures.opens_none') : opens === 'unlimited' ? tp('structures.opens_free') : tp('structures.opens_most', { count: limitText(opens) }));
  const under = seat.sessions_under === undefined ? [] : [fact('under', String(seat.sessions_under), tp('structures.cell_under'),
    tp('structures.under_most', { count: seat.sessions_under }))];
  const ends = seat.sessions_end === 'when_delivered';
  return [
    threads,
    ...under,
    fact('questions', tp(seat.questions_owner ? 'structures.yes' : 'structures.no'), tp('structures.cell_questions'),
      tp(seat.questions_owner ? 'structures.asks' : 'structures.asks_not'), seat.questions_owner ? 'questions' : 'unasked'),
    fact('answer', duration(seat.answer_within), tp('structures.cell_answer'), tp('structures.answers_within', { time: duration(seat.answer_within) })),
    fact('end', tp(ends ? 'structures.end_delivered_short' : 'structures.end_stopped_short'), tp('structures.cell_end'),
      tp(ends ? 'structures.end_delivered' : 'structures.end_stopped'), ends ? 'delivered' : 'end'),
  ];
}

export function partyName(participant: SheetParticipant, plan: Plan): string {
  if (participant.party !== 'seat') return tp(`structures.party_${participant.party}`);
  return plan.seats.find((seat) => seat.key === participant.seat)?.name || participant.seat || '';
}

export function wokenParts(thread: PlanThread, plan: Plan): { first: string; more: string; short: string; full: string } | null {
  const names = thread.participants.filter((participant) => participant.woken_by_all).map((participant) => partyName(participant, plan));
  const [first, ...others] = names;
  if (first === undefined) return null;
  const more = others.length ? `+${others.length}` : '';
  return { first, more, short: more ? `${first} ${more}` : first, full: tp('structures.wakes', { names: names.join(', ') }) };
}

export function woken(thread: PlanThread, plan: Plan): { short: string; full: string } | null {
  const parts = wokenParts(thread, plan);
  return parts ? { short: parts.short, full: parts.full } : null;
}

export function closing(thread: PlanThread, plan: Plan): string {
  if (thread.end.kind !== 'after_answer') return '';
  const names = (thread.end.seats || []).map((seat) => partyName({ party: 'seat', seat, entry: 'present' }, plan));
  if (thread.end.owner) names.push(tp('structures.party_owner'));
  return tp('structures.closes_after', { names: names.join(', ') });
}

export function openers(thread: PlanThread, plan: Plan): Seat[] {
  return plan.seats.filter((seat) => seat.opens_threads?.total !== 0 && seat.opens_threads?.templates?.some((entry) => entry.template === thread.key));
}

export function opensToOutside(seat: Seat, plan: Plan): boolean {
  const opening = seat.opens_threads;
  if (!opening || opening.total === 0 || !(opening.on_request_of || []).includes('outside')) return false;
  const templates = plan.templates || [];
  return (opening.templates || []).some((entry) =>
    templates.find((thread) => thread.key === entry.template)?.participants.some((participant) => participant.party === 'outside'));
}

function wakeupMoment(wakeup: Wakeup): string {
  if (wakeup.after) return tp('structures.wakeup_after', { time: duration(wakeup.after) });
  if (wakeup.every) return tp('structures.wakeup_every', { time: duration(wakeup.every) });
  const days = wakeup.days?.length && wakeup.days.length < WEEKDAYS.length ? wakeup.days.map((day) => tp(`structures.day_${day}`)).join(', ') : tp('structures.day_all');
  return tp('structures.wakeup_at', { days, time: wakeup.at || '' });
}

export function wakeupLabel(wakeup: Wakeup, plan: Plan): string {
  const names = wakeup.seats.map((seat) => partyName({ party: 'seat', seat, entry: 'present' }, plan));
  return `${wakeupMoment(wakeup)} · ${names.join(', ')}`;
}

export function counted(key: 'wakeups' | 'documents', count: number): string {
  return tn(`structures.${key}`, count);
}

export function litNodes(plan: Plan, selected: string | null): Set<string> | null {
  if (!selected) return null;
  const lit = new Set([selected]);
  for (const { thread } of sheetThreads(plan)) {
    const pill = nodeId('thread', thread.key);
    const joined = thread.participants.map(participantNodeId);
    if (pill !== selected && !joined.includes(selected)) continue;
    lit.add(pill);
    for (const id of joined) lit.add(id);
  }
  return lit;
}
