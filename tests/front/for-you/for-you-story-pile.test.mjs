import test from 'node:test';
import assert from 'node:assert/strict';

import { newestWhenAnswered } from '../../../web/js/for-you/for-you-pile-pure.ts';
import { deck, pileStory, question } from './pile-story.mjs';

test('"later" sets the card aside and opens the next one', async () => {
  const story = pileStory();
  await story.later(1);
  assert.deepEqual(story.calls(), [['remind', { request_id: 1, delay: '1h' }]]);
  assert.deepEqual(story.waiting(), ['q2', 'q3']);
  assert.equal(story.selected(), 'q2');
  assert.equal(story.badge(), 2);
});

test('"later" on a card in the middle of the pile moves on from it, not back to the first', async () => {
  const story = pileStory();
  story.open('q2');
  await story.later(2);
  assert.equal(story.selected(), 'q3');
  assert.deepEqual(story.waiting(), ['q1', 'q3']);
});

test('a read sent before "later" does not bring the card back, a later one may', async () => {
  const story = pileStory();
  const all = { questions: [question(1), question(2), question(3)], decks: [], badge: 3 };
  const late = story.read(all);
  await story.later(1);
  late();
  assert.deepEqual(story.waiting(), ['q2', 'q3']);

  story.read(all)();
  assert.deepEqual(story.waiting(), ['q1', 'q2', 'q3']);
  assert.equal(story.selected(), 'q2');
});

test('a refused "later" leaves the card open and says why', async () => {
  const story = pileStory();
  story.server.refuse(409, { why: 'too late' });
  await story.later(1);
  assert.deepEqual(story.seen(), ['remind_error']);
  assert.equal(story.selected(), 'q1');
  assert.deepEqual(story.waiting(), ['q1', 'q2', 'q3']);
});

test('a question answered elsewhere gives way to the newest pending one', async () => {
  const story = pileStory();
  const rows = story.rows();
  const live = [question(3), question(2)];
  assert.equal(newestWhenAnswered(rows, 'q1', live).key, 'q3');
  assert.equal(newestWhenAnswered(rows, 'q2', live), null);

  story.read({ questions: live, decks: [], badge: 2 })();
  assert.deepEqual(story.waiting(), ['q2', 'q3']);
  assert.equal(story.selected(), 'q2');
});

test('a deck answered from its own screen leaves the pile', () => {
  const story = pileStory({ decks: [deck(9)] });
  assert.equal(story.selected(), 'd9');
  story.read({ questions: [question(1)], decks: [deck(9, 'answered')], badge: 1 })();
  assert.deepEqual(story.waiting(), ['q1']);
  assert.equal(story.selected(), 'q1');
});

test('a deleted deck leaves the pile at once, and a late read does not bring it back', async () => {
  const story = pileStory({ questions: [question(1)], decks: [deck(9)] });
  const late = story.read({ questions: [question(1)], decks: [deck(9)], badge: 2 });

  await story.deckGone(9, 99);
  assert.deepEqual(story.waiting(), ['d9', 'q1'], 'detached from another thread: it stays');

  await story.deckGone(9, 7);
  assert.deepEqual(story.waiting(), ['q1']);
  assert.equal(story.selected(), 'q1');
  assert.equal(story.badge(), 1);
  late();
  assert.deepEqual(story.waiting(), ['q1']);
});
