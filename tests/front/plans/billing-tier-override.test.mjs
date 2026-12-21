// Pure unit and fake-DOM tests for #503:
// Operator billing tier override (Free / Paid) in Subscriptions & header ribbon.
//
// COMMAND (from the repository root):
//   node --test tests/front/plans/billing-tier-override.test.mjs

import assert from 'node:assert/strict';
import { test } from 'node:test';

import { DICT, setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.js';
import { orderProvidersByImportance, providerBillingTier } from '../../../web/js/plans/plan-metering.js';

function installFakeDom(fetchHandler) {
  const origSetTimeout = globalThis.setTimeout;
  const pendingTimers = new Set();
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
    history: globalThis.history,
    getComputedStyle: globalThis.getComputedStyle,
    setTimeout: globalThis.setTimeout,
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
      this.open = false;
      this.value = '';
      this.id = '';
      this.className = '';
      this._text = '';
      this.listeners = {};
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
    get firstElementChild() { return this.children[0] || null; }
    appendChild(child) {
      if (child && child.tagName === '#DOCUMENT-FRAGMENT') {
        for (const grand of child.children) this.appendChild(grand);
        child.children = [];
        return child;
      }
      if (child) { child.parentNode = this; this.children.push(child); }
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
    replaceChildren(...items) {
      this.children = [];
      this._text = '';
      this.append(...items);
    }
    removeChild(child) {
      const idx = this.children.indexOf(child);
      if (idx !== -1) { this.children.splice(idx, 1); child.parentNode = null; }
      return child;
    }
    setAttribute(k, v) {
      this.attributes[k] = String(v);
      if (k === 'title') this.title = String(v);
      if (k === 'id') this.id = String(v);
      if (k === 'class') this.className = String(v);
      if (k === 'open') this.open = true;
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
    matches() { return false; }
    focus() {}
    getBoundingClientRect() { return { top: 0, left: 0, right: 100, bottom: 20, width: 100, height: 20 }; }
    querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
    querySelectorAll(sel) { return queryAll(this, sel); }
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
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {} });
  globalThis.history = { replaceState() {}, pushState() {} };
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
  globalThis.location = { hash: '', pathname: '/subscriptions', href: 'http://odea.test/subscriptions' };
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  globalThis.setTimeout = (fn, ms, ...args) => {
    const id = origSetTimeout(() => { pendingTimers.delete(id); fn(...args); }, ms);
    pendingTimers.add(id);
    return id;
  };
  globalThis.fetch = fetchHandler;
  globalThis.document = {
    head: new FakeNode('head'),
    body,
    documentElement: docEl,
    activeElement: null,
    createElement: (tag) => new FakeNode(tag),
    createElementNS: (_ns, tag) => new FakeNode(tag),
    createTextNode: (v) => { const t = new FakeNode('#text'); t.textContent = String(v); return t; },
    createDocumentFragment: () => new FakeNode('#document-fragment'),
    querySelector: (sel) => body.querySelector(sel),
    querySelectorAll: (sel) => body.querySelectorAll(sel),
    getElementById: (id) => body.querySelector(`#${id}`),
    addEventListener: () => {},
    removeEventListener: () => {},
  };
  return {
    body,
    FakeNode,
    restore: () => {
      for (const id of pendingTimers) clearTimeout(id);
      for (const [k, v] of Object.entries(saved)) {
        if (v === undefined) delete globalThis[k];
        else globalThis[k] = v;
      }
    },
  };
}

test('FR/EN i18n keys for billing tier override exist and differ where expected', () => {
  const keys = [
    'abonnements.billing_tier',
    'abonnements.billing_tier_aria',
    'abonnements.tier_free',
    'abonnements.tier_paid',
  ];
  for (const k of keys) {
    assert.ok(DICT.fr[k], `missing FR key ${k}`);
    assert.ok(DICT.en[k], `missing EN key ${k}`);
  }
  try {
    setAppLanguage('fr');
    assert.equal(tp('abonnements.tier_free'), 'Gratuit');
    assert.equal(tp('abonnements.tier_paid'), 'Payant');
    // The strict 2-state choice dropped the Auto reset and the detected note.
    assert.equal(DICT.fr['abonnements.tier_auto'], undefined);
    assert.equal(DICT.fr['abonnements.tier_detected'], undefined);

    setAppLanguage('en');
    assert.equal(tp('abonnements.tier_free'), 'Free');
    assert.equal(tp('abonnements.tier_paid'), 'Paid');
    assert.equal(DICT.en['abonnements.tier_auto'], undefined);
    assert.equal(DICT.en['abonnements.tier_detected'], undefined);
  } finally {
    setAppLanguage('fr');
  }
});

test('ribbon billing tier and ordering reflect server-resolved effective billing_tier', () => {
  const paidAsFree = {
    provider: 'anthropic',
    plan: 'max',
    billing_tier: 'free',
    detected_billing_tier: 'paid',
    billing_tier_override: 'free',
    effective_billing_tier: 'free',
  };
  assert.equal(providerBillingTier([paidAsFree]), 'free');

  const freeAsPaid = {
    provider: 'opencode',
    plan: 'free',
    billing_tier: 'paid',
    detected_billing_tier: 'free',
    billing_tier_override: 'paid',
    effective_billing_tier: 'paid',
  };
  assert.equal(providerBillingTier([freeAsPaid]), 'paid');

  const localAcc = {
    provider: 'local-llm',
    type: 'local',
    billing_tier: 'local',
    billing_tier_override: null,
    effective_billing_tier: 'local',
  };
  assert.equal(providerBillingTier([localAcc]), 'local');

  const ordered = orderProvidersByImportance([
    { provider: 'opencode', name: 'OpenCode Zen', billingTier: providerBillingTier([freeAsPaid]), tokens7d: 100_000, bindingPct: 10 },
    { provider: 'anthropic', name: 'Claude', billingTier: providerBillingTier([paidAsFree]), tokens7d: 50_000, bindingPct: 20 },
    { provider: 'local-llm', name: 'Local', billingTier: providerBillingTier([localAcc]), tokens7d: 10_000, bindingPct: 5 },
  ]);
  assert.deepEqual(ordered.map((x) => x.provider), ['local-llm', 'anthropic', 'opencode']);
});

test('Subscriptions drawer renders billing-tier choice for remote accounts only and posts without optimistic state', async () => {
  const calls = [];
  const remoteAcc = {
    id: 41,
    provider: 'anthropic',
    provider_label: 'Claude',
    label: 'Claude Pro',
    billing_tier: 'paid',
    effective_billing_tier: 'paid',
    machines: [{ machine: 'desk', tools: ['claude-code'], state: 'confirmed' }],
    quotas: [{ window: 'week', utilization: 25, measured_at: '2026-12-16T11:55:00Z' }],
    quota_readable: { state: 'yes' },
  };
  const localAcc = {
    id: 42,
    provider: 'ollama',
    provider_label: 'Ollama',
    label: 'Local GPU',
    type: 'local',
    billing_tier: 'local',
    installations: [{ tool: 'opencode', accounts: [{ tool_account_id: 42, available: true, status: 'ready', warm: true, max_slots: 2, available_slots: 2 }] }],
    quotas: [],
  };

  let failTier = false;
  const dom = installFakeDom(async (url, init = {}) => {
    const method = (init.method || 'GET').toUpperCase();
    const body = init.body ? JSON.parse(init.body) : null;
    calls.push({ method, url, body });
    if (url.endsWith('/billing-tier')) {
      if (failTier) return { ok: false, status: 500, headers: { get: () => null }, json: async () => ({ why: 'boom' }) };
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ ok: true }) };
    }
    if (url.startsWith('/api/v3/machines')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: [remoteAcc, localAcc] }) };
    }
    if (url.startsWith('/api/v3/ui/model-selection/panel')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ models: [], choices: [], accounts: [] }) };
    }
    if (url.startsWith('/api/v3/ui/tool-accounts') || url.startsWith('/api/v3/ui/quotas')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: [remoteAcc, localAcc] }) };
    }
    return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({}) };
  });

  try {
    const viewEl = new dom.FakeNode('div');
    viewEl.id = 'view-abonnements';
    const ribbonEl = new dom.FakeNode('div');
    ribbonEl.id = 'forfaits';
    dom.body.appendChild(viewEl);
    dom.body.appendChild(ribbonEl);

    const { loadSubscriptions } = await import('../../../web/js/subscriptions/subscriptions.js');
    setAppLanguage('en');
    await loadSubscriptions();

    const remoteCard = viewEl.querySelector('#sp-account-41');
    assert.ok(remoteCard, 'remote subscription card rendered');
    remoteCard.click();

    const tierBox = viewEl.querySelector('.sp-tier');
    assert.ok(tierBox, 'billing-tier selector rendered in drawer for non-local account');
    assert.equal(viewEl.querySelector('.sp-tier-note'), null, 'no detected-tier note rendered');
    const btns = tierBox.querySelectorAll('button');
    assert.deepEqual(btns.map((b) => b.textContent), ['Free', 'Paid']);
    assert.equal(btns[0].getAttribute('aria-pressed'), 'false');
    assert.equal(btns[1].getAttribute('aria-pressed'), 'true');

    // A failing POST leaves the original active button untouched (no optimistic state).
    failTier = true;
    btns[0].click();
    await new Promise((r) => setTimeout(r, 20));
    assert.equal(btns[0].getAttribute('aria-pressed'), 'false');
    assert.equal(btns[1].getAttribute('aria-pressed'), 'true');

    // A successful POST sends billing_tier_override and refreshes the ribbon and view.
    failTier = false;
    calls.length = 0;
    btns[0].click();
    await new Promise((r) => setTimeout(r, 20));
    const post = calls.find((c) => c.method === 'POST' && c.url === '/api/v3/ui/tool-accounts/41/billing-tier');
    assert.ok(post, 'billing-tier endpoint called');
    assert.deepEqual(post.body, { billing_tier_override: 'free' });
    assert.ok(calls.some((c) => c.method === 'GET' && c.url.startsWith('/api/v3/ui/quotas')), 'refreshPlans triggered');
    assert.ok(calls.some((c) => c.method === 'GET' && c.url.startsWith('/api/v3/machines')), 'view reloaded');

    // Local accounts omit the billing-tier selector.
    const localCard = viewEl.querySelector('#sp-account-42');
    assert.ok(localCard, 'local subscription card rendered');
    localCard.click();
    assert.equal(viewEl.querySelector('.sp-tier'), null, 'local account drawer omits .sp-tier');
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});
