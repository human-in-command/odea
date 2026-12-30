import test from 'node:test';
import assert from 'node:assert/strict';

import { canonicalAccountName } from '../../../web/js/plans/account-quota-pure.ts';
import { declaredQuotaRows, ribbonCardModel } from '../../../web/js/plans/ribbon-card-pure.ts';
import { quotaRowsOf } from '../../../web/js/plans/subscription-quotas-pure.ts';
import { accountHealthBadges, accountPrimaryQuota, noMeterRestLine } from '../../../web/js/subscriptions/subscriptions-view-pure.ts';
import { setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.ts';

const waiting = {
  id: 2, provider: 'openrouter', label: 'OpenRouter', type: 'subscription',
  machines: [{ machine: 'host-b', tools: ['opencode'], state: 'confirmed' }],
  quotas: [{ scope: '', window: 'week', utilization: 10, level: 'open', unit: 'percent' }],
  allowances: [{ quota_key: 'a', state: 'open', used_share: 10, level: 'open' }, { quota_key: 'b', state: 'open', used_share: 20, level: 'open' }],
  availability: { available: false, excluded: true, reason: 'tool_unconfirmed' },
};

for (const [lang, tag] of [['en', 'To confirm'], ['fr', 'À confirmer']]) {
  test(`an account waiting for its tool is grey and says so (${lang})`, () => {
    setAppLanguage(lang);
    const card = ribbonCardModel({ provider: 'openrouter', cs: [waiting] });
    assert.deepEqual([card.state, card.tone, card.stateText, card.metered, card.volume], ['tool_unconfirmed', 'stale', tag, false, null]);
    assert.deepEqual(declaredQuotaRows({ cs: [waiting] }), []);
    const badge = accountHealthBadges(waiting).find((b) => b.text === tag);
    assert.equal(badge.kind, 'stale');
    assert.equal(badge.title, tp('forfaits.tool_unconfirmed_tip'));
    assert.match(badge.title, /Machines/);
    assert.deepEqual(noMeterRestLine(waiting), { kind: 'stale', text: tag });
    assert.equal(accountPrimaryQuota(waiting).tier, 'inconnue');
    assert.deepEqual(quotaRowsOf(waiting).map((r) => r.tier), ['inconnue', 'inconnue']);
  });
}

const twin = (id, ...machines) => ({
  id, provider: 'openrouter', label: 'OpenRouter', provider_label: 'OpenRouter',
  machines: machines.map((machine) => ({ machine })),
});

test('homonymous accounts are told apart by their machines', () => {
  const all = [twin(1, 'host-a'), twin(2, 'host-b')];
  assert.deepEqual(all.map((a) => canonicalAccountName(a, all)), ['OpenRouter · host-a', 'OpenRouter · host-b']);
});

test('a shared machine does not hide the distinct one', () => {
  const all = [twin(1, 'host-a'), twin(2, 'host-a', 'host-b')];
  assert.deepEqual(all.map((a) => canonicalAccountName(a, all)), ['OpenRouter · host-a', 'OpenRouter · host-b']);
});

test('homonymous accounts on the same machines take their account number', () => {
  const all = [twin(1, 'host-a'), twin(2, 'host-a')];
  assert.deepEqual(all.map((a) => canonicalAccountName(a, all)), ['OpenRouter · #1', 'OpenRouter · #2']);
});

test('accounts with distinct labels keep their names', () => {
  const all = [twin(1, 'host-a'), { ...twin(2, 'host-b'), label: 'Free' }];
  assert.deepEqual(all.map((a) => canonicalAccountName(a, all)), ['OpenRouter', 'OpenRouter · Free']);
});
