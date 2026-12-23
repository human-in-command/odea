// Pure unit tests: what the card of a cut tool shows of its reconnection, step by
// step.
//
// COMMAND (from the repository root):
//   node --test tests/front/for-you/reconnect-card.test.mjs

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { reconnectState } from '../../../web/js/for-you/for-you-pure.js';

test('without a flow: the Reconnect button', () => {
  assert.deepEqual(reconnectState(null, 'host'),
    { view: 'bouton', button: 'Reconnecter', line: '', follow: false });
});

test('in-progress steps follow one another, the page then the code', () => {
  assert.equal(reconnectState({ step: 'request' }, 'host').line, 'Lancement du login sur host…');
  const reqAlias = reconnectState({ step: 'requested' }, 'host');
  assert.equal(reqAlias.view, 'attente');
  assert.equal(reqAlias.follow, true);
  assert.equal(reqAlias.line, 'Lancement du login sur host…');
  const lien = reconnectState({ step: 'link', awaiting_code: true }, 'host');
  assert.equal(lien.view, 'lien');
  assert.ok(lien.code && lien.follow && lien.cancel);
  // ZCode, Cursor: nothing to copy back, the machine waits for the login to finish.
  const attente = reconnectState({ step: 'link', awaiting_code: false }, 'host');
  assert.equal(attente.code, false);
  assert.match(attente.line, /J’attends/);
  assert.match(attente.line, /la carte se fermera seule/);
  const v = reconnectState({ step: 'verification' }, 'host');
  assert.equal(v.view, 'attente');
  assert.equal(v.cancel, false);
});

test('outcomes: done, failure to retry', () => {
  const f = reconnectState({ step: 'done', message: 'Claude est reconnecté' }, 'host');
  assert.equal(f.view, 'fait');
  assert.equal(f.follow, false);
  assert.match(f.line, /^✓ Claude est reconnecté/);
  const e = reconnectState({ step: 'failed', message: 'le code n’a pas été accepté' }, 'host');
  assert.deepEqual([e.view, e.button, e.error, e.line],
    ['bouton', 'Recommencer', true, 'Échec : le code n’a pas été accepté']);
  assert.equal(reconnectState({ step: 'cancelled' }).error, false);
  assert.equal(reconnectState({ step: 'expired', message: 'aucun code collé à temps' }).line,
    'Expiré : aucun code collé à temps');
});
