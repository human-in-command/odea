/*
 * Odea v2 — the user's interface, paths-pure.js:
 * screens as real paths (`/`, `/threads/118`, `/sessions/machine/x`), plus the `#` fragment.
 * Pure logic, tested by tests/front/core/screen-route-paths.test.mjs: neither DOM nor network. The server
 * returns the page for any path outside the reserved prefixes (chemins.py, RESERVES); this
 * module copies them so as to never intercept a link to the API, `/v2` or a static file.
 */

// @ts-check

import { formerScreenHeads } from '../shell/screens-pure.js';

const RESERVED = ['/api', '/v2', '/static', '/docs', '/redoc', '/openapi.json', '/sw.js',
  '/favicon.ico', '/guest', '/passerelle', '/gateway', '/healthz', '/readyz', '/metrics'];

/** @param {string} filePath @param {string} p @returns {boolean} */
const under = (filePath, p) => filePath === p || filePath.startsWith(p + '/');

/**
 * The segments of a screen path: `/threads/118` → ['fils', '118']; `/` → [''].
 * @param {string|null|undefined} filePath
 * @returns {string[]}
 */
export function pathParts(filePath) {
  return String(filePath || '/').replace(/^\/+/, '').split('/');
}

/**
 * An old `#fils/118` link → `/threads/118`. The invitation link keeps its fragment
 * (`#invitation=<code>`: the code never goes to the server nor into its logs) → null, like
 * an empty fragment; same for a message anchor `#m<id>`: a fragment, not an old path.
 * @param {string|null|undefined} hash
 * @returns {string|null}
 */
export function pathFromHash(hash) {
  const raw = String(hash || '').replace(/^#/, '');
  if (!raw || /^invitation(?:=|$)/.test(raw) || /^m\d+$/.test(raw)) return null;
  return '/' + raw;
}

// Former screen addresses, first segment -> current one ('' is the home): the French ones,
// and the addresses a screen had before it was renamed or merged into another. The server
// redirects the same list (static_files.py); this copy covers what never reaches it: a
// navigation answered by the service worker, a link written in an old message.
/** @type {Record<string, string>} */
const FORMER_HEADS = formerScreenHeads();

/**
 * The current form of a former screen path, or null if there is nothing to rewrite.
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
 * The screen path of a clicked link (absolute `href`), to follow without reloading the page;
 * null for another origin or a reserved prefix.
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

// The thread window: the same thread page in a small window of its own, told apart by the
// `frame` parameter of its address (`/threads/118?frame=window`), so that a reload keeps it.
// Its only value is `window`; any other value, or none, is the main page.
const FRAME_PARAM = 'frame';
const FRAME_WINDOW = 'window';

/**
 * Whether a query string carries the thread-window frame.
 * @param {string|null|undefined} search the query string, with or without its `?`
 * @returns {boolean}
 */
export function isWindowFrame(search) {
  return queryPairs(search).includes(`${FRAME_PARAM}=${FRAME_WINDOW}`);
}

/**
 * The `key=value` pairs of a query string, as written (no decoding: the frame is a plain word).
 * @param {string|null|undefined} search the query string, with or without its `?`
 * @returns {string[]}
 */
function queryPairs(search) {
  const s = String(search || '').replace(/^\?/, '');
  return s === '' ? [] : s.split('&');
}

/**
 * The thread id of a thread path (`/threads/118`, `/threads/118/doc/d3`, `/threads/118#m4`), or
 * null for any other path (`/threads`, `/threadsx/1`, `/threads/abc`).
 * @param {string|null|undefined} filePath
 * @returns {string|null}
 */
export function threadIdOf(filePath) {
  const m = /^\/threads\/(\d+)(?=[/?#]|$)/.exec(String(filePath || ''));
  return m ? m[1] : null;
}

/**
 * A path with the thread-window frame in its address; its other query parameters and its
 * fragment are kept.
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
 * A navigation inside a thread window stays framed only when it goes to the window's own
 * thread; any other target is returned as it is (navigate() opens it in a tab instead).
 * @param {string|null|undefined} currentPath the path of the page navigating
 * @param {string|null|undefined} currentSearch the query string of the page navigating
 * @param {string} targetPath
 * @returns {string}
 */
export function keepWindowFrame(currentPath, currentSearch, targetPath) {
  const thread = threadIdOf(targetPath);
  return isWindowFrame(currentSearch) && thread !== null && thread === threadIdOf(currentPath)
    ? windowedPath(targetPath) : targetPath;
}

/**
 * Where a link clicked on the page opens: `page` (this page, as before) or `tab` (a new tab).
 * A thread window keeps the links to its own thread; a link to any other screen, or to another
 * thread, opens in a new tab, never inside the small window.
 * @param {string} filePath the link's screen path
 * @param {string} currentPath the page's path
 * @param {string|null|undefined} currentSearch the page's query string
 * @returns {'page'|'tab'}
 */
export function linkOpensIn(filePath, currentPath, currentSearch) {
  if (!isWindowFrame(currentSearch)) return 'page';
  const thread = threadIdOf(filePath);
  return thread !== null && thread === threadIdOf(currentPath) ? 'page' : 'tab';
}
