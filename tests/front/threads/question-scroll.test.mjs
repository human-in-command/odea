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
  assert.equal(stickAfterThreadResponse({ wasStuck: true, questionBelow: true }), false);
  assert.equal(stickAfterThreadResponse({ wasStuck: false, questionBelow: true }), false);

  assert.equal(stickAfterThreadResponse({ wasStuck: true, questionBelow: false }), true);

  assert.equal(stickAfterThreadResponse({ wasStuck: false, questionBelow: false }), false);
});

test('stickAfterNewMessages does not scroll back down on inline question reply', () => {
  const msgHumain = [{ id: 104, author: { agent_type: 'human' } }];
  const msgAgent = [{ id: 105, author: { agent_type: 'claude-code' } }];

  assert.equal(stickAfterNewMessages({
    wasStuck: false,
    messages: msgHumain,
    humanType: 'human',
    threadReplyInFlight: true,
  }), false);

  assert.equal(stickAfterNewMessages({
    wasStuck: false,
    messages: msgHumain,
    humanType: 'human',
    threadReplyInFlight: false,
  }), true);

  assert.equal(stickAfterNewMessages({
    wasStuck: false,
    messages: msgAgent,
    humanType: 'human',
    threadReplyInFlight: false,
  }), false);

  assert.equal(stickAfterNewMessages({
    wasStuck: true,
    messages: msgAgent,
    humanType: 'human',
    threadReplyInFlight: false,
  }), true);
});
