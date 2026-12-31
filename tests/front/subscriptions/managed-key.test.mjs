import assert from 'node:assert/strict';
import { afterEach, test } from 'node:test';
import {
  entrustMachines, entrustProgress, entrustStops, keyProblem, keySectionId, keyView, machineChoice, newSubscriptionProblem,
} from '../../../web/js/subscriptions/managed-key-pure.ts';
import { machineAccessRows } from '../../../web/js/subscriptions/machine-access-pure.ts';
import { ACCESS_FACTS, mergeQuotaTelemetry } from '../../../web/js/subscriptions/subscriptions-view-pure.ts';
import { shownAccounts } from '../../../web/js/machines/machines-pure.ts';
import { isUnmeasuredConnected } from '../../../web/js/plans/account-quota-pure.ts';
import { apiKeyProviders, hydrateCatalog, resetCatalog, toolDisplayName } from '../../../web/js/core/tools.ts';
import { setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.ts';

const managed = (state, extra = {}) => ({
  id: 7, access_mode: 'api_key', credential_custody: 'odea_managed', credential_state: state,
  credential_fingerprint: '00ff', credential_updated_at: '2026-12-30T09:00:00Z', ...extra,
});

afterEach(() => { setAppLanguage('en'); resetCatalog(); });

test('a key is replaced, stored or entrusted according to who keeps it', () => {
  for (const lang of ['en', 'fr']) {
    setAppLanguage(lang);
    for (const state of ['unverified', 'valid', 'revoked_by_provider', 'exhausted']) {
      const view = keyView(managed(state));
      assert.deepEqual([view.mode, view.stored, view.removable, view.fingerprint], ['managed', true, true, '00ff'], state);
      assert.equal(view.submitText, tp('abonnements.key_replace'));
    }
    const absent = keyView(managed('absent'));
    assert.deepEqual([absent.stored, absent.removable, absent.fingerprint, absent.storedAt], [false, false, null, null]);
    assert.equal(absent.submitText, tp('abonnements.key_store'));
    const external = keyView(managed('unverified', { credential_custody: 'external_tool' }));
    assert.deepEqual([external.mode, external.removable, external.submitText], ['entrust', false, tp('abonnements.key_entrust')]);
  }
});

test('an entrusted key names the tools it would stop, by their display name, and only those', () => {
  hydrateCatalog({ version: 'v', tools: { opencode: { display_name: 'OpenCode', connectable: true }, pi: { display_name: 'Pi', connectable: true } } });
  for (const lang of ['en', 'fr']) {
    setAppLanguage(lang);
    const kept = managed('unverified', { credential_custody: 'external_tool', entrust_stops_tools: ['opencode', 'pi'] });
    assert.deepEqual(entrustStops(kept), ['opencode', 'pi']);
    const names = entrustStops(kept).map(toolDisplayName).join(', ');
    assert.equal(toolDisplayName('opencode'), 'OpenCode');
    assert.match(tp('abonnements.key_entrust_stops', { tools: names }), /OpenCode, /);
    assert.deepEqual(entrustStops(managed('unverified', { credential_custody: 'external_tool', entrust_stops_tools: [] })), []);
    assert.deepEqual(entrustStops(managed('unverified', { credential_custody: 'external_tool' })), []);
    assert.deepEqual(entrustStops(managed('unverified', { entrust_stops_tools: null })), []);
  }
});

test('the entrust section is redrawn when the tools it would stop change', () => {
  const base = { ...managed('unverified', { credential_custody: 'external_tool' }) };
  const before = keySectionId({ ...base, entrust_stops_tools: [] }, 'en');
  assert.notEqual(before, keySectionId({ ...base, entrust_stops_tools: ['opencode'] }, 'en'));
  assert.equal(before, keySectionId({ ...base, entrust_stops_tools: [] }, 'en'));
});

test('the machines that can send the key are offered, and redraw the section', () => {
  const base = managed('unverified', { credential_custody: 'external_tool' });
  assert.deepEqual(entrustMachines(base), []);
  assert.deepEqual(entrustMachines({ ...base, entrust_from_machines: ['box'] }), ['box']);
  assert.notEqual(keySectionId(base, 'en'), keySectionId({ ...base, entrust_from_machines: ['box'] }, 'en'));
  assert.match(tp('abonnements.key_use_found', { machine: 'box' }), /box/);
});

test('the subscription says what became of the request, with its reason', () => {
  const of = (state, failure = null) => ({
    ...managed('unverified', { credential_custody: 'external_tool' }), key_entrustment: { state, failure, machine: 'box' },
  });
  for (const lang of ['en', 'fr']) {
    setAppLanguage(lang);
    assert.deepEqual([entrustProgress(of('pending')).underWay, entrustProgress(of('approved')).underWay], [true, true]);
    assert.equal(entrustProgress(of('expired')).underWay, false);
    for (const failure of ['fingerprint_mismatch', 'key_unreadable', 'insecure_address', 'subscription_changed', 'connector_failed']) {
      const { text } = entrustProgress(of('failed', failure));
      assert.match(text, /box/);
      assert.ok(text.includes(tp(`abonnements.key_found_${failure}`)), failure);
      assert.ok(!text.includes('abonnements.'), failure);
    }
    assert.equal(entrustProgress(of('refused')), null);
  }
  assert.notEqual(keySectionId(of('approved'), 'en'), keySectionId(of('failed', 'insecure_address'), 'en'));
});

test('a login, a local or a keyless account has no key to entrust', () => {
  for (const mode of ['login', 'local', 'keyless', undefined]) {
    assert.equal(keyView(managed('unverified', { access_mode: mode, credential_custody: 'external_tool' })), null, String(mode));
  }
  assert.equal(keyView(managed('absent', { credential_custody: 'none' })), null);
});

test('a key that cannot be one is refused before it is sent', () => {
  assert.equal(keyProblem('  test-key-0123456789\n'), null);
  assert.equal(keyProblem('   '), tp('abonnements.key_problem_empty'));
  assert.equal(keyProblem('short'), tp('abonnements.key_problem_length'));
  assert.equal(keyProblem('k'.repeat(4097)), tp('abonnements.key_problem_length'));
  assert.equal(keyProblem('test key 0123'), tp('abonnements.key_problem_characters'));
  assert.equal(newSubscriptionProblem(' ', 'test-key-0123456789'), tp('abonnements.key_problem_name'));
  assert.equal(newSubscriptionProblem('Work', 'test-key-0123456789'), null);
});

test('a machine is excluded or allowed again only for a key Odea holds', () => {
  const rows = (reason) => machineAccessRows({
    machine_access: [{ machine_id: 4, machine_name: 'alpha', state: reason ? 'missing' : 'ready', reason_code: reason, local_conflict: false, checked_at: null, reconnect_tool: null }],
  })[0];
  assert.equal(machineChoice(managed('valid'), rows(null)).state, 'excluded');
  assert.equal(machineChoice(managed('valid'), rows('machine_not_allowed')).state, 'confirmed');
  assert.equal(machineChoice(managed('absent'), rows('credential_missing')), null);
  assert.equal(machineChoice(managed('valid', { credential_custody: 'external_tool' }), rows(null)), null);
});

test('the section is drawn again when the key or the language changes, not at each refresh', () => {
  const id = keySectionId(managed('valid'), 'en');
  assert.equal(keySectionId(managed('valid'), 'en'), id);
  assert.notEqual(keySectionId(managed('absent'), 'en'), id);
  assert.notEqual(keySectionId(managed('valid', { credential_updated_at: '2026-12-31T09:00:00Z' }), 'en'), id);
  assert.notEqual(keySectionId(managed('valid'), 'fr'), id);
  assert.ok(!id.includes('00ff'));
});

test('a subscription kept by Odea shows before any machine reports it', () => {
  const kept = { id: 7, provider: 'anthropic', filling_known: false, machines: [], quotas: [], credential_custody: 'odea_managed' };
  const bound = { id: 8, provider: 'anthropic', machines: [{ machine: 'alpha' }] };
  const other = { id: 9, provider: 'openai', machines: [{ machine: 'alpha' }] };
  assert.deepEqual(shownAccounts([kept, bound, other]).map((c) => c.id), [7, 8, 9]);
  assert.equal(isUnmeasuredConnected(kept), false);
  assert.equal(isUnmeasuredConnected({ ...kept, machine_access: [{ state: 'ready' }] }), true);
});

test('only the providers of the catalog that take a key are offered', () => {
  assert.deepEqual(apiKeyProviders(), []);
  hydrateCatalog({ version: 'v', providers: {
    zeta: { display_name: 'Zeta', access_modes: ['login', 'api_key'] },
    alpha: { display_name: 'Alpha', access_modes: ['api_key'] },
    cursor: { display_name: 'Cursor', access_modes: ['login'] },
  } });
  assert.deepEqual(apiKeyProviders().map((p) => p.name), ['Alpha', 'Zeta']);
});

test('every access fact the quotas read gives reaches the account on screen', () => {
  const facts = Object.keys(ACCESS_FACTS);
  for (const name of ['entrust_stops_tools', 'entrust_from_machines', 'key_entrustment']) assert.ok(facts.includes(name), name);
  const [merged] = mergeQuotaTelemetry(
    [{ id: 7, provider: 'mistral' }],
    [{ id: 7, provider: 'mistral', ...Object.fromEntries(facts.map((name) => [name, `fact:${name}`])) }],
  );
  assert.deepEqual(facts.filter((name) => merged[name] !== `fact:${name}`), []);
});
