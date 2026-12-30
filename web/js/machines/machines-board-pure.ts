import { compareText } from '../core/formats-pure.ts';
import { isMine, launchesElsewhere, machineHealth, repoWaits, unreadAt, unreadParts } from './machines-view-pure.ts';
import type { InvMachine } from './machines-inventory-types.ts';
import type { MachinesMachineRecordJSON } from '../../../tests/front/types/api.generated.js';

export type BoardRepo = {
  ignored?: boolean;
  checked?: boolean;
  name?: string | null;
  key?: string | null;
  path?: string | null;
};

export type BoardHost = InvMachine;

export type BoardToken = MachinesMachineRecordJSON;

export type BoardCardIn = {
  host?: BoardHost | null;
  token?: BoardToken | null;
};

export type BoardColumn = {
  id: string | number;
  name?: string | null;
  host?: BoardHost | null;
  token: BoardToken | null;
  mine: boolean;
  owner: string | null;
  health: string;
  unread: string[];
};

export type MachineTrustRoot = {
  state?: string | null;
  trust_new?: boolean | null;
  path?: string | null;
};

export type MachineTrust = {
  state: string;
  roots: MachineTrustRoot[];
  trusted: string[];
};

export type BoardToolEntry = {
  etat?: string;
  outil?: string;
  version?: string | null;
  deprecie?: boolean;
  account?: string | number | null;
  decidedBy?: string | null;
  decidedAt?: string | null;
};

export type BoardToolCell = {
  state: string;
  version?: string | null;
  fixed: boolean;
  account?: string | number | null;
  decidedBy?: string | null;
  decidedAt?: string | null;
};

export type BoardToolRow = {
  tool: string;
  deprecated: boolean;
  cells: Map<string | number, BoardToolCell>;
};

export type BoardProjectCell = {
  state: string;
  repos: BoardRepo[];
};

export type BoardProjectRow = {
  key: string;
  name?: string | null;
  cells: Map<string | number, BoardProjectCell>;
};

export type PendingItemIn = {
  id?: string;
  kind?: string;
  key?: string;
  label?: string;
  machineId?: string | number;
};

export type PendingRow = {
  id?: string;
  kind?: string;
  key?: string;
  label?: string;
  machineId?: string | number;
  items: Map<string | number, PendingItemIn>;
  enrollment: PendingItemIn | null;
};

export type BoardSession = {
  declaration?: { tool?: string | null } | null;
  agent_type?: string | null;
  state?: string | null;
  repo?: string;
  capabilities?: Record<string, unknown> | null;
};

const byText = (a: unknown, b: unknown): number => compareText(a, b, { sensitivity: 'base' });

export function boardColumns(cards: BoardCardIn[] | null | undefined, unread: readonly string[] = []) {
  const all = (cards || []).map(({ host, token }) => {
    const mine = host ? isMine(host) : !!token && token.mine !== false;
    const parts = unreadParts(unread, host && host.unread);
    const id = host ? host.id : token && token.id;
    return { id: id ?? '', name: host ? host.machine : token && token.name, host, token: token || null,
      mine, owner: mine ? null : (host && host.owner) || null,
      health: unreadAt('state', parts) ? 'unread' : machineHealth(host), unread: parts };
  });
  return [...all.filter((c) => c.mine),
    ...all.filter((c) => !c.mine).sort((a, b) => byText(a.owner || '', b.owner || ''))];
}

export function trustOf(p: { inventory?: { roots?: MachineTrustRoot[] | null } | null } | null | undefined): MachineTrust | null {
  const roots = ((p && p.inventory && p.inventory.roots) || []).filter((r) => r && r.state === 'confirmed');
  if (!roots.length) return null;
  const trusted: string[] = roots.filter((r) => r.trust_new).map((r) => r.path || '');
  return { state: !trusted.length ? 'off' : trusted.length === roots.length ? 'on' : 'partial', roots, trusted };
}

export function folderName(path: string | null | undefined): string {
  const parts = String(path || '').split(/[\\/]/).filter(Boolean);
  return parts.length ? parts[parts.length - 1] : String(path || '');
}

export function anyLaunchRight(columns: Array<{ host?: BoardHost | null }> | null | undefined, machines: Array<{ id?: string | number; mine?: boolean }> | null | undefined): boolean {
  return (columns || []).some((c) => c.host && launchesElsewhere(c.host, machines) !== null);
}

function toolState(entry: BoardToolEntry | null | undefined): string {
  if (!entry) return 'none';
  const st = entry.etat;
  if (st === 'absent' || st === 'removed') return 'none';
  if (st === 'excluded') return 'off';
  if (st === 'detected') return 'new';
  return 'on';
}

const places = (cells: Map<string | number, BoardToolCell>): number => [...cells.values()].filter((x) => x.state !== 'none').length;

export function toolRows(columns: Array<{ id: string | number; host?: BoardHost | null; mine?: boolean }> | null | undefined, toolsOf: (host: BoardHost) => BoardToolEntry[], nameOf: (tool: string) => string = (t) => t): BoardToolRow[] {
  const rows: Map<string, BoardToolRow> = new Map();
  for (const c of columns || []) {
    for (const o of c.host ? toolsOf(c.host) : []) {
      const state = toolState(o);
      if (state === 'none' || !o.outil) continue;
      let row = rows.get(o.outil);
      if (!row) {
        row = { tool: o.outil, deprecated: false, cells: new Map() };
        rows.set(o.outil, row);
      }
      row.deprecated = row.deprecated || !!o.deprecie;
      row.cells.set(c.id, { state: state === 'new' && !c.mine ? 'off' : state, version: o.version || null,
        fixed: !o.etat, account: o.account ?? null, decidedBy: o.decidedBy || null, decidedAt: o.decidedAt || null });
    }
  }
  return [...rows.values()].sort((a, b) => (Number(a.deprecated) - Number(b.deprecated))
    || (places(b.cells) - places(a.cells)) || byText(nameOf(a.tool), nameOf(b.tool)));
}

export function nonNativeProvider(tool: string, provider: string | null | undefined, nativeOf?: ((tool: string) => string | null | undefined) | null): string | null {
  if (!provider) return null;
  const native = nativeOf ? nativeOf(tool) : null;
  return native && provider === native ? null : provider;
}

export function projectRows(columns: Array<{ id: string | number; host?: BoardHost | null; mine?: boolean }> | null | undefined): BoardProjectRow[] {
  const rows: Map<string, BoardProjectRow> = new Map();
  for (const c of columns || []) {
    for (const d of (c.host && c.host.repositories) || []) {
      if (d.ignored && !d.checked) continue;
      const name = d.name || d.key;
      const key = String(name).toLowerCase();
      let row = rows.get(key);
      if (!row) {
        row = { key, name, cells: new Map() };
        rows.set(key, row);
      }
      const cells = row.cells;
      let cell = cells.get(c.id);
      if (!cell) {
        cell = { state: 'off', repos: [] };
        cells.set(c.id, cell);
      }
      cell.repos.push(d);
      if (d.checked) cell.state = 'on';
      else if (cell.state !== 'on' && c.mine && repoWaits(d)) cell.state = 'new';
    }
  }
  return [...rows.values()].sort((a, b) => (b.cells.size - a.cells.size) || byText(a.name, b.name));
}

export function ignoredRepos(p: { repositories?: BoardRepo[] | null } | null | undefined): BoardRepo[] {
  return ((p && p.repositories) || []).filter((d) => d.ignored && !d.checked)
    .sort((a, b) => byText(a.name || a.key, b.name || b.key));
}

export const sessionTool = (s: BoardSession): string | null | undefined => (s.declaration && s.declaration.tool) || s.agent_type;

const STOPPED_WITH_PROJECT = new Set(['cursor-agent', 'gemini', 'grok', 'opencode', 'pi', 'dsh', 'vibe']);
// Server compares project names normalizing '-' and '_' ("my-app" == "my_app").
const sameName = (name: string | null | undefined): string => String(name || '').trim().toLowerCase().replaceAll('-', '_');

export function toolSessions(p: { sessions?: BoardSession[] | null } | null | undefined, tool: string): number {
  return ((p && p.sessions) || []).filter((s) => sessionTool(s) === tool).length;
}

export function projectSessions(p: { sessions?: BoardSession[] | null } | null | undefined, name: string | null | undefined): { n: number; stopped: number } {
  const key = sameName(name);
  const tools = ((p && p.sessions) || []).filter((s) => sameName(s.repo) === key).map(sessionTool);
  return { n: tools.length, stopped: tools.filter((t) => STOPPED_WITH_PROJECT.has(t || '')).length };
}
