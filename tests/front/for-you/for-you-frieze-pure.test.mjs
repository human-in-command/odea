// The frieze of "For You": grouping, paging, windowing and hover rules.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  NO_HISTORY, mergePage, settledBy, answerWords, friezeRows, emphasis, visibleWindow, anchorAt,
  scrollFor, hoverDelay, arrowTarget, dayMark, pointerTravel, headlineCount, REST_MS, CROSSING_MS,
} from '../../../web/js/for-you/for-you-frieze-pure.js';

const item = (id, more = {}) => ({ request_id: id, thread_id: 1, thread_subject: 'S', content: `**Question ${id}?**`,
  created_at: '2026-01-01T00:00:00Z', options: ['Yes', 'No'], waiting: false, ...more });
const page = (items, next = null, previous = null) => ({ items, next_cursor: next, previous_cursor: previous });
const head = (g) => g;

test('pages merge newest first and keep the cursors of the side not read', () => {
  let h = mergePage(NO_HISTORY, page([item(9), item(8)], '8'), 'first');
  h = mergePage(h, page([item(7)], '7', '7'), 'older');
  assert.deepEqual([h.items.map((i) => i.request_id), h.next, h.previous], [[9, 8, 7], '7', null]);
  h = mergePage(h, page([item(10), item(9, { answer_text: 'x' })], '9'), 'first');
  assert.equal(h.next, '7', 'a refresh keeps how far the reading went');
  assert.equal(h.items.length, 4);
  assert.equal(h.items[1].answer_text, 'x');
});

test('who settled a question', () => {
  assert.equal(settledBy(item(1, { answered_at: 't', answered_by_name: 'Alex' })), 'you');
  assert.equal(settledBy(item(1, { answered_at: 't', auto: { status: 'sent' } })), 'auto');
  assert.equal(settledBy(item(1, { answered_at: 't', answered_by_name: 'Alex', auto: { status: 'held' } })), 'you');
  assert.equal(settledBy(item(1, { withdrawn_at: 't' })), 'withdrawn');
  assert.equal(settledBy(item(1)), 'closed');
  assert.equal(answerWords(item(1, { answer_options: [1], answer_text: 'later' })), 'No · later');
});

test('settled above, waiting, then later; an answered question waits for the read to move', () => {
  const history = { items: [item(5, { waiting: true }), item(4, { waiting: true }), item(3, { waiting: true }), item(2), item(1)], next: null, previous: null };
  const rows = friezeRows(history, { waiting: [item(5), item(3)], later: [3], done: new Set(), system: [] }, head);
  assert.deepEqual(rows.map((r) => r.key), ['h-past', 'q1', 'q2', 'h-waiting', 'q5', 'h-later', 'q3', 'q4']);
  const sent = friezeRows(history, { waiting: [item(5)], later: [], done: new Set([5]), system: [] }, head);
  assert.ok(!sent.some((r) => r.key === 'q5'), 'no optimistic move to the settled group');
});

test('emphasis falls with the distance', () => {
  assert.deepEqual([0, 1, 3, 9].map((i) => emphasis(i, 0)), [0, 1, 2, 3]);
});

test('only the rows in view are drawn, the others keep their height', () => {
  const heights = Array.from({ length: 6000 }, () => 60);
  const w = visibleWindow(heights, 6000, 600, 0);
  assert.deepEqual([w.start, w.end, w.above, w.below], [100, 110, 6000, 5890 * 60]);
});

test('rows arriving above leave the anchored row in place', () => {
  const anchor = anchorAt(['a', 'b', 'c'], [50, 50, 50], 60);
  assert.deepEqual(anchor, { key: 'b', delta: -10 });
  assert.equal(scrollFor(anchor, ['new', 'a', 'b', 'c'], [50, 50, 50, 50]), 110);
  assert.equal(scrollFor(anchor, ['a'], [50]), null);
});

test('hovering waits, longer on the way to the card, never over a begun answer', () => {
  assert.equal(hoverDelay({ pinned: false, drafting: false, dx: 0, dy: 5 }), REST_MS);
  assert.equal(hoverDelay({ pinned: false, drafting: false, dx: 9, dy: 1 }), CROSSING_MS);
  assert.equal(hoverDelay({ pinned: true, drafting: false, dx: 0, dy: 1 }), null);
  assert.equal(hoverDelay({ pinned: false, drafting: true, dx: 0, dy: 1 }), null);
});

test('a day is named only where it changes, and never today', () => {
  const now = new Date(2026, 0, 3, 15);
  const at = (/** @type {number} */ d) => new Date(2026, 0, d, 10).toISOString();
  assert.equal(dayMark(at(3), '', now), null);
  assert.equal(dayMark(at(2), '', now), 'yesterday');
  assert.equal(dayMark(at(2), at(2), now), null);
  assert.equal(dayMark(at(1), at(2), now), 'date');
});

test('the pointer moves in the frame of the list', () => {
  const { at, dx, dy } = pointerTravel({ x: 10, y: 40 }, { clientX: 30, clientY: 145 }, 100);
  assert.deepEqual([at, dx, dy], [{ x: 30, y: 45 }, 20, 5]);
});

test('the headline counts what the tab counts', () => {
  assert.equal(headlineCount(9, 10, 9), 10);
  assert.equal(headlineCount(8, 10, 9), 9);
  assert.equal(headlineCount(9, undefined, 9), 9);
});

test('what stops an agent comes before the questions', () => {
  const system = (/** @type {string} */ key, /** @type {boolean} */ urgent) => ({ key, kind: 'system', rid: null, title: key, author: '1', subject: '', at: '', urgent });
  const rows = friezeRows({ items: [] }, {
    waiting: [{ request_id: 1, subject: 'q', created_at: '2026-01-01T10:00:00Z' }],
    later: [], done: new Set(), system: [system('sys-compactions', false), system('sys-permissions', true)],
  }, (g) => g);
  assert.deepEqual(rows.map((r) => r.kind === 'head' ? r.key : r.rid ?? r.key), ['h-waiting', 'sys-permissions', 1, 'sys-compactions']);
});

test('the arrows step over headings', () => {
  const rows = /** @type {any[]} */ ([{ kind: 'head' }, { kind: 'past' }, { kind: 'head' }, { kind: 'waiting' }]);
  assert.equal(arrowTarget(rows, 1, 1), 3);
  assert.equal(arrowTarget(rows, 1, -1), 1);
});
