import assert from 'node:assert/strict';
import { test } from 'node:test';

import { answerIsSent, readerGesture } from '../../../web/js/decks/decks-answer-pure.ts';
import { playStory, simulatedServer } from '../gesture-story.mjs';

test('a deck closes once its answers are sent, and only after the server has replied', async () => {
  const server = simulatedServer();
  server.reply({ reader: { state: 'answered', unsent: false } });
  const sent = (world) => answerIsSent({ doc: {}, reader: world.sync.reader, threadState: 'open' });
  const world = await playStory([
    {
      gesture(world) {
        world.sync = { reader: { state: 'open', unsent: true }, gestures: 0, gestureMark: 0, mustReread: false };
      },
      expect(world) {
        assert.equal(sent(world), false, 'before the send the deck stays open');
      },
    },
    {
      async gesture(world) {
        world.reply = await readerGesture(world.sync, () => {}, () => server.answer({ method: 'POST', path: '/api/v3/ui/decks/1/answer' }));
      },
      expect(world) {
        assert.equal(sent(world), true, 'after the reply the deck is answered, so it closes');
      },
    },
  ]);
  assert.equal(world.reply.reader.state, 'answered');
  assert.deepEqual(server.calls.map((call) => `${call.method} ${call.path}`), ['POST /api/v3/ui/decks/1/answer']);
});
