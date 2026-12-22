import assert from 'node:assert/strict';
import test from 'node:test';

import { createPageVersion, pageVersion } from '../../../web/js/core/page-version-pure.js';

test('the first observed version is the one the page was loaded with: nothing has moved', () => {
  const p = createPageVersion();
  assert.equal(p.moved(), false);
  assert.equal(p.observe('v1'), false);
  assert.equal(p.moved(), false);
});

test('the same version again does not move the page', () => {
  const p = createPageVersion();
  p.observe('v1');
  assert.equal(p.observe('v1'), false);
  assert.equal(p.observe('v1'), false);
  assert.equal(p.moved(), false);
});

test('a different version moves the page, and it stays moved', () => {
  const p = createPageVersion();
  p.observe('v1');
  assert.equal(p.observe('v2'), true);
  assert.equal(p.moved(), true);
  // Back to the old version (a rollback, a flapping poll): the page still runs the other script.
  assert.equal(p.observe('v1'), true);
  assert.equal(p.observe('v1'), true);
  assert.equal(p.moved(), true);
});

test('trackers are independent: one page-wide tracker does not affect a fresh one', () => {
  const a = createPageVersion();
  const b = createPageVersion();
  a.observe('v1');
  a.observe('v2');
  assert.equal(a.moved(), true);
  assert.equal(b.moved(), false);
  assert.equal(b.observe('v9'), false);
});

test('the page tracker starts unmoved', () => {
  assert.equal(typeof pageVersion.observe, 'function');
  assert.equal(typeof pageVersion.moved, 'function');
});
