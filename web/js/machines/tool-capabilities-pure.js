// @ts-check

/**
 * @typedef {object} CapabilityFilters
 * @property {boolean} onlyMissing
 * @property {string} machineId
 * @property {string} subject
 * @property {string} tool
 * @property {string} query
 */

/**
 * @typedef {object} CapMachineColumn
 * @property {number|string} id
 * @property {object|null} [host]
 */

/**
 * @typedef {object} CapabilityRow
 * @property {string} id
 * @property {string} subject
 * @property {string|null} name
 * @property {Map.<string, string>} answers
 * @property {Map.<string, object>} details
 * @property {boolean} differs
 * @property {boolean} hasMissing
 */

/**
 * @typedef {object} CapabilityToolRow
 * @property {string} tool
 * @property {Map.<string|number, unknown>} cells
 */

import { foldCard } from './machines-pure.js';
import { SUBJECTS } from './tool-sheet-pure.js';

export const DEFAULT_CAP_FILTERS = Object.freeze({
  onlyMissing: false,
  machineId: 'all',
  subject: 'all',
  tool: 'all',
  query: '',
});

// Only unsupported counts as a real lack; unavailable, not_applicable and unseen never do.
/** @param {string | undefined} status @returns {boolean} */
const isMissingStatus = (status) => status === 'unsupported';

/** @param {object | null | undefined} host @returns {host is object} */
const isHost = (host) => !!host;

/**
 * @param {CapabilityFilters|null|undefined} prev
 * @param {{machineIds?: Array.<number|string>, tools?: string[], subjects?: string[]}} [opts]
 * @returns {CapabilityFilters}
 */
export function reconcileCapFilters(prev, { machineIds = [], tools = [], subjects = [] } = {}) {
  /** @type {Partial<CapabilityFilters>} */
  const p = prev && typeof prev === 'object' ? prev : {};
  const hasMachine = p.machineId && p.machineId !== 'all'
    && machineIds.some((id) => String(id) === String(p.machineId));
  const hasTool = p.tool && p.tool !== 'all' && tools.includes(p.tool);
  const hasSubject = p.subject && p.subject !== 'all' && subjects.includes(p.subject);
  return {
    onlyMissing: p.onlyMissing === true,
    machineId: hasMachine ? String(p.machineId) : 'all',
    subject: hasSubject ? String(p.subject) : 'all',
    tool: hasTool ? String(p.tool) : 'all',
    query: typeof p.query === 'string' ? p.query : '',
  };
}

/** @param {CapabilityFilters|null} filters @returns {boolean} */
function hasActiveCapFilters(filters) {
  if (!filters) return false;
  return !!filters.onlyMissing
    || (filters.machineId != null && filters.machineId !== 'all')
    || (filters.subject != null && filters.subject !== 'all')
    || (filters.tool != null && filters.tool !== 'all')
    || String(filters.query || '').trim() !== '';
}

/**
 * @param {CapMachineColumn[]|null} columns
 * @param {string} machineId
 * @returns {Array.<object>}
 */
export function machinesForCapFilter(columns, machineId) {
  const list = columns || [];
  if (!machineId || machineId === 'all') return list.map((c) => c.host).filter(isHost);
  const found = list.find((c) => String(c.id) === String(machineId));
  return found && found.host ? [found.host] : list.map((c) => c.host).filter(isHost);
}

/**
 * @param {CapabilityToolRow[]|null} toolRows
 * @param {string} machineId
 * @returns {string[]}
 */
export function toolsForCapFilter(toolRows, machineId) {
  const rows = toolRows || [];
  if (!machineId || machineId === 'all') return rows.map((r) => r.tool);
  const onMachine = rows.filter((r) => [...r.cells.keys()].some((id) => String(id) === String(machineId))).map((r) => r.tool);
  return onMachine.length ? onMachine : rows.map((r) => r.tool);
}

/** @param {CapabilityRow[]|null} rows @returns {string[]} */
export function availableSubjects(rows) {
  const present = new Set((rows || []).map((r) => r.subject));
  return SUBJECTS.filter((s) => present.has(s));
}

/**
 * @param {CapabilityRow[]|null} rows
 * @param {string[]|null} tools
 * @returns {Array.<{tool: string, missing: number, unavailable: number, yes: number, total: number}>}
 */
export function toolLackCounts(rows, tools) {
  const list = rows || [];
  return (tools || []).map((tool) => {
    let missing = 0;
    let unavailable = 0;
    let yes = 0;
    for (const r of list) {
      const a = r.answers.get(tool);
      if (a === 'unsupported') missing += 1;
      else if (a === 'unavailable') unavailable += 1;
      else if (a === 'yes') yes += 1;
    }
    return { tool, missing, unavailable, yes, total: list.length };
  });
}

/**
 * @param {CapabilityRow[]|null} rows
 * @param {CapabilityFilters|null} [filters]
 * @param {{tools?: string[], nameOf?: ((row: CapabilityRow) => string)|null, detailOf?: ((row: CapabilityRow) => string)|null}} [opts]
 * @returns {{rows: CapabilityRow[], activeTools: string[], missingRowCount: number, hasActiveFilters: boolean}}
 */
export function filterCapabilityRows(rows, filters = DEFAULT_CAP_FILTERS, { tools = [], nameOf = null, detailOf = null } = {}) {
  const f = filters || DEFAULT_CAP_FILTERS;
  const activeTools = f.tool && f.tool !== 'all' && tools.includes(f.tool) ? [f.tool] : tools;
  const q = foldCard(f.query || '').trim();

  const filtered = (rows || []).filter((r) => {
    if (f.subject && f.subject !== 'all' && r.subject !== f.subject) return false;
    if (f.onlyMissing && !activeTools.some((t) => isMissingStatus(r.answers.get(t)))) return false;
    if (!q) return true;
    const fields = [r.id, nameOf ? nameOf(r) : r.name, detailOf ? detailOf(r) : null];
    return fields.filter(Boolean).some((v) => foldCard(v).includes(q));
  });

  const missingRowCount = (rows || []).filter((r) => activeTools.some((t) => isMissingStatus(r.answers.get(t)))).length;
  return {
    rows: filtered,
    activeTools,
    missingRowCount,
    hasActiveFilters: hasActiveCapFilters(f),
  };
}
