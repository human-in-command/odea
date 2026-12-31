import { tp } from '../i18n/i18n-pure.ts';
import type { AccessAccount, AccessRow } from './machine-access-pure.ts';

export type KeyView = {
  mode: 'managed'|'entrust';
  stored: boolean;
  removable: boolean;
  fingerprint: string|null;
  storedAt: string|null;
  submitText: string;
};

export type MachineChoice = {state: 'confirmed'|'excluded', text: string};

const MIN_KEY_LENGTH = 8;
const MAX_KEY_LENGTH = 4096;

export function keyView(c: AccessAccount): KeyView|null {
  if (c.access_mode !== 'api_key') return null;
  if (c.credential_custody === 'external_tool') {
    return { mode: 'entrust', stored: false, removable: false, fingerprint: null, storedAt: null, submitText: tp('abonnements.key_entrust') };
  }
  if (c.credential_custody !== 'odea_managed') return null;
  const stored = !!c.credential_state && c.credential_state !== 'absent';
  return {
    mode: 'managed',
    stored,
    removable: stored,
    fingerprint: stored ? c.credential_fingerprint || null : null,
    storedAt: stored ? c.credential_updated_at || null : null,
    submitText: tp(stored ? 'abonnements.key_replace' : 'abonnements.key_store'),
  };
}

export function keyProblem(raw: string): string|null {
  const key = raw.trim();
  if (!key) return tp('abonnements.key_problem_empty');
  if (key.length < MIN_KEY_LENGTH || key.length > MAX_KEY_LENGTH) return tp('abonnements.key_problem_length');
  if (!/^[!-~]+$/.test(key)) return tp('abonnements.key_problem_characters');
  return null;
}

export function newSubscriptionProblem(name: string, key: string): string|null {
  return name.trim() ? keyProblem(key) : tp('abonnements.key_problem_name');
}

export function machineChoice(c: AccessAccount, row: Pick<AccessRow, 'reason'>): MachineChoice|null {
  if (!keyView(c)?.stored) return null;
  return row.reason === 'machine_not_allowed'
    ? { state: 'confirmed', text: tp('abonnements.key_machine_allow') }
    : { state: 'excluded', text: tp('abonnements.key_machine_exclude') };
}

export function entrustStops(c: AccessAccount): string[] {
  return c.entrust_stops_tools ?? [];
}

export function entrustMachines(c: AccessAccount): string[] {
  return c.entrust_from_machines ?? [];
}

export type EntrustProgress = {text: string, underWay: boolean};

export function entrustProgress(c: AccessAccount): EntrustProgress|null {
  const request = c.key_entrustment;
  if (!request) return null;
  const values = { machine: request.machine };
  switch (request.state) {
    case 'pending':
      return { text: tp('abonnements.key_found_pending', values), underWay: true };
    case 'approved':
      return { text: tp('abonnements.key_found_approved', values), underWay: true };
    case 'expired':
      return { text: tp('abonnements.key_found_expired', values), underWay: false };
    case 'failed':
      return {
        text: tp('abonnements.key_found_failed', { ...values, reason: tp(`abonnements.key_found_${request.failure || 'connector_failed'}`) }),
        underWay: false,
      };
    default:
      return null;
  }
}

export function keySectionId(c: AccessAccount & {id: number}, lang: string): string {
  return [c.id, c.credential_custody, c.credential_state, c.credential_updated_at, entrustStops(c).join(','), entrustMachines(c).join(','),
    c.key_entrustment?.state, c.key_entrustment?.failure, c.key_entrustment?.machine, lang].join('|');
}
