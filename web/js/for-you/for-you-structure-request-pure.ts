import { tn, tp } from '../i18n/i18n-pure.ts';
import type { ForYouStructureRequestJSON, StructureDifferenceJSON } from '../../../tests/front/types/api.generated.js';
import { levelRange } from '../structures/structure-model-pure.ts';
import type { Documents, Plan, Seat } from '../structures/structure-model-pure.ts';
import { fillSummaryLine } from '../structures/structure-fill-pure.ts';
import type { FillReport } from '../structures/structure-fill-pure.ts';
import type { CrewRemovalPreview } from '../structures/structure-removal-pure.ts';
import { listed, settingText, settingsOfNew } from './for-you-structure-values-pure.ts';
import type { Subject } from './for-you-structure-values-pure.ts';

export interface Version { plan: Plan; name: string; purpose: string; documents: Documents }
export type StructureRequestCard = ForYouStructureRequestJSON & {
  plans?: { before?: Version; after?: Version };
  repository?: string;
  removal_preview?: CrewRemovalPreview;
};
export interface ChangeRow { label: string; before: string; after: string }
export interface OverviewSeat { key: string; name: string; depth: number; levels: string; limits: string[] }
export interface StructureOverview { purpose: string; maxAgents: string; seats: OverviewSeat[]; threads: string[]; templates: string[] }

export const isFirstValidation = (card: Pick<StructureRequestCard, 'gesture' | 'before'>): boolean =>
  card.gesture === 'validate' && !card.before;

export function structureRequestsHeroKey(cards: readonly Pick<StructureRequestCard, 'gesture' | 'before'>[] | null | undefined): string {
  const list = cards || [];
  return list.length > 0 && list.every(isFirstValidation) ? 'structures.req_hero_new' : 'structures.req_hero';
}

type Count = number | 'unlimited';

const FIELDS: Record<string, string> = {
  name: 'structures.seat_name', place: 'structures.req_field_place', brief: 'structures.brief', levels: 'structures.level',
  held_by: 'structures.held_by', reinforce_at: 'structures.cell_boost', sessions_under: 'structures.cell_under',
  opens_threads: 'structures.opens_threads', questions_owner: 'structures.cell_questions', answer_within: 'structures.cell_answer',
  sessions_end: 'structures.cell_end', purpose: 'structures.purpose', goal: 'structures.goal',
  participants: 'structures.req_field_participants', woken_by_all: 'structures.woken_by_all',
  wakeups: 'structures.wakeups_planned', documents: 'structures.documents_pinned', end: 'structures.thread_end',
};

const count = (value: Count): string => (value === 'unlimited' ? tp('structures.unlimited') : String(value));
const planOf = (card: StructureRequestCard): Plan | undefined => (card.plans?.after || card.plans?.before)?.plan;

function nameIn(card: StructureRequestCard, change: StructureDifferenceJSON): string {
  for (const plan of [card.plans?.after?.plan, card.plans?.before?.plan]) {
    const list = change.object === 'seat' ? plan?.seats : change.object === 'thread' ? plan?.threads : plan?.templates;
    const found = list?.find((item) => item.key === change.key)?.name;
    if (found) return found;
  }
  return change.key || '';
}

const holders = (card: StructureRequestCard, key: string | undefined, side: 'before' | 'after'): Count | undefined =>
  card.plans?.[side]?.plan.seats.find((seat) => seat.key === key)?.held_by;

function onlyLimit(card: StructureRequestCard): { seat: string; before: string; after: string } | null {
  const [change, ...others] = card.comparison.changes || [];
  if (card.gesture !== 'edit_draft' || !change || others.length || change.object !== 'seat' || change.field !== 'held_by') return null;
  const before = holders(card, change.key, 'before');
  const after = holders(card, change.key, 'after');
  if (before === undefined || after === undefined || before === 'unlimited' || after === 'unlimited') return null;
  return { seat: nameIn(card, change), before: count(before), after: count(after) };
}

const crewNames = (card: StructureRequestCard): string => listed((card.crews || []).map((crew) => crew.name));

const values = (card: StructureRequestCard) => ({
  structure: card.structure_name, crew: card.setup?.name || '', crews: crewNames(card), version: card.after?.version ?? '',
  repository: card.repository || '',
});

const byCrews = (key: string, card: StructureRequestCard): string => tn(key, (card.crews || []).length, values(card));

export function requestTitle(card: StructureRequestCard): string {
  const limit = onlyLimit(card);
  if (limit) return tp('structures.req_title_limit', limit);
  if (isFirstValidation(card)) return tp('structures.req_title_validate_new', values(card));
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
  if (isFirstValidation(card)) return tp('structures.req_what_validate_new', values(card));
  if (card.gesture === 'edit_draft' || card.gesture === 'validate') {
    return tn('structures.req_changes', (card.comparison.changes || []).length);
  }
  if (card.gesture === 'replace' || card.gesture === 'remove') return byCrews(`structures.req_what_${card.gesture}`, card);
  if (card.gesture === 'install' && card.setup?.repository_id !== undefined) {
    if (card.repository) return tp('structures.req_what_install_in', values(card));
    if (card.plans) return tp('structures.req_what_install_unread', values(card));
  }
  return tp(`structures.req_what_${card.gesture}`, values(card));
}

function whatAccepting(card: StructureRequestCard): string {
  const followed = (card.crews || []).length > 0;
  if (card.gesture === 'install') return tp(`structures.req_mode_${card.setup?.mode || 'observe'}`);
  if (card.gesture === 'archive') return tp('structures.req_accept_archive');
  if (card.gesture === 'switch_mode') return card.mode_after ? tp(`structures.req_mode_${card.mode_after}`) : '';
  if (!followed && (card.gesture === 'edit_draft' || card.gesture === 'validate')) {
    return tp(`structures.req_accept_${card.gesture}_alone`, values(card));
  }
  return byCrews(`structures.req_accept_${card.gesture}`, card);
}

function heldText(card: StructureRequestCard): string {
  const crews = (card.held_seats || []).map((crew) => {
    const seats = listed((crew.seats || []).map((seat) => tp('structures.req_seat_count', { seat: seat.name, count: seat.sessions })));
    return tp('structures.req_seats_in', { seats, crew: crew.crew_name });
  });
  return crews.length ? tp('structures.req_held', { list: crews.join(' ; ') }) : '';
}

function goneSeats(card: StructureRequestCard): string {
  const stops = card.gesture === 'replace'
    || ((card.gesture === 'validate' || card.gesture === 'edit_draft') && (card.crews || []).length > 0);
  if (!stops) return '';
  const gone = (card.comparison.changes || []).filter((change) => change.object === 'seat' && change.kind === 'removed' && !change.field)
    .map((change) => nameIn(card, change));
  return gone.length ? tn('structures.req_seats_gone', gone.length, { seats: listed(gone) }) : '';
}

type Pinned = { key: string; id?: number; title?: string };

function chosenBy(card: StructureRequestCard, pinned: Pinned): Pinned[] {
  const own = (card.crews || []).map((crew) => {
    const chosen = crew.documents?.[pinned.key];
    return chosen ? { key: pinned.key, id: chosen.id, title: chosen.title || `#${chosen.id}` } : pinned;
  });
  return own.length ? own : [pinned];
}

function pinnedNames(card: StructureRequestCard, pinned: Pinned[]): string {
  const read = pinned.flatMap((item) => chosenBy(card, item));
  const distinct = [...new Map(read.map((item) => [`${item.key}:${item.id ?? item.title}`, item])).values()];
  const names = distinct.map((item) => item.title || item.key);
  return distinct.map((item, at) => {
    const namesake = names.indexOf(names[at]) !== names.lastIndexOf(names[at]);
    return namesake && item.id !== undefined ? `${names[at]} (#${item.id})` : names[at];
  }).join(', ');
}

export function requestLines(card: StructureRequestCard): string[] {
  const open = (card.open_threads || []).map((thread) => {
    const documents = pinnedNames(card, thread.documents || []);
    return tp(documents ? 'structures.req_open_thread' : 'structures.req_open_thread_bare', { thread: thread.name, documents });
  }).join(' ');
  const staying = (card.staying_threads || []).map((thread) => tp('structures.req_staying_thread', { thread })).join(' ');
  return [`${whatChanges(card)} ${whatAccepting(card)}`, goneSeats(card), staying, heldText(card), open].filter(Boolean);
}

export const plansMissing = (card: StructureRequestCard): boolean =>
  (!!card.before && !card.plans?.before) || (!!card.after && !card.plans?.after);

function labelOf(card: StructureRequestCard, change: StructureDifferenceJSON, field: string | undefined): string {
  const object = tp(`structures.req_object_${change.object}`);
  const name = change.object === 'structure' || change.object === 'document' ? change.key || '' : nameIn(card, change);
  if (field === 'held_by' && change.object === 'seat') return tp('structures.req_field_holders', { seat: name });
  const subject = [object, name].filter(Boolean).join(' ');
  const setting = field ? tp(FIELDS[field] || 'structures.req_field_other') : '';
  return [subject, setting].filter(Boolean).join(' · ');
}

function documentTitles(before: Version | undefined, after: Version | undefined, key: string): { before: string; after: string } {
  const [former, next] = [before?.documents[key], after?.documents[key]];
  const namesakes = !!former?.title && former.title === next?.title && former.id !== next.id;
  const titled = (pinned: typeof former): string => {
    if (!pinned) return '—';
    return namesakes ? `${pinned.title} (#${pinned.id})` : pinned.title || `#${pinned.id}`;
  };
  return { before: titled(former), after: titled(next) };
}

function aboutRows(card: StructureRequestCard, change: StructureDifferenceJSON): ChangeRow[] | null {
  const { object, key = '', field } = change;
  const { before, after } = card.plans || {};
  if (object === 'document') {
    return [{ label: labelOf(card, change, undefined), ...documentTitles(before, after, key) }];
  }
  if (object !== 'structure') return null;
  if (card.gesture === 'install' || card.gesture === 'remove') return [];
  if (field !== 'name' && field !== 'purpose') return null;
  return [{ label: labelOf(card, change, field), before: before?.[field] || '—', after: after?.[field] || '—' }];
}

function changeRows(card: StructureRequestCard, change: StructureDifferenceJSON): ChangeRow[] {
  const about = aboutRows(card, change);
  if (about) return about;
  const { object, key, field, kind } = change;
  if (field) {
    const before = settingText(card.plans?.before, object, key, field);
    const after = settingText(card.plans?.after, object, key, field);
    return [{ label: labelOf(card, change, field), before: before ?? '—', after: after ?? tp(`structures.req_${kind}`) }];
  }
  const head = { label: labelOf(card, change, undefined), before: '—', after: tp(`structures.req_${kind}`) };
  if (kind !== 'added' || (object !== 'seat' && object !== 'thread' && object !== 'template')) return [head];
  const settings = settingsOfNew(object as Subject).flatMap((setting) => {
    const after = settingText(card.plans?.after, object, key, setting);
    return after === undefined ? [] : [{ label: labelOf(card, change, setting), before: '—', after }];
  });
  return [head, ...settings];
}

export function requestRows(card: StructureRequestCard): ChangeRow[] {
  if (card.gesture === 'archive' || isFirstValidation(card)) return [];
  const rows = plansMissing(card) ? [] : (card.comparison.changes || []).flatMap((change) => changeRows(card, change));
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

function orderedSeats(seats: readonly Seat[]): { seat: Seat; depth: number }[] {
  const byKey = new Map(seats.map((seat) => [seat.key, seat]));
  const children = new Map<string, Seat[]>();
  const roots: Seat[] = [];
  for (const seat of seats) {
    if (!seat.above || seat.above === seat.key || !byKey.has(seat.above)) {
      roots.push(seat);
    } else {
      const list = children.get(seat.above) || [];
      list.push(seat);
      children.set(seat.above, list);
    }
  }
  const visited = new Set<string>();
  const ordered: { seat: Seat; depth: number }[] = [];
  const visit = (seat: Seat, depth: number) => {
    if (visited.has(seat.key)) return;
    visited.add(seat.key);
    ordered.push({ seat, depth });
    for (const child of children.get(seat.key) || []) visit(child, depth + 1);
  };
  for (const seat of roots) visit(seat, 0);
  for (const seat of seats) if (!visited.has(seat.key)) visit(seat, 0);
  return ordered;
}

function seatLimits(seat: Seat): string[] {
  const limits = [seat.held_by === 'unlimited' ? tp('structures.unlimited') : tn('structures.req_seat_agents', seat.held_by)];
  if (seat.sessions_under !== undefined) limits.push(tp('structures.req_seat_under', { count: seat.sessions_under }));
  if (seat.reinforce_at !== undefined) limits.push(tp('structures.boost', { count: seat.reinforce_at }));
  return limits;
}

export function structureOverview(card: StructureRequestCard): StructureOverview | null {
  if (!isFirstValidation(card)) return null;
  const after = card.plans?.after;
  if (!after) return null;
  const { plan } = after;
  return {
    purpose: (after.purpose || '').trim(),
    maxAgents: count(card.sessions_after),
    seats: orderedSeats(plan?.seats || []).map(({ seat, depth }) => ({
      key: seat.key,
      name: seat.name || seat.key,
      depth,
      levels: seat.levels ? levelRange(seat.levels).text : '',
      limits: seatLimits(seat),
    })),
    threads: (plan?.threads || []).map((thread) => thread.name || thread.key).filter(Boolean),
    templates: (plan?.templates || []).map((template) => template.name || template.key).filter(Boolean),
  };
}

export type Post = (body: Record<string, unknown>) => Promise<unknown>;
type Refusal = { body?: { error?: string } };

export async function sendAnswer(post: Post, body: Record<string, unknown>): Promise<'done' | 'gone' | 'answered'> {
  try {
    await post(body);
    return 'done';
  } catch (error) {
    const refusal = (error as Refusal).body;
    if (refusal?.error === 'stale_version') return 'gone';
    if (refusal?.error === 'already_resolved') return 'answered';
    throw error;
  }
}

export function installFillToast(gesture: string | undefined, choiceId: string, answer: unknown): string {
  if (gesture !== 'install' || choiceId !== 'accept') return '';
  const fill = (answer as { fill?: FillReport } | null | undefined)?.fill;
  if (!fill || !Array.isArray(fill.seats) || !fill.seats.length) return '';
  return fillSummaryLine(fill);
}
