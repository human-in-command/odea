import { test } from 'node:test';
import assert from 'node:assert/strict';

import { HOUR, NOW, ago, factsOf, session } from './network-temporal-fixtures.mjs';
import { axisOf, lineageIndex, lineagesOf, scoreOf } from '../../../web/js/network/network-temporal-pure.ts';
import { callsOf, lastCall } from '../../../web/js/network/network-circuit-past-pure.ts';
import { withoutTerminated } from '../../../web/js/network/network-ended-pure.ts';
import { formerCodes, lifeKey, sessionBook } from '../../../web/js/sessions/session-relays-pure.ts';

const axis = axisOf(24, NOW);
const relay = (id, startHours, over = {}) => ({ session_id: id, session_code: 'k', started_at: ago(startHours * HOUR), ended_at: null,
  successor_code: null, succession: null, hibernated_at: null, woken_at: null, efforts: [], ...over });
const handedTo = (next, endHours) => ({ ended_at: endHours === null ? null : ago(endHours * HOUR), successor_code: 'k', successor_session_id: next,
  succession: 'handoff' });
const chain = (...relays) => new Map(relays.map((one) => [lifeKey(one), one]));
const head = (former, over = {}) => session('k', { session_id: 90, handoff_codes: former.map(() => 'k'), handoff_session_ids: former, ...over });
const seen = (sessions, lives) => {
  const facts = factsOf({ sessions, lives });
  const [row] = lineagesOf(facts, axis, 'alpha').rows;
  return { handoffs: scoreOf(facts, axis).totals.handoffs, spans: row.spans.length, marks: row.handoffs.length };
};

test('a former relay that ended keeps its period and its handoff under the shared code', () => {
  assert.deepEqual(seen([head([81])], chain(relay(81, 9, handedTo(90, 5)), relay(90, 5))), { handoffs: 1, spans: 2, marks: 1 });
});

test('a former relay still open is told apart from its successor by its number', () => {
  assert.deepEqual(seen([head([81])], chain(relay(81, 9, handedTo(90, null)), relay(90, 5))), { handoffs: 1, spans: 2, marks: 1 });
});

test('two handoffs in a row keep three periods and two marks', () => {
  const lives = chain(relay(81, 12, handedTo(85, 8)), relay(85, 8, handedTo(90, 4)), relay(90, 4));
  assert.deepEqual(seen([head([81, 85])], lives), { handoffs: 2, spans: 3, marks: 2 });
});

test('a head that lists its own code as a former one stays in the view and announces no former code', () => {
  const shared = head([81, 85]);
  assert.equal(lineageIndex([shared]).heads.get('k'), shared);
  assert.deepEqual(formerCodes(shared), []);
  assert.deepEqual(formerCodes(session('k', { handoff_codes: ['a', 'k', 'a'] })), ['a']);
});

test('a code alone designates the most recent open relay', () => {
  const former = session('k', { session_id: 1 }), current = session('k', { session_id: 2 }), over = session('k', { session_id: 3, ended_at: ago(HOUR) });
  assert.equal(sessionBook([current, former, over]).find(null, 'k'), current);
  assert.equal(sessionBook([over, former]).find(null, 'k'), former);
});

test('an ended former relay does not take the open one of the same code out of the view', () => {
  const former = session('k', { state: 'ended', ended_at: ago(HOUR) }), current = session('k', { state: 'listening' });
  const threads = [{ id: 1, sessions: [{ code: 'k' }], members: ['k'] }];
  const drawn = withoutTerminated({ sessions: [former, current], threads, humans: [] });
  assert.deepEqual(drawn.sessions, [current]);
  assert.deepEqual(drawn.threads, threads);
});

test('the past calls of two relays of one code are all kept', () => {
  const calls = callsOf({ since: ago(HOUR), step_s: 60, sessions: [{ session_code: 'k', slots: [30] }, { session_code: 'k', slots: [2] }] });
  assert.equal(lastCall(calls, ['k'], NOW), NOW - HOUR + 30 * 60000);
});

test('two sessions of one code keep their own rows, activity and launches', () => {
  const one = session('k', { session_id: 11 }), two = session('k', { session_id: 12 });
  const child = session('c', { session_id: 13, launcher_code: 'k', launcher_session_id: 11 });
  const at = axis.startMs + 5 * axis.stepMs;
  const facts = factsOf({ sessions: [one, two, child], activity: [{ id: 11, code: 'k', slices: [{ start: new Date(at).toISOString(), working_seconds: 300 }] },
    { id: 13, code: 'c', slices: [{ start: new Date(at).toISOString(), working_seconds: 300 }] }] });
  const { rows, still } = lineagesOf(facts, axis, 'alpha');
  assert.deepEqual(rows.map((r) => [r.id, r.parent]), [['#11', null], ['c', '#11']]);
  assert.equal(still, 1);
});
