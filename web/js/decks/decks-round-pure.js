// @ts-check
/*
 * Odea v2 — the user's interface, decks-round-pure.js: the remarks of the round in progress
 * on a deck (the remarks not yet carried into a feedback). Pure rules, no DOM: the server
 * decides which remarks are in the round (pending_remark_ids in the deck detail); the screen
 * only follows the server's answer after each confirmed gesture.
 *
 * Native ES module, no build tool; tested by node --test in tests/front/decks/.
 */

/** The deck detail, as far as the round is concerned. */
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
 * The deck once the server has accepted a remark: the remark is the newest one, so it is in
 * the round. A remark already listed is not counted twice.
 * @template {RoundDoc} T
 * @param {T} doc @param {number} remarkId @returns {T}
 */
export function roundAfterRemark(doc, remarkId) {
  const ids = Array.isArray(doc?.pending_remark_ids) ? doc.pending_remark_ids : [];
  if (ids.includes(remarkId)) return doc;
  const next = [...ids, remarkId];
  return { ...doc, pending_remark_ids: next, pending_remarks: next.length };
}

/**
 * The deck once the server has accepted a feedback gesture: a gesture by a human of the deck
 * closes the round, so no remark is pending anymore.
 * @param {RoundDoc} doc @returns {RoundDoc}
 */
export function roundAfterGesture(doc) {
  return { ...doc, pending_remark_ids: [], pending_remarks: 0 };
}
