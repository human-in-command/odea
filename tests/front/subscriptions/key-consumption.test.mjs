import test from 'node:test';
import assert from 'node:assert/strict';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { consumptionView, headerCostText } from '../../../web/js/plans/key-consumption-pure.ts';

setAppLanguage('en');

const period = (over = {}) => ({ period: '30d', tokens: 1500, cost_usd: 0.5, unpriced_models: [], ...over });
const measured = (...periods) => ({ state: 'measured', periods });

test('only an account reached by API key has a consumption', () => {
  assert.equal(consumptionView(null), null);
  assert.equal(headerCostText([{ consumption: null }]), null);
});

test('a key never used says so and shows no figure', () => {
  const view = consumptionView({ state: 'never_used', periods: [] });
  assert.equal(view.lines.length, 0);
  assert.equal(view.note, 'Never used through Odea');
  assert.equal(headerCostText([{ consumption: { state: 'never_used', periods: [] } }]), 'Never used through Odea');
});

test('an unreadable value never shows as zero', () => {
  const consumption = { state: 'unreadable', periods: [] };
  assert.doesNotMatch(`${consumptionView(consumption).note} ${headerCostText([{ consumption }])}`, /\$|0/);
});

test('the card gives tokens and cost for each period and says what is counted', () => {
  const view = consumptionView(measured(period({ period: 'today', tokens: 0, cost_usd: 0 }), period({ period: '7d' }), period()));
  assert.deepEqual(view.lines.map((line) => line.label), ['Today', 'Last 7 days', 'Last 30 days']);
  assert.match(view.lines[2].value, /^2 k tokens · \$0\.50$/);
  assert.match(view.note, /what went through Odea/);
  assert.equal(view.unpriced, null);
});

test('a model without a known price is named, never counted as zero', () => {
  const consumption = measured(period({ cost_usd: null, unpriced_models: ['mystery-1', ''] }));
  const view = consumptionView(consumption);
  assert.match(view.lines[0].value, /price unknown/);
  assert.match(view.unpriced, /mystery-1, unknown model/);
  assert.equal(headerCostText([{ consumption }]), 'price unknown over 30 days');
  const partial = measured(period({ unpriced_models: ['mystery-1'] }));
  assert.equal(headerCostText([{ consumption: partial }]), '$0.50 over 30 days, partial');
});
