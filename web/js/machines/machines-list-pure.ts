import type { MachineChoiceBody } from './machines-view-pure.ts';
import type { BoardColumn, BoardHost } from './machines-board-pure.ts';

export type MachineListViewState = {
  openMachine: string | number | null;
  openTab: string;
  machineQuery: string;
  projectQuery: string;
  projectFilterShown: boolean;
  status: string;
  showRights: boolean;
  limit: number;
};

export type PendingDecisionItem = {
  id: string;
  kind: string;
  machineId?: string | number | null;
  machine: string | undefined;
  label: string | undefined;
  enabled?: boolean;
  body?: MachineChoiceBody | null;
};

export type MachineToolCell = {
  outil: string;
  etat?: string;
};

export type MachineHost = BoardHost;

export type MachineColumn = BoardColumn;

import { foldCard } from './machines-pure.ts';

const MACHINE_TABS = ['tools', 'projects', 'rights', 'advanced'];

const MACHINE_STATUS_FILTERS = ['all', 'live', 'away', 'pending'];

/** Whether `value` is one of `list`'s entries (a type guard for the lists above). */
const isOneOf = <T extends string>(list: readonly T[], value: unknown): value is T => list.some((entry) => entry === value);

export const MACHINES_PAGE_SIZE = 25;

// ids == null keeps all values when restoring from sessionStorage before the first fetch.
export function mergeListViewState(prev: MachineListViewState | null | undefined, ids?: Array<string | number> | null): MachineListViewState {
  const p: Partial<MachineListViewState> = prev && typeof prev === 'object' ? prev : {};
  const here = (id: string | number | null | undefined) => id != null && (ids == null || ids.some((x) => String(x) === String(id)));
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

export function pendingCountByMachine(pendingList: PendingDecisionItem[] | null): Map<string | number, number> {
  const counts: Map<string | number, number> = new Map();
  for (const x of pendingList || []) {
    if (!x || x.kind === 'enrollment' || x.machineId == null) continue;
    counts.set(x.machineId, (counts.get(x.machineId) || 0) + 1);
  }
  return counts;
}

export function machineCounters(column: MachineColumn | null | undefined, toolsOf?: ((host: MachineHost) => MachineToolCell[]) | null): { tools: number; totalTools: number; projects: number; totalProjects: number; sessions: number } {
  const host = column && column.host;
  if (!host) return { tools: 0, totalTools: 0, projects: 0, totalProjects: 0, sessions: 0 };
  const allTools = toolsOf ? toolsOf(host).filter((o) => !!o && !new Set(['absent', 'removed']).has(o.etat || '')) : [];
  const activeTools = allTools.filter((o) => o.etat !== 'excluded');
  const repos = host.repositories || [];
  const visibleRepos = repos.filter((d) => !d.missing && !(d.ignored && !d.checked));
  const approvedRepos = visibleRepos.filter((d) => !!d.checked);
  return {
    tools: activeTools.length,
    totalTools: allTools.length,
    projects: approvedRepos.length,
    totalProjects: visibleRepos.length,
    sessions: (host.sessions || []).length,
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

export type LaunchScopeInput = { state: string; launchable: number; projects: number } | null | undefined;

export function launchScopeLine(scope: LaunchScopeInput): { key: 'machines.launch_all' | 'machines.launch_some' | 'machines.launch_none'; n: number; m: number } | null {
  if (!scope) return null;
  if (scope.state === 'none') return { key: 'machines.launch_none', n: 0, m: 0 };
  if (scope.state === 'all') return { key: 'machines.launch_all', n: scope.launchable, m: scope.projects };
  if (scope.state === 'some') return { key: 'machines.launch_some', n: scope.launchable, m: scope.projects };
  return null;
}
