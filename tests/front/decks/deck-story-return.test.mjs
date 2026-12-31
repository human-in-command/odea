import test from 'node:test';
import assert from 'node:assert/strict';

import { leaveDeck } from '../../../web/js/documents/documents-screen-pure.ts';
import { deckStory, TID, DOC } from './deck-story.mjs';

function browsing(...visited) {
  const history = [...visited];
  return {
    at: () => history.at(-1),
    open: (path) => { history.push(path); },
    follow: (effects) => {
      if (!effects.some((effect) => effect.type === 'close')) return;
      const way = leaveDeck(history.length, TID);
      if (way.back) history.pop();
      else history.push(way.path);
    },
  };
}

for (const [from, origin] of [['For You', '/'], ['a thread', `/threads/${TID}`], ['Documents', '/documents']]) {
  test(`a deck opened from ${from} stays while the answer is on its way, then goes back there`, async () => {
    const browser = browsing(origin);
    browser.open(`/threads/${TID}/doc/t${DOC}`);
    const story = deckStory();
    story.server.delay({});
    story.typeOnDeck('a remark');
    const sending = story.send();
    browser.follow(story.effects());
    assert.equal(browser.at(), `/threads/${TID}/doc/t${DOC}`);
    story.server.release();
    await sending;
    browser.follow(story.effects());
    assert.equal(browser.at(), origin);
  });
}

test('a deck opened by its link, with nothing before it, leaves for its thread', async () => {
  const browser = browsing(`/threads/${TID}/doc/t${DOC}`);
  const story = deckStory();
  await story.file();
  browser.follow(story.effects());
  assert.equal(browser.at(), `/threads/${TID}`);
});
