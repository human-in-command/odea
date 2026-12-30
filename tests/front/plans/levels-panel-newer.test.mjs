
import assert from 'node:assert/strict';
import { afterEach, beforeEach, test } from 'node:test';

import { newerModelLines } from '../../../web/js/plans/levels-panel-newer-pure.ts';
import { scopeLabel } from '../../../web/js/plans/plan-metering-core-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

const OFFER = {
  tool: 'claude-code', provider: 'anthropic', rank: 40, model: 'claude-opus-5-7', used: 'claude-opus-5-6',
  choice_id: 'claude-opus-5-7', machines: 2, machines_total: 2,
  price_input_per_m: null, price_output_per_m: null, context_window: null,
};
const lines = (offer, rank = 40) => newerModelLines({ newer_models: [offer] }, rank, new Map([['anthropic', 'Claude']]));

beforeEach(() => setAppLanguage('en'));

afterEach(() => setAppLanguage('fr'));

test('a level says which model is available and which is used', () => {
  const [line] = lines(OFFER);
  assert.equal(line.text, 'Opus 5.7 is available, Opus 5.6 is used');
  assert.equal(line.account, 'Claude');
  assert.equal(line.price, 'Price unknown');
  assert.equal(line.machines, '');
});

test('another level shows nothing', () => {
  assert.deepEqual(lines(OFFER, 30), []);
  assert.deepEqual(newerModelLines(null, 40, null), []);
});

test('machines without the model are told before the click', () => {
  const [line] = lines({ ...OFFER, machines: 1, machines_total: 3 });
  assert.match(line.machines, /1 of 3 machines.*other 2 will have no model left/);
});

test('a price is shown only when the server gives it with the context window', () => {
  const priced = { ...OFFER, price_input_per_m: 15, price_output_per_m: 75 };
  assert.equal(lines(priced)[0].price, 'Price unknown');
  assert.match(lines({ ...priced, context_window: 1000000 })[0].price, /\$15.*\$75.*context 1 M/);
});

test('the buttons send the served values', () => {
  const [line] = lines({ ...OFFER, choice_id: 'claude-opus-5-7-high' });
  assert.deepEqual(line.use, { choices: [{ tool: 'claude-code', provider: 'anthropic', rank: 40, model_id: 'claude-opus-5-7-high' }] });
  assert.deepEqual(line.keep, { tool: 'claude-code', provider: 'anthropic', rank: 40, model: 'claude-opus-5-7' });
});

test('the line is written in French too', () => {
  setAppLanguage('fr');
  assert.equal(lines(OFFER)[0].text, 'Opus 5.7 est disponible, Opus 5.6 est utilisé');
});

test('a newer model of a multi-quota provider sends its quota and names it', () => {
  const [line] = lines({ ...OFFER, quota_key: 'claude-gpt' });
  assert.deepEqual(line.use, { choices: [{ tool: 'claude-code', provider: 'anthropic', rank: 40, model_id: 'claude-opus-5-7', quota_key: 'claude-gpt' }] });
  assert.equal(line.account, `Claude · ${scopeLabel('claude-gpt')}`);
  assert.notEqual(scopeLabel('claude-gpt'), 'claude-gpt');
});

