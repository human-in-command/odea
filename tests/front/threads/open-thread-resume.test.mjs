import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const { resumeTargets } = await import(
  new URL('../../../web/js/core/core-pure.js', import.meta.url));

test('a return to the tab follows the open thread on the threads view, even when busy', () => {
  assert.deepEqual(resumeTargets('threads'), { openThread: true, screen: true });
});

test('other views reload their screen only; For You and no view reload nothing', () => {
  for (const view of ['reseau', 'sessions', 'machines', 'documents', 'consommation', 'postes']) {
    assert.deepEqual(resumeTargets(view), { openThread: false, screen: true }, view);
  }
  for (const view of ['pourtoi', null, undefined, '']) {
    assert.deepEqual(resumeTargets(view), { openThread: false, screen: false }, String(view));
  }
});
