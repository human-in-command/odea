import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  activeThreads, archPoints, curvesOf, discussionModel, dosageGoal, dosageRaw, dosageStep, islandsOf, liveLink, liveLinksAt, nodesOf,
  participantsAt, piecesOf, stillOn, talkingAt, websOf, legPoints, messagesStamp,
} from '../../../web/js/network/network-forest-messages-pure.js';

const MIN = 60000;
const near = (a, b, eps = 1e-9) => assert.ok(Math.abs(a - b) <= eps, `${a} != ${b}`);
const T0 = Date.UTC(2026, 11, 24, 10, 0);

const spans = new Map([
  ['a1', { startMs: T0 - 600 * MIN, endMs: T0 + 600 * MIN }],
  ['b1', { startMs: T0 - 600 * MIN, endMs: T0 + 600 * MIN }],
  ['c1', { startMs: T0 + 5 * MIN, endMs: T0 + 600 * MIN }],
  ['d1', { startMs: T0 - 600 * MIN, endMs: T0 + 10 * MIN }],
]);
const spanOf = (/** @type {string} */ code) => spans.get(code);
const rootOf = (/** @type {string} */ code) => (code === 'a1' || code === 'b1' || code === 'c1' || code === 'd1' ? code : null);

test('a session is alive only inside its own span, once each', () => {
  assert.deepEqual(participantsAt(['a1', 'c1', 'a1', 'zz'], spanOf, T0), ['a1']);
  assert.deepEqual(participantsAt(['c1'], spanOf, T0 + 5 * MIN), ['c1']);
  assert.deepEqual(participantsAt(['c1'], spanOf, T0 + 5 * MIN - 1), []);
});

test('a message links those who took part at its minute, not those who joined later', () => {
  const curves = curvesOf([
    { thread: 1, at: T0 + 30000, code: 'a1', human: false, readers: ['b1', 'c1'] },
    { thread: 1, at: T0 + 45000, code: 'b1', human: true, readers: ['a1'] },
    { thread: 1, at: T0 + 2 * MIN, code: 'a1', human: false, readers: ['d1'] },
  ], spanOf, rootOf);
  assert.equal(curves.length, 2);
  assert.equal(curves[0].atMs, T0);
  assert.deepEqual(curves[0].people, ['a1', 'b1']);
  assert.equal(curves[0].author, 'a1');
  assert.equal(curves[0].n, 2);
  assert.equal(curves[0].human, true);
  assert.deepEqual(curves[1].people, ['a1', 'd1']);
});

test('a message of an unknown session is not drawn, and a discussion without people is dropped', () => {
  const curves = curvesOf([{ thread: 2, at: T0, code: 'ghost', human: false, readers: [] }], spanOf, rootOf);
  assert.deepEqual(curves, []);
});

test('the node of a discussion is their centre set off by its angle, pulled toward the last one', () => {
  const curves = curvesOf([
    { thread: 3, at: T0, code: 'a1', human: false, readers: ['b1'] },
    { thread: 3, at: T0 + 3 * MIN, code: 'a1', human: false, readers: ['b1'] },
  ], spanOf, rootOf);
  const places = new Map([['a1', { x: 0, z: 0 }], ['b1', { x: 100, z: 0 }]]);
  const withNodes = nodesOf(curves, (r) => places.get(r));
  const an = 3 * 2.4;
  near(withNodes[0].node.x, 50 + Math.cos(an) * 34);
  near(withNodes[0].node.z, Math.sin(an) * 34);
  assert.deepEqual(withNodes[1].node, withNodes[0].node);
  const none = nodesOf(curves, () => undefined);
  assert.equal(none[0].node, null);
});

test('the past is strong up to 20 discussions, pale from 140, logarithmic between', () => {
  near(dosageRaw(1), 1);
  near(dosageRaw(20), 1);
  near(dosageRaw(140), 0);
  near(dosageRaw(500), 0);
  near(dosageRaw(60), 1 - Math.log(3) / Math.log(7));
});

test('the strength is aimed at only by steps of more than 0.15, or to its ends', () => {
  assert.equal(dosageGoal(null, 0.5), 0.5);
  assert.equal(dosageGoal(0.5, 0.6), 0.5);
  assert.equal(dosageGoal(0.5, 0.7), 0.7);
  assert.equal(dosageGoal(0.5, 1), 1);
  assert.equal(dosageGoal(0.5, 0), 0);
});

test('the strength joins its goal over about 1.5 seconds and reaches it exactly at the end', () => {
  let value = 1;
  for (let i = 0; i < 94; i++) value = dosageStep(value, 0, 16);
  assert.ok(Math.abs(value - Math.exp(-1)) < 0.05, `${value}`);
  for (let i = 0; i < 2000; i++) value = dosageStep(value, 0, 16);
  assert.equal(value, 0);
  assert.equal(dosageStep(0.5, 0.5, 16), 0.5);
});

test('the discussions active in the eight hours before the instant are counted, the older not', () => {
  const curves = curvesOf([
    { thread: 1, at: T0, code: 'a1', human: false, readers: [] },
    { thread: 2, at: T0 - 470 * MIN, code: 'a1', human: false, readers: [] },
    { thread: 3, at: T0 - 490 * MIN, code: 'a1', human: false, readers: [] },
    { thread: 4, at: T0 + MIN, code: 'a1', human: false, readers: [] },
  ], spanOf, rootOf);
  assert.equal(activeThreads(curves, T0), 2);
});

test('a discussion talks for 35 minutes, leaves three hours after its last message, a link is live for two hours', () => {
  assert.equal(talkingAt(T0, T0 + 34 * MIN), true);
  assert.equal(talkingAt(T0, T0 + 35 * MIN), false);
  assert.equal(stillOn(T0, T0 + 179 * MIN), true);
  assert.equal(stillOn(T0, T0 + 180 * MIN), false);
  assert.equal(liveLink(T0, T0 + 120 * MIN), true);
  assert.equal(liveLink(T0, T0 + 121 * MIN), false);
  assert.equal(liveLink(T0 + MIN, T0), false);
});

test('a stretch of two people alive under a discussion makes an arch, one person alone does not', () => {
  const curves = nodesOf(curvesOf([
    { thread: 5, at: T0, code: 'a1', human: false, readers: ['b1'] },
    { thread: 5, at: T0 + 10 * MIN, code: 'a1', human: false, readers: ['b1'] },
  ], spanOf, rootOf), () => ({ x: 0, z: 0 }));
  const webs = websOf(curves, spans);
  assert.ok(webs.length >= 1);
  assert.deepEqual(webs[0].people.sort(), ['a1', 'b1']);
  assert.equal(webs[0].h, 100 + ((5 * 37) % 80));
  const solo = nodesOf(curvesOf([{ thread: 6, at: T0, code: 'd1', human: false, readers: [] }], spanOf, rootOf), () => ({ x: 0, z: 0 }));
  assert.deepEqual(websOf(solo, new Map([['d1', spans.get('d1')]])), []);
});

test('an arch starts on the ground of the instant and ends at its height over the node', () => {
  const pts = archPoints({ x: 10, z: 0 }, { x: 30, z: 40 }, 150);
  assert.equal(pts.length, 8);
  near(pts[0][1], 4);
  near(pts[7][0], 30);
  near(pts[7][1], 150);
  near(pts[7][2], 40);
});

test('a leg goes from the person to the node at the height of the message', () => {
  const pts = legPoints({ x: 0, z: 0 }, 50, [100, 50, 0]);
  near(pts[0][1], 50);
  near(pts[7][0], 100);
  const pieces = piecesOf(pts);
  assert.equal(pieces.length, 7);
  assert.deepEqual(pieces[0].a, pts[0]);
  assert.deepEqual(pieces[0].p, pts[0]);
  assert.deepEqual(pieces[6].q, pts[7]);
});

test('the pieces of a line keep their neighbours, the ends fall back on themselves', () => {
  const pieces = piecesOf([[0, 0, 0], [1, 0, 0], [2, 0, 0]]);
  assert.deepEqual(pieces[0].p, [0, 0, 0]);
  assert.deepEqual(pieces[1].p, [0, 0, 0]);
  assert.deepEqual(pieces[1].q, [2, 0, 0]);
  assert.deepEqual(pieces[0].q, [2, 0, 0]);
  assert.deepEqual(piecesOf([[0, 0, 0]]), []);
});

test('a discussion model links the births and the human links of the lineages alive at their time', () => {
  const chains = [
    [{ code: 'a1', startMs: T0 - 600 * MIN, endMs: T0 + 600 * MIN, sess: { repo: 'r' }, chain: null }],
    [{ code: 'b1', startMs: T0 - 300 * MIN, endMs: T0 + 600 * MIN, sess: { repo: 'r', live_launcher_code: 'a1' }, chain: null }],
  ];
  for (const chain of chains) chain[0].chain = chain;
  const places = new Map([['a1', { x: 0, z: 0 }], ['b1', { x: 100, z: 0 }]]);
  const model = discussionModel({
    messages: [
      { thread: 7, at: T0, code: null, human: true, readers: ['b1'] },
      { thread: 7, at: T0 + 5 * MIN, code: 'b1', human: false, readers: ['a1'] },
    ],
    chains,
    placeOf: (root) => places.get(root),
    nowMs: T0 + 5 * MIN,
  });
  assert.equal(model.threads.length, 1);
  assert.equal(model.threads[0].curves.length, 2);
  assert.deepEqual(model.births, [{ launcher: 'a1', child: 'b1', startMs: T0 - 300 * MIN }]);
  assert.equal(model.humans.length, 1);
  assert.equal(model.humans[0].root, 'b1');
  assert.deepEqual(model.humans[0].place, { x: 100, z: 0 });
});

test('a project is a circle around the centre of its places, as wide as its farthest place', () => {
  const islands = islandsOf([{ repo: 'p', x: 0, z: 0 }, { repo: 'p', x: 100, z: 0 }, { repo: 'q', x: 5, z: 5 }]);
  const p = islands.find((i) => i.repo === 'p');
  near(p.x, 50);
  near(p.z, 0);
  near(p.R, 50);
  const q = islands.find((i) => i.repo === 'q');
  assert.equal(q.R, 40);
});

test('the human links only the sessions that heard the human, live, through the node of that minute', () => {
  const lives = ['a1', 'b1', 'c1'].map((code) => {
    const span = spans.get(code);
    return [{ code, startMs: span.startMs, endMs: span.endMs, sess: null, chain: [] }];
  });
  const places = new Map([['a1', { x: 0, z: 0 }], ['b1', { x: 100, z: 0 }], ['c1', { x: 0, z: 100 }]]);
  const placeOf = (/** @type {string} */ root) => places.get(root);
  const alone = discussionModel({ messages: [{ thread: 1, at: T0 + 10000, code: null, human: true, readers: [] }],
    chains: lives, placeOf, nowMs: T0 + MIN });
  assert.deepEqual(alone.humans, []);
  assert.deepEqual(alone.threads, []);
  const sameMinute = discussionModel({ messages: [
    { thread: 1, at: T0 + 5000, code: 'b1', human: false, readers: ['c1'] },
    { thread: 1, at: T0 + 10000, code: null, human: true, readers: ['a1'] },
  ], chains: lives, placeOf, nowMs: T0 + MIN });
  assert.equal(sameMinute.humans.length, 1);
  assert.equal(sameMinute.humans[0].root, 'a1');
  assert.deepEqual(sameMinute.humans[0].place, { x: 0, z: 0 });
  assert.deepEqual(sameMinute.humans[0].node, sameMinute.threads[0].curves[0].node);
  const reader = { messages: [{ thread: 2, at: T0 + MIN, code: null, human: true, readers: ['b1'] }], chains: lives, placeOf };
  assert.equal(discussionModel({ ...reader, nowMs: T0 + 2 * MIN }).humans[0].root, 'b1');
  const later = discussionModel({ ...reader, nowMs: T0 + 200 * MIN });
  assert.equal(later.humans.length, 1);
  assert.equal(later.humans[0].root, 'b1');
  assert.equal(liveLinksAt(later.humans, T0 + 30 * MIN).length, 1);
  assert.deepEqual(liveLinksAt(later.humans, T0 + 200 * MIN), []);
  assert.deepEqual(liveLinksAt(later.humans, T0 - MIN), []);
});

test('the stamp of the messages changes when a message is completed without changing their number', () => {
  const arrived = [{ thread: 1, at: T0, code: 'a1', human: false, readers: [] }];
  const completed = [{ thread: 1, at: T0, code: 'a1', human: false, readers: ['b1'] }];
  const human = [{ thread: 1, at: T0, code: 'a1', human: true, readers: ['b1'] }];
  assert.notEqual(messagesStamp(arrived), messagesStamp(completed));
  assert.notEqual(messagesStamp(completed), messagesStamp(human));
  assert.equal(messagesStamp(completed), messagesStamp([{ ...completed[0] }]));
});
