import test from 'node:test';
import assert from 'node:assert/strict';
import { createSceneSplit } from '../../../web/js/network/network-scene-split-pure.ts';

function rig() {
  const tasks = [], drawn = [];
  const split = createSceneSplit(() => new Promise((done) => tasks.push(done)));
  const run = async () => { for (const done of tasks.splice(0)) done(); await new Promise((r) => setImmediate(r)); };
  return { split, drawn, run, draw: (scene, value) => drawn.push([scene, value]) };
}

test('a split scene is drawn once, in a later task, with the latest data', async () => {
  const { split, drawn, run, draw } = rig();
  assert.equal(split.split('scene', 'first', draw), true);
  assert.equal(split.holds('scene', 'second'), true);
  assert.deepEqual(drawn, []);
  await run();
  assert.deepEqual(drawn, [['scene', 'second']]);
  assert.equal(split.holds('scene', 'third'), false);
});

test('a replaced scene is not held, and only the newest one is drawn', async () => {
  const { split, drawn, run, draw } = rig();
  split.split('old', 1, draw);
  assert.equal(split.holds('new', 2), false);
  assert.equal(split.holds(null, 2), false);
  split.split('new', 2, draw);
  await run();
  assert.deepEqual(drawn, [['new', 2]]);
});

test('without a way to yield the scene is drawn at once by the caller', () => {
  const split = createSceneSplit(() => null);
  assert.equal(split.split('scene', 1, () => assert.fail()), false);
  assert.equal(split.holds('scene', 2), false);
});
