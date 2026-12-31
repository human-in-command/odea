import test from 'node:test';
import assert from 'node:assert/strict';

import { classifyPollMessages } from '../../../web/js/composer/shortcuts-pure.ts';
import { sendStory } from './send-story.mjs';

test('a sent message shows at once, empties the field, and is then confirmed', async () => {
  const story = sendStory({ typed: 'hello' });
  story.server.delay({ id: 9 });
  const press = story.press();
  assert.deepEqual(story.bubbles(), [['hello', 'sending']]);
  assert.equal(story.field.value, '');
  story.server.release();
  assert.equal(await press.done, true);
  assert.deepEqual(story.bubbles(), [['hello', 'sent']]);
  assert.deepEqual(story.sent(), ['hello']);
});

test('a shortcut leaves what is being written in the field', async () => {
  const story = sendStory({ typed: 'half written' });
  await story.press({ content: 'status?', keepDraft: true }).done;
  assert.equal(story.field.value, 'half written');
  assert.deepEqual(story.sent(), ['status?']);
});

test('a refused send stays in the stream and can be sent again', async () => {
  const story = sendStory({ typed: 'hello' });
  story.server.refuse(500);
  story.server.reply({ id: 9 });
  const press = story.press();
  assert.equal(await press.done, false);
  assert.deepEqual(story.bubbles(), [['hello', 'failed']]);
  await press.retry();
  assert.deepEqual(story.bubbles(), [['hello', 'sent']]);
  assert.deepEqual(story.sent(), ['hello', 'hello']);
});

test('a refused send taken back into the field comes before what was typed meanwhile', async () => {
  const story = sendStory({ typed: 'hello' });
  story.server.refuse(500);
  const press = story.press();
  await press.done;
  story.type('and also');
  await press.resume();
  assert.equal(story.field.value, 'hello\n\nand also');
  assert.deepEqual(story.bubbles(), []);
});

test('a message the client finds too long never leaves the field', async () => {
  const story = sendStory({ typed: 'far too long' });
  await story.press({ tooLong: 'too long' }).done;
  assert.equal(story.field.value, 'far too long');
  assert.equal(story.field.status, 'too long');
  assert.deepEqual(story.bubbles(), []);
  assert.deepEqual(story.sent(), []);
});

test('a message the server finds too long comes back into the field', async () => {
  const story = sendStory({ typed: 'long' });
  story.server.refuse(400, { length: true });
  await story.press().done;
  assert.equal(story.field.value, 'long');
  assert.equal(story.field.status, 'too long');
  assert.deepEqual(story.bubbles(), []);
});

test('messages arriving while typing are added once, without touching the field', async () => {
  const story = sendStory({ typed: 'mine' });
  story.server.delay({ id: 11 });
  const press = story.press();
  story.type('next one');
  const poll = classifyPollMessages({ pageItems: [{ id: 10 }, { id: 11 }], after: 9 });
  assert.deepEqual(poll.toAdd.map((m) => m.id), [10, 11]);
  const again = classifyPollMessages({ pageItems: [{ id: 11 }], after: poll.after, shownIds: [10, 11] });
  assert.deepEqual(again.toAdd, []);
  story.server.release();
  await press.done;
  assert.equal(story.field.value, 'next one');
});

test('when the thread is not ready, the field empties once the server has the message', async () => {
  const story = sendStory({ typed: 'hello', tracked: false });
  story.server.delay({ id: 9 });
  const press = story.press();
  assert.equal(story.field.value, 'hello');
  story.server.release();
  await press.done;
  assert.equal(story.field.value, '');
});
