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
