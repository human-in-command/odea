import test from 'node:test';
import assert from 'node:assert/strict';

const {
  RECOVERY_STATES, LOADING_GRACE_MS, LOADING_DEADLINE_MS, LOST_DEADLINE_MS, createRecovery, noticeOf,
} = await import(new URL('../../../web/js/network/network-recovery-pure.js', import.meta.url));

function bench() {
  let now = 0;
  let id = 0;
  const armed = new Map();
  const seen = [];
  const recovery = createRecovery({
    setTimeout: (fn, ms) => { armed.set(++id, { fn, at: now + ms }); return id; },
    clearTimeout: (t) => armed.delete(t),
    onChange: (state) => seen.push(state),
  });
  const wait = (ms) => {
    now += ms;
    for (const [t, timer] of [...armed]) if (timer.at <= now && armed.delete(t)) timer.fn();
  };
  return { recovery, wait, seen, armed };
}

const shownNotices = (seen) => seen.filter((state) => noticeOf(state));

test('a normal opening never shows a notice', () => {
  const b = bench();
  b.recovery.send('load');
  b.wait(LOADING_GRACE_MS - 1);
  b.recovery.send('ready');
  b.wait(LOADING_DEADLINE_MS);
  assert.deepEqual(shownNotices(b.seen), []);
  assert.equal(b.recovery.state(), 'shown');
  assert.equal(b.armed.size, 0);
});

test('a slow library is announced, then offers a new try, and may still arrive', () => {
  const b = bench();
  b.recovery.send('load');
  b.wait(LOADING_GRACE_MS);
  assert.equal(b.recovery.state(), 'waiting');
  assert.deepEqual(noticeOf('waiting'), { title: null, lines: ['net.view_loading'], retry: false });
  b.wait(LOADING_DEADLINE_MS - LOADING_GRACE_MS);
  assert.equal(b.recovery.state(), 'late');
  assert.equal(noticeOf('late').retry, true);
  b.recovery.send('ready');
  assert.equal(b.recovery.state(), 'shown');
});

test('a failed library stays failed until a new try, which has its own deadline', () => {
  const b = bench();
  b.recovery.send('load');
  b.recovery.send('fail');
  b.wait(LOADING_DEADLINE_MS * 2);
  assert.equal(b.recovery.state(), 'failed');
  assert.equal(noticeOf('failed').retry, true);
  b.recovery.send('retry');
  assert.equal(b.recovery.state(), 'waiting');
  b.wait(LOADING_DEADLINE_MS);
  assert.equal(b.recovery.state(), 'late');
});

test('a lost context is said at once; restored, the notice goes', () => {
  const b = bench();
  b.recovery.send('lose');
  assert.equal(b.recovery.state(), 'lost');
  assert.equal(noticeOf('lost').retry, false);
  b.recovery.send('restore');
  assert.equal(b.recovery.state(), 'shown');
  b.wait(LOST_DEADLINE_MS);
  assert.equal(b.recovery.state(), 'shown');
});

test('a context that does not come back offers a new try', () => {
  const b = bench();
  b.recovery.send('lose');
  b.wait(LOST_DEADLINE_MS);
  assert.equal(b.recovery.state(), 'stuck');
  assert.equal(noticeOf('stuck').retry, true);
  b.recovery.send('retry');
  assert.equal(b.recovery.state(), 'shown');
});

test('a refusal of WebGL is tried again, and may be refused again', () => {
  const b = bench();
  b.recovery.send('refuse');
  assert.equal(noticeOf('refused').title, 'net.webgl_title');
  assert.equal(noticeOf('refused').retry, true);
  b.recovery.send('retry');
  assert.equal(b.recovery.state(), 'shown');
  b.recovery.send('refuse');
  assert.equal(b.recovery.state(), 'refused');
});

test('every state is closed and only the quiet ones have no notice', () => {
  assert.deepEqual(RECOVERY_STATES.filter((state) => !noticeOf(state)), ['shown', 'loading']);
});
