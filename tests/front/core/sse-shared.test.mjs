import test from 'node:test';
import assert from 'node:assert/strict';

import {
  accountKeyOfUser,
  CHANNEL_PREFIX,
  channelNameForAccount,
  createSharedSseClient,
  lockNameForEpoch,
  normalizeAccountKey,
  parseChannelMessage,
  SSE_MESSAGE_KINDS,
  SSE_TAB_ROLES,
} from '../../../web/js/core/sse-shared-pure.ts';
import { createHiddenStreamTracker } from '../../../web/js/core/change-pure.ts';
import { BROAD_SCOPE } from '../../../web/js/core/sse-pure.ts';

function flushMicrotasks(rounds = 6) {
  let chain = Promise.resolve();
  for (let i = 0; i < rounds; i += 1) {
    chain = chain.then(() => Promise.resolve());
  }
  return chain;
}

function createFakeClock() {
  let currentTime = 1000;
  let nextId = 1;
  const timers = new Map();

  function setTimer(fn, ms) {
    const id = nextId++;
    timers.set(id, { id, fn, at: currentTime + Math.max(0, ms) });
    return id;
  }

  function clearTimer(id) {
    timers.delete(id);
  }

  async function advance(ms) {
    const target = currentTime + ms;
    for (;;) {
      let earliest = null;
      for (const entry of timers.values()) {
        if (entry.at <= target && (!earliest || entry.at < earliest.at || (entry.at === earliest.at && entry.id < earliest.id))) {
          earliest = entry;
        }
      }
      if (!earliest) break;
      timers.delete(earliest.id);
      currentTime = earliest.at;
      earliest.fn();
      await flushMicrotasks();
    }
    currentTime = target;
    await flushMicrotasks();
  }

  function jumpClock(ms) {
    currentTime += ms;
  }

  return {
    now: () => currentTime,
    setTimer,
    clearTimer,
    advance,
    jumpClock,
    pendingCount: () => timers.size,
  };
}

function createFakeEventSource(url) {
  const listeners = new Map();
  let closed = false;
  const es = {
    url,
    readyState: 0,
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push(fn);
    },
    emit(type, ev = {}) {
      if (closed) return;
      if (type === 'open' || type === 'connected') es.readyState = 1;
      for (const fn of [...(listeners.get(type) || [])]) fn(ev);
    },
    close() {
      closed = true;
      es.readyState = 2;
    },
    isClosed() {
      return closed;
    },
  };
  return es;
}

function createFakeBroadcastHub() {
  const channelsByName = new Map();

  function openChannel(name, options = {}) {
    if (!channelsByName.has(name)) channelsByName.set(name, new Set());
    const peers = channelsByName.get(name);
    const listeners = new Set();
    let closed = false;
    let frozen = false;
    let dropWhileFrozen = false;
    const queued = [];

    const ch = {
      name,
      postMessage(message) {
        if (closed) return;
        const cloned = structuredClone(message);
        for (const peer of [...peers]) {
          if (peer === ch || peer.isClosed()) continue;
          peer.deliver(cloned);
        }
      },
      deliver(payload) {
        if (closed) return;
        if (frozen) {
          if (!dropWhileFrozen) queued.push(payload);
          return;
        }
        for (const fn of [...listeners]) fn({ data: payload });
      },
      addEventListener(type, fn) {
        if (type === 'message') listeners.add(fn);
      },
      removeEventListener(type, fn) {
        if (type === 'message') listeners.delete(fn);
      },
      close() {
        closed = true;
        peers.delete(ch);
        listeners.clear();
        queued.length = 0;
      },
      isClosed: () => closed,
      setFrozen(flag, drop = false) {
        frozen = flag;
        dropWhileFrozen = drop;
        if (!flag && !closed) {
          const pending = queued.splice(0, queued.length);
          for (const payload of pending) {
            for (const fn of [...listeners]) fn({ data: payload });
          }
        }
      },
    };
    if (options.onOpen) options.onOpen(ch);
    peers.add(ch);
    return ch;
  }

  return {
    openChannel,
    channelNames: () => [...channelsByName.keys()].filter((n) => channelsByName.get(n).size > 0),
  };
}

function createFakeLockManager() {
  const held = new Map();
  const queues = new Map();
  const deferredReleases = [];
  let holdReleases = false;

  function abortError() {
    const err = new Error('The lock request was aborted.');
    err.name = 'AbortError';
    return err;
  }

  function grantNext(name) {
    if (held.has(name)) return;
    const queue = queues.get(name);
    if (!queue || queue.length === 0) return;
    while (queue.length > 0) {
      const next = queue.shift();
      if (next.signal && next.signal.aborted) {
        next.reject(abortError());
        continue;
      }
      runHolder(name, next.callback, next.resolve, next.reject);
      return;
    }
  }

  function finishHold(name) {
    held.delete(name);
    if (holdReleases) {
      deferredReleases.push(() => grantNext(name));
      return;
    }
    grantNext(name);
  }

  function runHolder(name, callback, resolve, reject) {
    const token = { name };
    held.set(name, token);
    Promise.resolve()
      .then(() => callback(token))
      .then(
        () => {
          finishHold(name);
          resolve();
        },
        (err) => {
          finishHold(name);
          reject(err);
        },
      );
  }

  function request(name, options, callback) {
    const opts = options || {};
    if (opts.signal && opts.signal.aborted) {
      return Promise.reject(abortError());
    }
    if (opts.ifAvailable) {
      if (held.has(name)) {
        return Promise.resolve().then(() => callback(null));
      }
      return new Promise((resolve, reject) => {
        runHolder(name, callback, resolve, reject);
      });
    }
    if (!held.has(name)) {
      return new Promise((resolve, reject) => {
        runHolder(name, callback, resolve, reject);
      });
    }
    return new Promise((resolve, reject) => {
      if (!queues.has(name)) queues.set(name, []);
      queues.get(name).push({ callback, resolve, reject, signal: opts.signal || null });
    });
  }

  return {
    request,
    heldNames: () => [...held.keys()],
    setHoldReleases(flag) {
      holdReleases = flag;
      if (!flag) {
        while (deferredReleases.length > 0) deferredReleases.shift()();
      }
    },
    forceRelease(name) {
      if (!held.has(name)) return;
      held.delete(name);
      grantNext(name);
    },
  };
}

function createHarness() {
  const clock = createFakeClock();
  const hub = createFakeBroadcastHub();
  const locks = createFakeLockManager();
  const allSources = [];

  function activeSources() {
    return allSources.filter((entry) => !entry.es.isClosed());
  }

  function createTab(tabId, opts = {}) {
    let frozen = false;
    const deferredDueTimers = [];
    const myChannels = [];
    const connectedLog = [];
    const changes = [];
    const values = [];
    const sources = [];
    let remoteSignOuts = 0;

    function tabSetTimer(fn, ms) {
      let cancelled = false;
      const entry = { fn, cancelled: () => cancelled };
      const id = clock.setTimer(() => {
        if (cancelled) return;
        if (frozen) {
          deferredDueTimers.push(entry);
          return;
        }
        fn();
      }, ms);
      return { id, cancel: () => { cancelled = true; } };
    }

    function tabClearTimer(handle) {
      if (!handle) return;
      handle.cancel();
      clock.clearTimer(handle.id);
    }

    const client = createSharedSseClient({
      tabId,
      createEventSource: (url) => {
        const es = createFakeEventSource(url);
        sources.push(es);
        allSources.push({ tabId, es });
        return es;
      },
      createBroadcastChannel: Object.hasOwn(opts, 'createBroadcastChannel')
        ? opts.createBroadcastChannel
        : (name) => hub.openChannel(name, { onOpen: (ch) => myChannels.push(ch) }),
      locks: Object.hasOwn(opts, 'locks') ? opts.locks : locks,
      setSseConnected: (v) => connectedLog.push(v),
      dispatchChange: (scope) => changes.push(scope),
      dispatchValues: (list) => values.push(list),
      onRemoteSignOut: () => { remoteSignOuts += 1; },
      now: clock.now,
      setTimer: tabSetTimer,
      clearTimer: tabClearTimer,
      discoveryMs: opts.discoveryMs ?? 150,
      heartbeatIntervalMs: opts.heartbeatIntervalMs ?? 2000,
      heartbeatTimeoutMs: opts.heartbeatTimeoutMs ?? 6000,
      recoveryDelayMs: opts.recoveryDelayMs ?? 500,
    });

    function freeze(dropMessages = false) {
      frozen = true;
      for (const ch of myChannels) {
        if (!ch.isClosed()) ch.setFrozen(true, dropMessages);
      }
    }

    function unfreeze() {
      frozen = false;
      for (const ch of myChannels) {
        if (!ch.isClosed()) ch.setFrozen(false);
      }
      const due = deferredDueTimers.splice(0, deferredDueTimers.length);
      for (const entry of due) {
        if (!entry.cancelled()) entry.fn();
      }
    }

    return {
      tabId,
      client,
      connectedLog,
      changes,
      values,
      sources,
      lastSource: () => sources[sources.length - 1] || null,
      activeSource: () => sources.find((es) => !es.isClosed()) || null,
      remoteSignOuts: () => remoteSignOuts,
      freeze,
      unfreeze,
    };
  }

  return { clock, hub, locks, allSources, activeSources, createTab };
}

test('account key normalization, closed lists, naming and message parsing', () => {
  assert.deepEqual(SSE_TAB_ROLES, ['stopped', 'standalone', 'electing', 'holder', 'follower']);
  assert.deepEqual(SSE_MESSAGE_KINDS, ['hello', 'holder', 'heartbeat', 'change', 'connected', 'catchup', 'resign', 'signout']);

  assert.equal(normalizeAccountKey('  Alice  '), 'alice');
  assert.equal(normalizeAccountKey(''), null);
  assert.equal(normalizeAccountKey(null), null);

  assert.equal(accountKeyOfUser({ login: 'Alice', id: 7, email: 'a@example.test' }), 'login:alice');
  assert.equal(accountKeyOfUser({ id: 7, email: 'a@example.test' }), 'id:7');
  assert.equal(accountKeyOfUser({ user_id: 9 }), 'id:9');
  assert.equal(accountKeyOfUser({ email: 'User@Example.Test' }), 'email:user@example.test');
  assert.equal(accountKeyOfUser({}), null);
  assert.equal(accountKeyOfUser(null), null);

  assert.equal(channelNameForAccount('login:alice'), `${CHANNEL_PREFIX}login%3Aalice`);
  assert.equal(lockNameForEpoch('login:alice', 3), `${CHANNEL_PREFIX}login%3Aalice:e3`);

  assert.deepEqual(
    parseChannelMessage({ kind: 'change', senderId: 't1', accountKey: 'login:alice', epoch: 1, rawData: '{}' }, 'login:alice'),
    { kind: 'change', senderId: 't1', accountKey: 'login:alice', epoch: 1, rawData: '{}' },
  );
  assert.equal(parseChannelMessage({ kind: 'change', senderId: 't1', accountKey: 'login:bob', epoch: 1, rawData: '{}' }, 'login:alice'), null);
  assert.equal(parseChannelMessage({ kind: 'unknown', senderId: 't1', accountKey: 'login:alice', epoch: 1 }, 'login:alice'), null);
  assert.equal(parseChannelMessage({ kind: 'holder', senderId: 't1', accountKey: 'login:alice', epoch: -1, connected: true, catchUp: false }, 'login:alice'), null);
  assert.equal(parseChannelMessage({ kind: 'change', senderId: 't1', accountKey: 'login:alice', epoch: 1, rawData: 42 }, 'login:alice'), null);
});

test('eight tabs on the same account share one stream and every tab receives messages and values', async () => {
  const h = createHarness();
  const tabs = [];
  for (let i = 1; i <= 8; i += 1) {
    const tab = h.createTab(`tab-${i}`);
    tab.client.setAccount('login:alice');
    tab.client.start();
    tabs.push(tab);
  }

  await h.clock.advance(200);
  assert.equal(h.activeSources().length, 1);

  const holder = tabs.find((t) => t.client.state().role === 'holder');
  assert.ok(holder);
  const followers = tabs.filter((t) => t !== holder);
  assert.equal(followers.length, 7);
  for (const f of followers) assert.equal(f.client.state().role, 'follower');

  holder.activeSource().emit('open');
  await flushMicrotasks();

  for (const t of tabs) {
    assert.equal(t.client.state().connected, true, t.tabId);
    assert.equal(t.changes.length, 0, `${t.tabId} has no catch-up on initial open`);
  }

  holder.activeSource().emit('odea.change', {
    data: JSON.stringify({ type: 'message.created', payload: { thread_id: 42, message_id: 101 } }),
  });
  holder.activeSource().emit('odea.change', {
    data: JSON.stringify({ type: 'session.metrics', payload: { sessions: [{ session_id: 8 }] } }),
  });
  await flushMicrotasks();

  assert.equal(h.activeSources().length, 1);
  for (const t of tabs) {
    assert.equal(t.changes.length, 2, t.tabId);
    assert.equal(t.changes[0].thread, 42, t.tabId);
    assert.equal(t.changes[0].newMessage, true, t.tabId);
    assert.deepEqual(t.values, [[{ session_id: 8 }]], t.tabId);
  }

  const hiddenTracker = createHiddenStreamTracker();
  assert.equal(hiddenTracker.recordIfDeferred('liste', { ...tabs[7].changes[0], stream: true }, true), true);
  assert.equal(hiddenTracker.recordIfDeferred('liste', { ...tabs[1].changes[0], stream: true }, false), false);
});

test('closing the holder hands over immediately and broadcasts a catch-up reread to all tabs', async () => {
  const h = createHarness();
  const t1 = h.createTab('tab-1');
  const t2 = h.createTab('tab-2');
  const t3 = h.createTab('tab-3');
  for (const t of [t1, t2, t3]) {
    t.client.setAccount('login:alice');
    t.client.start();
  }

  await h.clock.advance(200);
  const firstHolder = [t1, t2, t3].find((t) => t.client.state().role === 'holder');
  assert.ok(firstHolder);
  firstHolder.activeSource().emit('open');
  await flushMicrotasks();
  assert.equal(h.activeSources().length, 1);

  firstHolder.client.stop();
  await flushMicrotasks();

  assert.equal(firstHolder.client.state().role, 'stopped');
  assert.equal(firstHolder.lastSource().isClosed(), true);

  const survivors = [t1, t2, t3].filter((t) => t !== firstHolder);
  const nextHolder = survivors.find((t) => t.client.state().role === 'holder');
  const nextFollower = survivors.find((t) => t !== nextHolder);
  assert.ok(nextHolder);
  assert.equal(nextFollower.client.state().role, 'follower');
  assert.equal(h.activeSources().length, 1);

  nextHolder.activeSource().emit('open');
  await flushMicrotasks();

  for (const s of survivors) {
    assert.equal(s.client.state().connected, true, s.tabId);
    assert.equal(s.changes.length, 1, s.tabId);
    assert.deepEqual(s.changes[0], BROAD_SCOPE, s.tabId);
  }
});

test('a silent holder crash releases its Web Lock and another tab takes over without waiting for heartbeat timeout', async () => {
  const h = createHarness();
  const t1 = h.createTab('tab-1');
  const t2 = h.createTab('tab-2');
  t1.client.setAccount('login:alice');
  t1.client.start();
  await h.clock.advance(200);
  assert.equal(t1.client.state().role, 'holder');
  t1.activeSource().emit('open');
  await flushMicrotasks();

  t2.client.setAccount('login:alice');
  t2.client.start();
  await flushMicrotasks();
  assert.equal(t2.client.state().role, 'follower');

  t1.freeze(true);
  t1.activeSource().close();
  h.locks.forceRelease(lockNameForEpoch('login:alice', 1));
  await flushMicrotasks();

  assert.equal(t2.client.state().role, 'holder');
  assert.equal(h.activeSources().length, 1);
  t2.activeSource().emit('open');
  await flushMicrotasks();
  assert.deepEqual(t2.changes, [BROAD_SCOPE]);
});

test('freezing the holder triggers epoch takeover, catch-up reread, and clean step-down on unfreeze without duplicate streams', async () => {
  const h = createHarness();
  const t1 = h.createTab('tab-1');
  const t2 = h.createTab('tab-2');
  const t3 = h.createTab('tab-3');
  t1.client.setAccount('login:alice');
  t1.client.start();
  await h.clock.advance(200);
  assert.equal(t1.client.state().role, 'holder');
  t1.activeSource().emit('open');
  await flushMicrotasks();

  t2.client.setAccount('login:alice');
  t2.client.start();
  t3.client.setAccount('login:alice');
  t3.client.start();
  await flushMicrotasks();
  assert.equal(t2.client.state().role, 'follower');
  assert.equal(t3.client.state().role, 'follower');

  t1.freeze(false);
  await h.clock.advance(6050);
  assert.equal(t2.sources.length + t3.sources.length, 0);
  await h.clock.advance(200);

  const newHolder = [t2, t3].find((t) => t.client.state().role === 'holder');
  const remainingFollower = [t2, t3].find((t) => t !== newHolder);
  assert.ok(newHolder);
  assert.equal(newHolder.client.state().epoch, 2);
  assert.equal(remainingFollower.client.state().role, 'follower');
  assert.equal(remainingFollower.client.state().epoch, 2);
  assert.equal(t2.sources.length + t3.sources.length, 1);

  newHolder.activeSource().emit('open');
  await flushMicrotasks();
  assert.deepEqual(newHolder.changes, [BROAD_SCOPE]);
  assert.deepEqual(remainingFollower.changes, [BROAD_SCOPE]);

  t1.unfreeze();
  await flushMicrotasks();

  assert.equal(t1.client.state().role, 'follower');
  assert.equal(t1.client.state().epoch, 2);
  assert.equal(t1.lastSource().isClosed(), true);
  assert.equal(h.activeSources().length, 1);
});

test('a frozen holder whose BroadcastChannel messages were dropped self-fences on unfreeze and catches up', async () => {
  const h = createHarness();
  const t1 = h.createTab('tab-1');
  const t2 = h.createTab('tab-2');
  t1.client.setAccount('login:alice');
  t1.client.start();
  await h.clock.advance(200);
  t1.activeSource().emit('open');
  await flushMicrotasks();

  t2.client.setAccount('login:alice');
  t2.client.start();
  await flushMicrotasks();

  t1.freeze(true);
  await h.clock.advance(6500);
  assert.equal(t2.client.state().role, 'holder');
  assert.equal(t2.client.state().epoch, 2);
  t2.activeSource().emit('open');
  await flushMicrotasks();

  t1.unfreeze();
  await flushMicrotasks();

  assert.equal(t1.client.state().role, 'follower');
  assert.equal(t1.client.state().epoch, 2);
  assert.equal(t1.lastSource().isClosed(), true);
  assert.equal(h.activeSources().length, 1);
  assert.deepEqual(t1.changes, [BROAD_SCOPE]);
});

test('stream loss relays disconnection and triggers catch-up on reconnect or handover on permanent close', async () => {
  const h = createHarness();
  const t1 = h.createTab('tab-1');
  const t2 = h.createTab('tab-2');
  t1.client.setAccount('login:alice');
  t1.client.start();
  await h.clock.advance(200);
  t1.activeSource().emit('open');
  await flushMicrotasks();

  t2.client.setAccount('login:alice');
  t2.client.start();
  await flushMicrotasks();
  assert.equal(t2.client.state().connected, true);

  t1.activeSource().emit('error');
  await flushMicrotasks();
  assert.equal(t1.client.state().connected, false);
  assert.equal(t2.client.state().connected, false);

  t1.activeSource().emit('open');
  await flushMicrotasks();
  assert.equal(t1.client.state().connected, true);
  assert.equal(t2.client.state().connected, true);
  assert.deepEqual(t1.changes, [BROAD_SCOPE]);
  assert.deepEqual(t2.changes, [BROAD_SCOPE]);

  t1.changes.length = 0;
  t2.changes.length = 0;
  t1.activeSource().readyState = 2;
  t1.activeSource().emit('error');
  await flushMicrotasks();

  assert.equal(t2.client.state().role, 'holder');
  assert.equal(t1.client.state().role, 'follower');
  assert.equal(h.activeSources().length, 1);

  t2.activeSource().emit('open');
  await flushMicrotasks();
  assert.deepEqual(t2.changes, [BROAD_SCOPE]);
  assert.deepEqual(t1.changes, [BROAD_SCOPE]);
});

test('initial stream error disables SSE without an infinite handover loop', async () => {
  const h = createHarness();
  const t1 = h.createTab('tab-1');
  const t2 = h.createTab('tab-2');
  t1.client.setAccount('login:alice');
  t1.client.start();
  await h.clock.advance(200);

  t2.client.setAccount('login:alice');
  t2.client.start();
  await flushMicrotasks();

  t1.activeSource().emit('error');
  await flushMicrotasks();

  assert.equal(t1.client.state().role, 'holder');
  assert.equal(t1.client.state().connected, false);
  assert.equal(t2.client.state().role, 'follower');
  assert.equal(t2.client.state().connected, false);
  assert.equal(h.allSources.length, 1);
});

test('missing or throwing BroadcastChannel or navigator.locks falls back cleanly to standalone per-tab streams', async () => {
  const h = createHarness();

  const noBc = h.createTab('no-bc', { createBroadcastChannel: undefined });
  noBc.client.setAccount('login:alice');
  assert.equal(noBc.client.start(), true);
  assert.equal(noBc.client.state().role, 'standalone');
  assert.equal(noBc.sources.length, 1);

  const throwingBc = h.createTab('throw-bc', {
    createBroadcastChannel: () => { throw new Error('SecurityError'); },
  });
  throwingBc.client.setAccount('login:alice');
  assert.equal(throwingBc.client.start(), true);
  assert.equal(throwingBc.client.state().role, 'standalone');
  assert.equal(throwingBc.client.state().sharedUnavailable, true);

  const noLocks = h.createTab('no-locks', { locks: null });
  noLocks.client.setAccount('login:alice');
  assert.equal(noLocks.client.start(), true);
  assert.equal(noLocks.client.state().role, 'standalone');

  const throwingLocks = h.createTab('throw-locks', {
    locks: { request: () => { throw new Error('SecurityError'); } },
  });
  throwingLocks.client.setAccount('login:alice');
  throwingLocks.client.start();
  await h.clock.advance(200);
  assert.equal(throwingLocks.client.state().role, 'standalone');
  assert.equal(throwingLocks.client.state().sharedUnavailable, true);

  const rejectingLocks = h.createTab('reject-locks', {
    locks: { request: () => Promise.reject(new Error('SecurityError')) },
  });
  rejectingLocks.client.setAccount('login:alice');
  rejectingLocks.client.start();
  await h.clock.advance(200);
  assert.equal(rejectingLocks.client.state().role, 'standalone');
  assert.equal(rejectingLocks.client.state().sharedUnavailable, true);
  rejectingLocks.activeSource().emit('open');
  assert.equal(rejectingLocks.client.state().connected, true);
});

test('two accounts in the same browser never share a stream, and unknown account never shares an anonymous channel', async () => {
  const h = createHarness();
  const alice1 = h.createTab('alice-1');
  const alice2 = h.createTab('alice-2');
  const bob1 = h.createTab('bob-1');
  const anon1 = h.createTab('anon-1');
  const anon2 = h.createTab('anon-2');

  anon1.client.start();
  anon2.client.start();
  await h.clock.advance(200);
  assert.equal(anon1.client.state().role, 'standalone');
  assert.equal(anon2.client.state().role, 'standalone');
  assert.deepEqual(h.hub.channelNames(), []);

  alice1.client.setAccount('login:alice');
  alice1.client.start();
  bob1.client.setAccount('login:bob');
  bob1.client.start();
  await h.clock.advance(200);

  assert.equal(alice1.client.state().role, 'holder');
  assert.equal(bob1.client.state().role, 'holder');
  alice1.activeSource().emit('open');
  bob1.activeSource().emit('open');
  await flushMicrotasks();

  alice2.client.setAccount('login:alice');
  alice2.client.start();
  await flushMicrotasks();
  assert.equal(alice2.client.state().role, 'follower');

  anon1.client.setAccount('login:alice');
  await flushMicrotasks();
  assert.equal(anon1.client.state().role, 'follower');
  assert.equal(anon1.lastSource().isClosed(), true);

  alice1.activeSource().emit('odea.change', {
    data: JSON.stringify({ type: 'message.created', payload: { thread_id: 11 } }),
  });
  await flushMicrotasks();

  assert.equal(alice1.changes.length, 1);
  assert.equal(alice2.changes.length, 1);
  assert.equal(anon1.changes.length, 1);
  assert.equal(bob1.changes.length, 0);

  alice1.client.setAccount('login:bob');
  await flushMicrotasks();

  assert.equal(alice1.client.state().role, 'follower');
  assert.equal(alice1.client.state().accountKey, 'login:bob');
  const newAliceHolder = [alice2, anon1].find((t) => t.client.state().role === 'holder');
  assert.ok(newAliceHolder);

  bob1.activeSource().emit('odea.change', {
    data: JSON.stringify({ type: 'message.created', payload: { thread_id: 99 } }),
  });
  await flushMicrotasks();
  assert.equal(alice1.changes[alice1.changes.length - 1].thread, 99);
  assert.equal(alice2.changes.length, 1);
});

test('sign-out stops every tab on that account immediately without affecting other accounts', async () => {
  const h = createHarness();
  const alice1 = h.createTab('alice-1');
  const alice2 = h.createTab('alice-2');
  const alice3 = h.createTab('alice-3');
  const bob1 = h.createTab('bob-1');

  alice1.client.setAccount('login:alice');
  alice1.client.start();
  bob1.client.setAccount('login:bob');
  bob1.client.start();
  await h.clock.advance(200);
  alice1.activeSource().emit('open');
  bob1.activeSource().emit('open');
  await flushMicrotasks();

  alice2.client.setAccount('login:alice');
  alice2.client.start();
  alice3.client.setAccount('login:alice');
  alice3.client.start();
  await flushMicrotasks();

  alice2.client.signOut();
  await flushMicrotasks();

  for (const t of [alice1, alice2, alice3]) {
    assert.equal(t.client.state().role, 'stopped', t.tabId);
    assert.equal(t.client.state().connected, false, t.tabId);
    assert.equal(t.client.state().accountKey, null, t.tabId);
    assert.equal(t.activeSource(), null, t.tabId);
  }
  assert.equal(alice1.remoteSignOuts(), 1);
  assert.equal(alice3.remoteSignOuts(), 1);
  assert.equal(alice2.remoteSignOuts(), 0);

  assert.equal(bob1.client.state().role, 'holder');
  assert.equal(bob1.client.state().connected, true);
  assert.equal(bob1.remoteSignOuts(), 0);
  assert.equal(h.activeSources().length, 1);
});

test('a solo tab whose stream closes permanently recovers after recoveryDelayMs and catches up', async () => {
  const h = createHarness();
  const solo = h.createTab('solo-1');
  solo.client.setAccount('login:alice');
  solo.client.start();
  await h.clock.advance(200);
  assert.equal(solo.client.state().role, 'holder');
  solo.activeSource().emit('open');
  await flushMicrotasks();

  solo.activeSource().readyState = 2;
  solo.activeSource().emit('error');
  await flushMicrotasks();
  assert.equal(solo.client.state().role, 'electing');
  assert.equal(h.activeSources().length, 0);

  await h.clock.advance(600);
  assert.equal(solo.client.state().role, 'holder');
  assert.equal(solo.client.state().epoch, 2);
  assert.equal(h.activeSources().length, 1);

  solo.activeSource().emit('open');
  await flushMicrotasks();
  assert.deepEqual(solo.changes, [BROAD_SCOPE]);
});

test('holder sign-out stops followers even if lock release wakes a follower before signout arrives', async () => {
  const h = createHarness();
  const t1 = h.createTab('tab-1');
  const t2 = h.createTab('tab-2');
  t1.client.setAccount('login:alice');
  t1.client.start();
  await h.clock.advance(200);
  t1.activeSource().emit('open');
  await flushMicrotasks();

  t2.client.setAccount('login:alice');
  t2.client.start();
  await flushMicrotasks();

  t2.freeze(false);
  t1.client.signOut();
  await flushMicrotasks();
  assert.equal(t2.client.state().role, 'holder');

  t2.unfreeze();
  await flushMicrotasks();
  assert.equal(t2.client.state().role, 'stopped');
  assert.equal(t2.client.state().connected, false);
  assert.equal(t2.remoteSignOuts(), 1);
  assert.equal(h.activeSources().length, 0);
});

test('a waking frozen follower probes the healthy holder via start() and late liveness timer without evicting it', async () => {
  const h = createHarness();
  const t1 = h.createTab('tab-1');
  const t2 = h.createTab('tab-2');
  const t3 = h.createTab('tab-3');
  t1.client.setAccount('login:alice');
  t1.client.start();
  await h.clock.advance(200);
  t1.activeSource().emit('open');
  await flushMicrotasks();

  t2.client.setAccount('login:alice');
  t2.client.start();
  t3.client.setAccount('login:alice');
  t3.client.start();
  await flushMicrotasks();
  assert.equal(t2.client.state().role, 'follower');
  assert.equal(t3.client.state().role, 'follower');

  t2.freeze(true);
  t3.freeze(true);
  await h.clock.advance(7000);
  assert.equal(t1.client.state().role, 'holder');
  assert.equal(t1.client.state().epoch, 1);

  t2.unfreeze();
  await flushMicrotasks();
  await h.clock.advance(300);
  assert.equal(t1.client.state().role, 'holder');
  assert.equal(t1.client.state().epoch, 1);
  assert.equal(t2.client.state().role, 'follower');
  assert.equal(t2.client.state().epoch, 1);
  assert.equal(t2.sources.length, 0);
  assert.equal(h.allSources.length, 1);

  t3.unfreeze();
  t3.client.start();
  await flushMicrotasks();
  await h.clock.advance(300);
  assert.equal(t1.client.state().role, 'holder');
  assert.equal(t1.client.state().epoch, 1);
  assert.equal(t3.client.state().role, 'follower');
  assert.equal(t3.client.state().epoch, 1);
  assert.equal(t3.sources.length, 0);
  assert.equal(h.allSources.length, 1);
});

test('a waking frozen holder stepping down on a higher-epoch heartbeat or change dispatches a catch-up reread', async () => {
  const h = createHarness();
  const t1 = h.createTab('tab-1');
  const t2 = h.createTab('tab-2');
  t1.client.setAccount('login:alice');
  t1.client.start();
  await h.clock.advance(200);
  t1.activeSource().emit('open');
  await flushMicrotasks();

  t2.client.setAccount('login:alice');
  t2.client.start();
  await flushMicrotasks();

  t1.freeze(true);
  await h.clock.advance(6300);
  assert.equal(t2.client.state().role, 'holder');
  assert.equal(t2.client.state().epoch, 2);
  t2.activeSource().emit('open');
  await flushMicrotasks();

  t1.freeze(false);
  await h.clock.advance(2100);
  t1.unfreeze();
  await flushMicrotasks();

  assert.equal(t1.client.state().role, 'follower');
  assert.equal(t1.client.state().epoch, 2);
  assert.equal(t1.lastSource().isClosed(), true);
  assert.equal(h.activeSources().length, 1);
  assert.deepEqual(t1.changes, [BROAD_SCOPE]);

  const h2 = createHarness();
  const a = h2.createTab('tab-a');
  const b = h2.createTab('tab-b');
  a.client.setAccount('login:alice');
  a.client.start();
  await h2.clock.advance(200);
  a.activeSource().emit('open');
  await flushMicrotasks();
  b.client.setAccount('login:alice');
  b.client.start();
  await flushMicrotasks();

  a.freeze(true);
  await h2.clock.advance(6300);
  b.activeSource().emit('open');
  await flushMicrotasks();

  a.freeze(false);
  b.activeSource().emit('odea.change', {
    data: JSON.stringify({ type: 'message.created', payload: { thread_id: 77 } }),
  });
  a.unfreeze();
  await flushMicrotasks();

  assert.equal(a.client.state().role, 'follower');
  assert.equal(a.client.state().epoch, 2);
  assert.equal(a.lastSource().isClosed(), true);
  assert.equal(a.changes.length, 2);
  assert.deepEqual(a.changes[0], BROAD_SCOPE);
  assert.equal(a.changes[1].thread, 77);
});

test('a holder releases its stream and Web Lock before broadcasting resign so an electing tab claims the lock immediately', async () => {
  const clock = createFakeClock();
  const locks = createFakeLockManager();
  const channels = new Set();
  let esClosedAtResign = null;
  let heldAtResignDelivery = null;

  function openAsyncChannel(name) {
    const listeners = new Set();
    let closed = false;
    const ch = {
      name,
      postMessage(message) {
        if (closed) return;
        const cloned = structuredClone(message);
        if (cloned.kind === 'resign') {
          esClosedAtResign = !holderClient.state().activeStream;
        }
        flushMicrotasks(3).then(() => {
          for (const peer of [...channels]) {
            if (peer === ch || peer.isClosed()) continue;
            if (cloned.kind === 'resign') heldAtResignDelivery = locks.heldNames();
            peer.deliver(cloned);
          }
        });
      },
      deliver(payload) {
        if (closed) return;
        for (const fn of [...listeners]) fn({ data: payload });
      },
      addEventListener(type, fn) { if (type === 'message') listeners.add(fn); },
      removeEventListener(type, fn) { if (type === 'message') listeners.delete(fn); },
      close() { closed = true; channels.delete(ch); listeners.clear(); },
      isClosed: () => closed,
    };
    channels.add(ch);
    return ch;
  }

  const holderClient = createSharedSseClient({
    tabId: 'tab-1',
    createEventSource: (url) => createFakeEventSource(url),
    createBroadcastChannel: openAsyncChannel,
    locks,
    now: clock.now,
    setTimer: clock.setTimer,
    clearTimer: clock.clearTimer,
  });
  const electingClient = createSharedSseClient({
    tabId: 'tab-2',
    createEventSource: (url) => createFakeEventSource(url),
    createBroadcastChannel: openAsyncChannel,
    locks,
    now: clock.now,
    setTimer: clock.setTimer,
    clearTimer: clock.clearTimer,
  });

  holderClient.setAccount('login:alice');
  holderClient.start();
  await clock.advance(200);
  assert.equal(holderClient.state().role, 'holder');

  electingClient.setAccount('login:alice');
  electingClient.start();
  assert.equal(electingClient.state().role, 'electing');

  holderClient.stop();
  await flushMicrotasks();

  assert.equal(esClosedAtResign, true);
  assert.deepEqual(heldAtResignDelivery, []);
  assert.equal(electingClient.state().role, 'holder');
});
