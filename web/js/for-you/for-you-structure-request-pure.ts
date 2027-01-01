import { tn, tp } from '../i18n/i18n-pure.ts';
import type { ForYouStructureRequestJSON, DomainCrewHeldSeats, StructureDifferenceJSON } from '../../../tests/front/types/api.generated.js';
import type { Plan } from '../structures/structure-model-pure.ts';

export type StructureRequestCard = ForYouStructureRequestJSON & { plans?: { before?: Plan; after?: Plan } };
export interface ChangeRow { label: string; before: string; after: string }

type Count = number | 'unlimited';

const FIELDS: Record<string, string> = {
  name: 'structures.seat_name', brief: 'structures.brief', levels: 'structures.level', held_by: 'structures.held_by',
  reinforcement: 'structures.boost_optional', sessions_under: 'structures.cell_under', opens_threads: 'structures.opens_threads',
  questions_owner: 'structures.cell_questions', answer_within: 'structures.cell_answer', sessions_end: 'structures.cell_end',
  purpose: 'structures.purpose', goal: 'structures.goal',
};

const count = (value: Count): string => (value === 'unlimited' ? tp('structures.unlimited') : String(value));
const planOf = (card: StructureRequestCard): Plan | undefined => card.plans?.after || card.plans?.before;

function nameIn(plan: Plan | undefined, change: StructureDifferenceJSON): string {
  const list = change.object === 'seat' ? plan?.seats : change.object === 'thread' ? plan?.threads : plan?.templates;
  return list?.find((item) => item.key === change.key)?.name || change.key || '';
}

const seatName = (card: StructureRequestCard, key: string): string =>
  planOf(card)?.seats.find((seat) => seat.key === key)?.name || key;

const holders = (card: StructureRequestCard, key: string | undefined, side: 'before' | 'after'): Count | undefined =>
  card.plans?.[side]?.seats.find((seat) => seat.key === key)?.held_by;

function onlyLimit(card: StructureRequestCard): { seat: string; before: string; after: string } | null {
  const [change, ...others] = card.comparison.changes || [];
  if (!change || others.length || change.object !== 'seat' || change.field !== 'held_by') return null;
  const before = holders(card, change.key, 'before');
  const after = holders(card, change.key, 'after');
  if (before === undefined || after === undefined) return null;
  return { seat: nameIn(planOf(card), change), before: count(before), after: count(after) };
}

const crewNames = (card: StructureRequestCard): string => (card.crews || []).map((crew) => crew.name).join(', ');

const values = (card: StructureRequestCard) => ({
  structure: card.structure_name, crew: card.setup?.name || '', crews: crewNames(card), version: card.after?.version ?? '',
});

export function requestTitle(card: StructureRequestCard): string {
  const limit = onlyLimit(card);
  if (limit) return tp('structures.req_title_limit', limit);
  return tp(`structures.req_title_${card.gesture}`, values(card));
}

function modeNames(card: StructureRequestCard): { before: string; after: string } | null {
  const { mode_before: before, mode_after: after } = card;
  return before && after ? { before: tp(`structures.mode_${before}`), after: tp(`structures.mode_${after}`) } : null;
}

function whatChanges(card: StructureRequestCard): string {
  const limit = onlyLimit(card);
  if (limit) return tp('structures.req_limit', limit);
  const modes = modeNames(card);
  if (modes) return tp('structures.req_mode_change', { ...values(card), ...modes });
  if (card.gesture === 'edit_draft' || card.gesture === 'validate') {
    return tn('structures.req_changes', (card.comparison.changes || []).length);
  }
  return tp(`structures.req_what_${card.gesture}`, values(card));
}

function whatAccepting(card: StructureRequestCard): string {
  const followed = (card.crews || []).length > 0;
  if (card.gesture === 'install') return tp(`structures.req_mode_${card.setup?.mode || 'observe'}`);
  if (card.gesture === 'switch_mode') return card.mode_after ? tp(`structures.req_mode_${card.mode_after}`) : '';
  const alone = !followed && (card.gesture === 'edit_draft' || card.gesture === 'validate');
  return tp(`structures.req_accept_${card.gesture}${alone ? '_alone' : ''}`, values(card));
}

const heldText = (card: StructureRequestCard): string => (card.held_seats || [])
  .flatMap((crew) => (crew.seats || []).map((seat) => tp('structures.req_seat_in', { seat: seat.name, count: seat.sessions, crew: crew.crew_name })))
  .join(', ');

export function requestLines(card: StructureRequestCard): string[] {
  const ready = (card.comparison.ready || []).map((seat) => seatName(card, seat.seat)).join(', ');
  const held = heldText(card);
  const open = (card.open_threads || []).map((thread) => tp('structures.req_open_thread', {
    thread: thread.name, documents: (thread.documents || []).map((pinned) => pinned.title || pinned.key).join(', '),
  })).join(' ');
  return [
    `${whatChanges(card)} ${whatAccepting(card)}`,
    ready ? tp('structures.req_ready', { seats: ready }) : '',
    held ? tp('structures.req_held', { list: held }) : '',
    open,
  ].filter(Boolean);
}

function changeRow(card: StructureRequestCard, change: StructureDifferenceJSON): ChangeRow {
  const object = tp(`structures.req_object_${change.object}`);
  const name = change.object === 'structure' || change.object === 'document' ? change.key || '' : nameIn(planOf(card), change);
  const subject = [object, name].filter(Boolean).join(' ');
  const field = change.field ? tp(FIELDS[change.field] || 'structures.req_field_other') : '';
  const label = [subject, field].filter(Boolean).join(' · ');
  if (change.field === 'held_by') {
    const before = holders(card, change.key, 'before');
    const after = holders(card, change.key, 'after');
    if (before !== undefined && after !== undefined) return { label, before: count(before), after: count(after) };
  }
  return { label, before: '—', after: tp(`structures.req_${change.kind}`) };
}

export function requestRows(card: StructureRequestCard): ChangeRow[] {
  const rows = (card.comparison.changes || []).map((change) => changeRow(card, change));
  const modes = modeNames(card);
  if (modes) rows.push({ label: tp('structures.req_mode_label'), ...modes });
  const { sessions_before: before, sessions_after: after } = card;
  rows.push({ label: tp('structures.req_per_crew'), before: count(before), after: count(after) });
  const crews = (card.crews || []).length;
  if (crews > 1) {
    const total = (value: Count): string => count(value === 'unlimited' ? value : value * crews);
    rows.push({ label: tp('structures.req_all_crews', { count: crews }), before: total(before), after: total(after) });
  }
  return rows;
}

export function heldSignature(held: readonly DomainCrewHeldSeats[] | null | undefined): string {
  return JSON.stringify((held || []).flatMap((crew) => (crew.seats || []).map((seat) => `${crew.crew_id}:${seat.key}:${seat.sessions}`)).sort());
}

export type Post = (body: Record<string, unknown>) => Promise<unknown>;
type Refusal = { body?: { error?: string; details?: { held_seats?: DomainCrewHeldSeats[] } } };

export async function sendAnswer(post: Post, body: Record<string, unknown>, seen: string): Promise<'done' | 'moved' | 'gone'> {
  try {
    await post(body);
    return 'done';
  } catch (error) {
    const refusal = (error as Refusal).body;
    if (refusal?.error === 'stale_version' || refusal?.error === 'already_resolved') return 'gone';
    if (refusal?.error !== 'confirmation_required') throw error;
    if (heldSignature(refusal.details?.held_seats) !== seen) return 'moved';
    await post({ ...body, confirm: true });
    return 'done';
  }
}
