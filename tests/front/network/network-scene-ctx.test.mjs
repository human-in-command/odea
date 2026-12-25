// Unit tests for the Network scene action context contract (network-graph.js).
//
// COMMAND (from repository root):
//   node --test tests/front/network/network-scene-ctx.test.mjs

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const { getSceneCtx, setSceneCtx } = await import(
  fileURLToPath(new URL('../../../web/js/network/network-graph.js', import.meta.url))
);

const noop = () => {};

test('sceneCtx throws when unset, missing an action, or set more than once', () => {
  assert.throws(() => getSceneCtx(), /not initialized/);
  assert.throws(() => setSceneCtx(/** @type {any} */ (null)), /required/);
  assert.throws(() => setSceneCtx(/** @type {any} */ ({
    loadNetwork: noop,
    renderNetwork: noop,
    hlRow: noop,
    openOvSheet: noop,
    openOvSessionSheet: noop,
  })), /missing doOpenDrawer/);

  const valid = {
    loadNetwork: async () => {},
    renderNetwork: noop,
    hlRow: noop,
    openOvSheet: noop,
    openOvSessionSheet: noop,
    doOpenDrawer: noop,
    noteRecentUnread: noop,
  };
  setSceneCtx(valid);
  assert.equal(getSceneCtx(), valid);
  assert.throws(() => setSceneCtx(valid), /already set/);
});
