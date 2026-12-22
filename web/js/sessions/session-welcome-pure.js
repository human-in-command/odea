// @ts-check
/*
 * Odea v2 — the user's interface, session-welcome-pure.js: what the read-only panel
 * "What this agent read" shows of the welcome sheet a session received at its start (its
 * date, size, characters and form), and how a sheet that cannot be read is told. The sheet
 * is text: `welcomeText` returns it as delivered, never rendered. Pure (neither DOM nor
 * network), tested by node --test tests/front/sessions/session-welcome.test.mjs.
 */

import { currentAppLanguage, tn, tp } from '../i18n/i18n-pure.js';
import { formatDateTime, formatInteger, formatSize } from '../core/formats-pure.js';

/**
 * The served welcome sheet of GET /api/v3/sessions/{session_id}/served-welcome.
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
 * How a sheet that cannot be read is told: `none` (no sheet recorded for the session: a text,
 * not an error), `denied` (a session of another account), `signed_out` (the screen says
 * nothing: the session expired), `error` (anything else: shown as an error).
 * @typedef {'none'|'denied'|'signed_out'|'error'} WelcomeOutcome
 */

/**
 * The sheet exactly as it was delivered: no trimming, no Markdown, no HTML. The panel sets it
 * as text; this is the only value it shows.
 * @param {ServedWelcome} w
 * @returns {string}
 */
export function welcomeText(w) {
  return w.body;
}

/**
 * How the panel shows the sheet: always as `text` (a preformatted block whose content is set
 * with text, never parsed): a sheet holding HTML or Markdown shows as it was written.
 * @param {ServedWelcome} w
 * @returns {{format: 'text', text: string}}
 */
export function welcomeView(w) {
  return { format: 'text', text: welcomeText(w) };
}

/**
 * The line of facts of the panel: when it was received, its size in bytes, its length in
 * characters and its form (the full sheet or the short one). An unreadable date gives an
 * empty `when`, never an error.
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

/**
 * Tells how a failed read of the sheet ends. The server answers 404 with the code
 * `welcome_not_served` when no sheet was recorded for the session.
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
 * The sentence shown in place of the sheet for `none` and `denied`; null for the others
 * (they are shown as errors).
 * @param {WelcomeOutcome} outcome
 * @returns {string|null}
 */
export function welcomeNoticeText(outcome) {
  if (outcome === 'none') return tp('sw.none');
  if (outcome === 'denied') return tp('sw.denied');
  return null;
}
