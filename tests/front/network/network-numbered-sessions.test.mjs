import { test } from 'node:test';
import assert from 'node:assert/strict';

import { actorSeries, mainThread } from '../../../web/js/network/network-activity-pure.ts';
import { circuitHierarchy } from '../../../web/js/network/network-circuit-layout-pure.ts';
import { callsOf, lastCall } from '../../../web/js/network/network-circuit-past-pure.ts';
import { families, writtenCounts } from '../../../web/js/network/network-circuit-places-pure.ts';
import { drawnSessionThreadCount, withoutClosedThreads, withoutTerminated } from '../../../web/js/network/network-ended-pure.ts';
import { seatedCodes } from '../../../web/js/network/network-filter-pure.ts';
import { shrinkWindow } from '../../../web/js/network/network-long-periods-pure.ts';
import { classifyTopology } from '../../../web/js/network/network-streams-pure.ts';
import { groupByThread } from '../../../web/js/sessions/sessions-pure.ts';
import { sessionBook, sessionKeys } from '../../../web/js/sessions/session-relays-pure.ts';

const session = (number, over = {}) => ({ session_id: number, code: 'k', state: 'listening', threads: [], repo: 'alpha', ...over });
const line = (number, over = {}) => ({ code: 'k', session_id: number, messages: 1, recent: 0, series: [number], member: true, ...over });
const thread = (id, over = {}) => ({ id, state: 'open', sessions: [], members: [], humans: [], human_members: [], ...over });
const one = session(11), two = session(12);
const apart = [thread(1, { sessions: [line(11)] }), thread(2, { members: ['k'], member_session_ids: [12] })];

test('two sessions of one code are each found by their number, a code alone by the written rule', () => {
  const book = sessionBook([two, one]);
  assert.equal(book.find(11, 'k'), one);
  assert.equal(book.find(12, 'k'), two);
  assert.equal(book.find(null, 'k'), two);
  assert.equal(sessionBook([two, session(13, { handoff_session_ids: [11], handoff_codes: ['k'] })]).find(11, 'k').session_id, 13);
  assert.deepEqual(sessionKeys(one), ['#11', 'k']);
});

test('each keeps its own threads and activity', () => {
  assert.equal(drawnSessionThreadCount(one, apart), 1);
  assert.equal(drawnSessionThreadCount(two, apart), 1);
  assert.deepEqual([...seatedCodes(apart)], ['#11', '#12']);
  assert.equal(mainThread(apart, one).id, 1);
  assert.deepEqual(actorSeries(apart, 1, one), [11]);
  assert.equal(actorSeries(apart, 1, two), null);
});

test('one leaving the view takes nothing from the other', () => {
  const gone = session(11, { state: 'ended', ended_at: '2026-01-01T00:00:00Z' });
  const left = withoutTerminated({ sessions: [gone, two], threads: apart, humans: [] });
  assert.deepEqual(left.sessions, [two]);
  assert.deepEqual(left.threads.map((t) => [t.id, t.member_session_ids]), [[2, [12]]]);
  const open = withoutClosedThreads({ sessions: [one, two], threads: [thread(1, { state: 'closed', sessions: [line(11)] }), apart[1]], humans: [] });
  assert.deepEqual(open.sessions, [two]);
});

test('over a long period the ended ones are gathered without the live one of the same code', () => {
  const ended = [session(11, { state: 'ended' }), session(13, { state: 'ended', code: 'm' })];
  const threads = [thread(1, { sessions: [line(11), line(12)], members: [], messages: 2 })];
  const drawn = shrinkWindow({ h: 168, sessions: [...ended, two], threads, humans: [] });
  assert.deepEqual(drawn.threads[0].sessions.map((p) => [p.code, p.session_id]), [['terminees:alpha', undefined], ['k', 12]]);
});

test('each keeps its own launches and written threads', () => {
  const citizens = [{ id: 'a', code: 'k', number: 11 }, { id: 'b', code: 'k', number: 12 }, { id: 'c', code: 'c', launcher: 'k', launcherNumber: 11 }];
  assert.equal(circuitHierarchy(citizens).parent.get('c'), 'a');
  assert.equal(families(citizens).parent.get(citizens[2]), citizens[0]);
  const ids = new Map([[11, 'a'], [12, 'b']]);
  assert.deepEqual([...writtenCounts([thread(1, { sessions: [line(11)] })], (_, number) => ids.get(number))], [['a', 1]]);
  const streams = classifyTopology([{ id: 1, code: 'k', number: 11 }, { id: 2, code: 'k', number: 12 },
    { id: 3, code: 'c', spawnParentCode: 'k', spawnParentNumber: 11 }], []);
  assert.deepEqual(streams.roots, [1]);
});

test('each keeps its own past calls', () => {
  const calls = callsOf({ since: '2026-01-01T00:00:00Z', step_s: 60, sessions: [
    { session_id: 11, session_code: 'k', slots: [1] }, { session_id: 12, session_code: 'k', slots: [5] }] });
  const at = Date.parse('2026-01-01T01:00:00Z');
  assert.equal(lastCall(calls, ['#11', 'k'], at), Date.parse('2026-01-01T00:01:00Z'));
  assert.equal(lastCall(calls, ['#12', 'k'], at), Date.parse('2026-01-01T00:05:00Z'));
});

test('each row of the list is filed under the thread its own number is active in', () => {
  const row = (id) => ({ id, code: 'k', threads: { open: [{ id: 1, participating: true }, { id: 2, participating: true }] } });
  const threads = [thread(1, { sessions: [line(11, { recent: 3 })] }), thread(2, { sessions: [line(12, { recent: 3 })] })];
  assert.deepEqual(groupByThread([row(11), row(12)], threads).map((g) => [g.fil.id, g.sessions.map((r) => r.id)]).sort(), [[1, [11]], [2, [12]]]);
});
