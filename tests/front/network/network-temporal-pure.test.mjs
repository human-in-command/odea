import { test } from 'node:test';
import assert from 'node:assert/strict';

import { HOUR, MINUTE, NOW, ago, factsOf, life, message, session, work } from './network-temporal-fixtures.mjs';
import { MESSAGE_SECONDS, WINDOW_HOURS, axisOf, exchangesAt, firstFrom, lineageIndex, lineagesOf, scoreOf, stepAt } from '../../../web/js/network/network-temporal-pure.ts';

const axis = axisOf(24, NOW);
const project = (score, key) => score.projects.find((p) => p.key === key);

test('every period is cut on the clock and holds now in its last step', () => {
  for (const hours of WINDOW_HOURS) {
    const a = axisOf(hours, NOW);
    assert.equal(a.endMs - a.startMs, hours * HOUR);
    assert.equal(a.endMs % a.stepMs, 0);
    assert.equal(stepAt(a, NOW), a.count - 1);
    assert.equal(stepAt(a, a.startMs - 1), -1);
    assert.equal(stepAt(a, a.endMs), -1);
  }
  assert.equal(stepAt(axisOf(6, NOW - 4 * MINUTE), NOW - 4 * MINUTE), 71, 'an instant on a boundary opens its own step');
});

test('the thickness is measured work plus messages, whatever the context of the session', () => {
  const at = axis.startMs + 5 * axis.stepMs;
  const score = scoreOf(factsOf({ sessions: [session('a', { metrics: { context: 900000 } })],
    activity: [work('a', at, 300)], messages: [message('a', at + 1), message('a', at + 2)] }), axis);
  const value = project(score, 'alpha').value;
  assert.ok(Math.abs(value[5] - (300 + 2 * MESSAGE_SECONDS) / 600) < 1e-9);
  assert.equal(value[4] + value[6], 0);
});

test('a slice astride two steps is shared between them', () => {
  const at = axis.startMs + 5.5 * axis.stepMs;
  const value = project(scoreOf(factsOf({ sessions: [session('a')], activity: [work('a', at, 600)] }), axis), 'alpha').value;
  assert.ok(Math.abs(value[5] - 0.5) < 1e-9);
  assert.ok(Math.abs(value[6] - 0.5) < 1e-9);
});

test('the running step is measured on its elapsed part, so that a river does not thin out at now', () => {
  const start = axis.endMs - axis.stepMs, elapsed = (NOW - start) / 1000;
  const value = project(scoreOf(factsOf({ sessions: [session('a')], activity: [work('a', start, elapsed)] }), axis), 'alpha').value;
  assert.ok(Math.abs(value[axis.count - 1] - 1) < 1e-9);
});

test('work of a session that was taken over counts for the project of its successor', () => {
  const score = scoreOf(factsOf({ sessions: [session('c', { handoff_codes: ['b'] }), session('b', { handoff_codes: ['a'] })],
    activity: [work('a', NOW - 5 * HOUR, 60)] }), axis);
  assert.equal(project(score, 'alpha').sessions, 1);
  assert.equal(score.totals.unplaced, 0);
  assert.equal(lineageIndex([session('c', { handoff_codes: ['b'] }), session('b', { handoff_codes: ['a'] })]).headOf(null, 'a'), 'c');
});

test('work of an unknown session is told, never given to a project', () => {
  const score = scoreOf(factsOf({ sessions: [session('a')], activity: [work('ghost', NOW - HOUR, 60), work('old', NOW - 40 * HOUR, 60)] }), axis);
  assert.equal(score.totals.unplaced, 1);
  assert.equal(project(score, 'alpha').total, 0);
});

test('sessions of someone else are left out', () => {
  assert.deepEqual(scoreOf(factsOf({ sessions: [session('a', { is_mine: false })] }), axis).projects, []);
});

test('a project flows with a visible share or recent work, and rests otherwise', () => {
  const score = scoreOf(factsOf({
    sessions: [session('a'), session('b', { repo: 'beta' }), session('c', { repo: 'gamma' }), session('d', { repo: 'delta' })],
    activity: [{ code: 'a', slices: Array.from({ length: 100 }, (_, i) => work('a', axis.startMs + i * axis.stepMs, 600).slices[0]) }],
    messages: [message('b', NOW - 9 * HOUR), message('c', NOW - 10 * MINUTE)],
  }), axis);
  assert.deepEqual(score.projects.map((p) => [p.key, p.active]), [['alpha', true], ['beta', false], ['gamma', true], ['delta', false]]);
});

test('a human message is a pulse on the projects it reached, and adds nothing to their work', () => {
  const at = NOW - 3 * HOUR;
  const score = scoreOf(factsOf({ sessions: [session('a'), session('b', { repo: 'beta' })],
    messages: [message(null, at, { readers: ['a'] }), message(null, at + 1, { readers: ['b', 'a'] })] }), axis);
  assert.equal(score.pulses.length, 1);
  assert.equal(score.pulses[0].count, 2);
  assert.deepEqual([...score.pulses[0].projects].sort(), ['alpha', 'beta']);
  assert.deepEqual(project(score, 'beta').humanSteps, [stepAt(axis, at)]);
  assert.equal(project(score, 'alpha').total, 0);
});

test('a handoff stands at the start of the successor; waking from hibernation is not one', () => {
  const lives = new Map([life('a', NOW - 9 * HOUR, { ended_at: ago(3 * HOUR), successor_code: 'b', succession: 'handoff' }), life('b', NOW - 2 * HOUR),
    life('x', NOW - 9 * HOUR, { ended_at: ago(3 * HOUR), successor_code: 'y', succession: 'hibernation' }), life('y', NOW - 2 * HOUR)]);
  const p = project(scoreOf(factsOf({ sessions: [session('b', { handoff_codes: ['a'] }), session('y', { handoff_codes: ['x'] })], lives }), axis), 'alpha');
  assert.deepEqual(p.handoffs, [{ atMs: NOW - 2 * HOUR, code: 'a' }]);
});

test('a bridge joins two projects of a thread once, at its last crossing', () => {
  const sessions = [session('a'), session('a2'), session('b', { repo: 'beta' })];
  const score = scoreOf(factsOf({ sessions, messages: [
    message('a', NOW - 5 * HOUR, { thread: 7, readers: ['b', 'a2'] }), message('b', NOW - 4 * HOUR, { thread: 7, readers: ['a'] }),
    message(null, NOW - 3 * HOUR, { thread: 7, readers: ['a', 'b'] }), message('a', NOW - HOUR, { thread: 8, readers: ['a2'] })] }), axis);
  assert.deepEqual(score.bridges, [{ thread: 7, from: 'beta', to: 'alpha', atMs: NOW - 4 * HOUR, count: 2 }]);
  assert.equal(score.totals.threads, 1);
});

test('agents are on their own after three hours without a human, and only where the history was read', () => {
  const messages = [message(null, NOW - 12 * HOUR), message('a', NOW - 9 * HOUR), message('a', NOW - 8 * HOUR), message(null, NOW - 6 * HOUR), message('a', NOW - HOUR), message(null, NOW - HOUR / 2)];
  const alone = (coveredFromMs) => scoreOf(factsOf({ sessions: [session('a')], messages, coveredFromMs }), axis).alone;
  assert.deepEqual(alone(0), [{ startMs: NOW - 12 * HOUR, endMs: NOW - 6 * HOUR, messages: 2 },
    { startMs: NOW - 6 * HOUR, endMs: NOW - HOUR / 2, messages: 1 }]);
  assert.deepEqual(alone(NOW - 5 * HOUR), [{ startMs: NOW - 5 * HOUR, endMs: NOW - HOUR / 2, messages: 1 }]);
  assert.deepEqual(alone(Infinity), []);
});

test('nothing read yet gives an empty score', () => {
  const score = scoreOf(factsOf({ coveredFromMs: Infinity }), axis);
  assert.deepEqual([score.projects, score.pulses, score.bridges, score.alone], [[], [], [], []]);
});

test('a launched lineage stands under its launcher, even past one that did nothing', () => {
  const sessions = [session('kid', { launcher_code: 'mid', started_at: ago(2 * HOUR) }), session('mid', { launcher_code: 'old', started_at: ago(3 * HOUR) }),
    session('top', { handoff_codes: ['old'], started_at: ago(5 * HOUR) }), session('far', { launcher_code: 'z', started_at: ago(9 * HOUR) }), session('z', { repo: 'beta' })];
  const { rows, still } = lineagesOf(factsOf({ sessions, messages: ['kid', 'top', 'far'].map((c) => message(c, NOW - HOUR)) }), axis, 'alpha');
  assert.deepEqual(rows.map((r) => [r.id, r.parent, r.depth]), [['far', null, 0], ['top', null, 0], ['kid', 'top', 1]]);
  assert.equal(still, 1);
});

test('two sessions that name each other as launcher are both drawn', () => {
  const sessions = [session('a', { launcher_code: 'b' }), session('b', { launcher_code: 'a' })];
  const { rows } = lineagesOf(factsOf({ sessions, messages: [message('a', NOW - HOUR), message('b', NOW - HOUR)] }), axis, 'alpha');
  assert.deepEqual(rows.map((r) => r.id).sort(), ['a', 'b']);
});

test('a lineage runs only while one of its sessions did', () => {
  const lives = new Map([life('a', NOW - 30 * HOUR, { ended_at: ago(10 * HOUR), successor_code: 'b', succession: 'handoff' }), life('b', NOW - 8 * HOUR)]);
  const spans = (over) => lineagesOf(factsOf({ sessions: [session('b', { handoff_codes: ['a'], ...over })], lives, messages: [message('b', NOW - HOUR)] }), axis, 'alpha').rows[0].spans;
  assert.deepEqual(spans({}), [{ startMs: axis.startMs, endMs: NOW - 10 * HOUR }, { startMs: NOW - 8 * HOUR, endMs: NOW }]);
  assert.deepEqual(spans({ hibernated: true, hibernated_at: ago(2 * HOUR) })[1], { startMs: NOW - 8 * HOUR, endMs: NOW - 2 * HOUR });
});

test('the exchanges of an instant join the drawn lineages that wrote to each other in its step', () => {
  const headOf = new Map([['a', 'a'], ['b0', 'b'], ['b', 'b'], ['c', 'c']]);
  const at = axis.startMs + 50 * axis.stepMs;
  const messages = [message('a', at - 1, { readers: ['c'] }), message('a', at, { thread: 3, readers: ['b0', 'a'] }), message('b', at + 5, { thread: 3, readers: ['a', 'c'] }),
    message(null, at + 6, { readers: ['a', 'b'] }), message('a', at + axis.stepMs, { readers: ['c'] })];
  assert.deepEqual(exchangesAt(messages, axis, at + 9, (_, code) => headOf.get(code), new Set(['a', 'b'])), [{ thread: 3, from: 'a', to: 'b', count: 2 }]);
  assert.deepEqual(exchangesAt(messages, axis, axis.startMs - 1, (_, code) => headOf.get(code), new Set(['a', 'b'])), []);
  assert.equal(firstFrom(messages, at), 1);
});

test('a week of forty thousand messages is scored fast enough to follow the screen', () => {
  const week = axisOf(168, NOW), codes = Array.from({ length: 200 }, (_, i) => `s${i}`);
  const sessions = codes.map((c, i) => session(c, { repo: `repo${i % 16}` }));
  const messages = Array.from({ length: 40000 }, (_, i) => message(i % 12 ? codes[i % 200] : null, week.startMs + i * 15000, { readers: [codes[(i * 7) % 200], codes[(i * 3) % 200]] }));
  const from = performance.now();
  assert.equal(scoreOf(factsOf({ sessions, messages }), week).projects.length, 16);
  assert.ok(performance.now() - from < 1000);
});
