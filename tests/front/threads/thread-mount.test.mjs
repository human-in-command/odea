import test from 'node:test';
import assert from 'node:assert/strict';

const { shouldReloadMountedThread } = await import(
  new URL('../../../web/js/threads/thread-mount-pure.js', import.meta.url));

const live = { mountedTid: '10', prevView: 'threads', prevThreadId: 10, nextThreadId: 10 };

test('a same-thread anchor jump or documents layer keeps the mounted thread (no reload)', () => {
  assert.equal(shouldReloadMountedThread(live), false);
  assert.equal(shouldReloadMountedThread({ ...live, mountedTid: 10 }), false);
});

test('returning from another view to the same thread reloads it, even when the DOM still shows it', () => {
  assert.equal(shouldReloadMountedThread({ ...live, prevView: 'reseau', prevThreadId: null }), true);
  assert.equal(shouldReloadMountedThread({ ...live, prevView: 'reseau', prevThreadId: 10 }), true);
});

test('desktop auto-open of the first thread after the list route reloads it (prev thread was null)', () => {
  assert.equal(shouldReloadMountedThread({ mountedTid: '10', prevView: 'threads', prevThreadId: null, nextThreadId: 10 }), true);
});

test('switching to another thread reloads it', () => {
  assert.equal(shouldReloadMountedThread({ ...live, nextThreadId: 11 }), true);
  assert.equal(shouldReloadMountedThread({ ...live, prevThreadId: 9, nextThreadId: 10 }), true);
});

test('the mounted DOM must show the next thread: a cleared or other mount reloads', () => {
  assert.equal(shouldReloadMountedThread({ ...live, mountedTid: undefined }), true);
  assert.equal(shouldReloadMountedThread({ ...live, mountedTid: null }), true);
  assert.equal(shouldReloadMountedThread({ ...live, mountedTid: '11' }), true);
  assert.equal(shouldReloadMountedThread({ ...live, mountedTid: '' }), true);
});

test('no open thread never keeps a mount', () => {
  assert.equal(shouldReloadMountedThread({ mountedTid: '10', prevView: 'threads', prevThreadId: 10, nextThreadId: null }), true);
});

test('an unknown previous route (no context) always reloads', () => {
  assert.equal(shouldReloadMountedThread({ mountedTid: '10', prevView: null, prevThreadId: null, nextThreadId: 10 }), true);
  assert.equal(shouldReloadMountedThread({ mountedTid: '10', prevView: undefined, prevThreadId: undefined, nextThreadId: 10 }), true);
});
