import assert from 'node:assert/strict';
import { afterEach, test } from 'node:test';

import { declaredQuotaRows, ribbonCardModel } from '../../../web/js/plans/ribbon-card-pure.ts';
import { setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.ts';

const NOW = Date.parse('2026-12-27T10:00:00Z');

function account(allowances) {
  return { id: 1, provider: 'google', label: 'Google', allowances, quotas: [], windows: [] };
}

function entryOf(...cs) {
  return { provider: 'google', name: 'Google', cs, billingTier: 'paid', tokens7d: 0 };
}

afterEach(() => setAppLanguage('fr'));

test('a subscription with a single quota gets no rows: its card is unchanged', () => {
  setAppLanguage('en');
  const item = entryOf(account([{ quota_key: '', state: 'open', used_share: 40 }]));
  assert.deepEqual(declaredQuotaRows(item, NOW), []);
});

test('two named quotas give one line each, in the server order, named by quota', () => {
  setAppLanguage('en');
  const item = entryOf(account([
    { quota_key: 'gemini', state: 'open', used_share: 11 },
    { quota_key: 'claude-gpt', state: 'exhausted', used_share: 100, renews_at: new Date(NOW + 6 * 86400e3).toISOString() },
  ]));
  const rows = declaredQuotaRows(item, NOW);
  assert.deepEqual(rows.map((r) => r.key), ['gemini', 'claude-gpt']);
  assert.equal(rows[0].valueText, '11%');
  assert.equal(rows[0].gaugePct, 11);
  assert.equal(rows[0].tone, 'open');
  assert.equal(rows[1].tone, 'blocked');
  assert.equal(rows[1].gaugePct, 100);
  assert.ok(rows[1].valueText.startsWith(tp('forfaits.state_full')), 'a full quota names its wait');
  assert.ok(rows[1].valueText.includes('↻'), 'a full quota shows when it renews');
});

test('the short name of a quota is used in the collapsed ribbon', () => {
  setAppLanguage('en');
  const item = entryOf(account([
    { quota_key: 'gemini', state: 'open', used_share: 11 },
    { quota_key: 'claude-gpt', state: 'exhausted', used_share: 100 },
  ]));
  const rows = declaredQuotaRows(item, NOW);
  assert.equal(rows[0].short, 'Gemini');
  assert.equal(rows[1].short, 'Cl·GPT');
});

test('two quotas in the same state stay two rows, not one merged row', () => {
  setAppLanguage('en');
  const item = entryOf(account([
    { quota_key: 'gemini', state: 'exhausted', used_share: 100 },
    { quota_key: 'claude-gpt', state: 'exhausted', used_share: 100 },
  ]));
  const rows = declaredQuotaRows(item, NOW);
  assert.deepEqual(rows.map((r) => r.key), ['gemini', 'claude-gpt']);
});

test('an unmeasured quota keeps its explanation', () => {
  setAppLanguage('en');
  const item = entryOf(account([
    { quota_key: 'gemini', state: 'open', used_share: 11 },
    { quota_key: 'claude-gpt', state: 'unmeasured' },
  ]));
  const rows = declaredQuotaRows(item, NOW);
  assert.equal(rows[1].state, 'unmeasured');
  assert.equal(rows[1].valueText, rows[1].stateText);
  assert.equal(rows[1].tip, tp('forfaits.unmeasured_tip'), 'the explanation is kept');
});

test('a paused quota shows refusal and its return time, never the raw server reason', () => {
  setAppLanguage('en');
  const item = entryOf(account([
    { quota_key: 'gemini', state: 'paused', retry_at: new Date(NOW + 3 * 3600e3).toISOString() },
    { quota_key: 'claude-gpt', state: 'open', used_share: 30 },
  ]));
  const rows = declaredQuotaRows(item, NOW);
  assert.equal(rows[0].state, 'paused');
  assert.ok(rows[0].valueText.startsWith('Refusing'), rows[0].valueText);
  assert.ok(rows[0].valueText.includes('↻'));
  assert.equal(rows[0].tip, null);
});

test('the most constraining account wins a quota shared by two accounts', () => {
  setAppLanguage('en');
  const item = entryOf(
    account([{ quota_key: 'gemini', state: 'open', used_share: 10 }, { quota_key: 'claude-gpt', state: 'open', used_share: 10 }]),
    account([{ quota_key: 'gemini', state: 'exhausted', used_share: 100 }, { quota_key: 'claude-gpt', state: 'open', used_share: 10 }]),
  );
  const rows = declaredQuotaRows(item, NOW);
  assert.equal(rows.length, 2);
  assert.equal(rows[0].tone, 'blocked');
});

test('the card model of a multi-quota subscription is unchanged', () => {
  setAppLanguage('en');
  const item = entryOf(account([
    { quota_key: 'gemini', state: 'exhausted', used_share: 100 },
    { quota_key: 'claude-gpt', state: 'open', used_share: 10 },
  ]));
  const model = ribbonCardModel(item, NOW);
  assert.equal(typeof model.stateText, 'string');
});
