// @ts-check
/*
 * Odea v2 — network-resumption-pure.js: the resumption of the view: the read cursors and the seconds replayed on entry, the debounce of the graph reread, the electrons held until their line exists, and the reread gate shared with the other views (change-pure.js). It reads the electrons: layer 1.
 *
 * Pure logic: neither DOM nor network.
 */

import { ELECTRONS } from './network-electrons-pure.js';

// -- view resumption -------------------------------------------------------------
//
// The read cursors (`after`, `delivered_after`) are global: while Network is not displayed, or
// the page hidden, they stay frozen, and the first read returned the whole backlog, played
// at once as a burst. On entering and returning, only the last `RESUME_S` seconds are asked
// (`since_s`, server side); older backlog is not animated (the last 10 minutes counters
// account for it).

export const RESUME_S = 5;           // seconds replayed on entry / return
export const MAX_SILENCE_MS = 10000;  // longer without a successful read: resumption
const RECEIPT_LAG_MS = 3000; // #2498: stamped before committed

/**
 * @typedef {import('../../../tests/front/types/api.generated.js').UiRecentResponse} UiRecentResponse
 * @typedef {object} ReadingState
 * @property {number|string|null} apres the cursor of the last message read (`last_id`)
 * @property {string|null} livreLe the delivery cursor (`delivered_at`)
 * @property {number|null} lastMs the time of the last successful read, in ms
 */

/** @returns {ReadingState} */
export function createReading() { return { apres: null, livreLe: null, lastMs: null }; }

/**
 * The parameters of the next read of `/api/v3/ui/recent`. `reprise`: cold read (never read, or
 * silence longer than `MAX_SILENCE_MS`), which returns only the resumption window and resets
 * delivery tracking.
 * @param {ReadingState|null} state (null before the first read: the cold read)
 * @param {number} now
 * @returns {{ params: string[], reprise: boolean }}
 */
export function prepareReading(state, now) {
  const s = /** @type {ReadingState} */ (state);
  if (s.lastMs !== null && now - s.lastMs > MAX_SILENCE_MS) {
    s.apres = null; s.livreLe = null;
  }
  if (s.apres === null) return { params: [`since_s=${RESUME_S}`], reprise: true };
  const params = [`after=${s.apres}`];
  if (s.livreLe) params.push(`delivered_after=${encodeURIComponent(s.livreLe)}`);
  return { params, reprise: false };
}

/**
 * Keeps a successful read. An empty reply (no body) is ignored: the cursors stay where they were.
 * @param {ReadingState|null} state
 * @param {UiRecentResponse|{ last_id: number|string, delivered_at?: string|null }|null|undefined} r the reply of GET /api/v3/ui/recent
 * @param {number} now
 */
export function recordReading(state, r, now) {
  const s = /** @type {ReadingState} */ (state);
  if (!r || typeof r !== 'object') return;
  s.apres = r.last_id;
  const read = r.delivered_at ? Date.parse(r.delivered_at) : NaN;
  if (r.delivered_at) s.livreLe = Number.isNaN(read) ? r.delivered_at : new Date(read - RECEIPT_LAG_MS).toISOString();
  s.lastMs = now;
}

/**
 * The starting point of delivery tracking after a resumption: just before the first replayed
 * message (nothing earlier counts), else the last.
 * @param {{ items: Array<{ id: number }>, last_id: number|string }} r
 * @returns {number|string}
 */
export function startBase(r) {
  return r.items.length ? r.items[0].id - 1 : r.last_id;
}

/**
 * The debounce of the graph reread: a message whose line is missing (`manque`) rereads right
 * away, then not before `relectureMs`.
 */
/** @returns {{ lastMs: number|null }} */
export function createReread() { return { lastMs: null }; }

/**
 * @param {{ lastMs: number|null }} state
 * @param {boolean} isMissing
 * @param {number} now
 * @returns {boolean}
 */
export function mustReread(state, isMissing, now) {
  if (!isMissing) return false;
  if (state.lastMs !== null && now - state.lastMs < ELECTRONS.relectureMs) return false;
  state.lastMs = now;
  return true;
}

// The reread gate (`rereadDecision`, `createRereadGate`) lives in change-pure.js: the Network
// view (agora#72), "For You", the thread list and the activity bar (agora#94) share it.
export { REREAD_MIN_GAP_MS, REREAD_BUSY_RETRY_MS, rereadDecision } from '../core/change-pure.js';

/**
 * Electrons whose line does not exist yet: held until it appears, at most `attenteTraitMs`.
 * @template {Record<string, unknown>} T
 * @returns {{ items: Array<{ e: T, expire: number }> }}
 */
export function createWaiter() { return { items: [] }; }

/**
 * @template {Record<string, unknown>} T
 * @param {{ items: Array<{ e: T, expire: number }> }} waiting
 * @param {T[]} eventList the electrons to hold
 * @param {number} now
 */
export function retain(waiting, eventList, now) {
  for (const e of eventList) waiting.items.push({ e, expire: now + ELECTRONS.attenteTraitMs });
}

/**
 * Those whose line resolves now (`resolve(e)` returns its key, or null), returned with
 * `lien` set; removed from waiting with the expired.
 * @template {Record<string, unknown>} T
 * @param {{ items: Array<{ e: T, expire: number }> }} waiting
 * @param {(e: T) => string|null} resolve the line key of an electron, or null
 * @param {number} now
 * @returns {Array<T & { lien: string }>}
 */
export function takeBack(waiting, resolve, now) {
  /** @type {Array<T & { lien: string }>} */
  const ready = [];
  waiting.items = waiting.items.filter((x) => {
    if (now > x.expire) return false;
    const link = resolve(x.e);
    if (link) { ready.push({ ...x.e, lien: link }); return false; }
    return true;
  });
  return ready;
}
