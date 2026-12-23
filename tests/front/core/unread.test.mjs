import test from 'node:test';
import assert from 'node:assert/strict';

import { unreadSentence } from '../../../web/js/core/unread-pure.js';
import '../../../web/js/i18n/i18n-pure.js';
import { accountLiveUsage } from '../../../web/js/plans/plan-metering-ribbon-pure.js';
import { volumeLine } from '../../../web/js/plans/ribbon-card-pure.js';
import { buildSubscriptionsModel, hasUsageTopData } from '../../../web/js/usage/usage-top-pure.js';
import { hasSessionDetail } from '../../../web/js/usage/usage-explore-pure.js';

test('the unread sentence names each part once, and nothing when all was read', () => {
  assert.equal(unreadSentence(undefined, 'en'), null);
  assert.equal(unreadSentence([], 'en'), null);
  assert.equal(
    unreadSentence(['takeovers', 'last_messages', 'message_counts', 'a_new_code'], 'en'),
    'Could not be read: session details, message counts, part of the answer. What depends on it is missing, not zero.',
  );
  assert.match(String(unreadSentence(['handoffs'], 'fr')), /^Lecture impossible : passations\./);
});

test('a usage sum holding an unreadable account has no figure', () => {
  const read = { tokens: 100, requests: 2, requests_measure: 'measured' };
  const unread = { tokens: 0, requests: 0, requests_measure: 'unreadable' };
  const sum = accountLiveUsage([{ usage_24h: read }, { usage_24h: unread }]).usage24h;
  assert.deepEqual(sum, { unreadable: true });
  assert.match(String(volumeLine(sum)), /could not be read|lecture impossible/);
});

test('a reserve whose cycle volumes could not be read says so', () => {
  const sub = {
    since: '2026-12-01T00:00:00Z', until: '2026-12-02T00:00:00Z', free: [], local: [],
    paid: [{ tool_account_id: 1, account_label: 'a', provider: 'p', scope: '', window: '5h', verdict: 'unknown', reserve: null }],
  };
  const row = (unread) => buildSubscriptionsModel(sub, Date.parse(sub.until), 'en', true, [], unread).paid[0].reserveMain;
  assert.equal(row(['cycle_volumes']), 'could not be read');
  assert.equal(row(undefined), 'unknown');
});

test('the top of the usage screen shows when only an unread part is left to say', () => {
  assert.equal(hasUsageTopData({ unread: ['subscriptions'] }), true);
  assert.equal(hasUsageTopData({}), false);
});

test('a session detail with only an unread part is still shown', () => {
  assert.equal(hasSessionDetail({ minutes: [], lineage: [], unread: ['session_lineage'] }), true);
  assert.equal(hasSessionDetail({ minutes: [], lineage: [] }), false);
  assert.equal(hasSessionDetail(null), false);
});
