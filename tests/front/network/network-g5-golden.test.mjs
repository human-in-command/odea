// Bit-exact golden tests for deterministic layoutG5 (clock injected): any moved pixel fails.
// Cold fixtures (tests/front/fixtures/g5-*.json) were captured after ordering islands around the human.

import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { layoutG5 } from '../../../web/js/network/network-g5-pure.js';

const DIR = fileURLToPath(new URL('../fixtures/', import.meta.url));

const canon = (v) => {
  if (v instanceof Map) return { __map: [...v.entries()].map(([k, val]) => [canon(k), canon(val)]) };
  if (Array.isArray(v)) return v.map(canon);
  if (v && typeof v === 'object') {
    const out = {};
    for (const k of Object.keys(v).sort()) out[k] = canon(v[k]);
    return out;
  }
  return v;
};

const files = readdirSync(DIR).filter((f) => f.startsWith('g5-') && f.endsWith('.json'));
assert.ok(files.length >= 6, `expected the g5 fixtures, found ${files.length}`);

for (const f of files) {
  const fx = JSON.parse(readFileSync(DIR + f, 'utf8'));
  test(`layoutG5 keeps the drawn positions to the pixel (${fx.name})`, () => {
    let memory = null;
    fx.steps.forEach((step, i) => {
      const out = layoutG5(step.entry, memory ? { ...step.settings, memory } : step.settings);
      assert.deepEqual(canon(out), step.expected, `step ${i + 1} of ${fx.name} moved`);
      memory = out.memory;
    });
  });
}
