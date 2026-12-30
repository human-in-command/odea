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
  read: ['GET /thread', 'GET /documents/{id}', 'GET /attachments/{id}'],
  wait: ['GET /wait'],
  write: ['POST /messages'],
  ask: ['POST /ask'],
  'deposit a document': ['POST /documents'],
};

const ALWAYS = ['GET /me', 'POST /activate'];

export function routeKey(method: string, path: string): string {
  const bare = path.split('?')[0].replace(/\/(documents|attachments)\/[^/]+$/, '/$1/{id}');
  return `${method.toUpperCase()} ${bare}`;
}

export function callAllowed(calls: string[], method: string, path: string): boolean {
  return calls.includes(routeKey(method, path));
}

// The closed events of a system line a guest reads, each with its sentence in the catalogue (#1817).
export type GuestEvent = 'joined' | 'left' | 'closed' | 'reopened';

const EVENT_KEYS: Record<GuestEvent, string> = {
  joined: 'guest.event_joined',
  left: 'guest.event_left',
  closed: 'guest.event_closed',
  reopened: 'guest.event_reopened',
};

// The catalogue key of a line's sentence, or '' when the line is read as its own content.
export function systemLineKey(event: string | undefined): string {
  return event !== undefined && Object.hasOwn(EVENT_KEYS, event) ? EVENT_KEYS[event as GuestEvent] : '';
}

export type GuestAttachment = { id: number; name?: string; content_type: string; image: boolean };

export function attachmentShown(file: GuestAttachment): 'image' | 'download' {
  return file.image ? 'image' : 'download';
}

export type GuestRights = {
  permissions?: string;
  allowed?: string[] | null;
  closed?: boolean;
};

// `closed` stays undefined until a thread response sets it (write-only learns it on thread_closed).
export function guestPageView(rights: GuestRights = {}) {
  const known = KNOWN_RIGHTS.includes(rights.permissions || '');
  const followAllowed = Array.isArray(rights.allowed);
  const caps = followAllowed ? (rights.allowed as string[]).map(String)
    : known ? CAPABILITIES[rights.permissions as keyof typeof CAPABILITIES] : [];
  const has = (c: string) => caps.includes(c);
  const read = has('read');
  const write = has('write');
  const deposit = has('deposit a document');
  const ask = has('ask');
  const wait = read && has('wait');
  const closed = rights.closed === true;

  const calls: string[] = [...ALWAYS];
  for (const c of caps) {
    for (const route of ROUTES[c as keyof typeof ROUTES] || []) {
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

  const helpKeys: string[] = [];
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
