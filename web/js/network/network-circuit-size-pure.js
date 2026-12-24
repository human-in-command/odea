// @ts-check

export const BLOCK_TOKENS = 20_000;
export const BLOCK_HEIGHT = 7;
const TIP_PER_WIDTH = 8;
const NARROWEST = 1.1, PER_ROOT_THREAD = 0.5, WIDEST = 3.3;

/** @param {number} threads */
export function circuitWidth(threads) {
  return Math.min(WIDEST, NARROWEST + PER_ROOT_THREAD * Math.sqrt(Math.max(0, threads)));
}

/** @param {number} threads */
export function circuitRadius(threads) {
  return TIP_PER_WIDTH * circuitWidth(threads);
}

/**
 * @param {number|null|undefined} tokens
 * @param {boolean} hibernated
 */
export function circuitHeight(tokens, hibernated) {
  if (hibernated || !tokens) return BLOCK_HEIGHT;
  return Math.max(1, tokens / BLOCK_TOKENS) * BLOCK_HEIGHT;
}

/** @param {number[]} heights */
export function tallestHeight(heights) {
  return heights.reduce((most, h) => Math.max(most, h), BLOCK_HEIGHT);
}

/** @typedef {{x: number, y: number, z: number}} Point */

/**
 * @param {Point} from
 * @param {Point} aim of length 1
 * @param {{x: number, z: number, r: number, h: number}} tower
 * @returns {number|null}
 */
export function rayToTower(from, aim, { x, z, r, h }) {
  const ox = from.x - x, oz = from.z - z;
  const a = aim.x * aim.x + aim.z * aim.z, b = 2 * (ox * aim.x + oz * aim.z), c = ox * ox + oz * oz - r * r;
  const met = [];
  const inside = b * b - 4 * a * c;
  if (a > 0 && inside >= 0) {
    const t = (-b - Math.sqrt(inside)) / (2 * a), y = from.y + aim.y * t;
    if (t > 0 && y >= 0 && y <= h) met.push(t);
  }
  const roof = aim.y ? (h - from.y) / aim.y : -1;
  if (roof > 0 && Math.hypot(ox + aim.x * roof, oz + aim.z * roof) <= r) met.push(roof);
  return met.length ? Math.min(...met) : null;
}
