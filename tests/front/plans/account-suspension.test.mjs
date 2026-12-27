
import { test } from 'node:test';
import assert from 'node:assert/strict';

import { isSuspendedProvider, orderProvidersByImportance, ribbonKeepsAccount } from '../../../web/js/plans/plan-metering.js';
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

test('ribbonKeepsAccount: a suspended subscription leaves the ribbon, whatever it still holds', () => {
  assert.equal(ribbonKeepsAccount({ quotas: [{ window: '5h' }] }), true);
  assert.equal(ribbonKeepsAccount({ quotas: [], suspended: true }), false);
  assert.equal(ribbonKeepsAccount({ quotas: [{ window: '5h' }], suspended: true }), false);
  assert.equal(ribbonKeepsAccount({ quotas: [], machines: [{ machine: 'desk' }], suspended: true }), false);
  assert.equal(ribbonKeepsAccount({ quotas: [], installations: [{ tool: 'codex' }], suspended: true }), false);
  assert.equal(ribbonKeepsAccount({ quotas: [], suspended: false }), false);
  assert.equal(ribbonKeepsAccount({ quotas: [] }), false);
  assert.equal(ribbonKeepsAccount(null), false);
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

