import test from 'node:test';
import assert from 'node:assert/strict';

import { guestAccessRows } from '../../../web/js/people/people-guests-pure.ts';
import { normalizePeopleTab } from '../../../web/js/people/people-pure.ts';
import { setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.ts';

const accesses = [
  { id: 4, thread_id: 9, thread_subject: 'Roadmap', name: 'Alice', permissions: 'read_only', state: 'to_activate', expires_on: 'E4', seen_on: null },
  { id: 2, thread_id: 8, thread_subject: 'Review', name: 'Bob', permissions: 'read_write', state: 'active', expires_on: 'E2', seen_on: 'S2' },
  { id: 5, thread_id: 8, thread_subject: 'Review', name: 'Carol', permissions: 'read_ask', state: 'expired', expires_on: 'E5', seen_on: null },
  { id: 1, thread_id: 7, thread_subject: '', name: 'Dan', permissions: 'write_only', state: 'revoked', expires_on: 'E1', seen_on: null },
];

test('the rows keep the order of the server and offer the actions of the thread panel', () => {
  setAppLanguage('en');
  const rows = guestAccessRows(accesses, (iso) => iso || '');
  assert.deepEqual(rows.map((row) => row.id), [4, 2, 5, 1]);
  assert.deepEqual(rows.map((row) => [row.canExtend, row.canRevoke]),
    [[false, true], [true, true], [true, false], [false, false]]);
  assert.deepEqual(rows.map((row) => row.endText),
    [tp('pass.valid_until', { d: 'E4' }), tp('pass.until', { d: 'E2' }), tp('pass.expired_on', { d: 'E5' }), '']);
  assert.equal(rows[1].seenText, tp('pass.seen_at', { d: 'S2' }));
  assert.equal(rows[0].seenText, tp('people.guests_never_seen'));
  assert.equal(rows[3].thread, '#7');
});

test('the guest accesses tab stays selected', () => {
  assert.equal(normalizePeopleTab('guests'), 'guests');
});
