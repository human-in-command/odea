// @ts-check
// Array.from counts code points like Go runes.

import { formatInteger } from '../core/formats-pure.js';
import { LIMITS } from '../core/limits-pure.ts';
import { tp } from '../i18n/i18n-pure.js';

export const MESSAGE_MAX = LIMITS.messageMaxLen;

const UPPER_BOUND = /(?:between\s+1\s+and\s+|at most\s+|more than\s+|over\s+)(\d[\d ]*)\s+characters?/i;

// Server trims whitespace before checking rune bounds.
/**
 * @param {string|null|undefined} value
 * @returns {number}
 */
export function messageLength(value) {
  return Array.from(String(value ?? '').trim()).length;
}

/**
 * @param {string|null|undefined} value
 * @param {number} [max]
 * @param {string} [key]
 * @returns {{ length: number, max: number, tooLong: boolean, text: string }}
 */
export function messageTooLong(value, max = MESSAGE_MAX, key = 'saisie.too_long') {
  const length = messageLength(value);
  if (length <= max) return { length, max, tooLong: false, text: '' };
  // Supply both {n} (saisie.too_long) and {len} (pt.msg_too_long).
  return {
    length,
    max,
    tooLong: true,
    text: tp(key, {
      n: formatInteger(length), len: formatInteger(length), max: formatInteger(max),
    }),
  };
}

/**
 * @param {{ body?: any } | null | undefined} e
 * @returns {number|null}
 */
export function messageLimitFromError(e) {
  const body = (e && e.body) || {};
  const fields = Array.isArray(body.fields) ? body.fields : [];
  for (const f of fields) {
    if (!f || f.name !== 'content') continue;
    const m = UPPER_BOUND.exec(String(f.problem || ''));
    if (m) return Number(m[1].replace(/\s/g, ''));
  }
  const m = UPPER_BOUND.exec(String(body.why || ''));
  return m ? Number(m[1].replace(/\s/g, '')) : null;
}

/**
 * @param {{ body?: any } | null | undefined} e
 * @param {string|null|undefined} value
 * @param {string} [key]
 * @returns {string|null}
 */
export function messageLimitErrorText(e, value, key = 'saisie.too_long') {
  const max = messageLimitFromError(e);
  if (max == null) return null;
  const length = messageLength(value);
  if (length <= max) return null;
  return tp(key, {
    n: formatInteger(length), len: formatInteger(length), max: formatInteger(max),
  });
}
