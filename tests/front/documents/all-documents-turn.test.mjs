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
  assert.equal(B.groupOf({ vue: 'pour_moi' }), 'tour');
  assert.equal(B.groupOf({}), 'tour');
  assert.equal(B.groupOf({ vue: 'a_trancher' }), 'fil');
});

test('no grouping is stored as a choice: the state carries "" until the reader picks one', () => {
  assert.equal(B.viewState({ vue: 'pour_moi' }).groupe, '');
  assert.equal(B.viewState({ vue: 'pour_moi', groupe: 'bogus' }).groupe, '');
});

test('an explicit grouping choice is kept, whatever the view', () => {
  assert.equal(B.groupOf({ vue: 'pour_moi', groupe: 'date' }), 'date');
  assert.equal(B.groupOf({ vue: 'pour_moi', groupe: 'fil' }), 'fil');
  assert.equal(B.groupOf({ vue: 'a_trancher', groupe: 'date' }), 'date');
});

test('switching view without a choice recomputes the default at each view', () => {
  // "For me" -> "To decide" -> "For me": the default follows the view, nothing is carried over
  const state = B.viewState({ vue: 'pour_moi' });
  const toDecide = B.viewState({ ...state, vue: 'a_trancher' });
  assert.equal(B.groupOf(toDecide), 'fil');
  assert.equal(B.groupOf(B.viewState({ ...toDecide, vue: 'pour_moi' })), 'tour');
});

test('an old memory with a "groupe" key is not a choice: "For me" opens "By turn"', () => {
  const remembered = B.rememberedView(JSON.stringify({ vue: 'pour_moi', groupe: 'fil' }));
  assert.equal(remembered.vue, 'pour_moi');
  assert.equal(B.groupOf(B.viewState(remembered)), 'tour');
});

test('memory keeps the grouping only when the reader chose one', () => {
  assert.deepEqual(B.memoryOf({ vue: 'pour_moi' }), { vue: 'pour_moi', groupeChoisi: null });
  assert.deepEqual(B.memoryOf({ vue: 'pour_moi', groupe: 'date' }), { vue: 'pour_moi', groupeChoisi: 'date' });
  const back = B.rememberedView(JSON.stringify(B.memoryOf({ vue: 'a_trancher', groupe: 'auteur' })));
  assert.equal(B.groupOf(B.viewState(back)), 'auteur');
});

test('unreadable memory is ignored', () => {
  assert.deepEqual(B.rememberedView('not json'), {});
  assert.deepEqual(B.rememberedView(null), {});
});
