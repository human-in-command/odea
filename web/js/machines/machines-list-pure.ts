import type { MachineChoiceBody } from './machines-view-pure.ts';
import type { BoardColumn, BoardHost } from './machines-board-pure.ts';

export type MachineListViewState = {
  openRights: Record<string, string>;
  machineQuery: string;
  projectQuery: string;
  projectFilterShown: boolean;
  status: string;
  limit: number;
};

export type MachineToolCell = {
  outil: string;
  etat?: string;
};

export type MachineHost = BoardHost;

export type MachineColumn = BoardColumn;

import { foldCard } from './machines-pure.ts';

const MACHINE_RIGHTS = ['launch', 'elsewhere', 'new'];

const MACHINE_STATUS_FILTERS = ['all', 'live', 'away', 'pending'];

/** Whether `value` is one of `list`'s entries (a type guard for the lists above). */
const isOneOf = <T extends string>(list: readonly T[], value: unknown): value is T => list.some((entry) => entry === value);

export const MACHINES_PAGE_SIZE = 25;

export const MACHINE_SEARCH_FROM = 8;

export const showsMachineSearch = (count: number): boolean => count >= MACHINE_SEARCH_FROM;

// ids == null keeps all values when restoring from sessionStorage before the first fetch.
export function mergeListViewState(prev: MachineListViewState | null | undefined, ids?: Array<string | number> | null): MachineListViewState {
  const p: Partial<MachineListViewState> = prev && typeof prev === 'object' ? prev : {};
  const here = (id: string | number | null | undefined) => id != null && (ids == null || ids.some((x) => String(x) === String(id)));
  const openRights = Object.fromEntries(Object.entries(p.openRights && typeof p.openRights === 'object' ? p.openRights : {})
    .filter(([id, kind]) => here(id) && isOneOf(MACHINE_RIGHTS, kind)));
  const status = isOneOf(MACHINE_STATUS_FILTERS, p.status) ? p.status : 'all';
  const rawLimit = typeof p.limit === 'number' && Number.isInteger(p.limit) && p.limit >= MACHINES_PAGE_SIZE ? p.limit : MACHINES_PAGE_SIZE;
  return {
    openRights,
    machineQuery: typeof p.machineQuery === 'string' ? p.machineQuery : '',
    projectQuery: typeof p.projectQuery === 'string' ? p.projectQuery : '',
    projectFilterShown: p.projectFilterShown === true,
    status,
    limit: rawLimit,
  };
}

export function statusFilterCounts(columns: MachineColumn[] | null, pendingCounts?: Map<string | number, number> | null): { total: number; live: number; away: number; pending: number } {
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

export function filterMachineColumns(columns: MachineColumn[] | null, { query = '', status = 'all', pendingCounts = null, toolsOf = null }: { query?: string; status?: string; pendingCounts?: Map<string | number, number> | null; toolsOf?: ((host: MachineHost) => MachineToolCell[]) | null } = {}): MachineColumn[] {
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

export function paginateMachines(columns: MachineColumn[] | null, limit: number = MACHINES_PAGE_SIZE): { visible: MachineColumn[]; remaining: number; total: number } {
  const list = columns || [];
  const cap = Number.isInteger(limit) && limit > 0 ? limit : MACHINES_PAGE_SIZE;
  const visible = list.slice(0, cap);
  return {
    visible,
    remaining: Math.max(0, list.length - visible.length),
    total: list.length,
  };
}
