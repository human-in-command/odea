// a step of the time bar in the City and the Forest (network-step-pure.js): when the scene can
// be kept as built, and what a step changes in it.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { canStep, stepValues } from '../../../web/js/network/network-step-pure.js';

const ov = {}, ready = { built: ov, ov, cut: 3, city: true, dragging: false };

test('a step keeps the scene only between two instants of the replay of one read', () => {
  assert.equal(canStep(ready), true);
  assert.equal(canStep({ ...ready, cut: 0 }), true);
  assert.equal(canStep({ ...ready, built: null }), false, 'entering the replay rebuilds');
  assert.equal(canStep({ ...ready, cut: null }), false, 'and so does going back to live');
  assert.equal(canStep({ ...ready, ov: {} }), false, 'a new read');
  assert.equal(canStep({ ...ready, city: false }), false);
  assert.equal(canStep({ ...ready, dragging: true }), false);
});

test('a step updates the work of the sessions, the heat of threads and of their lines', () => {
  const half = 30 * 60 * 1000, now = 10 * half;
  const sessions = [{ work_half_hours: [1800, 0, 0, 0], started_at: new Date(0).toISOString() }];
  const threads = [{ id: 1 }], links = [{ series: [1] }, { series: null, __temp: 7 }];
  const heat = { thread: () => 2, live: () => 3, series: () => 4 };
  stepValues({ sessions, threads, links }, now, now, heat);
  const busy = sessions[0].__then;
  assert.deepEqual(threads[0], { id: 1, __temp: 2, __viv: 3 });
  assert.deepEqual(links.map((l) => l.__temp), [4, 7]);
  stepValues({ sessions, threads, links }, now - 3 * half, now, heat);
  assert.notDeepEqual(sessions[0].__then, busy, 'the height follows the instant shown');
});
