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
