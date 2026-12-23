// @ts-check
/*
 * Odea v2 — the user's interface, i18n-pure.js:
 * bilingual EN/FR internationalization without external dependency.
 * Pure logic (neither DOM nor network), tested by `node --test tests/front/i18n.test.mjs`.
 */

import { TEXTS as ADMIN_TEXTS } from './i18n-admin-pure.js';
import { TEXTS as AUTO_ANSWERS_TEXTS } from './i18n-auto-answers-pure.js';
import { TEXTS as DECKS_TEXTS } from './i18n-decks-pure.js';
import { TEXTS as DECKS_WORK_TEXTS } from './i18n-decks-work-pure.js';
import { TEXTS as DOCUMENTS_TEXTS } from './i18n-documents-pure.js';
import { TEXTS as EVENTS_TEXTS } from './i18n-events-pure.js';
import { TEXTS as FOR_YOU_OPS_TEXTS } from './i18n-for-you-ops-pure.js';
import { TEXTS as FOR_YOU_TEXTS } from './i18n-for-you-pure.js';
import { TEXTS as GATEWAY_TEXTS } from './i18n-gateway-pure.js';
import { TEXTS as MACHINES_OPS_TEXTS } from './i18n-machines-ops-pure.js';
import { TEXTS as MACHINES_TEXTS } from './i18n-machines-pure.js';
import { TEXTS as MESSAGES_TEXTS } from './i18n-messages-pure.js';
import { TEXTS as NETWORK_PANELS_TEXTS } from './i18n-network-panels-pure.js';
import { TEXTS as NETWORK_TEXTS } from './i18n-network-pure.js';
import { TEXTS as PARTICIPANTS_TEXTS } from './i18n-participants-pure.js';
import { TEXTS as PEOPLE_TEXTS } from './i18n-people-pure.js';
import { TEXTS as REACTIONS_TEXTS } from './i18n-reactions-pure.js';
import { TEXTS as READERS_TEXTS } from './i18n-readers-pure.js';
import { TEXTS as REPOSITORIES_TEXTS } from './i18n-repositories-pure.js';
import { TEXTS as SESSION_ACTIONS_TEXTS } from './i18n-session-actions-pure.js';
import { TEXTS as SHELL_TEXTS } from './i18n-shell-pure.js';
import { TEXTS as SUBSCRIPTIONS_TEXTS } from './i18n-subscriptions-pure.js';
import { TEXTS as THREADS_TEXTS } from './i18n-threads-pure.js';
import { TEXTS as USAGE_EXPLORE_TEXTS } from './i18n-usage-explore-pure.js';
import { TEXTS as USAGE_TEXTS } from './i18n-usage-pure.js';
import { TEXTS as WAKEUPS_TEXTS } from './i18n-wakeups-pure.js';

export const KEY = 'odea.lang';
export const LANGUAGES = ['en', 'fr'];
/** @type {Record<string, string>} */
export const LABELS = { en: 'EN', fr: 'FR' };

/**
 * Normalizes a language value (`fr`, `fr-FR`, `en-US`…) to `'fr'` | `'en'` | `null`.
 * @param {unknown} v
 * @returns {'fr' | 'en' | null}
 */
export function normalizeLanguage(v) {
  if (!v || typeof v !== 'string') return null;
  const s = v.trim().toLowerCase();
  if (s === 'fr' || s.startsWith('fr-') || s.startsWith('fr_')) return 'fr';
  if (s === 'en' || s.startsWith('en-') || s.startsWith('en_')) return 'en';
  return null;
}

/**
 * Effective language:
 *  1. The user's explicit stored choice (`localStorage['odea.lang']`);
 *  2. If the server imposes `'fr'` (e.g. a French-default instance), French preserved by
 *     default;
 *  3. Else browser detection (`fr*` → `'fr'`);
 *  4. Else the normalized server language, or `'en'` by default.
 * @param {unknown} storedChoice
 * @param {unknown} navLang
 * @param {unknown} serverLang
 * @returns {'fr' | 'en'}
 */
export function effectiveLanguage(storedChoice, navLang, serverLang) {
  const c = normalizeLanguage(storedChoice);
  if (c) return c;
  const srv = normalizeLanguage(serverLang);
  if (srv === 'fr') return 'fr';
  const nav = normalizeLanguage(navLang);
  if (nav) return nav;
  return srv || 'en';
}

/**
 * Reads the stored explicit choice (`'en'` | `'fr'` | `null`). Never throws.
 * @param {{getItem(key: string): string | null} | null | undefined} storage
 * @returns {'fr' | 'en' | null}
 */
export function readLanguage(storage) {
  try { return normalizeLanguage(storage ? storage.getItem(KEY) : null); } catch (e) { return null; }
}

/**
 * Stores the choice (`null` erases the key).
 * @param {{setItem(key: string, value: string): void, removeItem(key: string): void} | null} storage
 * @param {unknown} languageCode
 * @returns {boolean}
 */
export function writeLanguage(storage, languageCode) {
  if (!storage) return false;
  try {
    const c = normalizeLanguage(languageCode);
    if (!c) storage.removeItem(KEY); else storage.setItem(KEY, c);
    return true;
  } catch (e) { return false; }
}

/** @type {Record<string, Record<string, string>>} */
export const DICT = {
  fr: {
    ...ADMIN_TEXTS.fr,
    ...AUTO_ANSWERS_TEXTS.fr,
    ...DECKS_TEXTS.fr,
    ...DECKS_WORK_TEXTS.fr,
    ...DOCUMENTS_TEXTS.fr,
    ...EVENTS_TEXTS.fr,
    ...FOR_YOU_OPS_TEXTS.fr,
    ...FOR_YOU_TEXTS.fr,
    ...GATEWAY_TEXTS.fr,
    ...MACHINES_OPS_TEXTS.fr,
    ...MACHINES_TEXTS.fr,
    ...MESSAGES_TEXTS.fr,
    ...NETWORK_PANELS_TEXTS.fr,
    ...NETWORK_TEXTS.fr,
    ...PARTICIPANTS_TEXTS.fr,
    ...PEOPLE_TEXTS.fr,
    ...REACTIONS_TEXTS.fr,
    ...READERS_TEXTS.fr,
    ...REPOSITORIES_TEXTS.fr,
    ...SESSION_ACTIONS_TEXTS.fr,
    ...SHELL_TEXTS.fr,
    ...SUBSCRIPTIONS_TEXTS.fr,
    ...THREADS_TEXTS.fr,
    ...USAGE_EXPLORE_TEXTS.fr,
    ...USAGE_TEXTS.fr,
    ...WAKEUPS_TEXTS.fr,
  },
  en: {
    ...ADMIN_TEXTS.en,
    ...AUTO_ANSWERS_TEXTS.en,
    ...DECKS_TEXTS.en,
    ...DECKS_WORK_TEXTS.en,
    ...DOCUMENTS_TEXTS.en,
    ...EVENTS_TEXTS.en,
    ...FOR_YOU_OPS_TEXTS.en,
    ...FOR_YOU_TEXTS.en,
    ...GATEWAY_TEXTS.en,
    ...MACHINES_OPS_TEXTS.en,
    ...MACHINES_TEXTS.en,
    ...MESSAGES_TEXTS.en,
    ...NETWORK_PANELS_TEXTS.en,
    ...NETWORK_TEXTS.en,
    ...PARTICIPANTS_TEXTS.en,
    ...PEOPLE_TEXTS.en,
    ...REACTIONS_TEXTS.en,
    ...READERS_TEXTS.en,
    ...REPOSITORIES_TEXTS.en,
    ...SESSION_ACTIONS_TEXTS.en,
    ...SHELL_TEXTS.en,
    ...SUBSCRIPTIONS_TEXTS.en,
    ...THREADS_TEXTS.en,
    ...USAGE_EXPLORE_TEXTS.en,
    ...USAGE_TEXTS.en,
    ...WAKEUPS_TEXTS.en,
  },
};

/**
 * The notices the server decides, by code (`warning_code`, `unavailable_code`,
 * `reason_code`): the screen writes the sentence, in the language of the person.
 */
export const NOTICE_CODES = Object.freeze([
  'no_push_deliverer', 'no_open_or_spawn', 'no_active_connector', 'no_connector_host',
  'no_machine_reads_account', 'session_ended', 'not_declared', 'no_account_attached',
  'tool_to_confirm', 'tool_excluded',
]);

/**
 * The sentence of a notice code; `fallback` (the free text of a connector) when the code is
 * absent or unknown, '' when there is neither.
 * @param {string|null|undefined} code
 * @param {string|null|undefined} [fallback]
 * @returns {string}
 */
export function noticeText(code, fallback) {
  if (typeof code === 'string' && NOTICE_CODES.includes(code)) return tp(`srv.${code}`);
  return fallback || '';
}

// The language applied to the interface, set by `i18n.js` (or the guest page); `fr`
// otherwise, including in the tests of pure modules.
let appLanguage = 'fr';
/** @param {unknown} languageCode */
export function setAppLanguage(languageCode) { appLanguage = normalizeLanguage(languageCode) || 'fr'; }
export function currentAppLanguage() { return appLanguage; }

/**
 * Translates `key` into the applied language.
 * @param {string} key
 * @param {object} [vars]
 * @returns {string}
 */
export function tp(key, vars) { return translate(appLanguage, key, vars); }

/**
 * The agreeing count: keys `base_one` / `base_many`, variable `{n}`. Zero is singular in
 * French, plural in English.
 * @param {string} base
 * @param {number} n
 * @param {object} [vars]
 * @returns {string}
 */
export function tn(base, n, vars) {
  const one = appLanguage === 'en' ? n === 1 : n <= 1;
  return tp(`${base}_${one ? 'one' : 'many'}`, { n, ...vars });
}

/**
 * Translates `key` into `lang` (`'fr'` | `'en'`), with `{var}` interpolation.
 * @param {unknown} languageCode
 * @param {string} key
 * @param {object} [vars]
 * @returns {string}
 */
export function translate(languageCode, key, vars) {
  const l = normalizeLanguage(languageCode) || 'en';
  let txt = (DICT[l] && DICT[l][key]) ?? (DICT.fr && DICT.fr[key]) ?? key;
  if (vars) {
    for (const [k, v] of Object.entries(vars)) {
      txt = txt.replaceAll(`{${k}}`, String(v));
    }
  }
  return txt;
}
