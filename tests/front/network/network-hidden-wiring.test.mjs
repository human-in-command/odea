import assert from 'node:assert/strict';
import { test } from 'node:test';

import { installFakeDom } from './network-test-helpers.mjs';

const STATIC = new URL('../../../web/', import.meta.url).href;
const flush = async () => { for (let i = 0; i < 10; i++) await new Promise((resolve) => { setImmediate(resolve); }); };

test('hidden tab reloads fetch nothing, and return fires one catch-up (#2528)', async (t) => {
  const calls = { overview: 0, history: 0 };
  const tick = async () => { t.mock.timers.tick(0); await flush(); };
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const env = installFakeDom({
    fetchHandler: async (url) => {
      const u = String(url);
      if (u.includes('/api/v3/ui/overview')) calls.overview++;
      if (u.includes('/api/v3/activity/history')) calls.history++;
      return {
        ok: true,
        status: 200,
        headers: new Headers(),
        json: async () => (u.includes('/api/v3/ui/overview')
          ? {
            unread: [],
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
          }
          : { start: '2026-12-21T00:00:00Z', step_min: 5, sessions: [] }),
      };
    },
    mediaMatches: (q) => q.includes('max-width: 899px'),
  });
  try {
    const dom = env.mountNetworkDom();
    const stateMod = await import(STATIC + 'js/shell/state.ts');
    const netMod = await import(STATIC + 'js/network/network.ts');
    const { setAppLanguage } = await import(STATIC + 'js/i18n/i18n-pure.ts');
    setAppLanguage('en');
    stateMod.setCurrent('reseau');

    await netMod.loadNetwork();
    assert.equal(calls.overview, 1);

    env.doc.hidden = true;
    await netMod.loadNetwork();
    await netMod.loadNetwork();
    await netMod.loadNetwork();
    assert.equal(calls.overview, 1);
    const historyWhileVisible = calls.history;

    env.doc.hidden = false;
    env.doc.dispatchEvent({ type: 'visibilitychange' });
    await tick();
    assert.equal(calls.overview, 2);

    env.doc.hidden = true;
    env.doc.hidden = false;
    env.doc.dispatchEvent({ type: 'visibilitychange' });
    await tick();
    assert.equal(calls.overview, 2);
    assert.ok(calls.history >= historyWhileVisible);

    dom.app.hidden = true;
    await netMod.loadNetwork();
    assert.equal(calls.overview, 2);
    dom.app.hidden = false;
    env.doc.dispatchEvent({ type: 'visibilitychange' });
    await tick();
    assert.equal(calls.overview, 3);
  } finally {
    t.mock.timers.reset();
    env.doc.hidden = false;
    env.restore();
  }
});
