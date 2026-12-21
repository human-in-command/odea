// Unit tests: the refresh of the lists that live on their own. The tick of the views
// (app.js, POLL_MS) skips a "busy" view — a touched field, an open confirmation.
// `busy` judged a touched field by `value !== defaultValue`: a field FILLED BY THE
// CODE (the "Programmer un réveil" form, `remettre()` at its construction) and a
// CHECKBOX without a `value` attribute (the DOM default is "on", `defaultValue`
// stays "") counted as touched, without any action having come: the poll of the
// thread list never restarted while an open thread (its Réveils card) was displayed,
// nor did the Sessions view (its termination boxes). The rule is here: `champTouche`
// (core-pure.js) — a box is judged by its checked state, a field set by the code also
// sets its own reference.
//
// COMMAND (from the repository root):
//   node --test tests/front/core/touched-field-refresh.test.mjs
//
// core-pure.js imports nothing: the fields here are fake objects, without DOM.

import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const N = await import(fileURLToPath(
  new URL('../../../web/js/core/core-pure.js', import.meta.url)));

test('a text field typed by the user counts as touched', () => {
  assert.equal(N.touchedField({ type: 'text', value: 'bonjour', defaultValue: '' }), true);
  assert.equal(N.touchedField({ type: 'text', value: '', defaultValue: '' }), false);
});

test('a checkbox without a value attribute is not spuriously marked touched', () => {
  // The `ss-slot` case (sessions.js): the `value` attribute is missing, the DOM returns
  // `.value` as "on" while `defaultValue` stays "" — the former test said they were
  // different, without any click.
  assert.equal(N.touchedField({ type: 'checkbox', value: 'on', defaultValue: '',
    checked: false, defaultChecked: false }), false);
  assert.equal(N.touchedField({ type: 'checkbox', value: 'on', defaultValue: 'on',
    checked: true, defaultChecked: false }), true, 'checked by the user');
  assert.equal(N.touchedField({ type: 'radio', value: 'on', defaultValue: '',
    checked: false, defaultChecked: true }), true, 'unchecked by the user');
});

test('a field populated by code that sets its own defaultValue is not touched', () => {
  // The case of the wake-up form: `remettre()` fills the native selectors and aligns
  // `defaultValue` — the new form is the clean state.
  assert.equal(N.touchedField({ type: 'time', value: '09:30', defaultValue: '09:30' }), false);
  assert.equal(N.touchedField({ type: 'number', value: '3', defaultValue: '3' }), false);
  assert.equal(N.touchedField({ type: 'date', value: '', defaultValue: '' }), false);
});

test('a touched field reset to its default value is no longer touched', () => {
  // The scheduling cancelled: closing the panel resets the fields, the poll restarts —
  // it only stays frozen if the user types.
  assert.equal(N.touchedField({ type: 'text', value: 'relance', defaultValue: 'relance' }), false);
});

test('an unknown input type falls back to comparing value against defaultValue', () => {
  assert.equal(N.touchedField({ type: 'search', value: 'x', defaultValue: '' }), true);
  assert.equal(N.touchedField({ type: 'search', value: '', defaultValue: '' }), false);
});
