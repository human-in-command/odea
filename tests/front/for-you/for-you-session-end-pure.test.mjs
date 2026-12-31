import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  sessionEndCanAnswer, sessionEndStatusKey, sessionEndsSignature,
} from '../../../web/js/for-you/for-you-session-end-pure.ts';

const card = (over = {}) => ({
  id: 1, session_id: 9, session_code: 'ab12', role: null, tool: 'claude-code', machine: 'poste',
  last_activity_at: null, thread_id: null, thread_subject: '', requester: 'reviewer@poste',
  reason: 'The work is done.', requested_at: '2026-12-30T09:00:00Z', state: 'pending',
  connector_step: 'none', ...over,
});

test('only a pending request offers the two answers', () => {
  assert.equal(sessionEndCanAnswer(card({ state: 'pending' })), true);
  assert.equal(sessionEndCanAnswer(card({ state: 'ending', connector_step: 'requested' })), false);
  assert.equal(sessionEndCanAnswer(card({ state: 'stalled', connector_step: 'failed' })), false);
});

test('a pending request has no status line: its question says it', () => {
  assert.equal(sessionEndStatusKey(card({ state: 'pending' })), null);
});

test('an approved end shows ending until the connector confirms, step by step', () => {
  assert.equal(sessionEndStatusKey(card({ state: 'ending', connector_step: 'requested' })), 'se.ending_requested');
  assert.equal(sessionEndStatusKey(card({ state: 'ending', connector_step: 'in_progress' })), 'se.ending_in_progress');
  assert.equal(sessionEndStatusKey(card({ state: 'ending', connector_step: 'done' })), 'se.ending_done');
});

test('a stalled end explains why the session is still open', () => {
  assert.equal(sessionEndStatusKey(card({ state: 'stalled', connector_step: 'failed' })), 'se.stalled_failed');
  assert.equal(sessionEndStatusKey(card({ state: 'stalled', connector_step: 'rejected' })), 'se.stalled_rejected');
  assert.equal(sessionEndStatusKey(card({ state: 'stalled', connector_step: 'cancelled' })), 'se.stalled_cancelled');
  assert.equal(sessionEndStatusKey(card({ state: 'stalled', connector_step: 'none' })), 'se.stalled_none');
});

test('a stalled end with an unexpected step still says the session is not ended', () => {
  assert.equal(sessionEndStatusKey(card({ state: 'stalled', connector_step: 'in_progress' })), 'se.stalled_generic');
});

test('the signature changes with the state but not with the activity time', () => {
  const pending = sessionEndsSignature([card({ state: 'pending' })]);
  assert.equal(sessionEndsSignature([card({ state: 'pending', last_activity_at: '2026-12-30T10:00:00Z' })]), pending);
  assert.notEqual(sessionEndsSignature([card({ state: 'ending', connector_step: 'requested' })]), pending);
  assert.notEqual(sessionEndsSignature([]), pending);
});
