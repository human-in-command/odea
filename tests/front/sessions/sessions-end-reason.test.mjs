// Pure unit tests for session end_reason labels (sessions-pure.js) and the
// system thread-removal line (events-lifecycle-pure.js) in FR and EN (GH #1164).
import test from 'node:test';
import assert from 'node:assert/strict';

import { setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.js';
import { END_KEYS, endLabel } from '../../../web/js/sessions/sessions-pure.js';
import { LIFECYCLE_RENDERERS } from '../../../web/js/events/events-lifecycle-pure.js';

function withLang(lang, fn) {
  setAppLanguage(lang);
  try {
    fn();
  } finally {
    setAppLanguage('fr');
  }
}

const EXPECTED_FR = {
  stop_requested: 'arrêtée',
  handoff: 'relevée',
  hibernated: 'mise en veille',
  session_left: 'partie d’elle-même',
  failed: 'en échec',
  expired: 'expirée',
  token_revoked: 'accès révoqué',
  detached: 'terminée',
  restarted: 'relancée',
};

const EXPECTED_EN = {
  stop_requested: 'stopped',
  handoff: 'handed over',
  hibernated: 'put to sleep',
  session_left: 'left by itself',
  failed: 'failed',
  expired: 'expired',
  token_revoked: 'access revoked',
  detached: 'ended',
  restarted: 'relaunched',
};

test('END_KEYS covers the closed list of 9 codes and every key exists in i18n', () => {
  assert.deepEqual(Object.keys(END_KEYS).sort(), Object.keys(EXPECTED_EN).sort());
  for (const lang of ['fr', 'en']) {
    withLang(lang, () => {
      for (const [code, key] of Object.entries(END_KEYS)) {
        const label = tp(key);
        assert.ok(label && label !== key, `missing i18n key ${key} (${code}) in ${lang}`);
      }
    });
  }
});

test('endLabel translates all 9 codes, null, and unknown in FR and EN', () => {
  withLang('fr', () => {
    for (const [code, want] of Object.entries(EXPECTED_FR)) {
      assert.equal(endLabel(code), want, `fr ${code}`);
    }
    assert.equal(endLabel(null), 'terminée');
    assert.equal(endLabel(undefined), 'terminée');
    assert.equal(endLabel('unknown_reason'), 'terminée');
  });

  withLang('en', () => {
    for (const [code, want] of Object.entries(EXPECTED_EN)) {
      assert.equal(endLabel(code), want, `en ${code}`);
    }
    assert.equal(endLabel(null), 'ended');
    assert.equal(endLabel(undefined), 'ended');
    assert.equal(endLabel('unknown_reason'), 'ended');
  });
});

test('thread removal line translates end_reason in FR and EN without raw codes', () => {
  const base = { cause: 'system', removed: 'odea-gemini@sentinel#aa4aj' };
  withLang('fr', () => {
    for (const [code, want] of Object.entries(EXPECTED_FR)) {
      const rendered = LIFECYCLE_RENDERERS.removed({ ...base, end_reason: code });
      assert.equal(rendered.texte, `aa4aj a quitté le fil : session ${want}`);
    }
    assert.equal(LIFECYCLE_RENDERERS.removed(base).texte, 'aa4aj a quitté le fil : session terminée');
    assert.equal(LIFECYCLE_RENDERERS.removed({ ...base, end_reason: null }).texte, 'aa4aj a quitté le fil : session terminée');
  });

  withLang('en', () => {
    for (const [code, want] of Object.entries(EXPECTED_EN)) {
      const rendered = LIFECYCLE_RENDERERS.removed({ ...base, end_reason: code });
      assert.equal(rendered.texte, `aa4aj left the thread: session ${want}`);
    }
    assert.equal(LIFECYCLE_RENDERERS.removed(base).texte, 'aa4aj left the thread: session ended');
    assert.equal(LIFECYCLE_RENDERERS.removed({ ...base, end_reason: null }).texte, 'aa4aj left the thread: session ended');
  });
});
