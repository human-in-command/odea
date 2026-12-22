// Pure unit tests: the thread window (#721) — its address parameter (`?frame=window`), the
// navigation that keeps it, and where a clicked link opens (paths-pure.js; neither DOM nor network).
//
// COMMAND (from the repository root):
//   node --test tests/front/threads/thread-window.test.mjs

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const P = await import(fileURLToPath(new URL('../../../web/js/core/paths-pure.js', import.meta.url)));

test('the frame is read from the query string: only frame=window frames a page', () => {
  assert.equal(P.isWindowFrame('?frame=window'), true);
  assert.equal(P.isWindowFrame('frame=window'), true);
  assert.equal(P.isWindowFrame('?x=1&frame=window'), true);
  for (const s of ['', null, undefined, '?', '?frame=', '?frame=main', '?frame=windows', '?Frame=window', '?window=frame']) {
    assert.equal(P.isWindowFrame(s), false, JSON.stringify(s));
  }
});

test('windowedPath adds the frame and keeps the other parameters and the fragment', () => {
  assert.equal(P.windowedPath('/threads/118'), '/threads/118?frame=window');
  assert.equal(P.windowedPath('/threads/118#m4567'), '/threads/118?frame=window#m4567');
  assert.equal(P.windowedPath('/threads/118?a=1'), '/threads/118?a=1&frame=window');
  assert.equal(P.windowedPath('/threads/118?frame=window'), '/threads/118?frame=window');
  assert.equal(P.isWindowFrame(new URL(P.windowedPath('/threads/9'), 'http://localhost').search), true);
});

test('threadIdOf reads the thread of a thread path only', () => {
  assert.equal(P.threadIdOf('/threads/118'), '118');
  assert.equal(P.threadIdOf('/threads/118/doc/d3'), '118');
  assert.equal(P.threadIdOf('/threads/118#m4'), '118');
  assert.equal(P.threadIdOf('/threads/118?frame=window'), '118');
  for (const s of ['/threads', '/threads/', '/threadsx/1', '/threads/abc', '/', '', null, undefined]) {
    assert.equal(P.threadIdOf(s), null, JSON.stringify(s));
  }
});

test('navigation inside a thread window stays framed only when it goes to the same thread', () => {
  assert.equal(P.keepWindowFrame('/threads/118', '?frame=window', '/threads/118/doc/d3'), '/threads/118/doc/d3?frame=window');
  assert.equal(P.keepWindowFrame('/threads/118', '?frame=window', '/threads/118#m9'), '/threads/118?frame=window#m9');
  assert.equal(P.keepWindowFrame('/threads/118', '?frame=window', '/threads/9'), '/threads/9');
  assert.equal(P.keepWindowFrame('/threads/118', '?frame=window', '/documents'), '/documents');
  assert.equal(P.keepWindowFrame('/threads/118', '', '/threads/118'), '/threads/118');
  assert.equal(P.keepWindowFrame('/threads/118', '?x=1', '/threads/118'), '/threads/118');
});

test('outside a thread window every link opens on the page', () => {
  assert.equal(P.linkOpensIn('/threads/9', '/threads/118', ''), 'page');
  assert.equal(P.linkOpensIn('/documents', '/threads/118', ''), 'page');
});

test('inside a thread window a link to the same thread stays on the page', () => {
  assert.equal(P.linkOpensIn('/threads/118', '/threads/118', '?frame=window'), 'page');
  assert.equal(P.linkOpensIn('/threads/118#m4', '/threads/118', '?frame=window'), 'page');
  assert.equal(P.linkOpensIn('/threads/118/doc/d3', '/threads/118', '?frame=window'), 'page');
});

test('inside a thread window a link to another screen or another thread opens in a tab', () => {
  assert.equal(P.linkOpensIn('/threads/9', '/threads/118', '?frame=window'), 'tab');
  assert.equal(P.linkOpensIn('/documents', '/threads/118', '?frame=window'), 'tab');
  assert.equal(P.linkOpensIn('/threads', '/threads/118', '?frame=window'), 'tab');
});
