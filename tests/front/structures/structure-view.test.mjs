import { test } from 'node:test';
import assert from 'node:assert/strict';
import { isDrag, moved, openingCamera, overview, pinch, reveal, wheelZoom } from '../../../web/js/structures/structure-view-pure.ts';
import { toScreen } from '../../../web/js/structures/structure-zoom-pure.ts';

const view = { width: 1000, height: 600 };
const wide = [{ x: 0, y: 0, width: 270, height: 166 }, { x: 3000, y: 0, width: 270, height: 166 }];

test('a press becomes a drag past four pixels', () => {
  assert.equal(isDrag({ x: 0, y: 0 }, { x: 3, y: 2 }), false);
  assert.equal(isDrag({ x: 0, y: 0 }, { x: 4, y: 3 }), true);
});

test('the sheet opens readable on a desktop and at 60 percent on a phone', () => {
  assert.equal(openingCamera(wide, view, false).scale, 0.85);
  assert.equal(openingCamera([wide[0]], view, false).scale, 1);
  assert.equal(openingCamera(wide, { width: 390, height: 700 }, true).scale, 0.6);
});

test('a sheet taller than the screen opens on its top', () => {
  const tall = [{ x: 0, y: 0, width: 270, height: 166 }, { x: 0, y: 2000, width: 270, height: 166 }];
  assert.equal(toScreen(openingCamera(tall, view, false), { x: 0, y: -83 }).y, 40);
});

test('the wheel and two fingers zoom around where they are', () => {
  const camera = { scale: 1, x: 0, y: 0 };
  assert.ok(wheelZoom(camera, { x: 10, y: 10 }, -100).scale > 1);
  const spread = pinch(camera, [{ x: 100, y: 100 }, { x: 200, y: 100 }], [{ x: 50, y: 100 }, { x: 250, y: 100 }]);
  assert.deepEqual(spread, { scale: 2, x: -150, y: -100 });
});

test('a moved block follows the pointer in sheet units and stays in bounds', () => {
  const camera = { scale: 0.5, x: 7, y: 9 };
  assert.deepEqual(moved({ x: 10, y: 20 }, camera, { x: 0, y: 0 }, { x: 30, y: -15 }), { x: 70, y: -10 });
  assert.deepEqual(moved({ x: 99999, y: 0 }, camera, { x: 0, y: 0 }, { x: 50, y: 0 }), { x: 100000, y: 0 });
});

test('a chosen seat is brought out from under the panel', () => {
  const card = { x: 900, y: 500, width: 270, height: 166 };
  const camera = { scale: 1, x: 0, y: 0 };
  const shown = reveal(camera, card, view, { right: 0, bottom: 300 });
  assert.equal(toScreen(shown, card).y, 300 - 83 - 12);
  assert.equal(toScreen(shown, card).x, 1000 - 135 - 12);
  assert.deepEqual(reveal(camera, { ...card, x: 400, y: 300 }, view, { right: 360, bottom: 0 }), camera);
});

test('the overview holds every block and shows what is on screen', () => {
  const small = overview(wide, { scale: 1, x: 500, y: 300 }, view, { width: 156, height: 96 });
  assert.ok(small.boxes.every((box) => box.x - box.width / 2 >= 5.9 && box.x + box.width / 2 <= 150.1));
  assert.equal(small.window.width, view.width * small.camera.scale);
});
