// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import { CLOSED_LISTS } from '../core/limits-pure.ts';

/**
 * Strictest first: the closed list of apiv3.AllAutoAnswerThresholds.
 * @type {readonly string[]}
 */
export const THRESHOLDS = CLOSED_LISTS.autoAnswerThreshold;

/**
 * @typedef {{ threshold: string, option_1: number, other_option: number, text_only: number }} Figure
 * @typedef {{ threshold: string, option1: number, other: number, textOnly: number, total: number }} FigureRow
 * @typedef {{ body: string, options: number[] }} CorrectionForm
 */

/**
 * @param {unknown} v
 * @returns {string}
 */
export function normalizeThreshold(v) {
  return typeof v === 'string' && THRESHOLDS.includes(v) ? v : 'never';
}

/**
 * @param {unknown} v
 * @returns {string}
 */
export function thresholdLabel(v) {
  return tp(`aa.thr_${normalizeThreshold(v)}`);
}

/**
 * @param {unknown} v
 * @returns {string | null}
 */
export function raiseTarget(v) {
  const i = THRESHOLDS.indexOf(normalizeThreshold(v));
  return i > 0 ? THRESHOLDS[i - 1] : null;
}

/**
 * @param {string | null | undefined} autoDepartsAt
 * @param {(d: Date) => string} formatTime
 * @returns {string | null}
 */
export function departureText(autoDepartsAt, formatTime) {
  if (!autoDepartsAt) return null;
  const d = new Date(autoDepartsAt);
  if (Number.isNaN(d.getTime())) return null;
  return tp('aa.leaves_at', { time: formatTime(d) });
}

/**
 * @param {Figure[] | null | undefined} figures
 * @returns {FigureRow[]}
 */
export function figuresRows(figures) {
  /** @type {FigureRow[]} */
  const rows = [];
  for (const f of figures || []) {
    if (f.threshold === 'never' || !THRESHOLDS.includes(f.threshold)) continue;
    const option1 = Number(f.option_1) || 0;
    const other = Number(f.other_option) || 0;
    const textOnly = Number(f.text_only) || 0;
    rows.push({ threshold: f.threshold, option1, other, textOnly, total: option1 + other + textOnly });
  }
  return rows.sort((a, b) => THRESHOLDS.indexOf(a.threshold) - THRESHOLDS.indexOf(b.threshold));
}

/**
 * @param {unknown} v
 * @returns {string | null}
 */
export function automaticModeNotice(v) {
  return normalizeThreshold(v) === 'never' ? null : tp('aa.text_lost');
}

/**
 * @param {CorrectionForm} form
 * @param {{ status: string }} facts
 * @returns {{ ok: true } | { ok: false, reason: 'not_sent' | 'empty' | 'invalid_option' }}
 */
export function correctionCheck(form, facts) {
  if (facts.status !== 'sent') return { ok: false, reason: 'not_sent' };
  const options = form.options || [];
  if (!options.every((o) => Number.isInteger(o) && o >= 0)) return { ok: false, reason: 'invalid_option' };
  if (new Set(options).size !== options.length) return { ok: false, reason: 'invalid_option' };
  if (!form.body.trim() && !options.length) return { ok: false, reason: 'empty' };
  return { ok: true };
}

/**
 * @typedef {{ threshold: unknown, threshold_scope?: unknown, project_id?: unknown }} CorrectionOfferFacts
 */

/**
 * @param {CorrectionOfferFacts} facts
 * @returns {Array<'raise' | 'stop'>}
 */
export function correctionOffers(facts) {
  const threshold = normalizeThreshold(facts.threshold);
  /** @type {Array<'raise' | 'stop'>} */
  const out = [];
  if (raiseTarget(threshold)) out.push('raise');
  if (threshold !== 'never') out.push('stop');
  return out;
}

/**
 * @param {CorrectionOfferFacts} facts
 * @returns {number | null}
 */
function projectOf(facts) {
  return typeof facts.project_id === 'number' ? facts.project_id : null;
}

/**
 * @param {'raise' | 'stop'} kind
 * @param {CorrectionOfferFacts} facts
 * @returns {{ scope: 'project' | 'global', projectId: number | null, threshold: string } | null}
 */
export function offerTarget(kind, facts) {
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

/**
 * @param {'raise' | 'stop'} kind
 * @param {CorrectionOfferFacts} facts
 * @returns {'aa.raise' | 'aa.stop' | 'aa.stop_project'}
 */
export function offerLabelKey(kind, facts) {
  if (kind === 'raise') return 'aa.raise';
  return projectOf(facts) !== null ? 'aa.stop_project' : 'aa.stop';
}

/**
 * @param {'raise' | 'stop'} kind
 * @param {CorrectionOfferFacts} facts
 * @returns {'aa.raise_tip' | 'aa.stop_tip' | 'aa.stop_project_tip'}
 */
export function offerTipKey(kind, facts) {
  if (kind === 'raise') return 'aa.raise_tip';
  return projectOf(facts) !== null ? 'aa.stop_project_tip' : 'aa.stop_tip';
}

/**
 * Search all excerpts, not only [0]: a human correction or reply may be latest.
 * @param {any[] | null | undefined} excerpts
 * @returns {any | null}
 */
export function automaticExcerpt(excerpts) {
  return (excerpts || []).find((e) => !!e && !!e.automatic && !!e.request_id) || null;
}

/**
 * @param {{ open: boolean, reading: boolean, facts: { status: string } | null, done: boolean }} s
 * @returns {'closed' | 'reading' | 'failed' | 'not_sent' | 'form' | 'done'}
 */
export function correctionStage(s) {
  if (!s.open) return 'closed';
  if (s.done) return 'done';
  if (s.reading) return 'reading';
  if (!s.facts) return 'failed';
  if (s.facts.status !== 'sent') return 'not_sent';
  return 'form';
}
