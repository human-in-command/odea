import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  ROW_RADIUS, cardHeight, outlinePaths, shapeLayout, slopeAngle, bodySize, titleSize, stackedLayout, STACK_TOP,
  CAROUSEL_END_KEY, CAROUSEL_LARGE_PX, CAROUSEL_PAST_SIDE, CAROUSEL_PEEK_LIMIT, CAROUSEL_WIDE_PX, CAROUSEL_XL_PX,
  carouselBand, carouselBounds, carouselCardHeight, carouselHistoryRows, carouselInitialKey, carouselOverviewGroups,
  carouselPeekItems, carouselPeekPose, carouselPendingRows, carouselPosition, carouselSideDepth, carouselStageRoom,
  carouselStepKey, carouselTrackRows, carouselViewMode, isCarouselPendingKind, OVERVIEW_GROUPS, overviewRowGroup,
  textareaAutoHeight,
} from '../../../web/js/for-you/for-you-shape-pure.ts';
import { FRIEZE_QUERY } from '../../../web/js/for-you/for-you-frieze-pure.ts';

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
    assert.ok(goldFrom === layout.listLeft && goldTo > goldFrom);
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

test('under 1280 px the card is centred, never wider than 720, and hangs from its bottom', () => {
  const phone = stackedLayout(390, 708);
  assert.deepEqual([phone.cardLeft, phone.cardWidth, phone.bottom, phone.below, phone.tabWidth], [8, 374, 660, 48, 302]);
  const wide = stackedLayout(1279, 700);
  assert.deepEqual([wide.cardWidth, wide.cardLeft, wide.tabWidth], [720, 280, 420]);
});

test('a screen shortened by the keyboard keeps no row under the card', () => {
  assert.equal(stackedLayout(390, 360).below, 0);
  assert.equal(stackedLayout(375, 530).below, 48);
  assert.equal(stackedLayout(390, -50).zone, 200);
});

test('under 1280 px the card grows upwards, up to the space under the title line', () => {
  const layout = stackedLayout(390, 708);
  assert.equal(cardHeight(layout, { natural: 301, answers: 3 }), 302);
  assert.equal(cardHeight(layout, { natural: 4000, answers: 3 }), layout.bottom - layout.stageTop);
});

test('the tab is part of the outline: its top, its slope, and the bottom that does not move', () => {
  const layout = stackedLayout(390, 708);
  for (const height of [300, 604]) {
    const { fill, gold } = outlinePaths(layout, height);
    assert.ok(!fill.includes('NaN') && fill.endsWith('Z'), fill);
    assert.ok(fill.includes(`${layout.bottom}`), 'bottom of the card');
    assert.ok(gold.includes(`${layout.bottom - height}`), 'top of the tab');
    assert.ok(gold.includes(`${layout.bottom - height + layout.tab}`), 'top of the card');
  }
});

test('from 1024 px the frieze switches to the two-column medium layout with compact widths', () => {
  assert.equal(FRIEZE_QUERY, '(min-width: 1024px)');
  assert.equal(STACK_TOP, 88);
  const tablet = shapeLayout(1024, 768);
  assert.deepEqual([tablet.listLeft, tablet.listWidth, tablet.gap, tablet.cardLeft, tablet.cardRight, tablet.cardWidth, tablet.answersWidth],
    [20, 320, 42, 382, 20, 622, 260]);
  const wider = shapeLayout(1279, 768);
  assert.deepEqual([wider.listWidth, wider.cardWidth, wider.answersWidth], [320, 877, 326]);
});

test('carouselPendingRows orders permissions, waiting (oldest first), and system cards', () => {
  const rows = [
    { key: 'h-w', kind: 'head' },
    { key: 'p1', kind: 'permission' },
    { key: 'q2', kind: 'waiting' },
    { key: 'q1', kind: 'waiting' },
    { key: 's1', kind: 'system' },
    { key: 'l1', kind: 'reminded' },
    { key: 'a1', kind: 'past' },
  ];
  assert.equal(isCarouselPendingKind('waiting'), true);
  assert.equal(isCarouselPendingKind('past'), false);
  assert.deepEqual(carouselPendingRows(rows).map((r) => r.key), ['p1', 'q1', 'q2', 's1']);
  assert.deepEqual(carouselHistoryRows(rows).map((r) => r.key), ['l1', 'a1']);
});

test('carouselTrackRows builds linear chronological track, bounds, linear edges, and symmetric peeks without duplicates', () => {
  const rows = [
    { key: 'h-w', kind: 'head' },
    { key: 'p2', kind: 'past' },
    { key: 'p1', kind: 'past' },
    { key: 'q2', kind: 'waiting' },
    { key: 'q1', kind: 'waiting' },
  ];
  const track = carouselTrackRows(rows);
  assert.deepEqual(track.map((r) => r.key), ['p1', 'p2', 'q1', 'q2']);
  assert.equal(carouselInitialKey(track), 'q1');
  assert.deepEqual(carouselPosition(carouselPendingRows(rows), 'q2'), { index: 2, total: 2 });
  assert.deepEqual(carouselPosition([], 'a'), { index: 0, total: 0 });

  assert.equal(carouselStepKey(track, 'p1', -1), null, 'left edge does not wrap');
  assert.equal(carouselStepKey(track, 'q1', -1), 'p2', 'stepping left from present enters most recent past');
  assert.equal(carouselStepKey(track, 'q2', 1), null, 'right edge does not wrap');
  assert.equal(carouselStepKey(track, 'p2', 1), 'q1');

  const atStart = carouselBounds(track, 'p1');
  assert.deepEqual([atStart.index, atStart.hasPrev, atStart.hasNext, atStart.atPast, atStart.awayFromPresent], [0, false, true, true, 2]);
  const atPresent = carouselBounds(track, 'q1');
  assert.deepEqual([atPresent.index, atPresent.hasPrev, atPresent.hasNext, atPresent.atPast, atPresent.awayFromPresent], [2, true, true, false, 0]);
  const atEnd = carouselBounds(track, 'q2');
  assert.deepEqual([atEnd.index, atEnd.hasPrev, atEnd.hasNext], [3, true, false]);

  const emptyTrack = carouselTrackRows([{ key: 'p2', kind: 'past' }, { key: 'p1', kind: 'past' }]);
  assert.deepEqual(emptyTrack.map((r) => r.key), ['p1', 'p2', CAROUSEL_END_KEY]);
  assert.equal(carouselInitialKey(emptyTrack), CAROUSEL_END_KEY);
  assert.deepEqual(carouselPeekItems(emptyTrack, CAROUSEL_END_KEY, 'wide').map((p) => [p.slot, p.side, p.row.key]),
    [[-2, 'left', 'p1'], [-1, 'left', 'p2']]);
  assert.equal(carouselStepKey(emptyTrack, CAROUSEL_END_KEY, 1), null);
  assert.equal(carouselStepKey(emptyTrack, CAROUSEL_END_KEY, -1), 'p2');

  const brandNew = carouselTrackRows([]);
  assert.deepEqual(brandNew.map((r) => r.key), [CAROUSEL_END_KEY]);
  assert.deepEqual(carouselPeekItems(brandNew, CAROUSEL_END_KEY, 'wide'), []);

  const five = [{ key: 'p1', kind: 'past' }, { key: 'p2', kind: 'past' }, { key: 'q1', kind: 'waiting' }, { key: 'q2', kind: 'waiting' }, { key: 'q3', kind: 'waiting' }];
  const peeks5 = carouselPeekItems(five, 'q1', 'wide');
  assert.deepEqual(peeks5.map((p) => [p.slot, p.depth, p.side, p.row.key]),
    [[-2, 2, 'left', 'p1'], [-1, 1, 'left', 'p2'], [1, 1, 'right', 'q2'], [2, 2, 'right', 'q3']]);
  assert.equal(new Set(peeks5.map((p) => p.row.key)).size, 4);
  assert.deepEqual(carouselPeekItems(five.slice(2), 'q1', 'wide').map((p) => [p.slot, p.row.key]), [[1, 'q2'], [2, 'q3']]);
  assert.deepEqual(carouselPeekItems(five.slice(1), 'q1', 'wide').map((p) => [p.slot, p.row.key]), [[-1, 'p2'], [1, 'q2'], [2, 'q3']]);
  assert.deepEqual(carouselPeekItems(five, 'q1', 'medium').map((p) => [p.slot, p.row.key]), [[-1, 'p2'], [1, 'q2']]);
  assert.deepEqual(carouselPeekItems(five, 'q1', 'narrow').map((p) => [p.slot, p.side, p.row.key]), [[1, 'stack', 'q2'], [2, 'stack', 'q3']]);
  assert.deepEqual(carouselPeekItems(five, 'q3', 'narrow').map((p) => [p.slot, p.side, p.row.key]), [[-1, 'stack', 'q2']]);

  assert.deepEqual([carouselBand(1600), carouselBand(1440), carouselBand(1024), carouselBand(768)], ['xl', 'wide', 'medium', 'narrow']);
  assert.equal(CAROUSEL_WIDE_PX, 900);
  assert.equal(CAROUSEL_LARGE_PX, 1200);
  assert.equal(CAROUSEL_XL_PX, 1520);
  assert.equal(CAROUSEL_PEEK_LIMIT, 5);
  assert.deepEqual([1024, 1440, 1600, 2400, 3440].map(carouselSideDepth), [1, 2, 3, 4, 5]);

  const eleven = [
    { key: 'p_2', kind: 'past' }, { key: 'p_1', kind: 'past' }, { key: 'p0', kind: 'past' },
    ...five,
    { key: 'q4', kind: 'waiting' }, { key: 'q5', kind: 'waiting' }, { key: 'q6', kind: 'waiting' },
  ];
  assert.deepEqual(carouselPeekItems(eleven, 'q1', 3440).map((p) => p.slot), [-5, -4, -3, -2, -1, 1, 2, 3, 4, 5]);
  const uw5 = carouselPeekPose(5, 3440);
  const uw4 = carouselPeekPose(4, 3440);
  assert.ok(uw5.band === 'xl' && uw5.scale === 0.48 && uw4.scale === 0.56 && uw5.x > uw4.x && uw5.x > 1300);

  const seven = [{ key: 'p0', kind: 'past' }, ...five, { key: 'q4', kind: 'waiting' }];
  assert.deepEqual(carouselPeekItems(seven, 'q1', 'xl').map((p) => [p.slot, p.depth, p.row.key]),
    [[-3, 3, 'p0'], [-2, 2, 'p1'], [-1, 1, 'p2'], [1, 1, 'q2'], [2, 2, 'q3'], [3, 3, 'q4']]);
  const xl3 = carouselPeekPose(3, 1600);
  assert.ok(xl3.band === 'xl' && xl3.scale === 0.65 && xl3.opacity === 0.18 && xl3.x > 460);

  const w1 = carouselPeekPose(1, 1440);
  const w2 = carouselPeekPose(2, 1440);
  const wl = carouselPeekPose(-1, 1440);
  assert.ok(w1.x >= 220 && w1.x <= 280 && w1.scale === 0.87 && w1.opacity === 0.58 && w1.y === 0 && w1.strip >= 160);
  assert.ok(w2.x >= 360 && w2.x <= 430 && w2.scale === 0.75 && w2.opacity === 0.32 && w2.strip >= 95);
  assert.equal(wl.x, -w1.x);
  const m1 = carouselPeekPose(1, 1024);
  assert.ok(m1.band === 'medium' && m1.x > 0 && m1.scale === 0.87);
  const n1 = carouselPeekPose(1, 390);
  assert.ok(n1.band === 'narrow' && n1.x === 0 && n1.y > 0);

  assert.equal(CAROUSEL_PAST_SIDE, -1);
  assert.equal(atStart.nearPastEdge, true);
  assert.equal(atEnd.nearPastEdge, true);
  const reversed = carouselTrackRows(rows, 1);
  assert.deepEqual(reversed.map((r) => r.key), ['q2', 'q1', 'p2', 'p1']);
  assert.equal(carouselInitialKey(reversed, 1), 'q1');
  const revBounds = carouselBounds(reversed, 'p1', 1);
  assert.deepEqual([revBounds.index, revBounds.hasNext, revBounds.atPast, revBounds.awayFromPresent, revBounds.nearPastEdge], [3, false, true, 2, true]);

  assert.equal(carouselViewMode('decisions', 0), 'decisions');
  assert.equal(carouselViewMode('decisions', 2), 'decisions');
  assert.equal(carouselViewMode('history', 0), 'history');
  assert.equal(carouselViewMode('history', 2), 'history');

  assert.deepEqual(textareaAutoHeight({ hasOptions: true, hasText: false, scrollHeight: 44 }),
    { min: 44, max: 160, height: 44, overflow: false });
  assert.deepEqual(textareaAutoHeight({ hasOptions: true, hasText: true, scrollHeight: 112 }),
    { min: 44, max: 160, height: 112, overflow: false });
  assert.deepEqual(textareaAutoHeight({ hasOptions: true, hasText: true, scrollHeight: 220 }),
    { min: 44, max: 160, height: 160, overflow: true });
  assert.deepEqual(textareaAutoHeight({ hasOptions: false, hasText: false, scrollHeight: 40 }),
    { min: 88, max: 240, height: 88, overflow: false });
  assert.deepEqual(textareaAutoHeight({ hasOptions: false, hasText: true, scrollHeight: 185 }),
    { min: 88, max: 240, height: 185, overflow: false });
  assert.deepEqual(textareaAutoHeight({ hasOptions: false, hasText: true, scrollHeight: 320 }),
    { min: 88, max: 240, height: 240, overflow: true });

  assert.equal(carouselCardHeight(900, 142), 742);
  assert.equal(carouselCardHeight(1080, 142), 922);
  assert.equal(carouselCardHeight(1440, 142), 1200);
  assert.equal(carouselCardHeight(600, 140), 520);
});

test('the card room follows the stage when the quota ribbon arrives, folds or leaves', () => {
  const room = (stageTop, extra = {}) => carouselStageRoom({
    viewportHeight: 900, viewportWidth: 1440, stageTop, stageHidden: false, ...extra,
  });
  const measured = room(142);
  assert.equal(measured, 742);
  assert.equal(142 + measured + 16, 900);
  const withRibbon = room(179);
  assert.equal(withRibbon, 705);
  assert.equal(179 + withRibbon + 16, 900);
  assert.equal(room(152), 732);
  assert.equal(room(142), 742);
  assert.equal(room(0), undefined);
  assert.equal(room(Number.NaN), undefined);
  assert.equal(room(142, { stageHidden: true }), null);
  assert.equal(room(300, { viewportHeight: 600 }), 520);
});

test('on a phone the card ends above the bottom bar, wherever the stage starts', () => {
  const phone = (stageTop, extra = {}) => carouselStageRoom({
    viewportHeight: 844, viewportWidth: 390, stageTop, stageHidden: false, barTop: 774, ...extra,
  });
  assert.equal(221 + phone(221) + 8, 774);
  assert.equal(phone(124), 642);
  assert.equal(phone(221, { viewportHeight: 520, barTop: 450 }), 340);
  assert.equal(phone(221, { viewportWidth: 700, barTop: 0 }), 615);
  assert.equal(phone(0), undefined);
});

test('carouselOverviewGroups separates unanswered, aside (local + reminded) and answered rows (#2813)', () => {
  assert.deepEqual(OVERVIEW_GROUPS, ['unanswered', 'aside', 'answered']);
  assert.equal(overviewRowGroup({ kind: 'permission' }), 'unanswered');
  assert.equal(overviewRowGroup({ kind: 'waiting' }), 'unanswered');
  assert.equal(overviewRowGroup({ kind: 'system' }), 'unanswered');
  assert.equal(overviewRowGroup({ kind: 'reminded' }), 'aside');
  assert.equal(overviewRowGroup({ kind: 'past' }), 'answered');
  assert.equal(overviewRowGroup({ kind: 'head' }), null);

  const rows = [
    { key: 'h-w', kind: 'head' },
    { key: 'q2', kind: 'waiting' },
    { key: 'q1', kind: 'waiting' },
    { key: 'p1', kind: 'permission' },
    { key: 's1', kind: 'system' },
    { key: 'r1', kind: 'reminded' },
    { key: 'r2', kind: 'reminded' },
    { key: 'a1', kind: 'past' },
  ];
  const groups = carouselOverviewGroups(rows);
  assert.deepEqual(groups.unanswered.map((r) => r.key), ['p1', 'q1', 'q2', 's1']);
  assert.deepEqual(groups.aside.map((r) => r.key), ['r1', 'r2']);
  assert.deepEqual(groups.answered.map((r) => r.key), ['a1']);
  assert.deepEqual(groups.counts, { unanswered: 4, aside: 2, answered: 1 });
});
