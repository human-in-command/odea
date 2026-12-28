// Array.from counts code points like Go runes.

import { formatInteger } from '../core/formats-pure.ts';
import { LIMITS } from '../core/limits-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';

export const MESSAGE_MAX = LIMITS.messageMaxLen;

const UPPER_BOUND = /(?:between\s+1\s+and\s+|at most\s+|more than\s+|over\s+)(\d[\d ]*)\s+characters?/i;

// Server trims whitespace before checking rune bounds.
export function messageLength(value: string | null | undefined): number {
  return Array.from(String(value ?? '').trim()).length;
}

export function messageTooLong(value: string | null | undefined, max = MESSAGE_MAX, key = 'saisie.too_long'): { length: number; max: number; tooLong: boolean; text: string } {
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

type ErrorWithBody = { body?: { fields?: { name?: string; problem?: string }[]; why?: string } } | null | undefined;

export function messageLimitFromError(e: ErrorWithBody): number | null {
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

export function messageLimitErrorText(e: ErrorWithBody, value: string | null | undefined, key = 'saisie.too_long'): string | null {
  const max = messageLimitFromError(e);
  if (max == null) return null;
  const length = messageLength(value);
  if (length <= max) return null;
  return tp(key, {
    n: formatInteger(length), len: formatInteger(length), max: formatInteger(max),
  });
}
