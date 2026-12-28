import { contextAlerts } from '../sessions/sessions-pure.ts';

export type PushedSession = import('../../../tests/front/types/api.generated.js').DomainLiveSessionValue;
export type Measures = import('../../../tests/front/types/api.generated.js').Apiv3SessionMetricsView;

export interface HeldSession {
  session_id?: number | null;
  id?: number;
  metrics?: Measures | null;
  compaction_requested?: number | null;
}

export function concerns(scope: { only?: number[] } | null | undefined, ids: Set<number> | null): boolean {
  return !scope || !scope.only || !ids || scope.only.some((id) => ids.has(id));
}

const inAlert = (row: HeldSession) => contextAlerts([{ ...row, session_id: row.session_id ?? undefined }]).length > 0;

export function forYouSessionIds(data: Record<string, unknown> | null | undefined): Set<number> | null {
  if (!data) return null;
  const ids = new Set<number>();
  const walk = (node: unknown) => {
    if (Array.isArray(node)) { node.forEach(walk); return; }
    if (!node || typeof node !== 'object') return;
    for (const [key, value] of Object.entries(node)) {
      if (key === 'session_id' && typeof value === 'number') ids.add(value);
      else if (key !== 'context_sessions') walk(value);
    }
  };
  walk(data);
  const measured = (data.context_sessions || []) as HeldSession[];
  for (const row of measured) {
    if (typeof row.session_id === 'number' && (inAlert(row) || row.compaction_requested != null)) {
      ids.add(row.session_id);
    }
  }
  return ids;
}

export function applyForYouValues(
  data: { context_sessions?: HeldSession[]; compactions?: HeldSession[] },
  pushed: PushedSession[],
  asked: Set<number>,
): { reread: boolean; changed: boolean } {
  let reread = false;
  let changed = false;
  for (const value of pushed) {
    const id = value.session_id;
    const row = (data.context_sessions || []).find((x) => x.session_id === id);
    const alert = inAlert({ ...row, ...value });
    if (!alert) asked.delete(id);
    if (row) {
      if ((row.compaction_requested ?? null) !== value.compaction_requested
        || inAlert(row) !== alert) {
        reread = true;
        continue;
      }
      row.metrics = value.metrics;
      changed = true;
    } else if (alert && !asked.has(id)) {
      asked.add(id);
      reread = true;
    }
    const compaction = value.compaction_requested == null ? null
      : (data.compactions || []).find((c) => c.id === value.compaction_requested);
    if (compaction) {
      compaction.metrics = value.metrics;
      changed = true;
    }
  }
  return { reread, changed };
}

export function applyThreadValues(participants: HeldSession[], pushed: PushedSession[]): HeldSession[] {
  const changed = [];
  for (const value of pushed) {
    for (const p of participants) {
      if (p.session_id !== value.session_id) continue;
      p.metrics = value.metrics;
      changed.push(p);
    }
  }
  return changed;
}
