
import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const FY = await import(STATIC + 'js/for-you/for-you-pure.ts');
const { setAppLanguage, tp } = await import(STATIC + 'js/i18n/i18n-pure.ts');

test('factorLine words each change in the active language', () => {
  const code = { kind: 'code', action: 'changed', label: null };
  try {
    setAppLanguage('fr');
    assert.equal(FY.factorLine(code), 'Code personnel changé');
    assert.equal(FY.factorLine({ kind: 'passkey', action: 'added', label: 'Phone' }), 'Passkey ajoutée (Phone)');
    setAppLanguage('en');
    assert.equal(FY.factorLine(code), 'Personal code changed');
    assert.equal(FY.factorLine({ kind: 'passkey', action: 'removed', label: null }), 'Passkey removed');
    assert.equal(FY.factorLine({ kind: 'passkey', action: 'changed', label: null }), 'Sign-in method changed');
  } finally {
    setAppLanguage('fr');
  }
});

test('factorReminderKey never asks the administrator to tell the administrator', () => {
  assert.equal(FY.factorReminderKey('passkey', false), 'pt.factor_reminder');
  assert.equal(FY.factorReminderKey('passkey', true), 'pt.factor_reminder');
  try {
    setAppLanguage('en');
    assert.match(tp(FY.factorReminderKey('code', false)), /tell the administrator/);
    assert.doesNotMatch(tp(FY.factorReminderKey('code', true)), /administrator/);
  } finally {
    setAppLanguage('fr');
  }
});
