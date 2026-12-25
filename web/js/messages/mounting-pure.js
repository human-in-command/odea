// @ts-check

/**
 * @typedef {object} SliceOptions
 * @property {number} budgetMs
 * @property {number} min
 * @property {number} max
 *
 * @typedef {object} MountSlice
 * @property {unknown[]} elements
 * @property {number} debut
 */

// Render bottom-up in 12 ms slices so opening a 50-message thread does not freeze the main thread.
/** @type {SliceOptions} */
export const SLICE = { budgetMs: 12, min: 2, max: 12 };
// All at once: a thread opened on a targeted message or reread mid-reading needs its whole height.
/** @type {SliceOptions} */
export const EVERYTHING = { budgetMs: Infinity, min: Infinity, max: Infinity };

/**
 * @param {number} end
 * @param {(i: number) => unknown} render
 * @param {() => number} now
 * @param {SliceOptions} [options]
 * @returns {MountSlice}
 */
export function slice(end, render, now, { budgetMs: timeBudgetMs, min, max } = SLICE) {
  const t0 = now();
  /** @type {unknown[]} */
  const elementList = [];
  let i = end;
  while (i > 0 && elementList.length < max
      && (elementList.length < min || now() - t0 < timeBudgetMs)) {
    i -= 1;
    elementList.push(render(i));
  }
  elementList.reverse();
  return { elements: elementList, debut: i };
}
