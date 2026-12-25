// @ts-check

/** @typedef {import('./network-signs-pure.js').SessionSign} SessionSign */

/** @typedef {{sign: SessionSign, at: number, full: number, run: number, way: 1|-1, white: number, flash: number, stripe: number, glass: boolean, turn: {to: boolean, t: number}|null, phase: 'down'|'up'|null, from: number, t: number}} Motion a tower: `at` the height shown, `full` the one of its context, `t` the seconds since its sign or movement began */

const NOTE_PASSES = 14, TURN_S = 0.7, DOWN_S = 2.6, UP_S = 1.8, WHITEN_S = 4, STRIPE_S = 0.7, FADE_S = 0.7;
const FLASHES = 5;

const unit = (/** @type {number} */ x) => Math.max(0, Math.min(1, x));
const smooth = (/** @type {number} */ x) => { const u = unit(x); return u * u * (3 - 2 * u); };

/** @param {number} tokensPerMinute @returns {number} passes of the band a minute */
export function bandPasses(tokensPerMinute) {
  return Math.max(3, Math.min(48, 14 * Math.sqrt(Math.max(0, tokensPerMinute) / 1000)));
}

const isGlass = (/** @type {SessionSign} */ sign) => sign === 'cold' || sign === 'hibernated';

/** @param {SessionSign} sign @param {number} full @param {number} block @returns {Motion} without movement */
export function settled(sign, full, block) {
  return { sign, full, at: sign === 'hibernated' ? block : full, run: 0, way: sign === 'note' ? -1 : 1,
    white: sign === 'note' ? 1 : 0, flash: 0, stripe: sign === 'hibernated' ? 1 : 0, glass: isGlass(sign),
    turn: null, phase: null, from: full, t: 0 };
}

/** @param {Motion} m @param {boolean} to glass @param {boolean} flash */
function turnTo(m, to, flash) {
  if ((m.turn ? m.turn.to : m.glass) === to) return;
  if (!flash) Object.assign(m, { glass: to, turn: null, flash: 0 });
  else m.turn = { to, t: m.turn ? 1 - m.turn.t : 0 };
}

/** @param {Motion} m @param {SessionSign} sign @param {number} full @param {{block: number, pause: number, flash?: boolean}} o `flash`: false when too many caches end at once */
export function retarget(m, sign, full, { block, pause, flash = true }) {
  m.full = full;
  if (sign === m.sign) return;
  const was = m.sign, sinking = was === 'hibernated' || m.phase === 'down';
  m.sign = sign;
  m.t = 0;
  m.phase = null;
  if (sign === 'hibernated') {
    if (m.at > block + 0.5) Object.assign(m, { phase: 'down', from: m.at });
    else { m.at = block; turnTo(m, true, true); }
    return;
  }
  if (sinking) Object.assign(m, { phase: 'up', from: m.at, stripe: 0, white: 0 });
  turnTo(m, sign === 'cold', flash);
  if (sign === 'working') Object.assign(m, { run: 0, way: 1 });
  if (sign === 'note') {
    const floors = Math.max(1, Math.ceil(m.at / block - 0.01));
    m.run = was === 'working' ? unit((floors - m.run * (floors + pause)) / (floors + 1)) : 0;
    m.way = -1;
  }
}

/** @param {Motion} m changed in place @param {number} dt seconds @param {{rate: number, block: number}} o `rate`: tokens a minute */
export function step(m, dt, { rate, block }) {
  m.t += dt;
  if (m.sign !== 'note') m.white = Math.max(0, m.white - dt / FADE_S);
  if (m.turn) {
    m.turn.t += dt / TURN_S;
    m.flash = Math.sin(Math.PI * unit(m.turn.t));
    if (m.turn.t >= 0.5) m.glass = m.turn.to;
    if (m.turn.t >= 1) Object.assign(m, { turn: null, flash: 0 });
  }
  if (m.phase === 'down') {
    const p = unit(m.t / DOWN_S);
    m.at = m.from + (block - m.from) * smooth(p);
    if (p >= 1) { m.phase = null; turnTo(m, true, true); }
    return;
  }
  if (m.phase === 'up') {
    m.at = m.from + (m.full - m.from) * smooth(m.t / UP_S);
    if (m.t >= UP_S) Object.assign(m, { phase: null, t: 0 });
    return;
  }
  const to = m.sign === 'hibernated' ? block : m.full;
  m.at = Math.abs(to - m.at) < 0.05 ? to : m.at + (to - m.at) * unit(dt * 3);
  m.stripe = m.sign === 'hibernated' ? Math.min(1, m.stripe + dt / STRIPE_S) : 0;
  if (m.sign === 'note') m.white = Math.max(m.white, unit(m.t / WHITEN_S));
  if (m.turn) return;
  if (m.sign === 'working') m.run = (m.run + dt * bandPasses(rate) / 60) % 1;
  if (m.sign === 'note') m.run = (m.run + dt * NOTE_PASSES / 60) % 1;
}

/** @param {Motion} m @param {{block: number, pause: number, still?: boolean}} o @returns {number} the floor of the band, -9 without */
export function bandFloor(m, { block, pause, still = false }) {
  if ((m.sign !== 'working' && m.sign !== 'note') || m.turn || m.phase) return -9;
  const floors = Math.max(1, Math.ceil(m.at / block - 0.01));
  if (still) return Math.floor(floors * 0.6) + 0.5;
  return m.way > 0 ? m.run * (floors + pause) : floors - m.run * (floors + 1);
}

/** @param {number[]} ends in milliseconds @param {number} now @returns {Set<number>} the seconds too many caches just ended in to flash */
export function crowdedSeconds(ends, now) {
  /** @type {Map<number, number>} */ const count = new Map();
  for (const end of ends.filter((e) => e <= now && now - e < 2000)) count.set(Math.floor(end / 1000), (count.get(Math.floor(end / 1000)) || 0) + 1);
  return new Set([...count].filter(([, n]) => n > FLASHES).map(([second]) => second));
}

/** @param {number} seconds of the opening @param {number} share of the farthest distance to the human */
export function opened(seconds, share) {
  const u = unit((seconds - 1.9 * unit(share)) / 0.75);
  return 1 - (1 - u) ** 3 + Math.sin(u * Math.PI) * 0.05;
}

export const OPENING_S = 2.7;

/**
 * Advance the Circuit opening wave by real elapsed seconds, ending once past `OPENING_S`.
 * @param {number|null} opening @param {number} dt seconds @returns {number|null}
 */
export function advanceOpening(opening, dt) {
  if (opening === null) return null;
  const next = opening + Math.max(0, dt);
  return next > OPENING_S ? null : next;
}
