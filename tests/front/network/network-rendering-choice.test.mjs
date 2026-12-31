
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { keepRendering, keptRendering } from '../../../web/js/network/network-rendering-choice.ts';

const offered = ['circuit', 'partition'];

test('the view opens on the offered rendering chosen at the previous visit', () => {
  const kept = new Map();
  globalThis.localStorage = { getItem: (k) => kept.get(k) ?? null, setItem: (k, v) => { kept.set(k, v); } };
  assert.equal(keptRendering(offered), 'circuit');
  keepRendering('circuit');
  assert.equal(keptRendering(offered), 'circuit');
  keepRendering('epure');
  assert.equal(keptRendering(offered), 'circuit');
});

test('a browser that refuses storage keeps the default', () => {
  const refuse = () => { throw new Error('refused'); };
  globalThis.localStorage = { getItem: refuse, setItem: refuse };
  keepRendering('circuit');
  assert.equal(keptRendering(offered), 'circuit');
});
