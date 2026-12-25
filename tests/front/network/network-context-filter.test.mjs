// Unit and behavior tests for the Work / Personal context filter on the Network view:
// the G5 ghost-island regression (network-g5-pure.js), context mode transitions
// (`noteOverviewMode`, `noteContext`, `updateGraph`), view reload on `odea:context-filter`,
// token strip cache invalidation (`tokensCacheKey`, `matchingTokensRead`), and unfiltered
// session card curves (`readCurves`, `readCurvesDay`).
//
// COMMAND (from the repository root):
//   node --test tests/front/network/network-context-filter.test.mjs

import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { createFakeVendor3D, installFakeDom } from './network-test-helpers.mjs';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const G5 = await import(STATIC + 'js/network/network-g5-pure.js');
const P = await import(STATIC + 'js/network/network-pure.js');

test('G5 regression: resetting memory on context filter switch leaves zero ghost islands', () => {
  const now = 1_700_000_000_000;
  const bothLayout = G5.layoutG5({
    sessions: [
      { id: 's:w1', code: 'w1', repo: 'work-repo', working: false, pct: 30 },
      { id: 's:p1', code: 'p1', repo: 'personal-repo', working: false, pct: 40 },
    ],
    threads: [],
    humans: [{ id: 'h:op@odea' }],
  }, { format: 16 / 9, now });
  assert.deepEqual(bothLayout.islands.map((i) => i.repo).sort(), ['personal-repo', 'work-repo']);

  // Keeping organic memory turns removed repos into ghost islands (expected for natural departures).
  const withMemory = G5.layoutG5({
    sessions: [{ id: 's:w1', code: 'w1', repo: 'work-repo', working: false, pct: 30 }],
    threads: [],
    humans: [{ id: 'h:op@odea' }],
  }, { format: 16 / 9, memory: bothLayout.memory, now: now + 1000 });
  assert.equal(withMemory.islands.some((i) => i.repo === 'personal-repo' && i.n === 0), true,
    'organic decay keeps a ghost island when memory is preserved');

  // Clearing memory on a context filter switch removes filtered islands immediately.
  const afterFilterSwitch = G5.layoutG5({
    sessions: [{ id: 's:w1', code: 'w1', repo: 'work-repo', working: false, pct: 30 }],
    threads: [],
    humans: [{ id: 'h:op@odea' }],
  }, { format: 16 / 9, memory: null, now: now + 1000 });
  assert.deepEqual(afterFilterSwitch.islands.map((i) => i.repo), ['work-repo']);
  assert.equal(afterFilterSwitch.islands.every((i) => i.n > 0 && i.fade === undefined), true);
});

test('tokensCacheKey and matchingTokensRead keep the token strip aligned with the active mode', () => {
  const workKey = P.tokensCacheKey(24, 'work');
  const allKey = P.tokensCacheKey(24, 'all');
  assert.equal(workKey, '24|work');
  assert.notEqual(workKey, allKey);

  const read = { key: workKey, readAt: 100, hist: { sessions: [] }, truncated: false };
  assert.equal(P.matchingTokensRead(read, workKey), read);
  assert.equal(P.matchingTokensRead(read, allKey), null, 'mode switch invalidates prior token read');
  assert.equal(P.matchingTokensRead(null, workKey), null);
});

test('noteOverviewMode and noteContext detect context switches without consuming replays during drag', async () => {
  const env = installFakeDom();
  try {
    env.mountNetworkDom();
    const { noteOverviewMode, noteContext } = await import(STATIC + 'js/network/network-update-read.js');
    const { graph } = await import(STATIC + 'js/network/network-graph.js');

    graph.periodH = undefined;
    graph.contextMode = undefined;
    graph.shownLayers = undefined;
    graph.dragging = false;

    const ovAll = { window: { hours: 24, sessions: [], threads: [] } };
    const ovWork = { window: { hours: 24, sessions: [], threads: [] } };
    noteOverviewMode(ovAll, 'all');
    noteOverviewMode(ovWork, 'work');

    const first = noteContext(ovAll);
    assert.equal(first.contextChanged, false);
    assert.equal(graph.contextMode, 'all');

    // Replaying the previous overview does not consume the switch
    const replay = noteContext(ovAll);
    assert.equal(replay.contextChanged, false);

    // Switching while dragging defers layout reset and preserves contextMode
    graph.dragging = true;
    const whileDrag = noteContext(ovWork);
    assert.equal(whileDrag.contextChanged, true);
    assert.equal(whileDrag.applyReset, false);
    assert.equal(graph.contextMode, 'all');

    // Once drag ends, the switch applies and resets pinned nodes
    graph.dragging = false;
    graph.nodes.set('s:a', { id: 's:a', fx: 1, fy: 2, fz: 3 });
    const afterDrag = noteContext(ovWork);
    assert.equal(afterDrag.contextChanged, true);
    assert.equal(afterDrag.applyReset, true);
    assert.equal(graph.contextMode, 'work');
    assert.equal(graph.nodes.get('s:a').fx, undefined);
  } finally {
    env.restore();
  }
});

test('updateGraph resets G5 memory on context switch, network.js reloads on odea:context-filter, and card curves stay unfiltered', async () => {
  const urls = [];
  const env = installFakeDom({
    fetchHandler: async (url) => {
      urls.push(String(url));
      if (String(url).includes('/api/v3/ui/overview')) {
        return {
          ok: true,
          status: 200,
          headers: new Headers(),
          json: async () => ({
            window: {
              hours: 24,
              buckets: 12,
              bucket_min: 120,
              counts: { listening: 1, busy: 0, silent: 0, humans: 1, threads: 0, messages: 0 },
              sessions: [],
              threads: [],
              humans: [],
              guests: [],
            },
          }),
        };
      }
      return { ok: true, status: 200, headers: new Headers(), json: async () => ({ start: '2026-12-21T00:00:00Z', step_min: 5, sessions: [] }) };
    },
    mediaMatches: (q) => q.includes('max-width: 899px'),
  });
  try {
    env.mountNetworkDom();
    const { vendor, graphApi, state } = createFakeVendor3D();
    const stateMod = await import(STATIC + 'js/shell/state.js');
    const netMod = await import(STATIC + 'js/network/network.js');
    const { updateGraph, noteOverviewMode } = await import(STATIC + 'js/network/network-update.js');
    const { readCurves, readCurvesDay } = await import(STATIC + 'js/network/network-curves.js');
    const { graph } = await import(STATIC + 'js/network/network-graph.js');
    const { buildGeometries } = await import(STATIC + 'js/network/network-geometries.js');
    const { setAppLanguage } = await import(STATIC + 'js/i18n/i18n-pure.js');
    setAppLanguage('en');

    // 1. Dispatching odea:context-filter reloads overview only when Network is active
    stateMod.setCurrent('fils');
    urls.length = 0;
    globalThis.dispatchEvent(new Event('odea:context-filter'));
    await new Promise((r) => setTimeout(r, 10));
    assert.equal(urls.some((u) => u.includes('/api/v3/ui/overview')), false, 'inactive view does not reload');

    stateMod.setCurrent('reseau');
    globalThis.dispatchEvent(new Event('odea:context-filter'));
    await new Promise((r) => setTimeout(r, 20));
    assert.equal(urls.some((u) => u.includes('/api/v3/ui/overview?window_h=')), true, 'active Network view reloads overview on context filter change');

    // 2. Card curve reads bypass the Work / Personal context filter via unfilteredPath
    env.store.set('odea.context', 'work');
    urls.length = 0;
    graph.curvesRead = { readAt: 0, inFlight: false };
    graph.dayCurvesRead = { readAt: 0, inFlight: false };
    readCurves();
    readCurvesDay();
    await new Promise((r) => setTimeout(r, 20));
    const curveUrls = urls.filter((u) => u.includes('/api/v3/activity/history'));
    assert.equal(curveUrls.length, 2, 'both 1h and 24h card curves fetch activity history');
    for (const u of curveUrls) {
      assert.equal(u.includes('context=all'), true, `card curve request must carry unfiltered context=all: ${u}`);
      assert.equal(u.includes('context=work'), false, `card curve request must not be filtered by active mode: ${u}`);
    }

    // 3. updateGraph clears G5 memory and reframes on context change
    graph.ok = true;
    graph.V = vendor;
    graph.G = graphApi;
    graph.host = env.doc.querySelector('#scene');
    graph.labels = new Map();
    graph.labelLayer = env.doc.createElement('div');
    buildGeometries(vendor);
    graph.contextMode = 'all';
    graph.g5Memory = { stale: true };
    graph.ilesSig = 'old-sig';
    graph.ilesStyle = 'old-style';
    graph.dragging = false;
    state.cameraCalls.length = 0;

    const ovWork = {
      window: {
        hours: 24,
        buckets: 12,
        bucket_min: 120,
        sessions: [{ session_id: 1, code: 'w1', agent_handle: 'odea-claude@host', repo: 'work-repo', state: 'listening', messages: 2, recent: 1 }],
        threads: [],
        humans: [{ handle: 'op@odea', name: 'op', messages: 1, is_me: true }],
        guests: [],
      },
    };
    noteOverviewMode(ovWork, 'work');
    updateGraph(ovWork);
    assert.equal(graph.contextMode, 'work');
    assert.notEqual(graph.g5Memory?.stale, true, 'G5 memory was cleared on context switch');
    assert.ok(state.cameraCalls.length > 0, 'scene reframes after context switch');
    void netMod;
  } finally {
    const { graph } = await import(STATIC + 'js/network/network-graph.js');
    clearTimeout(graph.fitT);
    clearTimeout(graph.g5T);
    clearTimeout(graph.decayT);
    clearTimeout(graph.fondT);
    env.restore();
  }
});
