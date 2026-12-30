import { formerScreenHeads } from '../shell/screens-pure.ts';

const RESERVED = ['/api', '/v2', '/static', '/docs', '/redoc', '/openapi.json', '/sw.js',
  '/favicon.ico', '/guest', '/passerelle', '/gateway', '/healthz', '/readyz', '/metrics'];

const under = (filePath: string, p: string): boolean => filePath === p || filePath.startsWith(p + '/');

export function pathParts(filePath: string | null | undefined): string[] {
  return String(filePath || '/').replace(/^\/+/, '').split('/');
}

// #invitation=<code> stays client-side so the code never hits server logs.
export function accessLinkToken(hash: string | null | undefined): string | null {
  const found = /^#access(?:=(.*))?$/.exec(String(hash || ''));
  return found ? found[1] || '' : null;
}

export function pathFromHash(hash: string | null | undefined): string | null {
  const raw = String(hash || '').replace(/^#/, '');
  if (!raw || /^(?:invitation|access)(?:=|$)/.test(raw) || /^m\d+$/.test(raw)) return null;
  return '/' + raw;
}

// Mirrors server/internal/adapters/httpapi/static.go redirects for SW-cached navigations and old links.
const FORMER_HEADS: Record<string, string> = formerScreenHeads();

export function canonicalPath(filePath: string | null | undefined): string | null {
  const shares = pathParts(filePath);
  const [head] = shares;
  if (Object.hasOwn(FORMER_HEADS, head)) shares[0] = FORMER_HEADS[head];
  if (shares[0] === 'threads' && shares.length === 3 && shares[2] === 'fichiers') shares[2] = 'files';
  const next = '/' + shares.join('/');
  return next === filePath || !filePath ? null : next;
}

export function innerPath(href: string, origin: string): string | null {
  let u;
  try { u = new URL(href); } catch (e) { return null; }
  if (u.origin !== origin) return null;
  if (RESERVED.some((p) => under(u.pathname, p))) return null;
  return u.pathname + u.search + u.hash;
}

const FRAME_PARAM = 'frame';
const FRAME_WINDOW = 'window';

export function isWindowFrame(search: string | null | undefined): boolean {
  return queryPairs(search).includes(`${FRAME_PARAM}=${FRAME_WINDOW}`);
}

function queryPairs(search: string | null | undefined): string[] {
  const s = String(search || '').replace(/^\?/, '');
  return s === '' ? [] : s.split('&');
}

export function threadIdOf(filePath: string | null | undefined): string | null {
  const m = /^\/threads\/(\d+)(?=[/?#]|$)/.exec(String(filePath || ''));
  return m ? m[1] : null;
}

export function windowedPath(filePath: string): string {
  const raw = String(filePath);
  const hashAt = raw.indexOf('#');
  const hash = hashAt === -1 ? '' : raw.slice(hashAt);
  const beforeHash = hashAt === -1 ? raw : raw.slice(0, hashAt);
  const queryAt = beforeHash.indexOf('?');
  const path = queryAt === -1 ? beforeHash : beforeHash.slice(0, queryAt);
  const others = queryPairs(queryAt === -1 ? '' : beforeHash.slice(queryAt + 1))
    .filter((pair) => pair.split('=')[0] !== FRAME_PARAM);
  return `${path}?${[...others, `${FRAME_PARAM}=${FRAME_WINDOW}`].join('&')}${hash}`;
}

export function keepWindowFrame(currentPath: string | null | undefined, currentSearch: string | null | undefined, targetPath: string): string {
  const thread = threadIdOf(targetPath);
  return isWindowFrame(currentSearch) && thread !== null && thread === threadIdOf(currentPath)
    ? windowedPath(targetPath) : targetPath;
}

export function linkOpensIn(filePath: string, currentPath: string, currentSearch: string | null | undefined): 'page' | 'tab' {
  if (!isWindowFrame(currentSearch)) return 'page';
  const thread = threadIdOf(filePath);
  return thread !== null && thread === threadIdOf(currentPath) ? 'page' : 'tab';
}
