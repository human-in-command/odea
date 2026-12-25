// @ts-check

// Ground truth: server decides which remarks belong to the round (pending_remark_ids);
// screen only follows its response after each confirmed gesture.
/** @typedef {{ pending_remark_ids?: number[] | null, pending_remarks?: number, [key: string]: any }} RoundDoc */

/** @param {RoundDoc | null | undefined} doc @returns {Set<number>} */
export function pendingRemarkIds(doc) {
  return new Set(Array.isArray(doc?.pending_remark_ids) ? doc.pending_remark_ids : []);
}

/** @param {RoundDoc | null | undefined} doc @returns {number} */
export function pendingRemarkCount(doc) {
  const n = doc?.pending_remarks;
  return typeof n === 'number' && Number.isFinite(n) && n > 0 ? n : 0;
}

/**
 * @param {number | null | undefined} before
 * @param {number | null | undefined} after
 * @returns {boolean}
 */
export function roundChanged(before, after) {
  return before !== null && before !== undefined && after !== null && after !== undefined && before !== after;
}

/**
 * @param {boolean} parkedAgain
 * @param {number | null | undefined} seen
 * @param {number | null | undefined} now
 * @param {boolean} ok
 * @returns {'hold' | 'remount' | 'reveal'}
 */
export function returnAfterRead(parkedAgain, seen, now, ok) {
  if (parkedAgain) return 'hold';
  if (!ok) return 'remount';
  return roundChanged(seen, now) ? 'remount' : 'reveal';
}

/**
 * @param {boolean | undefined} parked
 * @param {boolean | undefined} revealing
 * @returns {boolean}
 */
export function layerKeysLive(parked, revealing) {
  return !parked && !revealing;
}

/**
 * @template {RoundDoc} T
 * @param {T} doc @param {number} remarkId @returns {T}
 */
export function roundAfterRemark(doc, remarkId) {
  const ids = Array.isArray(doc?.pending_remark_ids) ? doc.pending_remark_ids : [];
  if (ids.includes(remarkId)) return doc;
  const next = [...ids, remarkId];
  return { ...doc, pending_remark_ids: next, pending_remarks: next.length };
}

/** @param {RoundDoc} doc @returns {RoundDoc} */
export function roundAfterGesture(doc) {
  return { ...doc, pending_remark_ids: [], pending_remarks: 0 };
}
