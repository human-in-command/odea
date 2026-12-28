import test from 'node:test';
import assert from 'node:assert/strict';

const { createSseClient, parseChangeScope } = await import(
  new URL('../../../web/js/core/sse-pure.ts', import.meta.url));
const { createRereadGate, mergeScopes, threadRoutes } = await import(
  new URL('../../../web/js/core/change-pure.ts', import.meta.url));
const { pendingLineIds } = await import(
  new URL('../../../web/js/decks/decks-pure.ts', import.meta.url));
const { classifyPollMessages } = await import(
  new URL('../../../web/js/composer/shortcuts-pure.js', import.meta.url));
const { shouldRebuildMessage } = await import(
  new URL('../../../web/js/messages/message-diff-pure.js', import.meta.url));

function makeFakeEventSource() {
  const listeners = new Map();
  return {
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push(fn);
    },
    emit(type, ev = {}) {
      for (const fn of listeners.get(type) || []) fn(ev);
    },
    close() {},
  };
}

test('gesture sequence: modified handoff line, successor arrival, and drop-then-resume', async () => {
  const es = makeFakeEventSource();
  let nowMs = 1_000_000;
  let runs = 0;
  let waitingScope = null;
  const deliveredScopes = [];

  const gate = createRereadGate({
    now: () => nowMs,
    minGapMs: 5000,
    isUrgent: (s) => Boolean(s && (s.newMessage || s.receiptUpdated || (s.messageIds && s.messageIds.length))),
    run: () => {
      runs += 1;
      deliveredScopes.push(waitingScope);
      waitingScope = null;
    },
  });

  let lastReq = null;
  const client = createSseClient({
    createEventSource: () => es,
    dispatchChange: (scope) => {
      const s = { ...scope, stream: true };
      waitingScope = waitingScope ? mergeScopes(waitingScope, s) : s;
      lastReq = gate.request(s);
    },
  });

  client.start();
  es.emit('open');

  es.emit('odea.change', {
    data: JSON.stringify({
      type: 'message_created',
      payload: { thread_id: 7, message_id: 101, handoff_id: 5, event: 'invited' },
    }),
  });
  await lastReq;
  assert.equal(runs, 1);
  assert.deepEqual(deliveredScopes[0].messageIds, [101]);
  assert.equal(threadRoutes(deliveredScopes[0].families).has('messages'), true);

  const poll = classifyPollMessages({ pageItems: [], after: 101, shownIds: new Set([101]) });
  assert.equal(poll.toAdd.length, 0);
  const before = { id: 101, thread_id: 7, kind: 'system', event: 'invited', content: 'Note deposited', event_data: { handoff: { handoff_id: 5, stage: 'note_deposited' } } };
  const afterEdit = { ...before, content: 'Launch requested', event_data: { handoff: { handoff_id: 5, stage: 'launch_requested' } } };
  assert.equal(shouldRebuildMessage(before, afterEdit, true), true);

  nowMs += 1000;
  es.emit('odea.change', {
    data: JSON.stringify({
      type: 'participant.joined',
      payload: { thread_id: 7, message_id: 101, handoff_id: 5, session_id: 12, action_id: 3 },
    }),
  });
  await lastReq;
  assert.equal(runs, 2);
  assert.deepEqual(deliveredScopes[1].messageIds, [101]);
  assert.equal(threadRoutes(deliveredScopes[1].families).has('messages'), true);
  assert.equal(threadRoutes(deliveredScopes[1].families).has('thread'), true);

  nowMs += 10_000;
  es.emit('error');
  es.emit('open');
  await lastReq;
  assert.equal(runs, 3);
  assert.equal(deliveredScopes[2].thread, '*');
  assert.equal(deliveredScopes[2].families, undefined);

  const t0 = Date.parse('2026-12-28T16:30:00Z');
  const lines = [
    { id: 101, kind: 'system', event: 'invited', created_at: '2026-12-28T14:00:00Z', event_data: { handoff: { handoff_id: 5, stage: 'launch_requested' } } },
    { id: 102, kind: 'system', event: 'invited', created_at: '2026-12-28T14:00:00Z', event_data: { handoff: { handoff_id: 6, successor: 'agent@m#1' } } },
    { id: 103, kind: 'system', event: 'document', created_at: '2026-12-28T16:28:00Z', event_data: { actor: { name: 'x' }, title: 'Docs', files: 2, document_id: 1, blocks: [1, 2], last_at: '2026-12-28T16:28:00Z' } },
  ];
  assert.deepEqual(pendingLineIds(lines, t0), [101, 103]);
});

test('mergeScopes unions messageIds and preserves catchUp across coalesced scopes', () => {
  const a = parseChangeScope(JSON.stringify({ type: 'message_created', payload: { thread_id: 7, message_id: 101 } }));
  const b = parseChangeScope(JSON.stringify({ type: 'participant.joined', payload: { thread_id: 7, message_id: 102, session_id: 9, action_id: 1 } }));
  const merged = mergeScopes(a, b);
  assert.deepEqual(merged.messageIds, [101, 102]);
  const withCatchUp = mergeScopes(merged, { catchUp: true, thread: '*' });
  assert.equal(withCatchUp.catchUp, true);
  assert.deepEqual(withCatchUp.messageIds, [101, 102]);
});
