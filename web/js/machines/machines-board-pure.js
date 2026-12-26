// @ts-check

import { isMine, launchesElsewhere, machineHealth, repoWaits, unreadAt, unreadParts } from './machines-view-pure.js';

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

/**
 * @param {string | null | undefined} path
 * @returns {string}
 */
export function folderName(path) {
  const parts = String(path || '').split(/[\\/]/).filter(Boolean);
  return parts.length ? parts[parts.length - 1] : String(path || '');
}

/**
 * @param {Array<{host?: BoardHost | null}> | null | undefined} columns
 * @param {Array<{id?: string | number, mine?: boolean}> | null | undefined} machines
 * @returns {boolean}
 */
export function anyLaunchRight(columns, machines) {
  return (columns || []).some((c) => c.host && launchesElsewhere(c.host, machines) !== null);
}

/**
 * @param {BoardToolEntry | null | undefined} entry
 * @returns {string}
 */
function toolState(entry) {
  if (!entry) return 'none';
  const st = entry.etat;
  if (st === 'absent' || st === 'removed') return 'none';
  if (st === 'excluded') return 'off';
  if (st === 'detected') return 'new';
  return 'on';
}

/**
 * @param {Map<string | number, BoardToolCell>} cells
 * @returns {number}
 */
const places = (cells) => [...cells.values()].filter((x) => x.state !== 'none').length;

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

/**
 * @param {{repositories?: BoardRepo[] | null} | null | undefined} p
 * @returns {BoardRepo[]}
 */
export function ignoredRepos(p) {
  return ((p && p.repositories) || []).filter((d) => d.ignored && !d.checked)
    .sort((a, b) => byText(a.name || a.key, b.name || b.key));
}

/** @param {BoardSession} s @returns {string | null | undefined} */
export const sessionTool = (s) => (s.declaration && s.declaration.tool) || s.agent_type;

const STOPPED_WITH_PROJECT = new Set(['cursor-agent', 'gemini', 'grok', 'opencode', 'pi', 'dsh', 'vibe']);
// Server compares project names normalizing '-' and '_' ("my-app" == "my_app").
/** @param {string | null | undefined} name @returns {string} */
const sameName = (name) => String(name || '').trim().toLowerCase().replaceAll('-', '_');

/**
 * @param {{sessions?: BoardSession[] | null} | null | undefined} p
 * @param {string} tool
 * @returns {number}
 */
export function toolSessions(p, tool) {
  return ((p && p.sessions) || []).filter((s) => sessionTool(s) === tool).length;
}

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
