import assert from 'node:assert/strict';
import { test } from 'node:test';

const I = await import('../../../web/js/i18n/i18n-pure.ts');
const R = await import('../../../web/js/core/refusal-texts-pure.ts');

const KEYS = [...R.REFUSAL_CODES.flatMap((code) => [`refusal.${code}`, `refusal.${code}.todo`]),
  'refusal.setting_changed', 'refusal.setting_changed.todo'];

test('every refusal code of the list has its French and English texts', () => {
  for (const lang of ['fr', 'en']) {
    for (const key of KEYS) {
      const text = I.DICT[lang][key];
      assert.equal(typeof text, 'string', `${lang} misses ${key}`);
      assert.ok(text.trim().length > 0, `${lang} has an empty ${key}`);
    }
  }
});

test('a listed refusal is translated by its code, and the setting change whatever its code', () => {
  const listed = R.translatedRefusal('service_unavailable', 'Some English why.', 'Some English hint.');
  assert.deepEqual(listed, { why: I.tp('refusal.service_unavailable'), whatToDo: I.tp('refusal.service_unavailable.todo') });
  const changed = R.translatedRefusal('invalid_account', 'This setting changed since the request.', 'Nothing changed. Reload For You.');
  assert.deepEqual(changed, { why: I.tp('refusal.setting_changed'), whatToDo: I.tp('refusal.setting_changed.todo') });
});

test('a refusal outside the list stays as the server wrote it', () => {
  assert.equal(R.translatedRefusal('not_found', 'The thread is gone.', 'Reload.'), null);
  assert.equal(R.refusalLine({ error: 'not_found', why: 'The thread is gone.', what_to_do: 'Reload.' }, 'fallback'), 'The thread is gone. Reload.');
  assert.equal(R.refusalLine({}, 'fallback'), 'fallback');
});
