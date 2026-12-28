import { tp } from '../i18n/i18n-pure.ts';
import { CLOSED_LISTS } from '../core/limits-pure.ts';

/** Strictest first: the closed list of apiv3.AllAutoAnswerThresholds. */
export const THRESHOLDS: readonly string[] = CLOSED_LISTS.autoAnswerThreshold;

export type Figure = { threshold: string, option_1: number, other_option: number, text_only: number };
export type FigureRow = { threshold: string, option1: number, other: number, textOnly: number, total: number };
export type CorrectionForm = { body: string, options: number[] };

export function normalizeThreshold(v: unknown): string {
  return typeof v === 'string' && THRESHOLDS.includes(v) ? v : 'never';
}

export function thresholdLabel(v: unknown): string {
  return tp(`aa.thr_${normalizeThreshold(v)}`);
}

export function raiseTarget(v: unknown): string | null {
  const i = THRESHOLDS.indexOf(normalizeThreshold(v));
  return i > 0 ? THRESHOLDS[i - 1] : null;
}

export function departureText(autoDepartsAt: string | null | undefined, formatTime: (d: Date) => string): string | null {
  if (!autoDepartsAt) return null;
  const d = new Date(autoDepartsAt);
  if (Number.isNaN(d.getTime())) return null;
  return tp('aa.leaves_at', { time: formatTime(d) });
}

export function figuresRows(figures: Figure[] | null | undefined): FigureRow[] {
  const rows: FigureRow[] = [];
  for (const f of figures || []) {
    if (f.threshold === 'never' || !THRESHOLDS.includes(f.threshold)) continue;
    const option1 = Number(f.option_1) || 0;
    const other = Number(f.other_option) || 0;
    const textOnly = Number(f.text_only) || 0;
    rows.push({ threshold: f.threshold, option1, other, textOnly, total: option1 + other + textOnly });
  }
  return rows.sort((a, b) => THRESHOLDS.indexOf(a.threshold) - THRESHOLDS.indexOf(b.threshold));
}

export function automaticModeNotice(v: unknown): string | null {
  return normalizeThreshold(v) === 'never' ? null : tp('aa.text_lost');
}

export function correctionCheck(form: CorrectionForm, facts: { status: string }): { ok: true } | { ok: false, reason: 'not_sent' | 'empty' | 'invalid_option' } {
  if (facts.status !== 'sent') return { ok: false, reason: 'not_sent' };
  const options = form.options || [];
  if (!options.every((o) => Number.isInteger(o) && o >= 0)) return { ok: false, reason: 'invalid_option' };
  if (new Set(options).size !== options.length) return { ok: false, reason: 'invalid_option' };
  if (!form.body.trim() && !options.length) return { ok: false, reason: 'empty' };
  return { ok: true };
}

export type CorrectionOfferFacts = { threshold: unknown, threshold_scope?: unknown, project_id?: unknown };

export function correctionOffers(facts: CorrectionOfferFacts): Array<'raise' | 'stop'> {
  const threshold = normalizeThreshold(facts.threshold);
  const out: Array<'raise' | 'stop'> = [];
  if (raiseTarget(threshold)) out.push('raise');
  if (threshold !== 'never') out.push('stop');
  return out;
}

function projectOf(facts: CorrectionOfferFacts): number | null {
  return typeof facts.project_id === 'number' ? facts.project_id : null;
}

export function offerTarget(kind: 'raise' | 'stop', facts: CorrectionOfferFacts): { scope: 'project' | 'global', projectId: number | null, threshold: string } | null {
  const projectId = projectOf(facts);
  if (kind === 'stop') {
    return projectId !== null
      ? { scope: 'project', projectId, threshold: 'never' }
      : { scope: 'global', projectId: null, threshold: 'never' };
  }
  const next = raiseTarget(facts.threshold);
  if (!next) return null;
  return facts.threshold_scope === 'project' && projectId !== null
    ? { scope: 'project', projectId, threshold: next }
    : { scope: 'global', projectId: null, threshold: next };
}

export function offerLabelKey(kind: 'raise' | 'stop', facts: CorrectionOfferFacts): 'aa.raise' | 'aa.stop' | 'aa.stop_project' {
  if (kind === 'raise') return 'aa.raise';
  return projectOf(facts) !== null ? 'aa.stop_project' : 'aa.stop';
}

export function offerTipKey(kind: 'raise' | 'stop', facts: CorrectionOfferFacts): 'aa.raise_tip' | 'aa.stop_tip' | 'aa.stop_project_tip' {
  if (kind === 'raise') return 'aa.raise_tip';
  return projectOf(facts) !== null ? 'aa.stop_project_tip' : 'aa.stop_tip';
}

/** Search all excerpts, not only [0]: a human correction or reply may be latest. */
export function automaticExcerpt(excerpts: any[] | null | undefined): any | null {
  return (excerpts || []).find((e) => !!e && !!e.automatic && !!e.request_id) || null;
}

export function correctionStage(s: { open: boolean, reading: boolean, facts: { status: string } | null, done: boolean }): 'closed' | 'reading' | 'failed' | 'not_sent' | 'form' | 'done' {
  if (!s.open) return 'closed';
  if (s.done) return 'done';
  if (s.reading) return 'reading';
  if (!s.facts) return 'failed';
  if (s.facts.status !== 'sent') return 'not_sent';
  return 'form';
}
