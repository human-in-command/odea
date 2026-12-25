// @ts-check

import { currentAppLanguage, tn, tp } from '../i18n/i18n-pure.js';
import { formatDateTime, formatInteger, formatSize } from '../core/formats-pure.js';

/**
 * @typedef {object} ServedWelcome
 * @property {number} session_id
 * @property {string} tool
 * @property {string} source
 * @property {string} body
 * @property {number} characters
 * @property {number} bytes
 * @property {number} max_characters
 * @property {number} max_bytes
 * @property {boolean} short
 * @property {string} served_at
 */

/**
 * @typedef {'none'|'denied'|'signed_out'|'error'} WelcomeOutcome
 */

// Render served welcome sheet verbatim as plain text, never Markdown or HTML.
/**
 * @param {ServedWelcome} w
 * @returns {string}
 */
export function welcomeText(w) {
  return w.body;
}

/**
 * @param {ServedWelcome} w
 * @returns {{format: 'text', text: string}}
 */
export function welcomeView(w) {
  return { format: 'text', text: welcomeText(w) };
}

/**
 * @param {ServedWelcome} w
 * @param {string|null} [languageCode]
 * @returns {{when: string, size: string, characters: string, form: string}}
 */
export function welcomeFacts(w, languageCode = currentAppLanguage()) {
  const served = new Date(w.served_at);
  return {
    when: Number.isNaN(served.getTime())
      ? '' : tp('sw.served_at', { date: formatDateTime(served, languageCode) }),
    size: formatSize(w.bytes, languageCode),
    characters: tn('sw.characters', w.characters, { n: formatInteger(w.characters, languageCode) }),
    form: tp(w.short ? 'sw.form_short' : 'sw.form_full'),
  };
}

// Keep 404 welcome_not_served as a neutral notice rather than an error.
/**
 * @param {{status?: number, body?: {error?: string}|null}|null|undefined} e
 * @returns {WelcomeOutcome}
 */
export function welcomeOutcome(e) {
  if (!e) return 'error';
  if (e.status === 401) return 'signed_out';
  if (e.status === 404 && e.body && e.body.error === 'welcome_not_served') return 'none';
  if (e.status === 403) return 'denied';
  return 'error';
}

/**
 * @param {WelcomeOutcome} outcome
 * @returns {string|null}
 */
export function welcomeNoticeText(outcome) {
  if (outcome === 'none') return tp('sw.none');
  if (outcome === 'denied') return tp('sw.denied');
  return null;
}
