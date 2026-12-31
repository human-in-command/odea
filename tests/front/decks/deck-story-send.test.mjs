import test from 'node:test';
import assert from 'node:assert/strict';

import { deckStory, image, panel } from './deck-story.mjs';

const CLOSED = ['close', 'notice'];

test('#2449: a deck opened from "For You" closes once the server has confirmed the answer, not before', async () => {
  const story = deckStory();
  story.server.reply({ block: panel(1, { status: 'kept', version: 2 }) });
  await story.choose(1, 'kept');
  assert.deepEqual(story.calls(), [['blocks/1/status?round=1', { status: 'kept', version: 1 }]]);
  assert.equal(story.state.blocks[0].status, 'kept');
  story.seen();

  story.server.delay({});
  const sending = story.send();
  assert.equal(story.state.busy, true);
  assert.deepEqual(story.seen(), [], 'still open while the answer is on its way');
  await story.send();
  story.server.release();
  await sending;

  assert.deepEqual(story.calls(), [['decks/5/feedback?round=1', { action: 'send' }]], 'sent once, a second press does nothing');
  assert.deepEqual(story.seen(), CLOSED);
  assert.equal(story.state.busy, false);
});

test('#2449: an empty choice and a remark on the whole deck close it too', async () => {
  const story = deckStory();
  story.typeOnDeck('for the whole deck');
  await story.send();
  assert.deepEqual(story.calls(), [
    ['decks/5/remarks', { body: 'for the whole deck' }],
    ['decks/5/feedback?round=1', { action: 'send' }],
  ]);
  assert.deepEqual(story.seen(), CLOSED);
  assert.equal(story.brs.readDocument(5), '');
});

test('a deck attached read-only to another thread stays open: its choices are made elsewhere', async () => {
  const story = deckStory({ doc: { is_origin: false, origin_thread_id: 7, access_mode: 'read' } });
  story.typeOnDeck('a remark');
  await story.send();
  assert.deepEqual(story.seen(), ['redraw']);
});

test('an answer already sent says so', async () => {
  const story = deckStory();
  story.server.reply({ already_sent: true });
  await story.send();
  assert.deepEqual(story.effects()[1], { type: 'notice', key: 'te.notice_already_sent' });
});

test('#2452: texts typed and not noted, on a card, an image and the deck, leave with "Send", each on its target', async () => {
  const story = deckStory({ blocks: [panel(1), panel(2), image(3, 2)] });
  story.type(1, 'on the card');
  story.type(3, 'on the image');
  story.typeOnDeck('on the deck');
  assert.match(story.button().label, /3/);
  assert.equal(story.button().disabled, false, 'typed texts are enough to send');

  await story.send();
  assert.deepEqual(story.calls(), [
    ['blocks/1/remarks', { body: 'on the card' }],
    ['blocks/3/remarks', { body: 'on the image' }],
    ['decks/5/remarks', { body: 'on the deck' }],
    ['decks/5/feedback?round=1', { action: 'send' }],
  ]);
  assert.deepEqual(story.seen(), CLOSED);
  assert.equal(story.brs.read(1), '');
  assert.equal(story.brs.read(3), '');
});

test('#2452: a text typed on a selected passage leaves with its passage, and spaces alone leave nothing', async () => {
  const story = deckStory();
  const anchor = { quote: 'the passage', before: '', after: '' };
  story.state.typedAnchors.set(1, anchor);
  story.type(1, 'about this');
  story.type(2, '   ');
  await story.send();
  assert.deepEqual(story.calls(), [
    ['blocks/1/remarks', { body: 'about this', anchor }],
    ['decks/5/feedback?round=1', { action: 'send' }],
  ]);
});

test('refused on the second of three texts, then sent again: nothing leaves twice', async () => {
  const story = deckStory({ blocks: [panel(1), panel(2), panel(3)] });
  story.type(1, 'one');
  story.type(2, 'two');
  story.type(3, 'three');
  story.server.reply({});
  story.server.refuse(422, { why: 'no' });
  await story.send();

  assert.deepEqual(story.calls().map(([path]) => path), ['blocks/1/remarks', 'blocks/2/remarks']);
  const shown = story.effects();
  assert.deepEqual(shown.map((effect) => effect.type), ['redraw', 'show_refusal']);
  assert.equal(shown[1].panel, 2, 'the error names the panel');
  assert.deepEqual([story.brs.read(1), story.brs.read(2), story.brs.read(3)], ['', 'two', 'three']);
  assert.equal(story.state.busy, false);

  await story.send();
  assert.deepEqual(story.calls().map(([path]) => path), ['blocks/2/remarks', 'blocks/3/remarks', 'decks/5/feedback?round=1']);
  assert.deepEqual(story.seen(), CLOSED);
});

test('a refused answer keeps the deck open with what was typed, and it can be sent again', async () => {
  const story = deckStory();
  story.server.refuse(409, { why: 'no' });
  await story.send();
  assert.deepEqual(story.seen(), ['redraw', 'show_refusal']);
  story.calls();
  await story.send();
  assert.deepEqual(story.seen(), CLOSED);
});

test('a text typed while its remark is on the way stays in its field', async () => {
  const story = deckStory();
  story.type(1, 'first words');
  story.server.delay({});
  const sending = story.send();
  story.type(1, 'first words and more');
  story.server.release();
  await sending;
  assert.equal(story.brs.read(1), 'first words and more');
});

test('a remark noted leaves at once and empties its field; refused, the field keeps it', async () => {
  const story = deckStory();
  story.type(1, 'noted');
  await story.note(1);
  assert.deepEqual(story.calls(), [['blocks/1/remarks', { body: 'noted' }]]);
  assert.equal(story.brs.read(1), '');

  story.type(2, 'kept');
  story.server.refuse(422);
  await assert.rejects(story.note(2));
  assert.equal(story.brs.read(2), 'kept');
});

test('a text typed before a reload is still there and leaves with "Send"', async () => {
  const before = deckStory();
  before.type(1, 'from before');
  const after = deckStory({ storage: before.storage });
  await after.send();
  assert.deepEqual(after.calls()[0], ['blocks/1/remarks', { body: 'from before' }]);
});

test('a remark on the whole deck recorded before a refused send is not posted again', async () => {
  const story = deckStory();
  story.typeOnDeck('wider');
  story.server.reply({});
  story.server.refuse(422);
  await story.send();
  assert.deepEqual(story.calls().map(([path]) => path), ['decks/5/remarks', 'decks/5/feedback?round=1']);
  assert.equal(story.brs.readDocument(5), '');
  await story.send();
  assert.deepEqual(story.calls().map(([path]) => path), ['decks/5/feedback?round=1']);
});

test('a refused remark on the whole deck stays in its field and the answer does not leave', async () => {
  const story = deckStory();
  story.typeOnDeck('wider');
  story.server.refuse(422);
  await story.send();
  assert.deepEqual(story.calls().map(([path]) => path), ['decks/5/remarks']);
  assert.equal(story.brs.readDocument(5), 'wider');
});

test('a remark on the whole deck extended while it is on the way stays in its field', async () => {
  const story = deckStory();
  story.typeOnDeck('wider');
  story.server.delay({});
  const sending = story.send();
  story.typeOnDeck('wider, and taller');
  story.server.release();
  await sending;
  assert.equal(story.brs.readDocument(5), 'wider, and taller');
});
