import type {
  Apiv3DecisionDelegationKind,
  Apiv3DecisionDelegationStatus,
  Apiv3MachineOverview,
  SessionCandidatesResponse,
  UiDecisionDelegationItemJSON,
} from '../../../tests/front/types/api.generated.js';
import { compareText, formatShortDateTime } from '../core/formats-pure.ts';
import { instanceToIso, toLocalField } from '../core/layout-pure.ts';
import { currentAppLanguage, translate } from '../i18n/i18n-pure.ts';

export const DELEGATION_KINDS: readonly Apiv3DecisionDelegationKind[] = Object.freeze(['accept_free_tool'] as const);
export const DELEGATION_STATUSES: readonly Apiv3DecisionDelegationStatus[] = Object.freeze(['active', 'expired', 'withdrawn'] as const);
export const DELEGATION_MAX_DAYS = 30;
export const DELEGATION_MAX_MS = DELEGATION_MAX_DAYS * 24 * 60 * 60 * 1000;
export const DELEGATION_PRESET_DAYS: readonly number[] = Object.freeze([1, 7, 30] as const);

const DELEGATION_DEFAULT_DAYS = 7;
const DELEGATION_SAFETY_MARGIN_MS = 60 * 1000;

const STATUS_KEYS: Readonly<Record<Apiv3DecisionDelegationStatus, string>> = Object.freeze({
  active: 'machines.delegation_status_active',
  expired: 'machines.delegation_status_expired',
  withdrawn: 'machines.delegation_status_withdrawn',
});

const STATUS_RANK: Readonly<Record<string, number>> = Object.freeze({
  active: 0,
  expired: 1,
  withdrawn: 2,
});

const EXCLUDED_AGENT_TYPES = new Set(['human', 'gateway']);

export type DelegationAgentOption = {
  handle: string;
  name: string;
  machine: string;
};

export type DelegationMachineOption = {
  id: number;
  name: string;
  health: string;
};

export type DelegationMachineColumnLike = {
  id: string | number;
  name?: string | null;
  mine: boolean;
  health: string;
  host?: { kind?: string | null } | null;
  token?: { is_operator?: boolean | null; retired_at?: string | null } | null;
};

export type DelegationCreatePayload = {
  agent: string;
  kind: Apiv3DecisionDelegationKind;
  machine_ids: number[];
  expires_at: string;
};

export type DelegationUpdatePayload = {
  machine_ids?: number[];
  expires_at?: string;
};

export type ValidationResult<T> = { ok: true; value: T } | { ok: false; errorKey: string };

export type UpdateValidationResult =
  | { ok: true; changed: boolean; payload: DelegationUpdatePayload }
  | { ok: false; errorKey: string };

export type ToolDecisionTraceInput = {
  state?: string | null;
  decidedBy?: string | null;
  decidedAt?: string | null;
};

export type ToolDecisionTrace = {
  text: string;
  decidedBy: string;
  decidedAtText: string | null;
};

export function isDelegationKind(value: unknown): value is Apiv3DecisionDelegationKind {
  return typeof value === 'string' && (DELEGATION_KINDS as readonly string[]).includes(value);
}

export function isDelegationStatus(value: unknown): value is Apiv3DecisionDelegationStatus {
  return typeof value === 'string' && (DELEGATION_STATUSES as readonly string[]).includes(value);
}

export function delegationKindLabel(kind: string, lang?: string | null): string {
  const l = lang || currentAppLanguage();
  if (kind === 'accept_free_tool') return translate(l, 'machines.delegation_kind_accept_free_tool');
  return kind;
}

export function delegationStatusLabel(status: string, lang?: string | null): string {
  const l = lang || currentAppLanguage();
  return isDelegationStatus(status) ? translate(l, STATUS_KEYS[status]) : status;
}

export function canEditDelegation(item: Pick<UiDecisionDelegationItemJSON, 'status'> | null | undefined): boolean {
  return !!item && (item.status === 'active' || item.status === 'expired');
}

export function canWithdrawDelegation(item: Pick<UiDecisionDelegationItemJSON, 'status'> | null | undefined): boolean {
  return !!item && item.status === 'active';
}

export function formatDelegationTimestamp(iso: string | null | undefined, lang?: string | null): string | null {
  if (!iso || typeof iso !== 'string') return null;
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return null;
  return formatShortDateTime(date, lang);
}

export function delegationExpiryBounds(nowMs: number): { minLocal: string; maxLocal: string; defaultLocal: string } {
  const minMs = nowMs + DELEGATION_SAFETY_MARGIN_MS;
  const maxMs = nowMs + DELEGATION_MAX_MS - DELEGATION_SAFETY_MARGIN_MS;
  const defaultMs = nowMs + DELEGATION_DEFAULT_DAYS * 24 * 60 * 60 * 1000;
  return {
    minLocal: toLocalField(new Date(minMs).toISOString()),
    maxLocal: toLocalField(new Date(maxMs).toISOString()),
    defaultLocal: toLocalField(new Date(defaultMs).toISOString()),
  };
}

export function presetExpiryLocal(nowMs: number, days: number): string {
  const clamped = Math.max(1, Math.min(DELEGATION_MAX_DAYS, Math.floor(days)));
  const offsetMs = clamped >= DELEGATION_MAX_DAYS
    ? DELEGATION_MAX_MS - DELEGATION_SAFETY_MARGIN_MS
    : clamped * 24 * 60 * 60 * 1000;
  return toLocalField(new Date(nowMs + offsetMs).toISOString());
}

export function normalizeMachineIds(ids: ReadonlyArray<number | string> | null | undefined): number[] {
  const seen = new Set<number>();
  for (const raw of ids || []) {
    const n = typeof raw === 'number' ? raw : Number(String(raw).trim());
    if (Number.isInteger(n) && n > 0) seen.add(n);
  }
  return [...seen].sort((a, b) => a - b);
}

export function validateDelegationExpiry(expiresLocal: string | null | undefined, nowMs: number): ValidationResult<string> {
  const raw = String(expiresLocal || '').trim();
  if (!raw) return { ok: false, errorKey: 'machines.delegation_err_expiry_required' };
  const iso = instanceToIso(raw);
  if (!iso) return { ok: false, errorKey: 'machines.delegation_err_expiry_invalid' };
  const targetMs = Date.parse(iso);
  if (!Number.isFinite(targetMs)) return { ok: false, errorKey: 'machines.delegation_err_expiry_invalid' };
  if (targetMs <= nowMs) return { ok: false, errorKey: 'machines.delegation_err_expiry_past' };
  if (targetMs > nowMs + DELEGATION_MAX_MS) return { ok: false, errorKey: 'machines.delegation_err_expiry_max' };
  return { ok: true, value: iso };
}

export function buildCreateDelegationPayload(input: {
  agent?: string | null;
  kind?: string | null;
  machineIds?: ReadonlyArray<number | string> | null;
  expiresLocal?: string | null;
  nowMs: number;
}): ValidationResult<DelegationCreatePayload> {
  const agent = String(input.agent || '').trim();
  if (!agent) return { ok: false, errorKey: 'machines.delegation_err_agent_required' };
  const kind = input.kind == null ? 'accept_free_tool' : String(input.kind).trim();
  if (!isDelegationKind(kind)) return { ok: false, errorKey: 'machines.delegation_err_kind_invalid' };
  const machineIds = normalizeMachineIds(input.machineIds);
  if (!machineIds.length) return { ok: false, errorKey: 'machines.delegation_err_machines_required' };
  const expiry = validateDelegationExpiry(input.expiresLocal, input.nowMs);
  if (!expiry.ok) return expiry;
  return {
    ok: true,
    value: {
      agent,
      kind,
      machine_ids: machineIds,
      expires_at: expiry.value,
    },
  };
}

function sameIdList(a: readonly number[], b: readonly number[]): boolean {
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i += 1) {
    if (a[i] !== b[i]) return false;
  }
  return true;
}

export function buildUpdateDelegationPayload(
  current: Pick<UiDecisionDelegationItemJSON, 'status' | 'machines' | 'expires_at'>,
  input: {
    machineIds?: ReadonlyArray<number | string> | null;
    expiresLocal?: string | null;
    nowMs: number;
  },
): UpdateValidationResult {
  if (current.status === 'withdrawn') {
    return { ok: false, errorKey: 'machines.delegation_err_already_withdrawn' };
  }
  const nextIds = normalizeMachineIds(input.machineIds);
  if (!nextIds.length) return { ok: false, errorKey: 'machines.delegation_err_machines_required' };
  const currentIds = normalizeMachineIds((current.machines || []).map((m) => m.id));
  const machinesChanged = !sameIdList(currentIds, nextIds);
  const currentLocal = toLocalField(current.expires_at);
  const expiryChanged = String(input.expiresLocal || '').trim() !== currentLocal;
  const payload: DelegationUpdatePayload = {};
  if (machinesChanged) payload.machine_ids = nextIds;
  if (expiryChanged || current.status === 'expired') {
    const expiry = validateDelegationExpiry(input.expiresLocal, input.nowMs);
    if (!expiry.ok) return expiry;
    if (expiryChanged) payload.expires_at = expiry.value;
  }
  return { ok: true, changed: machinesChanged || expiryChanged, payload };
}

function parseHandleParts(handle: string, name?: string | null, machine?: string | null): DelegationAgentOption | null {
  const trimmed = handle.trim();
  const at = trimmed.indexOf('@');
  const resolvedName = (name || (at > 0 ? trimmed.slice(0, at) : '')).trim();
  const resolvedMachine = (machine || (at > 0 ? trimmed.slice(at + 1) : '')).trim();
  if (!resolvedName || !resolvedMachine) return null;
  return {
    handle: `${resolvedName}@${resolvedMachine}`,
    name: resolvedName,
    machine: resolvedMachine,
  };
}

function isPersonalAgentType(agentType: string | null | undefined): boolean {
  const normalized = String(agentType || '').trim().toLowerCase();
  return !EXCLUDED_AGENT_TYPES.has(normalized);
}

export function delegationAgentOptions(
  candidates: Pick<SessionCandidatesResponse, 'agents' | 'sessions'> | null | undefined,
  machines: ReadonlyArray<Pick<Apiv3MachineOverview, 'mine' | 'machine' | 'sessions'>> | null | undefined,
  delegations: ReadonlyArray<Pick<UiDecisionDelegationItemJSON, 'agent'>> | null | undefined,
): DelegationAgentOption[] {
  const byKey = new Map<string, DelegationAgentOption>();
  const add = (opt: DelegationAgentOption | null) => {
    if (!opt) return;
    const key = opt.handle.toLowerCase();
    if (!byKey.has(key)) byKey.set(key, opt);
  };
  for (const s of (candidates && candidates.sessions) || []) {
    if (!isPersonalAgentType(s.agent_type)) continue;
    add(parseHandleParts(s.handle || '', s.name, s.machine));
  }
  for (const a of (candidates && candidates.agents) || []) {
    if (!isPersonalAgentType(a.agent_type)) continue;
    add(parseHandleParts(a.handle || '', a.name, a.machine));
  }
  for (const m of machines || []) {
    if (!m || m.mine === false) continue;
    for (const s of m.sessions || []) {
      if (!isPersonalAgentType(s.agent_type)) continue;
      const handle = s.handle || (s.name ? `${s.name}@${s.machine || m.machine}` : '');
      add(parseHandleParts(handle, s.name, s.machine || m.machine));
    }
  }
  for (const d of delegations || []) {
    if (!d || !d.agent) continue;
    add(parseHandleParts(d.agent.handle || '', d.agent.name, d.agent.machine));
  }
  return [...byKey.values()].sort((a, b) => compareText(a.handle, b.handle, { sensitivity: 'base' }));
}

export function delegationMachineOptions(columns: ReadonlyArray<DelegationMachineColumnLike> | null | undefined): DelegationMachineOption[] {
  const byId = new Map<number, DelegationMachineOption>();
  for (const c of columns || []) {
    if (!c || !c.mine) continue;
    const id = typeof c.id === 'number' ? c.id : Number(String(c.id).trim());
    if (!Number.isInteger(id) || id <= 0) continue;
    if (c.host && c.host.kind === 'application') continue;
    if (c.token && (c.token.is_operator || c.token.retired_at)) continue;
    const name = String(c.name || '').trim();
    if (!name || byId.has(id)) continue;
    byId.set(id, { id, name, health: c.health });
  }
  return [...byId.values()].sort((a, b) => compareText(a.name, b.name, { sensitivity: 'base' }) || (a.id - b.id));
}

function timestampMs(iso: string | null | undefined): number {
  if (!iso) return 0;
  const t = Date.parse(iso);
  return Number.isFinite(t) ? t : 0;
}

export function sortDelegations(items: ReadonlyArray<UiDecisionDelegationItemJSON> | null | undefined): UiDecisionDelegationItemJSON[] {
  return [...(items || [])].sort((a, b) => {
    const rankDiff = (STATUS_RANK[a.status] ?? 3) - (STATUS_RANK[b.status] ?? 3);
    if (rankDiff !== 0) return rankDiff;
    if (a.status === 'active') {
      const expDiff = timestampMs(a.expires_at) - timestampMs(b.expires_at);
      if (expDiff !== 0) return expDiff;
    } else if (a.status === 'withdrawn') {
      const wDiff = timestampMs(b.withdrawn_at || b.expires_at) - timestampMs(a.withdrawn_at || a.expires_at);
      if (wDiff !== 0) return wDiff;
    } else {
      const expDiff = timestampMs(b.expires_at) - timestampMs(a.expires_at);
      if (expDiff !== 0) return expDiff;
    }
    return b.id - a.id;
  });
}

export function delegationCounts(items: ReadonlyArray<Pick<UiDecisionDelegationItemJSON, 'status'>> | null | undefined): {
  total: number;
  active: number;
  expired: number;
  withdrawn: number;
} {
  let active = 0;
  let expired = 0;
  let withdrawn = 0;
  for (const item of items || []) {
    if (item.status === 'active') active += 1;
    else if (item.status === 'expired') expired += 1;
    else if (item.status === 'withdrawn') withdrawn += 1;
  }
  return { total: (items || []).length, active, expired, withdrawn };
}

export function formatToolDecisionTrace(
  input: ToolDecisionTraceInput | null | undefined,
  lang?: string | null,
): ToolDecisionTrace | null {
  if (!input) return null;
  if (input.state !== 'confirmed' && input.state !== 'on') return null;
  const who = typeof input.decidedBy === 'string' ? input.decidedBy.trim() : '';
  if (!who) return null;
  const l = lang || currentAppLanguage();
  const atText = formatDelegationTimestamp(input.decidedAt, l);
  const text = atText
    ? translate(l, 'machines.tool_accepted_by_at', { who, at: atText })
    : translate(l, 'machines.tool_accepted_by', { who });
  return { text, decidedBy: who, decidedAtText: atText };
}
