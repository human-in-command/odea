// @ts-check

export const EFFORT_SHAPE = /^[A-Za-z0-9_][A-Za-z0-9_-]{0,39}$/;

export const EFFORT_MAX = 40;

/**
 * @param {object | null | undefined} offer
 * @returns {{genre: 'liste', options: string[], defaut: string} | {genre: 'libre', defaut: string} | null}
 */
export function effortField(offer) {
  const o = /** @type {{default_effort?: unknown, efforts?: unknown}} */ (offer || {});
  const raw = typeof o.default_effort === 'string' ? o.default_effort.trim() : '';
  /** @param {unknown} v @returns {v is string} */
  const allowed = (v) => typeof v === 'string' && EFFORT_SHAPE.test(v);
  const fallback = allowed(raw) ? raw : '';
  if (Array.isArray(o.efforts)) {
    /** @type {string[]} */
    const options = o.efforts.filter(allowed);
    if (!options.length) return null;
    return { genre: 'liste', options, defaut: options.includes(fallback) ? fallback : '' };
  }
  if (o.efforts === null) return { genre: 'libre', defaut: fallback };
  return null;
}

// Server refuses malformed values (422) and the chip shows it; front end does not guess.
/** @param {unknown} value @returns {{reasoning?: string}} */
export function bodyEffort(value) {
  const v = typeof value === 'string' ? value.trim().slice(0, EFFORT_MAX) : '';
  return v ? { reasoning: v } : {};
}
