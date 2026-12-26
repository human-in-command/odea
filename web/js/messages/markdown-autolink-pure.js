// @ts-check

import { innerPath } from '../core/paths-pure.js';

const LINK_SCHEMA = /^(https?:\/\/|mailto:)/i;
const BARE_URL_RE = /(?<![A-Za-z0-9])https?:\/\/[^\s<>"`]+/gi;
const TRAILING_PUNCT = /[.,;:!?'"»…]+$/;

/**
 * @typedef {object} AutolinkSegment
 * @property {string} text
 * @property {{ href: string, internal: boolean }} [link]
 */

/**
 * @param {string} raw
 * @returns {string | null}
 */
export function linkUrl(raw) {
  if (!LINK_SCHEMA.test(raw)) return null;
  /** @type {{ protocol: string, href: string }} */
  let u;
  try {
    u = /** @type {{ protocol: string, href: string }} */ (/** @type {unknown} */ (new URL(raw)));
  } catch {
    return null;
  }
  return ['http:', 'https:', 'mailto:'].includes(u.protocol) ? u.href : null;
}

/**
 * @param {string} s
 * @param {string} ch
 * @returns {number}
 */
function countChar(s, ch) {
  let n = 0;
  for (let i = 0; i < s.length; i++) {
    if (s[i] === ch) n++;
  }
  return n;
}

/**
 * @param {string} raw
 * @returns {string}
 */
function trimTrailingUrlPunct(raw) {
  let cur = raw;
  while (cur.length > 0) {
    const punct = TRAILING_PUNCT.exec(cur);
    if (punct) {
      cur = cur.slice(0, -punct[0].length);
      continue;
    }
    const last = cur[cur.length - 1];
    if (last === ')' && countChar(cur, ')') > countChar(cur, '(')) {
      cur = cur.slice(0, -1);
      continue;
    }
    if (last === ']' && countChar(cur, ']') > countChar(cur, '[')) {
      cur = cur.slice(0, -1);
      continue;
    }
    break;
  }
  return cur;
}

/**
 * Splits plain text into literal segments and autolinked bare http(s) URLs.
 *
 * @param {string} text
 * @param {string} [origin]
 * @returns {AutolinkSegment[]}
 */
export function splitAutolinks(text, origin) {
  const s = String(text || '');
  if (!s) return [];
  /** @type {AutolinkSegment[]} */
  const out = [];
  let last = 0;
  BARE_URL_RE.lastIndex = 0;
  let m;
  while ((m = BARE_URL_RE.exec(s))) {
    const candidate = trimTrailingUrlPunct(m[0]);
    const href = candidate ? linkUrl(candidate) : null;
    if (!href) continue;
    if (m.index > last) out.push({ text: s.slice(last, m.index) });
    out.push({
      text: candidate,
      link: { href, internal: innerPath(href, origin || '') !== null },
    });
    last = m.index + candidate.length;
  }
  if (last < s.length) out.push({ text: s.slice(last) });
  return out;
}
