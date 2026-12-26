import { test } from 'node:test';
import assert from 'node:assert/strict';
import { livesOf, lifeOf, periodStartOf } from '../../../web/js/network/network-forest-model-pure.js';
import { chainsOf } from '../../../web/js/network/network-forest-columns-pure.js';

const READERS = {
  contextOf: () => [],
  activityOf: () => [],
  lifetimeOf: () => 60,
  worksOf: () => false,
};

test('a session without a history record takes its own start and end, nothing is invented', () => {
  const life = lifeOf({ code: 'a', session_id: 1, started_at: '2026-12-24T08:00:00Z', ended_at: null, state: 'busy' }, undefined, READERS);
  assert.equal(life?.startMs, Date.UTC(2026, 11, 24, 8));
  assert.equal(life?.endMs, Infinity);
  assert.equal(life?.hibernatedMs, null);
  assert.equal(life?.successorCode, null);
});

test('the history gives the successor and the hibernation', () => {
  const record = {
    started_at: '2026-12-24T08:00:00Z', ended_at: '2026-12-24T09:00:00Z', successor_code: 'b', succession: 'handoff',
    hibernated_at: null, woken_at: null,
    efforts: [{ at: '2026-12-24T08:30:00Z', effort: 'max' }, { at: '2026-12-24T08:10:00Z', effort: 'standard' }],
  };
  const life = lifeOf({ code: 'a', session_id: 1, started_at: '2026-12-24T08:00:00Z', state: 'ended' }, record, READERS);
  assert.equal(life?.successorCode, 'b');
  assert.equal(life?.succession, 'handoff');
  assert.equal(life?.endMs, Date.UTC(2026, 11, 24, 9));
});

test('guests and other users are not drawn', () => {
  const lives = livesOf([
    { code: 'mine', session_id: 1, started_at: '2026-12-24T08:00:00Z', is_mine: true },
    { code: 'theirs', session_id: 2, started_at: '2026-12-24T08:00:00Z', is_mine: false },
    { session_id: 3, started_at: '2026-12-24T08:00:00Z' },
  ], new Map(), READERS);
  assert.deepEqual(lives.map((l) => l.code), ['mine']);
});

test('the period starts at the step: a change of period within a step is the same, a change across it is not', () => {
  const STEP = 5 * 60000;
  const now = Date.UTC(2026, 11, 24, 8, 2);
  const at = (h, m) => Date.UTC(2026, 11, 24, h, m);
  assert.equal(periodStartOf(now, -7.5, STEP), at(7, 50));
  assert.equal(periodStartOf(now, -7.4, STEP), at(7, 50), 'within the step');
  assert.equal(periodStartOf(now, -12, STEP), at(7, 50), 'exactly on the step');
  assert.equal(periodStartOf(now, -17, STEP), at(7, 45), 'across the step');
});

const record = (from, to, over = {}) => ({
  started_at: `2026-12-24T${from}:00Z`, ended_at: to ? `2026-12-24T${to}:00Z` : null, successor_code: null, succession: null,
  hibernated_at: null, woken_at: null, ...over,
});

test('the predecessors the overview folds into a head are drawn from the history, one column with the head', () => {
  const head = { code: 'c', session_id: 3, started_at: '2026-12-24T16:00:00Z', is_mine: true, level: 'max', repo: 'r', handoff_codes: ['b', 'a', 'unread'] };
  const records = new Map([
    ['a', record('06:00', '11:00', { successor_code: 'b', succession: 'handoff' })],
    ['b', record('11:00', '16:00')],
    ['c', record('16:00', null)],
  ]);
  const lives = livesOf([head], records, { ...READERS, activityOf: (code) => [[0, code.length]] });
  assert.deepEqual(lives.map((l) => l.code), ['a', 'b', 'c']);
  assert.deepEqual(lives.map((l) => l.successorCode), ['b', 'c', null], 'a link the history does not give follows time');
  assert.ok(lives.every((l) => l.sess.level === 'max' && l.sess.repo === 'r'));
  assert.equal(chainsOf(lives).length, 1);
});

test('a predecessor the overview lists as its own session is not drawn twice', () => {
  const sessions = [
    { code: 'b', session_id: 2, started_at: '2026-12-24T11:00:00Z', handoff_codes: ['a'] },
    { code: 'a', session_id: 1, started_at: '2026-12-24T06:00:00Z', state: 'ended' },
  ];
  const lives = livesOf(sessions, new Map([['a', record('06:00', '11:00', { successor_code: 'b' })]]), READERS);
  assert.deepEqual(lives.map((l) => l.code).sort(), ['a', 'b']);
});

test('the changes of effort of the history are read in time order, and the unreadable ones are dropped', () => {
  const record = {
    started_at: '2026-12-24T08:00:00Z', ended_at: null, successor_code: null, succession: null, hibernated_at: null, woken_at: null,
    efforts: [
      { at: '2026-12-24T08:40:00Z', effort: 'high' },
      { at: 'not a time', effort: 'max' },
      { at: '2026-12-24T08:10:00Z', effort: 'medium', level: 'advanced' },
      { at: '2026-12-24T08:20:00Z', effort: '' },
      { at: '2026-12-24T08:30:00Z', effort: 'low', level: '' },
    ],
  };
  const life = lifeOf({ code: 'a', session_id: 1, started_at: '2026-12-24T08:00:00Z', state: 'busy' }, record, READERS);
  assert.deepEqual(life?.efforts.map((s) => [s.atMs, s.effort, s.level]), [
    [Date.UTC(2026, 11, 24, 8, 10), 'medium', 'advanced'],
    [Date.UTC(2026, 11, 24, 8, 30), 'low', null],
    [Date.UTC(2026, 11, 24, 8, 40), 'high', null],
  ]);
});

test('a life without a history has no change of effort', () => {
  const life = lifeOf({ code: 'a', session_id: 1, started_at: '2026-12-24T08:00:00Z', state: 'busy' }, undefined, READERS);
  assert.deepEqual(life?.efforts, []);
});
