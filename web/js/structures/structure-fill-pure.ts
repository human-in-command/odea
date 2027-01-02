import { tn, tp } from '../i18n/i18n-pure.ts';
import type { Crew } from './structure-lists-pure.ts';
import { LEVELS } from './structure-model-pure.ts';
import type { Level } from './structure-model-pure.ts';

export const FILL_REASONS = ['no_machine', 'no_agent', 'level_max', 'no_place', 'launch_failed'] as const;
export type FillReason = typeof FILL_REASONS[number];

export interface FillSeat {
  seat: string;
  seat_name: string;
  status: 'launched' | 'failed';
  action_id?: number;
  machine?: string;
  level?: string;
  reason?: FillReason;
  why?: string;
}

export interface FillReport {
  crew_id: number;
  seats: readonly FillSeat[];
}

export interface FillSeatLine {
  seat: string;
  name: string;
  status: 'launched' | 'failed';
  detail: string;
}

const REASON_KEYS: Record<FillReason, string> = {
  no_machine: 'structures.fill_reason_no_machine',
  no_agent: 'structures.fill_reason_no_agent',
  level_max: 'structures.fill_reason_level_max',
  no_place: 'structures.fill_reason_no_place',
  launch_failed: 'structures.fill_reason_launch_failed',
};

export function hasEmptySeat(crew: Pick<Crew, 'empty_seats'> | null | undefined): boolean {
  return (crew?.empty_seats ?? 0) > 0;
}

function levelText(level: string | undefined): string {
  if (!level) return '';
  return (LEVELS as readonly string[]).includes(level) ? tp(`structures.level_${level as Level}`) : level;
}

export function fillReasonText(seat: Pick<FillSeat, 'reason' | 'why'>): string {
  if (seat.reason && Object.hasOwn(REASON_KEYS, seat.reason)) return tp(REASON_KEYS[seat.reason]);
  return seat.why || tp('structures.fill_reason_launch_failed');
}

export function fillSeatLines(report: FillReport): FillSeatLine[] {
  return report.seats.map((entry) => {
    const name = entry.seat_name || entry.seat;
    if (entry.status === 'launched') {
      const detail = [tp('structures.fill_launched'), levelText(entry.level), entry.machine || ''].filter(Boolean).join(' · ');
      return { seat: entry.seat, name, status: 'launched', detail };
    }
    return { seat: entry.seat, name, status: 'failed', detail: fillReasonText(entry) };
  });
}

export function fillSummaryLine(report: FillReport): string {
  if (!report.seats.length) return tp('structures.fill_summary_none');
  const launched = report.seats.filter((entry) => entry.status === 'launched').length;
  const failed = report.seats.length - launched;
  if (failed === 0) return tn('structures.fill_summary_launched', launched);
  if (launched === 0) return tn('structures.fill_summary_failed', failed);
  return tp('structures.fill_summary_mixed', {
    launched: tn('structures.fill_part_launched', launched),
    failed: tn('structures.fill_part_failed', failed),
  });
}
