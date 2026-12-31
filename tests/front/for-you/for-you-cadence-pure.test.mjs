import test from 'node:test';
import assert from 'node:assert/strict';
import {
  countdownText, decay, filterLevel, isCounted, levelCounts, notificationPlan, outranks, priorityOrder,
  ribbonShown, settledAlerts,
} from '../../../web/js/for-you/for-you-cadence-pure.ts';
import { newQuestionsToNotify, waitingQuestionCount, withoutGone } from '../../../web/js/for-you/for-you-sections-pure.ts';
import { carouselPendingRows } from '../../../web/js/for-you/for-you-shape-pure.ts';
import { openingKey, settledBy } from '../../../web/js/for-you/for-you-frieze-pure.ts';

const question = (id, tier = 'normal', over = {}) => ({ request_id: id, tier, created_at: `2026-01-0${id}T00:00:00Z`, ...over });
const deck = (id, day) => ({ request_id: -id, created_at: `2026-01-0${day}T00:00:00Z` });
const waiting = (id, level) => ({ key: `q${id}`, kind: 'waiting', rid: id, level });

test('the server order is kept and a deck is filed among the ordinary questions by age', () => {
  const questions = [question(5, 'timed'), question(6, 'blocking'), question(7, 'normal', { remind_back: true }),
    question(2), question(4), question(1, 'background')];
  assert.deepEqual(priorityOrder(questions, [deck(9, 3)]).map((q) => q.request_id), [5, 6, 7, 2, -9, 4, 1]);
  assert.deepEqual(priorityOrder([question(2), question(1, 'background')], [deck(9, 8)]).map((q) => q.request_id), [2, -9, 1]);
  assert.deepEqual(priorityOrder([], [deck(2, 2), deck(1, 1)]).map((q) => q.request_id), [-1, -2]);
});

test('the screen opens on the first of the server order, a reminder never jumping a level', () => {
  const rows = [{ ...waiting(2, 'normal'), back: true }, waiting(1, 'timed')];
  assert.equal(openingKey(rows), 'q1');
  assert.deepEqual(carouselPendingRows(rows).map((r) => r.key), ['q1', 'q2']);
});

test('the ribbon counts levels and shows only when something else than ordinary waits', () => {
  const rows = [waiting(1, 'timed'), waiting(2, 'normal'), waiting(3, 'normal'), { kind: 'past', level: 'timed' }];
  assert.deepEqual(levelCounts(rows), [{ level: 'timed', count: 1 }, { level: 'normal', count: 2 }]);
  assert.equal(ribbonShown([{ level: 'normal' }], null), false);
  assert.equal(ribbonShown([{ level: 'normal' }], 'timed'), true);
  assert.equal(ribbonShown([{ level: 'background' }], null), true);
});

test('a level filter keeps its questions, the permissions and the history', () => {
  const head = (key) => ({ key, kind: 'head' });
  const rows = [head('h-waiting'), { kind: 'permission', key: 'p' }, waiting(1, 'timed'), waiting(2, 'normal'),
    head('h-requests'), { kind: 'system', key: 's' }, head('h-past'), { kind: 'past', key: 'old' }];
  assert.deepEqual(filterLevel(rows, 'timed').map((r) => r.key), ['h-waiting', 'p', 'q1', 'h-past', 'old']);
  assert.equal(filterLevel(rows, null), rows);
});

test('only a timed or blocking question takes the place of a lower one', () => {
  assert.equal(outranks('timed', 'blocking'), true);
  assert.equal(outranks('blocking', undefined), true);
  assert.equal(outranks('blocking', 'timed'), false);
  assert.equal(outranks('normal', 'background'), false);
});

test('the countdown reads in minutes and seconds and turns urgent under two minutes or a fifth', () => {
  assert.equal(countdownText(3600000), '60:00');
  assert.equal(countdownText(61001), '01:02');
  assert.equal(countdownText(-5), '00:00');
  const from = '2026-01-01T00:00:00Z';
  const to = '2026-01-01T00:30:00Z';
  const minute = (n) => Date.parse(from) + n * 60000;
  assert.deepEqual(decay(from, to, minute(15)), { left: 900000, fraction: 0.5, urgent: false });
  assert.equal(decay(from, to, minute(24)).urgent, true);
  assert.equal(decay(from, '2026-01-01T00:05:00Z', minute(3.5)).urgent, true);
  assert.equal(decay(from, to, minute(31)).left, 0);
});

test('background questions weigh on neither the badge nor the browser', () => {
  const questions = [question(1, 'background'), question(2, 'blocking'), question(3, 'normal', { auto_departs_at: 'x' })];
  assert.deepEqual(questions.map(isCounted), [false, true, false]);
  assert.equal(waitingQuestionCount(questions), 1);
  assert.equal(withoutGone({ questions, badge: 4 }, (id) => id !== 2).badge, 4);
  assert.deepEqual(newQuestionsToNotify(questions, new Set(), false).map((q) => q.request_id), [2]);
});

test('each level gets its own alert, closed once its question is gone', () => {
  const plan = notificationPlan([question(1, 'timed'), question(2, 'blocking'), question(3), { request_id: 4 }]);
  assert.deepEqual(Object.values(plan).map((list) => list.map((q) => q.request_id)), [[1], [2], [3, 4]]);
  assert.deepEqual(settledAlerts([1, 2], [{ request_id: 2 }]), [1]);
});

test('an expired question says so in the history', () => {
  assert.equal(settledBy({ expired_at: '2026-01-01T00:00:00Z' }), 'expired');
  assert.equal(settledBy({ withdrawn_by: 'expired' }), 'expired');
});
