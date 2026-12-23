// @ts-check
/*
 * Odea v2 — machines-withdraw-pure.js: removing and merging a machine: the reason and its counter, the refusal labels, the summary of success, the merge candidates and the removed machines of a page. It reads nothing of the other machine modules: layer 0.
 *
 * Pure logic: neither DOM nor network.
 */

import { tn, tp } from '../i18n/i18n-pure.js';

/** A machine of the administration page, as the server serves it. @typedef {import('../../../tests/front/types/api.generated.js').MachinesMachineRecordJSON} MachineRecord */

// -- removing a machine
// -----------------------------------------------------------------------

/**
 * The reason of a removal: 1 to 300 characters (the body of `POST
 * /api/v3/admin/machines/{id}/withdraw`).
 */
export const WITHDRAW_REASON_MAX = 300;

/**
 * The typed reason: `{ok, texte, longueur}`, trimmed; empty or beyond 300 characters,
 * refused.
 */
/** @param {unknown} raw @returns {{ok: boolean, texte: string, longueur: number}} */
export function withdrawalCause(raw) {
  const text = String(raw ?? '').trim();
  const length = text.length;
  return { ok: length >= 1 && length <= WITHDRAW_REASON_MAX, texte: text, longueur: length };
}

/** The counter under the field: "12 / 300" (trimmed length). */
/** @param {unknown} raw @returns {string} */
export function reasonCounter(raw) {
  return `${withdrawalCause(raw).longueur} / ${WITHDRAW_REASON_MAX}`;
}

// Each refusal and the key of its sentence (translated at use).
/** @type {Record<string, string>} */
const WITHDRAW_REFUSALS = {
  operator_not_removable: 'machines.retire_refus_operator',
  already_removed: 'machines.retire_refus_already',
  not_found: 'machines.retire_refus_unknown',
  invalid_field: 'machines.retire_refus_reason',
};

/**
 * The human message of a removal refusal (`error` of the server). An unknown code has its
 * own sentence, distinct from the four expected refusals.
 */
/** @param {string|undefined} code @returns {string} */
export function refusalLabel(code) {
  return tp((code && WITHDRAW_REFUSALS[code]) || 'machines.retire_refus_other');
}

/** The line after a successful removal: "nomade removed · 2 sessions ended". */
/** @param {string} machineName @param {unknown} sessions @returns {string} */
export function withdrawalSummary(machineName, sessions) {
  const n = Math.max(0, Math.floor(Number(sessions) || 0));
  const end = n === 0 ? tp('machines.retire_no_session') : tn('machines.retire_sessions', n);
  return tp('machines.retire_done', { machine: machineName, fin: end });
}

/**
 * Active machines of the same kind that `source` can be merged into ("this machine is that one").
 * Returns `[]` for operators or already-merged machines.
 */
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

/** Concise FR/EN summary banner after merging `source` into `target`. */
/**
 * @param {string} sourceName
 * @param {string} targetName
 * @param {{presences_transferred?: unknown, presences_archived?: unknown, sessions_ended?: unknown}} [res]
 * @returns {string}
 */
export function mergeSummary(sourceName, targetName, res = {}) {
  const parts = [];
  const transferred = Math.max(0, Math.floor(Number(res.presences_transferred) || 0));
  const archived = Math.max(0, Math.floor(Number(res.presences_archived) || 0));
  const sessions = Math.max(0, Math.floor(Number(res.sessions_ended) || 0));
  if (transferred > 0) parts.push(tn('machines.merge_presences_transferred', transferred));
  if (archived > 0) parts.push(tn('machines.merge_presences_archived', archived));
  if (sessions > 0) parts.push(tn('machines.retire_sessions', sessions));
  const suffix = parts.length ? ` · ${parts.join(' · ')}` : '';
  return tp('machines.merge_done', { source: sourceName, target: targetName, detail: suffix });
}

/**
 * The removed machines of a page. `GET ?retired=true` puts the active ones back with the
 * removed ones: only those carrying `retired_at` enter "Removed".
 */
/**
 * @param {MachineRecord[] | null | undefined} items
 * @returns {MachineRecord[]}
 */
export function removedMachines(items) {
  return (items || []).filter((m) => m && m.retired_at);
}

/**
 * A machine of GET /api/v3/admin/machines as the administration console reads it: the contract allows
 * `identities` to be null, which the console reads as an empty list.
 * @template {{identities?: unknown[] | null}} T
 * @param {T} row
 * @returns {T & {identities: unknown[]}}
 */
export function consoleMachine(row) {
  return { ...row, identities: Array.isArray(row.identities) ? row.identities : [] };
}

/**
 * The names of a merge notice, from the answer of POST /api/v3/admin/machines/{id}/merge: `machine`
 * (the merged machine) and `merged_into` (its target). The names the screen holds stand in when the
 * answer carries none.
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
