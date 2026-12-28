import type { Apiv3MachineOverview } from '../../../tests/front/types/api.generated.js';
import { removedMachines } from './machines-withdraw-pure.ts';
import type { MachineRecord } from './machines-withdraw-pure.ts';

/** A machine of the Machines directory, as `GET /api/v3/machines` serves it. */
export type DirectoryMachine = Apiv3MachineOverview;

export function machineIsLively(p: DirectoryMachine | null | undefined): boolean {
  return !!(p && ((p.sessions || []).length || (p.installations || []).length
    || (p.tool_accounts || []).length || p.connector));
}

/**
 * A machine with an unread part is never filed as quiet.
 */
export function machinesSheet(
  directory: DirectoryMachine[] | null | undefined,
  actives: MachineRecord[] | null | undefined,
  withRetired: MachineRecord[] | null | undefined,
  unread: readonly string[] = [],
) {
  const tokens: Map<number, MachineRecord> = new Map((actives || [])
    .filter((m) => m && !m.is_operator && !m.retired_at).map((m) => [m.id, m]));
  const removed = removedMachines(withRetired);
  const retiredIds = new Set(removed.map((m) => m.id));
  const cards: { host: DirectoryMachine | null; token: MachineRecord | null; lively: boolean }[] = [];
  const quiet: string[] = [];
  const seen: Set<number> = new Set();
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
