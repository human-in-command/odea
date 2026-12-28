import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const reactions = await import(fileURLToPath(new URL(
  '../../../web/js/messages/reactions-pure.js', import.meta.url)));

const thumbsUp = [{ emoji: '👍', libelle: 'Agree', count: 1, mine: true, who: [{ name: 'Alice', me: true }] }];
const none = [];

test('a poll that began before the write is stale for that message', () => {
  const writes = reactions.createReactionWrites();
  const before = writes.generation();
  writes.confirm(10);
  assert.equal(writes.confirmedAfter(10, before), true);
});

test('a poll that began while the write was in flight is stale too', () => {
  const writes = reactions.createReactionWrites();
  const inFlight = writes.generation();
  writes.confirm(10);
  assert.equal(writes.confirmedAfter(10, inFlight), true);
});

test('a poll that began after the confirmation is not stale', () => {
  const writes = reactions.createReactionWrites();
  writes.confirm(10);
  const after = writes.generation();
  assert.equal(writes.confirmedAfter(10, after), false);
});

test('other messages are never stale because of a write elsewhere', () => {
  const writes = reactions.createReactionWrites();
  const before = writes.generation();
  writes.confirm(10);
  assert.equal(writes.confirmedAfter(11, before), false);
  assert.equal(writes.confirmedAfter(11, 0), false);
});

test('a later write on the same message makes an earlier poll stale again', () => {
  const writes = reactions.createReactionWrites();
  writes.confirm(10);
  const between = writes.generation();
  writes.confirm(10);
  assert.equal(writes.confirmedAfter(10, between), true);
  assert.equal(writes.confirmedAfter(10, writes.generation()), false);
});

test('redraw keeps the stale message and still updates the other changed ones', () => {
  const writes = reactions.createReactionWrites();
  const before = writes.generation();
  writes.confirm(10);
  const displayed = new Map([[10, reactions.fingerprint(thumbsUp)], [11, reactions.fingerprint(none)]]);
  const card = { 10: none, 11: thumbsUp };
  assert.deepEqual(reactions.pollRedrawIds(displayed, card, writes, before), [11]);
});

test('redraw updates a message when the poll began after its confirmation', () => {
  const writes = reactions.createReactionWrites();
  writes.confirm(10);
  const after = writes.generation();
  const displayed = new Map([[10, reactions.fingerprint(thumbsUp)]]);
  const card = { 10: none };
  assert.deepEqual(reactions.pollRedrawIds(displayed, card, writes, after), [10]);
});

test('redraw skips a message whose reactions did not change', () => {
  const writes = reactions.createReactionWrites();
  const displayed = new Map([[10, reactions.fingerprint(thumbsUp)]]);
  assert.deepEqual(reactions.pollRedrawIds(displayed, { 10: thumbsUp }, writes, 0), []);
});
