import assert from 'node:assert/strict';
import test from 'node:test';
import * as A from '../../../web/js/activity/activity-pure.ts';

const NOW = Date.parse('2026-11-14T10:00:00Z');
const ilYaS = (s) => new Date(NOW - s * 1000).toISOString();
const S = (work_state, o = {}) => ({ work_state, ...o });

test('the screens show the state the server decided, nothing else', () => {
  assert.equal(A.sessionActivityState(S('working')), 'working');
  assert.equal(A.sessionActivityState(S('waiting')), 'waiting');
  assert.equal(A.sessionActivityState(S('idle')), 'idle');
  assert.equal(A.sessionActivityState(S('unknown')), null);
  assert.equal(A.sessionActivityState(null), null);
});

test('a session with only a background task is at rest, whatever its detail says', () => {
  const s = S('background', { in_turn: true, activity: { state: 'working', detail: 'anything' } });
  assert.equal(A.sessionWorking(s), false);
  assert.equal(A.sessionBackgroundJob(s), true);
  assert.equal(A.sessionActivityState(s), 'idle');
  assert.equal(A.sessionBackgroundJob(S('idle', { activity: { state: 'idle', detail: 'job de fond' } })), false);
});

test('a recent message or a turn flag does not make a session work on screen', () => {
  assert.equal(A.sessionWorking(S('idle', { in_turn: true, last_message_at: ilYaS(10) })), false);
});

test('top summary counts the same sessions as workingIds', () => {
  const data = { machines: [{ machine: 'm', sessions: [
    { id: 1, ...S('working') },
    { id: 2, ...S('idle', { last_message_at: ilYaS(60) }) },
    { id: 3, ...S('waiting') },
    { id: 4, ...S('background') },
  ] }] };
  const r = A.topSummary(data, NOW);
  assert.deepEqual(new Set(r.working.map((s) => s.id)), A.workingIds(data));
  assert.deepEqual([...A.workingIds(data)], [1]);
  assert.deepEqual(r.waiting.map((s) => s.id), [3]);
  assert.equal(A.topText(r), '1 travaille · 1 attend');
});
