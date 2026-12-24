import { test } from 'node:test';
import assert from 'node:assert/strict';
import { FEED_MS, forestNewWanted, sceneRests } from '../../../web/js/network/network-forest-rest-pure.js';

const SHOWN = { onNetwork: true, hidden: false, phone: false, forestRendering: true, enabled: true };

test('the new forest is wanted only while it is the shown rendering of the visible Network view', () => {
  assert.equal(forestNewWanted(SHOWN), true);
  assert.equal(forestNewWanted({ ...SHOWN, onNetwork: false }), false);
  assert.equal(forestNewWanted({ ...SHOWN, hidden: true }), false);
  assert.equal(forestNewWanted({ ...SHOWN, phone: true }), false);
  assert.equal(forestNewWanted({ ...SHOWN, forestRendering: false }), false);
  assert.equal(forestNewWanted({ ...SHOWN, enabled: false }), false);
});

test('the former scene rests whenever it is not seen or the new forest is wanted', () => {
  assert.equal(sceneRests({ onNetwork: true, hidden: false, forestNew: false }), false);
  assert.equal(sceneRests({ onNetwork: true, hidden: false, forestNew: true }), true);
  assert.equal(sceneRests({ onNetwork: false, hidden: false, forestNew: false }), true);
  assert.equal(sceneRests({ onNetwork: true, hidden: true, forestNew: false }), true);
});

test('the feed period is a fixed, positive number of milliseconds', () => {
  assert.ok(Number.isInteger(FEED_MS) && FEED_MS > 0);
});
