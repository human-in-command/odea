// @ts-check
/*
 * The motion between two questions (#2359): one value, the position in the list, drives the
 * list, the card, the shape and the color. The figures are the validated ones: do not change
 * them without saying so.
 */

export const ROW_PX = 64;
export const HEAD_PX = 44;
export const SETTLE_MS = 180;
/** The time between two computed frames, halved where the motion is fast. */
const FRAME_MS = 24;

const PERSPECTIVE_RADIUS = 1150;
const BACK_PX = 46;
const PUSH_MARGIN = 14;
const MAX_TURN = 40;
const CARD_SLIDE = 120;
const CARD_TURN = 13;
const CARD_FADE = 0.58;
const PASS_RADIUS = 560;

const NOTCH_GAP_MS = 150;
const TRACKPAD_PX = 130;
const TRACKPAD_FIRST_PX = 30;
const TRACKPAD_GAP_MS = 90;

const clamp = (/** @type {number} */ v, /** @type {number} */ low, /** @type {number} */ high) => Math.max(low, Math.min(high, v));

/** @param {number} n questions jumped */
export const duration = (n) => 300 + 150 * Math.sqrt(n);
/** @param {number} n */
export const tiltDeg = (n) => 1.6 + 1.1 * Math.sqrt(n);
/** @param {number} n how far back the card goes, in pixels (negative) */
export const recoil = (n) => -14 - 13 * Math.sqrt(n);

/**
 * A CSS cubic bezier as a function of time.
 * @param {number} x1
 * @param {number} y1
 * @param {number} x2
 * @param {number} y2
 */
export function bezier(x1, y1, x2, y2) {
  const at = (/** @type {number} */ t, /** @type {number} */ a, /** @type {number} */ b) => 3 * (1 - t) * (1 - t) * t * a
    + 3 * (1 - t) * t * t * b + t * t * t;
  return (/** @type {number} */ x) => {
    if (x <= 0) return 0;
    if (x >= 1) return 1;
    let low = 0;
    let high = 1;
    let t = x;
    for (let i = 0; i < 24; i++) {
      if (at(t, x1, x2) < x) low = t; else high = t;
      t = (low + high) / 2;
    }
    return at(t, y1, y2);
  };
}

export const ease = bezier(0.34, 0.02, 0.12, 1);

/**
 * Where the middle of every row stands in the list, one under the other.
 * @param {{ kind: string }[]} rows
 */
export function centres(rows) {
  let y = 0;
  return rows.map((r) => {
    const h = r.kind === 'head' ? HEAD_PX : ROW_PX;
    y += h;
    return y - h / 2;
  });
}

/**
 * The row, with its fraction, standing at position `s`.
 * @param {number[]} middles
 * @param {number} s
 */
export function indexAt(middles, s) {
  let i = 0;
  while (i < middles.length - 1 && middles[i + 1] <= s) i++;
  if (i === middles.length - 1) return i;
  return clamp(i + (s - middles[i]) / (middles[i + 1] - middles[i]), 0, middles.length - 1);
}

/**
 * A row `d` pixels from the middle line, on the large cylinder behind the chosen question.
 * @param {number} d
 * @param {{ openRow: number, above: number, below: number, kind: string }} view `above` and
 *   `below` are the room between the middle line and the two ends of the list
 */
export function rowPose(d, { openRow, above, below, kind }) {
  const push = (openRow - ROW_PX) / 2 + PUSH_MARGIN;
  const pushed = d + push * Math.tanh(d / 40);
  const angle = pushed / PERSPECTIVE_RADIUS;
  const y = PERSPECTIVE_RADIUS * Math.sin(angle);
  const z = -PERSPECTIVE_RADIUS * (1 - Math.cos(angle)) - BACK_PX * Math.min(1, Math.abs(d) / 50);
  const room = pushed > 0 ? below : above;
  const far = clamp(1 - (Math.abs(pushed) / (room + 24)) ** 2.2, 0, 1);
  const edge = clamp((room + 30 - Math.abs(pushed)) / 60, 0, 1);
  const base = kind === 'head' ? 0.8 * far : (kind === 'past' ? 0.16 : 0.3) + 0.7 * far;
  return { y, z, turn: clamp(-angle * 180 / Math.PI, -MAX_TURN, MAX_TURN), opacity: Math.abs(d) < 1 ? 1 : base * edge };
}

/**
 * The card of the question `u` rows away from the position: 0 is in place.
 * @param {number} u
 */
export function cardPose(u) {
  const v = clamp(u, -1, 1);
  return { y: v * CARD_SLIDE, z: -Math.abs(v) * 90, turn: -v * CARD_TURN,
    opacity: clamp(1 - Math.abs(v) / CARD_FADE, 0, 1) ** 1.15 };
}

/**
 * The title of a question only passed by on a long jump.
 * @param {{ i: number, p: number, from: number, to: number, height: number }} at indices,
 *   and the height of the card
 */
export function passPose({ i, p, from, to, height }) {
  const u = i - p;
  const turn = clamp(u * 0.2, -1.2, 1.2);
  const y = Math.sin(turn) * PASS_RADIUS;
  const between = clamp(Math.min(Math.abs(p - from), Math.abs(p - to)) / 0.75 - 0.45, 0, 1);
  return { y, z: -PASS_RADIUS * (1 - Math.cos(turn)), turn: -turn * 180 / Math.PI,
    opacity: 0.62 * between * clamp(1.25 - Math.abs(u) / 2.6, 0, 1) * clamp((height / 2 - 20 - Math.abs(y)) / 70, 0, 1) };
}

/**
 * The frames of a motion from position `from` to the row `to`: where the position is, how much
 * of the way is done, and the tilt and recoil of the card.
 * @param {number[]} middles
 * @param {number} from position
 * @param {number} to index
 */
export function plan(middles, from, to) {
  const n = Math.max(1, Math.abs(indexAt(middles, from) - to));
  const way = Math.sign(middles[to] - from) || 1;
  const moving = duration(n);
  const total = moving + SETTLE_MS;
  const speed = (/** @type {number} */ t) => ease((t + 4) / moving) - ease((t - 4) / moving);
  let top = 0;
  for (let i = 0; i <= 40; i++) top = Math.max(top, speed(moving * i / 40));
  const times = [0];
  for (let t = 0; t < total;) {
    t = Math.min(total, t + (speed(t + 12) / top > 0.25 ? FRAME_MS : FRAME_MS * 2));
    times.push(t);
  }
  const frames = times.map((t) => {
    const done = ease(t / moving);
    const fast = speed(t) / top;
    const back = speed(t - SETTLE_MS * 0.8) / top;
    const still = t >= total;
    return { offset: t / total, s: from + (middles[to] - from) * done, done,
      tilt: still ? 0 : way * tiltDeg(n) * (fast - 0.22 * back), z: still ? 0 : recoil(n) * fast };
  });
  return { moving, total, frames };
}

/**
 * Where a motion started at `from` stands `t` milliseconds later.
 * @param {number} from
 * @param {number} to
 * @param {number} t
 * @param {number} moving
 */
export function positionAfter(from, to, t, moving) {
  return from + (to - from) * ease(t / moving);
}

/**
 * How long a new start has to wait: quick notches add up, one start every 150 ms at most.
 * @param {number} now
 * @param {number} last start
 */
export const waitBeforeStart = (now, last) => Math.max(0, NOTCH_GAP_MS - (now - last));

/**
 * @typedef {{ time: number, dir: number, gathered: number, peak: number, low: number,
 *   coasting: boolean, stepped: number, count: number }} WheelState
 * @typedef {{ deltaY: number, deltaMode: number, wheelDeltaY?: number, time: number }} WheelInput
 */

/** @returns {WheelState} */
export const wheelStart = () => ({ time: -1e9, dir: 0, gathered: 0, peak: 0, low: 0, coasting: false, stepped: -1e9, count: 0 });

/**
 * One wheel event over the list: how many questions it moves by. A notch of a mouse wheel
 * moves by one; a touchpad asks 30 px for the first, then 130 px or four times the last
 * delta, 90 ms apart, and its momentum is ignored.
 * @param {WheelState} before
 * @param {WheelInput} input
 * @returns {{ state: WheelState, steps: number }}
 */
export function wheelSteps(before, { deltaY, deltaMode, wheelDeltaY = 0, time }) {
  const state = { ...before };
  const size = Math.abs(deltaY);
  const dir = Math.sign(deltaY);
  const notch = Math.abs(wheelDeltaY);
  const gap = time - state.time;
  if (!size) return { state, steps: 0 };
  if (deltaMode === 1 || (notch >= 120 && notch % 120 === 0 && !(gap < 250 && state.dir))) {
    state.dir = 0;
    return { state, steps: dir * Math.max(1, Math.round(notch / 120)) };
  }
  if (dir !== state.dir || (gap >= 250 && !(state.coasting && gap < 500 && size <= state.low + 4))) {
    Object.assign(state, { gathered: TRACKPAD_PX - TRACKPAD_FIRST_PX, count: 0, peak: 0, low: 1e9, coasting: false });
  }
  state.dir = dir;
  state.time = time;
  if (state.coasting && size > state.low * 1.6 + 4) Object.assign(state, { coasting: false, peak: size, gathered: 0, count: 0 });
  state.peak = Math.max(state.peak, size);
  state.low = Math.min(state.low, size);
  if (!state.coasting && state.peak > 12 && size < state.peak * 0.6) Object.assign(state, { coasting: true, low: size });
  if (state.coasting) return { state, steps: 0 };
  state.gathered += size;
  if (state.gathered < (state.count ? Math.max(TRACKPAD_PX, 4 * size) : TRACKPAD_PX) || time - state.stepped < TRACKPAD_GAP_MS) {
    return { state, steps: 0 };
  }
  Object.assign(state, { gathered: 0, stepped: time, count: state.count + 1 });
  return { state, steps: dir };
}
