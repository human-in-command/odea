import test from 'node:test';
import assert from 'node:assert/strict';

import { pileStory, question } from './pile-story.mjs';

test('answering the open question takes it off the pile and opens the next one', async () => {
  const story = pileStory();
  assert.equal(story.selected(), 'q1', 'the oldest question opens first');
  story.type(1, 'because');
  await story.answer(1, { options: [0] });

  assert.deepEqual(story.calls(), [['answer', { request_id: 1, options: [0], body: 'because' }]]);
  assert.deepEqual(story.waiting(), ['q2', 'q3']);
  assert.equal(story.selected(), 'q2');
  assert.equal(story.badge(), 2);
  assert.equal(story.drafts.has(1), false);
  const past = story.rows().find((row) => row.key === 'q1');
  assert.equal(past.kind, 'past');
});

test('answering another card than the open one leaves the open one in place', async () => {
  const story = pileStory();
  await story.answer(3, { options: [1] });
  assert.equal(story.selected(), 'q1');
  assert.deepEqual(story.waiting(), ['q1', 'q2']);
});

test('pressing send with nothing chosen nor written sends nothing', async () => {
  const story = pileStory();
  await story.answer(1);
  assert.deepEqual(story.seen(), ['ask_pick']);
  assert.deepEqual(story.calls(), []);
  assert.deepEqual(story.waiting(), ['q1', 'q2', 'q3']);
});

test('a question arriving while the answer is on its way keeps the open card and the typed text', async () => {
  const story = pileStory();
  story.type(2, 'half written');
  story.server.delay({});
  const sending = story.answer(1, { options: [0] });
  await story.answer(1, { options: [0] });
  assert.equal(story.busy(), true, 'the screen does not redraw during a send');

  const grown = { questions: [question(1), question(2), question(3), question(4)], decks: [], badge: 4 };
  story.read(grown)();
  assert.equal(story.selected(), 'q1');
  assert.deepEqual(story.waiting(), ['q1', 'q2', 'q3', 'q4']);

  story.server.release();
  await sending;
  assert.equal(story.calls().length, 1, 'sent once, a second press does nothing');
  assert.equal(story.busy(), false);
  assert.equal(story.selected(), 'q2');
  assert.deepEqual(story.waiting(), ['q2', 'q3', 'q4']);
  assert.equal(story.drafts.get(2), 'half written');
});

test('a read that still lists the answered question does not bring it back', async () => {
  const story = pileStory();
  const stale = { questions: [question(1), question(2), question(3)], decks: [], badge: 3 };
  const late = story.read(stale);
  await story.answer(1, { options: [0] });
  assert.equal(late(), true);
  assert.deepEqual(story.waiting(), ['q2', 'q3']);
  assert.equal(story.badge(), 2);

  story.read(stale)();
  assert.deepEqual(story.waiting(), ['q2', 'q3'], 'even one sent after the answer');
});

test('a read overtaken by a newer one is ignored', async () => {
  const story = pileStory();
  const first = story.read({ questions: [], decks: [], badge: 0 });
  story.read();
  assert.equal(first(), false);
  assert.deepEqual(story.waiting(), ['q1', 'q2', 'q3']);
});

test('a refused answer keeps the card and the text; sending again rereads the request first', async () => {
  const story = pileStory();
  story.type(1, 'my answer');
  story.server.refuse(500);
  story.server.reply({});
  await story.answer(1);
  assert.deepEqual(story.seen(), ['sending', 'not_sent', 'show_failure']);
  assert.equal(story.selected(), 'q1');
  assert.equal(story.drafts.get(1), 'my answer');
  story.calls();

  story.server.reply({});
  story.server.reply({});
  await story.answer(1);
  assert.deepEqual(story.calls(), [
    ['requests/1', undefined],
    ['answer', { request_id: 1, body: 'my answer' }],
  ]);
  assert.equal(story.selected(), 'q2');
  assert.equal(story.drafts.has(1), false);
});

test('a second press during a send has no effect, on this card or on its copy in the thread', async () => {
  const story = pileStory();
  story.server.delayRefusal(500);
  story.server.reply({});
  const sending = story.answer(1, { options: [0] });
  assert.deepEqual(story.seen(), ['sending']);
  await story.answer(1, { options: [1] });
  assert.deepEqual(story.seen(), []);
  story.server.release();
  await sending;
  assert.deepEqual(story.seen(), ['not_sent', 'show_failure']);
});

test('retrying a question answered meanwhile posts nothing and takes it off the pile', async () => {
  const story = pileStory();
  story.type(1, 'my answer');
  story.server.refuse(500);
  story.server.reply({});
  await story.answer(1);
  story.calls();

  story.server.reply({ answer: {} });
  await story.answer(1);
  assert.deepEqual(story.calls(), [['requests/1', undefined]]);
  assert.deepEqual(story.waiting(), ['q2', 'q3']);
  assert.equal(story.selected(), 'q2');
});
