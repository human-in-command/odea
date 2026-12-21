// Pure unit and fake-DOM tests for #482 and #518:
// 1. Header ribbon tier hierarchy (Local -> Free -> Paid), reserving Backup strictly for
//    explicit `backup: true` accounts.
// 2. Provider display label `OpenCode Zen` for `opencode` (distinct from the `opencode` tool).
// 3. FR/EN localization of the Codex rate-limit unavailability reason and neutral lastObserved flow.
//
// COMMAND (from the repository root):
//   node --test tests/front/plans/ribbon-tiers-and-labels.test.mjs

import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
  BILLING_TIER_ORDER,
  bareLocalEntry,
  blockState,
  isBackupProvider,
  localizeCause,
  orderProvidersByImportance,
  providerBillingTier,
  ribbonKeepsAccount,
  ribbonTierLabel,
  shortCause,
} from '../../../web/js/plans/plan-metering.js';
import { DICT, setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';

function installFakeDom(fetchHandler) {
  const saved = {
    window: globalThis.window,
    document: globalThis.document,
    Node: globalThis.Node,
    fetch: globalThis.fetch,
    location: globalThis.location,
    localStorage: globalThis.localStorage,
    CustomEvent: globalThis.CustomEvent,
    addEventListener: globalThis.addEventListener,
    removeEventListener: globalThis.removeEventListener,
    dispatchEvent: globalThis.dispatchEvent,
    requestAnimationFrame: globalThis.requestAnimationFrame,
    cancelAnimationFrame: globalThis.cancelAnimationFrame,
    matchMedia: globalThis.matchMedia,
  };
  class FakeNode {
    constructor(tag) {
      this.tagName = String(tag).toUpperCase();
      this.children = [];
      this.parentNode = null;
      this.attributes = {};
      this.dataset = {};
      this.style = { setProperty(k, v) { this[k] = v; } };
      this.hidden = false;
      this.disabled = false;
      this.id = '';
      this.className = '';
      this._text = '';
      this.listeners = {};
      this.scrollLeft = 0;
      this.scrollWidth = 0;
      this.clientWidth = 0;
      this.classList = {
        add: (...cls) => {
          const set = new Set(this.className.split(/\s+/).filter(Boolean));
          for (const c of cls) set.add(c);
          this.className = [...set].join(' ');
        },
        remove: (...cls) => {
          const drop = new Set(cls);
          this.className = this.className.split(/\s+/).filter((c) => c && !drop.has(c)).join(' ');
        },
        contains: (c) => this.className.split(/\s+/).includes(c),
        toggle: (c, force) => {
          const has = this.classList.contains(c);
          const next = force === undefined ? !has : Boolean(force);
          if (next) this.classList.add(c);
          else this.classList.remove(c);
          return next;
        },
      };
    }
    get textContent() { return this._text || this.children.map((c) => c.textContent).join(''); }
    set textContent(v) { this.children = []; this._text = v == null ? '' : String(v); }
    get firstChild() { return this.children[0] || null; }
    appendChild(child) {
      if (child) { child.parentNode = this; this.children.push(child); }
      return child;
    }
    removeChild(child) {
      const idx = this.children.indexOf(child);
      if (idx !== -1) { this.children.splice(idx, 1); child.parentNode = null; }
      return child;
    }
    append(...items) {
      for (const item of items) {
        if (item == null || item === false) continue;
        this.appendChild(typeof item === 'string' || typeof item === 'number'
          ? globalThis.document.createTextNode(String(item))
          : item);
      }
    }
    setAttribute(k, v) {
      this.attributes[k] = String(v);
      if (k === 'title') this.title = String(v);
      if (k === 'id') this.id = String(v);
      if (k === 'class') this.className = String(v);
      if (k.startsWith('data-')) {
        const camel = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
        this.dataset[camel] = String(v);
      }
    }
    getAttribute(k) {
      if (k in this.attributes) return this.attributes[k];
      if (k.startsWith('data-')) {
        const camel = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
        if (camel in this.dataset) return String(this.dataset[camel]);
      }
      return null;
    }
    removeAttribute(k) { delete this.attributes[k]; }
    addEventListener(t, fn) { (this.listeners[t] ||= []).push(fn); }
    removeEventListener(t, fn) {
      if (this.listeners[t]) this.listeners[t] = this.listeners[t].filter((f) => f !== fn);
    }
    click() {
      for (const fn of this.listeners.click || []) fn({ stopPropagation() {}, preventDefault() {}, target: this, currentTarget: this });
    }
    contains(other) {
      let cur = other;
      while (cur) { if (cur === this) return true; cur = cur.parentNode; }
      return false;
    }
    focus() {}
    getBoundingClientRect() { return { top: 0, left: 0, right: 100, bottom: 20, width: 100, height: 20 }; }
    querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
    querySelectorAll(sel) { return queryAll(this, sel); }
  }
  function matchesPart(node, part) {
    if (!part || !node || !node.tagName) return false;
    let rest = part;
    const attrMatches = [];
    rest = rest.replace(/\[([^\]]+)\]/g, (_, expr) => { attrMatches.push(expr); return ''; });
    if (rest.startsWith('#')) {
      if (node.id !== rest.slice(1)) return false;
    } else if (rest.includes('.')) {
      const [tag, ...classes] = rest.split('.');
      if (tag && node.tagName !== tag.toUpperCase()) return false;
      for (const c of classes) if (!node.classList.contains(c)) return false;
    } else if (rest && node.tagName !== rest.toUpperCase()) {
      return false;
    }
    for (const expr of attrMatches) {
      const [k, rawVal] = expr.split('=');
      const actual = node.getAttribute(k);
      if (rawVal === undefined) {
        if (actual === null) return false;
      } else {
        const expected = rawVal.replace(/^['"]|['"]$/g, '');
        if (actual !== expected) return false;
      }
    }
    return true;
  }
  function matchesSimple(node, sel) {
    const parts = sel.trim().split(/\s+/);
    if (parts.length > 1) {
      if (!matchesPart(node, parts[parts.length - 1])) return false;
      let cur = node.parentNode;
      for (let i = parts.length - 2; i >= 0; i--) {
        while (cur && !matchesPart(cur, parts[i])) cur = cur.parentNode;
        if (!cur) return false;
        cur = cur.parentNode;
      }
      return true;
    }
    return matchesPart(node, parts[0]);
  }
  function queryAll(root, sel, out = []) {
    for (const child of root.children || []) {
      if (matchesSimple(child, sel)) out.push(child);
      queryAll(child, sel, out);
    }
    return out;
  }
  const body = new FakeNode('body');
  const docEl = new FakeNode('html');
  docEl.appendChild(body);
  globalThis.window = globalThis;
  globalThis.Node = FakeNode;
  globalThis.CustomEvent = class CustomEvent { constructor(type, opts) { this.type = type; Object.assign(this, opts); } };
  globalThis.addEventListener = () => {};
  globalThis.removeEventListener = () => {};
  globalThis.dispatchEvent = () => true;
  globalThis.requestAnimationFrame = (fn) => { fn(); return 1; };
  globalThis.cancelAnimationFrame = () => {};
  globalThis.matchMedia = () => ({ matches: false });
  globalThis.location = { hash: '', pathname: '/', href: 'http://odea.test/' };
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  globalThis.fetch = fetchHandler;
  globalThis.document = {
    head: new FakeNode('head'),
    body,
    documentElement: docEl,
    createElement: (tag) => new FakeNode(tag),
    createElementNS: (_ns, tag) => new FakeNode(tag),
    createTextNode: (v) => { const t = new FakeNode('#text'); t.textContent = String(v); return t; },
    querySelector: (sel) => body.querySelector(sel),
    querySelectorAll: (sel) => body.querySelectorAll(sel),
    addEventListener: () => {},
    removeEventListener: () => {},
  };
  return {
    body,
    FakeNode,
    restore: () => {
      for (const [k, v] of Object.entries(saved)) {
        if (v === undefined) delete globalThis[k];
        else globalThis[k] = v;
      }
    },
  };
}

const NOW = Date.parse('2026-10-07T18:40:00Z');
const minsAgo = (min) => new Date(NOW - min * 60000).toISOString();

test('isBackupProvider reserves Backup strictly for explicit backup: true accounts', () => {
  assert.equal(isBackupProvider([{ provider: 'local-llm', type: 'local', billing_tier: 'local' }]), false);
  assert.equal(isBackupProvider([{ provider: 'opencode', billing_tier: 'free', plan: 'free' }]), false);
  assert.equal(isBackupProvider([{ provider: 'openrouter', plan: 'free' }]), false);
  assert.equal(isBackupProvider([{ provider: 'mistral', plan: 'trial' }]), false);
  assert.equal(isBackupProvider([{ provider: 'zai', plan: 'gratuit' }]), false);
  assert.equal(isBackupProvider([{ provider: 'openai', plan: 'essai' }]), false);
  assert.equal(isBackupProvider([{ provider: 'anthropic', billing_tier: 'paid', plan: 'max' }]), false);
  assert.equal(isBackupProvider([{ provider: 'custom', backup: true }]), true);
  assert.equal(isBackupProvider([{ provider: 'custom', billing_tier: 'free', backup: true }]), true);
  assert.equal(isBackupProvider([]), false);
  assert.equal(isBackupProvider(null), false);
});

test('providerBillingTier resolves Local -> Free -> Paid hierarchy cleanly', () => {
  assert.deepEqual(BILLING_TIER_ORDER, ['local', 'free', 'paid']);
  assert.equal(providerBillingTier([{ provider: 'local-llm', type: 'local', billing_tier: 'local' }]), 'local');
  assert.equal(providerBillingTier([{ provider: 'local-llm', type: 'local' }]), 'local');
  assert.equal(providerBillingTier([{ provider: 'opencode', billing_tier: 'free' }]), 'free');
  assert.equal(providerBillingTier([{ provider: 'openrouter', billing_tier: 'free', plan: 'free' }]), 'free');
  assert.equal(providerBillingTier([{ provider: 'mistral', plan: 'trial' }]), 'paid');
  assert.equal(providerBillingTier([{ provider: 'anthropic', billing_tier: 'paid', plan: 'max' }]), 'paid');
  assert.equal(providerBillingTier([{ provider: 'anthropic', billing_tier: 'paid', plan: 'free' }]), 'paid');
  assert.equal(providerBillingTier([{ provider: 'anthropic', plan: 'max' }]), 'paid');
  assert.equal(providerBillingTier([]), 'paid');
});

test('orderProvidersByImportance orders Local -> Free -> Paid (including unmeasured in their tier) before Backup, Manual and Suspended', () => {
  const ordered = orderProvidersByImportance([
    { provider: 'suspended-p', name: 'Suspended', suspended: true, tokens7d: 999_000 },
    { provider: 'unmeasured-paid', name: 'Unmeasured Paid', unmeasured: true, billingTier: 'paid', tokens7d: 500_000 },
    { provider: 'unmeasured-free', name: 'Unmeasured Free', unmeasured: true, billingTier: 'free', tokens7d: 500_000 },
    { provider: 'manual-p', name: 'Manual', manualOnly: true, billingTier: 'local', tokens7d: 400_000 },
    { provider: 'backup-p', name: 'Backup', backup: true, billingTier: 'free', tokens7d: 300_000 },
    { provider: 'anthropic', name: 'Claude', billingTier: 'paid', tokens7d: 500_000, bindingPct: 60 },
    { provider: 'zai', name: 'GLM', billingTier: 'paid', tokens7d: 100_000, bindingPct: 40 },
    { provider: 'openrouter', name: 'OpenRouter', billingTier: 'free', tokens7d: 50_000, bindingPct: 12 },
    { provider: 'opencode', name: 'OpenCode Zen', billingTier: 'free', tokens7d: 80_000, bindingPct: 20 },
    { provider: 'local-llm', name: 'Local', billingTier: 'local', tokens7d: 10_000, bindingPct: 5 },
  ]);
  assert.deepEqual(
    ordered.map((x) => x.provider),
    ['local-llm', 'opencode', 'openrouter', 'unmeasured-free', 'anthropic', 'zai', 'unmeasured-paid', 'backup-p', 'manual-p', 'suspended-p'],
  );
});

test('ribbonTierLabel localizes Local, Free and Paid in FR and EN', () => {
  try {
    setAppLanguage('fr');
    assert.equal(ribbonTierLabel('local'), 'Local');
    assert.equal(ribbonTierLabel('free'), 'Gratuit');
    assert.equal(ribbonTierLabel('paid'), 'Payant');
    setAppLanguage('en');
    assert.equal(ribbonTierLabel('local'), 'Local');
    assert.equal(ribbonTierLabel('free'), 'Free');
    assert.equal(ribbonTierLabel('paid'), 'Paid');
  } finally {
    setAppLanguage('fr');
  }
});

test('bareLocalEntry surfaces live local readiness and slots in the Local tier (not unmeasured)', () => {
  const localAcc = (binding, extra = {}) => ({
    id: 42,
    provider: 'local-llm',
    label: 'Local GPU',
    type: 'local',
    billing_tier: 'local',
    quotas: [],
    installations: [{ tool: 'opencode', accounts: [{ tool_account_id: 42, ...binding }] }],
    ...extra,
  });

  assert.equal(ribbonKeepsAccount(localAcc({ available: true, warm: true, max_slots: 2, available_slots: 2 })), true);
  assert.equal(bareLocalEntry([{ id: 1, provider: 'anthropic', billing_tier: 'paid', quotas: [] }], 'Claude'), null);
  assert.equal(bareLocalEntry([localAcc({ available: true }, { suspended: true })], 'Local'), null);
  assert.equal(bareLocalEntry([localAcc({ available: true }, { quotas: [{ window: '5h', utilization: 10 }] })], 'Local'), null);

  try {
    setAppLanguage('fr');
    const ready = bareLocalEntry([localAcc({ available: true, warm: true, status: 'ready', max_slots: 2, available_slots: 1 })], 'Local');
    assert.equal(ready.local, true);
    assert.equal(ready.bare, true);
    assert.equal(ready.billingTier, 'local');
    assert.equal(ready.state, 'open');
    assert.equal(ready.summary, 'Prêt · 1/2');

    const cold = bareLocalEntry([localAcc({ available: true, warm: false, status: 'cold', max_slots: 2, available_slots: 2 })], 'Local');
    assert.equal(cold.state, 'warm');
    assert.equal(cold.summary, 'À froid · 0/2');

    const busy = bareLocalEntry([localAcc({ available: true, warm: true, status: 'busy', max_slots: 2, available_slots: 0 })], 'Local');
    assert.equal(busy.state, 'warn');
    assert.equal(busy.summary, 'Occupé · 2/2');

    const offline = bareLocalEntry([localAcc({ available: false, status: 'offline' })], 'Local');
    assert.equal(offline.state, 'stale');
    assert.equal(offline.summary, 'Hors ligne');

    setAppLanguage('en');
    const readyEn = bareLocalEntry([localAcc({ available: true, warm: true, status: 'ready', max_slots: 2, available_slots: 2 })], 'Local');
    assert.equal(readyEn.summary, 'Ready · 0/2');
    const offlineEn = bareLocalEntry([localAcc({ available: false, status: 'offline' })], 'Local');
    assert.equal(offlineEn.summary, 'Offline');

    const ordered = orderProvidersByImportance([
      { provider: 'anthropic', name: 'Claude', billingTier: 'paid', tokens7d: 500_000 },
      { provider: 'opencode', name: 'OpenCode Zen', billingTier: 'free', tokens7d: 50_000 },
      readyEn,
    ]);
    assert.deepEqual(ordered.map((x) => x.provider), ['local-llm', 'opencode', 'anthropic']);
  } finally {
    setAppLanguage('fr');
  }
});

test('Codex rate-limit unavailability code is localized in FR and EN without raw English truncation', () => {
  const CODE = 'no_recent_rate_limit';
  const codexAccount = {
    provider: 'openai',
    quotas: [{ window: '5h', utilization: 15, measured_at: minsAgo(90) }],
    quota_readable: { state: 'no', code: CODE, reason: 'no recent Codex session rate limit reported' },
    machines: [],
  };
  try {
    setAppLanguage('fr');
    assert.equal(shortCause(CODE), DICT.fr['forfaits.cause_codex_no_recent_short']);
    assert.equal(localizeCause(CODE, { short: true }), DICT.fr['forfaits.cause_codex_no_recent_short']);
    assert.equal(localizeCause(CODE), DICT.fr['forfaits.cause_codex_no_recent']);
    assert.ok(!shortCause(CODE).includes('…'), 'short FR label must not be truncated');
    assert.ok(!shortCause(CODE).toLowerCase().includes('no recent codex'), 'must not expose raw English');
    const stFr = blockState([codexAccount], NOW);
    assert.equal(stFr.degrade, true);
    assert.equal(stFr.cause, null);
    assert.equal(stFr.causeDetail, null);
    assert.equal(stFr.lastObserved, true);

    setAppLanguage('en');
    assert.equal(shortCause(CODE), DICT.en['forfaits.cause_codex_no_recent_short']);
    assert.equal(localizeCause(CODE, { short: true }), DICT.en['forfaits.cause_codex_no_recent_short']);
    assert.equal(localizeCause(CODE), DICT.en['forfaits.cause_codex_no_recent']);
    assert.ok(!shortCause(CODE).includes('…'), 'short EN label must not be truncated');
    assert.notEqual(DICT.fr['forfaits.cause_codex_no_recent'], DICT.en['forfaits.cause_codex_no_recent']);
    assert.notEqual(DICT.fr['forfaits.cause_codex_no_recent_short'], DICT.en['forfaits.cause_codex_no_recent_short']);
    const stEn = blockState([codexAccount], NOW);
    assert.equal(stEn.degrade, true);
    assert.equal(stEn.cause, null);
    assert.equal(stEn.causeDetail, null);
    assert.equal(stEn.lastObserved, true);

    assert.equal(shortCause('rate_limited'), '429');
    assert.equal(localizeCause(''), null);
  } finally {
    setAppLanguage('fr');
  }
});

test('refreshPlans renders tier headers, OpenCode Zen label, live local entry, neutral Codex line, and localized causeDetail', async () => {
  const freshIso = new Date(Date.now() - 5 * 60000).toISOString();
  const futureReset = new Date(Date.now() + 3 * 86400 * 1000).toISOString();
  const localAcc = {
    id: 11,
    provider: 'ollama',
    label: 'Local GPU',
    type: 'local',
    billing_tier: 'local',
    quotas: [],
    installations: [{ tool: 'opencode', accounts: [{ tool_account_id: 11, available: true, warm: true, status: 'ready', max_slots: 2, available_slots: 1 }] }],
  };
  const zenAcc = {
    id: 12,
    provider: 'opencode',
    label: 'opencode',
    billing_tier: 'free',
    machines: [{ machine: 'desk', tools: ['opencode'], state: 'confirmed' }],
    quotas: [],
  };
  const codexAcc = {
    id: 13,
    provider: 'openai',
    label: 'Codex',
    billing_tier: 'paid',
    machines: [{ machine: 'desk', tools: ['codex'], state: 'confirmed' }],
    quotas: [{ window: '5h', utilization: 15, measured_at: freshIso, resets_at: futureReset }],
    quota_readable: { state: 'no', code: 'no_recent_rate_limit', reason: 'no recent Codex session rate limit reported' },
  };
  const failingAcc = {
    id: 14,
    provider: 'anthropic',
    label: 'Claude',
    billing_tier: 'paid',
    machines: [{ machine: 'desk', tools: ['claude-code'], state: 'confirmed', error_code: 'rate_limited', seen_at: freshIso }],
    quotas: [{ window: 'week', utilization: 40, measured_at: freshIso, resets_at: futureReset }],
    quota_readable: { state: 'no', code: 'rate_limited', reason: 'HTTP 429' },
  };

  const dom = installFakeDom(async (url) => {
    if (url.startsWith('/api/v3/ui/quotas/history')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ measurements: [] }) };
    }
    if (url.startsWith('/api/v3/ui/quotas/forecast')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ forecasts: [] }) };
    }
    if (url.startsWith('/api/v3/ui/quotas') || url.startsWith('/api/v3/ui/tool-accounts')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: [localAcc, zenAcc, codexAcc, failingAcc] }) };
    }
    if (url.startsWith('/api/v3/ui/model-selection')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: [], levels: {} }) };
    }
    return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ sessions: [] }) };
  });

  try {
    const host = new dom.FakeNode('div');
    host.id = 'forfaits';
    dom.body.appendChild(host);

    const { refreshPlans } = await import('../../../web/js/plans/plans.js');
    setAppLanguage('en');
    await refreshPlans();

    assert.deepEqual(
      host.querySelectorAll('.pl-group-lbl').map((n) => n.textContent),
      ['Local', 'Free', 'Paid'],
      'tier group labels render Local -> Free -> Paid',
    );
    assert.equal(host.querySelector('[data-provider="opencode:12"] .pl-name').textContent, 'OpenCode Zen');
    assert.equal(host.querySelector('[data-provider="ollama:11"] .pl-state-word').textContent, 'Ready · 1/2');

    // Codex with no_recent_rate_limit keeps the neutral observed line in the popover, no red error.
    host.querySelector('[data-provider="openai:13"]').click();
    await new Promise((r) => setTimeout(r, 10));
    assert.equal(host.querySelector('.pl-pop-err'), null, 'neutral Codex state renders no red error');
    assert.ok(
      host.querySelector('.pl-pop-foot').textContent.includes(DICT.en['forfaits.cause_codex_no_recent_observed_short']),
      'popover footer renders neutral lastObserved line',
    );

    // Failing Claude account renders localized causeDetail inside .pl-pop-err.
    host.querySelector('[data-provider="anthropic:14"]').click();
    await new Promise((r) => setTimeout(r, 10));
    const errEl = host.querySelector('.pl-pop-err');
    assert.ok(errEl, 'failing provider renders .pl-pop-err');
    assert.ok(errEl.textContent.includes(DICT.en['forfaits.cause_rate_limited']), 'popover carries localized causeDetail');
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});
