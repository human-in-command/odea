import test from 'node:test';
import assert from 'node:assert/strict';
import { creditChange, creditStatus } from '../../../web/js/subscriptions/key-credit-pure.ts';

test('only what the owner changed is sent, and an emptied field is erased', () => {
  const stored = { credit_per_month_usd: 100, credit_renews_on: '2027-02-01' };
  assert.equal(creditChange(stored, '100', '2027-02-01'), null);
  assert.equal(creditChange({}, '', ''), null);
  assert.deepEqual(creditChange(stored, '150', '2027-02-01'), { credit_per_month_usd: 150 });
  assert.deepEqual(creditChange(stored, '', '2027-02-01'), { credit_per_month_usd: null });
  assert.deepEqual(creditChange(stored, '100', ''), { credit_renews_on: null });
});

test('the sheet says what is missing, or the share the server estimated', () => {
  const both = { credit_per_month_usd: 100, credit_renews_on: '2027-02-01' };
  assert.equal(creditStatus({}).key, 'abonnements.credit_missing_both');
  assert.equal(creditStatus({ credit_renews_on: '2027-02-01' }).key, 'abonnements.credit_missing_amount');
  assert.equal(creditStatus({ credit_per_month_usd: 100 }).key, 'abonnements.credit_missing_date');
  assert.equal(creditStatus({ ...both, credit_used_percent: null }).key, 'abonnements.credit_unknown');
  assert.deepEqual(creditStatus({ ...both, credit_used_percent: 0 }), { key: 'abonnements.credit_used', percent: 0 });
});
