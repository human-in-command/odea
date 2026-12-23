// @ts-check
/*
 * Odea v2 — all-documents-keys-pure.js: selection and keyboard of the all-threads Documents
 * view: the line that follows a filed one, the range of a Shift+click, the next line for j and
 * k, the shortcut keys and the swipe. Pure: no DOM, no network.
 */

/**
 * After filing by keyboard: the line that follows `courant` and remains, else the one that
 * precedes it; null if nothing is left.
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
 * Shift+click: the ids between `de` and `a` (inclusive) in the displayed order.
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
 * j / k: next or previous line; without a cursor, the first.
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
 * The key of a shortcut, or null: nothing when typing in a field, nor with Ctrl, Alt or
 * Meta.
 * @param {{ key: string, ctrlKey?: boolean, metaKey?: boolean, altKey?: boolean, target?: unknown }} ev
 */
export function shortcut(ev) {
  if (!ev || ev.ctrlKey || ev.metaKey || ev.altKey) return null;
  // The target of a key event is the element typed into: its fields are read here only.
  const target = /** @type {{ tagName?: string, type?: string, isContentEditable?: boolean } | null | undefined} */ (ev.target);
  const t = target && target.tagName;
  if (t === 'INPUT' && target && target.type !== 'checkbox') return null;
  if (t === 'TEXTAREA' || t === 'SELECT' || (target && target.isContentEditable)) return null;
  return SHORTCUT_KEYS[ev.key] || null;
}

/**
 * The action of each shortcut key.
 * @type {Record<string, string>}
 */
const SHORTCUT_KEYS = { j: 'bas', k: 'haut', x: 'cocher', e: 'ranger', Enter: 'ouvrir', Escape: 'vider' };

/**
 * Swiping on a phone: to the left, decided and flat, files.
 * @param {number} dx
 * @param {number} dy
 */
export function swiped(dx, dy) {
  return dx <= -SWIPE_PX && Math.abs(dy) < Math.abs(dx) / 2;
}

/** The distance of a swipe to the left, in pixels. */
export const SWIPE_PX = 80;
