import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  balanceNotice,
  globalCredentialFailure,
  isUnverified,
  machineAccessRows,
} from '../../../web/js/subscriptions/machine-access-pure.ts';
import { mergeQuotaTelemetry } from '../../../web/js/subscriptions/subscriptions-view-pure.ts';
import { setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.ts';

const STATES = ['ready', 'missing', 'expired', 'refused', 'exhausted', 'offline', 'unknown'];
const CREDENTIALS = ['absent', 'unverified', 'valid', 'revoked_by_provider', 'exhausted'];

const access = (state, extra = {}) => ({
  machine_id: 4, machine_name: 'alpha', state, reason_code: null, local_conflict: false,
  checked_at: null, reconnect_tool: 'claude-code', ...extra,
});

test('every access state has a labelled badge in both languages', () => {
  for (const lang of ['en', 'fr']) {
    setAppLanguage(lang);
    const rows = machineAccessRows({ machine_access: STATES.map((s) => access(s)) });
    assert.deepEqual(rows.map((r) => r.state), STATES);
    for (const row of rows) {
      assert.ok(row.tone, row.state);
      assert.equal(row.stateText, tp(`abonnements.access_state_${row.state}`));
      assert.notEqual(row.stateText, `abonnements.access_state_${row.state}`);
    }
  }
});

test('Reconnect is offered only to a login account that is expired or missing', () => {
  for (const mode of ['login', 'api_key', 'local', 'keyless']) {
    for (const state of STATES) {
      const [row] = machineAccessRows({ access_mode: mode, machine_access: [access(state)] });
      const offered = mode === 'login' && (state === 'expired' || state === 'missing');
      assert.equal(!!row.reconnect, offered, `${mode} ${state}`);
      if (offered) assert.equal(row.reconnect.id, '4:claude-code');
    }
  }
  const [row] = machineAccessRows({ access_mode: 'login', machine_access: [access('expired', { reconnect_tool: null })] });
  assert.equal(row.reconnect, null);
});

test('a managed key failure is told apart from a machine problem', () => {
  for (const state of CREDENTIALS) {
    const failed = ['absent', 'revoked_by_provider', 'exhausted'].includes(state);
    assert.equal(!!globalCredentialFailure({ credential_custody: 'odea_managed', credential_state: state }), failed, state);
    assert.equal(globalCredentialFailure({ credential_custody: 'external_tool', credential_state: state }), null, state);
    assert.equal(isUnverified({ credential_custody: 'odea_managed', credential_state: state }), state === 'unverified', state);
    assert.equal(isUnverified({ credential_custody: 'external_tool', credential_state: state }), false, state);
  }
  const refused = access('refused', { reason_code: 'key_refused_by_provider' });
  assert.equal(machineAccessRows({ credential_custody: 'odea_managed', machine_access: [refused] })[0].keyScope, true);
  assert.equal(machineAccessRows({ credential_custody: 'external_tool', machine_access: [refused] })[0].keyScope, false);
  assert.equal(machineAccessRows({ credential_custody: 'odea_managed', machine_access: [access('offline', { reason_code: 'machine_offline' })] })[0].keyScope, false);
});

test('a balance is either measured, not exposed or unreadable, never guessed', () => {
  const account = (balanceRead, extra = {}) => ({
    access_mode: 'api_key',
    measurement_capabilities: { balance_read: balanceRead, slots_read: 'no', credential_inject: 'no' },
    ...extra,
  });
  const failed = { quota_readable: { code: 'read_failed' } };
  assert.equal(balanceNotice(account('no')).kind, 'not_exposed');
  assert.equal(balanceNotice(account('no', failed)).kind, 'not_exposed');
  assert.equal(balanceNotice(account('yes', failed)).kind, 'read_error');
  assert.equal(balanceNotice(account('yes', { machines: [{ error_code: 'auth_failed' }] })).kind, 'read_error');
  assert.equal(balanceNotice(account('yes')), null);
  assert.equal(balanceNotice(account('no', { allowances: [{ kind: 'credit', remaining_amount: 3 }] })), null);
  assert.equal(balanceNotice({ ...account('no'), access_mode: 'login' }), null);
  assert.equal(balanceNotice({ access_mode: 'api_key' }), null);
});

test('access facts follow their own account, never a namesake of the provider', () => {
  const machine_access = [access('ready')];
  const [same, other] = mergeQuotaTelemetry(
    [{ id: 1, provider: 'anthropic' }, { provider: 'anthropic' }],
    [{ id: 1, provider: 'anthropic', machine_access }],
  );
  assert.deepEqual(same.machine_access, machine_access);
  assert.equal(other.machine_access, undefined);
});
