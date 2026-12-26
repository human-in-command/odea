// @ts-check

import { levelSides } from './network-level-shape-pure.js';
import { sessionSign, signFactsOf } from './network-signs-pure.js';
import { GROUND_Y, UNIT } from './network-forest-camera-pure.js';

export const WIDTH_MIN = 4.5;
export const WIDTH_SPAN = 41;
export const WIDTH_REF_K = 300;
export const WIDTH_EXPONENT = 0.62;
export const THREAD_WIDTH = 5;
export const LAYER_STEP_MS = 10 * 60000;
export const ACTIVITY_REACH_MS = 7 * 24 * 3600000;
export const SAMPLE_MS = 5 * 60000;
export const REST_SHORT_MS = 60 * 60000;
export const GLOW_AHEAD_MS = 30 * 60000;
export const GLOW_WIDTH = 20;
export const STRIDE = 19;
export const FORCE = Object.freeze({ work: 0, short: 1, long: 2, hibernated: 3, plain: 4 });
export const STATE = Object.freeze({ working: 0, warm: 1, cold: 2, hibernated: 3, ended: 4, unborn: 5 });

const SIGN_STATE = /** @type {Record<string, number>} */ ({ working: 0, note: 0, warm: 1, cold: 2, hibernated: 3 });
const GREY = [0.5, 0.5, 0.5];

/**
 * @typedef {[number, number]} Stamped
 * @typedef {object} Life
 * @property {string} code
 * @property {number} startMs
 * @property {number} endMs Infinity while the life goes on
 * @property {number | null} hibernatedMs
 * @property {number | null} wokenMs
 * @property {string | null} successorCode
 * @property {string | null} succession
 * @property {Stamped[]} context
 * @property {Stamped[]} activity
 * @property {any} sess the overview session, for its present sign
 * @property {number | null} lifetimeMin the cache lifetime its tool declares
 * @property {boolean} working measured at work now
 * @property {Life[]} [chain]
 * @property {EffortStep[]} [efforts] the changes of effort, in time order; absent without history
 * @typedef {{ atMs: number, effort: string, level: string | null }} EffortStep the effort, and the level the history gives, from an instant
 * @typedef {object} Piece
 * @property {number} fromMs
 * @property {number} toMs
 * @property {number} w0 the radius at the bottom
 * @property {number} w1 the radius at the top
 * @property {'live' | 'thread' | 'step'} kind
 * @property {number} force the passed force: FORCE values
 * @property {string | null} level the level of the stretch: null when the data gives none
 * @property {string} code
 */

class Sink {
  /**
   * @param {Float32ArrayConstructor | Uint32ArrayConstructor} Type
   * @param {number} size
   */
  constructor(Type, size) {
    this.data = new Type(size);
    this.n = 0;
  }

  /** @param {number} extra the values to come */
  reserve(extra) {
    if (this.n + extra <= this.data.length) return;
    const next = new /** @type {any} */ (this.data.constructor)(Math.max(this.data.length * 2, this.n + extra));
    next.set(this.data.subarray(0, this.n));
    this.data = next;
  }

  /** @param {number} value */
  put(value) {
    this.data[this.n++] = value;
  }

  /** @returns {any} the values written, in a buffer of their own size */
  done() {
    return this.data.slice(0, this.n);
  }
}

/**
 * @param {Stamped[]} series
 * @param {number} at
 * @returns {number} the index of the last entry at or before the instant, -1 when none
 */
function indexAtOrBefore(series, at) {
  let lo = 0, hi = series.length - 1, found = -1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    if (series[mid][0] <= at) { found = mid; lo = mid + 1; } else hi = mid - 1;
  }
  return found;
}

/**
 * @param {Stamped[]} series
 * @param {number} at
 * @returns {number | null} the last value at or before the instant
 */
function lastAtOrBefore(series, at) {
  const i = indexAtOrBefore(series, at);
  return i < 0 ? null : series[i][1];
}

/**
 * @param {number | null | undefined} tokens
 * @returns {number} the radius of a column, in points: the least when the context is unknown
 */
export function widthOf(tokens) {
  if (tokens == null || !(tokens >= 0)) return WIDTH_MIN;
  return WIDTH_MIN + WIDTH_SPAN * Math.min(1, tokens / 1000 / WIDTH_REF_K) ** WIDTH_EXPONENT;
}

/**
 * @param {number} t
 * @param {number} nowMs
 * @returns {number} the height of an instant: the same origin as the hour line, 8 hours ago on the ground
 */
export function heightOf(t, nowMs) {
  return ((t - nowMs) / 60000) * UNIT + GROUND_Y;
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
 * @param {Life} life
 * @param {number} at
 * @returns {boolean} whether the session is hibernated at the instant
 */
function hibernatedAt(life, at) {
  return life.hibernatedMs !== null && at >= life.hibernatedMs && (life.wokenMs === null || at < life.wokenMs);
}

/**
 * @param {Life} life
 * @param {number} at
 * @param {number} nowMs
 * @returns {'work' | 'rest' | null} the layer of the slice of the past, null beyond the reach
 */
export function layerAt(life, at, nowMs) {
  if (nowMs - at > ACTIVITY_REACH_MS) return null;
  const slot = Math.floor(at / LAYER_STEP_MS) * LAYER_STEP_MS;
  const output = lastAtOrBefore(life.activity, slot);
  return output !== null && output > 0 ? 'work' : 'rest';
}

/**
 * @param {Stamped[]} series
 * @param {number} at
 * @returns {number | null} the start of the last slice of work at or before the instant
 */
function lastWorkAt(series, at) {
  for (let i = indexAtOrBefore(series, at); i >= 0; i--) if (series[i][1] > 0) return series[i][0];
  return null;
}

/**
 * @param {Life} life
 * @param {number} at
 * @param {number} nowMs
 * @returns {number} the passed force of the session at the instant
 */
function forceAt(life, at, nowMs) {
  if (hibernatedAt(life, at)) return FORCE.hibernated;
  const layer = layerAt(life, at, nowMs);
  if (layer === null) return FORCE.plain;
  if (layer === 'work') return FORCE.work;
  const last = lastWorkAt(life.activity, at);
  return last !== null && at - last < REST_SHORT_MS ? FORCE.short : FORCE.long;
}

/**
 * @param {Life} life
 * @param {number} at
 * @param {number} nowMs
 * @returns {number} the state of the session at the instant, a STATE value
 */
export function stateOfLife(life, at, nowMs) {
  if (at >= nowMs) return SIGN_STATE[presentSignOf(life, nowMs)] ?? STATE.cold;
  if (hibernatedAt(life, at)) return STATE.hibernated;
  const last = lastWorkAt(life.activity, at);
  const sign = sessionSign({
    hibernated: false,
    working: layerAt(life, at, nowMs) === 'work',
    handoffAwaitingNote: false,
    lastCallAt: last === null ? null : new Date(last).toISOString(),
  }, life.lifetimeMin, at);
  return SIGN_STATE[sign] ?? STATE.cold;
}

/**
 * @param {Life} life
 * @param {number} nowMs
 * @returns {'hibernated' | 'working' | 'note' | 'warm' | 'cold'} the sign of the session now
 */
export function presentSignOf(life, nowMs) {
  return sessionSign(signFactsOf(life.sess, life.working), life.lifetimeMin, nowMs);
}

/**
 * @param {Life[]} chain
 * @param {number} at
 * @returns {number} the radius of the column at the instant
 */
export function widthAt(chain, at) {
  const life = lifeAt(chain, at);
  return life ? widthOf(lastAtOrBefore(life.context, at)) : WIDTH_MIN;
}

/**
 * @param {Life[]} chain
 * @param {number} at
 * @param {number} nowMs
 * @returns {{ state: number, top: number }} the state of the column at the instant and the radius of its top
 */
export function columnAt(chain, at, nowMs) {
  const life = lifeAt(chain, at);
  if (life) return { state: stateOfLife(life, at, nowMs), top: widthAt(chain, at) };
  if (chain[0].startMs > at) return { state: STATE.unborn, top: WIDTH_MIN };
  if (chain[chain.length - 1].endMs <= at) return { state: STATE.ended, top: WIDTH_MIN };
  return { state: STATE.cold, top: WIDTH_MIN };
}

/**
 * @param {Life} life
 * @returns {string | null} the level of the session, held over its whole life: the history keeps none of its own
 */
export function levelOfLife(life) {
  return life.sess?.level ?? null;
}

/** @param {Life} life @param {number} at @returns {string | null} the level the history gives for the effort in force, else the session's */
export function levelAt(life, at) {
  const step = (life.efforts || []).filter((s) => s.atMs <= at).pop();
  return step?.level ?? levelOfLife(life);
}

/**
 * @param {Life[]} chain
 * @param {number} at
 * @param {number} nowMs
 * @returns {Omit<Piece, 'fromMs' | 'toMs' | 'w0' | 'w1'> | null} what the chain draws at the instant
 */
export function cellAt(chain, at, nowMs) {
  const life = lifeAt(chain, at);
  if (life) {
    const hibernated = hibernatedAt(life, at);
    return { kind: hibernated ? 'thread' : 'live', force: forceAt(life, at, nowMs), level: levelAt(life, at), code: life.code };
  }
  const before = endedBefore(chain, at);
  if (!before || before === chain[chain.length - 1]) return null;
  return {
    kind: before.succession === 'hibernation' ? 'thread' : 'step', force: FORCE.plain, level: levelAt(before, at), code: before.code,
  };
}

/**
 * @param {Life[]} chain
 * @param {number} at
 * @returns {Life | null} the last life that ended at or before the instant
 */
function endedBefore(chain, at) {
  let before = null;
  for (const l of chain) if (l.endMs <= at) before = l;
  return before;
}

/**
 * @param {Life[]} chain
 * @param {number} at
 * @returns {number} the first start, end or change of effort of a life after the instant, Infinity when none
 */
function nextChange(chain, at) {
  let next = Infinity;
  for (const l of chain) {
    if (l.startMs > at) next = Math.min(next, l.startMs);
    if (l.endMs > at) next = Math.min(next, l.endMs);
    for (const s of l.efforts || []) if (s.atMs > at) next = Math.min(next, s.atMs);
  }
  return next;
}

/**
 * @param {Life} life
 * @param {number} at
 * @returns {number} the radius the life draws at the instant, read there, even at its end
 */
function widthOfLife(life, at) {
  return widthOf(lastAtOrBefore(life.context, at));
}

/**
 * @param {Life[]} chain
 * @param {number} fromMs
 * @param {number} toMs
 * @param {number} nowMs
 * @returns {Piece[]} the pieces of the column over the span, cut at every five minutes and at each start or end of a life
 */
export function piecesOf(chain, fromMs, toMs, nowMs) {
  /** @type {Piece[]} */
  const pieces = [];
  let t = fromMs;
  while (t < toMs) {
    const stop = Math.min(toMs, t + SAMPLE_MS, nextChange(chain, t));
    const cell = cellAt(chain, t, nowMs);
    if (cell) {
      const life = lifeAt(chain, t) || endedBefore(chain, t);
      const last = pieces[pieces.length - 1];
      if (life && last && last.toMs === t && last.kind === cell.kind && last.force === cell.force && last.code === cell.code
        && last.level === cell.level) {
        last.toMs = stop;
        last.w1 = widthOfLife(life, stop);
      } else if (life) {
        pieces.push({ ...cell, fromMs: t, toMs: stop, w0: widthOfLife(life, t), w1: widthOfLife(life, stop) });
      }
    }
    t = stop;
  }
  return pieces;
}

/**
 * @param {{ chain: Life[] }[]} columns
 * @param {number} atMs
 * @param {number} nowMs
 * @param {(code: string) => [number, number, number] | null} rgbOf the colour of a stretch, by its session code
 * @param {(root: string) => number} litOf the link of a lineage to the choice: 1 when linked or when nothing is chosen
 * @param {Float32Array} [target]
 * @returns {Float32Array} two rows of four values per column: the state, the radius of the top and the link at the instant, then the colour and the force of the stretch at the instant
 */
export function columnStates(columns, atMs, nowMs, rgbOf, litOf = () => 1, target) {
  const n = Math.max(1, columns.length);
  const out = target && target.length === n * 8 ? target : new Float32Array(n * 8);
  for (let i = 0; i < columns.length; i++) {
    const column = columns[i];
    const { state, top } = columnAt(column.chain, atMs, nowMs);
    const cell = cellAt(column.chain, atMs, nowMs);
    out[i * 4] = state;
    out[i * 4 + 1] = top;
    out[i * 4 + 2] = levelSides(cell ? cell.level : null);
    out[i * 4 + 3] = litOf(column.chain[0].code);
    const rgb = (cell && rgbOf(cell.code)) || GREY;
    out[(n + i) * 4] = rgb[0];
    out[(n + i) * 4 + 1] = rgb[1];
    out[(n + i) * 4 + 2] = rgb[2];
    out[(n + i) * 4 + 3] = cell ? cell.force : FORCE.plain;
  }
  return out;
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

/**
 * @param {string} hex
 * @returns {[number, number, number] | null} the colour as displayed, each channel from 0 to 1
 */
export function rgbOfHex(hex) {
  const v = /^#([0-9a-f]{6})$/i.exec(hex || '');
  if (!v) return null;
  const n = parseInt(v[1], 16);
  return [((n >> 16) & 255) / 255, ((n >> 8) & 255) / 255, (n & 255) / 255];
}

const FACET_WIDE = /** @type {Record<number, number>} */ ({ 3: 1.3, 4: 1.12, 6: 1.03, 8: 1 });
const ROUND_POINTS = 72;

/** @typedef {{ sides: number, points: number[][], normals: number[][], hollow: number[] }} Outline */

/** @type {Map<number, Outline>} */
const outlines = new Map();

/**
 * @param {string | null} level
 * @returns {Outline} the cross-section of the level: flat-sided polygon for lobed levels, round otherwise
 */
export function outlineShape(level) {
  const sides = levelSides(level);
  let shape = outlines.get(sides);
  if (!shape) {
    const n = sides > 0 ? sides : ROUND_POINTS;
    const wide = sides > 0 ? (FACET_WIDE[sides] ?? 1) : 1;
    const points = Array.from({ length: n }, (_, k) => {
      const a = (2 * Math.PI * k) / n;
      return [Math.cos(a) * wide, Math.sin(a) * wide];
    });
    const normals = sides > 0
      ? points.map((_, k) => { const m = (2 * Math.PI * (k + 0.5)) / n; return [Math.cos(m), Math.sin(m)]; })
      : points.map(([x, z]) => [x, z]);
    shape = { sides, points, normals, hollow: points.map(() => 1) };
    outlines.set(sides, shape);
  }
  return shape;
}

/**
 * @typedef {{ chain: Life[], place: { x: number, z: number } }} ColumnInput
 * @typedef {{ nowMs: number, from: number, rgbOf: (code: string) => [number, number, number] | null }} MeshInput
 * @typedef {{ vertices: Float32Array, indices: Uint32Array, glow: Float32Array, glowIndices: Uint32Array }} ColumnsMesh
 */

/**
 * @param {ColumnInput[]} columns the columns, in the order their states are read
 * @param {MeshInput} input
 * @returns {ColumnsMesh} the corners of the columns, their closed tops and joints, and the glow of the columns of work
 */
export function buildColumnsMesh(columns, input) {
  const verts = new Sink(Float32Array, 1 << 16), index = new Sink(Uint32Array, 1 << 15);
  const glow = new Sink(Float32Array, 1 << 12), glowIndex = new Sink(Uint32Array, 1 << 10);
  columns.forEach((column, c) => {
    const { chain, place } = column;
    /** @type {{ piece: Piece, rgb: [number, number, number] }[]} */
    const pieces = [];
    for (const piece of piecesOf(chain, Math.max(chain[0].startMs, input.from), chainEnd(chain, input.nowMs), input.nowMs)) {
      const rgb = input.rgbOf(piece.code);
      if (rgb) pieces.push({ piece, rgb });
    }
    if (pieces.length === 0) return;
    let lastRgb = pieces[0].rgb, maxW = 0;
    pieces.forEach(({ piece, rgb }, i) => {
      const thin = piece.kind === 'thread' ? 1 : 0;
      const after = pieces[i + 1]?.piece, before = i > 0 ? pieces[i - 1].piece : null;
      const capped = endsLife(chain, piece) || (after !== undefined && after.fromMs === piece.toMs && after.level !== piece.level);
      const joint = before !== null && (before.kind !== piece.kind || before.level !== piece.level) && !endsLife(chain, before);
      pushPrism(verts, index, piece, place, rgb, c, input.nowMs);
      if (capped) pushDisc(verts, index, place, heightOf(piece.toMs, input.nowMs), piece.w1, rgb, c, piece, thin, outlineShape(piece.level));
      if (joint) pushDisc(verts, index, place, heightOf(piece.fromMs, input.nowMs), piece.w0, rgb, c, piece, thin, outlineShape(piece.level));
      maxW = Math.max(maxW, piece.w0, piece.w1);
      lastRgb = rgb;
    });
    const last = pieces[pieces.length - 1].piece;
    const shapes = new Map(pieces.map(({ piece }) => [levelSides(piece.level), outlineShape(piece.level)]));
    for (const shape of shapes.values()) pushDisc(verts, index, place, 0, 0, lastRgb, c, last, 0, shape, true);
    const top = Math.min(Math.max(...chain.map((l) => l.endMs)), input.nowMs + GLOW_AHEAD_MS);
    pushGlow(glow, glowIndex, place, heightOf(Math.max(chain[0].startMs, input.from), input.nowMs),
      heightOf(top, input.nowMs), maxW + GLOW_WIDTH, lastRgb, c);
  });
  return { vertices: verts.done(), indices: index.done(), glow: glow.done(), glowIndices: glowIndex.done() };
}

/**
 * @param {Life[]} chain
 * @param {Piece} piece
 * @returns {boolean} whether the stretch stops where one of the lives ends: its top is closed
 */
function endsLife(chain, piece) {
  return chain.some((l) => l.endMs === piece.toMs);
}

/**
 * @param {Life[]} chain
 * @param {number} nowMs
 * @returns {number} the end of the chain, or one sample past the build instant when it is still alive
 */
function chainEnd(chain, nowMs) {
  return Math.min(Math.max(...chain.map((l) => l.endMs)), nowMs + SAMPLE_MS);
}

/**
 * @param {Sink} out @param {number} x @param {number} y @param {number} z @param {number} dx @param {number} dz
 * @param {number} nx @param {number} nz @param {number} u @param {number} hollow @param {number} r
 * @param {number[]} rgb @param {number} c @param {number} force @param {number} handoff @param {number} thin
 * @param {number} low @param {number} lowR
 */
function pushVertex(out, x, y, z, dx, dz, nx, nz, u, hollow, r, rgb, c, force, handoff, thin, low, lowR) {
  out.reserve(STRIDE);
  out.put(x); out.put(y); out.put(z); out.put(dx); out.put(dz); out.put(nx); out.put(nz); out.put(u); out.put(hollow);
  out.put(r); out.put(rgb[0]); out.put(rgb[1]); out.put(rgb[2]); out.put(c); out.put(force); out.put(handoff); out.put(thin);
  out.put(low); out.put(lowR);
}

/** @param {Sink} index @param {number} a @param {number} b @param {number} d */
function triangle(index, a, b, d) {
  index.reserve(3);
  index.put(a); index.put(b); index.put(d);
}

/**
 * @param {Sink} verts @param {Sink} index @param {Piece} piece @param {{ x: number, z: number }} place
 * @param {number[]} rgb @param {number} c @param {number} nowMs
 */
function pushPrism(verts, index, piece, place, rgb, c, nowMs) {
  const { sides, points, normals, hollow } = outlineShape(piece.level);
  const n = points.length, base = verts.n / STRIDE;
  const y0 = heightOf(piece.fromMs, nowMs), y1 = heightOf(piece.toMs, nowMs);
  const thin = piece.kind === 'thread' ? 1 : 0, handoff = piece.kind === 'step' ? 1 : 0;
  if (sides > 0) {
    for (let i = 0; i < n; i++) {
      const [dx0, dz0] = points[i], [dx1, dz1] = points[(i + 1) % n], [nx, nz] = normals[i], f = base + 4 * i;
      pushVertex(verts, place.x, y0, place.z, dx0, dz0, nx, nz, 0, hollow[i], piece.w0, rgb, c, piece.force, handoff, thin, y0, piece.w0);
      pushVertex(verts, place.x, y1, place.z, dx0, dz0, nx, nz, 0, hollow[i], piece.w1, rgb, c, piece.force, handoff, thin, y0, piece.w0);
      pushVertex(verts, place.x, y0, place.z, dx1, dz1, nx, nz, 1, hollow[i], piece.w0, rgb, c, piece.force, handoff, thin, y0, piece.w0);
      pushVertex(verts, place.x, y1, place.z, dx1, dz1, nx, nz, 1, hollow[i], piece.w1, rgb, c, piece.force, handoff, thin, y0, piece.w0);
      triangle(index, f, f + 2, f + 3);
      triangle(index, f, f + 3, f + 1);
    }
    return;
  }
  for (let i = 0; i < n; i++) {
    const [dx, dz] = points[i], [nx, nz] = normals[i], a = base + 2 * i, b = base + 2 * ((i + 1) % n);
    pushVertex(verts, place.x, y0, place.z, dx, dz, nx, nz, 2, hollow[i], piece.w0, rgb, c, piece.force, handoff, thin, y0, piece.w0);
    pushVertex(verts, place.x, y1, place.z, dx, dz, nx, nz, 2, hollow[i], piece.w1, rgb, c, piece.force, handoff, thin, y0, piece.w0);
    triangle(index, a, b, b + 1);
    triangle(index, a, b + 1, a + 1);
  }
}

/**
 * @param {Sink} verts
 * @param {Sink} index
 * @param {{ x: number, z: number }} place
 * @param {number} y
 * @param {number} radius
 * @param {number[]} rgb
 * @param {number} c
 * @param {Piece} piece
 * @param {number} thin
 * @param {Outline} shape the cross-section, the same as the stretch it closes
 * @param {boolean} [cut] the closed top of the column: its radius and height are read at the instant, and it shows while the level there is its own
 */
function pushDisc(verts, index, place, y, radius, rgb, c, piece, thin, shape, cut = false) {
  const n = shape.points.length, base = verts.n / STRIDE;
  const u = cut ? -1 - shape.sides : -0.25;
  pushVertex(verts, place.x, y, place.z, 0, 0, 0, 0, u, 1, radius, rgb, c, piece.force, 0, thin, y, radius);
  for (const [dx, dz] of shape.points) {
    pushVertex(verts, place.x, y, place.z, dx, dz, 0, 0, u, 1, radius, rgb, c, piece.force, 0, thin, y, radius);
  }
  for (let k = 0; k < n; k++) triangle(index, base, base + 1 + k, base + 1 + ((k + 1) % n));
}

/**
 * @param {Sink} glow
 * @param {Sink} glowIndex
 * @param {{ x: number, z: number }} place
 * @param {number} y0
 * @param {number} y1
 * @param {number} radius
 * @param {number[]} rgb
 * @param {number} c
 */
function pushGlow(glow, glowIndex, place, y0, y1, radius, rgb, c) {
  const base = glow.n / STRIDE;
  const corners = [[-1, 0], [1, 0], [1, 1], [-1, 1]];
  for (const [side, t] of corners) pushVertex(glow, place.x, y0, place.z, side, 0, t, 0, y1, 0, radius, rgb, c, 0, 0, 0, y0, radius);
  triangle(glowIndex, base, base + 1, base + 2);
  triangle(glowIndex, base, base + 2, base + 3);
}
