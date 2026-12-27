// @ts-check

import test from 'node:test';
import assert from 'node:assert/strict';

import {
  accountAllowances,
  allowanceKindLabel,
  allowanceOriginLabel,
  allowancePayerLabel,
  formatAllowanceSummary,
  hasMultipleAllowances,
} from '../../../web/js/plans/subscription-allowances-pure.js';
import { isLocalAccount } from '../../../web/js/plans/account-quota-pure.js';

test('formatAllowanceSummary marks unknown measures as unknown and never 0%', () => {
  const unknownPlan = formatAllowanceSummary({
    kind: 'plan',
    payer: 'paid',
    measure_origin: 'read',
    measure_known: false,
  });
  assert.equal(unknownPlan.measureKnown, false);
  assert.equal(unknownPlan.pct, null);
  assert.ok(unknownPlan.valueText.length > 0);
  assert.notEqual(unknownPlan.valueText, '0%');
});

test('formatAllowanceSummary formats plan, credit, and slots with origin', () => {
  const plan = formatAllowanceSummary({
    kind: 'plan',
    payer: 'free',
    measure_origin: 'read',
    measure_known: true,
    used_share: 42,
    used_unit: 'percent',
  });
  assert.equal(plan.pct, 42);
  assert.equal(plan.payer, 'free');
  assert.ok(allowanceOriginLabel('read').length > 0);
  assert.ok(allowanceKindLabel('plan').length > 0);
  assert.ok(allowancePayerLabel('free').length > 0);

  const credit = formatAllowanceSummary({
    kind: 'credit',
    payer: 'paid',
    measure_origin: 'declared',
    measure_known: true,
    remaining_amount: 12.5,
    currency: 'USD',
  });
  assert.equal(credit.pct, null);
  assert.ok(credit.valueText.includes('USD'));

  const slots = formatAllowanceSummary({
    kind: 'slots',
    payer: 'free',
    measure_origin: 'computed',
    measure_known: true,
    available_slots: 3,
    max_slots: 5,
  });
  assert.equal(slots.pct, 40);
  assert.ok(slots.valueText.includes('3'));
});

test('dual allowances (free + paid) and remote free slots not local', () => {
  const remoteSlots = {
    type: 'subscription',
    billing_tier: 'free',
    allowances: [
      { kind: 'slots', payer: 'free', measure_origin: 'read', measure_known: true, available_slots: 2, max_slots: 4 },
      { kind: 'credit', payer: 'paid', measure_origin: 'declared', measure_known: true, remaining_amount: 10, currency: 'EUR' },
    ],
  };
  assert.equal(isLocalAccount(remoteSlots), false);
  assert.equal(hasMultipleAllowances(remoteSlots), true);
  assert.equal(accountAllowances(remoteSlots).length, 2);
});
