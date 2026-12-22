// Tests for Usage screen lot 2 (#1380): top summary, quotas, handoffs & standby,
// and long-conversation cost (pure view-models + slot contract).

import test from 'node:test';
import assert from 'node:assert/strict';
import { currentAppLanguage, setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';
import {
  buildContextCostModel,
  buildHandoffsModel,
  buildHeadlineModel,
  buildSubscriptionsModel,
  formatAvgCallCost,
  formatDurationSeconds,
  hasUsageTopData,
} from '../../../web/js/usage/usage-top-pure.js';

const NOW_MS = Date.parse('2026-12-20T12:50:00Z');
const SINCE = '2026-12-19T12:50:00Z';
const UNTIL = '2026-12-20T12:50:00Z';

function baseMeasures(overrides = {}) {
  return {
    calls: 18420,
    calls_partial: false,
    input: 45000000,
    input_partial: false,
    cache_write: 12000000,
    cache_write_partial: false,
    cache_read: 2760000000,
    cache_read_partial: false,
    output: 9430000,
    output_partial: false,
    total_input: 57000000,
    total_input_partial: false,
    ...overrides,
  };
}

test('hasUsageTopData returns false when optional lot 1 fields are absent', () => {
  assert.equal(hasUsageTopData(null), false);
  assert.equal(hasUsageTopData(/** @type {any} */ ({ window: '24h', sessions: [] })), false);
  assert.equal(hasUsageTopData(/** @type {any} */ ({ headline: { case: 'holds', since: SINCE, until: UNTIL } })), true);
});

test('buildHeadlineModel formats all four closed-list cases in FR and EN without guessing', () => {
  const base = {
    since: SINCE,
    until: UNTIL,
    primary_account_id: 1,
    primary_account_label: 'Acct-Alpha',
    primary_scope: 'week',
    primary_window: '7d',
    resets_at: '2026-12-20T13:37:00Z',
    full_at: '2026-12-21T08:00:00Z',
    affected_count: 2,
    sessions: 42,
    measures: baseMeasures({ calls: null, calls_partial: true }),
    paid_calls: 1400,
    paid_calls_partial: false,
    free_calls: 300,
    free_calls_partial: false,
    local_calls: null,
    local_calls_partial: false,
    paid_share_pct: 82,
    free_share_pct: 18,
    local_share_pct: null,
    handoffs_succeeded: 71,
    handoffs_total: 72,
    wakes_count: 17,
  };

  const exhFr = buildHeadlineModel({ ...base, case: 'exhausted' }, NOW_MS, 'fr');
  assert.ok(exhFr);
  assert.equal(exhFr.tone, 'bad');
  assert.match(exhFr.title, /Acct-Alpha est épuisé · retour dans 47 min/);
  assert.ok(exhFr.titleDate);
  assert.match(exhFr.meta, /^inconnu · 42 sessions$/);

  const partialFr = buildHeadlineModel({
    ...base,
    case: 'holds',
    measures: baseMeasures({ calls: 1500, calls_partial: true }),
    paid_calls: 1200,
    paid_calls_partial: true,
    paid_share_pct: null,
    free_share_pct: null,
    local_share_pct: null,
  }, NOW_MS, 'fr');
  assert.ok(partialFr);
  assert.match(partialFr.meta, /1\s?500 appels \(partiel\)/);
  assert.match(partialFr.facts.find((f) => f.key === 'paid')?.value || '', /1\s?200 appels \(partiel\)/);
  assert.equal(partialFr.facts.find((f) => f.key === 'paid')?.sub, 'inconnu');
  assert.equal(exhFr.facts.find((f) => f.key === 'local')?.value, 'inconnu');
  assert.equal(exhFr.facts.find((f) => f.key === 'handoffs')?.value, '71 / 72');
  assert.equal(exhFr.facts.find((f) => f.key === 'handoffs')?.sub, '17 réveils');

  const exhEn = buildHeadlineModel({ ...base, case: 'exhausted' }, NOW_MS, 'en');
  assert.ok(exhEn);
  assert.match(exhEn.title, /Acct-Alpha is exhausted · resets in 47 min/);
  assert.equal(exhEn.facts.find((f) => f.key === 'local')?.value, 'unknown');

  const runsOutEn = buildHeadlineModel({ ...base, case: 'runs_out', affected_count: 1 }, NOW_MS, 'en');
  assert.ok(runsOutEn);
  assert.equal(runsOutEn.tone, 'warn');
  assert.match(runsOutEn.title, /will likely run out before reset/);
  assert.equal(runsOutEn.extraAffected, null);

  const holdsFr = buildHeadlineModel({ ...base, case: 'holds', affected_count: 0 }, NOW_MS, 'fr');
  assert.ok(holdsFr);
  assert.equal(holdsFr.tone, 'calm');
  assert.match(holdsFr.title, /Tous les abonnements tiennent/);

  const insuffEn = buildHeadlineModel(/** @type {any} */ ({
    ...base,
    case: 'insufficient',
    affected_count: 0,
    handoffs_succeeded: null,
    handoffs_total: null,
    wakes_count: null,
  }), NOW_MS, 'en');
  assert.ok(insuffEn);
  assert.equal(insuffEn.tone, 'neutral');
  assert.match(insuffEn.title, /Not enough measurements/);
  assert.equal(insuffEn.facts.find((f) => f.key === 'handoffs')?.value, 'unknown');
  assert.equal(insuffEn.facts.find((f) => f.key === 'handoffs')?.sub, 'unknown');
});

test('buildSubscriptionsModel shows exhausted (never full) and includes zero-call free/local rows', () => {
  const modelFr = buildSubscriptionsModel({
    since: SINCE,
    until: UNTIL,
    paid: [
      {
        tool_account_id: 1,
        account_label: 'Acct-Paid-1',
        provider: 'provider-a',
        scope: 'week',
        window: '7d',
        utilization: 100,
        verdict: 'full',
        elapsed_pct: 64,
        resets_at: '2026-12-20T13:37:00Z',
        full_at: null,
        full_earliest: null,
        full_latest: null,
        recent_pace: null,
        usual_pace: null,
        reserve: { tokens: 1100000, calls: 4400, calls_measure: 'measured', consumed_pct: 100, previous_cycle: false },
        cache_duration_s: 3600,
      },
      {
        tool_account_id: 2,
        account_label: 'Acct-Paid-2',
        provider: 'provider-b',
        scope: 'month',
        window: '30d',
        utilization: 73,
        verdict: 'runs_out',
        elapsed_pct: 40,
        resets_at: '2027-01-17T00:00:00Z',
        full_at: '2026-12-24T12:00:00Z',
        full_earliest: '2026-12-24T06:00:00Z',
        full_latest: '2026-12-25T00:00:00Z',
        recent_pace: 2.1,
        usual_pace: 1.4,
        reserve: { tokens: 2200000, calls: null, calls_measure: 'not_reported', consumed_pct: 73, previous_cycle: true },
        cache_duration_s: null,
      },
    ],
    free: [
      {
        tool_account_id: 3,
        account_label: 'Acct-Free-Zero',
        provider: 'provider-free',
        billing_tier: 'free',
        sessions_24h: 0,
        calls_24h: 0,
        calls_measure_24h: 'measured',
        sessions_7d: 2,
        calls_7d: 18,
        calls_measure_7d: 'measured',
        active_seconds_7d: 400,
        last_activity_at: null,
        available: true,
      },
    ],
    local: [
      {
        tool_account_id: 4,
        account_label: 'Local-Node',
        provider: 'local-runner',
        billing_tier: 'local',
        sessions_24h: 0,
        calls_24h: null,
        calls_measure_24h: 'not_reported',
        sessions_7d: 5,
        calls_7d: 2046,
        calls_measure_7d: 'measured',
        active_seconds_7d: 18000,
        last_activity_at: '2026-12-19T11:48:00Z',
        available: true,
      },
    ],
  }, NOW_MS, 'fr');

  assert.ok(modelFr);
  assert.equal(modelFr.paid.length, 2);
  assert.match(modelFr.paid[0].verdictText, /Épuisé/);
  assert.doesNotMatch(modelFr.paid[0].verdictText, /Plein/);
  assert.equal(modelFr.paid[0].cacheText, '1 h');
  assert.equal(modelFr.paid[1].cacheText, 'inconnu');
  assert.match(modelFr.paid[1].reserveSub || '', /cycle préc\./);
  assert.equal(modelFr.free.length, 1);
  assert.match(modelFr.free[0].activity24h, /0 appel/);
  assert.equal(modelFr.local.length, 1);
  assert.match(modelFr.local[0].activity24h, /inconnu/);

  const modelEn = buildSubscriptionsModel({
    since: SINCE,
    until: UNTIL,
    paid: [{
      tool_account_id: 1,
      account_label: 'Acct-Paid-1',
      provider: 'provider-a',
      scope: 'week',
      window: '7d',
      utilization: 100,
      verdict: 'full',
      elapsed_pct: 64,
      resets_at: '2026-12-20T13:37:00Z',
      full_at: null,
      full_earliest: null,
      full_latest: null,
      recent_pace: null,
      usual_pace: null,
      reserve: null,
      cache_duration_s: null,
    }],
    free: [],
    local: [],
  }, NOW_MS, 'en');
  assert.ok(modelEn);
  assert.match(modelEn.paid[0].verdictText, /Exhausted/);
  assert.doesNotMatch(modelEn.paid[0].verdictText, /Full/);
});

test('buildSubscriptionsModel progressive disclosure: collapsed vs expanded and hidden entry labels', () => {
  const mkPaid = (id, verdict) => ({
    tool_account_id: id,
    account_label: `Acct-${id}`,
    provider: 'provider-a',
    scope: 'week',
    window: '7d',
    utilization: 50,
    verdict,
    elapsed_pct: 40,
    resets_at: '2026-12-21T00:00:00Z',
    full_at: verdict === 'likely_runs_out' || verdict === 'runs_out' ? '2026-12-20T20:00:00Z' : null,
    full_earliest: null,
    full_latest: null,
    recent_pace: null,
    usual_pace: null,
    reserve: verdict === 'full'
      ? { tokens: 1000, calls: 5, calls_measure: 'measured', consumed_pct: 100, previous_cycle: false }
      : null,
    cache_duration_s: null,
  });
  const mkTier = (id, billing_tier) => ({
    tool_account_id: id,
    account_label: `Tier-${id}`,
    provider: 'provider-free',
    billing_tier,
    sessions_24h: 0,
    calls_24h: 0,
    calls_measure_24h: 'measured',
    sessions_7d: 0,
    calls_7d: 0,
    calls_measure_7d: 'measured',
    active_seconds_7d: 0,
    last_activity_at: null,
    available: true,
  });

  const mixed = {
    since: SINCE,
    until: UNTIL,
    paid: [
      mkPaid(1, 'full'),
      mkPaid(2, 'runs_out'),
      mkPaid(3, 'likely_runs_out'),
      mkPaid(4, 'holds'),
      mkPaid(5, 'likely_holds'),
      mkPaid(6, 'unknown'),
    ],
    free: [mkTier(7, 'free')],
    local: [mkTier(8, 'local')],
  };

  const collapsedFr = buildSubscriptionsModel(mixed, NOW_MS, 'fr');
  assert.ok(collapsedFr);
  assert.equal(collapsedFr.expanded, false);
  assert.deepEqual(collapsedFr.visiblePaid.map((r) => r.accountLabel), ['Acct-1', 'Acct-2', 'Acct-3']);
  assert.equal(collapsedFr.visibleFree.length, 0);
  assert.equal(collapsedFr.visibleLocal.length, 0);
  assert.equal(collapsedFr.hiddenCount, 5);
  assert.equal(collapsedFr.emptyPressureText, null);
  assert.equal(
    collapsedFr.toggleLabel,
    'Afficher 5 autres entrées (autres fenêtres payantes, gratuit et local)',
  );

  const collapsedEn = buildSubscriptionsModel(mixed, NOW_MS, 'en', false);
  assert.ok(collapsedEn);
  assert.equal(
    collapsedEn.toggleLabel,
    'Show 5 hidden entries (other paid windows, free and local accounts)',
  );

  const expandedEn = buildSubscriptionsModel(mixed, NOW_MS, 'en', true);
  assert.ok(expandedEn);
  assert.equal(expandedEn.expanded, true);
  assert.equal(expandedEn.visiblePaid.length, 6);
  assert.equal(expandedEn.visibleFree.length, 1);
  assert.equal(expandedEn.visibleLocal.length, 1);
  assert.equal(expandedEn.emptyPressureText, null);
  assert.equal(expandedEn.toggleLabel, 'Hide other windows and accounts');

  const expandedFr = buildSubscriptionsModel(mixed, NOW_MS, 'fr', true);
  assert.ok(expandedFr);
  assert.equal(expandedFr.toggleLabel, 'Masquer les autres fenêtres et comptes');

  const allHold = {
    since: SINCE,
    until: UNTIL,
    paid: [mkPaid(1, 'holds'), mkPaid(2, 'likely_holds')],
    free: [],
    local: [],
  };
  const holdCollapsedFr = buildSubscriptionsModel(allHold, NOW_MS, 'fr');
  assert.ok(holdCollapsedFr);
  assert.equal(holdCollapsedFr.visiblePaid.length, 0);
  assert.equal(holdCollapsedFr.emptyPressureText, 'Toutes les fenêtres tiennent.');
  assert.equal(holdCollapsedFr.hiddenCount, 2);
  assert.equal(
    holdCollapsedFr.toggleLabel,
    'Afficher 2 autres entrées (autres fenêtres payantes, gratuit et local)',
  );

  const holdCollapsedEn = buildSubscriptionsModel(allHold, NOW_MS, 'en');
  assert.ok(holdCollapsedEn);
  assert.equal(holdCollapsedEn.emptyPressureText, 'All windows hold.');
  assert.equal(
    holdCollapsedEn.toggleLabel,
    'Show 2 hidden entries (other paid windows, free and local accounts)',
  );

  const withUnknown = {
    since: SINCE,
    until: UNTIL,
    paid: [mkPaid(1, 'holds'), mkPaid(2, 'unknown')],
    free: [],
    local: [],
  };
  const unknownCollapsedFr = buildSubscriptionsModel(withUnknown, NOW_MS, 'fr');
  assert.ok(unknownCollapsedFr);
  assert.equal(unknownCollapsedFr.visiblePaid.length, 0);
  assert.equal(unknownCollapsedFr.emptyPressureText, 'Aucune fenêtre sous tension connue.');
  assert.equal(unknownCollapsedFr.hiddenCount, 2);

  const unknownCollapsedEn = buildSubscriptionsModel(withUnknown, NOW_MS, 'en');
  assert.ok(unknownCollapsedEn);
  assert.equal(unknownCollapsedEn.emptyPressureText, 'No window under known pressure.');
  assert.equal(unknownCollapsedEn.hiddenCount, 2);

  const singleHidden = {
    since: SINCE,
    until: UNTIL,
    paid: [mkPaid(1, 'holds')],
    free: [],
    local: [],
  };
  const singleHiddenFr = buildSubscriptionsModel(singleHidden, NOW_MS, 'fr');
  assert.ok(singleHiddenFr);
  assert.equal(
    singleHiddenFr.toggleLabel,
    'Afficher 1 autre entrée (autres fenêtres payantes, gratuit et local)',
  );
  const singleHiddenEn = buildSubscriptionsModel(singleHidden, NOW_MS, 'en');
  assert.ok(singleHiddenEn);
  assert.equal(
    singleHiddenEn.toggleLabel,
    'Show 1 hidden entry (other paid windows, free and local accounts)',
  );

  const nothingHidden = buildSubscriptionsModel({ since: SINCE, until: UNTIL, paid: [], free: [], local: [] }, NOW_MS, 'en');
  assert.ok(nothingHidden);
  assert.equal(nothingHidden.emptyPressureText, 'All windows hold.');
  assert.equal(nothingHidden.hiddenCount, 0);
  assert.equal(nothingHidden.toggleLabel, null);
});

test('buildHandoffsModel and buildContextCostModel format numbers and unknown values', () => {
  const ho = buildHandoffsModel({
    since: SINCE,
    until: UNTIL,
    succeeded: 71,
    failed: 1,
    median_duration_s: 45,
    by_cause: [
      { cause: 'context', succeeded: 52, failed: 1, median_duration_s: 45 },
      { cause: 'quota', succeeded: 10, failed: 0, median_duration_s: 2 },
      { cause: 'manual', succeeded: 9, failed: 0, median_duration_s: null },
    ],
    sleep: { hibernated: 20, woken: 17, wake_failed: 3, closed: 17 },
  }, 'en');

  assert.ok(ho);
  assert.equal(ho.causes.length, 3);
  assert.equal(ho.causes[0].ratio, '52 / 53');
  assert.equal(ho.causes[0].failedText, '1 failed');
  assert.equal(ho.causes[2].medianText, 'med. unknown');
  assert.equal(ho.sleepItems.length, 4);

  const cc = buildContextCostModel({
    since: SINCE,
    until: UNTIL,
    buckets: [
      { bucket: 'gt_300k', calls: 120, avg_cost_usd: 0.046 },
      { bucket: 'lt_100k', calls: 800, avg_cost_usd: 0.021 },
      { bucket: '200k_300k', calls: 210, avg_cost_usd: null },
    ],
  }, 'fr');

  assert.ok(cc);
  assert.deepEqual(cc.buckets.map((b) => b.bucket), ['lt_100k', '200k_300k', 'gt_300k']);
  assert.equal(cc.buckets[0].costText, '2,1 ¢');
  assert.equal(cc.buckets[1].costText, 'inconnu');
  assert.equal(cc.buckets[2].barPct, 100);
  assert.equal(formatDurationSeconds(125, 'fr'), '2 min');
  assert.equal(formatAvgCallCost(0.25, 'en'), '$0.25');
});

class MockNode {}

function makeMockEl(tagName) {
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
    id: '',
    dataset: {},
    style: { props: {}, setProperty(k, v) { this.props[k] = v; } },
    classList: {
      add(...cls) {
        const s = new Set(el.className.split(/\s+/).filter(Boolean));
        for (const c of cls) s.add(c);
        el.className = [...s].join(' ');
      },
      remove(...cls) {
        const s = new Set(el.className.split(/\s+/).filter(Boolean));
        for (const c of cls) s.delete(c);
        el.className = [...s].join(' ');
      },
      toggle(c, force) {
        const s = new Set(el.className.split(/\s+/).filter(Boolean));
        const want = force === undefined ? !s.has(c) : Boolean(force);
        if (want) s.add(c); else s.delete(c);
        el.className = [...s].join(' ');
        return want;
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
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push(fn);
    },
    removeEventListener(type, fn) {
      const arr = listeners.get(type);
      if (arr) listeners.set(type, arr.filter((f) => f !== fn));
    },
    contains(target) {
      if (target === el) return true;
      for (const ch of el.children) {
        if (ch === target || (typeof ch.contains === 'function' && ch.contains(target))) return true;
      }
      return false;
    },
    append(...nodes) {
      for (const n of nodes) {
        if (n == null) continue;
        el.children.push(typeof n === 'string' ? { nodeType: 3, textContent: n, children: [] } : n);
        if (typeof n === 'object') n.parent = el;
      }
    },
    appendChild(n) { el.append(n); return n; },
    removeChild(c) { el.children = el.children.filter((x) => x !== c); return c; },
    replaceChildren(...nodes) { el.children = []; el.append(...nodes); },
    querySelectorAll(sel) {
      const parts = sel.split('.').filter(Boolean);
      const out = [];
      const walk = (node) => {
        if (!node || typeof node !== 'object') return;
        if (parts.length && typeof node.className === 'string') {
          const cls = node.className.split(/\s+/);
          if (parts.every((p) => cls.includes(p))) out.push(node);
        }
        for (const c of node.children || []) walk(c);
      };
      walk(el);
      return out;
    },
    querySelector(sel) { return el.querySelectorAll(sel)[0] || null; },
    dispatch(type) { for (const fn of (listeners.get(type) || []).slice()) fn({ type }); },
    replaceWith(node) {
      const p = el.parent;
      if (!p || typeof node !== 'object') return;
      const i = p.children.indexOf(el);
      if (i >= 0) p.children[i] = node;
      node.parent = p;
    },
    focus() {},
  });
  Object.defineProperty(el, 'firstChild', { get() { return el.children[0] || null; } });
  return el;
}

function findById(root, id) {
  if (!root || typeof root !== 'object') return null;
  if (root.id === id) return root;
  for (const ch of root.children || []) {
    const found = findById(ch, id);
    if (found) return found;
  }
  return null;
}

function findParent(root, target) {
  if (!root || typeof root !== 'object') return null;
  for (const ch of root.children || []) {
    if (ch === target) return root;
    const found = findParent(ch, target);
    if (found) return found;
  }
  return null;
}

test('usage.js exports USAGE_EXPLORE_SLOT_ID and reserves #usage-explore-slot', async () => {
  const prevLang = currentAppLanguage();
  const saved = {
    document: globalThis.document,
    Node: globalThis.Node,
    window: globalThis.window,
    fetch: globalThis.fetch,
    location: globalThis.location,
    history: globalThis.history,
    localStorage: globalThis.localStorage,
    addEventListener: globalThis.addEventListener,
    removeEventListener: globalThis.removeEventListener,
    dispatchEvent: globalThis.dispatchEvent,
  };
  const viewEl = makeMockEl('section');
  viewEl.id = 'view-consommation';
  viewEl.classList.add('on');
  const appMock = makeMockEl('div');
  appMock.id = 'app';
  const locState = { pathname: '/usage', search: '', hash: '' };
  const payload = {
    now: '2026-12-20T12:50:00Z',
    filter: {
      window: '24h', from: SINCE, to: UNTIL,
      slice_from: null, slice_to: null,
      billing_tier: null, tool_account_id: null, project: null, tool: null, level: null,
      metric: 'calls', group_by: 'billing_tier',
    },
    rhythm: { step_s: 1800, bar_count: 0, bars: [], median: null, slice: null },
    compare: { group_by: 'billing_tier', sessions: 0, total: baseMeasures(), rows: [] },
    sessions: [],
    headline: {
      case: 'exhausted',
      since: SINCE,
      until: UNTIL,
      primary_account_id: 1,
      primary_account_label: 'Acct-Alpha',
      primary_scope: 'week',
      primary_window: '7d',
      resets_at: '2026-12-20T13:37:00Z',
      full_at: null,
      affected_count: 1,
      sessions: 10,
      measures: baseMeasures(),
      paid_calls: 100,
      paid_calls_partial: false,
      free_calls: 0,
      free_calls_partial: false,
      local_calls: 0,
      local_calls_partial: false,
      paid_share_pct: 100,
      free_share_pct: 0,
      local_share_pct: 0,
      handoffs_succeeded: 1,
      handoffs_total: 1,
      wakes_count: 0,
    },
  };

  globalThis.Node = MockNode;
  globalThis.document = {
    documentElement: makeMockEl('html'),
    body: makeMockEl('body'),
    querySelector: (sel) => (sel === '#view-consommation' ? viewEl : sel === '#app' ? appMock : null),
    querySelectorAll: () => [],
    addEventListener: () => {},
    removeEventListener: () => {},
    createElement: (tag) => makeMockEl(tag),
    createElementNS: (_ns, tag) => makeMockEl(tag),
    createTextNode: (t) => Object.assign(new MockNode(), { nodeType: 3, textContent: t, children: [] }),
    activeElement: null,
  };
  globalThis.window = globalThis;
  globalThis.addEventListener = () => {};
  globalThis.removeEventListener = () => {};
  globalThis.dispatchEvent = () => true;
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  globalThis.location = locState;
  globalThis.history = {
    replaceState: (_s, _t, u) => {
      const idx = String(u).indexOf('?');
      locState.pathname = idx >= 0 ? String(u).slice(0, idx) : String(u);
      locState.search = idx >= 0 ? String(u).slice(idx) : '';
    },
  };
  globalThis.fetch = async () => ({
    ok: true,
    status: 200,
    headers: { get: () => null },
    text: async () => JSON.stringify(payload),
    json: async () => payload,
  });

  try {
    const stateMod = await import('../../../web/js/shell/state.js');
    const usageMod = await import('../../../web/js/usage/usage.js');
    setAppLanguage('en');
    assert.equal(usageMod.USAGE_EXPLORE_SLOT_ID, 'usage-explore-slot');
    stateMod.setCurrent('consommation');
    await usageMod.loadUsage(true);
    await new Promise((r) => setTimeout(r, 20));

    const topSlot = findById(viewEl, 'usage-top-slot');
    const exploreSlot = findById(viewEl, 'usage-explore-slot');
    assert.ok(topSlot, '#usage-top-slot mounted');
    assert.ok(exploreSlot, '#usage-explore-slot mounted');
    assert.equal(topSlot.getAttribute('data-usage-slot'), 'top');
    assert.equal(exploreSlot.getAttribute('data-usage-slot'), 'explore');
    assert.ok(topSlot.querySelector('.ut-headline.is-bad'), 'renderUsageTop renders headline card');
    // the quota cards row (top slot) precedes the explore slot (Rhythm/Compare panels)
    const topParent = findParent(viewEl, topSlot);
    const exploreParent = findParent(viewEl, exploreSlot);
    assert.ok(topParent === exploreParent, 'top and explore slots share parent');
    const topIdx = topParent.children.indexOf(topSlot);
    const exploreIdx = topParent.children.indexOf(exploreSlot);
    assert.ok(topIdx >= 0 && exploreIdx >= 0, 'both slots are children of parent');
    assert.ok(topIdx < exploreIdx, 'quota cards row precedes Pace/Compare slot');
    usageMod.abortUsageInFlight();
    stateMod.setCurrent(null);
  } finally {
    setAppLanguage(prevLang);
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  }
});

test('headline card renders status dot with tone class', async () => {
  const prevLang = currentAppLanguage();
  const saved = { document: globalThis.document, Node: globalThis.Node };
  globalThis.Node = MockNode;
  globalThis.document = {
    createElement: (tag) => makeMockEl(tag),
    createTextNode: (t) => Object.assign(new MockNode(), { nodeType: 3, textContent: t, children: [] }),
  };
  try {
    const { renderUsageTop } = await import('../../../web/js/usage/usage-top.js');
    setAppLanguage('en');
    const slot = makeMockEl('div');
    renderUsageTop(slot, {
      headline: {
        case: 'runs_out',
        since: SINCE,
        until: UNTIL,
        primary_account_id: 1,
        primary_account_label: 'Acct-Alpha',
        primary_scope: 'week',
        primary_window: '7d',
        resets_at: '2026-12-20T13:37:00Z',
        full_at: '2026-12-20T16:00:00Z',
        affected_count: 1,
        sessions: 5,
        measures: baseMeasures(),
        paid_calls: 10,
        paid_calls_partial: false,
        free_calls: 0,
        free_calls_partial: false,
        local_calls: 0,
        local_calls_partial: false,
        paid_share_pct: 100,
        free_share_pct: 0,
        local_share_pct: 0,
        handoffs_succeeded: 0,
        handoffs_total: 0,
        wakes_count: 0,
      },
    });
    const dot = slot.querySelector('.ut-headline-dot.is-warn');
    assert.ok(dot, 'status dot rendered with tone class');
    assert.equal(dot.getAttribute('aria-hidden'), 'true');
  } finally {
    setAppLanguage(prevLang);
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  }
});

test('inactive full pools are neutral and collapsed; active full pools stay bad and visible', () => {
  const mkFull = (id, reserve) => ({
    tool_account_id: id,
    account_label: `Acct-${id}`,
    provider: 'provider-a',
    scope: 'week',
    window: '7d',
    utilization: 100,
    verdict: 'full',
    elapsed_pct: 50,
    resets_at: '2026-12-20T18:50:00Z',
    full_at: null,
    full_earliest: null,
    full_latest: null,
    recent_pace: null,
    usual_pace: null,
    reserve,
    cache_duration_s: null,
  });

  const sub = {
    since: SINCE,
    until: UNTIL,
    paid: [
      mkFull(1, null),
      mkFull(2, { tokens: 0, calls: 0, calls_measure: 'measured', consumed_pct: 0, previous_cycle: false }),
      mkFull(3, { tokens: 500, calls: 0, calls_measure: 'measured', consumed_pct: 0, previous_cycle: false }),
    ],
    free: [],
    local: [],
  };

  const collapsed = buildSubscriptionsModel(sub, NOW_MS, 'en', false);
  assert.ok(collapsed);
  assert.deepEqual(collapsed.visiblePaid.map((r) => r.accountLabel), ['Acct-3']);
  assert.equal(collapsed.visiblePaid[0].tone, 'bad');
  assert.equal(collapsed.hiddenCount, 2);

  const expanded = buildSubscriptionsModel(sub, NOW_MS, 'en', true);
  assert.ok(expanded);
  assert.equal(expanded.visiblePaid[0].tone, 'neutral');
  assert.equal(expanded.visiblePaid[1].tone, 'neutral');
  assert.equal(expanded.visiblePaid[2].tone, 'bad');
});

test('headline tone softens when active windows hold or primary account is an inactive pool', () => {
  const headline = {
    since: SINCE,
    until: UNTIL,
    case: 'exhausted',
    primary_account_id: 2,
    primary_account_label: 'Secondary-Pool',
    primary_scope: 'week',
    primary_window: '7d',
    resets_at: '2026-12-20T18:50:00Z',
    full_at: null,
    affected_count: 1,
    sessions: 5,
    measures: baseMeasures(),
    paid_calls: 100,
    paid_calls_partial: false,
    free_calls: 0,
    free_calls_partial: false,
    local_calls: 0,
    local_calls_partial: false,
    paid_share_pct: 100,
    free_share_pct: 0,
    local_share_pct: 0,
    handoffs_succeeded: 1,
    handoffs_total: 1,
    wakes_count: 0,
  };

  const allActiveHoldSub = {
    since: SINCE,
    until: UNTIL,
    paid: [
      {
        tool_account_id: 1,
        account_label: 'Primary-Active',
        provider: 'provider-a',
        scope: 'week',
        window: '7d',
        utilization: 40,
        verdict: 'holds',
        elapsed_pct: 50,
        resets_at: '2026-12-26T04:42:00Z',
        full_at: null,
        full_earliest: null,
        full_latest: null,
        recent_pace: null,
        usual_pace: null,
        reserve: { tokens: 12000, calls: 40, calls_measure: 'measured', consumed_pct: 40, previous_cycle: false },
        cache_duration_s: null,
      },
      {
        tool_account_id: 2,
        account_label: 'Secondary-Pool',
        provider: 'provider-a',
        scope: 'week',
        window: '7d',
        utilization: 100,
        verdict: 'full',
        elapsed_pct: 50,
        resets_at: '2026-12-20T18:50:00Z',
        full_at: null,
        full_earliest: null,
        full_latest: null,
        recent_pace: null,
        usual_pace: null,
        reserve: { tokens: 0, calls: 0, calls_measure: 'measured', consumed_pct: 0, previous_cycle: false },
        cache_duration_s: null,
      },
    ],
    free: [],
    local: [],
  };

  const softenedCalm = buildHeadlineModel(headline, NOW_MS, 'fr', allActiveHoldSub);
  assert.ok(softenedCalm);
  assert.equal(softenedCalm.tone, 'calm');

  const onlyInactiveSub = {
    since: SINCE,
    until: UNTIL,
    paid: [allActiveHoldSub.paid[1]],
    free: [],
    local: [],
  };
  const softenedNeutral = buildHeadlineModel(headline, NOW_MS, 'fr', onlyInactiveSub);
  assert.ok(softenedNeutral);
  assert.equal(softenedNeutral.tone, 'neutral');
});

test('runs_out uses bad only when full_at < 2h and warn beyond 2h', () => {
  const mkRunsOut = (id, fullAt) => ({
    tool_account_id: id,
    account_label: `Acct-${id}`,
    provider: 'provider-a',
    scope: '5h',
    window: '5h',
    utilization: 80,
    verdict: 'runs_out',
    elapsed_pct: 60,
    resets_at: '2026-12-20T17:50:00Z',
    full_at: fullAt,
    full_earliest: null,
    full_latest: null,
    recent_pace: null,
    usual_pace: null,
    reserve: { tokens: 1000, calls: 10, calls_measure: 'measured', consumed_pct: 80, previous_cycle: false },
    cache_duration_s: null,
  });

  const sub = buildSubscriptionsModel({
    since: SINCE,
    until: UNTIL,
    paid: [
      mkRunsOut(1, '2026-12-20T13:35:00Z'), // +45 min -> bad
      mkRunsOut(2, '2026-12-20T14:50:00Z'), // +2 h -> warn
      mkRunsOut(3, '2026-12-20T18:50:00Z'), // +6 h -> warn
    ],
    free: [],
    local: [],
  }, NOW_MS, 'fr');

  assert.ok(sub);
  assert.equal(sub.paid[0].tone, 'bad');
  assert.equal(sub.paid[1].tone, 'warn');
  assert.equal(sub.paid[2].tone, 'warn');
});

test('future horizons display natural relative durations in FR and EN with short full date detail', () => {
  const mkWindow = (id, verdict, fullAt, resetsAt) => ({
    tool_account_id: id,
    account_label: `Acct-${id}`,
    provider: 'provider-a',
    scope: 'week',
    window: '7d',
    utilization: 70,
    verdict,
    elapsed_pct: 50,
    resets_at: resetsAt,
    full_at: fullAt,
    full_earliest: null,
    full_latest: null,
    recent_pace: null,
    usual_pace: null,
    reserve: { tokens: 1000, calls: 10, calls_measure: 'measured', consumed_pct: 70, previous_cycle: false },
    cache_duration_s: null,
  });

  const subData = {
    since: SINCE,
    until: UNTIL,
    paid: [
      mkWindow(1, 'runs_out', '2026-12-20T13:35:00Z', '2026-12-20T18:50:00Z'), // +45 min, +6 h
      mkWindow(2, 'likely_runs_out', '2026-12-22T12:50:00Z', '2026-12-26T12:50:00Z'), // +2 d, +6 d
      mkWindow(3, 'full', null, '2027-01-03T12:50:00Z'), // +14 d -> 2 wk
    ],
    free: [],
    local: [],
  };

  const fr = buildSubscriptionsModel(subData, NOW_MS, 'fr');
  assert.ok(fr);
  assert.equal(fr.paid[0].verdictText, 'Vide dans 45 min');
  assert.equal(fr.paid[0].resetText, 'dans 6 h');
  assert.ok(fr.paid[0].verdictDate);
  assert.ok(fr.paid[0].resetDate);
  assert.equal(fr.paid[1].verdictText, 'Sans doute vide dans 2 j');
  assert.equal(fr.paid[1].resetText, 'dans 6 j');
  assert.equal(fr.paid[2].verdictText, 'Épuisé · retour dans 2 sem.');
  assert.equal(fr.paid[2].resetText, 'dans 2 sem.');

  const en = buildSubscriptionsModel(subData, NOW_MS, 'en');
  assert.ok(en);
  assert.equal(en.paid[0].verdictText, 'Empty in 45 min');
  assert.equal(en.paid[0].resetText, 'in 6 h');
  assert.equal(en.paid[1].verdictText, 'Likely empty in 2 d');
  assert.equal(en.paid[1].resetText, 'in 6 d');
  assert.equal(en.paid[2].verdictText, 'Exhausted · resets in 2 wk');
  assert.equal(en.paid[2].resetText, 'in 2 wk');
});

test('buildSubscriptionsModel attaches quota estimate cells to paid rows and outside quota to free/local', () => {
  const estimates = [
    {
      tool_account_id: 1,
      account_label: 'Acct-Paid-1',
      provider: 'provider-a',
      scope: 'week',
      window: '7d',
      status: 'measured',
      gauge_delta_pct: 12,
      estimated_share_pct: 11.9,
      error_margin_pct: 4.2,
      gauge_step_pct: 1,
      measure_count: 12,
      gauge_readings: 12,
      session_measures: 12,
      unpriced_share: 0,
      unsplit_share: 0,
    },
    {
      tool_account_id: 3,
      account_label: 'Acct-NoMargin',
      provider: 'provider-b',
      scope: 'month',
      window: '30d',
      status: 'measured',
      gauge_delta_pct: null,
      estimated_share_pct: 8.4,
      error_margin_pct: null,
      gauge_step_pct: 0,
      measure_count: 2,
      gauge_readings: 2,
      session_measures: 2,
      unpriced_share: 0,
      unsplit_share: 0,
    },
  ];

  const model = buildSubscriptionsModel({
    since: SINCE,
    until: UNTIL,
    paid: [
      {
        tool_account_id: 1,
        account_label: 'Acct-Paid-1',
        provider: 'provider-a',
        scope: 'week',
        window: '7d',
        utilization: 81,
        verdict: 'runs_out',
        elapsed_pct: 50,
        resets_at: '2026-12-24T05:00:00Z',
        full_at: null,
        full_earliest: null,
        full_latest: null,
        recent_pace: null,
        usual_pace: null,
        reserve: { tokens: 1000, calls: 5, calls_measure: 'measured', consumed_pct: 80, previous_cycle: false },
        cache_duration_s: 3600,
      },
      {
        tool_account_id: 3,
        account_label: 'Acct-NoMargin',
        provider: 'provider-b',
        scope: 'month',
        window: '30d',
        utilization: 34,
        verdict: 'likely_holds',
        elapsed_pct: 40,
        resets_at: '2026-12-27T12:37:18Z',
        full_at: null,
        full_earliest: null,
        full_latest: null,
        recent_pace: null,
        usual_pace: null,
        reserve: null,
        cache_duration_s: null,
      },
    ],
    free: [
      {
        tool_account_id: 6,
        account_label: 'Free-Acct',
        provider: 'provider-free',
        billing_tier: 'free',
        sessions_24h: 3,
        calls_24h: 100,
        calls_measure_24h: 'measured',
        sessions_7d: 20,
        calls_7d: 700,
        calls_measure_7d: 'measured',
        active_seconds_7d: 400,
        last_activity_at: '2026-12-22T05:00:00Z',
        available: true,
      },
    ],
    local: [],
  }, NOW_MS, 'fr', false, estimates);

  assert.ok(model);
  assert.equal(model.paid[0].quotaState, 'measured');
  assert.equal(model.paid[0].quotaShareText, '~11,9 ± 4,2 pts (12 mes.)');
  assert.equal(model.paid[0].quotaGaugeDelta, '+12,0 pts jauge');
  assert.equal(model.paid[0].quotaMarginExceedsShare, false);

  assert.equal(model.paid[1].quotaState, 'no_margin');
  assert.equal(model.paid[1].quotaShareText, 'marge inconnue (2 mes.)');
  assert.equal(model.paid[1].quotaGaugeDelta, '');
  assert.equal(model.paid[1].quotaMarginExceedsShare, false);

  assert.equal(model.free[0].outsideQuota, true);
  assert.equal(model.free[0].outsideQuotaText, 'hors quota');
});

test('renderUsageTop still renders all existing blocks (headline, quotas, handoffs, context cost)', async () => {
  const prevLang = currentAppLanguage();
  const saved = { document: globalThis.document, Node: globalThis.Node };
  globalThis.Node = MockNode;
  globalThis.document = {
    createElement: (tag) => makeMockEl(tag),
    createTextNode: (t) => Object.assign(new MockNode(), { nodeType: 3, textContent: t, children: [] }),
  };
  try {
    const { renderUsageTop } = await import('../../../web/js/usage/usage-top.js');
    setAppLanguage('en');
    const slot = makeMockEl('div');
    renderUsageTop(slot, {
      headline: {
        case: 'holds',
        since: SINCE,
        until: UNTIL,
        primary_account_id: 1,
        primary_account_label: 'Acct-Alpha',
        primary_scope: 'week',
        primary_window: '7d',
        resets_at: '2026-12-20T13:37:00Z',
        full_at: null,
        affected_count: 0,
        sessions: 10,
        measures: baseMeasures(),
        paid_calls: 100,
        paid_calls_partial: false,
        free_calls: 0,
        free_calls_partial: false,
        local_calls: 0,
        local_calls_partial: false,
        paid_share_pct: 100,
        free_share_pct: 0,
        local_share_pct: 0,
        handoffs_succeeded: 1,
        handoffs_total: 1,
        wakes_count: 0,
      },
      subscriptions: {
        since: SINCE,
        until: UNTIL,
        paid: [],
        free: [],
        local: [],
      },
      handoffs: {
        since: SINCE,
        until: UNTIL,
        succeeded: 1,
        failed: 0,
        median_duration_s: 30,
        by_cause: [],
        sleep: { hibernated: 0, woken: 0, wake_failed: 0, closed: 0 },
      },
      context_cost: {
        since: SINCE,
        until: UNTIL,
        buckets: [],
      },
      rhythm: { step_s: 1800, bar_count: 0, bars: [], median: null, slice: null },
      compare: { group_by: 'level', sessions: 0, total: baseMeasures(), rows: [] },
      sessions: [],
    });
    assert.ok(slot.querySelector('.ut-headline'), 'headline card rendered');
    assert.ok(slot.querySelector('.ut-quotas'), 'quotas card rendered');
    assert.ok(slot.querySelector('.ut-handoffs'), 'handoffs card rendered');
    assert.ok(slot.querySelector('.ut-ctxcost'), 'context cost card rendered');
  } finally {
    setAppLanguage(prevLang);
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  }
});

test('quota row expand button opens, renders and closes the detail drawer', async () => {
  const prevLang = currentAppLanguage();
  const saved = { document: globalThis.document, Node: globalThis.Node };
  globalThis.Node = MockNode;
  globalThis.document = {
    createElement: (tag) => makeMockEl(tag),
    createTextNode: (t) => Object.assign(new MockNode(), { nodeType: 3, textContent: t, children: [] }),
  };
  try {
    const { renderUsageTop } = await import('../../../web/js/usage/usage-top.js');
    setAppLanguage('en');
    const slot = makeMockEl('div');
    renderUsageTop(slot, {
      subscriptions: {
        since: SINCE,
        until: UNTIL,
        paid: [{
          tool_account_id: 1,
          account_label: 'Acct-Alpha',
          provider: 'provider-a',
          scope: 'week',
          window: '7d',
          utilization: 80,
          verdict: 'runs_out',
          elapsed_pct: 50,
          resets_at: '2026-12-21T00:00:00Z',
          full_at: '2026-12-21T08:00:00Z',
          full_earliest: '2026-12-21T06:00:00Z',
          full_latest: '2026-12-21T10:00:00Z',
          recent_pace: null,
          usual_pace: null,
          reserve: { tokens: 1500000, calls: 40, calls_measure: 'measured', consumed_pct: 20, previous_cycle: false },
          cache_duration_s: 0,
        }],
        free: [],
        local: [],
      },
      quota_estimates: [{
        tool_account_id: 1,
        account_label: 'Acct-Alpha',
        provider: 'provider-a',
        scope: 'week',
        window: '7d',
        status: 'measured',
        gauge_delta_pct: 12,
        estimated_share_pct: 11.9,
        error_margin_pct: 4.2,
        gauge_step_pct: 1,
        measure_count: 12,
        gauge_readings: 12,
        session_measures: 12,
        unpriced_share: 3.5,
        unsplit_share: 1.25,
      }],
    }, NOW_MS);

    const btn = slot.querySelector('.ut-expand-btn');
    assert.ok(btn, 'expand trigger rendered on the compact paid row');
    assert.equal(btn.getAttribute('aria-expanded'), 'false');
    assert.equal(slot.querySelector('.ut-quotas-drawer'), null, 'drawer absent while closed');

    btn.dispatch('click');
    const drawer = slot.querySelector('.ut-quotas-drawer');
    assert.ok(drawer, 'drawer opens on click');
    const values = slot.querySelectorAll('.ut-qdetail-val').map((n) => n.textContent);
    assert.ok(values.includes('~11.9 ± 4.2 pts (12 meas.)'), 'estimated share line rendered');
    assert.ok(values.includes('+12.0 pts gauge'), 'gauge variation line rendered');
    assert.ok(values.some((v) => /between .+ and .+/.test(v)), 'horizon line rendered');
    assert.equal(slot.querySelector('.ut-expand-btn').getAttribute('aria-expanded'), 'true');

    slot.querySelector('.ut-expand-btn').dispatch('click');
    assert.equal(slot.querySelector('.ut-quotas-drawer'), null, 'drawer closes on second click');
  } finally {
    setAppLanguage(prevLang);
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  }
});
