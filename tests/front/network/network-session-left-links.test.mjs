
import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const R = await import(fileURLToPath(new URL('../../../web/js/network/network-pure.js', import.meta.url)));
const G = await import(fileURLToPath(new URL('../../../web/js/network/network-g5-pure.js', import.meta.url)));

test('drawnThreadSessions: live drops member=false, keeps member=true and omitted; replay keeps all', () => {
  const thread = {
    id: 10,
    sessions: [
      { code: 'stay', messages: 3, member: true },
      { code: 'left', messages: 2, member: false },
      { code: 'legacy', messages: 1 },
    ],
  };
  assert.deepEqual(R.drawnThreadSessions(thread, false).map((p) => p.code), ['stay', 'legacy']);
  assert.deepEqual(R.drawnThreadSessions(thread, true).map((p) => p.code), ['stay', 'left', 'legacy']);
  assert.deepEqual(R.drawnThreadSessions(null, false), []);
});

test('7d/30d shrinkWindow keeps a low-volume thread whose only live speaker left (visibility unchanged)', () => {
  const w = {
    h: 168,
    sessions: [
      { code: 's1', session_id: 1, state: 'listening', repo: 'alpha', messages: 10, recent: 0 },
      { code: 's2', session_id: 2, state: 'listening', repo: 'beta', messages: 10, recent: 0 },
    ],
    threads: [
      { id: 1, state: 'open', messages: 50, recent: 0, sessions: [{ code: 's1', messages: 50, member: true }], members: [] },
      { id: 2, state: 'open', messages: 40, recent: 0, sessions: [{ code: 's2', messages: 40, member: true }], members: [] },
      { id: 3, state: 'open', messages: 1, recent: 0, sessions: [{ code: 's1', messages: 1, member: false }], members: [] },
    ],
    humans: [],
  };

  const out = R.shrinkWindow(w, { maxThreads: 2 });
  const t3 = out.threads.find((t) => t.id === 3);
  assert.ok(t3, 'thread 3 must still be kept by shrinkWindow on 7d/30d');
  assert.equal(t3.sessions.length, 1);
  assert.equal(t3.sessions[0].member, false);
  assert.deepEqual(R.drawnThreadSessions(t3, false), []);
  assert.deepEqual(R.drawnThreadSessions(t3, true).map((p) => p.code), ['s1']);
});

test('G5 layout: a thread whose speaker left stays anchored near its former speaker island (never jumps to human alone)', () => {
  // Build G5 placement input from intact t.sessions (matching setG5 in network-scene.js).
  const threadsBefore = [
    { id: 1, messages: 5, sessions: [{ code: 'a0', messages: 5, member: true }], members: [] },
    { id: 2, messages: 4, sessions: [{ code: 'b0', messages: 4, member: true }], members: [] },
  ];
  const threadsAfterLeave = [
    { id: 1, messages: 5, sessions: [{ code: 'a0', messages: 5, member: false }], members: [] },
    { id: 2, messages: 4, sessions: [{ code: 'b0', messages: 4, member: true }], members: [] },
  ];

  const toG5Entry = (threads) => ({
    sessions: [
      { id: 's:a0', repo: 'alpha', working: false, pct: 20 },
      { id: 's:b0', repo: 'beta', working: false, pct: 20 },
    ],
    threads: threads.map((t) => ({
      id: `t:${t.id}`,
      msgs: t.messages,
      members: [...t.sessions.map((p) => `s:${p.code}`), ...t.members.map((c) => `s:${c}`)],
      human: false,
    })),
    humans: [{ id: 'h' }],
  });

  const before = G.layoutG5(toG5Entry(threadsBefore));
  const after = G.layoutG5(toG5Entry(threadsAfterLeave));

  assert.deepEqual(after.threads.get('t:1'), before.threads.get('t:1'),
    'thread position must not shift when its speaker leaves');
  const pos = after.threads.get('t:1');
  assert.ok(Math.hypot(pos.x - 0, pos.z - 24) > 5,
    `thread jumped near human-alone fallback: (${pos.x}, ${pos.z})`);
  assert.deepEqual(R.drawnThreadSessions(threadsAfterLeave[0], false), []);
});

test('session tooltip drawn-thread count excludes left threads live and includes them in replay', () => {
  const s1 = {
    code: 's1',
    state: 'listening',
    messages: 5,
    recent: 1,
    threads: [{ thread_id: 10, messages: 3 }, { thread_id: 11, messages: 2 }],
  };
  const threads = [
    { id: 10, sessions: [{ code: 's1', messages: 3, member: true }], members: [] },
    { id: 11, sessions: [{ code: 's1', messages: 2, member: false }], members: [] },
    { id: 12, sessions: [], members: ['s1'] },
  ];

  assert.equal(R.drawnSessionThreadCount(s1, threads, false), 2);
  assert.equal(R.drawnSessionThreadCount(s1, threads, true), 3);
  assert.equal(R.drawnSessionThreadCount(s1, null, false), 2);

  const liveFacts = R.sessionFactsText(s1, '24 h', 10, R.drawnSessionThreadCount(s1, [threads[0], threads[1]], false));
  const replayFacts = R.sessionFactsText(s1, '24 h', 10, R.drawnSessionThreadCount(s1, [threads[0], threads[1]], true));
  assert.match(liveFacts, /1 (fil|thread)\b/);
  assert.match(replayFacts, /2 (fils|threads)\b/);

  const aggWindow = {
    h: 168,
    sessions: [
      { code: 'e1', session_id: 1, state: 'ended', repo: 'alpha', messages: 2, recent: 0 },
      { code: 'e2', session_id: 2, state: 'ended', repo: 'alpha', messages: 3, recent: 0 },
    ],
    threads: [
      { id: 20, state: 'open', messages: 5, recent: 0, sessions: [
        { code: 'e1', messages: 2, member: false },
        { code: 'e2', messages: 3, member: false },
      ], members: [] },
      { id: 21, state: 'open', messages: 2, recent: 0, sessions: [
        { code: 'e1', messages: 2, member: true },
      ], members: [] },
    ],
    humans: [],
  };
  const shrunk = R.shrinkWindow(aggWindow);
  const ball = shrunk.sessions.find((s) => s.agrege);
  assert.ok(ball, 'ended sessions should aggregate on 7d');
  assert.equal(R.drawnSessionThreadCount(ball, shrunk.threads, false), 1);
  assert.equal(R.drawnSessionThreadCount(ball, shrunk.threads, true), 2);
});
