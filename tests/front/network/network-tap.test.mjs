import test from 'node:test';
import assert from 'node:assert/strict';
import { TAP, nextTap, pressTap, releaseIsTap } from '../../../web/js/network/network-tap-pure.js';

const ev = (o) => ({ pointerId: 1, pointerType: 'mouse', button: 0, clientX: 100, clientY: 100, timeStamp: 1000, ...o });

test('a lone main-button press starts a tap', () => {
  assert.deepEqual(pressTap(1, ev({})), { x: 100, y: 100, t: 1000, id: 1 });
});

test('a second finger down cancels the tap (pinch)', () => {
  assert.equal(pressTap(2, ev({ pointerType: 'touch' })), null);
});

test('a mouse press with another button is not a tap', () => {
  assert.equal(pressTap(1, ev({ button: 2 })), null);
  assert.notEqual(pressTap(1, ev({ pointerType: 'touch', button: 2 })), null);
});

test('a short still release is a tap, mouse and finger', () => {
  const down = pressTap(1, ev({}));
  assert.equal(releaseIsTap(down, ev({ timeStamp: 1100 })), true);
  const f = pressTap(1, ev({ pointerType: 'touch' }));
  assert.equal(releaseIsTap(f, ev({ pointerType: 'touch', timeStamp: 1100 })), true);
});

test('the tolerance is 6 px for a mouse and 14 px for a finger', () => {
  const m = pressTap(1, ev({}));
  assert.equal(releaseIsTap(m, ev({ clientX: 100 + TAP.mouseTol })), true);
  assert.equal(releaseIsTap(m, ev({ clientX: 100 + TAP.mouseTol + 1 })), false);
  const f = pressTap(1, ev({ pointerType: 'touch' }));
  assert.equal(releaseIsTap(f, ev({ pointerType: 'touch', clientX: 100 + TAP.fingerTol })), true);
  assert.equal(releaseIsTap(f, ev({ pointerType: 'touch', clientX: 100 + TAP.fingerTol + 1 })), false);
});

test('a drag or a long press is not a tap', () => {
  const down = pressTap(1, ev({}));
  assert.equal(releaseIsTap(down, ev({ clientX: 160 })), false);
  assert.equal(releaseIsTap(down, ev({ timeStamp: 1000 + TAP.maxPress })), true);
  assert.equal(releaseIsTap(down, ev({ timeStamp: 1000 + TAP.maxPress + 1 })), false);
});

test('pointercancel, another pointer or no press end no tap', () => {
  const down = pressTap(1, ev({}));
  assert.equal(releaseIsTap(down, ev({ type: 'pointercancel' })), false);
  assert.equal(releaseIsTap(down, ev({ pointerId: 2 })), false);
  assert.equal(releaseIsTap(null, ev({})), false);
});

test('two taps on the same target within 500 ms make a double, then reset', () => {
  const a = { id: 'n1' };
  const first = nextTap(null, a, ev({ timeStamp: 1000 }));
  assert.equal(first.double, false);
  assert.deepEqual(first.last, { id: 'n1', t: 1000, x: 100, y: 100 });
  const second = nextTap(first.last, a, ev({ timeStamp: 1000 + TAP.doubleMs - 1, clientX: 110 }));
  assert.equal(second.double, true);
  assert.equal(second.last, null);
  const third = nextTap(second.last, a, ev({ timeStamp: 1600 }));
  assert.equal(third.double, false);
});

test('a second tap too late or too far is a new single tap', () => {
  const a = { id: 'n1' };
  const first = nextTap(null, a, ev({ timeStamp: 1000 }));
  assert.equal(nextTap(first.last, a, ev({ timeStamp: 1000 + TAP.doubleMs })).double, false);
  assert.equal(nextTap(first.last, a, ev({ timeStamp: 1100, clientX: 100 + TAP.doubleDist })).double, false);
});

test('two taps on two targets are two singles', () => {
  const first = nextTap(null, { id: 'n1' }, ev({ timeStamp: 1000 }));
  const second = nextTap(first.last, { id: 'n2' }, ev({ timeStamp: 1100 }));
  assert.equal(second.double, false);
  assert.equal(second.last.id, 'n2');
});

test('a tap on nothing is remembered with a null id and never makes a double', () => {
  const first = nextTap(null, null, ev({ timeStamp: 1000 }));
  assert.equal(first.last.id, null);
  const second = nextTap(first.last, null, ev({ timeStamp: 1100 }));
  assert.equal(second.double, false);
});
