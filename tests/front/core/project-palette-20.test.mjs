import { test } from 'node:test';
import assert from 'node:assert/strict';

import * as T from '../../../web/js/core/tints-pure.ts';

const DARK_GROUNDS = T.DARK_SCENE_BACKGROUNDS;
const LIGHT_GROUNDS = T.LIGHT_SCENE_BACKGROUNDS;

test('twenty colors per theme, each at least 0.07 OKLab apart from the others and never near gold', () => {
  for (const column of [T.SLOT_COLORS, T.SLOT_COLORS_LIGHT]) {
    assert.equal(column.length, 20);
    for (let i = 0; i < column.length; i += 1) {
      assert.ok(!T.nearGold(column[i]), `${column[i]} is near gold`);
      for (let j = i + 1; j < column.length; j += 1) {
        assert.ok(T.gap(column[i], column[j]) >= 0.07, `${column[i]} / ${column[j]} too close`);
      }
    }
  }
});

test('every color keeps 4.5:1 on the grounds of its theme', () => {
  for (const c of T.SLOT_COLORS) {
    for (const bg of DARK_GROUNDS) assert.ok(T.contrast(c, bg) >= 4.5, `${c} on ${bg}`);
  }
  for (const c of T.SLOT_COLORS_LIGHT) {
    for (const bg of LIGHT_GROUNDS) assert.ok(T.contrast(c, bg) >= 4.5, `${c} on ${bg}`);
  }
});

test('the palette lists the slots in the order of the spectrum, each slot once', () => {
  assert.equal(T.SLOT_DISPLAY_ORDER.length, 20);
  assert.deepEqual([...T.SLOT_DISPLAY_ORDER].sort((a, b) => a - b), T.SLOT_COLORS.map((_, i) => i));
  assert.equal(T.SLOT_DISPLAY_ORDER[0], 6);
});
