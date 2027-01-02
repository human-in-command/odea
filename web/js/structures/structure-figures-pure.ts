import { currentAppLanguage, languageLocale, tp } from '../i18n/i18n-pure.ts';
import type { Plan } from './structure-model-pure.ts';

export type FiguresDays = 7 | 30;

export interface PeriodFigures {
  requests: number;
  answers: number;
  launches: number;
  refusals: number;
  median_answer_seconds?: number;
}

export interface FigureLine {
  agents: number;
  waiting_requests: number;
  current: PeriodFigures;
  previous: PeriodFigures;
}

export interface SeatFigures extends FigureLine {
  key: string;
  name: string;
}

export interface StructureFigures {
  days: number;
  total: FigureLine;
  seats: SeatFigures[] | null;
}

export interface LoadBadge {
  text: string;
  strong: boolean;
}

export interface FigureRow {
  id: 'requests' | 'answers' | 'answer_time' | 'launches' | 'refusals';
  label: string;
  value: string;
  delta: string;
}

export interface FigureCard {
  key: string | null;
  title: string;
  badge: LoadBadge;
  rows: FigureRow[];
}

const formatDecimal = (value: number): string =>
  new Intl.NumberFormat(languageLocale(currentAppLanguage()), { maximumFractionDigits: 1 }).format(value);

export function formatLoadNumber(value: number): string {
  const rounded = Math.round(value * 10) / 10;
  if (value > 0 && rounded === 0) return `< ${formatDecimal(0.1)}`;
  return formatDecimal(rounded);
}

export function formatFiguresDuration(seconds: number): string {
  const abs = Math.max(0, Math.round(seconds));
  if (abs < 60) return `${abs} ${tp('structures.unit_s')}`;
  const minutes = Math.round(abs / 60);
  if (minutes < 60) return `${minutes} ${tp('structures.unit_m')}`;
  const hours = Math.floor(minutes / 60);
  const remMinutes = minutes % 60;
  if (hours < 24) {
    return remMinutes ? `${hours} ${tp('structures.unit_h')} ${String(remMinutes).padStart(2, '0')}` : `${hours} ${tp('structures.unit_h')}`;
  }
  const days = Math.floor(hours / 24);
  const remHours = hours % 24;
  return remHours ? `${days} ${tp('structures.unit_d')} ${remHours} ${tp('structures.unit_h')}` : `${days} ${tp('structures.unit_d')}`;
}

export function formatCountDelta(current: number, previous: number): string {
  const diff = current - previous;
  if (diff === 0) return '0';
  return `${diff > 0 ? '+' : '-'}${Math.abs(diff)}`;
}

export function formatDurationDelta(current?: number, previous?: number): string {
  if (current === undefined || previous === undefined) return '';
  const diff = Math.round(current) - Math.round(previous);
  if (diff === 0) return '0';
  return `${diff > 0 ? '+' : '-'}${formatFiguresDuration(Math.abs(diff))}`;
}

export function panelLoadBadge(line: FigureLine, reinforceAt?: number): LoadBadge {
  if (line.agents === 0) return { text: tp('structures.figures_no_agent'), strong: true };
  const perAgent = line.waiting_requests / line.agents;
  const strong = reinforceAt !== undefined && perAgent > reinforceAt;
  return { text: tp('structures.figures_per_agent', { n: formatLoadNumber(perAgent) }), strong };
}

export function seatLoadBadge(seat: SeatFigures, reinforceAt?: number): LoadBadge | null {
  if (seat.waiting_requests <= 0) return null;
  if (seat.agents === 0) return { text: tp('structures.figures_no_agent'), strong: true };
  const perAgent = seat.waiting_requests / seat.agents;
  const strong = reinforceAt !== undefined && perAgent > reinforceAt;
  return { text: tp('structures.figures_waiting', { n: formatLoadNumber(perAgent) }), strong };
}

export function seatLoadMap(figures: StructureFigures | null, plan: Plan): Map<string, LoadBadge> {
  const map = new Map<string, LoadBadge>();
  if (!figures) return map;
  const thresholds = new Map(plan.seats.map((seat) => [seat.key, seat.reinforce_at]));
  for (const seat of figures.seats || []) {
    const badge = seatLoadBadge(seat, thresholds.get(seat.key));
    if (badge) map.set(seat.key, badge);
  }
  return map;
}

function rowsOf(line: FigureLine): FigureRow[] {
  const { current, previous } = line;
  const answerTime = current.median_answer_seconds === undefined
    ? tp('structures.figures_few_answers')
    : formatFiguresDuration(current.median_answer_seconds);
  return [
    { id: 'requests', label: tp('structures.figures_requests'), value: String(current.requests), delta: formatCountDelta(current.requests, previous.requests) },
    { id: 'answers', label: tp('structures.figures_answers'), value: String(current.answers), delta: formatCountDelta(current.answers, previous.answers) },
    { id: 'answer_time', label: tp('structures.figures_answer_time'), value: answerTime, delta: formatDurationDelta(current.median_answer_seconds, previous.median_answer_seconds) },
    { id: 'launches', label: tp('structures.figures_launches'), value: String(current.launches), delta: formatCountDelta(current.launches, previous.launches) },
    { id: 'refusals', label: tp('structures.figures_refusals'), value: String(current.refusals), delta: formatCountDelta(current.refusals, previous.refusals) },
  ];
}

export function figureCards(figures: StructureFigures, plan: Plan): { whole: FigureCard; seats: FigureCard[] } {
  const thresholds = new Map(plan.seats.map((seat) => [seat.key, seat.reinforce_at]));
  const whole: FigureCard = {
    key: null,
    title: tp('structures.figures_whole'),
    badge: panelLoadBadge(figures.total),
    rows: rowsOf(figures.total),
  };
  const seats = (figures.seats || []).map((seat) => ({
    key: seat.key,
    title: seat.name,
    badge: panelLoadBadge(seat, thresholds.get(seat.key)),
    rows: rowsOf(seat),
  }));
  return { whole, seats };
}
