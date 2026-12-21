// Unit tests for Usage screen call planning and per-gesture call counts (#1530).

import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
  buildExploreApiUrl,
  defaultExploreFilter,
} from '../../../web/js/usage/usage-explore-pure.js';
import {
  exploreFilterEquals,
  isMetricOnlyChange,
  isUnfiltered24hFilter,
  planExplorerGesture,
  planUsageOpenRequests,
  shouldBackgroundRefreshExplore,
  shouldUpdateUsageTop,
} from '../../../web/js/usage/usage-calls-pure.js';

class MockNode {}

function makeMockElement(tagName) {
  const listeners = new Map();
  const attrs = new Map();
  const el = Object.assign(new MockNode(), {
    tagName: String(tagName).toUpperCase(),
    nodeType: 1,
    children: [],
    className: '',
    textContent: '',
    value: '',
    hidden: false,
    tabIndex: 0,
    dataset: {},
    style: { props: {}, setProperty(k, v) { this.props[k] = v; } },
    classList: {
      add() {},
      remove() {},
      toggle() {},
      contains() { return false; },
    },
    setAttribute(k, v) { attrs.set(k, String(v)); },
    getAttribute(k) { return attrs.get(k) ?? null; },
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push(fn);
    },
    removeEventListener(type, fn) {
      const arr = listeners.get(type);
      if (arr) listeners.set(type, arr.filter((f) => f !== fn));
    },
    dispatch(type, ev = {}) {
      for (const fn of listeners.get(type) || []) fn(ev);
    },
    append(...nodes) {
      for (const n of nodes) {
        if (n == null) continue;
        el.children.push(typeof n === 'string' ? Object.assign(new MockNode(), { nodeType: 3, textContent: n, children: [] }) : n);
      }
    },
    appendChild(n) { el.append(n); return n; },
    removeChild(c) { el.children = el.children.filter((x) => x !== c); return c; },
    replaceChildren(...nodes) { el.children = []; el.append(...nodes); },
    getBoundingClientRect() { return { left: 0, width: 300, top: 0, height: 200 }; },
    setPointerCapture() {},
    focus() {},
  });
  Object.defineProperty(el, 'firstChild', { get() { return el.children[0] || null; } });
  Object.defineProperty(el, 'childNodes', { get() { return el.children; } });
  return el;
}

function findNodes(root, pred, out = []) {
  if (!root || typeof root !== 'object') return out;
  if (pred(root)) out.push(root);
  for (const ch of root.children || []) findNodes(ch, pred, out);
  return out;
}

async function withMockDom(fn) {
  const prevDoc = globalThis.document;
  const prevNode = globalThis.Node;
  const prevAdd = globalThis.addEventListener;
  const prevRem = globalThis.removeEventListener;
  globalThis.Node = /** @type {typeof Node} */ (/** @type {unknown} */ (MockNode));
  globalThis.document = /** @type {Document} */ (/** @type {unknown} */ ({
    createElement: (tag) => makeMockElement(tag),
    createElementNS: (_ns, tag) => makeMockElement(tag),
    createTextNode: (txt) => Object.assign(new MockNode(), { nodeType: 3, textContent: txt, children: [] }),
    querySelector: () => null,
    addEventListener() {},
    removeEventListener() {},
  }));
  globalThis.addEventListener = () => {};
  globalThis.removeEventListener = () => {};
  try {
    return await fn();
  } finally {
    globalThis.document = prevDoc;
    globalThis.Node = prevNode;
    globalThis.addEventListener = prevAdd;
    globalThis.removeEventListener = prevRem;
  }
}

function sampleResponse() {
  return /** @type {any} */ ({
    window: '24h',
    since: '2026-12-19T12:00:00Z',
    until: '2026-12-20T12:00:00Z',
    step_s: 1800,
    bar_count: 48,
    filter: {
      window: '24h',
      from: '2026-12-19T12:00:00Z',
      to: '2026-12-20T12:00:00Z',
      metric: 'calls',
      group_by: 'level',
    },
    rhythm: {
      step_s: 1800,
      bar_count: 48,
      bars: [
        {
          bar: 0,
          start: '2026-12-19T12:00:00Z',
          end: '2026-12-19T12:30:00Z',
          measures: {
            calls: 5, calls_partial: false,
            input: 100, input_partial: false,
            cache_write: 0, cache_write_partial: false,
            cache_read: 200, cache_read_partial: false,
            output: 50, output_partial: false,
            total_input: 100, total_input_partial: false,
          },
          segments: [],
        },
      ],
      median_active: {
        active_bars: 1,
        measures: {
          calls: 5, calls_partial: false,
          input: 100, input_partial: false,
          cache_write: 0, cache_write_partial: false,
          cache_read: 200, cache_read_partial: false,
          output: 50, output_partial: false,
          total_input: 100, total_input_partial: false,
        },
      },
    },
    compare: {
      group_by: 'level',
      sessions: 1,
      total: {
        calls: 5, calls_partial: false,
        input: 100, input_partial: false,
        cache_write: 0, cache_write_partial: false,
        cache_read: 200, cache_read_partial: false,
        output: 50, output_partial: false,
        total_input: 100, total_input_partial: false,
      },
      rows: [
        {
          key: 'standard',
          label: 'Standard',
          sessions: 1,
          share_pct: 100,
          measures: {
            calls: 5, calls_partial: false,
            input: 100, input_partial: false,
            cache_write: 0, cache_write_partial: false,
            cache_read: 200, cache_read_partial: false,
            output: 50, output_partial: false,
            total_input: 100, total_input_partial: false,
          },
        },
      ],
    },
    sessions: [
      {
        id: 701,
        code: 's701',
        role: 'Dev',
        agent: 'odea-claude',
        agent_type: 'claude-code',
        tool: 'claude-code',
        machine: 'box',
        repository: 'odea',
        spaces: ['dev'],
        all_spaces: false,
        engine: 'anthropic',
        provider: 'anthropic',
        messages: 1,
        messages_total: 1,
        tokens: 350,
        input: 100,
        output: 50,
        cache_read: 200,
        cache_write: 0,
        cache_write_measure: 'measured',
        requests: 5,
        requests_measure: 'measured',
        open: false,
        started_at: '2026-12-20T08:00:00Z',
        bars: [],
        measures: {
          calls: 5, calls_partial: false,
          input: 100, input_partial: false,
          cache_write: 0, cache_write_partial: false,
          cache_read: 200, cache_read_partial: false,
          output: 50, output_partial: false,
          total_input: 100, total_input_partial: false,
        },
      },
    ],
  });
}

test('planUsageOpenRequests shares a single call when unfiltered 24h', () => {
  const def = defaultExploreFilter();
  assert.equal(isUnfiltered24hFilter(def), true);
  assert.equal(isUnfiltered24hFilter({ ...def, metric: 'input', groupBy: 'tool' }), true);
  assert.deepEqual(planUsageOpenRequests(def), {
    fetchTopSeparately: false,
    exploreIncludeSubscriptions: true,
  });

  for (const filtered of [
    { ...def, window: /** @type {const} */ ('7d') },
    { ...def, tool: 'claude-code' },
    { ...def, project: 'odea' },
    { ...def, level: /** @type {const} */ ('standard') },
    { ...def, billingTier: /** @type {const} */ ('paid') },
    { ...def, toolAccountId: 3 },
    { ...def, sliceFrom: '2026-12-20T08:00:00Z', sliceTo: '2026-12-20T09:00:00Z' },
  ]) {
    assert.equal(isUnfiltered24hFilter(filtered), false);
    assert.deepEqual(planUsageOpenRequests(filtered), {
      fetchTopSeparately: true,
      exploreIncludeSubscriptions: false,
    });
  }
});

test('planExplorerGesture skips no-op and metric-only clicks and disables subscriptions on changed filters', () => {
  const def = defaultExploreFilter();
  assert.equal(exploreFilterEquals(def, { ...def }), true);
  assert.equal(isMetricOnlyChange(def, { ...def }), false);
  assert.equal(isMetricOnlyChange(def, { ...def, metric: 'input' }), true);
  assert.equal(isMetricOnlyChange(def, { ...def, metric: 'input', window: '7d' }), false);

  assert.deepEqual(planExplorerGesture(def, { ...def }, true), {
    shouldFetch: false,
    metricOnly: false,
    includeSubscriptions: false,
    fetchTopSeparately: false,
  });
  assert.deepEqual(planExplorerGesture(def, { ...def, metric: 'input' }, false), {
    shouldFetch: false,
    metricOnly: true,
    includeSubscriptions: false,
    fetchTopSeparately: false,
  });
  assert.deepEqual(planExplorerGesture(def, { ...def, window: '7d' }, true), {
    shouldFetch: true,
    metricOnly: false,
    includeSubscriptions: false,
    fetchTopSeparately: false,
  });
  assert.deepEqual(planExplorerGesture(def, { ...def, window: '7d' }, false), {
    shouldFetch: true,
    metricOnly: false,
    includeSubscriptions: false,
    fetchTopSeparately: true,
  });
  assert.deepEqual(planExplorerGesture(def, { ...def, groupBy: 'tool' }, false), {
    shouldFetch: true,
    metricOnly: false,
    includeSubscriptions: true,
    fetchTopSeparately: false,
  });
  assert.match(buildExploreApiUrl(def, { includeSubscriptions: false }), /include_subscriptions=false/);
  assert.doesNotMatch(buildExploreApiUrl(def), /include_subscriptions=/);

  assert.equal(shouldBackgroundRefreshExplore(def, false), true);
  assert.equal(shouldBackgroundRefreshExplore({ ...def, metric: 'output', groupBy: 'tool' }, false), true);
  assert.equal(shouldBackgroundRefreshExplore(def, true), false);
  assert.equal(shouldBackgroundRefreshExplore({ ...def, window: '7d' }, false), false);
  assert.equal(shouldBackgroundRefreshExplore({ ...def, project: 'odea' }, false), false);

  // Only an unfiltered 24h response with subscriptions updates the top summary;
  // filtered or subscription-less responses never touch it.
  assert.equal(shouldUpdateUsageTop(def, true), true);
  assert.equal(shouldUpdateUsageTop({ ...def, metric: 'input', groupBy: 'tool' }, true), true);
  assert.equal(shouldUpdateUsageTop(def, false), false);
  assert.equal(shouldUpdateUsageTop({ ...def, metric: 'input' }, false), false);
  assert.equal(shouldUpdateUsageTop({ ...def, window: '7d' }, true), false);
  assert.equal(shouldUpdateUsageTop({ ...def, project: 'odea' }, true), false);
});

test('mounted Explorer makes 1 initial call with subscriptions and 1 call without subscriptions per changed gesture', async () => {
  await withMockDom(async () => {
    const { mountUsageExplore } = await import('../../../web/js/usage/usage-explore.js');
    const { t: tr } = await import('../../../web/js/i18n/i18n.js');
    /** @type {string[]} */
    const usageCalls = [];
    /** @type {number[]} */
    const minuteCalls = [];
    /** @type {boolean[]} */
    const onDataSubs = [];

    const host = makeMockElement('div');
    const ctrl = mountUsageExplore(/** @type {HTMLElement} */ (/** @type {unknown} */ (host)), {
      initialSearch: '',
      enableMinuteFetch: true,
      hasTopData: () => true,
      onNeedTop: () => {},
      onData: (_res, _filter, includeSubscriptions) => { onDataSubs.push(includeSubscriptions); },
      fetchUsage: async (url) => {
        usageCalls.push(url);
        return sampleResponse();
      },
      fetchMinutes: async (id) => {
        minuteCalls.push(id);
        return {
          session_id: id,
          tool: 'claude-code',
          from: '2026-12-20T08:00:00Z',
          to: '2026-12-20T09:00:00Z',
          totals: sampleResponse().sessions[0].measures,
          minutes: [{
            minute: '2026-12-20T08:10:00Z',
            working_seconds: 55,
            measures: sampleResponse().sessions[0].measures,
          }],
        };
      },
    });
    await new Promise((r) => setTimeout(r, 10));

    assert.equal(usageCalls.length, 1);
    assert.deepEqual(onDataSubs, [true]);
    assert.doesNotMatch(usageCalls[0], /include_subscriptions=false/);

    // No-op click on already-active 24h chip issues 0 calls.
    const label24h = tr('usage_explore.win_24h');
    const btn24h = findNodes(host, (n) => n.tagName === 'BUTTON' && n.textContent === label24h)[0];
    assert.ok(btn24h);
    btn24h.dispatch('click');
    await new Promise((r) => setTimeout(r, 10));
    assert.equal(usageCalls.length, 1);

    // Clicking 7d window issues 1 call with include_subscriptions=false.
    const label7d = tr('usage_explore.win_7d');
    const btn7d = findNodes(host, (n) => n.tagName === 'BUTTON' && n.textContent === label7d)[0];
    assert.ok(btn7d);
    btn7d.dispatch('click');
    await new Promise((r) => setTimeout(r, 10));
    assert.equal(usageCalls.length, 2);
    assert.deepEqual(onDataSubs, [true, false]);
    assert.match(usageCalls[1], /window=7d/);
    assert.match(usageCalls[1], /include_subscriptions=false/);

    // Expanding then collapsing a session row issues 1 minute call and 0 usage calls.
    const expandBtn = findNodes(host, (n) => n.className && n.className.includes('ue-expand-btn'))[0];
    assert.ok(expandBtn);
    expandBtn.dispatch('click');
    await new Promise((r) => setTimeout(r, 10));
    assert.equal(usageCalls.length, 2);
    assert.equal(minuteCalls.length, 1);

    const collapseBtn = findNodes(host, (n) => n.className && n.className.includes('ue-expand-btn'))[0];
    collapseBtn.dispatch('click');
    await new Promise((r) => setTimeout(r, 10));
    assert.equal(usageCalls.length, 2);
    assert.equal(minuteCalls.length, 1);

    ctrl.destroy();
  });
});

test('filtered click before open response resolves fetches Explorer without subscriptions plus 24h top', async () => {
  await withMockDom(async () => {
    const { mountUsageExplore } = await import('../../../web/js/usage/usage-explore.js');
    const { t: tr } = await import('../../../web/js/i18n/i18n.js');
    /** @type {string[]} */
    const usageCalls = [];
    /** @type {Array<(val: any) => void>} */
    const resolvers = [];
    /** @type {any} */
    let topData = null;
    let needTopCount = 0;

    const host = makeMockElement('div');
    const ctrl = mountUsageExplore(/** @type {HTMLElement} */ (/** @type {unknown} */ (host)), {
      initialSearch: '',
      hasTopData: () => topData !== null,
      onNeedTop: () => {
        needTopCount += 1;
        usageCalls.push('/api/v3/ui/usage?window=24h');
        topData = { ...sampleResponse(), subscriptions: { paid: [] } };
      },
      onData: (res, filter, includeSubscriptions) => {
        if (shouldUpdateUsageTop(filter, includeSubscriptions)) {
          topData = res;
        }
      },
      fetchUsage: (url) => {
        usageCalls.push(url);
        return new Promise((resolve) => { resolvers.push(resolve); });
      },
    });

    // Initial open call is still pending; user clicks 7d before it resolves.
    assert.equal(usageCalls.length, 1);
    const label7d = tr('usage_explore.win_7d');
    const btn7d = findNodes(host, (n) => n.tagName === 'BUTTON' && n.textContent === label7d)[0];
    assert.ok(btn7d);
    btn7d.dispatch('click');
    // Two requests triggered for the filtered early click: Explorer (no subs) + unfiltered 24h top (with subs).
    assert.equal(usageCalls.length, 3);
    assert.equal(needTopCount, 1);
    assert.match(usageCalls[1], /window=7d/);
    assert.match(usageCalls[1], /include_subscriptions=false/);
    assert.equal(usageCalls[2], '/api/v3/ui/usage?window=24h');

    // Filtered response never overwrites topData even if it were marked with subscriptions.
    const filteredResp = { ...sampleResponse(), window: '7d', subscriptions: { paid: ['filtered'] } };
    resolvers[1](filteredResp);
    await new Promise((r) => setTimeout(r, 10));
    assert.deepEqual(topData.subscriptions, { paid: [] });

    ctrl.destroy();
  });
});

test('metric click before open response resolves issues 0 extra calls and keeps initial top fill', async () => {
  await withMockDom(async () => {
    const { mountUsageExplore } = await import('../../../web/js/usage/usage-explore.js');
    const { t: tr } = await import('../../../web/js/i18n/i18n.js');
    /** @type {string[]} */
    const usageCalls = [];
    /** @type {Array<(val: any) => void>} */
    const resolvers = [];
    /** @type {any} */
    let topData = null;
    let needTopCount = 0;

    const host = makeMockElement('div');
    const ctrl = mountUsageExplore(/** @type {HTMLElement} */ (/** @type {unknown} */ (host)), {
      initialSearch: '',
      hasTopData: () => topData !== null,
      onNeedTop: () => { needTopCount += 1; },
      onData: (res, filter, includeSubscriptions) => {
        if (shouldUpdateUsageTop(filter, includeSubscriptions)) {
          topData = res;
        }
      },
      fetchUsage: (url) => {
        usageCalls.push(url);
        return new Promise((resolve) => { resolvers.push(resolve); });
      },
    });

    assert.equal(usageCalls.length, 1);
    const inputLabel = tr('usage_explore.metric_input');
    const btnInput = findNodes(host, (n) => n.tagName === 'BUTTON' && n.textContent === inputLabel)[0];
    assert.ok(btnInput);
    btnInput.dispatch('click');
    // Metric switching is strictly client-side: zero additional fetch even while open call is in flight.
    assert.equal(usageCalls.length, 1);
    assert.equal(needTopCount, 0);
    assert.equal(ctrl.getFilter().metric, 'input');

    const withSubs = { ...sampleResponse(), subscriptions: { paid: [] } };
    resolvers[0](withSubs);
    await new Promise((r) => setTimeout(r, 10));
    assert.deepEqual(topData, withSubs);

    ctrl.destroy();
  });
});

test('unfiltered 24h groupBy click before open response resolves makes 1 call with subscriptions and fills top', async () => {
  await withMockDom(async () => {
    const { mountUsageExplore } = await import('../../../web/js/usage/usage-explore.js');
    const { t: tr } = await import('../../../web/js/i18n/i18n.js');
    /** @type {string[]} */
    const usageCalls = [];
    /** @type {Array<(val: any) => void>} */
    const resolvers = [];
    /** @type {any} */
    let topData = null;
    let needTopCount = 0;

    const host = makeMockElement('div');
    const ctrl = mountUsageExplore(/** @type {HTMLElement} */ (/** @type {unknown} */ (host)), {
      initialSearch: '',
      hasTopData: () => topData !== null,
      onNeedTop: () => { needTopCount += 1; },
      onData: (res, filter, includeSubscriptions) => {
        if (shouldUpdateUsageTop(filter, includeSubscriptions)) {
          topData = res;
        }
      },
      fetchUsage: (url) => {
        usageCalls.push(url);
        return new Promise((resolve) => { resolvers.push(resolve); });
      },
    });

    // Resolve first empty/unsubscribed open response so Compare panel renders groupBy pills,
    // keeping topData === null to exercise the unfiltered 24h retry-with-subscriptions path.
    resolvers[0]({ ...sampleResponse(), subscriptions: null });
    await new Promise((r) => setTimeout(r, 10));
    topData = null;

    const toolGroupLabel = tr('usage_explore.group_tool');
    const btnGroupTool = findNodes(host, (n) => n.tagName === 'BUTTON' && n.dataset && n.dataset.ueGroupBy === 'tool')[0];
    assert.ok(btnGroupTool);
    assert.equal(btnGroupTool.textContent, toolGroupLabel);
    btnGroupTool.dispatch('click');
    assert.equal(usageCalls.length, 2);
    assert.equal(needTopCount, 0);
    assert.match(usageCalls[1], /group_by=tool/);
    assert.doesNotMatch(usageCalls[1], /include_subscriptions=false/);

    const withSubs = { ...sampleResponse(), subscriptions: { paid: [] } };
    resolvers[1](withSubs);
    await new Promise((r) => setTimeout(r, 10));
    assert.deepEqual(topData, withSubs);

    ctrl.destroy();
  });
});
