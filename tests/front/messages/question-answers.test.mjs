import { test } from 'node:test';
import assert from 'node:assert/strict';

import {
  buildEachAnswerView,
  eachChosenOptionIndices,
  extractOptionLabels,
  isEachAnswerState,
  personLabel,
  questionIdsToReread,
} from '../../../web/js/messages/question-answers-pure.ts';
import { detailVerdict, sendChecked } from '../../../web/js/for-you/for-you-send-pure.ts';
import { forYouTopSignature, questionSignature } from '../../../web/js/for-you/for-you-sections-pure.ts';
import { recordSettledQuestion, NO_HISTORY } from '../../../web/js/for-you/for-you-frieze-pure.ts';
import { messageRenderSig, shouldRebuildMessage } from '../../../web/js/messages/message-diff-pure.ts';
import { TEXTS as MSG_TEXTS } from '../../../web/js/i18n/i18n-messages-pure.ts';
import { TEXTS as FY_TEXTS } from '../../../web/js/i18n/i18n-for-you-pure.ts';
import { setAppLanguage, tn, tp } from '../../../web/js/i18n/i18n-pure.ts';
import { installDom } from '../for-you/for-you-fake-dom.mjs';

globalThis.addEventListener ??= () => {};

const aliceAnswer = {
  agent_id: 10,
  user_id: 1,
  handle: 'alice@box',
  name: 'Alice',
  answered_at: '2026-12-28T10:15:00Z',
  options: [0],
  text: 'Ship after lunch',
};

const bobAutoAnswer = {
  agent_id: 11,
  user_id: 2,
  handle: 'bob@box',
  name: 'Bob',
  answered_at: '2026-12-28T10:20:00Z',
  options: [1],
  automatic: true,
};

const claireMissing = { agent_id: 12, user_id: 3, handle: 'claire@box', name: 'Claire' };
const danLeft = { agent_id: 13, user_id: 4, handle: 'dan@box', name: 'Dan', left_at: '2026-12-28T10:05:00Z' };
const eveClosed = { agent_id: 14, user_id: 5, handle: 'eve@box', name: 'Eve' };

const partialEachState = {
  mode: 'each',
  settled: false,
  answered_count: 1,
  expected_count: 2,
  answers: [aliceAnswer],
  missing: [claireMissing],
  left: [danLeft],
  closed: [eveClosed],
};

const settledEachState = {
  mode: 'each',
  settled: true,
  answered_count: 2,
  expected_count: 2,
  answers: [aliceAnswer, bobAutoAnswer],
  missing: [],
  left: [danLeft],
  closed: [eveClosed],
};

test('isEachAnswerState and buildEachAnswerView ignore any-mode and absent states', () => {
  assert.equal(isEachAnswerState(null), false);
  assert.equal(isEachAnswerState(undefined), false);
  assert.equal(isEachAnswerState({ mode: 'any', settled: false, answered_count: 0, expected_count: 1, answers: [], missing: [] }), false);
  assert.equal(buildEachAnswerView(null, ['A']), null);
  assert.equal(buildEachAnswerView(undefined, ['A']), null);
  assert.equal(buildEachAnswerView({ mode: 'any', settled: true, answered_count: 1, expected_count: 1, answers: [aliceAnswer], missing: [] }, ['A']), null);
  assert.equal(eachChosenOptionIndices(null), null);
  assert.equal(eachChosenOptionIndices({ mode: 'any', settled: true, answered_count: 1, expected_count: 1, answers: [aliceAnswer], missing: [] }), null);
});

test('buildEachAnswerView projects server answer_state facts verbatim without recomputing settled or counts', () => {
  const options = ['Yes — deploy', { label: 'Wait — tomorrow' }];
  assert.deepEqual(extractOptionLabels(options), ['Yes — deploy', 'Wait — tomorrow']);

  const view = buildEachAnswerView({
    mode: 'each',
    settled: false,
    answered_count: 3,
    expected_count: 5,
    answers: [
      aliceAnswer,
      { agent_id: 15, handle: 'frank@box', name: '', answered_at: '2026-12-28T10:30:00Z', result: 'Fallback text' },
      bobAutoAnswer,
      { agent_id: 16, handle: 'gina@box', name: 'Gina', answered_at: '2026-12-28T10:35:00Z', options: [4], result: 'Ignored when options exist' },
    ],
    missing: [claireMissing],
    left: [danLeft],
    closed: [eveClosed],
  }, options);

  assert.ok(view);
  assert.equal(view.settled, false);
  assert.equal(view.answeredCount, 3);
  assert.equal(view.expectedCount, 5);
  assert.equal(view.answers.length, 4);
  assert.deepEqual(view.answers[0], {
    agentId: 10,
    userId: 1,
    name: 'Alice',
    handle: 'alice@box',
    answeredAt: '2026-12-28T10:15:00Z',
    options: [{ index: 0, letter: 'A', label: 'Yes — deploy' }],
    text: 'Ship after lunch',
    automatic: false,
  });
  assert.equal(view.answers[1].name, 'frank@box');
  assert.equal(view.answers[1].text, 'Fallback text');
  assert.equal(view.answers[2].automatic, true);
  assert.deepEqual(view.answers[2].options, [{ index: 1, letter: 'B', label: 'Wait — tomorrow' }]);
  assert.deepEqual(view.answers[3].options, [{ index: 4, letter: 'E', label: '' }]);
  assert.equal(view.answers[3].text, '');
  assert.deepEqual(view.missing.map((p) => p.name), ['Claire']);
  assert.deepEqual(view.left.map((p) => [p.name, p.leftAt]), [['Dan', '2026-12-28T10:05:00Z']]);
  assert.deepEqual(view.closed.map((p) => p.name), ['Eve']);
  assert.equal(personLabel({ name: '  ', handle: 'sam@host' }), 'sam@host');
  assert.equal(personLabel(null), '');
});

test('buildEachAnswerView handles null arrays and eachChosenOptionIndices collects server option indices', () => {
  const view = buildEachAnswerView({
    mode: 'each',
    settled: true,
    answered_count: 0,
    expected_count: 0,
    answers: null,
    missing: null,
  });
  assert.ok(view);
  assert.equal(view.settled, true);
  assert.deepEqual(view.answers, []);
  assert.deepEqual(view.missing, []);
  assert.deepEqual(view.left, []);
  assert.deepEqual(view.closed, []);

  const chosen = eachChosenOptionIndices(settledEachState);
  assert.deepEqual([...chosen], [0, 1]);
});

test('questionIdsToReread identifies affected each-mode questions from replies and system events only', () => {
  const msgsById = new Map([
    [100, { id: 100, kind: 'request', request: { answer_mode: 'each', answer_state: partialEachState } }],
    [101, { id: 101, kind: 'request', request: { answer_mode: 'any' } }],
    [102, { id: 102, kind: 'request', request: { answer_state: { mode: 'each', settled: false, answered_count: 0, expected_count: 2, answers: [], missing: [] } } }],
  ]);
  const added = [
    { id: 201, kind: 'message', reply_to: 100 },
    { id: 202, kind: 'message', reply_to: 101 },
    { id: 203, kind: 'system', event_data: { request_id: 102 } },
    { id: 204, kind: 'system', event_data: { unblocked_questions: [100, 101, 102, 999] } },
  ];
  assert.deepEqual(questionIdsToReread(added, msgsById), [100, 102]);
});

test('refresh and card memoization signatures detect answer_state updates', () => {
  const baseQ = {
    request_id: 77,
    thread_id: 5,
    thread_subject: 'Release',
    author_handle: 'agent@host',
    content: 'Ready?',
    created_at: '2026-12-28T10:00:00Z',
    answer_mode: 'each',
    answer_state: partialEachState,
  };
  const updatedQ = { ...baseQ, answer_state: settledEachState };
  assert.notEqual(questionSignature(baseQ, 'Ship'), questionSignature(updatedQ, 'Ship'));
  assert.notEqual(
    forYouTopSignature({ questions: [baseQ] }),
    forYouTopSignature({ questions: [updatedQ] }),
  );

  const msgA = { id: 77, kind: 'request', content: 'Ready?', request: { answer_mode: 'each', answer_state: partialEachState } };
  const msgB = { id: 77, kind: 'request', content: 'Ready?', request: { answer_mode: 'each', answer_state: settledEachState } };
  assert.notEqual(messageRenderSig(msgA), messageRenderSig(msgB));
  assert.equal(shouldRebuildMessage(msgA, msgB, true), true);
});

test('detailVerdict and sendChecked respect each-mode server answer_state without altering any-mode', async () => {
  assert.equal(detailVerdict({ answer: null, removal: null, answer_state: partialEachState }, 1), 'settled');
  assert.equal(detailVerdict({ answer: null, removal: null, answer_state: partialEachState }, 3), 'waiting');
  assert.equal(detailVerdict({ answer: null, removal: null, answer_state: partialEachState }, 5), 'settled');
  assert.equal(detailVerdict({ answer: null, removal: null, answer_state: partialEachState }, 4), 'settled');
  assert.equal(detailVerdict({ answer: null, removal: null, answer_state: settledEachState }, 99), 'settled');
  assert.equal(detailVerdict({ answer: null, removal: { reason: 'done' }, answer_state: partialEachState }, 3), 'settled');
  assert.equal(detailVerdict({ answer: null, removal: null, answer_state: { mode: 'any', settled: false } }, 1), 'waiting');
  assert.equal(detailVerdict({ answer: { body: 'ok' }, removal: null }, 1), 'settled');

  const payload = { request_id: 77, settled: false, answer_state: partialEachState };
  const withReply = await sendChecked({ failed: false, post: async () => payload, read: async () => ({}) });
  assert.deepEqual(withReply, { state: 'sent', response: payload });
  const withoutReply = await sendChecked({ failed: false, post: async () => undefined, read: async () => ({}) });
  assert.deepEqual(withoutReply, { state: 'sent' });
});

test('recordSettledQuestion stores server answer_state on the recorded history item', () => {
  const q = {
    request_id: 77,
    thread_id: 5,
    thread_subject: 'Release',
    author_handle: 'agent@host',
    content: 'Ready?',
    created_at: '2026-12-28T10:00:00Z',
    answer_mode: 'each',
    answer_state: partialEachState,
  };
  const next = recordSettledQuestion(NO_HISTORY, q, {
    answered_at: '2026-12-28T10:20:00Z',
    answer_mode: 'each',
    answer_state: settledEachState,
  });
  assert.equal(next.items.length, 1);
  assert.deepEqual(next.items[0].answer_state, settledEachState);
  assert.equal(next.items[0].waiting, false);
});

test('all each-answer i18n keys exist in FR and EN with proper singular/plural forms', () => {
  const msgKeys = [
    'qa.each_aria', 'qa.each_title', 'qa.status_waiting', 'qa.status_settled',
    'qa.progress', 'qa.automatic', 'qa.no_answers',
    'qa.missing_label_one', 'qa.missing_label_many',
    'qa.closed_label_one', 'qa.closed_label_many',
    'qa.left_label_one', 'qa.left_label_many',
  ];
  for (const k of msgKeys) {
    assert.ok(MSG_TEXTS.fr[k], `FR missing ${k}`);
    assert.ok(MSG_TEXTS.en[k], `EN missing ${k}`);
  }
  assert.ok(FY_TEXTS.fr['pt.closed_share']);
  assert.ok(FY_TEXTS.en['pt.closed_share']);

  try {
    setAppLanguage('fr');
    assert.equal(tn('qa.missing_label', 1), 'Manque :');
    assert.equal(tn('qa.missing_label', 2), 'Manquent :');
    assert.equal(tn('qa.left_label', 1), 'Sorti du fil :');
    assert.equal(tn('qa.left_label', 2), 'Sortis du fil :');
    assert.equal(tp('qa.status_settled'), 'Réglée');
    setAppLanguage('en');
    assert.equal(tn('qa.missing_label', 1), 'Waiting for:');
    assert.equal(tn('qa.closed_label', 2), 'Closed their share:');
    assert.equal(tp('qa.status_settled'), 'Settled');
  } finally {
    setAppLanguage('fr');
  }
});

test('DOM: active card, thread card, and history card render each-mode state and leave any-mode unchanged', async () => {
  const { dom, restore } = installDom();
  const saved = {
    location: globalThis.location,
    history: globalThis.history,
    dispatchEvent: globalThis.dispatchEvent,
  };
  globalThis.location = { pathname: '/', search: '', hash: '' };
  globalThis.history = { pushState: () => {}, replaceState: () => {} };
  globalThis.dispatchEvent = () => true;
  try {
    setAppLanguage('en');
    const { ptState } = await import('../../../web/js/for-you/for-you-shared.ts');
    const { ptQuestion } = await import('../../../web/js/for-you/for-you-questions.ts');
    const { drawCard } = await import('../../../web/js/for-you/for-you-card.ts');
    const { pastCard } = await import('../../../web/js/for-you/for-you-past-card.ts');
    const { requestEachAnswersEl, requestOptionsEl } = await import('../../../web/js/messages/messages-card-parts.ts');

    ptState.done.clear();
    ptState.failed.clear();
    ptState.inFlight.clear();
    ptState.sends.clear();
    Object.assign(ptState.callbacks, { ptQuestion, ptWithdrawnHere: () => {}, followingRow: () => null, leaveFor: () => {} });

    const baseQuestion = {
      request_id: 91,
      thread_id: 8,
      thread_subject: 'Deploy',
      author_handle: 'agent@box',
      content: 'Ready to ship?',
      options: ['Yes — deploy', 'Wait — tomorrow'],
      created_at: '2026-12-28T10:00:00Z',
    };

    const zone = dom.makeEl('div');
    Object.defineProperty(zone, 'firstChild', { get: () => zone.children[0] || null });
    drawCard(zone, baseQuestion);
    assert.equal(zone.querySelector('.qa-each'), null);

    drawCard(zone, { ...baseQuestion, answer_mode: 'each', answer_state: partialEachState });
    const activeEach = zone.querySelector('.qa-each--active');
    assert.ok(activeEach, 'active card shows each-answer panel');
    assert.match(activeEach.textContent, /1\/2/);
    assert.match(activeEach.textContent, /Alice/);
    assert.match(activeEach.textContent, /Ship after lunch/);
    assert.match(activeEach.textContent, /Claire/);
    assert.match(activeEach.textContent, /Eve/);
    assert.match(activeEach.textContent, /Dan/);

    const updatedPartial = {
      ...partialEachState,
      answered_count: 2,
      answers: [aliceAnswer, bobAutoAnswer],
      missing: [claireMissing],
    };
    drawCard(zone, { ...baseQuestion, answer_mode: 'each', answer_state: updatedPartial });
    const refreshedEach = zone.querySelector('.qa-each--active');
    assert.ok(refreshedEach);
    assert.match(refreshedEach.textContent, /Bob/);
    assert.match(refreshedEach.textContent, /automatic/);

    const refText = (s) => s;
    const anyMsg = { id: 91, kind: 'request', options: ['Yes — deploy', 'Wait — tomorrow'], request: { answer_mode: 'any' } };
    assert.equal(requestEachAnswersEl(anyMsg, refText), null);

    const openThreadMsg = {
      id: 91,
      kind: 'request',
      options: ['Yes — deploy', 'Wait — tomorrow'],
      request: { answer_mode: 'each', answer_state: partialEachState },
    };
    const openEl = requestEachAnswersEl(openThreadMsg, refText);
    assert.ok(openEl && openEl.classList.contains('qa-each--thread'));
    assert.equal(openEl.classList.contains('is-settled'), false);
    assert.ok(openEl.querySelector('.qa-each-missing'));
    assert.ok(openEl.querySelector('.qa-each-closed'));
    assert.ok(openEl.querySelector('.qa-each-left'));
    assert.ok(openEl.querySelector('time.qa-each-time'));
    const optsEl = requestOptionsEl(openThreadMsg, new Map(), refText);
    assert.equal(optsEl.querySelectorAll('.msg-opt-ro.chosen').length, 1);

    const settledThreadMsg = {
      ...openThreadMsg,
      request: { answer_mode: 'each', answer_state: settledEachState },
    };
    const settledEl = requestEachAnswersEl(settledThreadMsg, refText);
    assert.ok(settledEl && settledEl.classList.contains('is-settled'));
    assert.equal(settledEl.querySelector('.qa-each-missing'), null, 'missing list hidden once settled');
    assert.equal(settledEl.querySelectorAll('.qa-each-item').length, 2);
    assert.ok(settledEl.querySelector('.qa-each-auto'), 'automatic badge shown');
    assert.match(settledEl.querySelector('.qa-each-badge').textContent, /Settled/);

    const emptySettledEl = requestEachAnswersEl({
      id: 92,
      kind: 'request',
      request: {
        answer_mode: 'each',
        answer_state: { mode: 'each', settled: true, answered_count: 0, expected_count: 0, answers: [], missing: [], closed: [eveClosed], left: [danLeft] },
      },
    }, refText);
    assert.ok(emptySettledEl.querySelector('.qa-each-empty'));
    assert.ok(emptySettledEl.querySelector('.qa-each-closed'));
    assert.ok(emptySettledEl.querySelector('.qa-each-left'));

    const anyPast = pastCard({
      ...baseQuestion,
      answered_at: '2026-12-28T10:15:00Z',
      answered_by_name: 'Alice',
      answer_options: [0],
      waiting: false,
      all_spaces: false,
      spaces: null,
    });
    assert.equal(anyPast.querySelector('.qa-each'), null);

    const eachPast = pastCard({
      ...baseQuestion,
      answered_at: '2026-12-28T10:15:00Z',
      answered_by_name: 'Alice',
      answer_options: [0],
      answer_mode: 'each',
      answer_state: settledEachState,
      waiting: false,
      all_spaces: false,
      spaces: null,
    });
    const pastEach = eachPast.querySelector('.qa-each--past');
    assert.ok(pastEach, 'past card shows each-answer panel');
    assert.equal(pastEach.querySelectorAll('.qa-each-item').length, 2);
    assert.match(pastEach.textContent, /Alice/);
    assert.match(pastEach.textContent, /Bob/);
    assert.match(pastEach.textContent, /Settled/);
  } finally {
    setAppLanguage('fr');
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k]; else globalThis[k] = v;
    }
    restore();
  }
});

test('UI answer and close handlers forward server answer_state without computing settled locally', async () => {
  const { dom, restore } = installDom();
  const savedFetch = globalThis.fetch;
  globalThis.window.dispatchEvent = () => true;
  const tick = () => new Promise((resolve) => setImmediate(resolve));
  const settle = async () => { for (let i = 0; i < 10; i++) await tick(); await new Promise((r) => setTimeout(r, 20)); };
  const press = (el) => el.dispatchEvent({ type: 'click', currentTarget: el, preventDefault() {}, stopPropagation() {} });

  try {
    setAppLanguage('en');
    const { ptState } = await import('../../../web/js/for-you/for-you-shared.ts');
    const { ptQuestion } = await import('../../../web/js/for-you/for-you-questions.ts');

    const recorded = [];
    ptState.done.clear();
    ptState.failed.clear();
    ptState.inFlight.clear();
    ptState.sends.clear();
    ptState.closeNotes.clear();
    Object.assign(ptState.callbacks, {
      ptQuestion,
      ptWithdrawnHere: (rid, doneKey, settlement) => {
        ptState.done.add(doneKey);
        recorded.push({ rid, settlement });
      },
      followingRow: () => null,
      leaveFor: () => {},
    });

    const eachQ = {
      request_id: 95,
      thread_id: 8,
      thread_subject: 'Deploy',
      author_handle: 'agent@box',
      content: 'Ready?',
      options: ['Yes', 'No'],
      created_at: '2026-12-28T10:00:00Z',
      answer_mode: 'each',
      answer_state: { mode: 'each', settled: false, answered_count: 0, expected_count: 2, answers: [], missing: [claireMissing] },
    };

    globalThis.fetch = async () => new Response(JSON.stringify({
      request_id: 95,
      thread_id: 8,
      settled: false,
      answer_state: partialEachState,
      message: { id: 300, thread_id: 8, kind: 'message', author: 'alice@box', content: 'Yes', reply_to: 95, created_at: '2026-12-28T10:15:00Z' },
      request: { id: 95, answered_at: '2026-12-28T10:15:00Z', options: [0], text: 'Ship after lunch' },
    }), { status: 200, headers: { 'Content-Type': 'application/json' } });

    const holderA = dom.makeEl('div');
    const formA = ptQuestion(eachQ);
    holderA.appendChild(formA);
    formA.querySelector('.pt-text').value = 'Ship after lunch';
    press(formA.querySelector('.pt-reply .btn.primary'));
    await settle();
    assert.equal(recorded.length, 1);
    assert.deepEqual(recorded[0].settlement.answer_state, partialEachState);
    assert.equal(recorded[0].settlement.answer_mode, 'each');

    ptState.done.clear();
    recorded.length = 0;
    const partialAfterClose = { ...partialEachState, settled: false, closed: [eveClosed] };
    globalThis.fetch = async () => new Response(JSON.stringify({
      request_id: 96,
      thread_id: 8,
      settled: false,
      answer_state: partialAfterClose,
      withdrawal: { reason: '', withdrawn_at: '2026-12-28T10:18:00Z', withdrawn_by: 'reader' },
      system_message_id: 301,
    }), { status: 200, headers: { 'Content-Type': 'application/json' } });

    const holderB = dom.makeEl('div');
    const formB = ptQuestion({ ...eachQ, request_id: 96 });
    holderB.appendChild(formB);
    press(formB.querySelector('.pt-close-go'));
    await settle();
    assert.equal(holderB.querySelector('.pt-gone').textContent, 'Your share is closed.');
    assert.equal(recorded.length, 1);
    assert.deepEqual(recorded[0].settlement.answer_state, partialAfterClose);
    assert.equal(recorded[0].settlement.withdrawn_at, '2026-12-28T10:18:00Z');
  } finally {
    setAppLanguage('fr');
    globalThis.fetch = savedFetch;
    await new Promise((r) => setTimeout(r, 120));
    restore();
  }
});
