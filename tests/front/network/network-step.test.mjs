// a step of the time bar in the City and the Forest (network-step-pure.js): when the scene can
// be kept as built, and what a step changes in it.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { G5 } from '../../../web/js/network/network-g5-measures-pure.js';
import { barRests, canStep, stepHeights, stepValues } from '../../../web/js/network/network-step-pure.js';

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

test('the bar rests after a while and several images without a step', () => {
  assert.equal(barRests(10, 250), true);
  assert.equal(barRests(9, 2000), false, 'a few slow images are not a rest');
  assert.equal(barRests(60, 200), false);
});

test('while the bar moves a session takes its height and keeps its place', () => {
  const measures = { ...G5, hauteurMax: 100 };
  const session = { n: { sess: { then: 50 }, __g5: { x: 1, y: 0, z: 2 }, x: 1, y: 0, z: 2, fy: 0 },
    grp: { position: { y: 0 } } };
  const other = { n: { sess: null, fy: 0, y: 7 }, grp: { position: { y: 7 } } };
  stepHeights([session, other], (s) => s.then, measures);
  const low = session.n.y;
  assert.deepEqual([session.n.fy, session.n.__g5.y, session.grp.position.y], [low, low, low]);
  assert.deepEqual([session.n.x, session.n.z], [1, 2]);
  assert.equal(other.n.y, 7);
  stepHeights([session], () => 100, measures);
  assert.ok(session.n.y > low);
});
