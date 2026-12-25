// @ts-check

import { tn, tp } from '../i18n/i18n-pure.js';

/** A machine of the administration page, as the server serves it. @typedef {import('../../../tests/front/types/api.generated.js').MachinesMachineRecordJSON} MachineRecord */

export const WITHDRAW_REASON_MAX = 300;

/** @param {unknown} raw @returns {{ok: boolean, texte: string, longueur: number}} */
export function withdrawalCause(raw) {
  const text = String(raw ?? '').trim();
  const length = text.length;
  return { ok: length >= 1 && length <= WITHDRAW_REASON_MAX, texte: text, longueur: length };
}

/** @param {unknown} raw @returns {string} */
export function reasonCounter(raw) {
  return `${withdrawalCause(raw).longueur} / ${WITHDRAW_REASON_MAX}`;
}

/** @type {Record<string, string>} */
const WITHDRAW_REFUSALS = {
  operator_not_removable: 'machines.retire_refus_operator',
  already_removed: 'machines.retire_refus_already',
  not_found: 'machines.retire_refus_unknown',
  invalid_field: 'machines.retire_refus_reason',
};

/** @param {string|undefined} code @returns {string} */
export function refusalLabel(code) {
  return tp((code && WITHDRAW_REFUSALS[code]) || 'machines.retire_refus_other');
}

/** @param {string} machineName @param {unknown} sessions @returns {string} */
export function withdrawalSummary(machineName, sessions) {
  const n = Math.max(0, Math.floor(Number(sessions) || 0));
  const end = n === 0 ? tp('machines.retire_no_session') : tn('machines.retire_sessions', n);
  return tp('machines.retire_done', { machine: machineName, fin: end });
}

/**
 * @template {{id: number, name: string, kind?: string, merged_into?: string|null, retired_at?: string|null,
 *   is_operator?: boolean, mine?: boolean}} M
 * @param {M | null | undefined} source
 * @param {M[] | null | undefined} activeMachines
 * @returns {M[]}
 */
export function mergeCandidates(source, activeMachines) {
  if (!source || source.is_operator || source.merged_into || source.mine === false) return [];
  const kind = source.kind || 'machine';
  return (activeMachines || [])
    .filter((m) => m && !m.is_operator && !m.retired_at && m.mine !== false && m.id !== source.id && (m.kind || 'machine') === kind)
    .sort((a, b) => String(a.name).localeCompare(String(b.name)));
}

/**
 * @param {string} sourceName
 * @param {string} targetName
 * @param {{sessions_ended?: unknown}} [res]
 * @returns {string}
 */
export function mergeSummary(sourceName, targetName, res = {}) {
  const parts = [];
  const sessions = Math.max(0, Math.floor(Number(res.sessions_ended) || 0));
  if (sessions > 0) parts.push(tn('machines.retire_sessions', sessions));
  const suffix = parts.length ? ` · ${parts.join(' · ')}` : '';
  return tp('machines.merge_done', { source: sourceName, target: targetName, detail: suffix });
}

/**
 * GET ?retired=true mixes active and removed machines: only those with retired_at enter Removed.
 * @param {MachineRecord[] | null | undefined} items
 * @returns {MachineRecord[]}
 */
export function removedMachines(items) {
  return (items || []).filter((m) => m && m.retired_at);
}

/**
 * Contract allows identities to be null; console reads it as an empty list.
 * @template {{identities?: unknown[] | null}} T
 * @param {T} row
 * @returns {T & {identities: unknown[]}}
 */
export function consoleMachine(row) {
  return { ...row, identities: Array.isArray(row.identities) ? row.identities : [] };
}

/**
 * @param {{machine?: string, merged_into?: string} | null | undefined} answer
 * @param {string} sourceName
 * @param {string} targetName
 * @returns {{source: string, target: string}}
 */
export function mergeNames(answer, sourceName, targetName) {
  return {
    source: (answer && answer.machine) || sourceName,
    target: (answer && answer.merged_into) || targetName,
  };
}
