import { foldCard, underRoot } from './machines-pure.ts';
import { compareText, formatDateTime } from '../core/formats-pure.ts';
import type { Apiv3MachineOverview, Apiv3MachineRepository, DomainChoiceKind } from '../../../tests/front/types/api.generated.js';

export interface MachineChoiceBody {
  kind: DomainChoiceKind;
  key: string;
}

/** A machine of the Machines directory, as \`GET /api/v3/machines\` serves it. */
export type DirectoryMachine = Apiv3MachineOverview;
/** A repository of a machine, as the directory serves it. */
export type DirectoryRepository = Apiv3MachineRepository;

export type ToolInstall = {
  tool?: string;
  version?: string | null;
  state?: string;
  installed?: boolean | null;
};

export type TrustRootIn = {
  state?: string;
  path?: string;
  trust_new?: boolean;
};

export type RepoLike = {
  declared?: boolean;
  checked?: boolean;
  state?: string;
  ignored?: boolean;
  key?: string;
  path?: string;
  name?: string;
  tools?: string[] | null;
};

export type MachineView = {
  id?: string | number;
  machine?: string;
  mine?: boolean;
  pending_project_commands?: number;
  connector?: { alive?: boolean } | null;
  access_cut?: boolean;
  sessions?: unknown[] | null;
  launches_elsewhere?: boolean;
  installations?: ToolInstall[] | null;
  inventory?: { tools?: ToolInstall[] | null; roots?: TrustRootIn[] | null } | null;
  repositories?: RepoLike[] | null;
  unread?: string[];
};

export type PendingActionItem = {
  id: string;
  kind: string;
  machine: string | undefined;
  label: string | undefined;
  machineId?: string | number;
  key?: string;
  detail?: string | null;
  at?: string | null;
  body: MachineChoiceBody | null;
  enabled: boolean;
  reason: string | null;
  root?: string | null;
  tools?: string[];
};

export type EnrollmentReq = {
  user_code?: string;
  machine?: string;
  requested_at?: string;
};

export type EnrollmentsDesk = {
  pending?: { items?: EnrollmentReq[] } | null;
};

export type SavedElementState = {
  value?: string;
  start?: number;
  end?: number;
  open?: boolean;
  hidden?: boolean;
};

export type TypingSkipInput = {
  tick?: boolean;
  typing?: boolean;
  waitingSince?: number | null;
  now?: number;
};

export type SameSkipInput = {
  tick?: boolean;
  rendered?: boolean;
  same?: boolean;
  renderedAt?: number;
  now?: number;
};

export type FilterVisibleInput = {
  n?: number;
  query?: string;
  focused?: boolean;
  wasShown?: boolean;
};

export type ViewState = {
  sel: unknown;
  panel: { id: unknown; kind: string } | null;
  query: string;
  shown: boolean;
};

// Skip rebuild on identical snapshot and defer while typing (bounded in time: 20s poll / 120s with SSE).
const MAX_TYPING_WAIT_MS = 60000;

export const MAX_SAME_AGE_MS = 5 * 60000;

/**
 * Strip top-level now which changes on every server answer.
 */
export function snapshotOf(directory: unknown, ...rest: unknown[]): string {
  const d = directory && typeof directory === 'object' ? { ...directory, now: undefined } : directory;
  return JSON.stringify([d, ...rest]);
}

export function sameSnapshot(prev: unknown, next: unknown): boolean {
  return typeof prev === 'string' && typeof next === 'string' && prev === next;
}

export function typingSkip({ tick, typing, waitingSince = null, now = 0 }: TypingSkipInput = {}): boolean {
  if (!tick || !typing) return false;
  return waitingSince == null || now - waitingSince < MAX_TYPING_WAIT_MS;
}

export function sameSkip({ tick, rendered, same, renderedAt = 0, now = 0 }: SameSkipInput = {}): boolean {
  return !!tick && !!rendered && !!same && now - renderedAt < MAX_SAME_AGE_MS;
}

export function restorable(saved: { value?: unknown; start?: number | null; end?: number | null; open?: unknown; hidden?: unknown } | null | undefined, kind: string): { value: string; start: number; end: number } | { open: boolean } | { hidden: boolean } | null {
  if (!saved) return null;
  if (kind === 'field' && typeof saved.value === 'string') {
    const n = saved.value.length;
    const clamp = (x: number | null | undefined) => (Number.isInteger(x) ? Math.max(0, Math.min(n, Number(x))) : n);
    return { value: saved.value, start: clamp(saved.start), end: clamp(saved.end) };
  }
  if (kind === 'fold' && typeof saved.open === 'boolean') return { open: saved.open };
  if (kind === 'box' && typeof saved.hidden === 'boolean') return { hidden: saved.hidden };
  return null;
}

const UNREAD_PLACES = Object.freeze({
  tools: ['installations', 'machine_choices'],
  projects: ['installations', 'machine_choices', 'ignored_repositories', 'project_index'],
  sessions: ['open_sessions'],
  state: ['token_activity'],
  folders: ['machine_choices', 'confirmed_roots'],
  accounts: ['tool_accounts', 'account_choices', 'quotas', 'account_aliases'],
  token: ['machine_tokens'],
  identities: ['agent_identities'],
  merged: ['merge_targets'],
});

export type UnreadPlace = keyof typeof UNREAD_PLACES;

export const UNREAD_LABELS = Object.freeze({
  tools: 'machines.tools',
  projects: 'machines.repos',
  sessions: 'machines.unread_sessions',
  state: 'machines.unread_state',
  folders: 'machines.folders',
  accounts: 'machines.accounts',
  token: 'machines.unread_token',
  identities: 'machines.unread_identities',
  merged: 'machines.unread_merged',
});

export function unreadParts(...lists: Array<readonly string[] | null | undefined>): string[] {
  return [...new Set(lists.flatMap((l) => l || []))];
}

export function unreadAt(place: UnreadPlace, parts: readonly string[] | null | undefined): boolean {
  return (parts || []).some((x) => UNREAD_PLACES[place].includes(x));
}

export function unreadPlaces(parts: readonly string[]): UnreadPlace[] {
  // Keys of UNREAD_PLACES are typed as strings by Object.keys.
  return (Object.keys(UNREAD_PLACES) as UnreadPlace[]).filter((p) => unreadAt(p, parts));
}

export function pendingUnread(parts: readonly string[] | null | undefined): boolean {
  return unreadAt('tools', parts) || unreadAt('projects', parts) || unreadAt('folders', parts)
    || (parts || []).includes('project_commands');
}

// Another owner's machine (mine: false) never enters pending: choices are owner-only.
export const PENDING_KINDS = ['enrollment', 'tool', 'root', 'repository'];

export const isMine = (p: { mine?: boolean } | null | undefined): boolean => !!p && p.mine !== false;

/**
 * Dead connector keeps choices: recorded by server and applied at once, never sent to connector.
 */
function gestureState(p: { connector?: unknown } | null | undefined) {
  return p && p.connector ? { enabled: true, reason: null } : { enabled: false, reason: 'machines.no_service_tip' };
}

export function toolStates(p: { installations?: ToolInstall[] | null; inventory?: { tools?: ToolInstall[] | null } | null } | null | undefined) {
  const out: Map<string, { tool: string; version: string | null; state: string }> = new Map();
  for (const i of (p && p.installations) || []) {
    if (i.tool) out.set(i.tool, { tool: i.tool, version: i.version || null, state: i.state || '' });
  }
  for (const o of (p && p.inventory && p.inventory.tools) || []) {
    if (!o.tool) continue;
    const cur = out.get(o.tool);
    const isAbsent = o.installed === false || o.state === 'absent';
    const nextState = o.state === 'removed' ? 'removed' : isAbsent ? 'absent' : (o.state || '');
    if (!cur) out.set(o.tool, { tool: o.tool, version: o.version || null, state: nextState });
    else {
      if (cur.state !== 'absent' && cur.state !== 'removed') cur.state = nextState;
      if (!cur.version) cur.version = o.version || null;
    }
  }
  return [...out.values()];
}

export const repoWaits = (d: { declared?: boolean | null; checked?: boolean | null; state?: string | null; ignored?: boolean | null } | null | undefined): boolean => !!d && d.declared !== false && !d.checked && d.state !== 'excluded' && !d.ignored;

const byText = (a: unknown, b: unknown): number => compareText(a, b, { sensitivity: 'base' });

export function pendingActions(machines: MachineView[] | null | undefined, accountsById: unknown, enrollments: EnrollmentsDesk | null | undefined, unread: readonly string[] = []) {
  const out: PendingActionItem[] = [];
  for (const e of (enrollments && enrollments.pending && enrollments.pending.items) || []) {
    out.push({ id: `enrollment||${e.user_code}`, kind: 'enrollment', machine: e.machine || '', key: e.user_code,
      label: e.machine || e.user_code, detail: e.user_code, at: e.requested_at || null, body: null, enabled: true, reason: null });
  }
  for (const p of machines || []) {
    if (!isMine(p) || (p.connector && p.connector.alive === false)) continue;
    const g = gestureState(p);
    const parts = unreadParts(unread, p.unread);
    const base = { machineId: p.id, machine: p.machine, enabled: g.enabled, reason: g.reason };
    const roots = ((p.inventory && p.inventory.roots) || []).filter((r) => r && r.state === 'confirmed').map((r) => r.path);
    for (const d of p.repositories || []) {
      if (!repoWaits(d) || unreadAt('projects', parts)) continue;
      out.push({ ...base, id: `repository|${p.machine}|${d.key}`, kind: 'repository', key: d.key, label: d.name || d.key,
        detail: d.path || d.key, tools: d.tools || [],
        root: underRoot(d.key || d.path, roots),
        // API always sends a repository key; typing keeps it optional for old rows.
        body: { kind: 'repository', key: (d.key as string) } });
    }
    for (const o of toolStates(p)) {
      if (o.state !== 'detected' || unreadAt('tools', parts)) continue;
      out.push({ ...base, id: `tool|${p.machine}|${o.tool}`, kind: 'tool', key: o.tool, label: o.tool,
        detail: o.version, body: { kind: 'tool', key: o.tool } });
    }
    for (const r of (p.inventory && p.inventory.roots) || []) {
      if (!r || r.state !== 'detected' || unreadAt('folders', parts)) continue;
      out.push({ ...base, id: `root|${p.machine}|${r.path}`, kind: 'root', key: r.path, label: r.path, detail: null,
        // API always sends a root path; typing keeps it optional for old rows.
        body: { kind: 'root', key: (r.path as string) } });
    }
  }
  const rank = (k: string): number => PENDING_KINDS.indexOf(k);
  return out.sort((a, b) => (rank(a.kind) - rank(b.kind)) || byText(a.machine, b.machine) || byText(a.label, b.label));
}

export function focusAfter(list: { id: string }[] | null | undefined, id: string) {
  const l = list || [];
  const i = l.findIndex((x) => x.id === id);
  if (i < 0) return null;
  if (i + 1 < l.length) return l[i + 1].id;
  return i > 0 ? l[i - 1].id : null;
}

const FILTER_FROM = 8;

export function machineHealth(p: { access_cut?: boolean; sessions?: Array<unknown> | null; connector?: { alive?: boolean } | null } | null | undefined): string {
  const c = p && p.connector;
  if (p && p.access_cut) return 'cut';
  if (c) return c.alive ? 'live' : 'away';
  return p && (p.sessions || []).length ? 'no_service' : 'declared_only';
}

export function launchesElsewhere(p: { id?: string | number; mine?: boolean; launches_elsewhere?: unknown } | null | undefined, machines: Array<{ id?: string | number; mine?: boolean }> | null | undefined): boolean | null {
  if (!p || typeof p.launches_elsewhere !== 'boolean') return null;
  return (machines || []).some((m) => m.id !== p.id && isMine(m)) ? p.launches_elsewhere : null;
}

export function filterItems<T>(items: T[] | null | undefined, query: string, fields: (x: T) => Array<string | null | undefined>): T[] {
  const q = foldCard(query).trim();
  if (!q) return items || [];
  return (items || []).filter((x) => fields(x).filter(Boolean).some((v) => foldCard(v).includes(q)));
}

// Once shown, stays while holding a query or focus so it does not vanish between refreshes.
export function filterVisible({ n = 0, query = '', focused = false, wasShown = false } = {}) {
  return n >= FILTER_FROM || (wasShown && (String(query).trim() !== '' || focused));
}

export type OwnerlessScopeIn = {
  name: string;
  kind: string;
  started_at?: string;
  memory_bytes?: number;
  processes: number;
  main_process: string;
};

export function scopesView(scopes?: { state: string; items?: OwnerlessScopeIn[] | null } | null, declaredAt?: string | null) {
  if (!scopes) return null;
  if (scopes.state !== 'ok') {
    const notice = scopes.state === 'not_applicable' ? 'machines.scopes_not_applicable' : 'machines.scopes_unreadable';
    return { notice, items: [], readAt: null };
  }
  const items = (scopes.items || []).map((s) => ({
    name: s.name,
    kindKey: s.kind === 'shared' ? 'machines.scope_shared' : 'machines.scope_leftover',
    startedAt: s.started_at || null,
    memory: s.memory_bytes ?? null,
    processes: s.processes,
    mainProcess: s.main_process,
    command: `systemctl --user status ${s.name}.scope`,
  }));
  const read = new Date(declaredAt || '');
  return { notice: null, items, readAt: Number.isNaN(read.getTime()) ? null : formatDateTime(read) };
}
