// @ts-check

import { levelSides } from './network-level-shape-pure.js';

export const WIDTH_MIN = 4.5;
export const WIDTH_SPAN = 41;
export const WIDTH_REF_K = 300;
export const WIDTH_EXPONENT = 0.62;
export const PAST_LOW = 0.46;
export const PAST_DECAY_MIN = 1000;
export const ENDED_DIM = 0.35;
export const LAYER_STEP_MS = 10 * 60000;
export const ACTIVITY_REACH_MS = 7 * 24 * 3600000;
export const SAMPLE_MS = 5 * 60000;
export const STRIPE_PITCH = 16;

/**
 * @typedef {[number, number]} Stamped
 * @typedef {{ at: number, level: string | null }} Effort
 * @typedef {object} Life
 * @property {string} code
 * @property {number} startMs
 * @property {number} endMs Infinity while the life goes on
 * @property {number | null} hibernatedMs
 * @property {number | null} wokenMs
 * @property {string | null} successorCode
 * @property {string | null} succession
 * @property {Effort[]} efforts sorted by time
 * @property {Stamped[]} context
 * @property {Stamped[]} activity
 * @property {any} sess the overview session, for its present sign
 * @property {number | null} lifetimeMin the cache lifetime its tool declares
 * @property {boolean} working measured at work now
 * @property {Life[]} [chain]
 * @typedef {object} Piece
 * @property {number} fromMs
 * @property {number} toMs
 * @property {number} width
 * @property {number} sides
 * @property {string | null} level
 * @property {'live' | 'thread' | 'step'} kind
 * @property {'work' | 'rest' | null} layer
 * @property {number} factor
 * @property {boolean} ended
 * @property {string} code
 */

/**
 * @param {Stamped[]} series
 * @param {number} at
 * @returns {number | null} the last value at or before the instant
 */
function lastAtOrBefore(series, at) {
  let lo = 0, hi = series.length - 1, found = -1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    if (series[mid][0] <= at) { found = mid; lo = mid + 1; } else hi = mid - 1;
  }
  return found < 0 ? null : series[found][1];
}

/**
 * @param {number | null | undefined} tokens
 * @returns {number} the width of a column, in points: the least when the context is unknown
 */
export function widthOf(tokens) {
  if (tokens == null || !(tokens >= 0)) return WIDTH_MIN;
  return WIDTH_MIN + WIDTH_SPAN * (tokens / 1000 / WIDTH_REF_K) ** WIDTH_EXPONENT;
}

/**
 * @param {Life[]} lives
 * @returns {Life[][]} the chains of lives, each in time order
 */
export function chainsOf(lives) {
  const byCode = new Map(lives.map((l) => [l.code, l]));
  const successors = new Set();
  for (const l of lives) if (l.successorCode && byCode.has(l.successorCode)) successors.add(l.successorCode);
  const seen = new Set();
  /** @type {Life[][]} */
  const out = [];
  /** @param {Life} start */
  const walk = (start) => {
    /** @type {Life[]} */
    const chain = [];
    /** @type {Life | undefined} */
    let cur = start;
    while (cur && !seen.has(cur.code)) {
      seen.add(cur.code);
      chain.push(cur);
      cur = cur.successorCode ? byCode.get(cur.successorCode) : undefined;
    }
    out.push(chain);
  };
  for (const l of lives) if (!successors.has(l.code)) walk(l);
  for (const l of lives) if (!seen.has(l.code)) walk(l);
  for (const chain of out) for (const l of chain) l.chain = chain;
  return out;
}

/**
 * @param {Life[]} chain
 * @param {number} at
 * @returns {Life | null} the life alive at the instant
 */
export function lifeAt(chain, at) {
  for (const l of chain) if (at >= l.startMs && at < l.endMs) return l;
  return null;
}

/**
 * @param {number} ageMin minutes since the instant looked at
 * @returns {number} the strength of the past: 1 at the instant, lower further back
 */
export function pastFactor(ageMin) {
  return PAST_LOW + (1 - PAST_LOW) * Math.exp(-Math.max(0, ageMin) / PAST_DECAY_MIN);
}

/**
 * @param {Life} life
 * @param {number} at
 * @param {number} nowMs
 * @returns {'work' | 'rest' | null} the layer of a slice of the past, null beyond the reach
 */
export function layerAt(life, at, nowMs) {
  if (nowMs - at > ACTIVITY_REACH_MS) return null;
  const slot = Math.floor(at / LAYER_STEP_MS) * LAYER_STEP_MS;
  const output = lastAtOrBefore(life.activity, slot);
  return output !== null && output > 0 ? 'work' : 'rest';
}

/**
 * @param {Life} life
 * @param {number} at
 * @param {number} nowMs
 * @returns {Piece} the piece of a life alive at the instant
 */
function livePiece(life, at, nowMs) {
  const hibernated = life.hibernatedMs !== null && at >= life.hibernatedMs && (life.wokenMs === null || at < life.wokenMs);
  const effort = lastEffort(life.efforts, at);
  return {
    fromMs: at, toMs: at, width: widthOf(lastAtOrBefore(life.context, at)), sides: levelSides(effort), level: effort,
    kind: hibernated ? 'thread' : 'live', layer: layerAt(life, at, nowMs), factor: pastFactor((nowMs - at) / 60000),
    ended: life.endMs <= nowMs, code: life.code,
  };
}

/**
 * @param {Effort[]} efforts sorted by time
 * @param {number} at
 * @returns {string | null} the level in force at the instant
 */
function lastEffort(efforts, at) {
  let level = null;
  for (const e of efforts) {
    if (e.at > at) break;
    level = e.level;
  }
  return level;
}

/**
 * @param {Life[]} chain
 * @param {number} at
 * @param {number} nowMs
 * @returns {Piece | null} the piece of the gap that follows the last life ended before the instant
 */
function gapPiece(chain, at, nowMs) {
  let before = null;
  for (const l of chain) if (l.endMs <= at) before = l;
  if (!before || before === chain[chain.length - 1]) return null;
  return {
    fromMs: at, toMs: at, width: WIDTH_MIN, sides: 0, level: null, kind: before.succession === 'hibernation' ? 'thread' : 'step',
    layer: null, factor: pastFactor((nowMs - at) / 60000), ended: false, code: before.code,
  };
}

/**
 * @param {Life[]} chain
 * @param {number} at
 * @param {number} nowMs
 * @returns {Piece | null} what the chain draws at the instant
 */
export function cellAt(chain, at, nowMs) {
  const life = lifeAt(chain, at);
  if (life) return livePiece(life, at, nowMs);
  return gapPiece(chain, at, nowMs);
}

/**
 * @param {Life[]} chain
 * @param {number} fromMs
 * @param {number} toMs
 * @param {number} nowMs
 * @returns {Piece[]} the pieces of the column over the span, merged while they stay alike
 */
export function piecesOf(chain, fromMs, toMs, nowMs) {
  /** @type {Piece[]} */
  const pieces = [];
  for (let t = fromMs; t < toMs; t += SAMPLE_MS) {
    const cell = cellAt(chain, t, nowMs);
    if (!cell) continue;
    const last = pieces[pieces.length - 1];
    if (last && last.toMs === t && last.kind === cell.kind && last.sides === cell.sides && last.level === cell.level && last.code === cell.code
      && last.layer === cell.layer && Math.abs(last.width - cell.width) < 0.01) {
      last.toMs = t + SAMPLE_MS;
    } else {
      pieces.push({ ...cell, fromMs: t, toMs: t + SAMPLE_MS });
    }
  }
  return pieces;
}

/**
 * @param {Piece} piece
 * @returns {number} the strength of the piece: a finished session is dimmed further
 */
export function strengthOf(piece) {
  return piece.factor * (piece.ended ? ENDED_DIM : 1);
}

/**
 * @param {number} heightUnits
 * @returns {number} how many stripes a hibernation shows over that height
 */
export function stripeCount(heightUnits) {
  return Math.max(0, Math.floor(heightUnits / STRIPE_PITCH));
}

/**
 * @param {Array<{ start: string, output: number }>} slices
 * @returns {Stamped[]} the activity of a session, sorted by slice start
 */
export function stampedActivity(slices) {
  return slices
    .map((s) => /** @type {Stamped} */ ([Date.parse(s.start), s.output]))
    .filter((p) => Number.isFinite(p[0]))
    .sort((a, b) => a[0] - b[0]);
}
