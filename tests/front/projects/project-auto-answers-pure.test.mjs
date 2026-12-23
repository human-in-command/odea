// Pure unit tests: the automatic answer threshold of a project on its sheet — the choices it
// offers ("same as global" or one of the four values) and the body each one writes.
//
// COMMAND (from the repository root):
//   node --test tests/front/projects/project-auto-answers-pure.test.mjs

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const P = await import(fileURLToPath(new URL(
  '../../../web/js/projects/project-auto-answers-pure.js', import.meta.url)));

test('the sheet offers same as global first, then the four thresholds, strictest last', () => {
  assert.deepEqual([...P.PROJECT_CHOICES], ['same', 'never', 'from_95', 'from_90', 'from_80']);
});

test('a project that follows the global threshold (null) shows "same"', () => {
  assert.equal(P.projectChoice(null), 'same');
  assert.equal(P.projectChoice(undefined), 'same');
  assert.equal(P.projectChoice('from_80'), 'from_80');
  assert.equal(P.projectChoice('never'), 'never');
  assert.equal(P.projectChoice('from_70'), 'same', 'a value outside the closed list reads as same');
});

test('choosing same writes null, so the project follows the global threshold again', () => {
  assert.deepEqual(P.projectRequest('same'), { threshold: null });
});

test('choosing a threshold writes that value, above and below the global one alike', () => {
  for (const v of ['never', 'from_95', 'from_90', 'from_80']) {
    assert.deepEqual(P.projectRequest(v), { threshold: v });
  }
});

test('a choice outside the list writes nothing', () => {
  assert.equal(P.projectRequest('from_70'), null);
  assert.equal(P.projectRequest(''), null);
});
