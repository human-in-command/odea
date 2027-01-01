import { tn, tp } from '../i18n/i18n-pure.ts';
import type { Plan, Seat } from './structure-model-pure.ts';

export function teamCeiling(plan: Plan): number {
  const seats = new Map(plan.seats.map((seat) => [seat.key, seat]));
  const subtree = (seat: Seat, above: ReadonlySet<string>): number => {
    const path = new Set(above).add(seat.key);
    const below = plan.seats.filter((other) => other.above === seat.key && !path.has(other.key))
      .reduce((total, other) => total + subtree(other, path), 0);
    const held = seat.held_by === 'unlimited' ? Infinity : seat.held_by;
    return held + Math.min(below, seat.sessions_under ?? Infinity);
  };
  return plan.seats.filter((seat) => !seat.above || !seats.has(seat.above))
    .reduce((total, root) => total + subtree(root, new Set()), 0);
}

export function ceilingLine(most: number, crews: number): string {
  if (!Number.isFinite(most)) return tp('structures.ceiling_unlimited');
  const each = tn('structures.ceiling', most);
  return crews > 1 ? `${each} · ${tp('structures.ceiling_all', { total: most * crews, count: crews })}` : each;
}

export function shapeLine(plan: Plan): string {
  return [
    tn('structures.seats', plan.seats.length),
    tn('structures.standing_threads', (plan.threads || []).length),
    tn('structures.temporary_threads', (plan.templates || []).length),
  ].join(' · ');
}

export function held(inPlace: string, most: number, crewVersion: number, shownVersion: number | null): string {
  if (crewVersion !== shownVersion) return inPlace;
  return Number.isFinite(most) ? tp('structures.held_of', { held: inPlace, most }) : tp('structures.held_unlimited', { held: inPlace });
}
