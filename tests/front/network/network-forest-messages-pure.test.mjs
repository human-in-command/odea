import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  activeCount, dosageRaw, nextDosage, talkingThreads, threadLeaves, TALK_MS, LEAVE_MS,
} from '../../../web/js/network/network-forest-messages-pure.js';

const NOW = Date.UTC(2026, 11, 24, 12, 0);

test('a discussion that spoke in the last 35 minutes is talking, an older one is not', () => {
  const messages = [
    { thread: 1, at: NOW - 10 * 60000, human: true, readers: null },
    { thread: 2, at: NOW - TALK_MS, human: false, readers: null },
    { thread: 3, at: NOW + 60000, human: false, readers: null },
  ];
  assert.deepEqual([...talkingThreads(messages, NOW)], [1]);
});

test('the past is marked up to twenty discussions, pale from a hundred and forty', () => {
  assert.equal(dosageRaw(0), 1);
  assert.equal(dosageRaw(20), 1);
  assert.equal(dosageRaw(140), 0);
  assert.equal(dosageRaw(500), 0);
  const mid = dosageRaw(60);
  assert.ok(mid > 0 && mid < 1);
});

test('the target of the past moves only by more than 0.15, or to 0 or 1', () => {
  assert.equal(nextDosage(null, 0.5), 0.5);
  assert.equal(nextDosage(0.5, 0.6), 0.5);
  assert.equal(nextDosage(0.5, 0.8), 0.8);
  assert.equal(nextDosage(0.5, 1), 1);
  assert.equal(nextDosage(0.5, 0), 0);
});

test('active discussions count those of the eight hours before the instant', () => {
  const messages = [
    { thread: 1, at: NOW - 3 * 3600000, human: true, readers: null },
    { thread: 2, at: NOW - 9 * 3600000, human: true, readers: null },
    { thread: 3, at: NOW + 1, human: true, readers: null },
  ];
  assert.equal(activeCount(messages, NOW), 1);
});

test('a discussion leaves the canvas three hours after its last message', () => {
  assert.equal(threadLeaves(NOW - LEAVE_MS + 1, NOW), false);
  assert.equal(threadLeaves(NOW - LEAVE_MS, NOW), true);
});
