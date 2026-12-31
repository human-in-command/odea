import test from 'node:test';
import assert from 'node:assert/strict';
import * as B from '../../../web/js/sessions/sessions-board-pure.ts';

const s = (id, extra) => ({ id, code: `c${id}`, repo: 'forge', machine: 'desk', state: 'listening',
  ended_at: null, metrics: null, ...extra });
const hib = (id, extra) => s(id, { state: 'hibernated', hibernated: true, ended_at: '2026-12-01T10:00:00Z', ...extra });
const ids = (l) => l.map((x) => x.id);
const rows = (list, view, sort = 'activity') => B.boardRows(B.orderBoard(null, list, view, sort), list, view);

test('the board holds open and hibernated sessions, never ended ones', () => {
  assert.deepEqual(ids(B.boardSessions([s(1), hib(2), s(3, { ended_at: '2026-12-01T10:00:00Z' })])), [1, 2]);
});

test('the three main columns are always there; a rare state adds its own after them', () => {
  assert.deepEqual(B.boardColumns([]), ['busy', 'listening', 'hibernated']);
  assert.deepEqual(B.boardColumns([s(1, { state: 'inactive' }), s(2, { state: 'unreachable' })]),
    ['busy', 'listening', 'hibernated', 'unreachable', 'inactive']);
});

test('rows: fullest first then alphabetical, no project or machine last', () => {
  const list = [s(1, { repo: 'b' }), s(2, { repo: 'aucun' }), s(3, { repo: 'a' }), s(4, { repo: 'c' }), s(5, { repo: 'c' })];
  assert.deepEqual(rows(list, 'project').map((r) => r.key), ['c', 'a', 'b', '']);
  assert.deepEqual(rows([s(1, { machine: null }), s(2)], 'machine').map((r) => r.key), ['desk', '']);
});

test('a reread keeps rows and names in place; an emptied row stays; newcomers go last', () => {
  const first = [s(1, { repo: 'a' }), s(2, { repo: 'a' }), s(3, { repo: 'b' })];
  const order = B.orderBoard(null, first, 'project', 'context');
  const next = [s(1, { repo: 'a', metrics: { percent: 90 } }), s(4, { repo: 'b', metrics: { percent: 99 } }),
    s(5, { repo: 'b' }), s(6, { repo: 'b' })];
  const after = B.boardRows(B.orderBoard(order, next, 'project', 'context'), next, 'project');
  assert.deepEqual(after.map((r) => [r.key, ids(r.sessions)]), [['a', [1]], ['b', [4, 5, 6]]]);
  const emptied = B.boardRows(order, [s(3, { repo: 'b' })], 'project');
  assert.deepEqual(emptied.map((r) => [r.key, ids(r.sessions)]), [['a', []], ['b', [3]]]);
});

test('sorts: most recent activity, fullest context, highest cost, unmeasured last', () => {
  const list = [s(1), s(2, { last_seen_at: '2026-12-02T10:00:00Z', metrics: { percent: 10 }, usage: { estimated_cost_usd: 5 } }),
    s(3, { last_seen_at: '2026-12-01T10:00:00Z', metrics: { percent: 80 }, usage: { estimated_cost_usd: 1 } })];
  assert.deepEqual(B.orderBoard(null, list, 'project', 'activity').ids, [2, 3, 1]);
  assert.deepEqual(B.orderBoard(null, list, 'project', 'context').ids, [3, 2, 1]);
  assert.deepEqual(B.orderBoard(null, list, 'project', 'cost').ids, [2, 3, 1]);
});

test('the value beside a name follows the sort; a hibernated session has no live context', () => {
  const asleep = hib(1, { metrics: { percent: 70 }, usage: { estimated_cost_usd: 2 } });
  assert.equal(B.chipValue(asleep, 'activity', '2 h'), '2 h');
  assert.equal(B.chipValue(s(2), 'activity', '2 h'), '');
  assert.equal(B.chipValue(asleep, 'context', '2 h'), '');
  assert.equal(B.chipValue(s(2, { metrics: { percent: 40 } }), 'context', null), '40 %');
  assert.equal(B.chipValue(asleep, 'cost', null), '~$2.00');
});

test('stored sort and view: a former value is read, an unknown one falls back', () => {
  assert.equal(B.parseSort('contexte'), 'context');
  assert.equal(B.parseSort('tokens'), 'activity');
  assert.equal(B.parseSort(null), 'activity');
  assert.equal(B.parseView('colonnes'), 'project');
  assert.equal(B.parseView('machine'), 'machine');
});
