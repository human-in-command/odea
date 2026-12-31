import test from 'node:test';
import assert from 'node:assert/strict';
import { hostHiddenDuringSearch, markFramingDue, takeFramingDue } from '../../../web/js/network/network-g5-defer-pure.ts';

test('nothing draws while a search holds no layout yet', () => {
  assert.equal(hostHiddenDuringSearch(true, false), true);
  assert.equal(hostHiddenDuringSearch(true, true), false);
  assert.equal(hostHiddenDuringSearch(false, false), false);
  assert.equal(hostHiddenDuringSearch(false, true), false);
});

test('a skipped framing is due at arrival, once', () => {
  const due = markFramingDue(false);
  assert.deepEqual(due, { due: true, userMoved: false });
  assert.equal(takeFramingDue(due, false), true);
  assert.equal(takeFramingDue(undefined, false), false);
  assert.equal(takeFramingDue(null, false), false);
});

test('the due framing is dropped when the user moved the camera in between', () => {
  assert.equal(takeFramingDue(markFramingDue(false), true), false);
  assert.equal(takeFramingDue(markFramingDue(true), true), true);
  assert.equal(takeFramingDue(markFramingDue(true), false), false);
});
