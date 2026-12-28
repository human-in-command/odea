import { tn, tp } from '../i18n/i18n-pure.js';
import type { MachinesMachineRecordJSON } from '../../../tests/front/types/api.generated.js';

/** A machine of the administration page, as the server serves it. */
export type MachineRecord = MachinesMachineRecordJSON;

export const WITHDRAW_REASON_MAX = 300;

export function withdrawalCause(raw: unknown): { ok: boolean; texte: string; longueur: number } {
  const text = String(raw ?? '').trim();
  const length = text.length;
  return { ok: length >= 1 && length <= WITHDRAW_REASON_MAX, texte: text, longueur: length };
}

export function reasonCounter(raw: unknown): string {
  return `${withdrawalCause(raw).longueur} / ${WITHDRAW_REASON_MAX}`;
}

const WITHDRAW_REFUSALS: Record<string, string> = {
  operator_not_removable: 'machines.retire_refus_operator',
  already_removed: 'machines.retire_refus_already',
  not_found: 'machines.retire_refus_unknown',
  invalid_field: 'machines.retire_refus_reason',
};

export function refusalLabel(code: string | undefined): string {
  return tp((code && WITHDRAW_REFUSALS[code]) || 'machines.retire_refus_other');
}

export function withdrawalSummary(machineName: string, sessions: unknown): string {
  const n = Math.max(0, Math.floor(Number(sessions) || 0));
  const end = n === 0 ? tp('machines.retire_no_session') : tn('machines.retire_sessions', n);
  return tp('machines.retire_done', { machine: machineName, fin: end });
}

export function mergeCandidates<M extends {
  id: number; name: string; kind?: string; merged_into?: string | null; retired_at?: string | null;
  is_operator?: boolean; mine?: boolean;
}>(source: M | null | undefined, activeMachines: M[] | null | undefined): M[] {
  if (!source || source.is_operator || source.merged_into || source.mine === false) return [];
  const kind = source.kind || 'machine';
  return (activeMachines || [])
    .filter((m) => m && !m.is_operator && !m.retired_at && m.mine !== false && m.id !== source.id && (m.kind || 'machine') === kind)
    .sort((a, b) => String(a.name).localeCompare(String(b.name)));
}

export function mergeSummary(sourceName: string, targetName: string, res: { sessions_ended?: unknown } = {}): string {
  const parts: string[] = [];
  const sessions = Math.max(0, Math.floor(Number(res.sessions_ended) || 0));
  if (sessions > 0) parts.push(tn('machines.retire_sessions', sessions));
  const suffix = parts.length ? ` · ${parts.join(' · ')}` : '';
  return tp('machines.merge_done', { source: sourceName, target: targetName, detail: suffix });
}

/**
 * GET ?retired=true mixes active and removed machines: only those with retired_at enter Removed.
 */
export function removedMachines(items: MachineRecord[] | null | undefined): MachineRecord[] {
  return (items || []).filter((m) => m && m.retired_at);
}

/**
 * Contract allows identities to be null; console reads it as an empty list.
 */
export function consoleMachine<T extends { identities?: unknown[] | null }>(row: T): T & { identities: unknown[] } {
  return { ...row, identities: Array.isArray(row.identities) ? row.identities : [] };
}

export function mergeNames(answer: { machine?: string; merged_into?: string } | null | undefined, sourceName: string, targetName: string): { source: string; target: string } {
  return {
    source: (answer && answer.machine) || sourceName,
    target: (answer && answer.merged_into) || targetName,
  };
}
