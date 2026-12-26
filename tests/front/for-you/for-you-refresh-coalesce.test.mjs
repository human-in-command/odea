import test from 'node:test';
import assert from 'node:assert/strict';
import { createForYouRefreshCoalescer } from '../../../web/js/for-you/for-you-refresh-pure.js';

function harness({ initialHidden = false, minGapMs = 5000 } = {}) {
  let hidden = initialHidden;
  let nowMs = 1000;
  let calls = [];
  let timers = [];
  let resolvers = [];

  const coalescer = createForYouRefreshCoalescer({
    hidden: () => hidden,
    now: () => nowMs,
    minGapMs,
    setTimer: (fn, ms) => {
      const id = { fn, at: nowMs + ms, cancelled: false };
      timers.push(id);
      return id;
    },
    clearTimer: (id) => {
      if (id && typeof id === 'object') id.cancelled = true;
    },
    run: (navigation, options, ready) => new Promise((resolve) => {
      calls.push({ navigation, options, ready, at: nowMs });
      resolvers.push(resolve);
    }),
  });

  const settleNext = async () => {
    const r = resolvers.shift();
    if (!r) return;
    r();
    await Promise.resolve();
    await Promise.resolve();
  };

  const advance = async (ms) => {
    nowMs += ms;
    const due = timers.filter((t) => !t.cancelled && t.at <= nowMs);
    timers = timers.filter((t) => !t.cancelled && t.at > nowMs);
    for (const t of due) t.fn();
    await Promise.resolve();
  };

  return {
    coalescer,
    calls,
    setHidden: (v) => { hidden = v; },
    setNow: (ms) => { nowMs = ms; },
    settleNext,
    advance,
  };
}

test('concurrent passive/navigation refreshes share one in-flight fetch', async () => {
  const h = harness();
  const p1 = h.coalescer.request(undefined, { delayMs: 20000 });
  const p2 = h.coalescer.request(true);
  const p3 = h.coalescer.request(undefined);

  assert.equal(h.calls.length, 1);
  assert.equal(h.coalescer.state().inFlight, true);
  assert.equal(h.coalescer.state().hasTrailing, false);

  await h.settleNext();
  await Promise.all([p1, p2, p3]);
  assert.equal(h.calls.length, 1);
  assert.equal(h.coalescer.state().inFlight, false);
});

test('mid-flight gesture refreshes coalesce into one immediate trailing fetch', async () => {
  const h = harness();
  const p1 = h.coalescer.request(undefined, { delayMs: 20000 });
  const p2 = h.coalescer.request('geste');
  const p3 = h.coalescer.request('geste');
  const p4 = h.coalescer.requestFromChange({ pourtoi: true, threads: true, sessions: false, network: false, thread: 7 });

  assert.equal(h.calls.length, 1);
  assert.equal(h.coalescer.state().hasTrailing, true);

  await h.settleNext();
  await p1;
  assert.equal(h.calls.length, 2, 'exactly one trailing fetch starts immediately');
  assert.equal(h.calls[1].navigation, 'geste');

  await h.settleNext();
  await Promise.all([p2, p3, p4]);
  assert.equal(h.calls.length, 2);
});

test('SSE stream signal right after navigation or resume shares lastStartedAt and waits for minGapMs', async () => {
  const h = harness({ minGapMs: 5000 });
  const p1 = h.coalescer.request(true);
  await h.settleNext();
  await p1;
  assert.equal(h.calls.length, 1);

  h.setNow(1050);
  h.coalescer.requestFromChange({ threads: true, pourtoi: true, sessions: false, network: false, thread: 1, stream: true });
  h.coalescer.requestFromChange({ threads: true, pourtoi: true, sessions: false, network: false, thread: 2, stream: true });
  assert.equal(h.calls.length, 1, 'SSE burst right after fetch is deferred');
  assert.equal(h.coalescer.state().hasStreamTimer, true);

  await h.advance(4949);
  assert.equal(h.calls.length, 1);
  await h.advance(1);
  assert.equal(h.calls.length, 2, 'coalesced SSE reread fires once gap elapses');
  await h.settleNext();
});

test('hidden view suppresses fetches and reset clears pending timers and trailing state', async () => {
  const h = harness({ initialHidden: true });
  await h.coalescer.request('geste');
  h.coalescer.requestFromChange({ threads: false, pourtoi: true, sessions: false, network: false, thread: null, stream: true });
  assert.equal(h.calls.length, 0);

  h.setHidden(false);
  const p1 = h.coalescer.request(undefined);
  const p2 = h.coalescer.request('geste');
  assert.equal(h.calls.length, 1);
  assert.equal(h.coalescer.state().hasTrailing, true);

  h.coalescer.reset();
  assert.equal(h.coalescer.state().inFlight, false);
  assert.equal(h.coalescer.state().hasTrailing, false);
  assert.equal(h.coalescer.state().lastStartedAt, null);

  await h.settleNext();
  await Promise.all([p1, p2]);
  assert.equal(h.calls.length, 1, 'reset cancels trailing fetch');
});
