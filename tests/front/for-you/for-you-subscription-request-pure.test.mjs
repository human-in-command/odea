import assert from 'node:assert/strict';
import test from 'node:test';
import {
  asksKey, keyRequestLines, modeConsequenceKeys, requestAwaitsAnswer, settingValueKey,
} from '../../../web/js/for-you/for-you-subscription-request-pure.ts';

const card = { id: 1, state: 'pending', setting: 'entrust_key', label: 'Alice', machine: 'box', stops_tools: [] };

test('the card says where the key is, where it will serve and that it is one-way', () => {
  assert.equal(asksKey(card), true);
  assert.deepEqual(keyRequestLines(card).map((line) => line.key), ['ke.found', 'ke.everywhere', 'ke.one_way']);
});

test('tools that would lose the key are named before the yes', () => {
  const lines = keyRequestLines({ ...card, stops_tools: ['one', 'two'] });
  assert.equal(lines.at(-1).key, 'ke.stops');
  assert.equal(lines.at(-1).values.tools, 'one, two');
});

test('an accepted request has nothing left to answer', () => {
  assert.equal(requestAwaitsAnswer(card), true);
  assert.equal(requestAwaitsAnswer({ ...card, state: 'approved' }), false);
});

test('a paid subscription put back in auto says its credit can be spent', () => {
  const mode = { ...card, setting: 'mode', value_before: 'manual', value: 'auto', paid: true };
  assert.deepEqual(modeConsequenceKeys(mode), ['sr.mode_auto', 'sr.paid']);
  assert.deepEqual(modeConsequenceKeys({ ...mode, paid: false }), ['sr.mode_auto']);
  assert.deepEqual(modeConsequenceKeys({ ...mode, value: 'manual' }), ['sr.mode_manual']);
  assert.deepEqual(modeConsequenceKeys({ ...mode, setting: 'prompt_cache_ttl', value: '1h' }), []);
});

test('closed values are translated, tool names and durations are shown as they are', () => {
  assert.equal(settingValueKey('mode', 'suspended'), 'abonnements.arb_suspended');
  assert.equal(settingValueKey('preferred_tool', 'none'), 'sr.no_tool');
  assert.equal(settingValueKey('prompt_cache_ttl', 'default'), 'sr.default_ttl');
  assert.equal(settingValueKey('prompt_cache_ttl', '1h'), null);
});
