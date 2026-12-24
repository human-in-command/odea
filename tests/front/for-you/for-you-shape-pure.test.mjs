import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  CARD_RADIUS, ROW_RADIUS, cardHeight, cornerOffset, shapeLayout, slopeAngle, slopePaths, titleSize,
} from '../../../web/js/for-you/for-you-shape-pure.js';

const degrees = (a) => (a * 180) / Math.PI;

test('the two column widths change at 1600 px', () => {
  const large = shapeLayout(1880, 937);
  assert.deepEqual([large.listLeft, large.listWidth, large.gap, large.cardLeft, large.cardRight, large.rowHeight, large.textMargin],
    [40, 480, 80, 600, 40, 96, 40]);
  const small = shapeLayout(1440, 900);
  assert.deepEqual([small.listLeft, small.listWidth, small.gap, small.cardLeft, small.cardRight, small.rowHeight, small.textMargin],
    [28, 416, 62, 506, 28, 92, 28]);
});

test('the answers narrow with the card, not with the columns', () => {
  assert.equal(shapeLayout(1533, 900).answersWidth, 326);
  assert.equal(shapeLayout(1534, 900).answersWidth, 440);
  assert.equal(shapeLayout(1600, 900).answersWidth, 326);
  assert.equal(shapeLayout(1880, 937).answersWidth, 440);
});

test('the chosen row sits on the line every card is centred on', () => {
  for (const [w, h, axis, zone] of [[1880, 937, 422, 804], [1440, 900, 403, 766], [1280, 800, 353, 666]]) {
    const layout = shapeLayout(w, h);
    assert.deepEqual([layout.axis, layout.zone], [axis, zone], `${w}x${h}`);
  }
});

test('one angle per window, taken from the tallest card', () => {
  assert.equal(Math.round(degrees(shapeLayout(1880, 937).angle)), 80);
  assert.equal(Math.round(degrees(shapeLayout(1440, 900).angle)), 84);
  const rise = 354;
  const run = 94;
  const a = slopeAngle(run, rise);
  assert.ok(Math.abs(Math.tan(a) - rise / (run - ROW_RADIUS * Math.tan(a / 2))) < 1e-9);
});

test('a card is even, at least 452, 600 from three answers, never over the zone', () => {
  const layout = shapeLayout(1440, 900);
  assert.equal(cardHeight(layout, { natural: 200, answers: 0 }), 452);
  assert.equal(cardHeight(layout, { natural: 200, answers: 2 }), 452);
  assert.equal(cardHeight(layout, { natural: 200, answers: 3 }), 600);
  assert.equal(cardHeight(layout, { natural: 511, answers: 2 }), 512);
  assert.equal(cardHeight(layout, { natural: 4000, answers: 4 }), 766);
  assert.equal(cardHeight(shapeLayout(1280, 640), { natural: 300, answers: 4 }), 506);
});

test('the title follows its length and the width of the card', () => {
  const wide = shapeLayout(1880, 937);
  const narrow = shapeLayout(1440, 900);
  const long = 'x'.repeat(91);
  assert.deepEqual([titleSize(wide, 'Short?', 'Brief.'), titleSize(wide, 'Short?', 'y'.repeat(171)), titleSize(wide, long, '')], [38, 31, 27]);
  assert.deepEqual([titleSize(narrow, 'Short?', 'Brief.'), titleSize(narrow, 'Short?', 'y'.repeat(171)), titleSize(narrow, long, '')], [31, 27, 23]);
});

test('the outline starts flat on the row and lands flat on the card', () => {
  const layout = shapeLayout(1880, 937);
  const paths = slopePaths(layout);
  const rise = (layout.zone - layout.rowHeight) / 2;
  assert.ok(paths.foot.startsWith('M0 0Q'));
  assert.ok(paths.corner.endsWith(`${rise} ${+paths.end.toFixed(2)} ${rise}`));
  assert.ok(Math.abs(paths.end - (layout.gap + layout.overlap + CARD_RADIUS * Math.tan(layout.angle / 2))) < 1e-9);
  assert.equal(Math.ceil(paths.end - layout.gap), layout.intoCard);
  assert.ok(!paths.foot.includes('NaN') && !paths.outside.includes('NaN') && !paths.inside.includes('NaN'));
});

test('a shorter card slides the corner along the slope', () => {
  const layout = shapeLayout(1880, 937);
  assert.deepEqual(cornerOffset(layout, layout.zone), { x: 0, y: 0 });
  const { x, y } = cornerOffset(layout, layout.zone - 200);
  assert.equal(y, -100);
  assert.ok(Math.abs(x + 100 * slopePaths(layout).shift) < 0.01);
});
