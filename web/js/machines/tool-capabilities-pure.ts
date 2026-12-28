export type CapabilityFilters = {
  onlyMissing: boolean;
  machineId: string;
  subject: string;
  tool: string;
  query: string;
};

export type CapMachineColumn = {
  id: number | string;
  host?: object | null;
};

export type CapabilityRow = {
  id: string;
  subject: string;
  name: string | null;
  answers: Map<string, string>;
  details: Map<string, object>;
  differs: boolean;
  hasMissing: boolean;
};

export type CapabilityToolRow = {
  tool: string;
  cells: Map<string | number, unknown>;
};

import { foldCard } from './machines-pure.ts';
import { SUBJECTS } from './tool-sheet-pure.ts';

export const DEFAULT_CAP_FILTERS = Object.freeze({
  onlyMissing: false,
  machineId: 'all',
  subject: 'all',
  tool: 'all',
  query: '',
});

// Only unsupported counts as a real lack; unavailable, not_applicable and unseen never do.
const isMissingStatus = (status: string | undefined): boolean => status === 'unsupported';

const isHost = (host: object | null | undefined): host is object => !!host;

export function reconcileCapFilters(
  prev: CapabilityFilters | null | undefined,
  { machineIds = [], tools = [], subjects = [] }: { machineIds?: Array<number | string>; tools?: string[]; subjects?: string[] } = {},
): CapabilityFilters {
  const p: Partial<CapabilityFilters> = prev && typeof prev === 'object' ? prev : {};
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

function hasActiveCapFilters(filters: CapabilityFilters | null): boolean {
  if (!filters) return false;
  return !!filters.onlyMissing
    || (filters.machineId != null && filters.machineId !== 'all')
    || (filters.subject != null && filters.subject !== 'all')
    || (filters.tool != null && filters.tool !== 'all')
    || String(filters.query || '').trim() !== '';
}

export function machinesForCapFilter(columns: CapMachineColumn[] | null, machineId: string): Array<object> {
  const list = columns || [];
  if (!machineId || machineId === 'all') return list.map((c) => c.host).filter(isHost);
  const found = list.find((c) => String(c.id) === String(machineId));
  return found && found.host ? [found.host] : list.map((c) => c.host).filter(isHost);
}

export function toolsForCapFilter(toolRows: CapabilityToolRow[] | null, machineId: string): string[] {
  const rows = toolRows || [];
  if (!machineId || machineId === 'all') return rows.map((r) => r.tool);
  const onMachine = rows.filter((r) => [...r.cells.keys()].some((id) => String(id) === String(machineId))).map((r) => r.tool);
  return onMachine.length ? onMachine : rows.map((r) => r.tool);
}

export function availableSubjects(rows: CapabilityRow[] | null): string[] {
  const present = new Set((rows || []).map((r) => r.subject));
  return SUBJECTS.filter((s) => present.has(s));
}

export function toolLackCounts(rows: CapabilityRow[] | null, tools: string[] | null): Array<{ tool: string; missing: number; unavailable: number; yes: number; total: number }> {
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

export function filterCapabilityRows(
  rows: CapabilityRow[] | null,
  filters: CapabilityFilters | null = DEFAULT_CAP_FILTERS,
  { tools = [], nameOf = null, detailOf = null }: { tools?: string[]; nameOf?: ((row: CapabilityRow) => string) | null; detailOf?: ((row: CapabilityRow) => string) | null } = {},
): { rows: CapabilityRow[]; activeTools: string[]; missingRowCount: number; hasActiveFilters: boolean } {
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
