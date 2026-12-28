import { TEXTS as ADMIN_TEXTS } from './i18n-admin-pure.ts';
import { TEXTS as AUTO_ANSWERS_TEXTS } from './i18n-auto-answers-pure.ts';
import { TEXTS as DECKS_TEXTS } from './i18n-decks-pure.ts';
import { TEXTS as DECKS_WORK_TEXTS } from './i18n-decks-work-pure.ts';
import { TEXTS as DOCUMENTS_TEXTS } from './i18n-documents-pure.ts';
import { TEXTS as EVENTS_TEXTS } from './i18n-events-pure.ts';
import { TEXTS as FOR_YOU_OPS_TEXTS } from './i18n-for-you-ops-pure.ts';
import { TEXTS as FOR_YOU_TEXTS } from './i18n-for-you-pure.ts';
import { TEXTS as FOR_YOU_SYSTEM_TEXTS } from './i18n-for-you-system-pure.ts';
import { TEXTS as GATEWAY_TEXTS } from './i18n-gateway-pure.ts';
import { TEXTS as MACHINES_OPS_TEXTS } from './i18n-machines-ops-pure.ts';
import { TEXTS as MACHINES_TEXTS } from './i18n-machines-pure.ts';
import { TEXTS as MESSAGES_TEXTS } from './i18n-messages-pure.ts';
import { TEXTS as NETWORK_PANELS_TEXTS } from './i18n-network-panels-pure.ts';
import { TEXTS as NETWORK_TEXTS } from './i18n-network-pure.ts';
import { TEXTS as PARTICIPANTS_TEXTS } from './i18n-participants-pure.ts';
import { TEXTS as PARTITION_TEXTS } from './i18n-partition-pure.ts';
import { TEXTS as PEOPLE_TEXTS } from './i18n-people-pure.ts';
import { TEXTS as REACTIONS_TEXTS } from './i18n-reactions-pure.ts';
import { TEXTS as READERS_TEXTS } from './i18n-readers-pure.ts';
import { TEXTS as REPOSITORIES_TEXTS } from './i18n-repositories-pure.ts';
import { TEXTS as SESSION_ACTIONS_TEXTS } from './i18n-session-actions-pure.ts';
import { TEXTS as SHELL_TEXTS } from './i18n-shell-pure.ts';
import { TEXTS as SUBSCRIPTIONS_TEXTS } from './i18n-subscriptions-pure.ts';
import { TEXTS as THREADS_TEXTS } from './i18n-threads-pure.ts';
import { TEXTS as USAGE_EXPLORE_TEXTS } from './i18n-usage-explore-pure.ts';
import { TEXTS as USAGE_TEXTS } from './i18n-usage-pure.ts';
import { TEXTS as WAKEUPS_TEXTS } from './i18n-wakeups-pure.ts';

export const KEY = 'odea.lang';
export const LANGUAGES = ['en', 'fr'];
export const LABELS: Record<string, string> = { en: 'EN', fr: 'FR' };

export function normalizeLanguage(v: unknown): 'fr' | 'en' | null {
  if (!v || typeof v !== 'string') return null;
  const s = v.trim().toLowerCase();
  if (s === 'fr' || s.startsWith('fr-') || s.startsWith('fr_')) return 'fr';
  if (s === 'en' || s.startsWith('en-') || s.startsWith('en_')) return 'en';
  return null;
}

/**
 * Server-imposed 'fr' overrides browser detection; otherwise browser precedes server fallback.
 */
export function effectiveLanguage(storedChoice: unknown, navLang: unknown, serverLang: unknown): 'fr' | 'en' {
  const c = normalizeLanguage(storedChoice);
  if (c) return c;
  const srv = normalizeLanguage(serverLang);
  if (srv === 'fr') return 'fr';
  const nav = normalizeLanguage(navLang);
  if (nav) return nav;
  return srv || 'en';
}

export function readLanguage(storage: { getItem(key: string): string | null } | null | undefined): 'fr' | 'en' | null {
  try { return normalizeLanguage(storage ? storage.getItem(KEY) : null); } catch (e) { return null; }
}

export function writeLanguage(storage: { setItem(key: string, value: string): void; removeItem(key: string): void } | null, languageCode: unknown): boolean {
  if (!storage) return false;
  try {
    const c = normalizeLanguage(languageCode);
    if (!c) storage.removeItem(KEY); else storage.setItem(KEY, c);
    return true;
  } catch (e) { return false; }
}

export const DICT: Record<string, Record<string, string>> = {
  fr: {
    ...ADMIN_TEXTS.fr,
    ...AUTO_ANSWERS_TEXTS.fr,
    ...DECKS_TEXTS.fr,
    ...DECKS_WORK_TEXTS.fr,
    ...DOCUMENTS_TEXTS.fr,
    ...EVENTS_TEXTS.fr,
    ...FOR_YOU_OPS_TEXTS.fr,
    ...FOR_YOU_TEXTS.fr,
    ...FOR_YOU_SYSTEM_TEXTS.fr,
    ...GATEWAY_TEXTS.fr,
    ...MACHINES_OPS_TEXTS.fr,
    ...MACHINES_TEXTS.fr,
    ...MESSAGES_TEXTS.fr,
    ...NETWORK_PANELS_TEXTS.fr,
    ...NETWORK_TEXTS.fr,
    ...PARTICIPANTS_TEXTS.fr,
    ...PARTITION_TEXTS.fr,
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
    ...FOR_YOU_SYSTEM_TEXTS.en,
    ...GATEWAY_TEXTS.en,
    ...MACHINES_OPS_TEXTS.en,
    ...MACHINES_TEXTS.en,
    ...MESSAGES_TEXTS.en,
    ...NETWORK_PANELS_TEXTS.en,
    ...NETWORK_TEXTS.en,
    ...PARTICIPANTS_TEXTS.en,
    ...PARTITION_TEXTS.en,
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

export const NOTICE_CODES = Object.freeze([
  'no_push_deliverer', 'no_open_or_spawn', 'no_active_connector', 'no_connector_host',
  'no_machine_reads_account', 'session_ended', 'not_declared', 'no_account_attached',
  'tool_to_confirm', 'tool_excluded',
]);

/**
 * Connector free text fallback when code is absent or unknown.
 */
export function noticeText(code: string | null | undefined, fallback?: string | null | undefined): string {
  if (typeof code === 'string' && NOTICE_CODES.includes(code)) return tp(`srv.${code}`);
  return fallback || '';
}

// Defaults to 'fr' until i18n.js (or guest page) applies settings, including in pure-module tests.
let appLanguage = 'fr';
export function setAppLanguage(languageCode: unknown): void { appLanguage = normalizeLanguage(languageCode) || 'fr'; }
export function currentAppLanguage() { return appLanguage; }

export function tp(key: string, vars?: object): string { return translate(appLanguage, key, vars); }

export function tn(base: string, n: number, vars?: object): string {
  const one = appLanguage === 'en' ? n === 1 : n <= 1;
  return tp(`${base}_${one ? 'one' : 'many'}`, { n, ...vars });
}

export function translate(languageCode: unknown, key: string, vars?: object): string {
  const l = normalizeLanguage(languageCode) || 'en';
  let txt = (DICT[l] && DICT[l][key]) ?? (DICT.fr && DICT.fr[key]) ?? key;
  if (vars) {
    for (const [k, v] of Object.entries(vars)) {
      txt = txt.replaceAll(`{${k}}`, String(v));
    }
  }
  return txt;
}
