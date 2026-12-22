// Pure unit tests for the identity line of a session (#1642): which catalog key
// each identity_proof value maps to, and the text of that key in FR and EN.
import test from 'node:test';
import assert from 'node:assert/strict';

import { setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.js';
import { identityProofKey } from '../../../web/js/sessions/sessions-pure.js';

function withLang(lang, fn) {
  setAppLanguage(lang);
  try {
    fn();
  } finally {
    setAppLanguage('fr');
  }
}

test('each known identity_proof value has its own catalog key', () => {
  assert.equal(identityProofKey('session_secret'), 'ss.identity_session_secret');
  assert.equal(identityProofKey('machine_token'), 'ss.identity_machine_token');
  assert.notEqual(identityProofKey('session_secret'), identityProofKey('machine_token'));
});

test('an unknown or missing identity_proof shows nothing', () => {
  for (const value of ['', 'SESSION_SECRET', 'token', 'constructor', '__proto__', null, undefined]) {
    assert.equal(identityProofKey(value), null, `value ${JSON.stringify(value)}`);
  }
});

test('the identity line reads in English', () => {
  withLang('en', () => {
    assert.equal(tp(identityProofKey('session_secret')), "Identity: the session's own secret");
    assert.equal(tp(identityProofKey('machine_token')), 'Identity: machine token (connector to update)');
  });
});

test('the identity line reads in French', () => {
  withLang('fr', () => {
    assert.equal(tp(identityProofKey('session_secret')), 'Identité : le secret propre à la session');
    assert.equal(tp(identityProofKey('machine_token')), 'Identité : jeton de machine (connecteur à mettre à jour)');
  });
});
