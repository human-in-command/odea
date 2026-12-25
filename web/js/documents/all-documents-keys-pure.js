// @ts-check

/**
 * @template T
 * @param {T[]} ids
 * @param {T} current
 * @param {T[]} departed
 * @returns {T | null}
 */
export function nextAfter(ids, current, departed) {
  /** @type {(id: T) => boolean} */
  const remainder = (id) => !departed.includes(id);
  const i = ids.indexOf(current);
  if (i >= 0 && remainder(current)) return current;
  if (i < 0) return ids.find(remainder) ?? null;
  return ids.slice(i + 1).find(remainder) ?? ids.slice(0, i).reverse().find(remainder) ?? null;
}

/**
 * @template T
 * @param {T[]} ids
 * @param {T} de
 * @param {T} a
 * @returns {T[]}
 */
export function range(ids, de, a) {
  const i = ids.indexOf(de);
  const j = ids.indexOf(a);
  if (i < 0 || j < 0) return j < 0 ? [] : [a];
  const [lo, hi] = i <= j ? [i, j] : [j, i];
  return ids.slice(lo, hi + 1);
}

/**
 * @template T
 * @param {T[]} ids
 * @param {T} current
 * @param {number} delta
 * @returns {T | null}
 */
export function moveItem(ids, current, delta) {
  if (!ids.length) return null;
  const i = ids.indexOf(current);
  if (i < 0) return delta < 0 ? ids[ids.length - 1] : ids[0];
  return ids[Math.max(0, Math.min(ids.length - 1, i + delta))];
}

/**
 * @param {{ key: string, ctrlKey?: boolean, metaKey?: boolean, altKey?: boolean, target?: unknown }} ev
 */
export function shortcut(ev) {
  if (!ev || ev.ctrlKey || ev.metaKey || ev.altKey) return null;
  // Cast ev.target to inspect form-field flags without a DOM dependency.
  const target = /** @type {{ tagName?: string, type?: string, isContentEditable?: boolean } | null | undefined} */ (ev.target);
  const t = target && target.tagName;
  if (t === 'INPUT' && target && target.type !== 'checkbox') return null;
  if (t === 'TEXTAREA' || t === 'SELECT' || (target && target.isContentEditable)) return null;
  return SHORTCUT_KEYS[ev.key] || null;
}

/**
 * @type {Record<string, string>}
 */
const SHORTCUT_KEYS = { j: 'bas', k: 'haut', x: 'cocher', e: 'ranger', Enter: 'ouvrir', Escape: 'vider' };

/**
 * @param {number} dx
 * @param {number} dy
 */
export function swiped(dx, dy) {
  return dx <= -SWIPE_PX && Math.abs(dy) < Math.abs(dx) / 2;
}

export const SWIPE_PX = 80;
