// the chosen rendering of the Network view is kept from one visit to the next
// (network-rendering-choice.js), and only a rendering still offered is taken back.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { keepRendering, keptRendering } from '../../../web/js/network/network-rendering-choice.js';

const offered = ['epure', 'city', 'forest'];

test('the view opens on the offered rendering chosen at the previous visit', () => {
  const kept = new Map();
  globalThis.localStorage = { getItem: (k) => kept.get(k) ?? null, setItem: (k, v) => { kept.set(k, v); } };
  assert.equal(keptRendering(offered), 'epure');
  keepRendering('city');
  assert.equal(keptRendering(offered), 'city');
  keepRendering('ilots');
  assert.equal(keptRendering(offered), 'epure');
});

test('a browser that refuses storage keeps the default', () => {
  const refuse = () => { throw new Error('refused'); };
  globalThis.localStorage = { getItem: refuse, setItem: refuse };
  keepRendering('city');
  assert.equal(keptRendering(offered), 'epure');
});
