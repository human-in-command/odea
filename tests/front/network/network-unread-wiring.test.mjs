import assert from 'node:assert/strict';
import { test } from 'node:test';

import { installFakeDom } from './network-test-helpers.mjs';

const STATIC = new URL('../../../web/', import.meta.url).href;

test('loadNetwork and networkActivity wire overview and recent unread into #ov-unread', async () => {
  let overviewUnread = ['project_index'];
  const env = installFakeDom({
    fetchHandler: async (url) => {
      if (String(url).includes('/api/v3/ui/overview')) {
        return {
          ok: true,
          status: 200,
          headers: new Headers(),
          json: async () => ({
            unread: overviewUnread,
            sharing: { active: false },
            teams: [],
            window: {
              hours: 24,
              buckets: 12,
              bucket_min: 120,
              counts: { listening: 0, busy: 0, silent: 0, humans: 0, threads: 0, messages: 0 },
              sessions: [],
              threads: [],
              humans: [],
              guests: [],
            },
          }),
        };
      }
      return {
        ok: true,
        status: 200,
        headers: new Headers(),
        json: async () => ({ start: '2026-12-21T00:00:00Z', step_min: 5, sessions: [] }),
      };
    },
    mediaMatches: (q) => q.includes('max-width: 899px'),
  });
  try {
    const dom = env.mountNetworkDom();
    const stateMod = await import(STATIC + 'js/shell/state.js');
    const netMod = await import(STATIC + 'js/network/network.js');
    const { networkActivity } = await import(STATIC + 'js/network/network-electrons.js');
    const { setAppLanguage } = await import(STATIC + 'js/i18n/i18n-pure.js');
    setAppLanguage('en');
    stateMod.setCurrent('reseau');

    await netMod.loadNetwork();
    assert.equal(dom.unread.hidden, false);
    assert.match(dom.unread.textContent, /projects/);

    networkActivity({ items: [], deliveries: [], last_id: 100, unread: ['last_messages'] }, true);
    assert.equal(dom.unread.hidden, false);
    assert.match(dom.unread.textContent, /projects/);
    assert.match(dom.unread.textContent, /session details/);

    overviewUnread = [];
    await netMod.loadNetwork();
    assert.equal(dom.unread.hidden, false);
    assert.doesNotMatch(dom.unread.textContent, /projects/);
    assert.match(dom.unread.textContent, /session details/);

    networkActivity({ items: [], deliveries: [], last_id: 101, unread: [] }, false);
    assert.equal(dom.unread.hidden, true);
    assert.equal(dom.unread.textContent, '');
  } finally {
    env.restore();
  }
});
