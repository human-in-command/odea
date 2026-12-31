import { tp } from '../i18n/i18n-pure.ts';

type Generated = import('../../../tests/front/types/api.generated.js').UiQuotaAccountItem;

export type MachineAccess = import('../../../tests/front/types/api.generated.js').UiQuotaMachineAccess;
export type AccessState = MachineAccess['state'];
export type AccessReason = NonNullable<MachineAccess['reason_code']>;

export type AccessAccount = {
  access_mode?: Generated['access_mode']|null;
  credential_custody?: Generated['credential_custody']|null;
  credential_state?: Generated['credential_state']|null;
  credential_fingerprint?: Generated['credential_fingerprint'];
  credential_updated_at?: Generated['credential_updated_at'];
  measurement_capabilities?: Generated['measurement_capabilities']|null;
  machine_access?: MachineAccess[]|null;
  allowances?: Array<{quota_key?: string, kind?: string, remaining_amount?: number|null}>|null;
  quota_readable?: {code?: string|null}|null;
  machines?: Array<{error_code?: string|null}>|null;
  entrust_stops_tools?: string[]|null;
  entrust_from_machines?: string[]|null;
  key_entrustment?: {state: string, failure: string|null, machine: string}|null;
};

export type AccessRow = {
  machineId: number;
  machine: string;
  state: AccessState;
  tone: string;
  stateText: string;
  reason: AccessReason|null;
  reasonText: string|null;
  keyScope: boolean;
  scopeText: string|null;
  checkedAt: string|null;
  reconnect: {id: string, machine_id: number, tool: string, machine: string}|null;
};

export type Notice = {kind: 'not_exposed'|'read_error', text: string};

const TONES: Record<AccessState, string> = {
  ready: 'ready',
  missing: 'stale',
  expired: 'err',
  refused: 'err',
  exhausted: 'warn',
  offline: 'stale',
  unknown: 'stale',
};

const KEY_REASONS: ReadonlyArray<AccessReason> = ['credential_missing', 'key_refused_by_provider', 'credit_exhausted'];
const READ_FAILURES = new Set(['auth_failed', 'rate_limited', 'read_failed']);

const reasonText = (reason: AccessReason): string => tp(`abonnements.access_reason_${reason}`);

export function globalCredentialFailure(c: AccessAccount): string|null {
  if (c.credential_custody !== 'odea_managed') return null;
  if (c.credential_state === 'absent') return reasonText('credential_missing');
  if (c.credential_state === 'revoked_by_provider') return reasonText('key_refused_by_provider');
  if (c.credential_state === 'exhausted') return reasonText('credit_exhausted');
  return null;
}

export function isUnverified(c: AccessAccount): boolean {
  return c.credential_custody === 'odea_managed' && c.credential_state === 'unverified';
}

export function machineAccessRows(c: AccessAccount): AccessRow[] {
  return (c.machine_access || []).map((a) => {
    const keyScope = c.credential_custody === 'odea_managed' && !!a.reason_code && KEY_REASONS.includes(a.reason_code);
    const lost = a.state === 'expired' || a.state === 'missing';
    const reconnect = c.access_mode === 'login' && lost && a.reconnect_tool
      ? { id: `${a.machine_id}:${a.reconnect_tool}`, machine_id: a.machine_id, tool: a.reconnect_tool, machine: a.machine_name }
      : null;
    const conflict = a.local_conflict && a.reason_code !== 'local_credential_conflict'
      ? reasonText('local_credential_conflict') : null;
    const cause = [a.reason_code ? reasonText(a.reason_code) : null, conflict].filter(Boolean).join(' · ');
    return {
      machineId: a.machine_id,
      machine: a.machine_name,
      state: a.state,
      tone: TONES[a.state] || 'stale',
      stateText: tp(`abonnements.access_state_${a.state}`),
      reason: a.reason_code,
      reasonText: cause || null,
      keyScope,
      scopeText: cause ? tp(keyScope ? 'abonnements.access_scope_key' : 'abonnements.access_scope_machine') : null,
      checkedAt: a.checked_at,
      reconnect,
    };
  });
}

export function balanceNotice(c: AccessAccount): Notice|null {
  if (c.access_mode !== 'api_key' || !c.measurement_capabilities) return null;
  if ((c.allowances || []).some((a) => a.kind === 'credit' && a.remaining_amount != null)) return null;
  if (c.measurement_capabilities.balance_read !== 'yes') {
    return { kind: 'not_exposed', text: tp('abonnements.balance_not_exposed') };
  }
  const codes = [c.quota_readable?.code, ...(c.machines || []).map((m) => m.error_code)];
  if (codes.some((code) => !!code && READ_FAILURES.has(code))) {
    return { kind: 'read_error', text: tp('abonnements.balance_read_error') };
  }
  return null;
}
