import { tn, tp } from '../i18n/i18n-pure.ts';
import { writtenAt } from './structure-lists-pure.ts';

export interface AwaitedSeat { seat: string; name: string; sessions: string; ready: number; expected: number }

export interface WaitingChange {
  change_id: number;
  gesture: string;
  structure_id: number;
  version: number;
  since: string;
  seats?: readonly AwaitedSeat[] | null;
}

const TITLES: Record<string, string> = { remove: 'structures.waiting_remove', replace: 'structures.waiting_replace' };

export const waitingTitle = (waiting: WaitingChange): string => tp(TITLES[waiting.gesture] || 'structures.waiting_change');

export const readyText = ({ ready, expected }: AwaitedSeat): string => tn('structures.waiting_ready', expected, { ready, expected });

export function waitingLines(waiting: WaitingChange, now: Date): string[] {
  return [
    `${waitingTitle(waiting)} · ${writtenAt(waiting.since, now)}`,
    ...(waiting.seats || []).map((seat) => `${seat.name} : ${readyText(seat)}`),
  ];
}
