// the bottom of the Network scene (#2186): the time strip leaves the thread counter visible at
// its right, and the message without WebGL reads title above text.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const css = (name) => readFileSync(new URL(`../../../web/css/${name}.css`, import.meta.url), 'utf8');
const mobile = css('network-mobile'), cockpit = css('network-cockpit'), view = css('network-view');
const px = (text, rule) => Number(rule.exec(text)[1]);

test('the counter has a bounded width that the time strip leaves free', () => {
  const widest = px(mobile, /\.ov-stats \{[^}]*max-width: (\d+)px/);
  const offset = px(mobile, /\.ov-stats \{[^}]*right: (\d+)px/);
  // from 900 to 1279 px the strip stops at a fixed distance from the right
  for (const sheet of [mobile, cockpit]) {
    const kept = px(sheet, /max-width: 1279px\)[\s\S]*?\.ov-timeline \{[^}]*?right: (\d+)px/);
    assert.ok(kept >= widest + offset, `${kept}px for a counter of ${widest + offset}px`);
  }
  // from 1280 px it is centred, `calc(100% - N px)` wide: N/2 stays free on each side
  const taken = px(mobile, /\.ov-timeline \{[^}]*width: min\(760px, calc\(100% - (\d+)px\)\)/);
  assert.ok(taken / 2 >= widest + offset);
});

test('without WebGL the title sits above the text', () => {
  assert.match(view, /\.no-webgl \{[^}]*flex-direction: column/);
});
