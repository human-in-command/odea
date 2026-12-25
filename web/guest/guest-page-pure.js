// @ts-check
// Follow server `allowed` capabilities when present; fall back to `permissions` matrix
// or show one notice and block calls beyond /me (#1741).

export const KNOWN_RIGHTS = ['read_write', 'read_only', 'write_only', 'read_ask'];

const CAPABILITIES = {
  read_write: ['read', 'write', 'ask', 'deposit a document', 'wait'],
  read_only: ['read', 'wait'],
  write_only: ['write', 'ask', 'deposit a document'],
  read_ask: ['read', 'ask', 'wait'],
};

const ROUTES = {
  read: ['GET /thread', 'GET /documents/{id}'],
  wait: ['GET /wait'],
  write: ['POST /messages'],
  ask: ['POST /ask'],
  'deposit a document': ['POST /documents'],
};

const ALWAYS = ['GET /me', 'POST /activate'];

/**
 * @param {string} method
 * @param {string} path
 * @returns {string}
 */
export function routeKey(method, path) {
  const bare = path.split('?')[0].replace(/\/documents\/[^/]+$/, '/documents/{id}');
  return `${method.toUpperCase()} ${bare}`;
}

/**
 * @param {string[]} calls
 * @param {string} method
 * @param {string} path
 * @returns {boolean}
 */
export function callAllowed(calls, method, path) {
  return calls.includes(routeKey(method, path));
}

// `closed` stays undefined until a thread response sets it (write-only learns it on thread_closed).
/**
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

  // Before /gateway/me answers, stay silent instead of showing an unknown-rights notice.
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
