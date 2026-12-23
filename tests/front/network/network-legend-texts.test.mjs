// Pure unit tests: the legend of the city says where the threads lie and what a lit column
// means (#2133). Reads the catalog of the Network screen in both languages.
//
// COMMAND (from the repository root):
//   node --test tests/front/network/network-legend-texts.test.mjs

import assert from 'node:assert/strict';
import { test } from 'node:test';

const { TEXTS } = await import(new URL('../../../web/js/i18n/i18n-network-pure.js', import.meta.url).href);

test('the city has its own thread legend in both languages', () => {
  assert.ok(TEXTS.fr['net.lg_g5_city'], 'fr key present');
  assert.ok(TEXTS.en['net.lg_g5_city'], 'en key present');
});

test('the city thread legend says the threads lie on the ground, not above the sessions', () => {
  const fr = TEXTS.fr['net.lg_g5_city'], en = TEXTS.en['net.lg_g5_city'];
  assert.match(fr, /au sol/);
  assert.doesNotMatch(fr, /au-dessus|étage/);
  assert.match(en, /on the ground/);
  assert.doesNotMatch(en, /above|upper plane/);
});

test('the city thread legend keeps the line and ring reading of the other legend', () => {
  assert.match(TEXTS.fr['net.lg_g5_city'], /trait épais = fil actif/);
  assert.match(TEXTS.en['net.lg_g5_city'], /thick line = active thread/);
});

test('the column legend of the city says a full, lit column is at work, in both languages', () => {
  assert.match(TEXTS.fr['net.lg_col_work'], /colonne pleine et éclairée = au travail/);
  assert.match(TEXTS.en['net.lg_col_work'], /full, lit column = at work/);
});

test('both languages keep the same network keys (parity of the new keys)', () => {
  for (const cle of ['net.lg_g5', 'net.lg_g5_city', 'net.lg_col_work']) {
    assert.equal(typeof TEXTS.fr[cle], 'string', `fr ${cle}`);
    assert.equal(typeof TEXTS.en[cle], 'string', `en ${cle}`);
  }
});
