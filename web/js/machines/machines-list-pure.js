// @ts-check

/**
 * @typedef {object} MachineListViewState
 * @property {string|number|null} openMachine
 * @property {string} openTab
 * @property {string} machineQuery
 * @property {string} projectQuery
 * @property {boolean} projectFilterShown
 * @property {string} status
 * @property {boolean} showRights
 * @property {number} limit
 */

/**
 * @typedef {object} PendingDecisionItem
 * @property {string} id
 * @property {string} kind
 * @property {string | number | null} [machineId]
 * @property {string | undefined} machine
 * @property {string | undefined} label
 * @property {boolean} [enabled]
 * @property {import('../../../tests/front/types/api.js').MachineChoiceBody|null} [body]
 */

/**
 * @typedef {import('../../../tests/front/types/api.js').MachineRepository} MachineRepository
 */

/**
 * @typedef {object} MachineToolCell
 * @property {string} outil
 * @property {string} [etat]
 */

/**
 * @typedef {import('./machines-board-pure.js').BoardHost} MachineHost
 */

/**
 * @typedef {import('./machines-board-pure.js').BoardColumn} MachineColumn
 */

import { foldCard } from './machines-pure.js';

const MACHINE_TABS = ['tools', 'projects', 'rights', 'advanced'];

const MACHINE_STATUS_FILTERS = ['all', 'live', 'away', 'pending'];

/** Whether `value` is one of `list`'s entries (a type guard for the lists above). @template {string} T @param {readonly T[]} list @param {unknown} value @returns {value is T} */
const isOneOf = (list, value) => list.some((entry) => entry === value);

export const MACHINES_PAGE_SIZE = 25;

// ids == null keeps all values when restoring from sessionStorage before the first fetch.
/** @param {MachineListViewState|null|undefined} prev @param {Array.<string|number>|null} [ids] @returns {MachineListViewState} */
export function mergeListViewState(prev, ids) {
  /** @type {Partial<MachineListViewState>} */
  const p = prev && typeof prev === 'object' ? prev : {};
  /** @param {string | number | null | undefined} id */
  const here = (id) => id != null && (ids == null || ids.some((x) => String(x) === String(id)));
  const openTab = isOneOf(MACHINE_TABS, p.openTab) ? p.openTab : 'tools';
  const status = isOneOf(MACHINE_STATUS_FILTERS, p.status) ? p.status : 'all';
  const rawLimit = typeof p.limit === 'number' && Number.isInteger(p.limit) && p.limit >= MACHINES_PAGE_SIZE ? p.limit : MACHINES_PAGE_SIZE;
  return {
    openMachine: here(p.openMachine) && p.openMachine != null ? p.openMachine : null,
    openTab,
    machineQuery: typeof p.machineQuery === 'string' ? p.machineQuery : '',
    projectQuery: typeof p.projectQuery === 'string' ? p.projectQuery : '',
    projectFilterShown: p.projectFilterShown === true,
    status,
    showRights: p.showRights === true,
    limit: rawLimit,
  };
}

/** @param {PendingDecisionItem[]|null} pendingList @returns {Map.<string | number, number>} */
export function pendingCountByMachine(pendingList) {
  const counts = new Map();
  for (const x of pendingList || []) {
    if (!x || x.kind === 'enrollment' || x.machineId == null) continue;
    counts.set(x.machineId, (counts.get(x.machineId) || 0) + 1);
  }
  return counts;
}

/**
 * @param {MachineColumn|null|undefined} column
 * @param {((host: MachineHost) => MachineToolCell[])|null} [toolsOf]
 * @returns {{tools: number, totalTools: number, projects: number, totalProjects: number, sessions: number}}
 */
export function machineCounters(column, toolsOf) {
  const host = column && column.host;
  if (!host) return { tools: 0, totalTools: 0, projects: 0, totalProjects: 0, sessions: 0 };
  const allTools = toolsOf ? toolsOf(host).filter((o) => !!o && !new Set(['absent', 'removed']).has(o.etat || '')) : [];
  const activeTools = allTools.filter((o) => o.etat !== 'excluded');
  const repos = host.repositories || [];
  const visibleRepos = repos.filter((d) => !(d.ignored && !d.checked));
  const approvedRepos = repos.filter((d) => !!d.checked);
  return {
    tools: activeTools.length,
    totalTools: allTools.length,
    projects: approvedRepos.length,
    totalProjects: visibleRepos.length,
    sessions: (host.sessions || []).length,
  };
}

/**
 * @param {MachineColumn[]|null} columns
 * @param {Map.<string | number, number>|null} [pendingCounts]
 * @returns {{total: number, live: number, away: number, pending: number}}
 */
export function statusFilterCounts(columns, pendingCounts) {
  const list = columns || [];
  let live = 0;
  let away = 0;
  let pending = 0;
  for (const c of list) {
    if (c.health === 'live') live += 1;
    else if (c.health !== 'unread') away += 1;
    if (pendingCounts && (pendingCounts.get(c.id) || 0) > 0) pending += 1;
  }
  return { total: list.length, live, away, pending };
}

/**
 * @param {MachineColumn[]|null} columns
 * @param {{query?: string, status?: string, pendingCounts?: Map.<string | number, number>|null, toolsOf?: ((host: MachineHost) => MachineToolCell[])|null}} [opts]
 * @returns {MachineColumn[]}
 */
export function filterMachineColumns(columns, { query = '', status = 'all', pendingCounts = null, toolsOf = null } = {}) {
  const q = foldCard(query).trim();
  const mode = MACHINE_STATUS_FILTERS.includes(status) ? status : 'all';
  return (columns || []).filter((c) => {
    const pCount = pendingCounts ? (pendingCounts.get(c.id) || 0) : 0;
    if (mode === 'live' && c.health !== 'live') return false;
    if (mode === 'away' && (c.health === 'live' || c.health === 'unread')) return false;
    if (mode === 'pending' && pCount === 0) return false;
    if (!q) return true;
    const fields = [c.name, c.owner || ''];
    if (c.host) {
      if (toolsOf) {
        for (const t of toolsOf(c.host)) {
          if (t && !new Set(['absent', 'removed']).has(t.etat || '')) fields.push(t.outil);
        }
      }
      for (const r of c.host.repositories || []) {
        if (r) fields.push(r.name || '', r.path || '');
      }
    }
    return fields.filter(Boolean).some((v) => foldCard(v).includes(q));
  });
}

/**
 * @param {MachineColumn[]|null} columns
 * @param {number} [limit]
 * @returns {{visible: MachineColumn[], remaining: number, total: number}}
 */
export function paginateMachines(columns, limit = MACHINES_PAGE_SIZE) {
  const list = columns || [];
  const cap = Number.isInteger(limit) && limit > 0 ? limit : MACHINES_PAGE_SIZE;
  const visible = list.slice(0, cap);
  return {
    visible,
    remaining: Math.max(0, list.length - visible.length),
    total: list.length,
  };
}
