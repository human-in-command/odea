import { test } from 'node:test';
import assert from 'node:assert/strict';

import { mermaidKey, mermaidStale } from '../../../web/js/messages/mermaid-theme-pure.js';

test('the key changes with the palette alone, and not otherwise', () => {
  assert.notEqual(mermaidKey('sombre', 'editorial'), mermaidKey('sombre', 'emeraude'));
  assert.equal(mermaidKey('clair', 'forge'), mermaidKey('clair', 'forge'));
  assert.equal(mermaidKey('clair', null), mermaidKey('clair', undefined));
});

test('a block drawn for the palette in use is left alone', () => {
  const key = mermaidKey('sombre', 'editorial');
  assert.equal(mermaidStale({ metat: 'rendu', mtheme: key }, key), false);
});

test('a block drawn for the same theme but another palette is drawn again', () => {
  const drawn = mermaidKey('sombre', 'emeraude');
  assert.equal(mermaidStale({ metat: 'rendu', mtheme: drawn }, mermaidKey('sombre', 'editorial')), true);
});

test('a block drawn for another theme is drawn again; a new or a running one is not stolen', () => {
  assert.equal(mermaidStale({ metat: 'rendu', mtheme: mermaidKey('clair', 'forge') }, mermaidKey('sombre', 'forge')), true);
  assert.equal(mermaidStale({}, mermaidKey('sombre', 'forge')), true);
  assert.equal(mermaidStale({ metat: 'encours' }, mermaidKey('sombre', 'forge')), false);
});
