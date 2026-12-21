// Pure unit tests: the full-screen image viewer — the list of the images of a thread
// and navigation, zoom bounds, zoom around a point (wheel, pinch, double tap),
// movement limited to the image, the decision of a swipe gesture.
//
// COMMAND (from the repository root):
//   node tests/front/viewer/image-viewer-navigation-and-zoom.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const modulePath = fileURLToPath(new URL(
  '../../../web/js/viewer/viewer-pure.js', import.meta.url));
let V;
try { V = await import(modulePath); } catch (e) { console.error(`FAIL: ${e.message}`); process.exit(1); }

let n = 0; let failures = 0;
function cas(name, f) {
  n += 1;
  try { f(); } catch (e) { failures += 1; console.error(`FAIL: ${name}\n  ${e.message}`); }
}
const near = (a, b, eps = 1e-6) => assert.ok(Math.abs(a - b) < eps, `${a} ≉ ${b}`);

const img = (id, created_at, extra = {}) => ({ id, name: `i${id}.png`, type: 'image/png', created_at, ...extra });

// -- the list and navigation -------------------------------------------------------------

cas('the list is sorted from oldest to newest, without duplicates', () => {
  const l = V.mergeImages([img(3, '2026-10-02T10:00:00Z')],
    [img(1, '2026-10-01T10:00:00Z'), img(2, '2026-10-01T10:00:00Z'), img(3, '2026-10-02T10:00:00Z')]);
  assert.deepEqual(l.map((x) => x.id), [1, 2, 3]);
});

cas('a re-seen image completes the old entry without losing its fields', () => {
  const l = V.mergeImages([img(1, '2026-10-01T10:00:00Z', { message_id: 9 })],
    [img(1, '2026-10-01T10:00:00Z', { auteur: { name: 'emma' } })]);
  assert.equal(l.length, 1);
  assert.equal(l[0].message_id, 9);
  assert.equal(l[0].auteur.name, 'emma');
});

cas('only images enter the list', () => {
  const l = V.mergeImages([], [img(1, '2026-10-01T10:00:00Z'),
    { id: 2, name: 'a.pdf', type: 'application/pdf', created_at: '2026-10-01T10:00:00Z' },
    { id: 3, name: 'a.zip', type: 'application/zip', created_at: '2026-10-01T10:00:00Z' }]);
  assert.deepEqual(l.map((x) => x.id), [1]);
});

cas('the original list is not mutated', () => {
  const a = [img(2, '2026-10-02T10:00:00Z')];
  V.mergeImages(a, [img(1, '2026-10-01T10:00:00Z')]);
  assert.equal(a.length, 1);
});

cas('indexById: the position of an image, -1 if absent', () => {
  const l = [img(4, 'a'), img(7, 'b')];
  assert.equal(V.indexById(l, 7), 1);
  assert.equal(V.indexById(l, 5), -1);
});

cas('neighbor: next and previous, no wrapping at edges', () => {
  assert.equal(V.neighbor(0, 3, 1), 1);
  assert.equal(V.neighbor(1, 3, -1), 0);
  assert.equal(V.neighbor(2, 3, 1), null);
  assert.equal(V.neighbor(0, 3, -1), null);
  assert.equal(V.neighbor(0, 1, 1), null);
  assert.equal(V.neighbor(-1, 3, 1), null);
});

cas('counter: "2 / 5", empty for a single image', () => {
  assert.equal(V.counter(1, 5), '2 / 5');
  assert.equal(V.counter(0, 1), '');
  assert.equal(V.counter(-1, 4), '');
});

// -- zoom (the floor: 100 % = fitted, "−" goes below)

cas('clamp: between the floor (25% of fitted) and the maximum', () => {
  assert.equal(V.clamp(0.5), 0.5); // under fitted, above the floor: kept
  assert.equal(V.clamp(0.1), V.ZOOM_MIN);
  assert.equal(V.clamp(1), 1);
  assert.equal(V.clamp(3), 3);
  assert.equal(V.clamp(99), V.ZOOM_MAX);
  assert.equal(V.clamp(NaN), V.ZOOM_MIN);
});

cas('toggleZoom: double tap enlarges, a second returns to fitted', () => {
  assert.equal(V.toggleZoom(1), V.ZOOM_DOUBLE);
  assert.equal(V.toggleZoom(1.02), V.ZOOM_DOUBLE);
  assert.equal(V.toggleZoom(2.5), 1);
  assert.equal(V.toggleZoom(5), 1);
  assert.equal(V.toggleZoom(0.5), 1); // from the reduced image, back to fitted
});

cas('wheelZoom: up enlarges, down shrinks — below fitted, down to the floor', () => {
  assert.ok(V.wheelZoom(2, -100, 0) > 2);
  assert.ok(V.wheelZoom(2, 100, 0) < 2);
  assert.ok(V.wheelZoom(1, 100, 0) < 1, 'wheel goes below fitted');
  assert.ok(V.wheelZoom(1, 100, 0) >= V.ZOOM_MIN);
  assert.equal(V.wheelZoom(1, 1e9, 0), V.ZOOM_MIN);
  assert.equal(V.wheelZoom(V.ZOOM_MAX, -500, 0), V.ZOOM_MAX);
  // "lines" mode (some wheels) weighs more than pixel mode
  assert.ok(V.wheelZoom(2, -3, 1) > V.wheelZoom(2, -3, 0));
});

// -- fitted size and movement ----------------------------------------------------------

cas('fittedSize: image fits in the view, aspect ratio preserved', () => {
  const t = V.fittedSize(2000, 1000, 400, 800);
  near(t.w, 400); near(t.h, 200);
  const t2 = V.fittedSize(1000, 2000, 400, 800);
  near(t2.w, 400); near(t2.h, 800);
});

cas('fittedSize: a small image is not stretched beyond twice its size', () => {
  const t = V.fittedSize(50, 50, 800, 800);
  near(t.w, 100); near(t.h, 100);
});

cas('fittedSize: unknown dimensions, no NaN', () => {
  const t = V.fittedSize(0, 0, 400, 800);
  assert.ok(Number.isFinite(t.w) && Number.isFinite(t.h));
});

// -- maximum zoom: at least 2 times the real size --------------------------

cas('zoomMax: max(6, 2 / scale of the fitted image)', () => {
  // 3644 × 600 board on a 390 px phone: scale ≈ 0.107 → ≈ 18.7
  const t = V.fittedSize(3644, 600, 390, 800);
  near(V.zoomMax(t, 3644), 2 / (390 / 3644));
  assert.ok(V.zoomMax(t, 3644) > V.ZOOM_MAX);
  // fitted at 2 × the real size reaches 2 / 2 = 1 → the floor of 6 applies
  assert.equal(V.zoomMax(V.fittedSize(50, 50, 800, 800), 50), V.ZOOM_MAX);
  // image about the size of the view: 2 / 1 = 2 → 6
  assert.equal(V.zoomMax(V.fittedSize(400, 300, 400, 800), 400), V.ZOOM_MAX);
});

cas('zoomMax: unknown or zero dimensions, the floor', () => {
  assert.equal(V.zoomMax({ w: 400, h: 800 }, 0), V.ZOOM_MAX);
  assert.equal(V.zoomMax({ w: 0, h: 0 }, 3000), V.ZOOM_MAX);
  assert.equal(V.zoomMax(null, 3000), V.ZOOM_MAX);
});

cas('fittedSize: carries the maximum zoom of the image', () => {
  const t = V.fittedSize(3644, 600, 390, 800);
  near(t.max, 2 * 3644 / 390);
  assert.equal(V.fittedSize(0, 0, 400, 800).max, V.ZOOM_MAX);
});

cas('clamp: takes the given maximum', () => {
  assert.equal(V.clamp(15, 18), 15);
  assert.equal(V.clamp(99, 18), 18);
  assert.equal(V.clamp(99), V.ZOOM_MAX);
});

cas('zoomAround, limitTo, pinch: reach up to 2x real size, no more', () => {
  const t = V.fittedSize(3644, 600, 390, 800);
  const vue = { w: 390, h: 800 };
  const e = V.zoomAround({ z: 1, x: 0, y: 0 }, 99, { x: 0, y: 0 }, t, vue);
  near(e.z, t.max);
  near(t.w * e.z, 2 * 3644); // displayed width = 2 × the real width
  near(V.limitTo({ z: 99, x: 0, y: 0 }, t, vue).z, t.max);
  const p = V.pinch({ z: 1, x: 0, y: 0, d: 10, m: { x: 0, y: 0 } }, 1000, { x: 0, y: 0 }, t, vue);
  near(p.z, t.max);
});

cas('wheelZoom: exceeds 6 on a large image, stops at maximum', () => {
  const t = V.fittedSize(3644, 600, 390, 800);
  assert.ok(V.wheelZoom(V.ZOOM_MAX, -300, 0, t.max) > V.ZOOM_MAX);
  near(V.wheelZoom(t.max, -500, 0, t.max), t.max);
});

cas('toggleZoom: double tap keeps its values, never beyond the bound', () => {
  assert.equal(V.toggleZoom(1, 18), V.ZOOM_DOUBLE);
  assert.equal(V.toggleZoom(5, 18), 1);
  assert.equal(V.toggleZoom(1, 2), 2); // bound lower than 2.5
  assert.equal(V.toggleZoom(1), V.ZOOM_DOUBLE);
});

cas('limitTo: fitted image, no panning', () => {
  assert.deepEqual(V.limitTo({ z: 1, x: 40, y: -30 }, { w: 400, h: 200 }, { w: 400, h: 800 }),
    { z: 1, x: 0, y: 0 });
});

cas('limitTo: zoomed, the image edge does not cross the view edge', () => {
  const taille = { w: 400, h: 200 }; const vue = { w: 400, h: 800 };
  // at ×3: 1200 wide for 400 of view → ±400; height 600 < 800 → 0
  const e = V.limitTo({ z: 3, x: 900, y: 50 }, taille, vue);
  assert.equal(e.x, 400);
  assert.equal(e.y, 0);
  assert.equal(V.limitTo({ z: 3, x: -900, y: 0 }, taille, vue).x, -400);
  assert.equal(V.limitTo({ z: 3, x: 120, y: 0 }, taille, vue).x, 120);
});

cas('limitTo: also clamps zoom', () => {
  assert.equal(V.limitTo({ z: 50, x: 0, y: 0 }, { w: 100, h: 100 }, { w: 100, h: 100 }).z, V.ZOOM_MAX);
});

cas('zoomAround: the point under the finger does not move', () => {
  const taille = { w: 800, h: 600 }; const vue = { w: 800, h: 600 };
  const e0 = { z: 1, x: 0, y: 0 };
  // focus at (200, 100) from the center; zoom ×2 → the image slides by (-200, -100)
  const e1 = V.zoomAround(e0, 2, { x: 200, y: 100 }, taille, vue);
  assert.equal(e1.z, 2);
  near(e1.x, -200); near(e1.y, -100);
});

cas('zoomAround: returning to x1 recenters the image', () => {
  const taille = { w: 800, h: 600 }; const vue = { w: 800, h: 600 };
  const e = V.zoomAround({ z: 3, x: -300, y: -200 }, 1, { x: 100, y: 50 }, taille, vue);
  assert.deepEqual(e, { z: 1, x: 0, y: 0 });
});

cas('zoomAround: requested zoom is clamped', () => {
  const taille = { w: 800, h: 600 };
  assert.equal(V.zoomAround({ z: 1, x: 0, y: 0 }, 99, { x: 0, y: 0 }, taille, taille).z, V.ZOOM_MAX);
});

cas('pinch: two fingers spreading apart enlarge around the midpoint', () => {
  const taille = { w: 800, h: 600 };
  const dep = { z: 1, x: 0, y: 0, d: 100, m: { x: 100, y: 0 } };
  const e = V.pinch(dep, 200, { x: 100, y: 0 }, taille, taille);
  assert.equal(e.z, 2);
  near(e.x, -100); near(e.y, 0);
});

cas('pinch: moving midpoint carries the image', () => {
  const taille = { w: 800, h: 600 };
  const dep = { z: 2, x: 0, y: 0, d: 100, m: { x: 0, y: 0 } };
  const e = V.pinch(dep, 100, { x: 50, y: 20 }, taille, taille);
  assert.equal(e.z, 2);
  near(e.x, 50); near(e.y, 20);
});

cas('pinch: coincident fingers, no division by zero', () => {
  const taille = { w: 800, h: 600 };
  const e = V.pinch({ z: 2, x: 0, y: 0, d: 0, m: { x: 0, y: 0 } }, 50, { x: 0, y: 0 }, taille, taille);
  assert.ok(Number.isFinite(e.z) && Number.isFinite(e.x));
});

// -- gestures ------------------------------------------------------------------------------

cas('doubleTap: two taps close in time and space', () => {
  const a = { t: 1000, x: 100, y: 100 };
  assert.equal(V.doubleTap(a, { t: 1200, x: 105, y: 98 }), true);
  assert.equal(V.doubleTap(a, { t: 1500, x: 100, y: 100 }), false);
  assert.equal(V.doubleTap(a, { t: 1100, x: 200, y: 100 }), false);
  assert.equal(V.doubleTap(null, { t: 1100, x: 200, y: 100 }), false);
});

cas('decision: swiping down closes', () => {
  assert.equal(V.decision(5, 140, { w: 400, h: 800 }), 'fermer');
});

cas('decision: swiping up does not close', () => {
  assert.equal(V.decision(0, -300, { w: 400, h: 800 }), 'rien');
});

cas('decision: swiping left = next image, right = previous', () => {
  assert.equal(V.decision(-120, 10, { w: 400, h: 800 }), 'suivant');
  assert.equal(V.decision(120, -10, { w: 400, h: 800 }), 'precedent');
});

cas('decision: a small movement is not a gesture', () => {
  assert.equal(V.decision(20, 15, { w: 400, h: 800 }), 'rien');
});

cas('decision: dominant direction wins', () => {
  assert.equal(V.decision(-100, 180, { w: 400, h: 800 }), 'fermer');
  assert.equal(V.decision(-200, 90, { w: 400, h: 800 }), 'suivant');
});

cas('isInImage: outside the image rectangle', () => {
  const taille = { w: 400, h: 200 }; const vue = { w: 400, h: 800 };
  const e = { z: 1, x: 0, y: 0 };
  assert.equal(V.isInImage({ x: 200, y: 400 }, e, taille, vue), true);
  assert.equal(V.isInImage({ x: 200, y: 100 }, e, taille, vue), false); // above the image
  assert.equal(V.isInImage({ x: 200, y: 700 }, e, taille, vue), false);
  // zoomed, the image covers more
  assert.equal(V.isInImage({ x: 200, y: 150 }, { z: 3, x: 0, y: 0 }, taille, vue), true);
});

cas('distance and midpoint of two fingers', () => {
  near(V.distance({ x: 0, y: 0 }, { x: 3, y: 4 }), 5);
  assert.deepEqual(V.middle({ x: 0, y: 10 }, { x: 10, y: 20 }), { x: 5, y: 15 });
});

cas('caption: name, author and date, without gaps', () => {
  assert.equal(V.caption({ name: 'a.png' }, 'Emma', '09/10 14:02'), 'a.png · Emma · 09/10 14:02');
  assert.equal(V.caption({ name: 'a.png' }, '', '09/10 14:02'), 'a.png · 09/10 14:02');
  assert.equal(V.caption({ name: 'a.png' }, '', ''), 'a.png');
});

cas('answerPossible: carrier message known or unknown', () => {
  assert.equal(V.answerPossible({ message_id: 12 }), true);
  assert.equal(V.answerPossible({}), false);
  assert.equal(V.answerPossible(null), false);
});

console.log(`${n - failures}/${n} cases passing`);
if (failures) process.exit(1);
