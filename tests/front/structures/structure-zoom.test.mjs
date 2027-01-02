import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  ZOOM_MAX, ZOOM_MIN, clearPanel, fitCamera, toScreen, toWorld, zoomAt, zoomLevel, zoomPercent, zoomStep,
} from '../../../web/js/structures/structure-zoom-pure.ts';

test('the three levels change at 85 and 135 percent', () => {
  assert.deepEqual([0.7, 0.849, 0.85, 1, 1.35, 1.351, 1.62].map((scale) => zoomLevel(scale)),
    ['far', 'far', 'mid', 'mid', 'mid', 'near', 'near']);
});

test('a level is kept until its threshold is passed by 3 points', () => {
  assert.equal(zoomLevel(0.87, 'far'), 'far');
  assert.equal(zoomLevel(0.89, 'far'), 'mid');
  assert.equal(zoomLevel(0.83, 'mid'), 'mid');
  assert.equal(zoomLevel(0.81, 'mid'), 'far');
  assert.equal(zoomLevel(1.37, 'mid'), 'mid');
  assert.equal(zoomLevel(1.39, 'mid'), 'near');
  assert.equal(zoomLevel(1.33, 'near'), 'near');
  assert.equal(zoomLevel(1.31, 'near'), 'mid');
});

test('zooming keeps the point under the pointer and stays in its limits', () => {
  const camera = { scale: 1, x: 40, y: -20 };
  const pointer = { x: 300, y: 200 };
  const zoomed = zoomAt(camera, pointer, 1.5);
  assert.deepEqual(toScreen(zoomed, toWorld(camera, pointer)), pointer);
  assert.equal(zoomPercent(zoomed), 150);
  assert.equal(zoomAt(camera, pointer, 99).scale, ZOOM_MAX);
  assert.equal(zoomAt(camera, pointer, 0).scale, ZOOM_MIN);
  assert.equal(zoomPercent(zoomStep(camera, pointer, 1)), 120);
  assert.equal(zoomPercent(zoomStep(camera, pointer, -1)), 83);
});

test('seeing everything centres the sheet and never magnifies it', () => {
  const view = { width: 1000, height: 600 };
  const small = fitCamera([{ x: 100, y: 50, width: 200, height: 100 }], view);
  assert.equal(small.scale, 1);
  assert.deepEqual(toScreen(small, { x: 100, y: 50 }), { x: 500, y: 300 });
  const wide = fitCamera([{ x: 0, y: 0, width: 270, height: 166 }, { x: 1570, y: 0, width: 270, height: 166 }], view);
  assert.equal(wide.scale, 920 / 1840);
  assert.equal(fitCamera([], view).scale, 1);
  const inset = fitCamera([{ x: 0, y: 0, width: 200, height: 100 }], view, 40, { top: 88, right: 360 });
  assert.equal(inset.scale, 1);
  assert.deepEqual(toScreen(inset, { x: 0, y: 0 }), { x: (1000 - 360) / 2, y: 88 + (600 - 88) / 2 });
});

test('clearPanel shifts horizontally when boxes fit, and refits when they do not', () => {
  const view = { width: 1000, height: 600 };
  const insets = { top: 88, right: 360 };
  const camera = { scale: 1, x: 500, y: 300 };
  const narrow = [{ x: 200, y: 0, width: 200, height: 100 }];
  const shifted = clearPanel(camera, narrow, view, 40, insets);
  assert.equal(shifted.scale, 1);
  assert.equal(toScreen(shifted, { x: 300, y: 0 }).x, 1000 - 360 - 16);
  const wide = [{ x: -300, y: 0, width: 200, height: 100 }, { x: 400, y: 0, width: 200, height: 100 }];
  const refit = clearPanel(camera, wide, view, 40, insets);
  assert.deepEqual(refit, fitCamera(wide, view, 40, insets));
});
