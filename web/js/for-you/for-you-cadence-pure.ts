export type Level = import('../../../tests/front/types/api.generated.js').Apiv3QuestionTier;

export const LEVELS: readonly Level[] = ['timed', 'blocking', 'normal', 'background'];

const URGENT_LEFT_MS = 2 * 60000;
const URGENT_FRACTION = 0.2;

type Ranked = { request_id: number, tier?: Level, created_at?: string, remind_back?: boolean };

export const levelOf = (question: { tier?: Level }): Level => question.tier || 'normal';

export const isCounted = (question: { tier?: Level, auto_departs_at?: string }) => !question.auto_departs_at
  && question.tier !== 'background';

const at = (iso: string | undefined) => Date.parse(String(iso || '').replace(/(\.\d{3})\d+/, '$1')) || 0;

function deckComesFirst(deck: Ranked, question: Ranked) {
  const gap = LEVELS.indexOf(levelOf(question)) - LEVELS.indexOf('normal');
  if (gap) return gap > 0;
  return !question.remind_back && at(deck.created_at) < at(question.created_at);
}

export function priorityOrder<Question extends Ranked, Deck extends Ranked>(questions: Question[], decks: Deck[]): (Question | Deck)[] {
  const waiting = [...decks].sort((left, right) => at(left.created_at) - at(right.created_at));
  const merged: (Question | Deck)[] = [];
  for (const question of questions) {
    while (waiting.length && deckComesFirst(waiting[0], question)) merged.push(waiting.shift() as Deck);
    merged.push(question);
  }
  return [...merged, ...waiting];
}

type Levelled = { kind: string, level?: Level };

export function levelCounts(rows: Levelled[]): { level: Level, count: number }[] {
  return LEVELS.map((level) => ({ level, count: rows.filter((row) => row.kind === 'waiting' && row.level === level).length }))
    .filter((entry) => entry.count);
}

export function ribbonShown(counts: { level: Level }[], chosen: Level | null) {
  return !!chosen || counts.some((entry) => entry.level !== 'normal');
}

export function filterLevel<Row extends Levelled>(rows: Row[], level: Level | null): Row[] {
  if (!level) return rows;
  const kept = rows.filter((row) => (row.kind === 'waiting' ? row.level === level : row.kind !== 'system'));
  return kept.filter((row, index) => row.kind !== 'head' || (!!kept[index + 1] && kept[index + 1].kind !== 'head'));
}

export function outranks(level: Level | undefined, open: Level | undefined) {
  if (level !== 'timed' && level !== 'blocking') return false;
  return LEVELS.indexOf(level) < LEVELS.indexOf(open || 'normal');
}

export function countdownText(leftMs: number) {
  const seconds = Math.max(0, Math.ceil(leftMs / 1000));
  const pad = (value: number) => String(value).padStart(2, '0');
  return `${pad(Math.floor(seconds / 60))}:${pad(seconds % 60)}`;
}

export function decay(createdAt: string, expiresAt: string, now: number) {
  const end = at(expiresAt);
  const total = Math.max(1, end - at(createdAt));
  const left = Math.max(0, end - now);
  const fraction = Math.min(1, left / total);
  return { left, fraction, urgent: left < URGENT_LEFT_MS || fraction <= URGENT_FRACTION };
}

type Notified = { request_id: number, tier?: Level };

export function notificationPlan<Question extends Notified>(entries: Question[]) {
  return {
    timed: entries.filter((entry) => entry.tier === 'timed'),
    blocking: entries.filter((entry) => entry.tier === 'blocking'),
    normal: entries.filter((entry) => levelOf(entry) === 'normal'),
  };
}

export const settledAlerts = (shown: Iterable<number>, waiting: { request_id: number }[]) => [...shown]
  .filter((rid) => !waiting.some((question) => question.request_id === rid));
