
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
  // Checkbox without a value attribute (sessions-shared.js): DOM returns
  // .value === "on" while defaultValue stays "" without any user click.
  assert.equal(N.touchedField({ type: 'checkbox', value: 'on', defaultValue: '',
    checked: false, defaultChecked: false }), false);
  assert.equal(N.touchedField({ type: 'checkbox', value: 'on', defaultValue: 'on',
    checked: true, defaultChecked: false }), true, 'checked by the user');
  assert.equal(N.touchedField({ type: 'radio', value: 'on', defaultValue: '',
    checked: false, defaultChecked: true }), true, 'unchecked by the user');
});

test('a field populated by code that sets its own defaultValue is not touched', () => {
  // Native selectors populated by code align defaultValue to the initial value.
  assert.equal(N.touchedField({ type: 'time', value: '09:30', defaultValue: '09:30' }), false);
  assert.equal(N.touchedField({ type: 'number', value: '3', defaultValue: '3' }), false);
  assert.equal(N.touchedField({ type: 'date', value: '', defaultValue: '' }), false);
});

test('a touched field reset to its default value is no longer touched', () => {
  assert.equal(N.touchedField({ type: 'text', value: 'relance', defaultValue: 'relance' }), false);
});

test('an unknown input type falls back to comparing value against defaultValue', () => {
  assert.equal(N.touchedField({ type: 'search', value: 'x', defaultValue: '' }), true);
  assert.equal(N.touchedField({ type: 'search', value: '', defaultValue: '' }), false);
});
