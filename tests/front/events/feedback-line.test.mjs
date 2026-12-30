import { test } from 'node:test';
import assert from 'node:assert/strict';
import { documentText } from '../../../web/js/events/events-documents-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

const sent = { actor: { name: 'Alice' }, title: 'Plan', deck: true, feedback: true };

test('the line about an answer says its counts in the language of the interface', () => {
  const answered = { ...sent, summary: '2 kept · 1 remark', remarks: 1, tally: [{ key: 'kept', label: 'Keep', count: 2 }] };
  setAppLanguage('fr');
  assert.match(documentText(answered), /\(2 \S+ · 1 remarque\)$/);
  assert.match(documentText({ ...sent, summary: '3 remarks', remarks: 3 }), /\(3 remarques\)$/);
  setAppLanguage('en');
  assert.match(documentText(answered), /\(2 \S+ · 1 remark\)$/);
  assert.match(documentText({ ...sent, summary: '1 remark' }), /\(1 remark\)$/, 'a line written before keeps its text');
  setAppLanguage('fr');
});
