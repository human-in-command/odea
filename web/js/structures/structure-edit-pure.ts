import { LEVELS } from './structure-model-pure.ts';
import type { Level, Plan, Seat } from './structure-model-pure.ts';

export type SeatChange =
  | { field: 'name' | 'brief'; value: string }
  | { field: 'lowest'; value: Level | '' }
  | { field: 'highest'; value: Level }
  | { field: 'held_by'; value: Seat['held_by'] }
  | { field: 'reinforce_at' | 'sessions_under'; value: number | undefined }
  | { field: 'opens'; value: number | 'unlimited' }
  | { field: 'questions_owner'; value: boolean }
  | { field: 'answer_within'; value: string }
  | { field: 'sessions_end'; value: Seat['sessions_end'] }
  | { field: 'above'; value: string }
  | { field: 'temporary'; template: string; value: boolean }
  | { field: 'at_most'; template: string; value: number | undefined }
  | { field: 'requester'; requester: Requester; value: boolean };

export type Requester = 'owner_agents' | 'outside';
export const REQUESTERS: readonly Requester[] = ['owner_agents', 'outside'];

const NAME_MAX = 100;
const BRIEF_MAX = 1500;
const UNITS: Record<string, string> = { m: 'm', min: 'm', h: 'h', d: 'd', j: 'd' };

export function readDuration(text: string): string | null {
  const parts = /^\s*(\d+)\s*(min|m|h|d|j)\s*$/i.exec(text);
  const unit = UNITS[(parts?.[2] || '').toLowerCase()];
  return parts && unit && Number(parts[1]) > 0 ? `${Number(parts[1])}${unit}` : null;
}

export function readCount(text: string, least: number): number | undefined {
  const count = Number(text.trim());
  return text.trim() && Number.isInteger(count) ? Math.max(count, least) : undefined;
}

const rank = (level: Level): number => LEVELS.indexOf(level);

type Opening = NonNullable<Seat['opens_threads']>;

const openingsOf = (seat: Seat): Opening => seat.opens_threads || { total: 'unlimited' };

function temporaries(seat: Seat, template: string, opens: boolean): Opening {
  const held = openingsOf(seat);
  const others = (held.templates || []).filter((entry) => entry.template !== template);
  return { ...held, total: opens && held.total === 0 ? 1 : held.total, templates: opens ? [...others, { template }] : others };
}

function atMost(seat: Seat, template: string, count: number | undefined): Opening {
  const held = openingsOf(seat);
  return { ...held, templates: (held.templates || []).map((entry) => (entry.template !== template ? entry
    : { template, ...(count === undefined ? {} : { at_most: count }) })) };
}

function requesters(seat: Seat, requester: Requester, asks: boolean): Opening {
  const held = openingsOf(seat);
  const others = (held.on_request_of || []).filter((entry) => entry !== requester);
  return { ...held, on_request_of: asks ? [...others, requester] : others };
}

function changed(seat: Seat, change: SeatChange): Seat {
  const next = { ...seat };
  switch (change.field) {
    case 'name':
      next.name = change.value.trim().slice(0, NAME_MAX) || seat.name;
      break;
    case 'brief':
      next.brief = change.value.slice(0, BRIEF_MAX);
      break;
    case 'lowest': {
      const highest = change.value && rank(change.value) > rank(seat.levels.highest) ? change.value : seat.levels.highest;
      next.levels = change.value ? { lowest: change.value, highest } : { highest };
      break;
    }
    case 'highest': {
      const lowest = seat.levels.lowest && rank(seat.levels.lowest) > rank(change.value) ? change.value : seat.levels.lowest;
      next.levels = lowest ? { lowest, highest: change.value } : { highest: change.value };
      break;
    }
    case 'held_by':
      next.held_by = change.value;
      if (change.value === 1) delete next.reinforce_at;
      break;
    case 'reinforce_at':
    case 'sessions_under':
      if (change.value === undefined) delete next[change.field];
      else next[change.field] = change.value;
      break;
    case 'opens':
      next.opens_threads = { ...seat.opens_threads, total: change.value };
      break;
    case 'questions_owner':
      next.questions_owner = change.value;
      break;
    case 'answer_within':
      next.answer_within = change.value;
      break;
    case 'sessions_end':
      next.sessions_end = change.value;
      break;
    case 'above':
      if (change.value) next.above = change.value;
      else delete next.above;
      break;
    case 'temporary':
      next.opens_threads = temporaries(seat, change.template, change.value);
      break;
    case 'at_most':
      next.opens_threads = atMost(seat, change.template, change.value);
      break;
    case 'requester':
      next.opens_threads = requesters(seat, change.requester, change.value);
      break;
  }
  return next;
}

export function editSeat(plan: Plan, key: string, change: SeatChange): Plan {
  return { ...plan, seats: plan.seats.map((seat) => (seat.key === key ? changed(seat, change) : seat)) };
}
