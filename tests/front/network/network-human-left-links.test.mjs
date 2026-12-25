
import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const R = await import(fileURLToPath(new URL('../../../web/js/network/network-pure.js', import.meta.url)));

const ME = 'emma@odea';

function human(extra = {}) {
  return {
    handle: ME, messages: 9, recent: 0,
    threads: [
      { thread_id: 1, messages: 5, member: true },
      { thread_id: 2, messages: 3, member: false },
      { thread_id: 3, messages: 1 },
    ],
    ...extra,
  };
}

function linksOf(who, threadIds, isReplay) {
  return R.drawnHumanThreads(who, isReplay)
    .filter((p) => threadIds.includes(p.thread_id))
    .map((p) => ({ __hum: who.handle, __tid: p.thread_id, msgs: p.messages }));
}

test('drawnHumanThreads: live drops member=false, keeps member=true and omitted; replay keeps all', () => {
  assert.deepEqual(R.drawnHumanThreads(human(), false).map((p) => p.thread_id), [1, 3]);
  assert.deepEqual(R.drawnHumanThreads(human(), true).map((p) => p.thread_id), [1, 2, 3]);
  assert.deepEqual(R.drawnHumanThreads(human()).map((p) => p.thread_id), [1, 3], 'without a mode: live');
  // Payload without member flag (older server, guest, teammate) stays linked.
  const guest = { invite: true, handle: 'jean@x', threads: [{ thread_id: 9, messages: 2 }] };
  assert.deepEqual(R.drawnHumanThreads(guest, false), [{ thread_id: 9, messages: 2 }]);
  assert.deepEqual(R.drawnHumanThreads({ handle: ME }, false), []);
  assert.deepEqual(R.drawnHumanThreads(null, false), []);
  assert.deepEqual(R.drawnHumanThreads({ threads: [null, { thread_id: 4 }] }, false), [{ thread_id: 4 }]);
});

test('live: no link to the thread the human left; replay: the history stays linked', () => {
  const before = JSON.stringify(human());
  assert.deepEqual(linksOf(human(), [1, 2, 3], false).map((l) => l.__tid), [1, 3]);
  assert.deepEqual(linksOf(human(), [1, 2, 3], true).map((l) => l.__tid), [1, 2, 3]);
  assert.deepEqual(linksOf(human(), [2], false), []);
  assert.deepEqual(linksOf(human(), [2], true).map((l) => l.__tid), [2]);
  assert.equal(JSON.stringify(human()), before, 'the human is not modified');
});

test('humanParticipations and humanDeliveries follow the drawn links', () => {
  const live = R.humanParticipations(linksOf(human(), [1, 2, 3], false));
  const replay = R.humanParticipations(linksOf(human(), [1, 2, 3], true));
  assert.deepEqual([...live.get(ME)], [1, 3]);
  assert.deepEqual([...replay.get(ME)], [1, 2, 3]);
  const messages = [1, 2, 3].map((thread_id) => ({ thread_id, author: 'other@x' }));
  assert.deepEqual(R.humanDeliveries(messages, live), [
    { hum: ME, thread_id: 1, n: 1 }, { hum: ME, thread_id: 3, n: 1 }]);
  assert.deepEqual(R.humanDeliveries(messages, replay).map((x) => x.thread_id), [1, 2, 3]);
});

test('human tooltip count: live excludes the left thread, replay counts it, mute member threads count', () => {
  const threads = [
    { id: 1, human_members: [] },
    { id: 2, human_members: [] },
    { id: 3, human_members: [] },
    { id: 4, human_members: [{ handle: ME }] },
    { id: 5, human_members: [{ handle: 'other@odea' }] },
  ];
  assert.equal(R.drawnHumanThreadCount(human(), threads, false), 3);
  assert.equal(R.drawnHumanThreadCount(human(), threads, true), 4);
  assert.equal(R.drawnHumanThreadCount(human(), [{ id: 1, human_members: [{ handle: ME }] }], false), 1);
  assert.equal(R.drawnHumanThreadCount(null, threads, false), 0);
});

test('human tooltip count: a thread outside the scene counts for nothing', () => {
  const scene = [{ id: 1, human_members: [] }, { id: 4, human_members: [{ handle: ME }] }];
  assert.equal(R.drawnHumanThreadCount(human(), scene, false), 2);
  assert.equal(R.drawnHumanThreadCount(human(), scene, true), 2);
  assert.deepEqual(linksOf(human(), scene.map((t) => t.id), true).map((l) => l.__tid), [1]);
  assert.equal(R.drawnHumanThreadCount(human(), [], false), 0);
  assert.equal(R.drawnHumanThreadCount(human(), [null, { id: 1 }], false), 1);
});

test('human tooltip count without the threads of the scene: the drawn lines, left thread excluded live', () => {
  assert.equal(R.drawnHumanThreadCount(human(), null, false), 2);
  assert.equal(R.drawnHumanThreadCount(human(), undefined), 2);
  assert.equal(R.drawnHumanThreadCount(human(), {}, false), 2);
  assert.equal(R.drawnHumanThreadCount(human(), null, true), 3);
  assert.equal(R.drawnHumanThreadCount({ handle: ME }, null, false), 0);
  assert.equal(R.drawnHumanThreadCount({ handle: ME, threads: [null, { thread_id: 4 }] }, null, false), 1);
});

test('7d/30d shrinkWindow keeps the flag: a left thread gets no live line, replay keeps it', () => {
  const w = {
    h: 168, since: '2026-10-13T12:00:00.000000Z', bucket_min: 240, buckets: 42, counts: { threads: 3 },
    sessions: [{ code: 's1', session_id: 1, state: 'listening', repo: 'alpha', messages: 51, recent: 0 }],
    threads: [
      { id: 1, state: 'open', messages: 50, recent: 0, members: [],
        sessions: [{ code: 's1', messages: 50, member: true }], humans: [{ handle: ME, messages: 50, member: true }] },
      { id: 2, state: 'open', messages: 1, recent: 0, members: [],
        sessions: [{ code: 's1', messages: 1, member: true }], humans: [{ handle: ME, messages: 1, member: false }] },
      { id: 3, state: 'open', messages: 1, recent: 0, members: [], sessions: [],
        humans: [{ handle: ME, messages: 1 }] },
    ],
    humans: [human()],
  };
  const out = R.shrinkWindow(w, { maxThreads: 2 });
  // shrinkWindow retains thread 2 with its member=false flag intact.
  assert.deepEqual(out.threads.map((t) => t.id), [1, 2]);
  assert.equal(out.threads[1].humans[0].member, false);
  assert.deepEqual(out.humans[0].threads, [
    { thread_id: 1, messages: 5, member: true }, { thread_id: 2, messages: 3, member: false }]);
  assert.deepEqual(R.drawnHumanThreads(out.humans[0], false).map((p) => p.thread_id), [1]);
  assert.deepEqual(R.drawnHumanThreads(out.humans[0], true).map((p) => p.thread_id), [1, 2]);
  assert.equal(w.humans[0].threads.length, 3, 'the window is not modified');
});

test('withoutTerminated and withoutClosedThreads keep the flag on the lines they keep', () => {
  const w = {
    sessions: [{ code: 'x', state: 'ended', messages: 3 }],
    threads: [
      { id: 1, state: 'open', sessions: [], members: [], humans: [], human_members: [{ handle: ME }] },
      { id: 2, state: 'open', sessions: [{ code: 'x', messages: 3 }], members: [], humans: [] },
      { id: 3, state: 'closed', sessions: [], members: [], humans: [{ handle: ME }] },
    ],
    humans: [{ handle: ME, threads: [
      { thread_id: 1, member: true }, { thread_id: 2, member: false }, { thread_id: 3, member: false }] }],
  };
  const lessEnded = R.withoutTerminated(w);
  assert.deepEqual(lessEnded.threads.map((t) => t.id), [1, 3]);
  assert.deepEqual(lessEnded.humans[0].threads, [{ thread_id: 1, member: true }, { thread_id: 3, member: false }]);
  const live = R.withoutClosedThreads(lessEnded);
  assert.deepEqual(live.threads.map((t) => t.id), [1]);
  assert.deepEqual(live.humans[0].threads, [{ thread_id: 1, member: true }]);
});
