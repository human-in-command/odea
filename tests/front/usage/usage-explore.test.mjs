// Unit tests for Usage exploration (#1381, points 5-8 of #1336):
// - Filter state, Origin (paid/free/local), URL persistence, one-click slice clear
// - Measure tooltips, null -> unknown (never 0), partial totals, total_input
// - Rhythm chart: empty bars kept visible, active-intervals median label FR/EN,
//   click/drag & mobile touch slice bounds, zero gold chart series
// - Invariant: sum(sessions) == compare.total
// - Notable sessions: role & thread first, no empty block when lineage/minutes absent

import assert from 'node:assert/strict';
import { test } from 'node:test';

import { DICT, currentAppLanguage, setAppLanguage, translate } from '../../../web/js/i18n/i18n-pure.js';
import {
  EXPLORE_METRICS,
  EXPLORE_ORIGINS,
  MEASURE_META,
  buildExploreApiUrl,
  buildExploreUrlPath,
  clearExploreSlice,
  compareRowDisplayLabel,
  defaultExploreFilter,
  formatMeasureDisplay,
  hasActiveExploreFilters,
  originLabel,
  parseExploreUrlSearch,
  sessionPrimaryTitle,
  verifyCompareSessionsInvariant,
} from '../../../web/js/usage/usage-explore-pure.js';
import { resolveExploreFilterOptions } from '../../../web/js/usage/usage-explore-view-pure.js';
import {
  assignCompareColorSlots,
  buildRhythmViewModel,
  pointerRatioToBarIndex,
  resolveDragSliceBounds,
  sliceRangeFromBars,
} from '../../../web/js/usage/usage-explore-chart-pure.js';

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
    style: {
      props: {},
      setProperty(k, v) { this.props[k] = v; },
    },
    classList: {
      add(...cls) {
        const set = new Set(el.className.split(/\s+/).filter(Boolean));
        for (const c of cls) set.add(c);
        el.className = [...set].join(' ');
      },
      remove(...cls) {
        const set = new Set(el.className.split(/\s+/).filter(Boolean));
        for (const c of cls) set.delete(c);
        el.className = [...set].join(' ');
      },
      toggle(c, force) {
        const set = new Set(el.className.split(/\s+/).filter(Boolean));
        const has = set.has(c);
        const want = force === undefined ? !has : Boolean(force);
        if (want) set.add(c); else set.delete(c);
        el.className = [...set].join(' ');
      },
      contains(c) { return el.className.split(/\s+/).includes(c); },
    },
    setAttribute(k, v) {
      attrs.set(k, String(v));
      if (k === 'id') el.id = String(v);
      if (k === 'class') el.className = String(v);
      if (k === 'hidden') el.hidden = true;
    },
    getAttribute(k) { return attrs.get(k) ?? null; },
    contains(target) {
      if (target === el) return true;
      for (const ch of el.children) {
        if (ch === target || (typeof ch.contains === 'function' && ch.contains(target))) return true;
      }
      return false;
    },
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
        const node = typeof n === 'string' ? Object.assign(new MockNode(), { nodeType: 3, textContent: n, children: [] }) : n;
        el.children.push(node);
      }
    },
    appendChild(n) { el.append(n); return n; },
    removeChild(c) {
      el.children = el.children.filter((x) => x !== c);
      return c;
    },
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

function withMockDom(fn) {
  const prevDoc = globalThis.document;
  const prevNode = globalThis.Node;
  const prevAdd = globalThis.addEventListener;
  const prevRem = globalThis.removeEventListener;
  const prevDispatch = globalThis.dispatchEvent;
  const winListeners = new Map();
  globalThis.Node = MockNode;
  globalThis.addEventListener = (type, fnListener) => {
    if (!winListeners.has(type)) winListeners.set(type, []);
    winListeners.get(type).push(fnListener);
  };
  globalThis.removeEventListener = (type, fnListener) => {
    const arr = winListeners.get(type);
    if (arr) winListeners.set(type, arr.filter((f) => f !== fnListener));
  };
  globalThis.dispatchEvent = (ev) => {
    for (const fnListener of winListeners.get(ev && ev.type) || []) fnListener(ev);
    return true;
  };
  globalThis.document = {
    documentElement: makeMockElement('html'),
    body: makeMockElement('body'),
    querySelector: () => null,
    querySelectorAll: () => [],
    addEventListener: () => {},
    removeEventListener: () => {},
    createElement: (tag) => makeMockElement(tag),
    createElementNS: (_ns, tag) => makeMockElement(tag),
    createTextNode: (text) => Object.assign(new MockNode(), { nodeType: 3, textContent: text, children: [] }),
    activeElement: null,
  };
  return Promise.resolve().then(fn).finally(() => {
    if (prevDoc === undefined) delete globalThis.document;
    else globalThis.document = prevDoc;
    if (prevNode === undefined) delete globalThis.Node;
    else globalThis.Node = prevNode;
    if (prevAdd === undefined) delete globalThis.addEventListener;
    else globalThis.addEventListener = prevAdd;
    if (prevRem === undefined) delete globalThis.removeEventListener;
    else globalThis.removeEventListener = prevRem;
    if (prevDispatch === undefined) delete globalThis.dispatchEvent;
    else globalThis.dispatchEvent = prevDispatch;
  });
}

function sampleResponse() {
  return {
    now: '2026-12-20T12:00:00Z',
    filter: {
      window: '24h',
      from: '2026-12-19T12:00:00Z',
      to: '2026-12-20T12:00:00Z',
      slice_from: '2026-12-20T08:00:00Z',
      slice_to: '2026-12-20T09:00:00Z',
      billing_tier: null,
      tool_account_id: null,
      project: null,
      tool: null,
      level: null,
      metric: 'calls',
      group_by: 'billing_tier',
    },
    rhythm: {
      step_s: 1800,
      bar_count: 4,
      bars: [
        {
          bar: 0,
          start: '2026-12-20T07:00:00Z',
          end: '2026-12-20T07:30:00Z',
          measures: {
            calls: 0, calls_partial: false,
            input: 0, input_partial: false,
            cache_write: null, cache_write_partial: false,
            cache_read: 0, cache_read_partial: false,
            output: 0, output_partial: false,
            total_input: null, total_input_partial: true,
          },
          by_group: [],
        },
        {
          bar: 1,
          start: '2026-12-20T07:30:00Z',
          end: '2026-12-20T08:00:00Z',
          measures: {
            calls: null, calls_partial: false,
            input: 1200, input_partial: false,
            cache_write: null, cache_write_partial: false,
            cache_read: 4000, cache_read_partial: false,
            output: 300, output_partial: false,
            total_input: null, total_input_partial: true,
          },
          by_group: [],
        },
        {
          bar: 2,
          start: '2026-12-20T08:00:00Z',
          end: '2026-12-20T08:30:00Z',
          measures: {
            calls: 12, calls_partial: true,
            input: 2500, input_partial: false,
            cache_write: 1000, cache_write_partial: true,
            cache_read: 8000, cache_read_partial: false,
            output: 600, output_partial: false,
            total_input: 1000, total_input_partial: true,
          },
          by_group: [
            {
              key: 'paid',
              measures: {
                calls: 12, calls_partial: false,
                input: 1500, input_partial: false,
                cache_write: 1000, cache_write_partial: false,
                cache_read: 5000, cache_read_partial: false,
                output: 400, output_partial: false,
                total_input: 2500, total_input_partial: false,
              },
            },
            {
              key: 'free',
              measures: {
                calls: null, calls_partial: false,
                input: 1000, input_partial: false,
                cache_write: null, cache_write_partial: false,
                cache_read: 3000, cache_read_partial: false,
                output: 200, output_partial: false,
                total_input: null, total_input_partial: true,
              },
            },
          ],
        },
        {
          bar: 3,
          start: '2026-12-20T08:30:00Z',
          end: '2026-12-20T09:00:00Z',
          measures: {
            calls: 8, calls_partial: false,
            input: 500, input_partial: false,
            cache_write: 200, cache_write_partial: false,
            cache_read: 1000, cache_read_partial: false,
            output: 100, output_partial: false,
            total_input: 700, total_input_partial: false,
          },
          by_group: [
            {
              key: 'paid',
              measures: {
                calls: 8, calls_partial: false,
                input: 500, input_partial: false,
                cache_write: 200, cache_write_partial: false,
                cache_read: 1000, cache_read_partial: false,
                output: 100, output_partial: false,
                total_input: 700, total_input_partial: false,
              },
            },
          ],
        },
      ],
      median: { calls: 10, input: 1200, cache_write: 600, cache_read: 4000, output: 300 },
      slice: {
        from: '2026-12-20T08:00:00Z',
        to: '2026-12-20T09:00:00Z',
        start_bar: 2,
        end_bar: 3,
        sessions: 2,
        measures: {
          calls: 20, calls_partial: true,
          input: 3000, input_partial: false,
          cache_write: 1200, cache_write_partial: true,
          cache_read: 9000, cache_read_partial: false,
          output: 700, output_partial: false,
          total_input: 3200, total_input_partial: true,
        },
      },
    },
    compare: {
      group_by: 'billing_tier',
      sessions: 2,
      total: {
        calls: 20, calls_partial: true,
        input: 3000, input_partial: false,
        cache_write: 1200, cache_write_partial: true,
        cache_read: 9000, cache_read_partial: false,
        output: 700, output_partial: false,
        total_input: 3200, total_input_partial: true,
      },
      rows: [
        {
          key: 'paid',
          label: 'paid',
          billing_tier: 'paid',
          tool_account_id: 11,
          color: 1,
          sessions: 1,
          measures: {
            calls: 20, calls_partial: false,
            input: 2000, input_partial: false,
            cache_write: 1200, cache_write_partial: false,
            cache_read: 6000, cache_read_partial: false,
            output: 500, output_partial: false,
            total_input: 3200, total_input_partial: false,
          },
          share_pct: 100,
        },
        {
          key: 'free',
          label: 'free',
          billing_tier: 'free',
          tool_account_id: 22,
          color: 2,
          sessions: 1,
          measures: {
            calls: null, calls_partial: false,
            input: 1000, input_partial: false,
            cache_write: null, cache_write_partial: false,
            cache_read: 3000, cache_read_partial: false,
            output: 200, output_partial: false,
            total_input: null, total_input_partial: true,
          },
          share_pct: null,
        },
      ],
    },
    sessions: [
      {
        id: 701,
        code: 'abc12',
        role: 'Chef de chantier',
        agent: 'odea-claude',
        tool: 'claude-code',
        machine: 'workstation',
        repository: 'odea',
        model: 'claude-sonnet-5-5',
        reasoning: 'medium',
        level: 'advanced',
        tool_account_id: 11,
        provider: 'anthropic',
        account_label: 'Claude Pro',
        billing_tier: 'paid',
        launcher: 'human',
        thread_id: 5060,
        thread_subject: 'Chantier Odea',
        context_used: 120000,
        context_max: 200000,
        context_nature: 'window',
        open: true,
        started_at: '2026-12-20T07:50:00Z',
        ended_at: null,
        measures: {
          calls: 20, calls_partial: false,
          input: 2000, input_partial: false,
          cache_write: 1200, cache_write_partial: false,
          cache_read: 6000, cache_read_partial: false,
          output: 500, output_partial: false,
          total_input: 3200, total_input_partial: false,
        },
      },
      {
        id: 702,
        code: 'xyz99',
        role: null,
        agent: 'odea-gemini',
        tool: 'gemini',
        machine: 'workstation',
        repository: 'odea',
        model: 'gemini-4-hydrogen-high',
        reasoning: 'high',
        level: 'expert',
        tool_account_id: 22,
        provider: 'google',
        account_label: 'FreePool',
        billing_tier: 'free',
        launcher: 'odea-claude',
        thread_id: 5279,
        thread_subject: 'Lot 3 Conso',
        context_used: 85000,
        context_max: 1000000,
        context_nature: 'window',
        open: false,
        started_at: '2026-12-20T08:05:00Z',
        ended_at: '2026-12-20T08:45:00Z',
        measures: {
          calls: null, calls_partial: false,
          input: 1000, input_partial: false,
          cache_write: null, cache_write_partial: false,
          cache_read: 3000, cache_read_partial: false,
          output: 200, output_partial: false,
          total_input: null, total_input_partial: true,
        },
      },
    ],
  };
}

test('URL search params persist filters and time slice cleanly and clear in one step', () => {
  const parsed = parseExploreUrlSearch(
    '?window=7d&slice_from=2026-12-20T08%3A00%3A00Z&slice_to=2026-12-20T09%3A00%3A00Z&billing_tier=free&tool_account_id=22&project=odea&tool=gemini&level=expert&metric=cache_write&group_by=account',
  );
  assert.equal(parsed.window, '7d');
  assert.equal(parsed.sliceFrom, '2026-12-20T08:00:00Z');
  assert.equal(parsed.sliceTo, '2026-12-20T09:00:00Z');
  assert.equal(parsed.billingTier, 'free');
  assert.equal(parsed.toolAccountId, 22);
  assert.equal(parsed.project, 'odea');
  assert.equal(parsed.tool, 'gemini');
  assert.equal(parsed.level, 'expert');
  assert.equal(parsed.metric, 'cache_write');
  assert.equal(parsed.groupBy, 'account');
  assert.equal(hasActiveExploreFilters(parsed), true);

  const apiUrl = buildExploreApiUrl(parsed);
  assert.match(apiUrl, /^\/api\/v3\/ui\/usage\?/);
  assert.match(apiUrl, /billing_tier=free/);
  assert.match(apiUrl, /slice_from=2026-12-20T08%3A00%3A00Z/);

  const cleared = clearExploreSlice(parsed);
  assert.equal(cleared.sliceFrom, null);
  assert.equal(cleared.sliceTo, null);
  assert.equal(cleared.billingTier, 'free');
  const nextPath = buildExploreUrlPath('/usage', cleared, '#top');
  assert.doesNotMatch(nextPath, /slice_from=/);
  assert.match(nextPath, /#top$/);

  const def = defaultExploreFilter();
  assert.equal(hasActiveExploreFilters(def), false);
  assert.equal(buildExploreUrlPath('/usage', def), '/usage');
});

test('unknown measures format as unknown (never 0) and partial totals are labelled in FR and EN', () => {
  try {
    setAppLanguage('fr');
    assert.deepEqual(formatMeasureDisplay(null, false, 'cache_write'), {
      text: 'inconnu',
      unknown: true,
      partial: false,
    });
    assert.deepEqual(formatMeasureDisplay(0, false, 'cache_write'), {
      text: '0',
      unknown: false,
      partial: false,
    });
    assert.deepEqual(formatMeasureDisplay(12, true, 'calls'), {
      text: '12 (partiel)',
      unknown: false,
      partial: true,
    });
    assert.equal(originLabel('paid'), 'Payant');
    assert.equal(originLabel('free'), 'Gratuit');
    assert.equal(originLabel('local'), 'Local');

    setAppLanguage('en');
    assert.deepEqual(formatMeasureDisplay(null, false, 'calls'), {
      text: 'unknown',
      unknown: true,
      partial: false,
    });
    assert.deepEqual(formatMeasureDisplay(2500, true, 'input'), {
      text: '3 k (partial)',
      unknown: false,
      partial: true,
    });
    assert.equal(originLabel('paid'), 'Paid');
    assert.equal(originLabel('free'), 'Free');
    assert.equal(originLabel('local'), 'Local');
  } finally {
    setAppLanguage('fr');
  }

  // All 5 measures and tooltips exist in FR & EN, plus exact PO median label.
  for (const m of EXPLORE_METRICS) {
    const meta = MEASURE_META[m];
    assert.ok(DICT.fr[meta.labelKey] && DICT.en[meta.labelKey]);
    assert.ok(DICT.fr[meta.tipKey] && DICT.en[meta.tipKey]);
  }
  assert.equal(translate('fr', 'usage_explore.rhythm_median_label'), 'médiane des intervalles actifs');
  assert.equal(translate('en', 'usage_explore.rhythm_median_label'), 'median of active intervals');
  assert.deepEqual(EXPLORE_ORIGINS, ['paid', 'free', 'local']);
});

test('buildRhythmViewModel keeps empty bars, tracks unknown bars, positions median, and computes touch/drag slices', () => {
  const resp = sampleResponse();
  const vm = buildRhythmViewModel(resp.rhythm, resp.compare, 'calls', 'fr');

  assert.equal(vm.bars.length, 4, 'all 4 intervals preserved including idle and unknown bars');
  assert.equal(vm.bars[0].empty, true);
  assert.equal(vm.bars[0].unknown, false);
  assert.equal(vm.bars[0].heightPct, 0);
  assert.equal(vm.bars[1].unknown, true);
  assert.equal(vm.bars[2].selected, true);
  assert.equal(vm.bars[3].selected, true);
  assert.equal(vm.medianValue, 10);
  assert.ok(vm.medianPct != null && vm.medianPct > 0 && vm.medianPct <= 100);

  // Touch/pointer drag math: right-to-left drag normalizes startBar <= endBar.
  const idxStart = pointerRatioToBarIndex(240, 0, 300, 4); // bar 3
  const idxEnd = pointerRatioToBarIndex(155, 0, 300, 4); // bar 2
  assert.deepEqual(resolveDragSliceBounds(idxStart, idxEnd, 4), { startBar: 2, endBar: 3 });
  const range = sliceRangeFromBars(vm.bars, idxStart, idxEnd);
  assert.deepEqual(range, {
    startBar: 2,
    endBar: 3,
    sliceFrom: '2026-12-20T08:00:00Z',
    sliceTo: '2026-12-20T09:00:00Z',
  });

  // Color slots stay in 0..6.
  const slots = assignCompareColorSlots(resp.compare.rows);
  for (const slot of slots.values()) {
    assert.ok(slot >= 0 && slot <= 6);
  }
});

test('Compare total strictly equals sum of Sessions in the slice and filter options preserve selection', () => {
  const resp = sampleResponse();
  const inv = verifyCompareSessionsInvariant(resp.compare, resp.sessions);
  assert.equal(inv.matches, true, `unexpected invariant mismatch: ${inv.mismatches.join(', ')}`);

  // Primary session title puts role first, then thread subject (never generic tool/agent name).
  assert.equal(sessionPrimaryTitle(resp.sessions[0], 'fr'), 'Chef de chantier');
  assert.equal(sessionPrimaryTitle(resp.sessions[1], 'fr'), 'Lot 3 Conso');
  assert.equal(compareRowDisplayLabel(resp.compare.rows[0], 'billing_tier', 'fr'), 'Payant');

  const opts = resolveExploreFilterOptions(resp, { ...defaultExploreFilter(), project: 'kept-filter' });
  assert.ok(opts.projects.includes('kept-filter'));
  assert.deepEqual(opts.accounts.map((a) => a.id), [11, 22]);
});

test('mounted exploration UI renders no empty lineage/minute blocks when PR 2c fields are absent and syncs URL/slice', async () => {
  await withMockDom(async () => {
    const { chooseLanguage } = await import('../../../web/js/i18n/i18n.js');
    const { mountUsageExplore } = await import('../../../web/js/usage/usage-explore.js');
    chooseLanguage('fr');
    const resp = sampleResponse();
    const syncedUrls = [];
    const requestedUrls = [];
    const host = makeMockElement('div');

    const ctrl = mountUsageExplore(/** @type {HTMLElement} */ (/** @type {unknown} */ (host)), {
      initialSearch: '?window=24h&slice_from=2026-12-20T08%3A00%3A00Z&slice_to=2026-12-20T09%3A00%3A00Z',
      hasTopData: () => true,
      onNeedTop: () => {},
      syncUrl: (u) => syncedUrls.push(u),
      fetchUsage: async (u) => {
        requestedUrls.push(u);
        return resp;
      },
    });
    try {
      await new Promise((r) => setTimeout(r, 10));

      assert.equal(requestedUrls.length >= 1, true);
      assert.match(requestedUrls[0], /slice_from=2026-12-20T08%3A00%3A00Z/);

      // Verify median label appears in Rhythm in both FR and EN regardless of host locale.
      const medianFr = findNodes(host, (n) => n.className && n.className.includes('ue-median-label'));
      assert.equal(medianFr.length, 1);
      assert.match(medianFr[0].textContent, /médiane des intervalles actifs/);

      chooseLanguage('en');
      const medianEn = findNodes(host, (n) => n.className && n.className.includes('ue-median-label'));
      assert.equal(medianEn.length, 1);
      assert.match(medianEn[0].textContent, /median of active intervals/);

      // Verify no empty lineage or minute block exists anywhere when fields are absent.
      const lineages = findNodes(host, (n) => n.dataset && n.dataset.ueLineage === '1');
      const minutes = findNodes(host, (n) => n.dataset && n.dataset.ueMinutes === '1');
      assert.equal(lineages.length, 0);
      assert.equal(minutes.length, 0);

      // One-click slice clear button in filter bar clears slice and syncs URL.
      const clearBtns = findNodes(host, (n) => n.dataset && n.dataset.ueClearSlice === '1');
      assert.equal(clearBtns.length, 1);
      clearBtns[0].dispatch('click');
      await new Promise((r) => setTimeout(r, 10));
      assert.equal(ctrl.getFilter().sliceFrom, null);
      assert.equal(syncedUrls.some((u) => !u.includes('slice_from=')), true);
    } finally {
      ctrl.destroy();
      chooseLanguage('fr');
    }
  });
});

test('mounted exploration UI renders lineage & minute detail only when populated', async () => {
  await withMockDom(async () => {
    const { mountUsageExplore } = await import('../../../web/js/usage/usage-explore.js');
    const resp = sampleResponse();
    resp.sessions[0].lineage = [
      {
        session_id: 700,
        code: 'pre01',
        role: 'Prédécesseur',
        tool: 'claude-code',
        model: 'claude-sonnet-5-5',
        billing_tier: 'paid',
        account_label: 'Claude Pro',
        started_at: '2026-12-20T06:00:00Z',
        ended_at: '2026-12-20T07:50:00Z',
        handoff_cause: 'context',
        handoff_duration_s: 42,
      },
    ];
    const host = makeMockElement('div');
    const ctrl = mountUsageExplore(/** @type {HTMLElement} */ (/** @type {unknown} */ (host)), {
      hasTopData: () => true,
      onNeedTop: () => {},
      fetchUsage: async () => resp,
      fetchMinutes: async () => ({
        session_id: 701,
        tool: 'claude-code',
        from: '2026-12-20T08:00:00Z',
        to: '2026-12-20T09:00:00Z',
        totals: resp.sessions[0].measures,
        lineage: resp.sessions[0].lineage,
        minutes: [
          {
            minute: '2026-12-20T08:10:00Z',
            working_seconds: 55,
            measures: {
              calls: 4, calls_partial: false,
              input: 500, input_partial: false,
              cache_write: 200, cache_write_partial: false,
              cache_read: 1500, cache_read_partial: false,
              output: 120, output_partial: false,
              total_input: 700, total_input_partial: false,
            },
            hit_rate_pct: 75,
            pause_seconds: null,
            events: [{ event_kind: 'handoff' }],
          },
        ],
      }),
    });
    await new Promise((r) => setTimeout(r, 10));

    const expandBtns = findNodes(host, (n) => n.className && n.className.includes('ue-expand-btn'));
    assert.ok(expandBtns.length >= 1);
    expandBtns[0].dispatch('click');
    await new Promise((r) => setTimeout(r, 10));

    const lineages = findNodes(host, (n) => n.dataset && n.dataset.ueLineage === '1');
    const minutes = findNodes(host, (n) => n.dataset && n.dataset.ueMinutes === '1');
    assert.equal(lineages.length, 1);
    assert.equal(minutes.length, 1);

    ctrl.destroy();
  });
});

test('buildExploreMinutesUrl omits empty bounds on default windows and caps span at 6h', async () => {
  const { buildExploreMinutesUrl, defaultExploreFilter } = await import('../../../web/js/usage/usage-explore-pure.js');
  const def = defaultExploreFilter();
  assert.equal(buildExploreMinutesUrl(701, def), '/api/v3/usage/sessions/701/minutes');

  // Slice within 6h preserves exact bounds.
  const sliced = {
    ...def,
    sliceFrom: '2026-12-20T08:00:00.000Z',
    sliceTo: '2026-12-20T10:00:00.000Z',
    from: '2026-12-19T00:00:00.000Z',
    to: '2026-12-20T12:00:00.000Z',
  };
  assert.equal(
    buildExploreMinutesUrl(701, sliced),
    '/api/v3/usage/sessions/701/minutes?from=2026-12-20T08%3A00%3A00.000Z&to=2026-12-20T10%3A00%3A00.000Z',
  );

  // Custom range wider than 6h is bounded to the last 6h ending at `to`.
  const wideCustom = {
    ...def,
    window: /** @type {const} */ ('custom'),
    from: '2026-12-19T12:00:00.000Z',
    to: '2026-12-20T12:00:00.000Z',
  };
  assert.equal(
    buildExploreMinutesUrl(701, wideCustom),
    '/api/v3/usage/sessions/701/minutes?from=2026-12-20T06%3A00%3A00.000Z&to=2026-12-20T12%3A00%3A00.000Z',
  );
});

test('usage.js mounts mountUsageExplore into #usage-explore-slot alongside #usage-top-slot', async () => {
  const prevLang = currentAppLanguage();
  const prevFetch = globalThis.fetch;
  const prevLocation = globalThis.location;
  const prevHistory = globalThis.history;
  const prevLocalStorage = globalThis.localStorage;
  const prevWindow = globalThis.window;

  await withMockDom(async () => {
    const viewEl = makeMockElement('section');
    viewEl.id = 'view-consommation';
    viewEl.classList.add('on');
    const appMock = makeMockElement('div');
    appMock.id = 'app';
    appMock.hidden = false;

    globalThis.document.querySelector = (sel) => {
      if (sel === '#view-consommation') return viewEl;
      if (sel === '#app') return appMock;
      return null;
    };
    globalThis.window = /** @type {Window & typeof globalThis} */ (/** @type {unknown} */ (globalThis));
    globalThis.localStorage = /** @type {Storage} */ (/** @type {unknown} */ ({
      getItem: () => null,
      setItem: () => {},
      removeItem: () => {},
    }));
    const locState = { pathname: '/usage', search: '', hash: '' };
    globalThis.location = /** @type {Location} */ (/** @type {unknown} */ (locState));
    globalThis.history = /** @type {History} */ (/** @type {unknown} */ ({
      replaceState: (_s, _t, u) => {
        const idx = String(u).indexOf('?');
        locState.pathname = idx >= 0 ? String(u).slice(0, idx) : String(u);
        locState.search = idx >= 0 ? String(u).slice(idx) : '';
      },
    }));
    const payload = sampleResponse();
    globalThis.fetch = /** @type {typeof fetch} */ (async () => ({
      ok: true,
      status: 200,
      headers: { get: () => null },
      text: async () => JSON.stringify(payload),
      json: async () => payload,
    }));

    try {
      const stateMod = await import('../../../web/js/shell/state.js');
      const usageMod = await import('../../../web/js/usage/usage.js');
      setAppLanguage('en');
      stateMod.setCurrent('consommation');
      assert.equal(usageMod.USAGE_EXPLORE_SLOT_ID, 'usage-explore-slot');
      await usageMod.loadUsage(true);
      await new Promise((r) => setTimeout(r, 20));

      const topSlot = findNodes(viewEl, (n) => n.id === 'usage-top-slot')[0];
      const exploreSlot = findNodes(viewEl, (n) => n.id === 'usage-explore-slot')[0];
      assert.ok(topSlot, '#usage-top-slot must be mounted');
      assert.ok(exploreSlot, '#usage-explore-slot must be mounted');
      assert.equal(topSlot.getAttribute('data-usage-slot'), 'top');
      assert.equal(exploreSlot.getAttribute('data-usage-slot'), 'explore');
      assert.ok(exploreSlot.children.length > 0, 'mountUsageExplore must populate #usage-explore-slot');
      usageMod.abortUsageInFlight();
      stateMod.setCurrent(null);
    } finally {
      setAppLanguage(prevLang);
      if (prevFetch === undefined) delete globalThis.fetch;
      else globalThis.fetch = prevFetch;
      if (prevLocation === undefined) delete globalThis.location;
      else globalThis.location = prevLocation;
      if (prevHistory === undefined) delete globalThis.history;
      else globalThis.history = prevHistory;
      if (prevLocalStorage === undefined) delete globalThis.localStorage;
      else globalThis.localStorage = prevLocalStorage;
      if (prevWindow === undefined) delete globalThis.window;
      else globalThis.window = prevWindow;
    }
  });
});
