export type LoginRow = {
  ok?: boolean;
  method?: string;
  display_name?: string|null;
  login?: string|null;
  origin?: string;
  new_ip?: boolean;
  ip?: string;
  browser?: string;
};

export type LoginLine = {
  status: string;
  ko: boolean;
  who: string;
  origin: string | undefined;
  newAddress: boolean;
  ip: string|undefined;
  browser: string;
};

import { tp } from '../i18n/i18n-pure.ts';

const CODE_MIN = 8;
const CODE_MAX = 160;

// Match server hash input: trim whitespace and NFC-normalize accents.
export const normalizedCode = (code: string): string => code.trim().normalize('NFC');

// Matches server rule (domain.ValidatePersonalCode): 8-160 NFC code points.
export function codeMatches(code: unknown): boolean {
  if (typeof code !== 'string') return false;
  const n = [...normalizedCode(code)].length;
  return n >= CODE_MIN && n <= CODE_MAX;
}

const BROWSERS: Array<[RegExp, string]> = [
  [/Edg(?:e|A|iOS)?\/(\d+)/, 'Edge'], [/OPR\/(\d+)/, 'Opera'], [/Firefox\/(\d+)/, 'Firefox'],
  [/FxiOS\/(\d+)/, 'Firefox'], [/CriOS\/(\d+)/, 'Chrome'], [/Chrome\/(\d+)/, 'Chrome'],
  [/Version\/(\d+)[.\d]* (?:Mobile\/\S+ )?Safari\//, 'Safari']];
const SYSTEMS: Array<[RegExp, string]> = [
  [/iPhone/, 'iPhone'], [/iPad/, 'iPad'], [/Android/, 'Android'], [/Windows/, 'Windows'],
  [/Mac OS X|Macintosh/, 'macOS'], [/CrOS/, 'ChromeOS'], [/Linux/, 'Linux']];

export function browserSummary(ua: string|null|undefined): string {
  const s = String(ua || '').trim();
  if (!s) return tp('connex.unknown_browser');
  const nav = BROWSERS.map(([re, name]) => { const m = re.exec(s); return m && `${name} ${m[1]}`; })
    .find(Boolean);
  const sys = (SYSTEMS.find(([re]) => re.test(s)) || [])[1];
  if (nav) return sys ? `${nav} · ${sys}` : nav;
  return s.slice(0, 40);
}

const SUCCESS_STATUS: Record<string, string> = {
  access_link: 'connex.access_link', access_link_created: 'connex.access_link_created' };

const ACCESS_ERRORS: Record<string, string> = {
  invalid_access_link: 'access.unusable', account_disabled: 'access.suspended',
  code_too_short: 'setup.err_code_len', locked: 'access.locked' };

export function accessLinkErrorKey(code: string | undefined): string {
  return ACCESS_ERRORS[code || ''] || 'access.failed';
}

const ORIGINS: Record<string, string> = { lan: 'connex.origin_lan', public: 'connex.origin_public' };

export function loginLine(l: LoginRow): LoginLine {
  return {
    status: l.ok ? tp(SUCCESS_STATUS[l.method || ''] || 'connex.succeeded') : tp('connex.failed'),
    ko: !l.ok,
    who: l.display_name || l.login || tp('connex.no_account'),
    origin: l.origin && ORIGINS[l.origin] ? tp(ORIGINS[l.origin]) : l.origin,
    newAddress: !!l.new_ip,
    ip: l.ip,
    browser: l.method === 'access_link_created' ? '' : browserSummary(l.browser),
  };
}

export function alertText(l: LoginRow|null|undefined): string {
  const a = l || {};
  const x = loginLine(a);
  const ou = x.origin ? ` (${x.origin})` : '';
  const nav = String(a.browser || '').trim() ? `, ${x.browser}` : '';
  return tp('connex.alert_new_ip', { ip: x.ip || tp('connex.unknown_address'), ou, nav });
}

export function suggestShortLogin(email: string): string {
  if (!email || !email.includes('@')) return '';
  return email.split('@')[0].toLowerCase().replace(/[^a-z0-9-]+/g, '-').replace(/^-|-$/g, '').slice(0, 63);
}

export function isPrefilled(value: string, email: string): boolean {
  const suggested = suggestShortLogin(email);
  return Boolean(suggested) && value === suggested;
}
