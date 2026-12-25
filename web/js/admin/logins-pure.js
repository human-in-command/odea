// @ts-check

/**
 * @typedef {object} LoginRow
 * @property {boolean} [ok]
 * @property {string|null} [display_name]
 * @property {string|null} [login]
 * @property {string} [origin]
 * @property {boolean} [new_ip]
 * @property {string} [ip]
 * @property {string} [browser]
 */

/**
 * @typedef {object} LoginLine
 * @property {string} status
 * @property {boolean} ko
 * @property {string} qui
 * @property {string | undefined} origine
 * @property {boolean} newAddress
 * @property {string|undefined} ip
 * @property {string} navigateur
 */

import { tp } from '../i18n/i18n-pure.js';

const CODE_MIN = 8;
const CODE_MAX = 160;

// Match server hash input: trim whitespace and NFC-normalize accents.
/** @param {string} code @returns {string} */
const normalizedCode = (code) => code.trim().normalize('NFC');

// Matches server rule (domain.ValidatePersonalCode): 8-160 NFC code points.
/** @param {unknown} code @returns {boolean} */
export function codeMatches(code) {
  if (typeof code !== 'string') return false;
  const n = [...normalizedCode(code)].length;
  return n >= CODE_MIN && n <= CODE_MAX;
}

/**
 * @typedef {'no_current'|'no_new'|'length'|'same'|'no_confirm'|'differ'|'ready'} CodeChangeState
 */

/**
 * @param {string} current
 * @param {string} next
 * @param {string} confirm
 * @returns {CodeChangeState}
 */
export function codeChangeState(current, next, confirm) {
  if (!current) return 'no_current';
  if (!next) return 'no_new';
  if (!codeMatches(next)) return 'length';
  if (normalizedCode(next) === normalizedCode(current)) return 'same';
  if (!confirm) return 'no_confirm';
  return confirm === next ? 'ready' : 'differ';
}

/** @type {Array.<[RegExp, string]>} */
const BROWSERS = [
  [/Edg(?:e|A|iOS)?\/(\d+)/, 'Edge'], [/OPR\/(\d+)/, 'Opera'], [/Firefox\/(\d+)/, 'Firefox'],
  [/FxiOS\/(\d+)/, 'Firefox'], [/CriOS\/(\d+)/, 'Chrome'], [/Chrome\/(\d+)/, 'Chrome'],
  [/Version\/(\d+)[.\d]* (?:Mobile\/\S+ )?Safari\//, 'Safari']];
/** @type {Array.<[RegExp, string]>} */
const SYSTEMS = [
  [/iPhone/, 'iPhone'], [/iPad/, 'iPad'], [/Android/, 'Android'], [/Windows/, 'Windows'],
  [/Mac OS X|Macintosh/, 'macOS'], [/CrOS/, 'ChromeOS'], [/Linux/, 'Linux']];

/** @param {string|null|undefined} ua @returns {string} */
export function browserSummary(ua) {
  const s = String(ua || '').trim();
  if (!s) return tp('connex.unknown_browser');
  const nav = BROWSERS.map(([re, name]) => { const m = re.exec(s); return m && `${name} ${m[1]}`; })
    .find(Boolean);
  const sys = (SYSTEMS.find(([re]) => re.test(s)) || [])[1];
  if (nav) return sys ? `${nav} · ${sys}` : nav;
  return s.slice(0, 40);
}

/** @type {Record<string, string>} */
const ORIGINS = { lan: 'connex.origin_lan', public: 'connex.origin_public' };

/** @param {LoginRow} l @returns {LoginLine} */
export function loginLine(l) {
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

/** @param {LoginRow|null|undefined} l @returns {string} */
export function alertText(l) {
  const a = l || {};
  const x = loginLine(a);
  const ou = x.origine ? ` (${x.origine})` : '';
  const nav = String(a.browser || '').trim() ? `, ${x.navigateur}` : '';
  return tp('connex.alert_new_ip', { ip: x.ip || tp('connex.unknown_address'), ou, nav });
}

/**
 * @param {string} email
 * @returns {string}
 */
export function suggestShortLogin(email) {
  if (!email || !email.includes('@')) return '';
  return email.split('@')[0].toLowerCase().replace(/[^a-z0-9-]+/g, '-').replace(/^-|-$/g, '').slice(0, 63);
}

/**
 * @param {string} value
 * @param {string} email
 * @returns {boolean}
 */
export function isPrefilled(value, email) {
  const suggested = suggestShortLogin(email);
  return Boolean(suggested) && value === suggested;
}
