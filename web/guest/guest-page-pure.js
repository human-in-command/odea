// @ts-check
// What the guest page shows and what it may call, from the guest's rights. DOM-free.
// The server gives `permissions` (one of four closed modes) and, on the answers that carry
// it, `allowed` (the capabilities of the mode). When `allowed` is there it is followed; a
// known mode without it uses the matrix below; an unknown mode with nothing to follow shows
// one sentence and calls nothing beyond the access metadata (#1741).

export const KNOWN_RIGHTS = ['read_write', 'read_only', 'write_only', 'read_ask'];

/** The capabilities of each known mode (section 7 of the guest API guide). */
const CAPABILITIES = {
  read_write: ['read', 'write', 'ask', 'deposit a document', 'wait'],
  read_only: ['read', 'wait'],
  write_only: ['write', 'ask', 'deposit a document'],
  read_ask: ['read', 'ask', 'wait'],
};

/** The routes a capability opens, as "METHOD /path"; an identifier is written {id}. */
const ROUTES = {
  read: ['GET /thread', 'GET /documents/{id}'],
  wait: ['GET /wait'],
  write: ['POST /messages'],
  ask: ['POST /ask'],
  'deposit a document': ['POST /documents'],
};

/** Open in every mode: the access metadata, and the activation of the code. */
const ALWAYS = ['GET /me', 'POST /activate'];

/**
 * The route key of a call: the method, then the path without its query, with a document
 * identifier written {id}.
 * @param {string} method
 * @param {string} path
 * @returns {string}
 */
export function routeKey(method, path) {
  const bare = path.split('?')[0].replace(/\/documents\/[^/]+$/, '/documents/{id}');
  return `${method.toUpperCase()} ${bare}`;
}

/**
 * Whether a call may be made with these routes.
 * @param {string[]} calls
 * @param {string} method
 * @param {string} path
 * @returns {boolean}
 */
export function callAllowed(calls, method, path) {
  return calls.includes(routeKey(method, path));
}

/**
 * What the page shows, from the rights it knows.
 * `closed` is undefined until a thread answer says it (after a reload, a write-only access
 * learns it at its first refused send, `thread_closed`).
 * @param {{ permissions?: string, allowed?: string[] | null, closed?: boolean }} [rights]
 */
export function guestPageView(rights = {}) {
  const known = KNOWN_RIGHTS.includes(rights.permissions || '');
  const followAllowed = Array.isArray(rights.allowed);
  const caps = followAllowed ? rights.allowed.map(String)
    : known ? CAPABILITIES[/** @type {keyof typeof CAPABILITIES} */ (rights.permissions)] : [];
  const has = (/** @type {string} */ c) => caps.includes(c);
  const read = has('read');
  const write = has('write');
  const deposit = has('deposit a document');
  const ask = has('ask');
  const wait = read && has('wait');
  const closed = rights.closed === true;

  /** @type {string[]} */
  const calls = [...ALWAYS];
  for (const c of caps) {
    for (const route of ROUTES[/** @type {keyof typeof ROUTES} */ (c)] || []) {
      if (!calls.includes(route)) calls.push(route);
    }
  }

  // Rights not read yet (before /gateway/me answers): nothing to say about the link.
  const pending = !followAllowed && !rights.permissions;
  let notice = '';
  if (pending) notice = '';
  else if (!read && !write && !deposit && !ask) notice = 'guest.notice_unknown';
  else if (!read && (write || deposit)) notice = 'guest.notice_write_only';
  else if (read && !write && !deposit) notice = ask ? 'guest.notice_read_ask' : 'guest.notice_read_only';

  /** @type {string[]} */
  const helpKeys = [];
  if (read) helpKeys.push('guest.help_can_read');
  if (write) helpKeys.push('guest.help_can_write');
  if (deposit) helpKeys.push('guest.help_can_deposit');
  if (ask) helpKeys.push('guest.help_can_ask');

  return {
    read,
    wait,
    write,
    deposit,
    ask,
    // Writing controls are shown by their right and disabled on a closed thread.
    writeEnabled: write && !closed,
    depositEnabled: deposit && !closed,
    askEnabled: ask && !closed,
    closed,
    pending,
    notice,
    helpKeys,
    calls,
  };
}
