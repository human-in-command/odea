// @ts-check

import { removedMachines } from './machines-withdraw-pure.js';

/** A machine of the Machines directory, as `GET /api/v3/machines` serves it. @typedef {import('../../../tests/front/types/api.generated.js').Apiv3MachineOverview} DirectoryMachine */
/** @typedef {import('./machines-withdraw-pure.js').MachineRecord} MachineRecord */

/**
 * @param {DirectoryMachine | null | undefined} p
 * @returns {boolean}
 */
export function machineIsLively(p) {
  return !!(p && ((p.sessions || []).length || (p.installations || []).length
    || (p.tool_accounts || []).length || p.connector));
}

/**
 * A machine with an unread part is never filed as quiet.
 * @param {DirectoryMachine[] | null | undefined} directory
 * @param {MachineRecord[] | null | undefined} actives
 * @param {MachineRecord[] | null | undefined} withRetired
 * @param {readonly string[]} [unread]
 */
export function machinesSheet(directory, actives, withRetired, unread = []) {
  /** @type {Map<number, MachineRecord>} */
  const tokens = new Map((actives || [])
    .filter((m) => m && !m.is_operator && !m.retired_at).map((m) => [m.id, m]));
  const removed = removedMachines(withRetired);
  const retiredIds = new Set(removed.map((m) => m.id));
  /** @type {{host: DirectoryMachine | null, token: MachineRecord | null, lively: boolean}[]} */
  const cards = [];
  /** @type {string[]} */
  const quiet = [];
  /** @type {Set<number>} */
  const seen = new Set();
  for (const p of directory || []) {
    if (!p || retiredIds.has(p.id)) continue;
    seen.add(p.id);
    const token = tokens.get(p.id) || null;
    const lively = machineIsLively(p) || !!(unread.length || (p.unread || []).length);
    if (lively || token || p.access_cut) cards.push({ host: p, token, lively });
    else quiet.push(p.machine);
  }
  for (const token of tokens.values()) {
    if (!seen.has(token.id)) cards.push({ host: null, token, lively: false });
  }
  return { cards, quiet, removed };
}
