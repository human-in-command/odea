// "livraison bloquée", the shared text (pure module).
import test from 'node:test';
import assert from 'node:assert/strict';
import { blockedText } from '../../../web/js/core/core-pure.js';

test('blockedText: plain reason when blocked, null otherwise', () => {
  assert.equal(blockedText({ delivery_blocked: { reason: 'hors dépôt git' } }), 'livraison bloquée : hors dépôt git');
  assert.equal(blockedText({ delivery_blocked: null }), null);
  assert.equal(blockedText(null), null);
});
