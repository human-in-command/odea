/*
 * Odea v2 — the user's interface, machines-view-pure.js:
 * the view logic of the "Machines" screen (GH #3): when the beat
 * tick may skip a rebuild, and the view state kept from one rebuild to the next.
 *
 * Also what awaits a decision, the state of a machine and the project filter. What the board
 * itself says is in machines-board-pure.js.
 *
 * Pure logic (neither DOM nor network; imports only machines-pure.js and the date formats): unit
 * tests in tests/front/machines/machines-view.test.mjs.
 */

// @ts-check

import { foldCard, underRoot } from './machines-pure.js';
import { formatDateTime } from '../core/formats-pure.js';

/** A machine of the Machines directory, as \`GET /api/v3/machines\` serves it. @typedef {import('../../../tests/front/types/api.generated.js').Apiv3MachineOverview} DirectoryMachine */
/** A repository of a machine, as the directory serves it. @typedef {import('../../../tests/front/types/api.generated.js').Apiv3MachineRepository} DirectoryRepository */

/**
 * Type contracts for the Machines screen view.
 */
/**
 * @typedef {object} ToolInstall
 * @property {string} [tool]
 * @property {(string|null)} [version]
 * @property {string} [state]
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

// -- the view's beat
// ---------------------------------------------------------------------------------
//
// `loadMachineScreen` rebuilt the whole view on every beat: open folds closed again, the
// keyboard focus fell back to the page, and a field being typed in was wiped. Two rules: a
// beat whose answer is identical does not rebuild, and a beat that comes while the user types
// in a filter of the view waits. Both waits are bounded in time, not in beats: the beat is
// 20 s (POLL_MS) without the event stream and 120 s with it (six times slower).

/** How long a beat waits for the user typing in a filter: 60 s (3 beats of 20 s, 1 of 120 s). */
const MAX_TYPING_WAIT_MS = 60000;

/** How long an unchanged view stays as drawn before a rebuild anyway (relative times). */
export const MAX_SAME_AGE_MS = 5 * 60000;

/**
 * The comparable form of what a tick read: `parts` serialized, without the server clock
 * (`now`, top level of the directory) that changes on every answer.
 */
/**
 * @param {unknown} directory
 * @param {...unknown} rest
 * @returns {string}
 */
export function snapshotOf(directory, ...rest) {
  const d = directory && typeof directory === 'object' ? { ...directory, now: undefined } : directory;
  return JSON.stringify([d, ...rest]);
}

/** Whether two snapshots are the same (an absent one is never the same). */
/** @param {unknown} prev @param {unknown} next @returns {boolean} */
export function sameSnapshot(prev, next) {
  return typeof prev === 'string' && typeof next === 'string' && prev === next;
}

/**
 * Before reading: whether a beat waits because the user types in a filter of the view.
 * `tick`: the call comes from the beat (not from the user nor an action); `typing`: a
 * non-empty filter has the focus; `waitingSince`: when the first beat of this wait was
 * skipped (null: none yet); `now`: the clock (ms).
 * @param {TypingSkipInput} input
 * @returns {boolean}
 */
export function typingSkip({ tick, typing, waitingSince = null, now = 0 } = {}) {
  if (!tick || !typing) return false;
  return waitingSince == null || now - waitingSince < MAX_TYPING_WAIT_MS;
}

/**
 * After reading: whether a beat leaves the view as it is. `rendered`: the view is drawn;
 * `same`: the snapshot did not change; `renderedAt`: when it was last drawn (ms).
 * @param {SameSkipInput} input
 * @returns {boolean}
 */
export function sameSkip({ tick, rendered, same, renderedAt = 0, now = 0 } = {}) {
  return !!tick && !!rendered && !!same && now - renderedAt < MAX_SAME_AGE_MS;
}

// -- the view state across a rebuild
// ---------------------------------------------------------------
//
// Before a rebuild the view records, per stable key, what the user changed: the value and
// caret of a field, the `open` of a fold, the `hidden` of a confirmation box; and which key
// had the focus. After it, the same keys get them back. Elements without a key are not kept.

/**
 * The state to put back on a rebuilt element, from what was recorded under its key.
 * `saved`: `{value, start, end, open, hidden}` (any of them, `start` and `end` may be null);
 * `kind`: 'field', 'fold' or 'box'. Returns only what applies to that kind; null when there is nothing to restore.
 */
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

// -- what could not be read
// ---------------------------------------------------------------------------------
//
// The server names in `unread` the parts it could not read: they are empty in its answer,
// which says nothing about what they hold. A place of the screen built from one of them
// says so in place of an absence.

/** Per place of the screen, the parts it is built from. */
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

/** The words of each place, as translation keys. */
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

/** The parts named by any of the answers, without repeats.
 * @param {...(readonly string[]|null|undefined)} lists
 * @returns {string[]} */
export function unreadParts(...lists) {
  return [...new Set(lists.flatMap((l) => l || []))];
}

/** Whether a place of the screen is built from a part that could not be read.
 * @param {UnreadPlace} place
 * @param {readonly string[]|null|undefined} parts
 * @returns {boolean} */
export function unreadAt(place, parts) {
  return (parts || []).some((x) => UNREAD_PLACES[place].includes(x));
}

/** The places of the screen that miss a part, in the order of UNREAD_PLACES.
 * @param {readonly string[]} parts
 * @returns {UnreadPlace[]} */
export function unreadPlaces(parts) {
  // The keys of UNREAD_PLACES are the places, typed as strings by Object.keys.
  return /** @type {UnreadPlace[]} */ (Object.keys(UNREAD_PLACES)).filter((p) => unreadAt(p, parts));
}

/** Whether decisions may be missing from the pending list.
 * @param {readonly string[]|null|undefined} parts
 * @returns {boolean} */
export function pendingUnread(parts) {
  return unreadAt('tools', parts) || unreadAt('projects', parts) || unreadAt('folders', parts);
}

// -- what awaits a decision (GH #3)
// -------------------------------------------------------------------------------
//
// What awaits a decision on the user's own machines, in one flat list: enrollments (platform
// administrator only, the one line across owners), tools to confirm, roots to confirm, and
// projects to approve. Tool accounts are auto-confirmed on first declaration and no longer
// require confirmation here. One source for the pending box at the top of the screen and the
// per-machine pending badge. A machine of someone else (`mine: false`, which only the platform
// administrator sees) never enters it: inventory choices are accepted from the owner only.
// A server that does not say `mine` lists only the caller's machines: absent counts as mine.

/** The order of the kinds: the many projects of a new machine do not push the rest down. */
export const PENDING_KINDS = ['enrollment', 'tool', 'root', 'repository'];

/** Whether the machine is the caller's (absent `mine`: yes). */
/** @param {{mine?: boolean} | null | undefined} p @returns {boolean} */
export const isMine = (p) => !!p && p.mine !== false;

/**
 * Whether the gestures of a machine are possible: not without a connector (nothing then
 * declares the inventory); a connector that no longer answers keeps them, since a choice is
 * recorded by the server and applies at once (it is never sent to the connector).
 * `{enabled, reason}`: `reason` is a translation key, null when enabled.
 */
/** @param {{connector?: unknown} | null | undefined} p */
function gestureState(p) {
  return p && p.connector ? { enabled: true, reason: null } : { enabled: false, reason: 'machines.no_service_tip' };
}

/**
 * The state of each tool of a machine: an installation declared by the connector, overridden
 * by the owner's choice in the inventory unless the installation is gone (`absent`); the same
 * rule as the Tools column.
 */
/** @param {{installations?: ToolInstall[] | null, inventory?: {tools?: ToolInstall[] | null} | null} | null | undefined} p */
export function toolStates(p) {
  /** @type {Map<string, {tool: string, version: string | null, state: string}>} */
  const out = new Map();
  // A line without its tool names nothing: it is not a tool.
  for (const i of (p && p.installations) || []) {
    if (i.tool) out.set(i.tool, { tool: i.tool, version: i.version || null, state: i.state || '' });
  }
  for (const o of (p && p.inventory && p.inventory.tools) || []) {
    if (!o.tool) continue;
    const cur = out.get(o.tool);
    if (!cur) out.set(o.tool, { tool: o.tool, version: o.version || null, state: o.state || '' });
    else {
      if (cur.state !== 'absent') cur.state = o.state || '';
      if (!cur.version) cur.version = o.version || null;
    }
  }
  return [...out.values()];
}

/**
 * Whether a project of a machine waits for a choice: declared, and neither approved, nor
 * unticked by its owner (that is a choice), nor ignored.
 */
/** @param {{declared?: boolean | null, checked?: boolean | null, state?: string | null, ignored?: boolean | null} | null | undefined} d @returns {boolean} */
export const repoWaits = (d) => !!d && d.declared !== false && !d.checked && d.state !== 'excluded' && !d.ignored;

/** @param {unknown} a @param {unknown} b @returns {number} */
const byText = (a, b) => String(a).localeCompare(String(b), 'fr', { sensitivity: 'base' });

/**
 * The flat list of what awaits a decision. `machines`: `GET /api/v3/machines` `machines`;
 * `accountsById`: Map id -> tool account; `enrollments`: the enrollment desk (`pending.items`)
 * or null. Each item: `{id, kind, machine, key, label, detail, body, enabled, reason}` plus,
 * for a project, `root` (the confirmed root it sits under, or null);
 * `body`: what `POST /api/v3/ui/machines/choices` receives to confirm it (null for an
 * enrollment, which is examined, never decided in one click). `unread`: the parts the
 * directory could not read for every machine; a decision that depends on an unread part
 * is not offered, since its state is unknown.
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
        // The API always sends a repository key; the typing keeps it optional for old rows.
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
        // The API always sends a root path; the typing keeps it optional for old rows.
        body: { kind: 'root', key: /** @type {string} */ (r.path) } });
    }
  }
  /** @param {string} k @returns {number} */
  const rank = (k) => PENDING_KINDS.indexOf(k);
  return out.sort((a, b) => (rank(a.kind) - rank(b.kind)) || byText(a.machine, b.machine) || byText(a.label, b.label));
}

/**
 * Where the focus goes once the line `id` is decided and the view reread: the line that
 * follows it in the list read before the action, else the one before, else null (the
 * title). `list`: the list before the action.
 */
/** @param {{id: string}[] | null | undefined} list @param {string} id */
export function focusAfter(list, id) {
  const l = list || [];
  const i = l.findIndex((x) => x.id === id);
  if (i < 0) return null;
  if (i + 1 < l.length) return l[i + 1].id;
  return i > 0 ? l[i - 1].id : null;
}

// -- one machine
// ---------------------------------------------------------------------------------

/** From how many items (unfiltered) a list gets its filter. */
const FILTER_FROM = 8;

/**
 * The state of a machine's connector: 'cut' (no token left: it can no longer call Odea),
 * 'live', 'away' (it no longer answers: switched off, most often), 'no_service' (sessions
 * but no connector), 'declared_only' (neither).
 */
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
 * Whether the agents of machine `p` may launch sessions on its owner's other machines, as
 * a box to check: true or false; null when there is nothing to decide (another owner's
 * machine, or no other machine among `machines` to launch on).
 */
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
 * The items whose texts (`fields(item)`: strings) contain the query, accents and case
 * ignored; an empty query keeps them all.
 */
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

/**
 * Whether a list shows its filter: from FILTER_FROM items (unfiltered); once shown, it stays
 * while it holds a query or the focus, so that it does not vanish under the user's hands when
 * the list goes from 8 to 7 between two refreshes.
 */
export function filterVisible({ n = 0, query = '', focused = false, wasShown = false } = {}) {
  return n >= FILTER_FROM || (wasShown && (String(query).trim() !== '' || focused));
}


// -- the scopes no living session owns -------------------------------------------------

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
 * What the machine's diagnostic says of its ownerless scopes: null when its connector does
 * not declare them; `notice` (a text key) when there is nothing to count. Each line carries
 * the command that inspects the scope: nothing is stopped from the screen. `readAt` is when
 * the list was last declared, null when unknown.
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
