import test from 'node:test';
import assert from 'node:assert/strict';

import { sendStory } from './send-story.mjs';

test('#3338: a send that fails after the thread was rebuilt gives the text back to the field now shown', async () => {
  const story = sendStory();
  story.type('hello');
  story.server.delayRefusal(500);
  const press = story.press();
  story.rebuild();
  story.type('and also');
  story.server.release();
  await press.done;
  assert.equal(story.field.value, 'hello\n\nand also');
  assert.equal(story.field.status, 'not sent');
  assert.equal(story.draft(), 'hello\n\nand also');
});

test('#3338: a send that fails after the thread was left goes back to its own draft', async () => {
  const story = sendStory();
  story.type('hello');
  story.server.delayRefusal(500);
  const press = story.press();
  story.leave();
  story.field.value = 'text of the other thread';
  story.server.release();
  await press.done;
  assert.equal(story.draft(), 'hello');
  assert.equal(story.field.value, 'text of the other thread');
});

test('#3338: a message the server finds too long comes back before what was typed meanwhile', async () => {
  const story = sendStory();
  story.type('long');
  story.server.delayRefusal(400, { length: true });
  const press = story.press();
  story.type('newer');
  story.server.release();
  await press.done;
  assert.equal(story.field.value, 'long\n\nnewer');
});

test('#3338: a shortcut the server finds too long does not replace what is being written', async () => {
  const story = sendStory();
  story.type('my draft');
  story.server.refuse(400, { length: true });
  await story.press({ content: 'preset', keepDraft: true }).done;
  assert.equal(story.field.value, 'preset\n\nmy draft');
});

test('#3338: text typed while the thread is not ready survives the confirmation', async () => {
  const story = sendStory({ tracked: false });
  story.type('hello');
  story.server.delay({ id: 9 });
  const press = story.press();
  story.type('hello, and more');
  story.server.release();
  await press.done;
  assert.equal(story.field.value, 'hello, and more');
});

test('#3338: text typed while attachments upload is not emptied with the message', async () => {
  const story = sendStory();
  story.type('hello, typed during the upload');
  await story.press({ content: 'hello', typed: 'hello' }).done;
  assert.equal(story.field.value, 'hello, typed during the upload');
});
