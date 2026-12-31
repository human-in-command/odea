import test from 'node:test';
import assert from 'node:assert/strict';

import { questionsStory } from './questions-story.mjs';

test('answered here: the question stays while the answer is on its way, then stops waiting', async () => {
  const story = questionsStory();
  assert.deepEqual(story.waiting(), [1, 2]);
  story.server.delay({});
  story.type(1, 'yes');
  const sending = story.press(1);
  story.read(2);
  assert.deepEqual(story.shown(), [1, 2], 'kept while it is being sent');
  story.server.release();
  await sending;
  assert.deepEqual(story.shown(), [2]);
  assert.deepEqual(story.waiting(), [2]);
});

test('answered elsewhere: the question leaves the thread, but not from under what is being typed', () => {
  const story = questionsStory();
  story.type(2, 'half written');
  story.read();
  assert.deepEqual(story.shown(), [2]);
  assert.deepEqual(story.waiting(), []);
  assert.equal(story.zone(2).text, 'half written');
  story.leave(2);
  assert.deepEqual(story.shown(), [2]);
  story.type(2, '');
  story.leave(2);
  assert.deepEqual(story.shown(), []);
});

test('a failed send keeps the question and its text, and it can be sent again', async () => {
  const story = questionsStory([1]);
  story.server.refuse(500);
  story.type(1, 'yes');
  await story.press(1);
  story.read(1);
  assert.deepEqual([story.shown(), story.waiting(), story.zone(1).text, story.zone(1).sending], [[1], [1], 'yes', false]);
  story.server.reply({});
  story.server.reply({});
  await story.press(1);
  assert.deepEqual(story.shown(), []);
  assert.deepEqual(story.waiting(), []);
});

test('settled elsewhere with an answer typed: it stays readable through the refusal, until dismissed', async () => {
  const story = questionsStory([1]);
  story.type(1, 'long answer');
  story.settledElsewhere(1);
  story.read();
  story.leave(1);
  assert.equal(story.zone(1).text, 'long answer');
  story.server.refuse(409, { error: 'already_resolved' });
  await story.press(1);
  story.redraw(1);
  assert.deepEqual([story.zone(1).text, story.zone(1).veiled, story.answerShown(1)], ['long answer', true, false]);
  story.dismiss(1);
  assert.equal(story.answerShown(1), true);
});

test('settled elsewhere with nothing typed: the retained answer shows at once, even under focus', () => {
  const story = questionsStory([1]);
  story.type(1, '');
  story.settledElsewhere(1);
  assert.equal(story.answerShown(1), true);
});

test('open and being typed in: the message is not redrawn under the cursor', () => {
  const story = questionsStory([1]);
  story.type(1, 'yes');
  story.redraw(1);
  assert.equal(story.zone(1).text, 'yes');
});

test('withdrawn while being typed in: the text stays', () => {
  const story = questionsStory([1]);
  story.type(1, 'long answer');
  story.withdrawnElsewhere(1);
  story.leave(1);
  story.redraw(1);
  assert.equal(story.zone(1).text, 'long answer');
});
