import { tp } from '../i18n/i18n-pure.ts';
import type { DomainPlanProblem } from '../../../tests/front/types/api.generated.js';
import type { Plan } from './structure-model-pure.ts';

export interface Flaw {
  why: string;
  what_to_do: string;
  resource?: string;
  id?: string;
  code?: string;
  plan_problem?: DomainPlanProblem;
  held_seats?: HeldCrew[];
}

export interface HeldCrew { crew_name: string; seats: { name: string; sessions: number }[] }

function named(kind: 'seat' | 'thread', key: string | undefined, plan: Plan): string {
  const found = kind === 'seat'
    ? plan.seats.find((seat) => seat.key === key)?.name
    : [...(plan.threads || []), ...(plan.templates || [])].find((thread) => thread.key === key)?.name;
  return found ? tp('structures.quoted', { name: found }) : tp(`structures.a_${kind}`);
}

function heldText(crews: readonly HeldCrew[]): string {
  const listed = crews.map((crew) => tp('structures.held_crew', {
    name: tp('structures.quoted', { name: crew.crew_name }),
    seats: crew.seats.map((seat) => `${seat.name} (${seat.sessions})`).join(', '),
  }));
  return listed.length ? ` (${listed.join(' ; ')})` : '';
}

export function problemText(flaw: Flaw, plan: Plan): string {
  if (flaw.code === 'stale_version') return tp('structures.problem_stale');
  if (flaw.code === 'confirmation_required') return tp('structures.problem_confirm', { held: heldText(flaw.held_seats || []) });
  const problem = flaw.plan_problem;
  if (!problem) return tp(flaw.resource ? 'structures.problem_unknown' : 'structures.problem_failed');
  const others = [
    ...(problem.other_seats || []).map((key) => named('seat', key, plan)),
    ...(problem.other_threads || []).map((key) => named('thread', key, plan)),
  ];
  const kind = flaw.resource === 'thread' ? 'thread' : 'seat';
  const key = `structures.problem_${problem.code}`;
  const text = tp(key, { name: named(kind, flaw.id, plan), others: others.join(', ') || tp(`structures.a_${kind}`) });
  if (text === key) return tp('structures.problem_unknown');
  return text.charAt(0).toUpperCase() + text.slice(1);
}
