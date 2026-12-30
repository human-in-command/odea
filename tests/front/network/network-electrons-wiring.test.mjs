import { test as nodeTest } from 'node:test';
import assert from 'node:assert/strict';
import { mountElectrons } from './network-electrons-wiring-helpers.mjs';
import { ELECTRONS } from '../../../web/js/network/network-electrons-pure.ts';

const S = await mountElectrons();
const { seat, message, receipt, read, frame } = S;
const TRIP = ELECTRONS.tripMs;

function test(name, fn) {
  return nodeTest(name, (t) => { S.reset(); seat('a'); return fn(t); });
}

test('a light settles on the round when the electron lands, and leaves at the receipt', () => {
  seat('b');
  read([message(101, 'a')]);
  assert.equal(frame(TRIP - 1).length, 0, 'still on its way');
  assert.equal(frame(1).length, 1);
  assert.equal(frame(3_600_000).length, 1, 'time does not deliver');
  read([], [receipt('b', 101)]);
  assert.equal(frame().length, 0);
});

test('a send queued behind another lands later: the light waits for its own electron', () => {
  seat('b');
  read([message(101, 'a'), message(102, 'a')], [receipt('b', 101)]);
  assert.equal(frame(TRIP).length, 0, 'the second is still on its way');
  assert.equal(frame(TRIP).length, 1, 'the second lands when the first arrived');
});

test('an electron that waited for its line lands a trip after it leaves', () => {
  seat('b');
  read();
  S.graph.links.delete('t88|s:a');
  read([message(101, 'a')]);
  frame(5000);
  seat('a');
  S.electrons.resumeElectrons();
  assert.equal(frame(TRIP - 1).length, 0);
  assert.equal(frame(1).length, 1);
});

test('a session of someone else, or ended, is not awaited', () => {
  seat('theirs', { is_mine: false });
  seat('over', { state: 'ended' });
  read([message(101, 'a')]);
  assert.equal(frame(TRIP).length, 0);
});

test('a session asleep is not awaited, and one that falls asleep lets go', () => {
  seat('asleep', { hibernated: true });
  seat('handed', { handoff: { state: 'hibernated' } });
  read([message(101, 'a')]);
  assert.equal(frame(TRIP).length, 0);
  const b = seat('b');
  read([message(102, 'a')]);
  assert.equal(frame(TRIP).length, 1);
  b.sess.hibernated = true;
  assert.equal(frame().length, 0);
});

test('the crown takes the color of its round, amber with a guest', () => {
  seat('b');
  S.graph.ringColors = new Map([['t:88', 'round']]);
  read([message(101, 'a')]);
  const color = (lights) => lights[0].geometry.attributes.color.array[0];
  assert.equal(color(frame(TRIP)), 'round');
  S.graph.invites = [{ active: true, thread_id: 88 }];
  assert.notEqual(color(frame()), 'round');
});

test('the city and the circuit keep the color of the round they draw', async () => {
  for (const rendering of ['city', 'circuit']) {
    S.reset();
    seat('a');
    assert.ok((await S.layTracks(rendering))?.get('t:88'), rendering);
  }
});

test('a receipt read under the code of a predecessor counts for its successor', () => {
  read([message(101, 'a')], [receipt('old', 101)]);
  seat('new', { handoff_codes: ['old'] });
  assert.equal(frame(TRIP).length, 0);
});

test('a system line is awaited by nobody', () => {
  seat('b');
  read([message(101, 'a', { kind: 'system' })]);
  assert.equal(frame(TRIP).length, 0);
});

test('a replay shows no light of the present', () => {
  seat('b');
  read([message(101, 'a')]);
  assert.equal(frame(TRIP).length, 1);
  const period = { buckets: 10, bucket_min: 5 };
  const bar = S.timeline.createTimeline({ filteredWindow: () => period, onReplayChange() {},
    isNetworkActive: () => true });
  const rail = bar.querySelector('.ov-rail');
  rail.dispatchEvent(Object.assign(new Event('keydown'), { key: 'ArrowLeft' }));
  assert.notEqual(S.timeline.replayCut(), null);
  assert.equal(frame().length, 0);
  S.timeline.resetReplay();
  assert.equal(frame().length, 1);
});

test('the glow breathes', () => {
  seat('b');
  read([message(101, 'a')]);
  const width = (lights) => Math.max(...lights[0].geometry.attributes.position.array);
  const seen = [frame(TRIP), frame(ELECTRONS.battementMs / 4), frame(ELECTRONS.battementMs / 4)].map(width);
  assert.ok(new Set(seen).size > 1);
});
