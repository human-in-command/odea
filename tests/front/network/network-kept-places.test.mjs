// keepPlaces(…, ended) (network-view-state.js): the forest keeps every session of the period in
// the scene, the ended ones and those of closed threads included.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';
import { installFakeDom } from './network-test-helpers.mjs';

installFakeDom();
const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const { keepPlaces, sceneWindow } = await import(STATIC + 'js/network/network-view-state.js');

test('ended sessions and those of closed threads stay only when the rendering keeps them', () => {
  const window = () => ({ since: new Date(Date.now() - 36e5).toISOString(), bucket_min: 30, buckets: 2,
    sessions: [{ code: 'live', state: 'active' }, { code: 'done', state: 'ended' }, { code: 'shut', state: 'active' }],
    threads: [{ id: 1, state: 'closed', sessions: [{ code: 'shut' }] }] });
  const codes = () => sceneWindow(window()).sessions.map((s) => s.code).sort();
  keepPlaces(true);
  assert.deepEqual(codes(), ['live']);
  keepPlaces(true, true);
  assert.deepEqual(codes(), ['done', 'live', 'shut']);
});
