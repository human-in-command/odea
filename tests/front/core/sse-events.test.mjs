
import test from 'node:test';
import assert from 'node:assert/strict';

const { createSseClient, parseChangeScope, pushedValues, DEFAULT_SSE_URL } = await import(
  new URL('../../../web/js/core/sse-pure.ts', import.meta.url));

function makeFakeEventSource() {
  const listeners = new Map();
  let closed = false;
  return {
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push(fn);
    },
    emit(type, ev = {}) {
      for (const fn of listeners.get(type) || []) fn(ev);
    },
    close() {
      closed = true;
    },
    isClosed() {
      return closed;
    },
  };
}

test('parseChangeScope maps thread_id, session events, and falls back safely', () => {
  const msgScope = parseChangeScope(JSON.stringify({
    type: 'message.created',
    payload: { thread_id: 42, message_id: 7 },
  }));
  assert.deepEqual(msgScope, {
    threads: true,
    pourtoi: true,
    sessions: false,
    network: true,
    thread: 42,
    families: ['message'],
    newMessage: true,
  });

  const receiptScope = parseChangeScope(JSON.stringify({
    type: 'receipt.updated',
    payload: { thread_id: 42, session_id: 5 },
  }));
  assert.deepEqual(receiptScope, {
    threads: true,
    pourtoi: false,
    sessions: false,
    network: true,
    thread: 42,
    receiptUpdated: true,
    families: ['message'],
  });

  const sessScope = parseChangeScope(JSON.stringify({
    type: 'session.ended',
    payload: {},
  }));
  assert.deepEqual(sessScope, {
    threads: false,
    pourtoi: true,
    sessions: true,
    network: true,
    thread: '*',
  });

  const actScope = parseChangeScope(JSON.stringify({
    type: 'session.activity',
    payload: {},
  }));
  assert.deepEqual(actScope, {
    threads: true,
    pourtoi: true,
    sessions: true,
    network: true,
    thread: '*',
    families: ['session'],
  });

  const presScope = parseChangeScope(JSON.stringify({
    type: 'session.presence',
    payload: {},
  }));
  assert.deepEqual(presScope, {
    threads: true,
    pourtoi: true,
    sessions: true,
    network: true,
    thread: '*',
    families: ['session'],
  });

  const fallback = parseChangeScope('not-json');
  assert.deepEqual(fallback, {
    threads: true,
    pourtoi: true,
    sessions: true,
    network: true,
    thread: '*',
  });
});

test('parseChangeScope names what an event changes in a thread', () => {
  const families = (type, payload = { thread_id: 3 }) => parseChangeScope(
    JSON.stringify({ type, payload })).families;
  for (const type of ['message_created', 'request_created', 'reaction_changed', 'receipt.updated']) {
    assert.deepEqual(families(type), ['message'], type);
  }
  assert.deepEqual(families('message_created', { thread_id: 3, kind: 'system' }), ['message', 'deck']);
  assert.deepEqual(families('secret.entrusted'), ['secret']);
  assert.deepEqual(families('permission.requested', { request_id: 'r' }), ['permission']);
  assert.deepEqual(families('deck.filed'), ['message', 'deck']);
  assert.deepEqual(families('session.metrics', {}), ['session']);
  assert.equal(families('session.expired'), undefined);
  assert.equal(families('session.activity'), undefined);
  assert.equal(families('something.new'), undefined);
});

test('a heartbeat with values touches neither For You, the thread list nor the open thread', () => {
  for (const type of ['session.activity', 'session.metrics']) {
    for (const sessions of [[{ session_id: 1 }], []]) {
      const frame = JSON.stringify({ type, payload: { sessions } });
      assert.deepEqual(parseChangeScope(frame),
        { threads: false, pourtoi: false, sessions: true, network: true, thread: null }, type);
      assert.deepEqual(pushedValues(frame), sessions);
    }
    // An older server sends no values: still broad.
    const old = JSON.stringify({ type, payload: { machine_id: 1 } });
    assert.equal(pushedValues(old), null);
    assert.equal(parseChangeScope(old).pourtoi, true, type);
    assert.equal(parseChangeScope(old).thread, '*', type);
  }
  assert.equal(pushedValues(JSON.stringify({ type: 'session.presence', payload: { sessions: [] } })), null);
  assert.equal(pushedValues('not-json'), null);
});

test('a presence change names its session; a card change still rereads', () => {
  const scope = (type, payload) => parseChangeScope(JSON.stringify({ type, payload }));
  for (const type of ['session.presence', 'delivery.claimed']) {
    assert.deepEqual(scope(type, { session_id: 4 }).only, [4], type);
  }
  assert.equal(scope('session.presence', {}).only, undefined);
  for (const type of ['permission.wait_changed', 'handoff.requested', 'something.new']) {
    assert.equal(scope(type, { session_id: 4 }).pourtoi, true, type);
    assert.equal(scope(type, { session_id: 4 }).only, undefined, type);
  }
});

test('a read position or a reaction starts no read of For You; what it can show does', () => {
  const forYou = (type, payload = { thread_id: 3 }) => parseChangeScope(JSON.stringify({ type, payload })).pourtoi;
  for (const type of [
    'receipt.updated', 'reaction_changed',
    'breadcrumb', 'breadcrumb.created',
    'secret.entrusted', 'secret.consumed', 'secret.destroyed',
    'credit.resumed', 'config.updated',
    'delivery.claimed', 'delivery.resumed',
    'handoff.note_reminder',
    'action.requested', 'action.created',
  ]) {
    assert.equal(forYou(type), false, type);
    assert.equal(forYou(type, { machine_id: 2 }), false, `${type} (machine)`);
  }
  for (const type of [
    'message.created', 'message_created',
    'request_created', 'request_status_changed', 'request.withdrawn',
    'thread_created', 'thread_state_changed', 'thread.closed_cold', 'thread.closed_no_agent',
    'participant_added', 'participant.removed', 'participant.left', 'participant.joined',
    'pending_agent_invite', 'pending_agent_invite_decided',
    'wakeup_scheduled', 'wakeup_withdrawn', 'wakeup.stopped',
    'permission.requested', 'permission.decided', 'permission.closed', 'permission.wait_changed',
    'deck.filed', 'launch.silent',
    'handoff.requested', 'session.joined', 'session.end_warned', 'session.expired',
    'reconnect.requested', 'reconnect.updated', 'reconnect.code', 'reconnect.cancelled',
    'credit.exhausted', 'action.failed',
    'invitation.expired', 'availability.expired', 'question.expired',
    'gateway.expired', 'gateway.expiring_soon',
    'repository.approval_requested',
    'secret.approval_requested',
    'structures.changed',
  ]) {
    assert.equal(forYou(type), true, type);
  }
});

test('createSseClient hands a heartbeat\'s values over', () => {
  const es = makeFakeEventSource();
  const values = [];
  const client = createSseClient({
    createEventSource: () => es, dispatchValues: (v) => values.push(v),
  });
  client.start();
  for (const sessions of [[{ session_id: 1 }], []]) {
    es.emit('odea.change', { data: JSON.stringify({ type: 'session.metrics', payload: { sessions } }) });
  }
  assert.deepEqual(values, [[{ session_id: 1 }]]);
});

test('createSseClient enables SSE mode on open and dispatches odea:change on events', () => {
  const es = makeFakeEventSource();
  let openedUrl = null;
  const sseStates = [];
  const dispatched = [];

  const client = createSseClient({
    createEventSource: (url) => {
      openedUrl = url;
      return es;
    },
    setSseConnected: (v) => sseStates.push(v),
    dispatchChange: (scope) => dispatched.push(scope),
  });

  assert.equal(client.start(), true);
  assert.equal(openedUrl, DEFAULT_SSE_URL);

  es.emit('open');
  assert.deepEqual(sseStates, [true]);
  assert.equal(client.state().connected, true);

  es.emit('odea.change', {
    data: JSON.stringify({ type: 'message.created', payload: { thread_id: 19 } }),
  });
  assert.equal(dispatched.length, 1);
  assert.equal(dispatched[0].thread, 19);
  assert.equal(dispatched[0].pourtoi, true);

  client.stop();
  assert.equal(es.isClosed(), true);
  assert.deepEqual(sseStates, [true, false]);
  assert.equal(client.state().connected, false);
});

test('createSseClient silently falls back to polling on initial 404/error without retry loop', () => {
  let attempts = 0;
  let lastEs = null;
  const sseStates = [];

  const client = createSseClient({
    createEventSource: () => {
      attempts += 1;
      lastEs = makeFakeEventSource();
      return lastEs;
    },
    setSseConnected: (v) => sseStates.push(v),
  });

  assert.equal(client.start(), true);
  assert.equal(attempts, 1);

  lastEs.emit('error');
  assert.equal(lastEs.isClosed(), true);
  assert.deepEqual(sseStates, [false]);
  assert.equal(client.state().disabled, true);
  assert.equal(client.state().connected, false);

  assert.equal(client.start(), false);
  assert.equal(attempts, 1);
});

test('createSseClient restores polling on transient drop after open and re-enables SSE on reconnect', () => {
  const es = makeFakeEventSource();
  const sseStates = [];

  const client = createSseClient({
    createEventSource: () => es,
    setSseConnected: (v) => sseStates.push(v),
  });

  client.start();
  es.emit('connected');
  assert.deepEqual(sseStates, [true]);

  es.emit('error');
  assert.equal(es.isClosed(), false);
  assert.equal(client.state().disabled, false);
  assert.deepEqual(sseStates, [true, false]);

  es.emit('open');
  assert.deepEqual(sseStates, [true, false, true]);
  assert.equal(client.state().connected, true);
});

test('parseChangeScope marks only new-message events as urgent, and never a plain fallback', () => {
  const mark = (type) => parseChangeScope(JSON.stringify({ type, payload: { thread_id: 5 } })).newMessage;
  for (const type of ['message_created', 'message.created', 'request_created']) {
    assert.equal(mark(type), true, type);
  }
  for (const type of ['receipt.updated', 'reaction_changed', 'request_status_changed',
    'thread_state_changed', 'wakeup_scheduled', 'something.new']) {
    assert.equal(mark(type), undefined, type);
  }
  assert.equal(parseChangeScope('not-json').newMessage, undefined);
});

test('a reconnect dispatches exactly one broad catch-up, never on first open', () => {
  const es = makeFakeEventSource();
  const dispatched = [];
  const client = createSseClient({
    createEventSource: () => es,
    dispatchChange: (scope) => dispatched.push(scope),
  });

  client.start();
  es.emit('open');
  assert.equal(dispatched.length, 0);
  es.emit('connected');
  assert.equal(dispatched.length, 0);

  es.emit('error');
  es.emit('open');
  assert.equal(dispatched.length, 1);
  assert.deepEqual(dispatched[0], { threads: true, pourtoi: true, sessions: true, network: true, thread: '*' });
  es.emit('connected');
  assert.equal(dispatched.length, 1);
});

test('a change frame that reconnects the stream rereads itself, without a broad catch-up', () => {
  const es = makeFakeEventSource();
  const dispatched = [];
  const client = createSseClient({
    createEventSource: () => es,
    dispatchChange: (scope) => dispatched.push(scope),
  });

  client.start();
  es.emit('open');
  es.emit('error');
  es.emit('odea.change', { data: JSON.stringify({ type: 'message.created', payload: { thread_id: 9 } }) });
  assert.equal(dispatched.length, 1);
  assert.equal(dispatched[0].thread, 9);
  es.emit('open');
  assert.equal(dispatched.length, 1);
});

test('start() rebuilds a CLOSED stream and leaves a live one alone', () => {
  let made = 0;
  let es = null;
  const client = createSseClient({
    createEventSource: () => {
      made += 1;
      es = makeFakeEventSource();
      es.readyState = 0;
      return es;
    },
  });

  assert.equal(client.start(), true);
  assert.equal(client.start(), false);
  assert.equal(made, 1);

  es.readyState = 2;
  const closed = es;
  assert.equal(client.start(), true);
  assert.equal(closed.isClosed(), true);
  assert.equal(made, 2);
  assert.equal(client.state().active, true);
});

test('parseChangeScope carries messageIds for message_created and participant.joined', () => {
  const modified = parseChangeScope(JSON.stringify({
    type: 'message_created',
    payload: { thread_id: 7, message_id: 101, handoff_id: 5, event: 'invited' },
  }));
  assert.deepEqual(modified.messageIds, [101]);
  assert.deepEqual(modified.families, ['message']);

  const joined = parseChangeScope(JSON.stringify({
    type: 'participant.joined',
    payload: { thread_id: 7, message_id: 101, handoff_id: 5, session_id: 12, action_id: 3 },
  }));
  assert.deepEqual(joined.messageIds, [101]);
  assert.deepEqual(joined.families, ['message']);
});
