import assert from 'node:assert/strict';
import { test as nodeTest } from 'node:test';

import { installFakeDom } from '../network/network-test-helpers.mjs';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
const test = (name, body) => nodeTest(name, async (t) => { try { await body(t); } finally { setAppLanguage('fr'); } });

const settle = () => new Promise((r) => setTimeout(r, 20));

test('loadSubscriptions refreshes the header plan ribbon (#2678)', async () => {
  const quotaCalls = [];
  const answer = (data) => ({
    ok: true,
    status: 200,
    headers: { get: () => 'application/json' },
    json: async () => data,
    text: async () => JSON.stringify(data),
  });
  const dom = installFakeDom({
    fetchHandler: async (url) => {
      const u = String(url);
      if (u.startsWith('/api/v3/ui/quotas')) {
        quotaCalls.push(u);
        return answer({
          tool_accounts: [{
            id: 1,
            provider: 'anthropic',
            label: 'Claude',
            machines: ['devbox'],
            availability: { available: true, excluded: false, reason: 'ready' },
            quotas: [{ window: 'week', utilization: 42, resets_at: '2099-01-08T21:00:00Z' }],
          }],
        });
      }
      if (u.startsWith('/api/v3/machines')) return answer({ tool_accounts: [], machines: [] });
      if (u.startsWith('/api/v3/ui/model-selection/panel')) return answer({ levels: [], accounts: [], newer_models: [] });
      if (u.startsWith('/api/v3/ui/model-selection')) return answer({ levels: {}, tool_accounts: [] });
      if (u.startsWith('/api/v3/ui/tool-accounts')) return answer({ tool_accounts: [] });
      return answer({});
    },
  });
  try {
    setAppLanguage('en');
    const ribbon = document.createElement('div');
    ribbon.id = 'forfaits';
    document.body.appendChild(ribbon);
    const view = document.createElement('div');
    view.id = 'view-abonnements';
    document.body.appendChild(view);

    const { loadSubscriptions } = await import('../../../web/js/subscriptions/subscriptions.ts');
    await loadSubscriptions();
    await settle();

    assert.ok(quotaCalls.length >= 2, `expected at least 2 /api/v3/ui/quotas calls, got ${quotaCalls.length}`);
    assert.match(ribbon.textContent || '', /42%/, 'header plan ribbon should render the fresh quota percentage');
  } finally {
    dom.restore();
  }
});
