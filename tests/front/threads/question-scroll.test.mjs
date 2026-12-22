import test from 'node:test';
import assert from 'node:assert/strict';

import {
  stickAfterNewMessages,
  stickAfterThreadResponse,
  pendingQuestionBelow,
} from '../../../web/js/threads/question-bubble-pure.js';

test('pendingQuestionBelow detects stacked questions below', () => {
  assert.equal(pendingQuestionBelow(120, []), false);
  assert.equal(pendingQuestionBelow(300, [80, 180]), false);
  assert.equal(pendingQuestionBelow(120, [80, 340]), true);
  assert.equal(pendingQuestionBelow(120, [120]), true);
});

test('stickAfterThreadResponse freezes scroll while another question remains below', () => {
  // Stack of questions touching the very bottom of the thread (`wasStuck: true`):
  // answering the 1st MUST NOT leave the stream stuck at the bottom.
  assert.equal(stickAfterThreadResponse({ wasStuck: true, questionBelow: true }), false);
  assert.equal(stickAfterThreadResponse({ wasStuck: false, questionBelow: true }), false);

  // Single question at the bottom of the thread: keeps the natural follow of the bottom.
  assert.equal(stickAfterThreadResponse({ wasStuck: true, questionBelow: false }), true);

  // Single question higher in the history (user scrolled up): does not jump to the bottom.
  assert.equal(stickAfterThreadResponse({ wasStuck: false, questionBelow: false }), false);
});

test('stickAfterNewMessages does not scroll back down on inline question reply', () => {
  const msgHumain = [{ id: 104, author: { agent_type: 'humain' } }];
  const msgAgent = [{ id: 105, author: { agent_type: 'claude-code' } }];

  // Frozen inline answer: the human message created by /api/ui/reponse does NOT force the jump to the bottom.
  assert.equal(stickAfterNewMessages({
    wasStuck: false,
    messages: msgHumain,
    humanType: 'humain',
    threadReplyInFlight: true,
  }), false);

  // Normal message sent from the composer: does stick to the bottom.
  assert.equal(stickAfterNewMessages({
    wasStuck: false,
    messages: msgHumain,
    humanType: 'humain',
    threadReplyInFlight: false,
  }), true);

  // Agent message while reading higher up: stays up.
  assert.equal(stickAfterNewMessages({
    wasStuck: false,
    messages: msgAgent,
    humanType: 'humain',
    threadReplyInFlight: false,
  }), false);

  // Already at the bottom: stays at the bottom.
  assert.equal(stickAfterNewMessages({
    wasStuck: true,
    messages: msgAgent,
    humanType: 'humain',
    threadReplyInFlight: false,
  }), true);
});
