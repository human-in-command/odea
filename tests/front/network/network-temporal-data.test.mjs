import { test } from 'node:test';
import assert from 'node:assert/strict';

import { HOUR, MINUTE, NOW, session } from './network-temporal-fixtures.mjs';
import { createTemporalReader } from '../../../web/js/network/network-temporal-data.ts';
import { activityAsked, messagesRead, nextSlice, sessionsMerged } from '../../../web/js/network/network-temporal-reads-pure.ts';

test('the history is read from now, then what is new, then what is older, a day at most each time', () => {
  const from = NOW - 168 * HOUR;
  assert.deepEqual(nextSlice(null, -Infinity, from, NOW), { until: null, hours: 24 });
  assert.deepEqual(nextSlice(null, -Infinity, NOW - 6 * HOUR + 1, NOW), { until: null, hours: 6 });
  const held = { from: NOW - 24 * HOUR, to: NOW };
  assert.deepEqual(nextSlice(held, NOW, from, NOW + 10), { until: held.from, hours: 24 });
  assert.deepEqual(nextSlice(held, NOW, from, NOW + 2 * MINUTE), { until: null, hours: 1 });
  assert.equal(nextSlice(held, NOW, NOW - 6 * HOUR, NOW + 10), null);
});

test('the activity asked for covers the period in its own steps, within what the server serves', () => {
  assert.equal(activityAsked(24, NOW).step, 10);
  assert.ok(activityAsked(24, NOW).since <= 24 * 60);
  assert.deepEqual(activityAsked(168, NOW).step, 60);
  assert.ok(activityAsked(168, NOW + 59 * MINUTE).since <= 10080);
});

test('an older session already told by a current lineage is not told twice', () => {
  const current = session('b', { handoff_codes: ['a'] });
  const merged = sessionsMerged([current], [session('a'), session('b', { session_id: current.session_id }), session('c')]);
  assert.deepEqual(merged.map((s) => s.code), ['b', 'c']);
});

test('an older session is kept when only its code is the one of a current session', () => {
  const current = session('k'), older = session('k');
  assert.deepEqual(sessionsMerged([current], [older]), [current, older]);
});

test('a message without a readable date is dropped', () => {
  assert.deepEqual(messagesRead([{ id: 1, at: 'never', thread_id: 1, author_code: null, author_human: true, reader_codes: null }]), []);
  assert.deepEqual(messagesRead(null), []);
});

function server(answer = () => ({})) {
  const paths = [];
  const env = { now: NOW, paths, fail: false };
  env.get = async (path) => {
    paths.push(path);
    if (env.fail) throw new Error('down');
    const q = new URL(path, 'http://x').searchParams;
    if (path.includes('activity/history')) return { sessions: [] };
    if (path.includes('ui/overview')) return { window: { sessions: [session('old')], threads: [{ id: 5, subject: 'older' }] } };
    const until = q.get('until') ? Date.parse(q.get('until')) : env.now - 2 * MINUTE;
    return { since: new Date(until - q.get('window_h') * HOUR).toISOString(), until: new Date(until).toISOString(), next_until: null, messages: [], lives: { sessions: [] }, ...answer(until) };
  };
  return env;
}
const settled = () => new Promise((resolve) => { setTimeout(resolve, 5); });
const history = (env) => env.paths.filter((p) => p.includes('message-history'));

test('a day is read once, kept, and refreshed after a minute, even from a server two minutes late', async () => {
  const env = server();
  const reader = createTemporalReader({ get: env.get, clock: () => env.now, onChange: () => {} });
  assert.equal(reader.facts(24, null).state, 'loading');
  reader.read(24, 'all', () => true);
  reader.read(24, 'all', () => true);
  await settled();
  const first = history(env).length;
  assert.ok(first <= 2, String(first));
  assert.equal(reader.facts(24, null).state, 'ready');
  reader.read(24, 'all', () => true);
  await settled();
  assert.equal(history(env).length, first);
  env.now += 61000;
  reader.read(24, 'all', () => true);
  await settled();
  assert.equal(history(env).length, first + 1);
  assert.equal(env.paths.some((p) => p.includes('overview')), false);
});

test('a week is read back day by day with its own sessions, and stops when it is no longer looked at', async () => {
  const env = server();
  const reader = createTemporalReader({ get: env.get, clock: () => env.now, onChange: () => {} });
  let left = 3;
  reader.read(168, 'all', () => left-- > 0);
  await settled();
  assert.equal(history(env).length, 3);
  assert.equal(reader.facts(168, null).state, 'loading');
  reader.read(168, 'all', () => true);
  await settled();
  const { state, facts, subjects } = reader.facts(168, { sessions: [session('new')], threads: [{ id: 5, subject: 'current' }] });
  assert.equal(state, 'ready');
  assert.deepEqual(facts.sessions.map((s) => s.code), ['new', 'old']);
  assert.equal(subjects.get(5), 'current');
});

test('a failed read is told, keeps what was read, and waits before the next try', async () => {
  const env = server((until) => ({ messages: [{ id: 1, at: new Date(until - MINUTE).toISOString(), thread_id: 1, author_code: 'a', author_human: false, reader_codes: [] }] }));
  let changes = 0;
  const reader = createTemporalReader({ get: env.get, clock: () => env.now, onChange: () => { changes += 1; } });
  reader.read(6, 'all', () => true);
  await settled();
  env.fail = true;
  env.now += 61000;
  reader.read(6, 'all', () => true);
  await settled();
  assert.equal(reader.facts(6, null).state, 'failed');
  assert.equal(reader.facts(6, null).facts.messages.length, 1);
  const tried = env.paths.length;
  reader.read(6, 'all', () => true);
  await settled();
  assert.equal(env.paths.length, tried);
  assert.ok(changes > 0);
  env.fail = false;
  env.now += 31000;
  reader.read(6, 'all', () => true);
  await settled();
  assert.equal(reader.facts(6, null).state, 'ready');
});

test('another context filter forgets everything, a late answer of the former one included', async () => {
  let release;
  const env = server();
  const get = (path) => (path.includes('message-history') && !release
    ? new Promise((resolve) => { release = () => env.get(path).then((r) => resolve({ ...r, messages: [{ id: 9, at: r.until, thread_id: 1, author_code: 'a', author_human: false }] })); })
    : env.get(path));
  const reader = createTemporalReader({ get, clock: () => env.now, onChange: () => {} });
  reader.read(24, 'work', () => true);
  reader.read(24, 'personal', () => true);
  await settled();
  release();
  await settled();
  assert.equal(reader.facts(24, null).facts.messages.length, 0);
  assert.equal(reader.facts(24, null).state, 'ready');
});

test('a server that gives nothing older is not asked again without end', async () => {
  const env = server();
  const stuck = { since: new Date(NOW - 24 * HOUR).toISOString(), until: new Date(NOW).toISOString() };
  const get = async (path) => ({ ...await env.get(path), ...(path.includes('message-history') ? stuck : {}) });
  const reader = createTemporalReader({ get, clock: () => env.now, onChange: () => {} });
  reader.read(168, 'all', () => true);
  await settled();
  assert.equal(history(env).length, 2);
});
