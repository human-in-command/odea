// @ts-check
/*
 * Odea v2 — the user's interface, auto-answers-pure.js:
 * the pure rules of the minimal screen of automatic answers in "For You": the closed list of
 * thresholds, the step that raises one, the time a card leaves, the figures of a threshold, the
 * notice of automatic mode and the checks of a correction. Pure logic (neither DOM nor network),
 * tested by `node --test tests/front/for-you/auto-answers-pure.test.mjs`.
 */

import { tp } from '../i18n/i18n-pure.js';

/**
 * The closed list of thresholds, strictest first (mirrors `apiv3.AllAutoAnswerThresholds`).
 * @type {readonly string[]}
 */
export const THRESHOLDS = Object.freeze(['never', 'from_95', 'from_90', 'from_80']);

/**
 * @typedef {{ threshold: string, option_1: number, other_option: number, text_only: number }} Figure
 * @typedef {{ threshold: string, option1: number, other: number, textOnly: number, total: number }} FigureRow
 * @typedef {{ body: string, options: number[] }} CorrectionForm
 */

/**
 * An unknown or absent threshold reads as `never`: an absent global threshold means never.
 * @param {unknown} v
 * @returns {string}
 */
export function normalizeThreshold(v) {
  return typeof v === 'string' && THRESHOLDS.includes(v) ? v : 'never';
}

/**
 * The label of a threshold in the interface language.
 * @param {unknown} v
 * @returns {string}
 */
export function thresholdLabel(v) {
  return tp(`aa.thr_${normalizeThreshold(v)}`);
}

/**
 * The threshold one step stricter, which raises the confidence floor: from 80 goes to 90, from
 * 90 to 95, from 95 to never. Null when there is no stricter step (never, or an unknown value).
 * @param {unknown} v
 * @returns {string | null}
 */
export function raiseTarget(v) {
  const i = THRESHOLDS.indexOf(normalizeThreshold(v));
  return i > 0 ? THRESHOLDS[i - 1] : null;
}

/**
 * When a card's automatic answer leaves, as a time of day (never a countdown). Null when the
 * card has no departure (it stays with the person) or when the date does not read.
 * @param {string | null | undefined} autoDepartsAt
 * @param {(d: Date) => string} formatTime the hour and minute formatter of the interface
 * @returns {string | null}
 */
export function departureText(autoDepartsAt, formatTime) {
  if (!autoDepartsAt) return null;
  const d = new Date(autoDepartsAt);
  if (Number.isNaN(d.getTime())) return null;
  return tp('aa.leaves_at', { time: formatTime(d) });
}

/**
 * The figures of the thresholds that apply (`never` has none, unknown values are dropped),
 * strictest first, with the total of answers each one counts.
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
 * The notice of automatic mode: while a threshold is on, text-only answers are lost. Null when
 * the threshold is `never`.
 * @param {unknown} v
 * @returns {string | null}
 */
export function automaticModeNotice(v) {
  return normalizeThreshold(v) === 'never' ? null : tp('aa.text_lost');
}

/**
 * Whether a correction may be sent. Only a `sent` automatic answer can be corrected, once (the
 * server keeps `sent` to `corrected` only). The correction states an option, a text, or both: it
 * needs at least one, and the options are distinct whole numbers.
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
 * The correction facts a card's offers read: the threshold that governs the card, the setting it
 * comes from, and its project when the person owns one.
 * @typedef {{ threshold: unknown, threshold_scope?: unknown, project_id?: unknown }} CorrectionOfferFacts
 */

/**
 * What the screen offers after a correction. It changes nothing by itself: the human clicks.
 * "raise" steps the governing threshold one level stricter, when there is one. "stop" turns
 * automatic answers off, for the card's project when it has one and for everything otherwise.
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
 * The project of a card in the facts, or null.
 * @param {CorrectionOfferFacts} facts
 * @returns {number | null}
 */
function projectOf(facts) {
  return typeof facts.project_id === 'number' ? facts.project_id : null;
}

/**
 * The one setting an offer writes, and the value it writes. "raise" changes the setting that
 * governs the card: its project's when the project sets its own threshold, else the global one.
 * "stop" sets the card's project to never when the card has one, else the global threshold.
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
 * The label key of an offer. "stop" names the project when the card has one.
 * @param {'raise' | 'stop'} kind
 * @param {CorrectionOfferFacts} facts
 * @returns {'aa.raise' | 'aa.stop' | 'aa.stop_project'}
 */
export function offerLabelKey(kind, facts) {
  if (kind === 'raise') return 'aa.raise';
  return projectOf(facts) !== null ? 'aa.stop_project' : 'aa.stop';
}

/**
 * The tooltip key of an offer, matching its label.
 * @param {'raise' | 'stop'} kind
 * @param {CorrectionOfferFacts} facts
 * @returns {'aa.raise_tip' | 'aa.stop_tip' | 'aa.stop_project_tip'}
 */
export function offerTipKey(kind, facts) {
  if (kind === 'raise') return 'aa.raise_tip';
  return projectOf(facts) !== null ? 'aa.stop_project_tip' : 'aa.stop_tip';
}

/**
 * The automatic answer among a card's latest excerpts. The human's own correction, or a reply, may
 * be the latest message, so the answer is searched in all of them, not only the first.
 * @param {any[] | null | undefined} excerpts
 * @returns {any | null}
 */
export function automaticExcerpt(excerpts) {
  return (excerpts || []).find((e) => !!e && !!e.automatic && !!e.request_id) || null;
}

/**
 * What the correction box shows, from its state: closed (the button), reading the facts, failed
 * (a button to read them again), not sent (no correction possible), the form, or done (the
 * offers). The state lives outside the nodes, so a redraw keeps the stage.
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
