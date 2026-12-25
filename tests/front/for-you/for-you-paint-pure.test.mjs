import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const { createHeldPaint, HELD_PAINT_RETRY_MS } = await import(fileURLToPath(new URL(
  '../../../web/js/for-you/for-you-paint-pure.js', import.meta.url)));

function fakeClock() {
  let now = 0;
  let nextId = 1;
  /** @type {{ id: number, at: number, fn: () => void }[]} */
  let queue = [];
  return {
    now: () => now,
    setTimer(fn, ms) {
      const id = nextId++;
      queue.push({ id, at: now + ms, fn });
      return id;
    },
    clearTimer(id) {
      queue = queue.filter((t) => t.id !== id);
    },
    pending: () => queue.length,
    advance(ms) {
      const end = now + ms;
      for (;;) {
        queue.sort((a, b) => a.at - b.at || a.id - b.id);
        const next = queue[0];
        if (!next || next.at > end) break;
        queue.shift();
        now = next.at;
        next.fn();
      }
      now = end;
    },
  };
}

function screen({ clock, pressUntil = 0, view = 'pourtoi' }) {
  const state = { view, data: 0, painted: [] };
  const paint = createHeldPaint({
    active: () => state.view === 'pourtoi',
    busy: () => clock.now() < pressUntil,
    paint: () => state.painted.push({ at: clock.now(), data: state.data }),
    setTimer: clock.setTimer,
    clearTimer: clock.clearTimer,
  });
  return { state, paint };
}

test('a read on a free screen is drawn at once, with no timer', () => {
  const clock = fakeClock();
  const s = screen({ clock });
  s.state.data = 1;
  assert.equal(s.paint.request(), true);
  assert.deepEqual(s.state.painted, [{ at: 0, data: 1 }]);
  assert.equal(clock.pending(), 0);
  assert.equal(s.paint.pending(), false);
});

test('a read during the press of Send (400 ms after the release) waits, then is drawn once, with no new read', () => {
  const clock = fakeClock();
  const s = screen({ clock, pressUntil: 400 });
  clock.advance(120);
  s.state.data = 2;
  assert.equal(s.paint.request(), false, 'not drawn under the pointer');
  assert.equal(s.paint.pending(), true);
  assert.deepEqual(s.state.painted, []);

  clock.advance(1000);
  assert.equal(s.state.painted.length, 1, 'drawn exactly once');
  const [{ at, data }] = s.state.painted;
  assert.equal(data, 2, 'drawn with the data of the read');
  assert.ok(at >= 400, 'never while the press holds the screen');
  assert.ok(at <= 400 + HELD_PAINT_RETRY_MS, 'drawn at the first check after the release');
  assert.ok(at < 1000, 'well under a second after the release');
  assert.equal(s.paint.pending(), false);
  assert.equal(clock.pending(), 0, 'no check left once drawn');
});

test('several reads while held make one paint, of the latest data', () => {
  const clock = fakeClock();
  const s = screen({ clock, pressUntil: 400 });
  clock.advance(50);
  s.state.data = 1;
  s.paint.request();
  clock.advance(100);
  s.state.data = 2;
  s.paint.request();
  assert.equal(clock.pending(), 1, 'one check waits, not one per read');
  clock.advance(1000);
  assert.deepEqual(s.state.painted.map((p) => p.data), [2]);
});

test('a live message and the answer of the server together: the card is drawn once', () => {
  const clock = fakeClock();
  const s = screen({ clock, pressUntil: 400 });
  clock.advance(90);
  s.state.data = 3;
  s.paint.request();
  s.paint.request();
  clock.advance(1000);
  assert.equal(s.state.painted.length, 1);
  clock.advance(5000);
  assert.equal(s.state.painted.length, 1);
});

test('a paint held by a write in the screen (a field with focus) waits for it too, not only for a press', () => {
  const clock = fakeClock();
  let writing = true;
  const painted = [];
  const paint = createHeldPaint({
    active: () => true,
    busy: () => writing,
    paint: () => painted.push(clock.now()),
    setTimer: clock.setTimer,
    clearTimer: clock.clearTimer,
  });
  paint.request();
  clock.advance(10_000);
  assert.deepEqual(painted, [], 'held as long as the user writes');
  writing = false;
  clock.advance(HELD_PAINT_RETRY_MS);
  assert.equal(painted.length, 1);
});

test('cancel drops a held paint: the whole screen is redrawn from the data, or the view is left', () => {
  const clock = fakeClock();
  const s = screen({ clock, pressUntil: 400 });
  s.paint.request();
  s.paint.cancel();
  assert.equal(clock.pending(), 0);
  clock.advance(1000);
  assert.deepEqual(s.state.painted, []);
});

test('a view that is not shown neither draws nor keeps checking', () => {
  const clock = fakeClock();
  const s = screen({ clock, pressUntil: 400 });
  s.paint.request();
  s.state.view = 'threads';
  clock.advance(1000);
  assert.deepEqual(s.state.painted, []);
  assert.equal(clock.pending(), 0);
  assert.equal(s.paint.pending(), false);
});

test('a request on a free screen cancels the check still waiting', () => {
  const clock = fakeClock();
  let busy = true;
  const painted = [];
  const paint = createHeldPaint({
    active: () => true,
    busy: () => busy,
    paint: () => painted.push(clock.now()),
    setTimer: clock.setTimer,
    clearTimer: clock.clearTimer,
  });
  paint.request();
  busy = false;
  assert.equal(paint.request(), true);
  assert.equal(clock.pending(), 0);
  clock.advance(1000);
  assert.deepEqual(painted, [0], 'one paint, at once');
});
