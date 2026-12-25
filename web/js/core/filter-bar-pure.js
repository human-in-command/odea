// @ts-check

// @ts-check

/**
 * @typedef {object} FilterDimension
 * @property {string} key
 * @property {string} label
 * @property {(row: object) => (string | string[] | null)} of
 * @property {(value: string) => string} name
 * @property {boolean} [inline]
 */

/** @typedef {Record<string, string[]>} FilterState */

/** @param {FilterDimension} dim @param {object} row @returns {string[]} */
function valuesOf(dim, row) {
  const v = dim.of(row);
  /** @type {string[]} */
  const all = Array.isArray(v) ? v : v == null ? [] : [v];
  return all.filter((x) => x != null && x !== '');
}

/** @param {FilterState|null} state @param {string} key @param {string} value @returns {FilterState} */
export function toggleValue(state, key, value) {
  const held = (state && state[key]) || [];
  const next = held.includes(value) ? held.filter((v) => v !== value) : [...held, value];
  return withValues(state, key, next);
}

/** @param {FilterState|null} state @param {string} key @param {string[]|null} [values] @returns {FilterState} */
export function withValues(state, key, values) {
  const out = { ...(state || {}) };
  if (values && values.length) out[key] = [...values];
  else delete out[key];
  return out;
}

/** @param {FilterState|null} state @returns {boolean} */
export function hasFilters(state) {
  return Object.values(state || {}).some((values) => values.length > 0);
}

/** @param {object[]|null} rows @param {FilterDimension[]|null} dims @param {FilterState|null} state @param {string|null} [except] @returns {object[]} */
export function applyFilters(rows, dims, state, except = null) {
  const on = (dims || []).filter((d) => d.key !== except && state && (state[d.key] || []).length);
  if (!on.length || !state) return [...(rows || [])];
  return (rows || []).filter((row) => on.every((d) => valuesOf(d, row).some((v) => state[d.key].includes(v))));
}

/** @param {object[]|null} rows @param {FilterDimension[]|null} dims @param {FilterState|null} state @param {string} key @param {(row: object) => number} [weightOf] @returns {{value: string, label: string, count: number, weight: number, on: boolean}[]} */
export function facetOptions(rows, dims, state, key, weightOf = () => 1) {
  const dim = (dims || []).find((d) => d.key === key);
  if (!dim) return [];
  const held = (state && state[key]) || [];
  const byValue = new Map(held.map((v) => [v, { count: 0, weight: 0 }]));
  for (const row of applyFilters(rows, dims, state, key)) {
    for (const value of valuesOf(dim, row)) {
      const entry = byValue.get(value) || { count: 0, weight: 0 };
      entry.count += 1;
      entry.weight += weightOf(row) || 0;
      byValue.set(value, entry);
    }
  }
  return [...byValue.entries()]
    .map(([value, e]) => ({ value, label: dim.name(value), ...e, on: held.includes(value) }))
    .sort((a, b) => b.weight - a.weight || b.count - a.count || String(a.label).localeCompare(String(b.label)));
}

/** @param {{count: number, on: boolean}[]} options @param {number} total @returns {boolean} */
export function canNarrow(options, total) {
  return options.some((o) => o.on || o.count < total);
}

/** @param {FilterDimension} dim @param {FilterState|null} state @returns {{label: string, choice: string|null}} */
export function pillText(dim, state) {
  const held = (state && state[dim.key]) || [];
  if (!held.length) return { label: dim.label, choice: null };
  return { label: dim.label, choice: held.length === 1 ? dim.name(held[0]) : String(held.length) };
}

const flat = (/** @type {unknown} */ s) => String(s || '').normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();

/** @param {string|null|undefined} text @param {string} query @returns {boolean} */
export function holdsWords(text, query) {
  const words = flat(query).split(/\s+/).filter(Boolean);
  if (!words.length) return true;
  const where = flat(text);
  return words.every((w) => where.includes(w));
}

/**
 * @template {{label: string}} T
 * @param {T[]} options
 * @param {string} query
 * @returns {T[]}
 */
export function searchOptions(options, query) {
  return options.filter((o) => holdsWords(o.label, query));
}

/** @param {object[]|null} rows @param {FilterDimension[]|null} dims @param {FilterState|null} state @returns {FilterState} */
export function pruneFilters(rows, dims, state) {
  let out = state || {};
  for (const d of dims || []) {
    const held = out[d.key] || [];
    if (!held.length) continue;
    const present = new Set((rows || []).flatMap((row) => valuesOf(d, row)));
    const kept = held.filter((v) => present.has(v));
    if (kept.length !== held.length) out = withValues(out, d.key, kept);
  }
  return out;
}
