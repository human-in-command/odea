import assert from 'node:assert/strict';
import test from 'node:test';
import { advanceOpening, backgroundRun, bandFloor, bandPasses, bandPulse, crowdedSeconds, opened, OPENING_S, retarget, settled, step }
  from '../../../web/js/network/network-circuit-motion-pure.ts';
import { sessionSign, signFactsOf } from '../../../web/js/network/network-signs-pure.ts';

const block = 7, pause = 4, o = { block, pause };
const run = (m, seconds, rate = 1000) => { for (let i = 0; i < Math.round(seconds * 20); i++) step(m, 0.05, { rate, block }); return m; };

test('the band passes as often as the tokens say, whatever the height', () => {
  assert.equal(bandPasses(0), 3);
  assert.equal(bandPasses(1000), 14);
  assert.equal(bandPasses(100000), 48);
  const low = run(settled('working', 14, block), 3), high = run(settled('working', 210, block), 3);
  assert.equal(low.run, high.run);
});

test('warm to cold: a flash, then glass of the same height', () => {
  const m = settled('warm', 105, block);
  retarget(m, 'cold', 105, o);
  run(m, 0.3);
  assert.ok(m.flash > 0.9 && !m.glass);
  run(m, 0.5);
  assert.deepEqual([m.glass, m.flash, m.at, m.turn], [true, 0, 105, null]);
});

test('too many at once: glass without the flash', () => {
  const m = settled('warm', 105, block);
  retarget(m, 'cold', 105, { ...o, flash: false });
  assert.deepEqual([m.glass, m.flash, m.turn], [true, 0, null]);
  assert.equal(crowdedSeconds([1000, 1200, 1300, 1400, 1500], 1600).size, 0);
  assert.deepEqual([...crowdedSeconds([1000, 1100, 1200, 1300, 1400, 1500, 2000], 2000)], [1]);
  assert.equal(crowdedSeconds([1000, 1100, 1200, 1300, 1400, 1500], 60_000).size, 0);
});

test('cold to working: the reverse, then the bands start', () => {
  const m = settled('cold', 70, block);
  retarget(m, 'working', 70, o);
  run(m, 0.3);
  assert.deepEqual([m.run, bandFloor(m, o)], [0, -9]);
  run(m, 1);
  assert.ok(!m.glass && m.run > 0 && bandFloor(m, o) >= 0);
});

test('a note begins where the band is, goes down and whitens the bottom floor', () => {
  const m = settled('working', 70, block);
  m.run = 0.25;
  const floor = bandFloor(m, o);
  retarget(m, 'note', 70, o);
  assert.ok(Math.abs(bandFloor(m, o) - floor) < 0.01);
  run(m, 1);
  assert.ok(bandFloor(m, o) < floor && m.white > 0 && m.white < 1 && m.at === 70);
  run(m, 3);
  assert.ok(m.white > 0.999);
});

test('note there: down to one block, then plain glass without stripes', () => {
  const m = settled('note', 105, block);
  retarget(m, 'hibernated', 105, o);
  run(m, 1.3);
  assert.ok(m.at < 105 && m.at > block && !m.glass);
  run(m, 2.5);
  assert.deepEqual([m.at, m.glass, m.white, m.phase], [block, true, 0, null]);
  assert.equal('stripe' in m, false);
  const still = settled('hibernated', 105, block);
  assert.deepEqual([still.at, still.glass], [block, true]);
  assert.equal('stripe' in still, false);
});

test('note, rest, then hibernation: the white of the bottom floor fades, it does not cut', () => {
  const m = run(settled('working', 105, block), 0.1);
  retarget(m, 'note', 105, o);
  run(m, 4);
  retarget(m, 'warm', 105, o);
  run(m, 0.2);
  assert.ok(m.white > 0.6 && m.white < 0.8, `${m.white}`);
  retarget(m, 'hibernated', 105, o);
  run(m, 0.2);
  assert.ok(m.white > 0.3 && m.white < 0.5 && m.phase === 'down', `${m.white}`);
  run(m, 0.5);
  assert.equal(m.white, 0);
});

test('waking: the reverse of the glass, the tower grows back in about two seconds', () => {
  const m = settled('hibernated', 105, block);
  retarget(m, 'working', 105, o);
  run(m, 0.5);
  assert.ok(m.at > block && m.at < 105 && !('stripe' in m));
  run(m, 2);
  assert.ok(!m.glass && m.at === 105 && m.phase === null);
});

test('interrupted on its way down or to glass, a tower goes on from where it is', () => {
  const down = settled('note', 105, block);
  retarget(down, 'hibernated', 105, o);
  run(down, 1.2);
  const height = down.at;
  retarget(down, 'working', 105, o);
  step(down, 0.05, { rate: 1000, block });
  assert.ok(Math.abs(down.at - height) < 2);
  run(down, 3);
  assert.deepEqual([down.sign, down.at, down.glass], ['working', 105, false]);

  const turning = settled('warm', 105, block);
  retarget(turning, 'cold', 105, o);
  run(turning, 0.55);
  const light = turning.flash;
  retarget(turning, 'working', 105, o);
  step(turning, 0.001, { rate: 0, block });
  assert.ok(Math.abs(turning.flash - light) < 0.02);
  run(turning, 1);
  assert.equal(turning.glass, false);
});

test('a handoff asked of a session not at work yet changes nothing', () => {
  const served = { state: 'active', handoff: { state: 'handoff_note' }, metrics: null };
  assert.equal(sessionSign(signFactsOf(served, false), 60, 0), 'warm');
  assert.equal(sessionSign(signFactsOf(served, true), 60, 0), 'note');
  assert.equal(sessionSign(signFactsOf({ state: 'active' }, true), 60, 0), 'working');
});

test('the opening raises the nearest first and is over in three seconds', () => {
  assert.equal(opened(0, 0), 0);
  assert.ok(opened(1, 0) > opened(1, 1));
  assert.equal(opened(OPENING_S, 1), 1);
  assert.ok(OPENING_S <= 3);
});

test('the opening advances by real elapsed time even across slow frames', () => {
  let opening = 0;
  for (let i = 0; i < 4; i++) opening = advanceOpening(opening, 0.6);
  assert.ok(Math.abs(opening - 2.4) < 1e-9);
  assert.equal(advanceOpening(opening, 0.6), null);
  assert.equal(advanceOpening(null, 0.5), null);
});

test('a still band stands inside a floor, never on the edge between two', () => {
  const m = settled('working', 70, 7);
  assert.equal(bandFloor(m, { block: 7, pause: 3, still: true }) % 1, 0.5);
});

test('background task climbs to the stoppedAt floor, pulses slowly on a resting tower, and stays still with reduced motion', () => {
  const stoppedAt = '2026-12-24T11:55:00Z';
  const ref = settled('background', 70, block, stoppedAt);
  const expectedFloor = bandFloor(ref, o);

  const m1 = settled('working', 70, block);
  m1.run = 0.05;
  const m2 = settled('working', 70, block);
  m2.run = 0.85;
  retarget(m1, 'background', 70, { ...o, stoppedAt });
  retarget(m2, 'background', 70, { ...o, stoppedAt });
  assert.equal(m1.glass, false);
  assert.equal(bandFloor(m1, { ...o, still: true }), expectedFloor);

  run(m1, 5);
  run(m2, 5);
  assert.equal(m1.aim, null);
  assert.equal(m2.aim, null);
  assert.equal(bandFloor(m1, o), expectedFloor);
  assert.equal(bandFloor(m2, o), expectedFloor);

  run(m1, 3);
  assert.equal(bandFloor(m1, o), expectedFloor);
  assert.equal(bandFloor(m2, o), expectedFloor);

  const p0 = bandPulse(m1);
  run(m1, 2);
  const p2 = bandPulse(m1);
  assert.ok(p0 !== p2 && p2 >= 0.24 && p0 <= 0.91, `pulses slowly between ${p0} and ${p2}`);
  run(m1, 2);
  assert.ok(Math.abs(bandPulse(m1) - p0) < 0.02, 'returns to same phase after 4s');
  assert.equal(bandPulse(m1, { still: true }), 0.65);

  const b = settled('background', 70, block, stoppedAt);
  assert.equal(bandFloor(b, o), expectedFloor);
  assert.equal(bandFloor(b, { ...o, still: true }), expectedFloor);
  assert.equal(backgroundRun(null), 0.5);

  retarget(b, 'warm', 70, o);
  assert.deepEqual([bandFloor(b, o), bandPulse(b)], [-9, 0]);
  retarget(b, 'background', 70, { ...o, stoppedAt });
  assert.equal(bandFloor(b, o), expectedFloor);
  retarget(b, 'hibernated', 70, o);
  assert.equal(bandPulse(b), 0);
});
