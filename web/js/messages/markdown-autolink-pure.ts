import { innerPath } from '../core/paths-pure.ts';

const LINK_SCHEMA = /^(https?:\/\/|mailto:)/i;
const BARE_URL_RE = /(?<![A-Za-z0-9])https?:\/\/[^\s<>"`]+/gi;
const TRAILING_PUNCT = /[.,;:!?'"»…]+$/;

export type AutolinkSegment = {
  text: string;
  link?: { href: string, internal: boolean };
};

export function linkUrl(raw: string): string | null {
  if (!LINK_SCHEMA.test(raw)) return null;
  let u: { protocol: string, href: string };
  try {
    u = ((new URL(raw) as unknown) as { protocol: string, href: string });
  } catch {
    return null;
  }
  return ['http:', 'https:', 'mailto:'].includes(u.protocol) ? u.href : null;
}

function countChar(s: string, ch: string): number {
  let n = 0;
  for (let i = 0; i < s.length; i++) {
    if (s[i] === ch) n++;
  }
  return n;
}

function trimTrailingUrlPunct(raw: string): string {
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

export function splitAutolinks(text: string, origin?: string): AutolinkSegment[] {
  const s = String(text || '');
  if (!s) return [];
  const out: AutolinkSegment[] = [];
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
