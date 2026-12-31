import test from 'node:test';
import assert from 'node:assert/strict';

import { listStory, page, thread } from './list-story.mjs';

test('opening the screen reads the open threads, then opens one', async () => {
  const story = listStory();
  story.server.reply(page(thread(1), thread(2, { mine: false })));
  await story.send({ type: 'screen_opened' });
  assert.deepEqual(story.paths(), ['/api/v3/threads?state=open']);
  assert.deepEqual(story.shown(), [['miens', [1]], ['agents', [2]]]);
  assert.equal(story.screen.opened, 1);
});

test('Closed reads closed and archived threads, and pressing it again reads nothing', async () => {
  const story = listStory();
  story.server.reply(page(thread(4, { state: 'closed' })));
  story.server.reply(page(thread(3, { state: 'archived' })));
  await story.send({ type: 'filter_pressed', filter: 'clos' });
  assert.deepEqual(story.paths(), ['/api/v3/threads?state=closed', '/api/v3/threads?state=archived']);
  assert.equal(story.screen.filter, 'clos');
  assert.deepEqual(story.shown(), [['clos', [3, 4]]]);
  await story.send({ type: 'filter_pressed', filter: 'clos' });
  assert.deepEqual(story.paths(), []);
});

test('a slow answer for the filter just left never replaces the one now chosen', async () => {
  const story = listStory();
  story.server.delay(page(thread(9)));
  story.server.reply(page(thread(1)));
  const slow = story.send({ type: 'read_asked' });
  await story.send({ type: 'filter_pressed', filter: 'tous' });
  story.server.release();
  await slow;
  assert.deepEqual(story.shown(), [['miens', [1]]]);
  assert.equal(story.screen.drawn, 1);
});

test('the shared scope falls back to everything when the last shared thread goes', async () => {
  const story = listStory();
  story.server.reply(page(thread(1), thread(2, { scope: 'team' })));
  story.server.reply(page(thread(1), thread(2, { scope: 'team' })));
  story.server.reply(page(thread(1)));
  await story.send({ type: 'screen_opened' });
  await story.send({ type: 'scope_pressed', scope: 'partages' });
  assert.deepEqual(story.shown(), [['miens', [2]]]);
  await story.send({ type: 'read_asked' });
  assert.deepEqual([story.screen.scope, story.screen.scopes], ['tous', false]);
  assert.deepEqual(story.shown(), [['miens', [1]]]);
});

test('a search stays through a new message, opens folded sections, and Escape gives the list back', async () => {
  const story = listStory({ folded: ['agents'] });
  const release = thread(2, { mine: false, subject: 'release notes' });
  story.server.reply(page(thread(1), release));
  story.server.reply(page(thread(1), release, thread(3, { participants: [{ name: 'Release bot' }] })));
  await story.send({ type: 'screen_opened' });
  assert.deepEqual(story.shown(), [['miens', [1]], ['agents', 'folded']]);
  await story.type('release');
  assert.deepEqual(story.shown(), [['agents', [2]]]);
  await story.send({ type: 'read_asked' });
  assert.deepEqual(story.shown(), [['miens', [3]], ['agents', [2]]]);
  await story.escape();
  assert.equal(story.screen.field, '');
  assert.deepEqual(story.shown(), [['miens', [1, 3]], ['agents', 'folded']]);
});

test('a failed read says so, and a late failure says nothing over a newer list', async () => {
  const story = listStory();
  story.server.refuse(500, { why: 'the server is away' });
  await story.send({ type: 'read_asked' });
  assert.equal(story.screen.error, 'the server is away');
  story.server.delayRefusal(500, { why: 'too late' });
  story.server.reply(page(thread(1)));
  const slow = story.send({ type: 'read_asked' });
  await story.send({ type: 'read_asked' });
  story.server.release();
  await slow;
  assert.equal(story.screen.error, null);
});

test('a thread created from the closed list brings the open list back', async () => {
  const story = listStory();
  await story.send({ type: 'filter_pressed', filter: 'clos' });
  story.paths();
  await story.send({ type: 'thread_created' });
  assert.equal(story.screen.filter, 'ouverts');
  story.server.reply(page(thread(1)));
  await story.send({ type: 'read_asked' });
  assert.deepEqual(story.paths(), ['/api/v3/threads?state=open']);
});

test('pressing a section while searching changes nothing, neither shown nor kept', async () => {
  const story = listStory({ folded: ['agents'] });
  story.server.reply(page(thread(1), thread(2, { mine: false })));
  await story.send({ type: 'screen_opened' });
  await story.type('thread');
  assert.deepEqual(story.shown(), [['miens', [1]], ['agents', [2]]]);
  await story.press('agents');
  await story.press('miens');
  await story.escape();
  assert.deepEqual(story.shown(), [['miens', [1]], ['agents', 'folded']]);
  await story.press('agents');
  assert.deepEqual(story.shown(), [['miens', [1]], ['agents', [2]]]);
});
