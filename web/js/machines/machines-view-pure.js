// @ts-check

import { foldCard, underRoot } from './machines-pure.js';
import { formatDateTime } from '../core/formats-pure.js';

/** A machine of the Machines directory, as \`GET /api/v3/machines\` serves it. @typedef {import('../../../tests/front/types/api.generated.js').Apiv3MachineOverview} DirectoryMachine */
/** A repository of a machine, as the directory serves it. @typedef {import('../../../tests/front/types/api.generated.js').Apiv3MachineRepository} DirectoryRepository */

/**
 * @typedef {object} ToolInstall
 * @property {string} [tool]
 * @property {(string|null)} [version]
 * @property {string} [state]
 * @property {(boolean|null)} [installed]
 *
 * @typedef {object} TrustRootIn
 * @property {string} [state]
 * @property {string} [path]
 * @property {boolean} [trust_new]
 *
 * @typedef {object} RepoLike
 * @property {boolean} [declared]
 * @property {boolean} [checked]
 * @property {string} [state]
 * @property {boolean} [ignored]
 * @property {string} [key]
 * @property {string} [path]
 * @property {string} [name]
 * @property {string[] | null} [tools]
 *
 * @typedef {object} MachineView
 * @property {(string|number)} [id]
 * @property {string} [machine]
 * @property {boolean} [mine]
 * @property {({alive?: boolean}|null)} [connector]
 * @property {boolean} [access_cut]
 * @property {unknown[] | null} [sessions]
 * @property {boolean} [launches_elsewhere]
 * @property {ToolInstall[] | null} [installations]
 * @property {({tools?: ToolInstall[] | null, roots?: TrustRootIn[] | null}|null)} [inventory]
 * @property {RepoLike[] | null} [repositories]
 * @property {string[]} [unread]
 *
 * @typedef {object} PendingActionItem
 * @property {string} id
 * @property {string} kind
 * @property {string | undefined} machine
 * @property {string | undefined} label
 * @property {(string|number)} [machineId]
 * @property {string} [key]
 * @property {(string|null)} [detail]
 * @property {(string|null)} [at]
 * @property {(import('../../../tests/front/types/api.js').MachineChoiceBody|null)} body
 * @property {boolean} enabled
 * @property {(string|null)} reason
 * @property {(string|null)} [root]
 * @property {string[]} [tools]
 *
 * @typedef {object} EnrollmentReq
 * @property {string} [user_code]
 * @property {string} [machine]
 * @property {string} [requested_at]
 *
 * @typedef {object} EnrollmentsDesk
 * @property {({items?: EnrollmentReq[]}|null)} [pending]
 *
 * @typedef {object} SavedElementState
 * @property {string} [value]
 * @property {number} [start]
 * @property {number} [end]
 * @property {boolean} [open]
 * @property {boolean} [hidden]
 *
 * @typedef {object} TypingSkipInput
 * @property {boolean} [tick]
 * @property {boolean} [typing]
 * @property {(number|null)} [waitingSince]
 * @property {number} [now]
 *
 * @typedef {object} SameSkipInput
 * @property {boolean} [tick]
 * @property {boolean} [rendered]
 * @property {boolean} [same]
 * @property {number} [renderedAt]
 * @property {number} [now]
 *
 * @typedef {object} FilterVisibleInput
 * @property {number} [n]
 * @property {string} [query]
 * @property {boolean} [focused]
 * @property {boolean} [wasShown]
 *
 * @typedef {object} ViewState
 * @property {unknown} sel
 * @property {({id: unknown, kind: string}|null)} panel
 * @property {string} query
 * @property {boolean} shown
 */

// Skip rebuild on identical snapshot and defer while typing (bounded in time: 20s poll / 120s with SSE).
const MAX_TYPING_WAIT_MS = 60000;

export const MAX_SAME_AGE_MS = 5 * 60000;

/**
 * Strip top-level now which changes on every server answer.
 * @param {unknown} directory
 * @param {...unknown} rest
 * @returns {string}
 */
export function snapshotOf(directory, ...rest) {
  const d = directory && typeof directory === 'object' ? { ...directory, now: undefined } : directory;
  return JSON.stringify([d, ...rest]);
}

/** @param {unknown} prev @param {unknown} next @returns {boolean} */
export function sameSnapshot(prev, next) {
  return typeof prev === 'string' && typeof next === 'string' && prev === next;
}

/**
 * @param {TypingSkipInput} input
 * @returns {boolean}
 */
export function typingSkip({ tick, typing, waitingSince = null, now = 0 } = {}) {
  if (!tick || !typing) return false;
  return waitingSince == null || now - waitingSince < MAX_TYPING_WAIT_MS;
}

/**
 * @param {SameSkipInput} input
 * @returns {boolean}
 */
export function sameSkip({ tick, rendered, same, renderedAt = 0, now = 0 } = {}) {
  return !!tick && !!rendered && !!same && now - renderedAt < MAX_SAME_AGE_MS;
}

/**
 * @param {{value?: unknown, start?: number, end?: number, open?: unknown, hidden?: unknown} | null | undefined} saved
 * @param {string} kind
 */
/**
 * @param {{value?: unknown, start?: number | null, end?: number | null, open?: unknown, hidden?: unknown} | null | undefined} saved
 * @param {string} kind
 * @returns {{value: string, start: number, end: number} | {open: boolean} | {hidden: boolean} | null}
 */
export function restorable(saved, kind) {
  if (!saved) return null;
  if (kind === 'field' && typeof saved.value === 'string') {
    const n = saved.value.length;
    /** @param {number | null | undefined} x */
    const clamp = (x) => (Number.isInteger(x) ? Math.max(0, Math.min(n, Number(x))) : n);
    return { value: saved.value, start: clamp(saved.start), end: clamp(saved.end) };
  }
  if (kind === 'fold' && typeof saved.open === 'boolean') return { open: saved.open };
  if (kind === 'box' && typeof saved.hidden === 'boolean') return { hidden: saved.hidden };
  return null;
}

const UNREAD_PLACES = Object.freeze({
  tools: ['installations', 'machine_choices'],
  projects: ['installations', 'machine_choices', 'ignored_repositories', 'project_index'],
  sessions: ['open_sessions'],
  state: ['token_activity'],
  folders: ['machine_choices', 'confirmed_roots'],
  accounts: ['tool_accounts', 'account_choices', 'quotas', 'account_aliases'],
  token: ['machine_tokens'],
  identities: ['agent_identities'],
  merged: ['merge_targets'],
});

/** @typedef {keyof typeof UNREAD_PLACES} UnreadPlace */

export const UNREAD_LABELS = Object.freeze({
  tools: 'machines.tools',
  projects: 'machines.repos',
  sessions: 'machines.unread_sessions',
  state: 'machines.unread_state',
  folders: 'machines.folders',
  accounts: 'machines.accounts',
  token: 'machines.unread_token',
  identities: 'machines.unread_identities',
  merged: 'machines.unread_merged',
});

/** @param {...(readonly string[]|null|undefined)} lists
 * @returns {string[]} */
export function unreadParts(...lists) {
  return [...new Set(lists.flatMap((l) => l || []))];
}

/** @param {UnreadPlace} place
 * @param {readonly string[]|null|undefined} parts
 * @returns {boolean} */
export function unreadAt(place, parts) {
  return (parts || []).some((x) => UNREAD_PLACES[place].includes(x));
}

/** @param {readonly string[]} parts
 * @returns {UnreadPlace[]} */
export function unreadPlaces(parts) {
  // Keys of UNREAD_PLACES are typed as strings by Object.keys.
  return /** @type {UnreadPlace[]} */ (Object.keys(UNREAD_PLACES)).filter((p) => unreadAt(p, parts));
}

/** @param {readonly string[]|null|undefined} parts
 * @returns {boolean} */
export function pendingUnread(parts) {
  return unreadAt('tools', parts) || unreadAt('projects', parts) || unreadAt('folders', parts);
}

// Another owner's machine (mine: false) never enters pending: choices are owner-only.
export const PENDING_KINDS = ['enrollment', 'tool', 'root', 'repository'];

/** @param {{mine?: boolean} | null | undefined} p @returns {boolean} */
export const isMine = (p) => !!p && p.mine !== false;

/**
 * Dead connector keeps choices: recorded by server and applied at once, never sent to connector.
 * @param {{connector?: unknown} | null | undefined} p
 */
function gestureState(p) {
  return p && p.connector ? { enabled: true, reason: null } : { enabled: false, reason: 'machines.no_service_tip' };
}

/** @param {{installations?: ToolInstall[] | null, inventory?: {tools?: ToolInstall[] | null} | null} | null | undefined} p */
export function toolStates(p) {
  /** @type {Map<string, {tool: string, version: string | null, state: string}>} */
  const out = new Map();
  for (const i of (p && p.installations) || []) {
    if (i.tool) out.set(i.tool, { tool: i.tool, version: i.version || null, state: i.state || '' });
  }
  for (const o of (p && p.inventory && p.inventory.tools) || []) {
    if (!o.tool) continue;
    const cur = out.get(o.tool);
    const isAbsent = o.installed === false || o.state === 'absent';
    const nextState = o.state === 'removed' ? 'removed' : isAbsent ? 'absent' : (o.state || '');
    if (!cur) out.set(o.tool, { tool: o.tool, version: o.version || null, state: nextState });
    else {
      if (cur.state !== 'absent' && cur.state !== 'removed') cur.state = nextState;
      if (!cur.version) cur.version = o.version || null;
    }
  }
  return [...out.values()];
}

/** @param {{declared?: boolean | null, checked?: boolean | null, state?: string | null, ignored?: boolean | null} | null | undefined} d @returns {boolean} */
export const repoWaits = (d) => !!d && d.declared !== false && !d.checked && d.state !== 'excluded' && !d.ignored;

/** @param {unknown} a @param {unknown} b @returns {number} */
const byText = (a, b) => String(a).localeCompare(String(b), 'fr', { sensitivity: 'base' });

/**
 * @param {MachineView[]|null|undefined} machines
 * @param {unknown} accountsById
 * @param {EnrollmentsDesk|null|undefined} enrollments
 * @param {readonly string[]} [unread]
 */
export function pendingActions(machines, accountsById, enrollments, unread = []) {
  /** @type {PendingActionItem[]} */
  const out = [];
  for (const e of (enrollments && enrollments.pending && enrollments.pending.items) || []) {
    out.push({ id: `enrollment||${e.user_code}`, kind: 'enrollment', machine: e.machine || '', key: e.user_code,
      label: e.machine || e.user_code, detail: e.user_code, at: e.requested_at || null, body: null, enabled: true, reason: null });
  }
  for (const p of machines || []) {
    if (!isMine(p) || (p.connector && p.connector.alive === false)) continue;
    const g = gestureState(p);
    const parts = unreadParts(unread, p.unread);
    const base = { machineId: p.id, machine: p.machine, enabled: g.enabled, reason: g.reason };
    const roots = ((p.inventory && p.inventory.roots) || []).filter((r) => r && r.state === 'confirmed').map((r) => r.path);
    for (const d of p.repositories || []) {
      if (!repoWaits(d) || unreadAt('projects', parts)) continue;
      out.push({ ...base, id: `repository|${p.machine}|${d.key}`, kind: 'repository', key: d.key, label: d.name || d.key,
        detail: d.path || d.key, tools: d.tools || [],
        root: underRoot(d.key || d.path, roots),
        // API always sends a repository key; typing keeps it optional for old rows.
        body: { kind: 'repository', key: /** @type {string} */ (d.key) } });
    }
    for (const o of toolStates(p)) {
      if (o.state !== 'detected' || unreadAt('tools', parts)) continue;
      out.push({ ...base, id: `tool|${p.machine}|${o.tool}`, kind: 'tool', key: o.tool, label: o.tool,
        detail: o.version, body: { kind: 'tool', key: o.tool } });
    }
    for (const r of (p.inventory && p.inventory.roots) || []) {
      if (!r || r.state !== 'detected' || unreadAt('folders', parts)) continue;
      out.push({ ...base, id: `root|${p.machine}|${r.path}`, kind: 'root', key: r.path, label: r.path, detail: null,
        // API always sends a root path; typing keeps it optional for old rows.
        body: { kind: 'root', key: /** @type {string} */ (r.path) } });
    }
  }
  /** @param {string} k @returns {number} */
  const rank = (k) => PENDING_KINDS.indexOf(k);
  return out.sort((a, b) => (rank(a.kind) - rank(b.kind)) || byText(a.machine, b.machine) || byText(a.label, b.label));
}

/** @param {{id: string}[] | null | undefined} list @param {string} id */
export function focusAfter(list, id) {
  const l = list || [];
  const i = l.findIndex((x) => x.id === id);
  if (i < 0) return null;
  if (i + 1 < l.length) return l[i + 1].id;
  return i > 0 ? l[i - 1].id : null;
}

const FILTER_FROM = 8;

/**
 * @param {{access_cut?: boolean, sessions?: Array<unknown> | null, connector?: {alive?: boolean} | null} | null | undefined} p
 * @returns {string}
 */
export function machineHealth(p) {
  const c = p && p.connector;
  if (p && p.access_cut) return 'cut';
  if (c) return c.alive ? 'live' : 'away';
  return p && (p.sessions || []).length ? 'no_service' : 'declared_only';
}

/**
 * @param {{id?: string | number, mine?: boolean, launches_elsewhere?: unknown} | null | undefined} p
 * @param {Array<{id?: string | number, mine?: boolean}> | null | undefined} machines
 * @returns {boolean | null}
 */
export function launchesElsewhere(p, machines) {
  if (!p || typeof p.launches_elsewhere !== 'boolean') return null;
  return (machines || []).some((m) => m.id !== p.id && isMine(m)) ? p.launches_elsewhere : null;
}

/**
 * @template T
 * @param {T[] | null | undefined} items
 * @param {string} query
 * @param {(x: T) => Array<string | null | undefined>} fields
 * @returns {T[]}
 */
export function filterItems(items, query, fields) {
  const q = foldCard(query).trim();
  if (!q) return items || [];
  return (items || []).filter((x) => fields(x).filter(Boolean).some((v) => foldCard(v).includes(q)));
}

// Once shown, stays while holding a query or focus so it does not vanish between refreshes.
export function filterVisible({ n = 0, query = '', focused = false, wasShown = false } = {}) {
  return n >= FILTER_FROM || (wasShown && (String(query).trim() !== '' || focused));
}

/**
 * @typedef {object} OwnerlessScopeIn
 * @property {string} name
 * @property {string} kind
 * @property {string} [started_at]
 * @property {number} [memory_bytes]
 * @property {number} processes
 * @property {string} main_process
 */

/**
 * @param {({state: string, items?: (OwnerlessScopeIn[]|null)}|null)} [scopes]
 * @param {string|null} [declaredAt]
 */
export function scopesView(scopes, declaredAt) {
  if (!scopes) return null;
  if (scopes.state !== 'ok') {
    const notice = scopes.state === 'not_applicable' ? 'machines.scopes_not_applicable' : 'machines.scopes_unreadable';
    return { notice, items: [], readAt: null };
  }
  const items = (scopes.items || []).map((s) => ({
    name: s.name,
    kindKey: s.kind === 'shared' ? 'machines.scope_shared' : 'machines.scope_leftover',
    startedAt: s.started_at || null,
    memory: s.memory_bytes ?? null,
    processes: s.processes,
    mainProcess: s.main_process,
    command: `systemctl --user status ${s.name}.scope`,
  }));
  const read = new Date(declaredAt || '');
  return { notice: null, items, readAt: Number.isNaN(read.getTime()) ? null : formatDateTime(read) };
}
