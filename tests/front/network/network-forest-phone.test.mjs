import { test } from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';
import { installFakeDom } from './network-test-helpers.mjs';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
test('the bar gives each hour label one of four ranks, for a phone to keep one in four', async () => {
  const env = installFakeDom();
  try {
    const { createBar } = await import(STATIC + 'js/network/network-forest-bar.js');
    const bar = createBar({ seek: () => {}, play: () => {}, now: () => {} });
    bar.update({ first: -1440, goal: 0, at: 0, playing: false, lang: 'fr', nowMs: Date.UTC(2026, 0, 5, 18) });
    const ranks = bar.el.querySelectorAll('.forest-new-tick-text').map((el) => el.dataset.alt);
    assert.deepEqual(ranks.slice(0, 5), ['0', '1', '2', '3', '0']);
  } finally {
    env.restore();
  }
});

test('the bar above the phone monitor counts the living sessions only in the Forest', async () => {
  const env = installFakeDom();
  try {
    const dom = env.mountNetworkDom();
    const monitorEl = env.doc.createElement('div');
    monitorEl.id = 'ov-moniteur';
    dom.grid.before(monitorEl);
    const { renderMonitor } = await import(STATIC + 'js/network/network-monitor.js');
    const renders = await import(STATIC + 'js/network/network-renders.js');
    const w = {
      buckets: 4, bucket_min: 60, threads: [], humans: [], guests: [],
      sessions: [
        { session_id: 1, code: 'a1', role: 'Alive', agent_handle: 'odea-claude@host', state: 'silent', messages: 1, recent: 0 },
        { session_id: 2, code: 'e1', role: 'Ended', agent_handle: 'odea-claude@host', state: 'ended', messages: 1, recent: 0 },
      ],
    };
    const ctx = {
      sceneWindow: (x) => x, periodLabel: () => '24 h', recentMin: () => 10, recentsText: () => null,
      humLabel: (x) => x.name, getShowTerminated: () => false, terminatedFilter: () => null,
      openOvSheet: () => {}, openOvSessionSheet: () => {}, doOpenDrawer: () => {},
      threadLiveliness: () => 0, filteredWindow: () => w,
    };
    const all = () => monitorEl.querySelector('.mo-filter b').textContent;
    renders.selectRendered('forest', { keep: false });
    renderMonitor(w, ctx);
    assert.equal(all(), '1');
    renders.selectRendered('city', { keep: false });
    renderMonitor(w, ctx);
    assert.equal(all(), '2');
  } finally {
    env.restore();
  }
});
