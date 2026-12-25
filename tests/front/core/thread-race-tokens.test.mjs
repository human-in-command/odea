
import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const dossier = '../../../web/js/';
const { createRaceTokens } = await import(
  fileURLToPath(new URL(dossier + 'core/core-pure.js', import.meta.url))
);

test('createRaceTokens: switching A -> B immediately invalidates A', () => {
  const course = createRaceTokens();
  const perimeA = course.nouveau(10);
  assert.equal(perimeA(10), false);
  assert.equal(perimeA(20), true);
  assert.equal(perimeA(null), true);

  const perimeB = course.nouveau(20);
  assert.equal(perimeA(20), true);
  assert.equal(perimeB(20), false);
});

test('createRaceTokens: quick round trip A -> B -> A invalidates the first A', () => {
  const course = createRaceTokens();
  const perimeA1 = course.nouveau(10);
  const perimeB = course.nouveau(20);
  const perimeA2 = course.nouveau(10);

  assert.equal(perimeA1(10), true);
  assert.equal(perimeB(10), true);
  assert.equal(perimeA2(10), false);
});

test('createRaceTokens: double reload of the same thread keeps only the latest', () => {
  const course = createRaceTokens();
  const premier = course.nouveau(42);
  const second = course.nouveau(42);
  assert.equal(premier(42), true);
  assert.equal(second(42), false);
});
