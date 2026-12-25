// @ts-check

import { ELECTRONS } from './network-electrons-pure.js';

export const RESUME_S = 5;
export const MAX_SILENCE_MS = 10000;
const RECEIPT_LAG_MS = 3000; // #2498: stamped before committed

/**
 * @typedef {import('../../../tests/front/types/api.generated.js').UiRecentResponse} UiRecentResponse
 * @typedef {object} ReadingState
 * @property {number|string|null} apres
 * @property {string|null} livreLe
 * @property {number|null} lastMs
 */

/** @returns {ReadingState} */
export function createReading() { return { apres: null, livreLe: null, lastMs: null }; }

/**
 * Cold reads or >10s silence request only since_s instead of replaying the full backlog.
 * @param {ReadingState|null} state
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
 * Ignore empty replies so read cursors stay unchanged.
 * @param {ReadingState|null} state
 * @param {UiRecentResponse|{ last_id: number|string, delivered_at?: string|null }|null|undefined} r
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
 * @param {{ items: Array<{ id: number }>, last_id: number|string }} r
 * @returns {number|string}
 */
export function startBase(r) {
  return r.items.length ? r.items[0].id - 1 : r.last_id;
}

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

export { REREAD_MIN_GAP_MS, REREAD_BUSY_RETRY_MS, rereadDecision } from '../core/change-pure.js';

/**
 * @template {Record<string, unknown>} T
 * @returns {{ items: Array<{ e: T, expire: number }> }}
 */
export function createWaiter() { return { items: [] }; }

/**
 * @template {Record<string, unknown>} T
 * @param {{ items: Array<{ e: T, expire: number }> }} waiting
 * @param {T[]} eventList
 * @param {number} now
 */
export function retain(waiting, eventList, now) {
  for (const e of eventList) waiting.items.push({ e, expire: now + ELECTRONS.attenteTraitMs });
}

/**
 * @template {Record<string, unknown>} T
 * @param {{ items: Array<{ e: T, expire: number }> }} waiting
 * @param {(e: T) => string|null} resolve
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
