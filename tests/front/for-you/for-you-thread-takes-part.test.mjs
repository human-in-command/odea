
import test from 'node:test';
import assert from 'node:assert/strict';
import { classifyThreads } from '../../../web/js/threads/thread-sections-pure.js';
import { forYouThreadTakesPart } from '../../../web/js/for-you/for-you-pure.js';

const NOW = Date.parse('2026-12-12T12:00:00Z');
const ago = (hours) => new Date(NOW - hours * 3600e3).toISOString();
const fil = (threadId, extra) => ({ thread_id: threadId, state: 'open', scope: 'personal',
  me_participant: true, last_activity_at: ago(1), ...extra });
const withoutField = (threadId, extra) => { const f = fil(threadId, extra); delete f.me_participant; return f; };
const sections = (items) => classifyThreads(items, { nowMs: NOW, takesPart: forYouThreadTakesPart })
  .map((s) => [s.key, s.items.map((t) => t.thread_id)]);

test('forYouThreadTakesPart: the server says; the field absent says yes; a followed thread no', () => {
  assert.equal(forYouThreadTakesPart({ me_participant: true }), true);
  assert.equal(forYouThreadTakesPart({ me_participant: false }), false);
  // Backward compatibility with older servers omitting me_participant.
  assert.equal(forYouThreadTakesPart({ thread_id: 1 }), true);
  assert.equal(forYouThreadTakesPart({ me_participant: undefined }), true);
  // Followed threads are never participated, even if me_participant is stale.
  assert.equal(forYouThreadTakesPart({ followed: true }), false);
  assert.equal(forYouThreadTakesPart({ followed: true, me_participant: true }), false);
  assert.equal(forYouThreadTakesPart(null), false);
  assert.equal(forYouThreadTakesPart(undefined), false);
});

test('mine, quiet, between agents: each thread in its section, in the display order', () => {
  assert.deepEqual(sections([
    fil(1, { me_participant: false }),
    fil(2),
    fil(3, { last_activity_at: ago(30) }),
    fil(4, { me_participant: false, last_activity_at: ago(30) }),
  ]), [['miens', [2]], ['calmes', [3]], ['agents', [1, 4]]]);
});

test('a personal thread between agents, quiet or not, goes under Between agents, never Quiet', () => {
  assert.deepEqual(sections([
    fil(1, { me_participant: false, last_activity_at: ago(24.01) }),
    fil(2, { me_participant: false, last_activity_at: ago(500) }),
    fil(3, { me_participant: false }),
  ]), [['agents', [1, 2, 3]]]);
});

test('a thread the human takes part in stays theirs: active under My threads, quiet under Quiet', () => {
  assert.deepEqual(sections([
    fil(1, { last_activity_at: ago(30) }),
    fil(2),
  ]), [['miens', [2]], ['calmes', [1]]]);
});

test('without the field (older server), every thread counts as participated', () => {
  assert.deepEqual(sections([
    withoutField(1, { last_activity_at: ago(30) }),
    withoutField(2),
  ]), [['miens', [2]], ['calmes', [1]]]);
});

test('a team thread the human has not joined is to join, never between agents', () => {
  assert.deepEqual(sections([fil(1, { scope: 'team', me_participant: false })]), [['equipe', [1]]]);
  assert.deepEqual(sections([fil(1, { scope: 'team', me_participant: true })]), [['miens', [1]]]);
});

test('a thread only followed goes under Between agents, whatever the field says', () => {
  assert.deepEqual(sections([
    fil(1, { followed: true, me_participant: true }),
    fil(2, { followed: true, last_activity_at: ago(30) }),
  ]), [['agents', [1, 2]]]);
});

test('a mark keeps its thread in the section of the mark, between agents or not', () => {
  assert.deepEqual(sections([
    fil(1, { me_participant: false, pinned: true }),
    fil(2, { me_participant: false, mark: { kind: 'waiting' } }),
  ]), [['epingles', [1]], ['attente', [2]]]);
});
