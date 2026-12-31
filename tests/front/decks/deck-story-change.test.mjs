import test from 'node:test';
import assert from 'node:assert/strict';

import { versionToHold } from '../../../web/js/decks/decks-version-pure.ts';
import { deckStory, panel } from './deck-story.mjs';

test('filed without answering, from the page or the menu: the deck closes once the server has filed it', async () => {
  const story = deckStory();
  await story.file();
  assert.deepEqual(story.calls(), [['/api/v3/ui/documents/file?round=1', { ids: [5] }]]);
  assert.deepEqual(story.seen(), ['draw_menu', 'mark_listed', 'refresh_next', 'close']);
});

test('filing with a text not sent asks first, and sends nothing by surprise', async () => {
  const story = deckStory();
  story.type(1, 'not sent');
  await story.file(true);
  assert.deepEqual(story.calls(), []);
  assert.deepEqual(story.seen(), ['ask_file_anyway']);
});

test('a refused filing keeps the deck open and says why', async () => {
  const story = deckStory();
  story.server.refuse(422, { why: 'no' });
  await story.file();
  assert.deepEqual(story.seen(), ['show_refusal']);
  assert.equal(story.state.busy, false);
});

test('a new version arrives while reading: the answer goes to the version on screen', async () => {
  const story = deckStory();
  story.state.heldRound = versionToHold(story.state.doc, { round: 2 }, { selectedRound: null, heldRound: null, latestRound: 1, reader: null });
  assert.equal(story.state.heldRound, 1);
  await story.send();
  assert.deepEqual(story.calls(), [['decks/5/feedback?round=1', { action: 'send' }]]);
});

test('filing a version that is no longer the newest reads the deck again instead of closing it', async () => {
  const story = deckStory();
  story.state.heldRound = 1;
  story.server.reply({ newer: [5] });
  await story.file();
  assert.deepEqual(story.seen(), ['read_deck']);
  assert.equal(story.state.heldRound, null);
  assert.equal(story.state.doc, null);
});

test('a choice made meanwhile by someone else is shown, not overwritten', async () => {
  const story = deckStory();
  story.server.refuse(409, { error: 'stale_version', block: panel(1, { status: 'to_redo', version: 2 }) });
  await story.choose(1, 'kept');
  assert.deepEqual(story.seen(), ['redraw', 'redraw', 'read_deck']);
  assert.equal(story.state.blocks[0].status, 'to_redo');
  assert.ok(story.state.notes.get(1));
  assert.equal(story.state.sending.size, 0);
});
