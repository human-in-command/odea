
import assert from 'node:assert/strict';
import { test } from 'node:test';

import { installFakeDom } from '../network/network-test-helpers.mjs';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

const OFFER = {
  tool: 'claude-code', provider: 'anthropic', rank: 40, model: 'claude-opus-5-7', used: 'claude-opus-5-6',
  choice_id: 'claude-opus-5-7', machines: 1, machines_total: 1,
  price_input_per_m: null, price_output_per_m: null, context_window: null,
};

const settle = () => new Promise((r) => setTimeout(r, 10));

test('a handled offer disappears from the open panel, whichever button was used', async () => {
  let offered = true;
  const sent = [];
  const answer = (data) => ({
    ok: true, status: 200, headers: { get: () => 'application/json' },
    json: async () => data, text: async () => JSON.stringify(data),
  });
  const dom = installFakeDom({ fetchHandler: async (url, init) => {
    const u = String(url);
    const method = (init && init.method) || 'GET';
    if (method !== 'GET') {
      sent.push(`${method} ${u}`);
      offered = false;
      return answer({});
    }
    if (u.includes('/model-selection/panel')) {
      return answer({ levels: [{ rank: 40, reason: '', chosen: null, candidates: [] }], accounts: [], newer_models: offered ? [OFFER] : [] });
    }
    if (u.includes('/model-selection')) return answer({ levels: { 40: { rank: 40 } }, tool_accounts: [] });
    return answer({
      tool_accounts: [{ id: 1, provider: 'anthropic', label: 'Claude', machines: ['devbox'],
        quotas: [{ window: 'week', utilization: 50, resets_at: '2099-01-08T21:00:00Z' }] }],
      items: [],
    });
  } });
  try {
    const host = document.createElement('div');
    host.id = 'forfaits';
    document.body.appendChild(host);
    const { refreshPlans } = await import('../../../web/js/plans/plans.ts');
    setAppLanguage('en');
    await refreshPlans();
    await settle();
    host.querySelector('.pl-levels-btn').click();
    await settle();

    for (const [index, request] of [[0, 'PUT /api/v3/ui/model-selection/levels'], [1, 'POST /api/v3/ui/model-selection/hidden-newer-models']]) {
      const box = host.querySelector('.lv-newer');
      assert.ok(box, 'the offer is shown');
      box.querySelectorAll('button')[index].click();
      await settle();
      assert.equal(sent.at(-1), request);
      assert.equal(host.querySelector('.lv-newer'), null, `the offer is gone after ${request}`);

      offered = true;
      await refreshPlans();
      await settle();
    }
    host.querySelector('.pl-levels-btn').click();
    assert.equal(host.querySelector('.pl-pop'), null, 'the panel is closed for the next file');
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});
