
import { test as nodeTest } from 'node:test';
import assert from 'node:assert/strict';
import { cleanButton } from '../../../web/js/sessions/sessions-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

const test = (name, body) => nodeTest(name, () => {
  setAppLanguage('fr');
  return body();
});

test('N counts those whose end can be sent', () => {
  const b = cleanButton(['process', 'process', 'odea_only', 'non', 'demandee']);
  assert.deepEqual(b, { n: 3, libelle: 'Terminer les 3', desactive: false });
});

test('a single one: "Terminer la session"', () => {
  assert.equal(cleanButton(['non', 'process']).libelle, 'Terminer la session');
});

test('none terminable: disabled, and it says so', () => {
  assert.deepEqual(cleanButton(['non', 'demandee']), { n: 0, libelle: 'Aucune ne peut être terminée', desactive: true });
  assert.equal(cleanButton([]).desactive, true);
});
