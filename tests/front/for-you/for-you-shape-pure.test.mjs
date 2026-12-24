import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  ROW_RADIUS, cardHeight, outlinePaths, shapeLayout, slopeAngle, bodySize, titleSize,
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

test('the outline joins the chosen row to a card of any height without stretching', () => {
  const layout = shapeLayout(1880, 937);
  for (const height of [452, 600, layout.zone]) {
    const { fill, gold, goldFrom, goldTo } = outlinePaths(layout, height);
    assert.ok(!fill.includes('NaN') && fill.endsWith('Z'), fill);
    assert.ok(fill.includes(` ${layout.axis - height / 2}`), 'top of the card');
    assert.ok(gold.includes(`${layout.axis + height / 2}`), 'bottom of the card');
    assert.ok(goldFrom === layout.listLeft + layout.listWidth && goldTo > goldFrom);
  }
});

test('a shorter card meets its edge sooner, on the same slope', () => {
  const layout = shapeLayout(1880, 937);
  const end = (height) => outlinePaths(layout, height).goldTo;
  const slid = end(layout.zone) - end(layout.zone - 200);
  assert.ok(Math.abs(slid - 100 / Math.tan(layout.angle)) < 0.02, String(slid));
});

test('a short question reads larger, more so on the widest screens', () => {
  assert.equal(bodySize(shapeLayout(1880, 937), 'Court.'), 17.5);
  assert.equal(bodySize(shapeLayout(1440, 900), 'Court.'), 16);
  assert.equal(bodySize(shapeLayout(1440, 900), 'x'.repeat(171)), 15);
});
