// @ts-check

import { formerScreenHeads } from '../shell/screens-pure.js';

const RESERVED = ['/api', '/v2', '/static', '/docs', '/redoc', '/openapi.json', '/sw.js',
  '/favicon.ico', '/guest', '/passerelle', '/gateway', '/healthz', '/readyz', '/metrics'];

/** @param {string} filePath @param {string} p @returns {boolean} */
const under = (filePath, p) => filePath === p || filePath.startsWith(p + '/');

/**
 * @param {string|null|undefined} filePath
 * @returns {string[]}
 */
export function pathParts(filePath) {
  return String(filePath || '/').replace(/^\/+/, '').split('/');
}

// #invitation=<code> stays client-side so the code never hits server logs.
/**
 * @param {string|null|undefined} hash
 * @returns {string|null}
 */
export function pathFromHash(hash) {
  const raw = String(hash || '').replace(/^#/, '');
  if (!raw || /^invitation(?:=|$)/.test(raw) || /^m\d+$/.test(raw)) return null;
  return '/' + raw;
}

// Mirrors server/internal/adapters/httpapi/static.go redirects for SW-cached navigations and old links.
/** @type {Record<string, string>} */
const FORMER_HEADS = formerScreenHeads();

/**
 * @param {string|null|undefined} filePath
 * @returns {string|null}
 */
export function canonicalPath(filePath) {
  const shares = pathParts(filePath);
  const [head] = shares;
  if (Object.hasOwn(FORMER_HEADS, head)) shares[0] = FORMER_HEADS[head];
  if (shares[0] === 'threads' && shares.length === 3 && shares[2] === 'fichiers') shares[2] = 'files';
  const next = '/' + shares.join('/');
  return next === filePath || !filePath ? null : next;
}

/**
 * @param {string} href
 * @param {string} origin
 * @returns {string|null}
 */
export function innerPath(href, origin) {
  let u;
  try { u = new URL(href); } catch (e) { return null; }
  if (u.origin !== origin) return null;
  if (RESERVED.some((p) => under(u.pathname, p))) return null;
  return u.pathname + u.search + u.hash;
}

const FRAME_PARAM = 'frame';
const FRAME_WINDOW = 'window';

/**
 * @param {string|null|undefined} search
 * @returns {boolean}
 */
export function isWindowFrame(search) {
  return queryPairs(search).includes(`${FRAME_PARAM}=${FRAME_WINDOW}`);
}

/**
 * @param {string|null|undefined} search
 * @returns {string[]}
 */
function queryPairs(search) {
  const s = String(search || '').replace(/^\?/, '');
  return s === '' ? [] : s.split('&');
}

/**
 * @param {string|null|undefined} filePath
 * @returns {string|null}
 */
export function threadIdOf(filePath) {
  const m = /^\/threads\/(\d+)(?=[/?#]|$)/.exec(String(filePath || ''));
  return m ? m[1] : null;
}

/**
 * @param {string} filePath
 * @returns {string}
 */
export function windowedPath(filePath) {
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

/**
 * @param {string|null|undefined} currentPath
 * @param {string|null|undefined} currentSearch
 * @param {string} targetPath
 * @returns {string}
 */
export function keepWindowFrame(currentPath, currentSearch, targetPath) {
  const thread = threadIdOf(targetPath);
  return isWindowFrame(currentSearch) && thread !== null && thread === threadIdOf(currentPath)
    ? windowedPath(targetPath) : targetPath;
}

/**
 * @param {string} filePath
 * @param {string} currentPath
 * @param {string|null|undefined} currentSearch
 * @returns {'page'|'tab'}
 */
export function linkOpensIn(filePath, currentPath, currentSearch) {
  if (!isWindowFrame(currentSearch)) return 'page';
  const thread = threadIdOf(filePath);
  return thread !== null && thread === threadIdOf(currentPath) ? 'page' : 'tab';
}
