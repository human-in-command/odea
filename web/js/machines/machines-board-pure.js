/*
 * Odea v2 — the user's interface, machines-board-pure.js:
 * what the board of the Machines screen says (GH #3): one column per machine, one row per
 * tool, right or project, and in each cell what the machine answers. What a tool can do:
 * tool-sheet-pure.js.
 *
 * Pure logic (neither DOM nor network): unit tests in tests/front/machines/machines-board.test.mjs.
 */

// @ts-check

import { isMine, launchesElsewhere, machineHealth, repoWaits, unreadAt, unreadParts } from './machines-view-pure.js';

/**
 * Type contracts for the board of the Machines screen.
 */
/**
 * @typedef {object} BoardRepo
 * @property {boolean} [ignored]
 * @property {boolean} [checked]
 * @property {string | null} [name]
 * @property {string | null} [key]
 * @property {string | null} [path]
 *
 * @typedef {import('./machines-inventory-types.js').InvMachine} BoardHost
 *
 * @typedef {import('../../../tests/front/types/api.generated.js').MachinesMachineRecordJSON} BoardToken
 *
 * @typedef {object} BoardCardIn
 * @property {(BoardHost|null)} [host]
 * @property {(BoardToken|null)} [token]
 *
 * @typedef {object} BoardColumn
 * @property {(string|number)} id
 * @property {string | null} [name]
 * @property {(BoardHost|null)} [host]
 * @property {(BoardToken|null)} token
 * @property {boolean} mine
 * @property {(string|null)} owner
 * @property {string} health
 * @property {string[]} unread
 *
 * @typedef {object} MachineTrustRoot
 * @property {string | null} [state]
 * @property {boolean | null} [trust_new]
 * @property {string | null} [path]
 *
 * @typedef {object} MachineTrust
 * @property {string} state
 * @property {MachineTrustRoot[]} roots
 * @property {string[]} trusted
 *
 * @typedef {object} BoardToolEntry
 * @property {string} [etat]
 * @property {string} [outil]
 * @property {string | null} [version]
 * @property {boolean} [deprecie]
 * @property {(string|number|null)} [account]
 *
 * @typedef {object} BoardToolCell
 * @property {string} state
 * @property {(string|null)} [version]
 * @property {boolean} fixed
 * @property {(string|number|null)} [account]
 *
 * @typedef {object} BoardToolRow
 * @property {string} tool
 * @property {boolean} deprecated
 * @property {Map<(string|number), BoardToolCell>} cells
 *
 * @typedef {object} BoardProjectCell
 * @property {string} state
 * @property {BoardRepo[]} repos
 *
 * @typedef {object} BoardProjectRow
 * @property {string} key
 * @property {string | null} [name]
 * @property {Map<(string|number), BoardProjectCell>} cells
 *
 * @typedef {object} PendingItemIn
 * @property {string} [id]
 * @property {string} [kind]
 * @property {string} [key]
 * @property {string} [label]
 * @property {(string|number)} [machineId]
 *
 * @typedef {object} PendingRow
 * @property {string} [id]
 * @property {string} [kind]
 * @property {string} [key]
 * @property {string} [label]
 * @property {(string|number)} [machineId]
 * @property {Map<(string|number), PendingItemIn>} items
 * @property {(PendingItemIn|null)} enrollment
 *
 * @typedef {object} BoardSession
 * @property {({tool?: string | null}|null)} [declaration]
 * @property {string | null} [agent_type]
 * @property {string | null} [state]
 * @property {string} [repo]
 * @property {Record<string, unknown> | null} [capabilities]
 */

/**
 * @param {unknown} a
 * @param {unknown} b
 * @returns {number}
 */
const byText = (a, b) => String(a).localeCompare(String(b), 'fr', { sensitivity: 'base' });

// -- the columns
// ---------------------------------------------------------------------------------

/**
 * The columns, from `machinesSheet().cards`: the caller's machines first, in the order
 * served, then each other owner's, by owner. `{id, name, host, token, mine, owner, health}`;
 * `host` is null for a machine only the administration knows. `unread`: the parts unread
 * for every machine, joined to those of its host; a machine whose state is unread has the
 * health 'unread'.
 */
/**
 * @param {BoardCardIn[] | null | undefined} cards
 * @param {readonly string[]} [unread]
 */
export function boardColumns(cards, unread = []) {
  const all = (cards || []).map(({ host, token }) => {
    const mine = host ? isMine(host) : !!token && token.mine !== false;
    const parts = unreadParts(unread, host && host.unread);
    const id = host ? host.id : token && token.id;
    return { id: id ?? '', name: host ? host.machine : token && token.name, host, token: token || null,
      mine, owner: mine ? null : (host && host.owner) || null,
      health: unreadAt('state', parts) ? 'unread' : machineHealth(host), unread: parts };
  });
  return [...all.filter((c) => c.mine),
    ...all.filter((c) => !c.mine).sort((a, b) => byText(a.owner || '', b.owner || ''))];
}

// -- the rights of a machine
// ---------------------------------------------------------------------------------

/**
 * "Accept new projects": one answer for the confirmed roots of a machine, each of which
 * carries its own option. `{state: 'on'|'off'|'partial', roots, trusted}` (`trusted`: the
 * paths that accept them); null without a confirmed root.
 */
/**
 * @param {{inventory?: {roots?: MachineTrustRoot[] | null} | null} | null | undefined} p
 * @returns {MachineTrust | null}
 */
export function trustOf(p) {
  const roots = ((p && p.inventory && p.inventory.roots) || []).filter((r) => r && r.state === 'confirmed');
  if (!roots.length) return null;
  /** @type {string[]} */
  const trusted = roots.filter((r) => r.trust_new).map((r) => r.path || '');
  return { state: !trusted.length ? 'off' : trusted.length === roots.length ? 'on' : 'partial', roots, trusted };
}

/** The last folder of a path ("/home/a/src" gives "src"; both separators). */
/**
 * @param {string | null | undefined} path
 * @returns {string}
 */
export function folderName(path) {
  const parts = String(path || '').split(/[\\/]/).filter(Boolean);
  return parts.length ? parts[parts.length - 1] : String(path || '');
}

/** Whether the row "Launch on the other machines" has an answer on one machine at least. */
/**
 * @param {Array<{host?: BoardHost | null}> | null | undefined} columns
 * @param {Array<{id?: string | number, mine?: boolean}> | null | undefined} machines
 * @returns {boolean}
 */
export function anyLaunchRight(columns, machines) {
  return (columns || []).some((c) => c.host && launchesElsewhere(c.host, machines) !== null);
}

// -- the tools
// ---------------------------------------------------------------------------------

/**
 * What a machine says of a tool, from its entry (`etat`: the installation's state, the
 * owner's choice over it): 'on' (used), 'off' (ignored), 'new' (awaits a choice), 'none' (not
 * there). A tool only its sessions say (no state) is in use, with nothing to choose.
 */
/**
 * @param {BoardToolEntry | null | undefined} entry
 * @returns {string}
 */
function toolState(entry) {
  if (!entry || entry.etat === 'absent') return 'none';
  if (entry.etat === 'excluded') return 'off';
  if (entry.etat === 'detected') return 'new';
  return 'on';
}

/**
 * @param {Map<string | number, BoardToolCell>} cells
 * @returns {number}
 */
const places = (cells) => [...cells.values()].filter((x) => x.state !== 'none').length;

/**
 * One row per tool: `{tool, deprecated, cells}`, `cells`: column id -> `{state, version,
 * fixed, account}` (`fixed`: nothing to choose; `account`: the linked subscription
 * account's id, null when the machine declares none). `toolsOf(host)`: the tools of a
 * machine. The most widespread first, then by name, the deprecated ones last; a tool that is
 * nowhere anymore has no row.
 */
/**
 * @param {Array<{id: string | number, host?: BoardHost | null, mine?: boolean}> | null | undefined} columns
 * @param {(host: BoardHost) => BoardToolEntry[]} toolsOf
 * @param {(tool: string) => string} [nameOf]
 * @returns {BoardToolRow[]}
 */
export function toolRows(columns, toolsOf, nameOf = (t) => t) {
  /** @type {Map<string, BoardToolRow>} */
  const rows = new Map();
  for (const c of columns || []) {
    for (const o of c.host ? toolsOf(c.host) : []) {
      const state = toolState(o);
      if (state === 'none' || !o.outil) continue;
      let row = rows.get(o.outil);
      if (!row) {
        row = { tool: o.outil, deprecated: false, cells: new Map() };
        rows.set(o.outil, row);
      }
      row.deprecated = row.deprecated || !!o.deprecie;
      row.cells.set(c.id, { state: state === 'new' && !c.mine ? 'off' : state, version: o.version || null,
        fixed: !o.etat, account: o.account ?? null });
    }
  }
  return [...rows.values()].sort((a, b) => (Number(a.deprecated) - Number(b.deprecated))
    || (places(b.cells) - places(a.cells)) || byText(nameOf(a.tool), nameOf(b.tool)));
}

/**
 * The provider to show beside a tool when its linked account is not the tool's
 * native provider: the provider itself, or null when the account is the native
 * one, unlinked, or the tool declares no native provider to compare with
 * (then any linked provider is shown). `nativeOf(tool)`: the tool's native
 * provider key, or null.
 */
/**
 * @param {string} tool
 * @param {string | null | undefined} provider
 * @param {((tool: string) => string | null | undefined) | null} [nativeOf]
 * @returns {string | null}
 */
export function nonNativeProvider(tool, provider, nativeOf) {
  if (!provider) return null;
  const native = nativeOf ? nativeOf(tool) : null;
  return native && provider === native ? null : provider;
}

// -- the projects
// ---------------------------------------------------------------------------------

/**
 * One row per project name: `{name, key, cells}`, `cells`: column id -> `{state, repos}`.
 * 'on': approved; 'off': not; 'new': awaits the caller's choice. Two folders of one name on
 * a machine share its cell (`repos`). An ignored project is not in the board
 * (`ignoredRepos`). The most widespread first, then by name.
 */
/**
 * @param {Array<{id: string | number, host?: BoardHost | null, mine?: boolean}> | null | undefined} columns
 * @returns {BoardProjectRow[]}
 */
export function projectRows(columns) {
  /** @type {Map<string, BoardProjectRow>} */
  const rows = new Map();
  for (const c of columns || []) {
    for (const d of (c.host && c.host.repositories) || []) {
      if (d.ignored && !d.checked) continue;
      const name = d.name || d.key;
      const key = String(name).toLowerCase();
      let row = rows.get(key);
      if (!row) {
        row = { key, name, cells: new Map() };
        rows.set(key, row);
      }
      const cells = row.cells;
      let cell = cells.get(c.id);
      if (!cell) {
        cell = { state: 'off', repos: [] };
        cells.set(c.id, cell);
      }
      cell.repos.push(d);
      if (d.checked) cell.state = 'on';
      else if (cell.state !== 'on' && c.mine && repoWaits(d)) cell.state = 'new';
    }
  }
  return [...rows.values()].sort((a, b) => (b.cells.size - a.cells.size) || byText(a.name, b.name));
}

/** The projects set aside on a machine (ignored and unticked), by name. */
/**
 * @param {{repositories?: BoardRepo[] | null} | null | undefined} p
 * @returns {BoardRepo[]}
 */
export function ignoredRepos(p) {
  return ((p && p.repositories) || []).filter((d) => d.ignored && !d.checked)
    .sort((a, b) => byText(a.name || a.key, b.name || b.key));
}

// -- what awaits a decision
// ---------------------------------------------------------------------------------

// -- the sessions of a tool
// ---------------------------------------------------------------------------------

/** The tool of a session: what it declared, else the type of its agent. */
/** @param {BoardSession} s @returns {string | null | undefined} */
export const sessionTool = (s) => (s.declaration && s.declaration.tool) || s.agent_type;

// -- what unticking takes away
// ---------------------------------------------------------------------------------

// The tools whose open sessions stop answering in a project that is unticked.
const STOPPED_WITH_PROJECT = new Set(['cursor-agent', 'gemini', 'grok', 'opencode', 'pi', 'dsh', 'vibe']);
// The name of a project as the server compares it ("my-app" is "my_app").
/** @param {string | null | undefined} name @returns {string} */
const sameName = (name) => String(name || '').trim().toLowerCase().replaceAll('-', '_');

/** The open sessions that unticking a tool on a machine cuts off: how many. */
/**
 * @param {{sessions?: BoardSession[] | null} | null | undefined} p
 * @param {string} tool
 * @returns {number}
 */
export function toolSessions(p, tool) {
  return ((p && p.sessions) || []).filter((s) => sessionTool(s) === tool).length;
}

/**
 * The open sessions that unticking a project on a machine touches: `{n, stopped}`.
 * `stopped`: how many stop answering until it is ticked again.
 */
/**
 * @param {{sessions?: BoardSession[] | null} | null | undefined} p
 * @param {string | null | undefined} name
 * @returns {{n: number, stopped: number}}
 */
export function projectSessions(p, name) {
  const key = sameName(name);
  const tools = ((p && p.sessions) || []).filter((s) => sameName(s.repo) === key).map(sessionTool);
  return { n: tools.length, stopped: tools.filter((t) => STOPPED_WITH_PROJECT.has(t || '')).length };
}
