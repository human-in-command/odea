import test from 'node:test';
import assert from 'node:assert/strict';
import { VIEW_LIGHTS } from '../../../web/js/network/network-palette-pure.ts';
import { viewFinish } from '../../../web/js/network/network-view-finish-pure.ts';

test('without tokens the view keeps its finish and lights', () => {
  const plain = viewFinish(() => '', false);
  for (const key of ['rough', 'metal', 'env', 'glow', 'trackWidth', 'groundFill', 'groundRim', 'plateLine']) assert.equal(plain[key], 1, key);
  assert.equal(plain.towerEdgeMix, 0);
  assert.equal(plain.towerShadeMix, 0);
  assert.equal(plain.cross, '');
  assert.deepEqual(plain.lights, VIEW_LIGHTS.dark);
  assert.deepEqual(viewFinish(() => '', true).lights, VIEW_LIGHTS.light);
});

test('unreadable and out of range values are refused or clamped', () => {
  const read = (name) => ({ '--view-track-width': '9', '--view-finish-glow': 'bright', '--view-tower-edge-mix': '-1' })[name] || '';
  const finish = viewFinish(read, false);
  assert.equal(finish.trackWidth, 2);
  assert.equal(finish.glow, 1);
  assert.equal(finish.towerEdgeMix, 0);
});
