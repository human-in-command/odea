
import { touchedField } from '../core/core-pure.js';
import { formatHourMinute } from '../core/formats-pure.js';
import { tp } from '../i18n/i18n-pure.js';

export const POLL_MS = 20000;

export const appEl = /** @type {HTMLElement} */ (typeof document !== 'undefined' ? document.querySelector('#app') : null);

/**
 * @typedef {object} CurrentUser
 * @property {number|null} id
 * @property {string|null} login
 * @property {string|null} display_name
 */

/**
 * @typedef {{fil: number|string|null, doc: number}} DocRef
 */

/** @type {string|null} */
export let current = null;
/** @type {number|null} */
export let threadId = null;
/** @type {DocRef|null} */
export let docRef = null;

/** @param {string|null} v */
export function setCurrent(v) { current = v; }
/** @param {number|null} v */
export function setThreadId(v) { threadId = v; }
/** @param {DocRef|null} v */
export function setDocRef(v) { docRef = v; }

let platformAdmin = true;
/** @type {CurrentUser|null} */
let currentUser = null;

export function isPlatformAdmin() { return platformAdmin; }
/** @param {unknown} v */
export function setPlatformAdmin(v) { platformAdmin = !!v; }

/** @returns {CurrentUser|null} */
export function getCurrentUser() { return currentUser; }
/** @param {{id?: number|null, user_id?: number|null, login?: string|null, display_name?: string|null}|null|undefined} user */
export function setCurrentUser(user) {
  if (!user) { currentUser = null; return; }
  currentUser = {
    id: user.id != null ? user.id : (user.user_id != null ? user.user_id : null),
    login: user.login || null,
    display_name: user.display_name || null,
  };
}

export function lockVisible() {
  const el = /** @type {HTMLElement|null} */ (typeof document !== 'undefined' ? document.querySelector('#lock') : null);
  return !!(el && !el.hidden);
}

/** @type {((message?: string) => void)|null} */
let lockHandler = null;

/** Registers the lock screen callback owned by app.js. @param {(message?: string) => void} fn */
export function registerLockHandler(fn) { lockHandler = fn; }

/** Opens the lock screen with an optional status message. @param {string} [message] */
export function showLock(message) {
  if (lockHandler) lockHandler(message);
}

/** @param {number} n */
export function setBadge(n) {
  if (typeof document === 'undefined') return;
  /** @type {NodeListOf<HTMLElement>} */ (document.querySelectorAll('[data-badge]')).forEach((b) => {
    b.textContent = String(n);
    b.hidden = !n;
  });
}

/** @param {HTMLElement|null|undefined} viewEl @returns {boolean} */
export function busy(viewEl) {
  if (!viewEl) return false;
  if (viewEl.querySelector('.confirm:not([hidden])')) return true;
  // data-poll-free marks list filters restored by the view so focus/input never stalls polling.
  const free = (/** @type {Element} */ i) => i.hasAttribute('data-poll-free');
  if (Array.from(viewEl.querySelectorAll('input')).some((i) => !free(i) && touchedField(i))) return true;
  const a = document.activeElement;
  return !!(a && viewEl.contains(a) && !free(a) && (a.tagName === 'INPUT' || a.tagName === 'TEXTAREA'));
}

export function stamp() {
  return tp('network.updated', { heure: formatHourMinute(new Date()) });
}

/** @type {{windowS: number, expireH: number, byType: Record<string, number>}} */
const pulseClock = { windowS: 45, expireH: 72, byType: {} };

/** @param {{window_s?: number, expire_after_h?: number, sessions_by_type?: Record<string, number>}|null|undefined} page */
export function notePulseClock(page) {
  if (!page) return;
  if (page.window_s) pulseClock.windowS = page.window_s;
  if (page.expire_after_h) pulseClock.expireH = page.expire_after_h;
  if (page.sessions_by_type) pulseClock.byType = page.sessions_by_type;
}
