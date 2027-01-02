import { join, removeThread, withoutParty } from './structure-plan-pure.ts';
import type { Party } from './structure-plan-pure.ts';
import type { Plan, PlanThread, Wakeup } from './structure-model-pure.ts';

export type ThreadChange =
  | { field: 'name' | 'goal'; value: string }
  | { field: 'temporary'; value: boolean }
  | { field: 'woken'; party: Party; value: boolean }
  | { field: 'joins' | 'enters' | 'leaves'; party: Party }
  | { field: 'pin' | 'unpin'; document: string }
  | { field: 'opener'; seat: string; value: boolean }
  | { field: 'wakeup_add'; value: Wakeup }
  | { field: 'wakeup_remove'; index: number }
  | { field: 'end'; value: 'freely' | 'after_answer' }
  | { field: 'awaits'; party: Party; value: boolean };

const NAME_MAX = 200;
const GOAL_MAX = 600;

const isTemplate = (plan: Plan, key: string): boolean => (plan.templates || []).some((thread) => thread.key === key);

function replace(plan: Plan, key: string, change: (thread: PlanThread) => PlanThread): Plan {
  const over = (list: readonly PlanThread[] = []): PlanThread[] => list.map((thread) => (thread.key === key ? change(thread) : thread));
  return { ...plan, threads: over(plan.threads), templates: over(plan.templates) };
}

function moved(plan: Plan, thread: PlanThread, temporary: boolean): Plan {
  const wakeups = (thread.wakeups || []).filter((wakeup) => (temporary ? !wakeup.at && !wakeup.days : !wakeup.after));
  const next: PlanThread = { ...thread, wakeups, end: { kind: temporary ? 'freely' : 'never' } };
  const rest = removeThread(plan, thread.key);
  return temporary
    ? { ...rest, templates: [...(rest.templates || []), next] }
    : { ...rest, threads: [...(rest.threads || []), next] };
}

function opener(plan: Plan, key: string, seat: string, opens: boolean): Plan {
  return {
    ...plan,
    seats: plan.seats.map((candidate) => {
      if (candidate.key !== seat || (!opens && !candidate.opens_threads)) return candidate;
      const others = (candidate.opens_threads?.templates || []).filter((entry) => entry.template !== key);
      const templates = opens ? [...others, { template: key }] : others;
      const held = candidate.opens_threads?.total ?? 'unlimited';
      const total = opens && held === 0 ? 1 : held;
      return { ...candidate, opens_threads: { ...candidate.opens_threads, total, templates } };
    }),
  };
}

function awaited(thread: PlanThread, party: Party, waits: boolean): PlanThread {
  if (party.party === 'owner') return { ...thread, end: { ...thread.end, owner: waits } };
  const others = (thread.end.seats || []).filter((seat) => seat !== party.seat);
  return { ...thread, end: { ...thread.end, seats: waits && party.seat ? [...others, party.seat] : others } };
}

export function editThread(plan: Plan, key: string, change: ThreadChange): Plan {
  const thread = [...(plan.threads || []), ...(plan.templates || [])].find((candidate) => candidate.key === key);
  if (!thread) return plan;
  switch (change.field) {
    case 'name':
      return change.value.trim() ? replace(plan, key, (held) => ({ ...held, name: change.value.trim().slice(0, NAME_MAX) })) : plan;
    case 'goal':
      return replace(plan, key, (held) => ({ ...held, goal: change.value.slice(0, GOAL_MAX) }));
    case 'temporary':
      return change.value === isTemplate(plan, key) ? plan : moved(plan, thread, change.value);
    case 'woken':
      return replace(plan, key, (held) => ({ ...held, participants: held.participants.map((participant) =>
        (participant.party === change.party.party && participant.seat === change.party.seat
          ? { ...participant, woken_by_all: change.value }
          : participant)) }));
    case 'joins':
      return join(plan, key, change.party);
    case 'pin':
      return replace(plan, key, (held) => ({ ...held, documents: [...(held.documents || []).filter((entry) => entry !== change.document), change.document] }));
    case 'unpin':
      return replace(plan, key, (held) => ({ ...held, documents: (held.documents || []).filter((entry) => entry !== change.document) }));
    case 'enters':
      return join(plan, key, change.party, 'may_enter');
    case 'leaves':
      return replace(plan, key, (held) => withoutParty(held, change.party));
    case 'opener':
      return opener(plan, key, change.seat, change.value);
    case 'wakeup_add':
      return replace(plan, key, (held) => ({ ...held, wakeups: [...(held.wakeups || []), change.value] }));
    case 'wakeup_remove':
      return replace(plan, key, (held) => ({ ...held, wakeups: (held.wakeups || []).filter((_, index) => index !== change.index) }));
    case 'end':
      return replace(plan, key, (held) => ({ ...held, end: { kind: change.value } }));
    case 'awaits':
      return replace(plan, key, (held) => awaited(held, change.party, change.value));
  }
}
