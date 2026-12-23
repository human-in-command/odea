// Pure unit tests: the legend texts follow the rendering in use (#2133). The Plain (épuré) and
// City renderings are both offered, and the legend is built once: its thread and column lines
// must be chosen per rendering, at each switch. The flags below are those of the renderings
// (network-render-plain.js: g5; network-render-city.js: city, on top of Plain).
//
// COMMAND (from the repository root):
//   node --test tests/front/network/network-legend-pure.test.mjs

import assert from 'node:assert/strict';
import { test } from 'node:test';

const L = await import(new URL('../../../web/js/network/network-legend-pure.js', import.meta.url).href);
const { TEXTS } = await import(new URL('../../../web/js/i18n/i18n-network-pure.js', import.meta.url).href);
const { threadsLegendKey, columnLegendKey } = L;

const EPURE = { epure: true, g5: true, city: false };
const VILLE = { epure: true, g5: true, city: true };
const SANS_G5 = { epure: false, g5: false, city: false };

test('the Plain rendering keeps the thread text that says they float above the sessions', () => {
  assert.equal(threadsLegendKey(EPURE), 'net.lg_g5');
  assert.match(TEXTS.fr['net.lg_g5'], /au-dessus de leurs sessions/);
});

test('the city shows its own thread text, not the Plain one', () => {
  assert.equal(threadsLegendKey(VILLE), 'net.lg_g5_city');
  assert.notEqual(threadsLegendKey(VILLE), threadsLegendKey(EPURE));
});

test('a rendering without the g5 layout shows no thread line', () => {
  assert.equal(threadsLegendKey(SANS_G5), null);
});

test('the forest, which draws no thread yet, shows no thread line', () => {
  // the forest is the city's flags plus `forest` (network-render-city.js)
  const FORET = { ...VILLE, forest: true };
  assert.equal(threadsLegendKey(FORET), null);
  assert.equal(threadsLegendKey(VILLE), 'net.lg_g5_city', 'the city keeps its line');
});

test('the column line says what a column means in each rendering', () => {
  assert.equal(columnLegendKey(VILLE), 'net.lg_col_work');
  assert.equal(columnLegendKey(EPURE), 'net.lg_col_ctx');
  assert.equal(columnLegendKey(SANS_G5), 'net.lg_size_msgs');
});

test('the forest has its own column line: its height is time, not work', () => {
  const FORET = { ...VILLE, forest: true };
  assert.equal(columnLegendKey(FORET), 'net.lg_col_forest');
  assert.match(TEXTS.en['net.lg_col_forest'], /height = time/);
  assert.match(TEXTS.fr['net.lg_col_forest'], /hauteur de la tige = l’heure/);
});

test('every key the choice can return exists in both languages', () => {
  const keys = [threadsLegendKey(EPURE), threadsLegendKey(VILLE),
    columnLegendKey(EPURE), columnLegendKey(VILLE), columnLegendKey(SANS_G5),
    columnLegendKey({ ...VILLE, forest: true })];
  for (const key of keys) {
    assert.equal(typeof TEXTS.fr[key], 'string', `fr ${key}`);
    assert.equal(typeof TEXTS.en[key], 'string', `en ${key}`);
  }
});

test('switching Plain to City and back changes the thread text both ways', () => {
  // the order of the switch in the toolbar: the rendering changes, then the texts are chosen
  const suite = [EPURE, VILLE, EPURE].map((r) => threadsLegendKey(r));
  assert.deepEqual(suite, ['net.lg_g5', 'net.lg_g5_city', 'net.lg_g5']);
});
