
import { test } from 'node:test';
import assert from 'node:assert/strict';

import { isSuspendedProvider, orderProvidersByImportance, ribbonKeepsAccount,
         bareSuspendedEntry } from '../../../web/js/plans/plan-metering.js';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';

test('isSuspendedProvider: suspension holds per subscription without bleeding onto siblings', () => {
  assert.equal(isSuspendedProvider([{ provider: 'anthropic', suspended: true }]), true);
  assert.equal(isSuspendedProvider([
    { provider: 'openai', suspended: true },
    { provider: 'openai', suspended: false },
  ]), false);
  assert.equal(isSuspendedProvider([
    { provider: 'openai', suspended: true },
    { provider: 'openai', suspended: true },
  ]), true);
  assert.equal(isSuspendedProvider([{ provider: 'openai' }]), false);
  assert.equal(isSuspendedProvider([]), false);
  assert.equal(isSuspendedProvider(null), false);
});

test('ribbonKeepsAccount: a suspended provider stays visible without quota window', () => {
  assert.equal(ribbonKeepsAccount({ quotas: [{ window: '5h' }] }), true);
  assert.equal(ribbonKeepsAccount({ quotas: [], suspended: true }), true);
  assert.equal(ribbonKeepsAccount({ quotas: [] }), false);
  assert.equal(ribbonKeepsAccount(null), false);
});

test('bareSuspendedEntry: name only, suspended, for a suspended provider', () => {
  const cs = [{ provider: 'anthropic', suspended: true, quotas: [] }];
  const e = bareSuspendedEntry(cs, 'Claude');
  assert.equal(e.provider, 'anthropic');
  assert.equal(e.name, 'Claude');
  assert.equal(e.suspended, true);
  assert.equal(e.bare, true);
  assert.equal(bareSuspendedEntry([{ provider: 'openai', quotas: [] }], 'Codex'), null);
});

test('orderProvidersByImportance places suspended providers last, after manual-only', () => {
  const ordered = orderProvidersByImportance([
    { provider: 'anthropic', name: 'Claude', suspended: true, tokens7d: 900_000 },
    { provider: 'custom', name: 'Custom', manualOnly: true, tokens7d: 10 },
    { provider: 'openrouter', name: 'OpenRouter', backup: true, tokens7d: 50 },
    { provider: 'zai', name: 'GLM', tokens7d: 20 },
  ]);
  assert.deepEqual(ordered.map((x) => x.provider), ['zai', 'openrouter', 'custom', 'anthropic']);
});

