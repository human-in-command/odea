import assert from 'node:assert/strict';
import { test } from 'node:test';

import { installFakeDom } from './network-test-helpers.mjs';

const STATIC = new URL('../../../web/', import.meta.url).href;

test('loadNetwork and renderTimeline show the truncated tokens notice when the period exceeds 7 days', async () => {
  const nowMs = Date.now();
  const thirtyDaysAgo = new Date(nowMs - 29 * 86400_000).toISOString();
  const recentSliceStart = new Date(nowMs - 2 * 3600_000).toISOString();
  const longWindow = {
    hours: 720,
    buckets: 30,
    bucket_min: 1440,
    since: thirtyDaysAgo,
    series: new Array(30).fill(1),
    counts: { listening: 1, busy: 0, silent: 0, humans: 0, threads: 0, messages: 30 },
    sessions: [],
    threads: [],
    humans: [],
    guests: [],
  };
  const historyReply = {
    start: recentSliceStart,
    step_min: 60,
    sessions: [{ id: 1, slices: [{ start: recentSliceStart, output: 2500, input: 100 }] }],
  };

  const env = installFakeDom({
    fetchHandler: async (url) => {
      if (String(url).includes('/api/v3/ui/overview')) {
        return {
          ok: true,
          status: 200,
          headers: new Headers(),
          json: async () => ({ unread: [], sharing: { active: false }, teams: [], window: longWindow }),
        };
      }
      return {
        ok: true,
        status: 200,
        headers: new Headers(),
        json: async () => historyReply,
      };
    },
    mediaMatches: (q) => q.includes('max-width: 899px'),
  });
  try {
    const dom = env.mountNetworkDom();
    const stateMod = await import(STATIC + 'js/shell/state.js');
    const netMod = await import(STATIC + 'js/network/network.js');
    const { renderTimeline } = await import(STATIC + 'js/network/network-timeline.js');
    const { setAppLanguage } = await import(STATIC + 'js/i18n/i18n-pure.js');
    setAppLanguage('en');
    stateMod.setCurrent('reseau');

    await netMod.loadNetwork();
    await new Promise((r) => setTimeout(r, 20));

    const strip = dom.grid.querySelector('#ov-frise');
    assert.ok(strip, 'timeline strip is mounted');
    assert.match(strip.title, /measured over the last 7 days only\./);

    renderTimeline(longWindow, { hist: historyReply, truncated: false }, () => '30 d');
    assert.doesNotMatch(strip.title, /measured over the last 7 days only\./);

    renderTimeline(longWindow, { hist: historyReply, truncated: true }, () => '30 d');
    assert.match(strip.title, /measured over the last 7 days only\./);
  } finally {
    env.restore();
  }
});
