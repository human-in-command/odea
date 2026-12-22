// which names the city shows (network-labels-pure.js): from afar those who work or lead, from
// close every session and the active threads, and always what the pointer picks.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { CITY_CLOSE_PX, cityNamed, labelRankG5 } from '../../../web/js/network/network-labels-pure.js';

const far = CITY_CLOSE_PX - 1;

test('from afar only the sessions that work or lead are named, and no thread', () => {
  assert.equal(cityNamed({ radius: far }), false);
  assert.equal(cityNamed({ radius: far, working: true }), true);
  assert.equal(cityNamed({ radius: far, leads: true }), true);
  assert.equal(cityNamed({ radius: far, thread: true, active: true }), false);
});

test('from close every session is named, and the active threads', () => {
  assert.equal(cityNamed({ radius: CITY_CLOSE_PX }), true);
  assert.equal(cityNamed({ radius: CITY_CLOSE_PX, thread: true }), false);
  assert.equal(cityNamed({ radius: CITY_CLOSE_PX, thread: true, active: true }), true);
});

test('what the pointer picks is named from anywhere, and a lead comes before a worker', () => {
  assert.equal(cityNamed({ radius: far, thread: true, picked: true }), true);
  assert.ok(labelRankG5({ leads: true }) < labelRankG5({ working: true }));
  assert.ok(labelRankG5({ guard: true }) < labelRankG5({ leads: true }));
});
