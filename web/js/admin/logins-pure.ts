export type LoginRow = {
  ok?: boolean;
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
  qui: string;
  origine: string | undefined;
  newAddress: boolean;
  ip: string|undefined;
  navigateur: string;
};

import { tp } from '../i18n/i18n-pure.ts';
import { formatShortDay } from '../core/formats-pure.ts';

const CODE_MIN = 8;
const CODE_MAX = 160;

// Match server hash input: trim whitespace and NFC-normalize accents.
const normalizedCode = (code: string): string => code.trim().normalize('NFC');

// Matches server rule (domain.ValidatePersonalCode): 8-160 NFC code points.
export function codeMatches(code: unknown): boolean {
  if (typeof code !== 'string') return false;
  const n = [...normalizedCode(code)].length;
  return n >= CODE_MIN && n <= CODE_MAX;
}

export type CodeChangeState = 'no_current'|'no_new'|'length'|'same'|'no_confirm'|'differ'|'ready';

export function codeChangeState(current: string, next: string, confirm: string): CodeChangeState {
  if (!current) return 'no_current';
  if (!next) return 'no_new';
  if (!codeMatches(next)) return 'length';
  if (normalizedCode(next) === normalizedCode(current)) return 'same';
  if (!confirm) return 'no_confirm';
  return confirm === next ? 'ready' : 'differ';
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

const ORIGINS: Record<string, string> = { lan: 'connex.origin_lan', public: 'connex.origin_public' };

export function loginLine(l: LoginRow): LoginLine {
  return {
    status: l.ok ? tp('connex.succeeded') : tp('connex.failed'),
    ko: !l.ok,
    qui: l.display_name || l.login || tp('connex.no_account'),
    origine: l.origin && ORIGINS[l.origin] ? tp(ORIGINS[l.origin]) : l.origin,
    newAddress: !!l.new_ip,
    ip: l.ip,
    navigateur: browserSummary(l.browser),
  };
}

export function alertText(l: LoginRow|null|undefined): string {
  const a = l || {};
  const x = loginLine(a);
  const ou = x.origine ? ` (${x.origine})` : '';
  const nav = String(a.browser || '').trim() ? `, ${x.navigateur}` : '';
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

export type ProfileFields = { displayName: string; email: string };
export type ProfileForm = ProfileFields & { currentCode: string };
export type ProfileState = 'unchanged'|'no_name'|'name_length'|'bad_email'|'no_current'|'ready';
export type ProfileBody = { display_name?: string; email?: string; current_code?: string };

const NAME_MAX = 100;
const EMAIL_MAX = 254;

function emailMatches(email: string): boolean {
  const at = email.indexOf('@');
  if (at < 1 || email.length > EMAIL_MAX || /\s/.test(email) || email.includes('@', at + 1)) return false;
  const labels = email.slice(at + 1).split('.');
  return labels.length >= 2 && labels.every((label) => label !== '');
}

function profileDiff(initial: ProfileFields, form: ProfileForm) {
  const name = form.displayName.trim();
  const email = form.email.trim().toLowerCase();
  return {
    name,
    email,
    nameChanged: name !== initial.displayName.trim(),
    emailChanged: email !== initial.email.trim().toLowerCase(),
  };
}

export function profileChangeState(initial: ProfileFields, form: ProfileForm): ProfileState {
  const diff = profileDiff(initial, form);
  if (!diff.nameChanged && !diff.emailChanged) return 'unchanged';
  if (diff.nameChanged && !diff.name) return 'no_name';
  if (diff.nameChanged && [...diff.name].length > NAME_MAX) return 'name_length';
  if (diff.emailChanged && !emailMatches(diff.email)) return 'bad_email';
  if (diff.emailChanged && !form.currentCode) return 'no_current';
  return 'ready';
}

export function profileBody(initial: ProfileFields, form: ProfileForm): ProfileBody {
  const diff = profileDiff(initial, form);
  const body: ProfileBody = {};
  if (diff.nameChanged) body.display_name = diff.name;
  if (diff.emailChanged) {
    body.email = diff.email;
    body.current_code = form.currentCode;
  }
  return body;
}

export type BrowserRow = { id: number; browser: string; ip: string; last_used_on: string|null; current: boolean };
export type BrowserLine = { id: number; name: string; detail: string; userAgent: string; current: boolean };

export function browserLines(rows: BrowserRow[]): BrowserLine[] {
  return [...rows]
    .sort((left, right) => Number(right.current) - Number(left.current))
    .map((row) => {
      const used = row.last_used_on
        ? tp('admin.browser_last_used', { day: formatShortDay(new Date(`${row.last_used_on}T12:00:00Z`)) })
        : tp('admin.browser_use_unknown');
      return {
        id: row.id,
        name: browserSummary(row.browser),
        detail: row.ip ? `${row.ip} · ${used}` : used,
        userAgent: row.browser,
        current: row.current,
      };
    });
}
