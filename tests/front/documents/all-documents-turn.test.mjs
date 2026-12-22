// Pure unit tests: the Documents view grouped by turn (#1677) — the groups "waiting for
// you", "waiting for the agent", "nothing to do", and the default grouping of "For me".
// Neither DOM nor network.
//
// COMMAND (from the repository root):
//   node --test tests/front/documents/all-documents-turn.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const js = (f) => fileURLToPath(new URL(`../../../web/js/documents/${f}`, import.meta.url));
const D = await import(js('all-documents-groups-pure.js'));
const B = await import(js('all-documents-basics-pure.js'));

const MAINTENANT = new Date('2026-12-22T10:00:00Z');
const doc = (id, turn) => ({ id, thread_id: 1, thread_subject: 'Fil', title: `Doc ${id}`, turn, activity_at: '2026-12-22T09:00:00Z' });

test('groupUp by turn: waiting for you, then the agent, then nothing; items keep their order', () => {
  const xs = [doc(1, 'none'), doc(2, 'agent'), doc(3, 'human'), doc(4, 'human'), doc(5, undefined)];
  const groups = D.groupUp(xs, 'tour', MAINTENANT);
  assert.deepEqual(groups.map((g) => g.cle), ['thuman', 'tagent', 'tnone']);
  assert.deepEqual(groups[0].items, [xs[2], xs[3]]);
  assert.deepEqual(groups[1].items, [xs[1]]);
  // an item without a turn waits for nobody: it lands with "nothing to do"
  assert.deepEqual(groups[2].items, [xs[0], xs[4]]);
});

test('groupUp by turn: a group with no item is not listed', () => {
  const groups = D.groupUp([doc(1, 'agent')], 'tour', MAINTENANT);
  assert.deepEqual(groups.map((g) => g.cle), ['tagent']);
});

test('"By turn" is offered among the groupings', () => {
  assert.ok(B.GROUPS.some((g) => g.cle === 'tour'));
});

test('"For me" groups by turn by default; the other views keep "By thread"', () => {
  assert.equal(B.viewState({ vue: 'pour_moi' }).groupe, 'tour');
  assert.equal(B.viewState({}).groupe, 'tour');
  assert.equal(B.viewState({ vue: 'a_trancher' }).groupe, 'fil');
});

test('an explicit grouping choice is kept', () => {
  assert.equal(B.viewState({ vue: 'pour_moi', groupe: 'date' }).groupe, 'date');
  assert.equal(B.viewState({ vue: 'pour_moi', groupe: 'fil' }).groupe, 'fil');
});
