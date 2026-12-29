
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';
import { installFakeDom } from './network-test-helpers.mjs';

installFakeDom();
const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const { keepPlaces, sceneWindow } = await import(STATIC + 'js/network/network-view-state.ts');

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

test('sceneWindow falls back to s.in_turn when activity is not loaded yet', () => {
  const w = {
    since: new Date(Date.now() - 36e5).toISOString(),
    bucket_min: 30,
    buckets: 2,
    sessions: [
      { session_id: 101, code: 'busy', state: 'active', in_turn: true },
      { session_id: 102, code: 'idle', state: 'active', in_turn: false },
    ],
    threads: [{ id: 2, state: 'closed', sessions: [{ code: 'busy' }, { code: 'idle' }] }],
  };
  keepPlaces(true, false);
  assert.deepEqual(sceneWindow(w).sessions.map((s) => s.code), ['busy']);
});
