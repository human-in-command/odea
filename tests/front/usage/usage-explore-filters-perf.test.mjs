// Unit tests for Usage screen filter UX, pagination, instant client-side metric switch,
// non-destructive filter menus, Paris datetime-local parsing, AbortController cancellation,
// hidden-view guards, and open-<select> preservation (#1550).

import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
  defaultExploreFilter,
  toParisDateTimeInput,
  verifyCompareSessionsInvariant,
} from '../../../web/js/usage/usage-explore-pure.js';
import {
  EXPLORE_SESSIONS_PAGE_SIZE,
  createExploreFilterOptionsCache,
  mergeExploreFilterOptionsCache,
  nextSessionsVisibleLimit,
  paginateExploreSessions,
  parseParisDateTimeInput,
  recomputeCompareForMetric,
  resolveExploreFilterOptions,
  resolveExploreNavigationFilter,
  validateParisDateTimeRange,
} from '../../../web/js/usage/usage-explore-view-pure.js';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';

class MockNode {}

function makeMockElement(tagName) {
  const listeners = new Map();
  const attrs = new Map();
  const el = Object.assign(new MockNode(), {
    tagName: String(tagName).toUpperCase(),
    nodeType: 1,
    parentNode: null,
    children: [],
    className: '',
    textContent: '',
    value: '',
    hidden: false,
    tabIndex: 0,
    dataset: {},
    style: { props: {}, setProperty(k, v) { this.props[k] = v; } },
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
      if (k === 'value') el.value = String(v);
    },
    getAttribute(k) { return attrs.get(k) ?? null; },
    removeAttribute(k) { attrs.delete(k); },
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
        const node = typeof n === 'string'
          ? Object.assign(new MockNode(), { nodeType: 3, textContent: n, children: [], parentNode: null })
          : n;
        node.parentNode = el;
        el.children.push(node);
      }
    },
    appendChild(n) { el.append(n); return n; },
    removeChild(c) {
      if (c && c.parentNode === el) c.parentNode = null;
      el.children = el.children.filter((x) => x !== c);
      return c;
    },
    replaceChildren(...nodes) {
      for (const ch of el.children) ch.parentNode = null;
      el.children = [];
      el.append(...nodes);
    },
    contains(target) {
      if (target === el) return true;
      for (const ch of el.children) {
        if (ch === target) return true;
        if (typeof ch.contains === 'function' && ch.contains(target)) return true;
      }
      return false;
    },
    querySelector(sel) {
      return el.querySelectorAll(sel)[0] || null;
    },
    querySelectorAll(sel) {
      const out = [];
      const attrMatch = /^\[([a-z0-9-]+)(?:="([^"]*)")?\]$/i.exec(sel);
      const classMatch = /^\.([a-z0-9_-]+)$/i.exec(sel);
      const walk = (node) => {
        for (const ch of node.children || []) {
          if (attrMatch) {
            const k = attrMatch[1];
            const v = ch.getAttribute ? ch.getAttribute(k) : null;
            const dataKey = k.startsWith('data-')
              ? k.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase())
              : null;
            const dv = dataKey && ch.dataset ? ch.dataset[dataKey] : undefined;
            const resolved = v !== null ? v : (dv !== undefined ? String(dv) : null);
            if (resolved !== null && (attrMatch[2] === undefined || resolved === attrMatch[2])) {
              out.push(ch);
            }
          } else if (classMatch && ch.className && ch.className.split(/\s+/).includes(classMatch[1])) {
            out.push(ch);
          }
          walk(ch);
        }
      };
      walk(el);
      return out;
    },
    getBoundingClientRect() { return { left: 0, width: 300, top: 0, height: 200 }; },
    setPointerCapture() {},
    focus() { if (globalThis.document) globalThis.document.activeElement = el; },
  });
  Object.defineProperty(el, 'firstChild', { get() { return el.children[0] || null; } });
  Object.defineProperty(el, 'childNodes', { get() { return el.children; } });
  Object.defineProperty(el, 'isConnected', { get() { return true; } });
  return el;
}

function nodeText(el) {
  if (!el) return '';
  return (el.textContent || '') + (el.children || []).map(nodeText).join('');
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
  const prevDispatch = globalThis.dispatchEvent;
  const winListeners = new Map();
  globalThis.Node = /** @type {typeof Node} */ (/** @type {unknown} */ (MockNode));
  globalThis.addEventListener = (type, listener) => {
    if (!winListeners.has(type)) winListeners.set(type, []);
    winListeners.get(type).push(listener);
  };
  globalThis.removeEventListener = (type, listener) => {
    const arr = winListeners.get(type);
    if (arr) winListeners.set(type, arr.filter((f) => f !== listener));
  };
  globalThis.dispatchEvent = (ev) => {
    for (const listener of winListeners.get(ev && ev.type) || []) listener(ev);
    return true;
  };
  globalThis.document = /** @type {Document} */ (/** @type {unknown} */ ({
    hidden: false,
    documentElement: makeMockElement('html'),
    body: makeMockElement('body'),
    activeElement: null,
    querySelector: () => null,
    querySelectorAll: () => [],
    addEventListener: () => {},
    removeEventListener: () => {},
    createElement: (tag) => makeMockElement(tag),
    createElementNS: (_ns, tag) => makeMockElement(tag),
    createTextNode: (txt) => Object.assign(new MockNode(), { nodeType: 3, textContent: txt, children: [] }),
  }));
  try {
    return await fn();
  } finally {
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
  }
}

function makeSession(id, overrides = {}) {
  return /** @type {any} */ ({
    id,
    code: `s${id}`,
    role: `Worker ${id}`,
    agent: `agent-${id}`,
    tool: id % 2 === 0 ? 'gemini' : 'claude-code',
    machine: 'box',
    repository: id % 2 === 0 ? 'odea' : 'docs',
    model: 'model-a',
    reasoning: null,
    level: id % 2 === 0 ? 'standard' : 'expert',
    tool_account_id: id % 2 === 0 ? 22 : 11,
    provider: id % 2 === 0 ? 'google' : 'anthropic',
    account_label: id % 2 === 0 ? 'Gemini Free' : 'Claude Pro',
    billing_tier: id % 2 === 0 ? 'free' : 'paid',
    launcher: 'human',
    thread_id: 100 + id,
    thread_subject: `Thread ${id}`,
    context_used: 10000,
    context_max: 200000,
    context_nature: 'window',
    open: id === 1,
    started_at: '2026-12-20T08:00:00Z',
    ended_at: id === 1 ? null : '2026-12-20T08:30:00Z',
    measures: {
      calls: 2, calls_partial: false,
      input: 100, input_partial: false,
      cache_write: 50, cache_write_partial: false,
      cache_read: 500, cache_read_partial: false,
      output: 20, output_partial: false,
      total_input: 150, total_input_partial: false,
    },
    ...overrides,
  });
}

function makeRichResponse(sessionCount = 2) {
  const sessions = [];
  for (let i = 1; i <= sessionCount; i += 1) {
    sessions.push(makeSession(i));
  }
  const totalMeasures = {
    calls: sessionCount * 2, calls_partial: false,
    input: sessionCount * 100, input_partial: false,
    cache_write: sessionCount * 50, cache_write_partial: false,
    cache_read: sessionCount * 500, cache_read_partial: false,
    output: sessionCount * 20, output_partial: false,
    total_input: sessionCount * 150, total_input_partial: false,
  };
  return /** @type {any} */ ({
    now: '2026-12-20T12:00:00Z',
    since: '2026-12-19T12:00:00Z',
    until: '2026-12-20T12:00:00Z',
    filter: {
      window: '24h',
      from: '2026-12-19T12:00:00Z',
      to: '2026-12-20T12:00:00Z',
      slice_from: null,
      slice_to: null,
      billing_tier: null,
      tool_account_id: null,
      project: null,
      tool: null,
      level: null,
      metric: 'calls',
      group_by: 'level',
    },
    filter_options: {
      accounts: [
        { id: 11, label: 'Claude Pro' },
        { id: 22, label: 'Gemini Free' },
        { id: 33, label: 'Local Box' },
      ],
      projects: ['docs', 'odea', 'site'],
      tools: ['claude-code', 'gemini', 'codex'],
    },
    rhythm: {
      step_s: 1800,
      bar_count: 2,
      bars: [
        {
          bar: 0,
          start: '2026-12-20T08:00:00Z',
          end: '2026-12-20T08:30:00Z',
          measures: {
            calls: 10, calls_partial: false,
            input: 500, input_partial: false,
            cache_write: 100, cache_write_partial: false,
            cache_read: 9000, cache_read_partial: false,
            output: 200, output_partial: false,
            total_input: 600, total_input_partial: false,
          },
          by_group: [
            {
              key: 'expert',
              measures: {
                calls: 8, calls_partial: false,
                input: 100, input_partial: false,
                cache_write: 80, cache_write_partial: false,
                cache_read: 1000, cache_read_partial: false,
                output: 150, output_partial: false,
                total_input: 180, total_input_partial: false,
              },
            },
            {
              key: 'standard',
              measures: {
                calls: 2, calls_partial: false,
                input: 400, input_partial: false,
                cache_write: 20, cache_write_partial: false,
                cache_read: 8000, cache_read_partial: false,
                output: 50, output_partial: false,
                total_input: 420, total_input_partial: false,
              },
            },
          ],
        },
        {
          bar: 1,
          start: '2026-12-20T08:30:00Z',
          end: '2026-12-20T09:00:00Z',
          measures: {
            calls: 4, calls_partial: false,
            input: 200, input_partial: false,
            cache_write: 50, cache_write_partial: false,
            cache_read: 1000, cache_read_partial: false,
            output: 80, output_partial: false,
            total_input: 250, total_input_partial: false,
          },
          by_group: [],
        },
      ],
      median: { calls: 7, input: 350, cache_write: 75, cache_read: 5000, output: 140 },
      slice: null,
    },
    compare: {
      group_by: 'level',
      sessions: sessionCount,
      total: totalMeasures,
      rows: [
        {
          key: 'expert',
          label: 'expert',
          billing_tier: null,
          tool_account_id: null,
          color: null,
          sessions: Math.ceil(sessionCount / 2),
          measures: {
            calls: 80, calls_partial: false,
            input: 1000, input_partial: false,
            cache_write: 400, cache_write_partial: false,
            cache_read: 1000, cache_read_partial: false,
            output: 500, output_partial: false,
            total_input: 1400, total_input_partial: false,
          },
          share_pct: 80,
        },
        {
          key: 'standard',
          label: 'standard',
          billing_tier: null,
          tool_account_id: null,
          color: null,
          sessions: Math.floor(sessionCount / 2),
          measures: {
            calls: 20, calls_partial: false,
            input: 3000, input_partial: false,
            cache_write: 100, cache_write_partial: false,
            cache_read: 9000, cache_read_partial: false,
            output: 100, output_partial: false,
            total_input: 3100, total_input_partial: false,
          },
          share_pct: 20,
        },
      ],
    },
    sessions,
  });
}

test('parseParisDateTimeInput round-trips winter (CET) and summer (CEST) regardless of host TZ', () => {
  // Winter: Paris is UTC+1
  const winterIso = parseParisDateTimeInput('2026-12-20T09:30');
  assert.equal(winterIso, '2026-12-20T08:30:00.000Z');
  assert.equal(toParisDateTimeInput(winterIso), '2026-12-20T09:30');

  // Summer: Paris is UTC+2
  const summerIso = parseParisDateTimeInput('2026-07-15T14:00');
  assert.equal(summerIso, '2026-07-15T12:00:00.000Z');
  assert.equal(toParisDateTimeInput(summerIso), '2026-07-15T14:00');

  // Validation rejects impossible calendar dates and inverted bounds.
  assert.equal(parseParisDateTimeInput('2026-02-30T10:00'), null);
  assert.equal(validateParisDateTimeRange('2026-12-20T12:00', '2026-12-20T10:00').ok, false);
  const okRange = validateParisDateTimeRange('2026-12-20T09:00', '2026-12-20T11:30');
  assert.equal(okRange.ok, true);
  assert.equal(okRange.from, '2026-12-20T08:00:00.000Z');
  assert.equal(okRange.to, '2026-12-20T10:30:00.000Z');
});

test('recomputeCompareForMetric matches domain sorting and share_pct rules without mutating input', () => {
  const baseCompare = /** @type {any} */ ({
    group_by: 'level',
    sessions: 3,
    total: {
      calls: 100, calls_partial: false,
      input: 4000, input_partial: false,
      cache_write: 500, cache_write_partial: true,
      cache_read: 10000, cache_read_partial: false,
      output: 600, output_partial: false,
      total_input: 4500, total_input_partial: true,
    },
    rows: [
      {
        key: 'expert',
        label: 'expert',
        billing_tier: null,
        tool_account_id: null,
        color: null,
        sessions: 2,
        measures: {
          calls: 80, calls_partial: false,
          input: 1000, input_partial: false,
          cache_write: 500, cache_write_partial: false,
          cache_read: 1000, cache_read_partial: false,
          output: 500, output_partial: false,
          total_input: 1500, total_input_partial: false,
        },
        share_pct: 80,
      },
      {
        key: 'standard',
        label: 'standard',
        billing_tier: null,
        tool_account_id: null,
        color: null,
        sessions: 1,
        measures: {
          calls: 20, calls_partial: false,
          input: 3000, input_partial: false,
          cache_write: null, cache_write_partial: false,
          cache_read: 9000, cache_read_partial: false,
          output: 100, output_partial: false,
          total_input: null, total_input_partial: true,
        },
        share_pct: 20,
      },
    ],
  });

  const byInput = recomputeCompareForMetric(baseCompare, 'input');
  assert.ok(byInput);
  assert.deepEqual(byInput.rows.map((r) => r.key), ['standard', 'expert']);
  assert.deepEqual(byInput.rows.map((r) => r.share_pct), [75, 25]);
  // Original order untouched.
  assert.deepEqual(baseCompare.rows.map((r) => r.key), ['expert', 'standard']);

  // Partial total yields null share_pct and places non-null rows before null rows.
  const byCw = recomputeCompareForMetric(baseCompare, 'cache_write');
  assert.ok(byCw);
  assert.deepEqual(byCw.rows.map((r) => r.key), ['expert', 'standard']);
  assert.deepEqual(byCw.rows.map((r) => r.share_pct), [null, null]);
});

test('non-destructive filter options consume PR 1 filter_options and accumulate active-window fallback without #id', () => {
  const def = defaultExploreFilter();
  const fullResp = makeRichResponse(2);
  let cache = createExploreFilterOptionsCache();
  cache = mergeExploreFilterOptionsCache(cache, fullResp, def);

  // Filter narrowed to an empty result set: PR 1 filter_options absent in this simulated fallback.
  const emptyFilteredResp = {
    ...fullResp,
    filter_options: null,
    sessions: [],
    compare: { ...fullResp.compare, sessions: 0, rows: [] },
  };
  const filtered = { ...def, toolAccountId: 11, project: 'odea', tool: 'claude-code' };
  const opts = resolveExploreFilterOptions(emptyFilteredResp, filtered, cache);
  assert.deepEqual(opts.accounts.map((a) => a.label), ['Claude Pro', 'Gemini Free', 'Local Box']);
  assert.equal(opts.accounts.some((a) => a.label.startsWith('#')), false);
  assert.deepEqual(opts.projects, ['docs', 'odea', 'site']);
  assert.deepEqual(opts.tools, ['claude-code', 'codex', 'gemini']);

  // Even when switching to another window with 0 sessions, the active account retains its human label.
  const nextWindowFilter = { ...filtered, window: /** @type {const} */ ('7d') };
  const nextWindowOpts = resolveExploreFilterOptions(emptyFilteredResp, nextWindowFilter, cache);
  const activeAcc = nextWindowOpts.accounts.find((a) => a.id === 11);
  assert.ok(activeAcc);
  assert.equal(activeAcc.label, 'Claude Pro');
});

test('sessions pagination bounds initial DOM to 50 rows, keeps total & invariant, and expands without fetching', async () => {
  const many = Array.from({ length: 125 }, (_, i) => makeSession(i + 1));
  const p1 = paginateExploreSessions(many, EXPLORE_SESSIONS_PAGE_SIZE);
  assert.equal(p1.items.length, 50);
  assert.equal(p1.total, 125);
  assert.equal(p1.remaining, 75);
  assert.equal(p1.hasMore, true);
  assert.equal(nextSessionsVisibleLimit(50, 125), 100);
  assert.equal(nextSessionsVisibleLimit(100, 125), 125);

  await withMockDom(async () => {
    setAppLanguage('en');
    const { mountUsageExplore } = await import('../../../web/js/usage/usage-explore.js');
    const resp = makeRichResponse(125);
    const inv = verifyCompareSessionsInvariant(resp.compare, resp.sessions);
    assert.equal(inv.matches, true, `invariant mismatch: ${inv.mismatches.join(', ')}`);

    let fetchCount = 0;
    const host = makeMockElement('div');
    const ctrl = mountUsageExplore(/** @type {HTMLElement} */ (/** @type {unknown} */ (host)), {
      initialSearch: '',
      hasTopData: () => true,
      onNeedTop: () => {},
      fetchUsage: async () => { fetchCount += 1; return resp; },
    });
    try {
      await new Promise((r) => setTimeout(r, 10));
      assert.equal(fetchCount, 1);

      const cards1 = findNodes(host, (n) => n.className && n.className.includes('ue-sess-card'));
      assert.equal(cards1.length, 50);
      const totalBadge = findNodes(host, (n) => n.dataset && n.dataset.ueSessionsTotal === '125');
      assert.equal(totalBadge.length, 1);

      const moreBtn1 = findNodes(host, (n) => n.dataset && n.dataset.ueShowMoreSessions === '1')[0];
      assert.ok(moreBtn1);
      moreBtn1.dispatch('click');
      assert.equal(fetchCount, 1, 'Show more must not trigger a server call');
      assert.equal(findNodes(host, (n) => n.className && n.className.includes('ue-sess-card')).length, 100);

      const moreBtn2 = findNodes(host, (n) => n.dataset && n.dataset.ueShowMoreSessions === '1')[0];
      assert.ok(moreBtn2);
      moreBtn2.dispatch('click');
      assert.equal(findNodes(host, (n) => n.className && n.className.includes('ue-sess-card')).length, 125);
      assert.equal(findNodes(host, (n) => n.dataset && n.dataset.ueShowMoreSessions === '1').length, 0);
    } finally {
      ctrl.destroy();
      setAppLanguage('fr');
    }
  });
});

test('metric switch is instant (0 fetches) and filter/groupBy click does 0 synchronous full redraw before response', async () => {
  await withMockDom(async () => {
    const { mountUsageExplore } = await import('../../../web/js/usage/usage-explore.js');
    const { t: tr } = await import('../../../web/js/i18n/i18n.js');
    const resp = makeRichResponse(2);
    resp.compare.total.calls = 100;
    resp.compare.total.input = 4000;
    /** @type {Array<{ url: string, signal?: AbortSignal, resolve: (v: any) => void, reject: (e: any) => void }>} */
    const calls = [];
    const syncedUrls = [];
    const host = makeMockElement('div');
    const ctrl = mountUsageExplore(/** @type {HTMLElement} */ (/** @type {unknown} */ (host)), {
      initialSearch: '',
      hasTopData: () => true,
      onNeedTop: () => {},
      syncUrl: (u) => syncedUrls.push(u),
      fetchUsage: (url, opts) => new Promise((resolve, reject) => {
        calls.push({ url, signal: opts && opts.signal, resolve, reject });
      }),
    });
    try {
      assert.equal(calls.length, 1);
      calls[0].resolve(resp);
      await new Promise((r) => setTimeout(r, 10));

      // Instant client-side metric switch: 0 server calls, Compare rows reordered to standard first.
      const inputBtn = findNodes(host, (n) => n.tagName === 'BUTTON' && n.textContent === tr('usage_explore.metric_input'))[0];
      assert.ok(inputBtn);
      inputBtn.dispatch('click');
      assert.equal(calls.length, 1, 'metric switch must make zero server requests');
      assert.equal(syncedUrls.some((u) => u.includes('metric=input')), true);
      const cmpBtns = findNodes(host, (n) => n.className && n.className.includes('ue-cmp-btn'));
      assert.equal(nodeText(cmpBtns[0]), tr('tier.20.label')); // standard (3000) > expert (1000)

      // Record existing sessions card node identity before clicking groupBy.
      const sessionsBefore = findNodes(host, (n) => n.className && n.className.includes('ue-sess-card'));
      const firstCardBefore = sessionsBefore[0];
      const bodyHost = findNodes(host, (n) => n.className && n.className.includes('ue-body-host'))[0];

      // Click groupBy = 'tool': immediate highlight & aria-busy="true", ZERO synchronous session redraw.
      const toolPill = findNodes(host, (n) => n.dataset && n.dataset.ueGroupBy === 'tool')[0];
      assert.ok(toolPill);
      toolPill.dispatch('click');
      assert.equal(calls.length, 2);
      assert.equal(toolPill.getAttribute('aria-pressed'), 'true');
      assert.equal(bodyHost.getAttribute('aria-busy'), 'true');
      const firstCardDuringFetch = findNodes(host, (n) => n.className && n.className.includes('ue-sess-card'))[0];
      assert.equal(firstCardDuringFetch, firstCardBefore, 'sessions list must not synchronously redraw before response');

      // Rapid click to 7d aborts the in-flight groupBy request without errorBox.
      const btn7d = findNodes(host, (n) => n.tagName === 'BUTTON' && n.textContent === tr('usage_explore.win_7d'))[0];
      btn7d.dispatch('click');
      assert.equal(calls.length, 3);
      assert.equal(calls[1].signal && calls[1].signal.aborted, true, 'previous request must be aborted on new filter click');

      const abortErr = new Error('aborted');
      abortErr.name = 'AbortError';
      calls[1].reject(abortErr);
      await new Promise((r) => setTimeout(r, 10));
      assert.equal(findNodes(host, (n) => n.className && n.className.includes('error-line')).length, 0);

      calls[2].resolve({ ...resp, compare: { ...resp.compare, group_by: 'tool' } });
      await new Promise((r) => setTimeout(r, 10));
      assert.equal(bodyHost.getAttribute('aria-busy'), 'false');
    } finally {
      ctrl.destroy();
    }
  });
});

test('hidden view guard prevents late render, open <select> survives refresh, and sentinel Compare keys are non-clickable', async () => {
  await withMockDom(async () => {
    const { mountUsageExplore } = await import('../../../web/js/usage/usage-explore.js');
    const resp = makeRichResponse(2);
    resp.compare = {
      group_by: 'tool',
      sessions: 2,
      total: resp.compare.total,
      rows: [
        { key: '?', label: '?', billing_tier: null, tool_account_id: null, color: null, sessions: 1, measures: resp.sessions[0].measures, share_pct: 50 },
        { key: 'gemini', label: 'gemini', billing_tier: null, tool_account_id: null, color: null, sessions: 1, measures: resp.sessions[1].measures, share_pct: 50 },
      ],
    };

    let active = true;
    /** @type {Array<{ resolve: (v: any) => void, signal?: AbortSignal }>} */
    const calls = [];
    const host = makeMockElement('div');
    const ctrl = mountUsageExplore(/** @type {HTMLElement} */ (/** @type {unknown} */ (host)), {
      initialSearch: '',
      isActive: () => active,
      hasTopData: () => true,
      onNeedTop: () => {},
      fetchUsage: (_url, opts) => new Promise((resolve) => { calls.push({ resolve, signal: opts && opts.signal }); }),
    });
    try {
      calls[0].resolve(resp);
      await new Promise((r) => setTimeout(r, 10));

      // Sentinel '?' is rendered as non-clickable span, while 'gemini' is clickable button.
      const cmpBtns = findNodes(host, (n) => n.className && n.className.includes('ue-cmp-btn'));
      assert.equal(cmpBtns.length, 1);

      // Focus Account <select>: refresh must NOT replace the <select> node or its options while focused.
      const selects = findNodes(host, (n) => n.tagName === 'SELECT');
      const accountSelect = selects[0];
      assert.ok(accountSelect);
      accountSelect.focus();
      assert.equal(ctrl.isInteractionActive(), true);
      const initialOptionNodes = [...accountSelect.children];

      const refreshP = ctrl.refresh();
      calls[1].resolve({
        ...resp,
        filter_options: { accounts: [{ id: 11, label: 'Claude Pro' }, { id: 99, label: 'New Account' }], projects: ['odea'], tools: ['gemini'] },
      });
      await refreshP;
      const selectsAfter = findNodes(host, (n) => n.tagName === 'SELECT');
      assert.equal(selectsAfter[0], accountSelect, 'open <select> element must not be replaced on refresh');
      assert.deepEqual(accountSelect.children, initialOptionNodes, 'focused <select> options must stay untouched until blur');

      // Blur flushes deferred option update.
      globalThis.document.activeElement = null;
      accountSelect.dispatch('blur');
      assert.equal(accountSelect.children.some((o) => o.textContent === 'New Account'), true);

      // Navigating away aborts in-flight fetch and suppresses hidden renders.
      const cardsBeforeLeave = findNodes(host, (n) => n.className && n.className.includes('ue-sess-card'));
      void ctrl.refresh();
      assert.equal(calls.length, 3);
      active = false;
      ctrl.abortInFlight();
      assert.equal(calls[2].signal && calls[2].signal.aborted, true);
      calls[2].resolve(makeRichResponse(5));
      await new Promise((r) => setTimeout(r, 10));
      assert.equal(findNodes(host, (n) => n.className && n.className.includes('ue-sess-card')).length, cardsBeforeLeave.length);
    } finally {
      ctrl.destroy();
    }
  });
});

test('resolveExploreNavigationFilter preserves active filters on tab return and adopts URL on popstate or deep link', () => {
  const filtered = { ...defaultExploreFilter(), window: /** @type {const} */ ('7d'), project: 'odea' };

  // Tab return (/usage without query) keeps active filter and signals URL re-sync.
  const tabReturn = resolveExploreNavigationFilter({
    currentFilter: filtered,
    locationSearch: '',
    isPopState: false,
  });
  assert.equal(tabReturn.filter.window, '7d');
  assert.equal(tabReturn.filter.project, 'odea');
  assert.equal(tabReturn.syncUrlNeeded, true);

  // Browser Back to /usage resets to URL state.
  const backToDefault = resolveExploreNavigationFilter({
    currentFilter: filtered,
    locationSearch: '',
    isPopState: true,
  });
  assert.equal(backToDefault.filter.window, '24h');
  assert.equal(backToDefault.filter.project, null);
  assert.equal(backToDefault.syncUrlNeeded, false);

  // Deep link adopts the new URL query.
  const deepLink = resolveExploreNavigationFilter({
    currentFilter: filtered,
    locationSearch: '?window=30d&tool=gemini',
    isPopState: false,
  });
  assert.equal(deepLink.filter.window, '30d');
  assert.equal(deepLink.filter.tool, 'gemini');
  assert.equal(deepLink.syncUrlNeeded, false);
});

test('custom range popover preserves user draft on validation error and submits Paris-parsed UTC ISO', async () => {
  await withMockDom(async () => {
    const { mountUsageExplore } = await import('../../../web/js/usage/usage-explore.js');
    const { t: tr } = await import('../../../web/js/i18n/i18n.js');
    const resp = makeRichResponse(2);
    /** @type {string[]} */
    const urls = [];
    const host = makeMockElement('div');
    const ctrl = mountUsageExplore(/** @type {HTMLElement} */ (/** @type {unknown} */ (host)), {
      initialSearch: '',
      hasTopData: () => true,
      onNeedTop: () => {},
      fetchUsage: async (u) => { urls.push(u); return resp; },
    });
    try {
      await new Promise((r) => setTimeout(r, 10));
      const customBtn = findNodes(host, (n) => n.tagName === 'BUTTON' && n.textContent === tr('usage_explore.win_custom'))[0];
      assert.ok(customBtn);
      customBtn.dispatch('click');

      const inputs = findNodes(host, (n) => n.className && n.className.includes('ue-range-inp'));
      assert.equal(inputs.length, 2);
      const applyBtn = findNodes(host, (n) => n.tagName === 'BUTTON' && n.textContent === tr('usage_explore.range_apply'))[0];
      assert.ok(applyBtn);

      // Inverted range shows inline error while preserving the user's edited inputs.
      inputs[0].value = '2026-12-20T12:00';
      inputs[0].dispatch('input');
      inputs[1].value = '2026-12-20T09:00';
      inputs[1].dispatch('input');
      applyBtn.dispatch('click');
      assert.equal(urls.length, 1);
      const errEl = findNodes(host, (n) => n.className && n.className.includes('ue-range-err'))[0];
      assert.equal(errEl.hidden, false);
      assert.equal(inputs[0].value, '2026-12-20T12:00');
      assert.equal(inputs[1].value, '2026-12-20T09:00');

      // Valid Paris range converts 09:00–11:00 CET to 08:00Z–10:00Z regardless of host TZ.
      inputs[0].value = '2026-12-20T09:00';
      inputs[0].dispatch('input');
      inputs[1].value = '2026-12-20T11:00';
      inputs[1].dispatch('input');
      applyBtn.dispatch('click');
      await new Promise((r) => setTimeout(r, 10));
      assert.equal(urls.length, 2);
      assert.equal(ctrl.getFilter().window, 'custom');
      assert.equal(ctrl.getFilter().from, '2026-12-20T08:00:00.000Z');
      assert.equal(ctrl.getFilter().to, '2026-12-20T10:00:00.000Z');
    } finally {
      ctrl.destroy();
    }
  });
});

test('rhythm bar keyboard Enter selects and toggles a time slice', async () => {
  await withMockDom(async () => {
    const { mountUsageExplore } = await import('../../../web/js/usage/usage-explore.js');
    const resp = makeRichResponse(2);
    const host = makeMockElement('div');
    const ctrl = mountUsageExplore(/** @type {HTMLElement} */ (/** @type {unknown} */ (host)), {
      initialSearch: '',
      hasTopData: () => true,
      onNeedTop: () => {},
      fetchUsage: async () => resp,
    });
    try {
      await new Promise((r) => setTimeout(r, 10));
      const track = findNodes(host, (n) => n.className && n.className.split(/\s+/).includes('ue-bars-track'))[0];
      const bars = findNodes(host, (n) => n.className && n.className.split(/\s+/).includes('ue-bar'));
      assert.ok(track && bars.length >= 2);
      bars[0].focus();
      let prevented = false;
      track.dispatch('keydown', { key: 'Enter', preventDefault() { prevented = true; } });
      assert.equal(prevented, true);
      assert.equal(ctrl.getFilter().sliceFrom, '2026-12-20T08:00:00Z');
      assert.equal(ctrl.getFilter().sliceTo, '2026-12-20T08:30:00Z');
    } finally {
      ctrl.destroy();
    }
  });
});

test('usage.js aborts in-flight fetch on route departure, defers hidden odea:context-filter until return, and skips background refresh when filtered', async () => {
  const prevWindow = globalThis.window;
  const prevFetch = globalThis.fetch;
  const prevLocation = globalThis.location;
  const prevHistory = globalThis.history;
  const prevLocalStorage = globalThis.localStorage;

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
    const locState = { pathname: '/usage', search: '?window=7d', hash: '' };
    globalThis.location = /** @type {Location} */ (/** @type {unknown} */ (locState));
    globalThis.history = /** @type {History} */ (/** @type {unknown} */ ({
      replaceState: (_s, _t, u) => {
        const idx = String(u).indexOf('?');
        locState.pathname = idx >= 0 ? String(u).slice(0, idx) : String(u);
        locState.search = idx >= 0 ? String(u).slice(idx) : '';
      },
    }));

    /** @type {Array<{ url: string, signal?: AbortSignal, resolve: (r: any) => void }>} */
    const fetches = [];
    const okResp = (body) => ({
      ok: true,
      status: 200,
      headers: { get: () => null },
      json: async () => body,
    });
    globalThis.fetch = /** @type {typeof fetch} */ ((url, init) => new Promise((resolve, reject) => {
      const sig = init && init.signal;
      if (sig && sig.aborted) {
        const err = new Error('aborted');
        err.name = 'AbortError';
        reject(err);
        return;
      }
      if (sig) {
        sig.addEventListener('abort', () => {
          const err = new Error('aborted');
          err.name = 'AbortError';
          reject(err);
        }, { once: true });
      }
      fetches.push({ url: String(url), signal: sig || undefined, resolve });
    }));

    const stateMod = await import('../../../web/js/shell/state.js');
    const usageMod = await import('../../../web/js/usage/usage.js');
    const resp = makeRichResponse(2);
    try {
      stateMod.setCurrent('consommation');
      assert.equal(usageMod.isUsageViewActive(), true);

      // Initial filtered load (`?window=7d`) starts Explorer + 24h Top fetches.
      const load1 = usageMod.loadUsage(true);
      await new Promise((r) => setTimeout(r, 15));
      assert.equal(fetches.length >= 2, true);
      for (const f of fetches) f.resolve(okResp(resp));
      await load1;
      const countAfterMount = fetches.length;

      // Background refresh (`full === false`) while filtered (`window=7d`) issues 0 fetches.
      await usageMod.loadUsage(false);
      assert.equal(fetches.length, countAfterMount, 'background refresh must skip when filtered');

      // Explicit reload (`full === true`) while filtered still reloads, then route departure aborts it.
      const load2 = usageMod.loadUsage(true);
      await new Promise((r) => setTimeout(r, 15));
      assert.equal(fetches.length > countAfterMount, true);
      const inFlightSignals = fetches.slice(countAfterMount).map((f) => f.signal);
      stateMod.setCurrent('threads');
      viewEl.classList.remove('on');
      globalThis.dispatchEvent(new Event('odea:navigation'));
      await load2;
      assert.equal(inFlightSignals.every((s) => Boolean(s && s.aborted)), true, 'leaving view must abort in-flight requests');
      const countAfterLeave = fetches.length;

      // `odea:context-filter` while hidden does NOT fetch (marks stale).
      globalThis.dispatchEvent(new Event('odea:context-filter'));
      await new Promise((r) => setTimeout(r, 15));
      assert.equal(fetches.length, countAfterLeave, 'hidden view must not fetch on odea:context-filter');

      // Returning to Usage (even via `loadUsage(false)` or `loadUsage(true)`) reloads because contextStale is true.
      stateMod.setCurrent('consommation');
      viewEl.classList.add('on');
      locState.search = '';
      const loadReturn = usageMod.loadUsage(true);
      await new Promise((r) => setTimeout(r, 15));
      assert.equal(fetches.length > countAfterLeave, true, 'returning after hidden context-filter must reload');
      assert.match(locState.search, /window=7d/, 'tab return must re-sync active filter to URL');
      for (const f of fetches.slice(countAfterLeave)) f.resolve(okResp(resp));
      await loadReturn;
    } finally {
      usageMod.abortUsageInFlight();
      stateMod.setCurrent(null);
      if (prevWindow === undefined) delete globalThis.window;
      else globalThis.window = prevWindow;
      if (prevFetch === undefined) delete globalThis.fetch;
      else globalThis.fetch = prevFetch;
      if (prevLocation === undefined) delete globalThis.location;
      else globalThis.location = prevLocation;
      if (prevHistory === undefined) delete globalThis.history;
      else globalThis.history = prevHistory;
      if (prevLocalStorage === undefined) delete globalThis.localStorage;
      else globalThis.localStorage = prevLocalStorage;
    }
  });
});
