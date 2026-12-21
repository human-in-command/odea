// Wave 3a suite (Front P1 UX): the deterministic snapshot that skips unchanged redraws,
// the readable brief label of every provider family, and the Subscriptions settings
// drawer with its tick-skip.
//
// COMMAND (from the repository root):
//   node --test tests/front/plans/snapshot-and-drawer-redraw.test.mjs

import { test } from 'node:test';
import assert from 'node:assert/strict';

import { stableSnapshot } from '../../../web/js/plans/account-quota-pure.js';
import { briefLabel } from '../../../web/js/participants/model-pure.js';
import { modelName } from '../../../web/js/plans/levels-panel-pure.js';
import { DICT, setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';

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
    get firstElementChild() { return this.children[0] || null; }
    get isConnected() {
      let cur = this;
      while (cur) { if (cur === docEl) return true; cur = cur.parentNode; }
      return false;
    }
    appendChild(child) {
      if (child && child.tagName === '#DOCUMENT-FRAGMENT') {
        for (const grand of child.children) this.appendChild(grand);
        child.children = [];
        return child;
      }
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
    replaceChildren(...items) { this.children = []; this._text = ''; this.append(...items); }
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
    blur() {}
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
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {} });
  globalThis.history = { replaceState() {}, pushState() {} };
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
  globalThis.location = { hash: '', pathname: '/', href: 'http://odea.test/' };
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

// -- stableSnapshot ------------------------------------------------------------------------

test('stableSnapshot is deterministic and insensitive to key order', () => {
  assert.equal(stableSnapshot({ b: 1, a: 2 }), stableSnapshot({ a: 2, b: 1 }));
  assert.equal(stableSnapshot({ x: [{ b: 1, a: 2 }] }), stableSnapshot({ x: [{ a: 2, b: 1 }] }));
  assert.equal(stableSnapshot({ a: [1, 2, { c: 3 }] }), stableSnapshot({ a: [1, 2, { c: 3 }] }));
  assert.notEqual(stableSnapshot({ a: 1 }), stableSnapshot({ a: 2 }));
  assert.notEqual(stableSnapshot([1, 2]), stableSnapshot([2, 1]), 'array order still matters');
  assert.equal(stableSnapshot('fr'), '"fr"');
  assert.equal(stableSnapshot(3), '3');
});

test('stableSnapshot tolerates null and undefined alike, and survives cycles', () => {
  assert.equal(stableSnapshot(null), 'null');
  assert.equal(stableSnapshot(undefined), 'null');
  assert.equal(stableSnapshot({ a: undefined }), stableSnapshot({ a: null }));
  assert.equal(stableSnapshot({ a: [undefined] }), stableSnapshot({ a: [null] }));
  const cyclic = {};
  cyclic.self = cyclic;
  assert.doesNotThrow(() => stableSnapshot(cyclic));
  assert.match(stableSnapshot(cyclic), /Circular/);
});

// -- briefLabel ----------------------------------------------------------------------------

test('briefLabel reads every provider family on its last segment', () => {
  assert.equal(briefLabel('gpt-6-luna'), 'GPT-6 Luna');
  assert.equal(briefLabel('gpt-6.3-astra-max'), 'GPT-6.3 Astra Max');
  assert.equal(briefLabel('gpt-5.4-mini'), 'GPT-5.4 Mini');
  assert.equal(briefLabel('gpt-6'), 'GPT-6');
  assert.equal(briefLabel('grok-4.7'), 'Grok 4.7');
  assert.equal(briefLabel('composer-2.5'), 'Composer 2.5');
  assert.equal(briefLabel('mistral-large-4-0'), 'Mistral Large 4.0');
  assert.equal(briefLabel('mistral-medium-3.5'), 'Mistral Medium 3.5');
  assert.equal(briefLabel('glm-5.3-flash'), 'GLM-5.3 Flash');
  assert.equal(briefLabel('glm-5.3'), 'GLM-5.3');
  assert.equal(briefLabel('GLM-5.3'), 'GLM-5.3');
});

test('briefLabel strips the free suffix and brands the free models', () => {
  assert.equal(briefLabel('openrouter/free'), 'Free');
  assert.equal(briefLabel('free'), 'Free');
  assert.equal(briefLabel('muse-ember-1.1-free'), 'Muse Ember 1.1');
  assert.equal(briefLabel('hy4-flash-free'), 'HY4 Flash');
  assert.equal(briefLabel('deepseek-v4.1-flash-free'), 'DeepSeek V4.1 Flash');
});

test('briefLabel keeps the Claude, Gemini, libelle and fallback behaviour intact', () => {
  assert.equal(briefLabel('claude-sonnet-5-5'), 'Sonnet 5.5');
  assert.equal(briefLabel('claude-opus-5-5-fast'), 'Opus 5.5 Fast');
  assert.equal(briefLabel('claude-sonnet-4-5-20250929'), 'Sonnet 4.5');
  assert.equal(briefLabel('gemini-4-neon-lite'), 'Neon 4 Lite');
  assert.equal(briefLabel('gemini-4-neon-high'), 'Neon 4');
  assert.equal(briefLabel('account:zai/GLM-5.3'), 'GLM-5.3');
  assert.equal(briefLabel({ id: 'gpt-6-luna', libelle: 'Custom' }), 'Custom');
  assert.equal(briefLabel({ id: 'x/y', libelle: 'Auto' }), 'Auto');
  assert.equal(briefLabel(null), '');
  assert.equal(briefLabel('some/other-model'), 'other-model');
});

test('modelName keeps its own spaced GLM label (non-regression)', () => {
  assert.equal(modelName('claude-opus-5-5', 'high'), 'Opus 5.5 · high');
  assert.equal(modelName('gemini-4-neon-xhigh', null), 'Neon 4 · xhigh');
  assert.equal(modelName('account:plan/GLM-5.3', ''), 'GLM 5.3');
  assert.equal(modelName('glm-5.3', ''), 'GLM 5.3');
  assert.equal(modelName('claude-sonnet-5-5', undefined), 'Sonnet 5.5');
  assert.equal(modelName('', 'high'), '');
});

// -- i18n ----------------------------------------------------------------------------------

test('the Subscriptions words read in FR and EN, each in its own language', () => {
  assert.equal(DICT.fr['abonnements.next'], 'Prochain lancement (Standard) : ');
  assert.equal(DICT.en['abonnements.next'], 'Next launch (Standard): ');
  assert.equal(DICT.fr['abonnements.settings'], 'Réglages & niveaux');
  assert.equal(DICT.en['abonnements.settings'], 'Settings & levels');
});

// -- plans.js behavior ---------------------------------------------------------------------

test('plans reads history/forecasts on demand only, skips unchanged redraws, and preserves scroll', async () => {
  const nowIso = new Date().toISOString();
  const futureReset = new Date(Date.now() + 3 * 86400 * 1000).toISOString();
  let pct = 22;
  const calls = [];

  const dom = installFakeDom(async (url) => {
    calls.push(url);
    const acc = {
      id: 1,
      provider: 'anthropic',
      label: 'Claude',
      machines: [{ machine: 'desk', tools: ['claude-code'], state: 'confirmed' }],
      quotas: [{ window: 'week', utilization: pct, measured_at: nowIso, resets_at: futureReset }],
    };
    if (url.startsWith('/api/v3/ui/quotas/history')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ measurements: [] }) };
    }
    if (url.startsWith('/api/v3/ui/quotas/forecast')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ forecasts: [] }) };
    }
    if (url.startsWith('/api/v3/ui/quotas') || url.startsWith('/api/v3/ui/tool-accounts')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: [acc] }) };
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

    // Initial tick with no open popover: never fetches /quotas/history or /quotas/forecast.
    await refreshPlans();
    assert.equal(calls.some((u) => u.includes('/quotas/history')), false, 'no history call when popover closed');
    assert.equal(calls.some((u) => u.includes('/quotas/forecast')), false, 'no forecast call when popover closed');

    const trackBefore = host.querySelector('.pl-track');
    assert.ok(trackBefore, 'ribbon track rendered');
    trackBefore.scrollLeft = 48;

    // Identical tick skips DOM rebuild and leaves the existing track node untouched.
    await refreshPlans();
    assert.equal(host.querySelector('.pl-track'), trackBefore, 'unchanged snapshot reuses track DOM node');
    assert.equal(trackBefore.scrollLeft, 48);

    // Changed data redraws once and preserves scrollLeft.
    pct = 37;
    await refreshPlans();
    const trackAfter = host.querySelector('.pl-track');
    assert.notEqual(trackAfter, trackBefore, 'changed snapshot redraws track');
    assert.equal(trackAfter.scrollLeft, 48, 'scrollLeft preserved across redraw');

    // Opening a card immediately fetches /quotas/history and /quotas/forecast.
    calls.length = 0;
    host.querySelector('.pl-card').click();
    await new Promise((r) => setTimeout(r, 10));
    assert.ok(calls.some((u) => u.startsWith('/api/v3/ui/quotas/history')), 'opening popover fetches history');
    assert.ok(calls.some((u) => u.startsWith('/api/v3/ui/quotas/forecast')), 'opening popover fetches forecast');
    assert.ok(host.querySelector('.pl-pop'), 'popover rendered');

    // Close popover so module state stays clean for subsequent callers.
    host.querySelector('.pl-pop-close').click();
    assert.equal(host.querySelector('.pl-pop'), null);
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});

// -- subscriptions.js behavior -------------------------------------------------------------

test('subscriptions drawer renders all controls without touching sibling cards, and ticks skip unchanged redraws', async () => {
  const nowIso = new Date().toISOString();
  let util1 = 20;
  const dom = installFakeDom(async (url) => {
    const acc1 = {
      id: 101,
      provider: 'anthropic',
      provider_label: 'Claude',
      label: 'Claude Max',
      billing_tier: 'paid',
      preferred_tool: 'claude-code',
      local_to: 'desk',
      attached: [{ machine: 'desk', set_by: 'louis', set_at: nowIso }],
      machines: [{ machine: 'desk', tools: ['claude-code'], state: 'confirmed' }],
      quotas: [{ window: 'week', utilization: util1, measured_at: nowIso }],
      quota_readable: { state: 'yes' },
    };
    const acc2 = {
      id: 102,
      provider: 'google',
      provider_label: 'Google',
      label: 'Google AI',
      billing_tier: 'paid',
      machines: [{ machine: 'desk', tools: ['gemini'], state: 'confirmed' }],
      quotas: [{ window: 'week', utilization: 40, measured_at: nowIso }],
      quota_readable: { state: 'yes' },
    };
    if (url.startsWith('/api/v3/machines') || url.startsWith('/api/v3/ui/tool-accounts') || url.startsWith('/api/v3/ui/quotas')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: [acc1, acc2] }) };
    }
    if (url.startsWith('/api/v3/ui/model-selection/panel')) {
      return {
        ok: true,
        status: 200,
        headers: { get: () => null },
        json: async () => ({
          models: [{ id: 'claude-sonnet-5-5', provider: 'anthropic', libelle: 'Sonnet 5.5' }],
          choices: [],
          accounts: [
            { id: 101, provider: 'anthropic', weight: 'normal' },
            { id: 102, provider: 'google', weight: 'normal' },
          ],
        }),
      };
    }
    return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({}) };
  });

  try {
    const viewEl = new dom.FakeNode('div');
    viewEl.id = 'view-abonnements';
    dom.body.appendChild(viewEl);

    const { loadSubscriptions } = await import('../../../web/js/subscriptions/subscriptions.js');
    setAppLanguage('en');
    await loadSubscriptions();

    assert.ok(viewEl.querySelector('.sp-matrix.sp-matrix-fold'), 'collapsible level matrix rendered');
    const card1 = viewEl.querySelector('#sp-account-101');
    const card2 = viewEl.querySelector('#sp-account-102');
    assert.ok(card1 && card2, 'both subscription cards rendered');

    card1.click();
    const drawer = viewEl.querySelector('.sp-drawer');
    assert.ok(drawer, 'progressive-disclosure drawer opened');
    assert.ok(drawer.querySelector('.cp-tool-sel'), 'preferredToolSelector inside drawer');
    assert.ok(drawer.querySelector('.sp-tier'), 'billingTierChoice inside drawer');
    assert.ok(drawer.querySelector('.sp-levels'), 'levelModels inside drawer');
    assert.ok(drawer.querySelector('.sp-weight'), 'weightChoice inside drawer');
    assert.ok(drawer.querySelector('.cp-marks'), 'accountMarks inside drawer');
    assert.ok(drawer.querySelector('.cpt-attaches'), 'attachment controls inside drawer');
    // Neighbor card stays intact inside the main pane, outside the drawer.
    const siblingAfter = viewEl.querySelector('#sp-account-102');
    assert.ok(siblingAfter && !drawer.contains(siblingAfter), 'sibling card stays outside drawer');

    // Establish snapshot with open drawer, then verify identical background tick skips redraw.
    await loadSubscriptions({ background: true });
    const wrapBefore = viewEl.querySelector('.sp-matrix-wrap');
    assert.ok(wrapBefore, 'matrix scroll wrapper rendered');
    wrapBefore.scrollLeft = 35;

    // Background tick with unchanged data skips redraw and keeps matrix scrollLeft and node.
    await loadSubscriptions({ background: true });
    assert.equal(viewEl.querySelector('.sp-matrix-wrap'), wrapBefore, 'unchanged tick skips Subscriptions redraw');
    assert.equal(wrapBefore.scrollLeft, 35);

    // Background tick with changed data redraws and preserves matrix scrollLeft.
    util1 = 55;
    await loadSubscriptions({ background: true });
    const wrapAfter = viewEl.querySelector('.sp-matrix-wrap');
    assert.notEqual(wrapAfter, wrapBefore, 'changed tick redraws Subscriptions');
    assert.equal(wrapAfter.scrollLeft, 35, 'matrix scrollLeft preserved across redraw');
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});
