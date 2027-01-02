import { h } from '../core/core-dom.ts';
import { flawOf } from './structure-acts.ts';
import { fillSeatLines, fillSummaryLine } from './structure-fill-pure.ts';
import type { FillReport } from './structure-fill-pure.ts';
import { source } from './structure-source.ts';

export interface FillOutcome {
  report?: FillReport;
  error?: string;
}

export type FillResults = Map<number, FillOutcome>;

export interface FillStore {
  crews: FillResults;
  attention: FillResults;
}

export const createFillStore = (): FillStore => ({ crews: new Map(), attention: new Map() });

export async function runFillCrew(crew: number, results: FillResults, reload: () => Promise<void>): Promise<void> {
  results.delete(crew);
  try {
    const answer = await source.fillCrew(crew);
    results.set(crew, { report: answer.fill || { crew_id: crew, seats: [] } });
  } catch (error) {
    results.set(crew, { error: flawOf(error).why });
    return;
  }
  await reload();
}

export function fillOutcomeNode(outcome: FillOutcome | undefined): HTMLElement | null {
  if (!outcome) return null;
  if (outcome.error) {
    return h('p', { class: 'st-note st-fill-error', role: 'status', text: outcome.error }) as HTMLElement;
  }
  if (!outcome.report) return null;
  const lines = fillSeatLines(outcome.report);
  return h('div', { class: 'st-fill-report', role: 'status' },
    h('p', { class: 'st-fill-summary', text: fillSummaryLine(outcome.report) }),
    lines.length ? h('ul', { class: 'st-fill-seats' }, lines.map((line) => h('li', {
      class: `st-fill-seat st-fill-${line.status}`,
      dataset: { seat: line.seat, status: line.status },
    },
    h('strong', { text: line.name }),
    h('span', { class: 'st-fill-detail', text: line.detail })))) : null) as HTMLElement;
}
