import test from 'node:test';
import assert from 'node:assert/strict';

import { sendStep } from '../../../web/js/threads/thread-send-gestures-pure.ts';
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

test('#3338: "ok" is not swallowed by the "ok for tomorrow" typed while it was failing', async () => {
  const story = sendStory();
  story.type('ok');
  story.server.delayRefusal(500);
  const press = story.press();
  story.type('ok for tomorrow');
  story.rebuild();
  story.server.release();
  await press.done;
  assert.equal(story.field.value, 'ok\n\nok for tomorrow');
});

test('#3338: a failed message comes back to the field once the thread is opened again, and only once', async () => {
  const story = sendStory();
  story.type('hello');
  story.server.refuse(500);
  await story.press().done;
  assert.equal(story.field.value, '', 'shown in the failed bubble only');
  story.leave();
  story.rebuild();
  assert.equal(story.field.value, 'hello');
  assert.equal(story.field.status, 'not sent');
  assert.deepEqual(story.bubbles(), []);
  story.rebuild();
  assert.equal(story.field.value, 'hello');
});

test('#3338: a failed message survives a page reload', async () => {
  const story = sendStory();
  story.type('hello');
  story.server.refuse(500);
  await story.press().done;
  story.reload();
  assert.equal(story.field.value, 'hello');
});

test('#3338: a message still on its way is not put back into a rebuilt thread', async () => {
  const story = sendStory();
  story.type('hello');
  story.server.delay({ id: 9 });
  const press = story.press();
  story.rebuild();
  assert.equal(story.field.value, '');
  story.server.release();
  await press.done;
  story.rebuild();
  assert.equal(story.field.value, '');
});

test('#3338: a failed message taken back or sent again is not put back a second time', async () => {
  const story = sendStory();
  story.type('hello');
  story.server.refuse(500);
  const first = story.press();
  await first.done;
  await first.resume();
  story.rebuild();
  assert.equal(story.field.value, 'hello');

  story.server.refuse(500);
  story.server.reply({ id: 9 });
  const second = story.press();
  await second.done;
  await second.retry();
  story.rebuild();
  assert.equal(story.field.value, '');
});

test('#3338: the quick reply of a "For You" card keeps what was typed while it was sending', () => {
  const returned = (field) => sendStep({ type: 'direct_returned', response: true, keepDraft: false, typed: 'ok', field }, null);
  assert.deepEqual(returned('ok'), [{ type: 'write_field', text: '' }]);
  assert.deepEqual(returned('ok for tomorrow'), []);
});

test('#3338: a message being sent again is not put back into a rebuilt thread', async () => {
  const story = sendStory();
  story.type('hello');
  story.server.refuse(500);
  story.server.delay({ id: 9 });
  const press = story.press();
  await press.done;
  const again = press.retry();
  story.rebuild();
  assert.equal(story.field.value, '');
  story.server.release();
  await again;
});
