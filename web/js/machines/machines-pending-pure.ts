import { compareText } from '../core/formats-pure.ts';
import type { MachineChoiceBody } from './machines-view-pure.ts';

export type PendingDecisionItem = {
  id: string;
  kind: string;
  machineId?: string | number | null;
  machine: string | undefined;
  label: string | undefined;
  enabled?: boolean;
  key?: string;
  detail?: string | null;
  at?: string | null;
  reason?: string | null;
  tools?: string[];
  root?: string | null;
  body?: MachineChoiceBody | null;
};

export type PendingGroup = {
  key: string;
  machineId: string | number | null;
  machine: string;
  items: PendingDecisionItem[];
  total: number;
  safeItems: PendingDecisionItem[];
  canBulkApprove: boolean;
};

export type BulkApprovalResult = {
  item: PendingDecisionItem;
  ok: boolean;
  error?: unknown;
};

import { PENDING_KINDS } from './machines-view-pure.ts';

// Enrollments are excluded: every enrollment must be examined individually.
const SAFE_BULK_KINDS = ['tool', 'root', 'repository'];

const byText = (a: unknown, b: unknown): number => compareText(a, b, { sensitivity: 'base' });
const kindRank = (k: string): number => {
  const i = PENDING_KINDS.indexOf(k);
  return i < 0 ? PENDING_KINDS.length : i;
};

export function isSafeBulkItem(item: PendingDecisionItem | null | undefined): item is PendingDecisionItem & { machineId: number } {
  return !!item
    && typeof item === 'object'
    && SAFE_BULK_KINDS.includes(item.kind)
    && item.enabled === true
    && item.machineId != null
    && item.body != null
    && typeof item.body === 'object';
}

export function bulkApprovePayload(item: PendingDecisionItem | null | undefined): { machine_id: number; state: string; kind?: string; key?: string } | null {
  if (!isSafeBulkItem(item)) return null;
  return { machine_id: item.machineId, state: 'confirmed', ...item.body };
}

/**
 * Sorted stably by machine name so approving one item never reorders groups under the cursor.
 */
export function groupPendingByMachine(list: PendingDecisionItem[] | null): { enrollments: PendingDecisionItem[]; groups: PendingGroup[]; total: number } {
  const enrollments: PendingDecisionItem[] = [];
  const byKey: Map<string, { key: string; machineId: string | number | null; machine: string; items: PendingDecisionItem[] }> = new Map();
  for (const item of list || []) {
    if (!item) continue;
    if (item.kind === 'enrollment') {
      enrollments.push(item);
      continue;
    }
    const key = item.machineId != null ? String(item.machineId) : `name:${item.machine || ''}`;
    let group = byKey.get(key);
    if (!group) {
      group = { key, machineId: item.machineId ?? null, machine: item.machine || '', items: [] };
      byKey.set(key, group);
    }
    group.items.push(item);
  }
  const groups = [...byKey.values()]
    .sort((a, b) => byText(a.machine, b.machine))
    .map((g) => {
      const items = [...g.items].sort((a, b) => (kindRank(a.kind) - kindRank(b.kind)) || byText(a.label, b.label));
      const safeItems = items.filter(isSafeBulkItem);
      return {
        ...g,
        items,
        total: items.length,
        safeItems,
        canBulkApprove: safeItems.length >= 2,
      };
    });
  return {
    enrollments,
    groups,
    total: enrollments.length + groups.reduce((n, g) => n + g.total, 0),
  };
}

export function summarizeBulkResult(results: BulkApprovalResult[] | null): { total: number; succeeded: number; failed: Array<{ item: PendingDecisionItem; error: unknown }>; firstError: unknown } {
  const list = results || [];
  let succeeded = 0;
  const failed: Array<{ item: PendingDecisionItem; error: unknown }> = [];
  for (const r of list) {
    if (r && r.ok) succeeded += 1;
    else if (r) failed.push({ item: r.item, error: r.error || null });
  }
  return {
    total: list.length,
    succeeded,
    failed,
    firstError: failed.length ? failed[0].error : null,
  };
}

export function focusAfterGroupBulk(groups: PendingGroup[] | null, groupKey: string): string {
  const list = groups || [];
  const idx = list.findIndex((g) => g.key === groupKey);
  if (idx < 0) return 'title';
  const next = list[idx + 1] || list[idx - 1] || null;
  if (!next) return 'title';
  if (next.canBulkApprove) return `pending-bulk|${next.key}`;
  return next.items.length ? `pending|${next.items[0].id}` : 'title';
}
