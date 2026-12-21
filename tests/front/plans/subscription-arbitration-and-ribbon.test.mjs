import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
  accountArbitrationMode,
  arbitrationModeSteps,
  orderSubscriptionAccounts,
  ribbonOverflowState,
} from '../../../web/js/plans/account-quota-pure.js';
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
    Event: globalThis.Event,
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
      this.indeterminate = false;
      this.checked = false;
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
    dispatchEvent(ev) {
      for (const fn of this.listeners[ev.type] || []) fn(ev);
      return true;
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
    scrollIntoView() {}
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
  const store = new Map();
  globalThis.window = globalThis;
  globalThis.Node = FakeNode;
  globalThis.Event = class Event { constructor(type) { this.type = type; } };
  globalThis.CustomEvent = class CustomEvent { constructor(type, opts) { this.type = type; Object.assign(this, opts); } };
  globalThis.addEventListener = () => {};
  globalThis.removeEventListener = () => {};
  globalThis.dispatchEvent = () => true;
  globalThis.requestAnimationFrame = (fn) => { fn(); return 1; };
  globalThis.cancelAnimationFrame = () => {};
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {} });
  globalThis.history = { replaceState() {}, pushState() {} };
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
  globalThis.location = { hash: '', pathname: '/sessions', search: '', href: 'http://odea.test/sessions' };
  globalThis.localStorage = {
    getItem: (k) => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => { store.set(k, String(v)); },
    removeItem: (k) => { store.delete(k); },
  };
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

test('ribbonOverflowState reports both directions and clamps fractional positions', () => {
  assert.deepEqual(ribbonOverflowState({ scrollLeft: 0, scrollWidth: 1000, clientWidth: 400 }),
    { canScrollLeft: false, canScrollRight: true, overflows: true });
  assert.deepEqual(ribbonOverflowState({ scrollLeft: 600, scrollWidth: 1000, clientWidth: 400 }),
    { canScrollLeft: true, canScrollRight: false, overflows: true });
  assert.deepEqual(ribbonOverflowState({ scrollLeft: 300, scrollWidth: 1000, clientWidth: 400 }),
    { canScrollLeft: true, canScrollRight: true, overflows: true });
  assert.deepEqual(ribbonOverflowState({ scrollLeft: 0, scrollWidth: 400, clientWidth: 400 }),
    { canScrollLeft: false, canScrollRight: false, overflows: false });
  assert.deepEqual(ribbonOverflowState({ scrollLeft: -50, scrollWidth: 1000, clientWidth: 400 }),
    { canScrollLeft: false, canScrollRight: true, overflows: true });
  assert.deepEqual(ribbonOverflowState({ scrollLeft: 9999, scrollWidth: 1000, clientWidth: 400 }),
    { canScrollLeft: true, canScrollRight: false, overflows: true });
  assert.equal(ribbonOverflowState({ scrollLeft: 599.8, scrollWidth: 1000, clientWidth: 400 }).canScrollRight, false);
  assert.deepEqual(ribbonOverflowState({}), { canScrollLeft: false, canScrollRight: false, overflows: false });
  assert.deepEqual(ribbonOverflowState(), { canScrollLeft: false, canScrollRight: false, overflows: false });
});

test('orderSubscriptionAccounts follows the ribbon groups, then canonical name, then id', () => {
  const local = { id: 1, provider: 'custom', type: 'local', provider_label: 'Zulu' };
  const free = { id: 2, provider: 'custom', billing_tier: 'free', provider_label: 'Yankee' };
  const paid = { id: 3, provider: 'custom', billing_tier: 'paid', provider_label: 'Alpha' };
  const backup = { id: 4, provider: 'custom', billing_tier: 'paid', backup: true, provider_label: 'Bravo' };
  const manual = { id: 5, provider: 'custom', billing_tier: 'free', manual_only: true, provider_label: 'Charlie' };
  const suspended = { id: 6, provider: 'custom', billing_tier: 'paid', suspended: true, provider_label: 'Delta' };
  const input = [suspended, manual, paid, backup, free, local];
  assert.deepEqual(orderSubscriptionAccounts(input).map((a) => a.id), [1, 2, 3, 4, 5, 6]);
  assert.deepEqual(input.map((a) => a.id), [6, 5, 3, 4, 2, 1], 'the input is left untouched');

  const overridden = { id: 7, provider: 'custom', billing_tier: 'paid', billing_tier_override: 'free', provider_label: 'Quebec' };
  const freePlan = { id: 8, provider: 'custom', billing_tier: 'free', plan: 'Free', provider_label: 'Romeo' };
  assert.deepEqual(orderSubscriptionAccounts([paid, freePlan, overridden]).map((a) => a.id), [7, 8, 3]);

  const beta = { id: 2, provider: 'custom', billing_tier: 'paid', provider_label: 'Beta' };
  const alpha9 = { id: 9, provider: 'custom', billing_tier: 'paid', provider_label: 'Alpha' };
  const alpha3 = { id: 3, provider: 'custom', billing_tier: 'paid', provider_label: 'Alpha' };
  assert.deepEqual(orderSubscriptionAccounts([beta, alpha9, alpha3]).map((a) => a.id), [3, 9, 2]);
  const first = { provider: 'custom', billing_tier: 'paid', provider_label: 'Same', mark: 1 };
  const second = { provider: 'custom', billing_tier: 'paid', provider_label: 'Same', mark: 2 };
  assert.deepEqual(orderSubscriptionAccounts([first, second]).map((a) => a.mark), [1, 2]);

  const suspendedBackup = { id: 10, provider: 'custom', backup: true, suspended: true, provider_label: 'Sierra' };
  const manualBackup = { id: 11, provider: 'custom', backup: true, manual_only: true, provider_label: 'Tango' };
  assert.deepEqual(orderSubscriptionAccounts([suspendedBackup, manualBackup, backup]).map((a) => a.id), [4, 11, 10]);

  assert.deepEqual(orderSubscriptionAccounts(null), []);
  assert.deepEqual(orderSubscriptionAccounts('nope'), []);
});

const unmeasuredFree = (extra = {}) => ({
  provider: 'custom', billing_tier: 'free', filling_known: false, quotas: [], ...extra,
});

test('accountArbitrationMode folds every mark into one of auto, manual, suspended', () => {
  assert.equal(accountArbitrationMode({ suspended: true, manual_only: true }), 'suspended');
  assert.equal(accountArbitrationMode({ manual_only: true }), 'manual');
  assert.equal(accountArbitrationMode(unmeasuredFree()), 'manual', 'unmeasured free without the opt-in is manual');
  assert.equal(accountArbitrationMode(unmeasuredFree({ auto_pick: true })), 'auto');
  assert.equal(accountArbitrationMode(unmeasuredFree({ quotas: [{ window: 'week' }] })), 'auto', 'measured free is auto');
  assert.equal(accountArbitrationMode({ billing_tier: 'paid', filling_known: false, quotas: [] }), 'auto');
  assert.equal(accountArbitrationMode({ type: 'local', filling_known: false, quotas: [] }), 'auto');
  assert.equal(accountArbitrationMode({}), 'auto');
  assert.equal(accountArbitrationMode(null), 'manual');
});

test('arbitrationModeSteps clears blockers in order and asks nothing when already in place', () => {
  assert.deepEqual(arbitrationModeSteps({ billing_tier: 'paid' }, 'auto'), []);
  assert.deepEqual(arbitrationModeSteps({ suspended: true }, 'suspended'), []);
  assert.deepEqual(arbitrationModeSteps({ billing_tier: 'paid' }, 'bogus'), []);
  assert.deepEqual(arbitrationModeSteps(null, 'auto'), []);

  assert.deepEqual(arbitrationModeSteps({ billing_tier: 'paid' }, 'suspended'),
    [{ kind: 'suspended', body: { suspended: true } }]);
  assert.deepEqual(arbitrationModeSteps({ suspended: true }, 'auto'),
    [{ kind: 'suspended', body: { suspended: false } }]);
  assert.deepEqual(arbitrationModeSteps({ suspended: true, manual_only: true }, 'auto'),
    [{ kind: 'suspended', body: { suspended: false } }, { kind: 'manual_only', body: { manual_only: false } }]);
  assert.deepEqual(arbitrationModeSteps({ billing_tier: 'paid' }, 'manual'),
    [{ kind: 'manual_only', body: { manual_only: true } }]);
  assert.deepEqual(arbitrationModeSteps({ suspended: true }, 'manual'),
    [{ kind: 'suspended', body: { suspended: false } }, { kind: 'manual_only', body: { manual_only: true } }]);
  assert.deepEqual(arbitrationModeSteps(unmeasuredFree({ auto_pick: true }), 'manual'),
    [{ kind: 'auto_pick', body: { auto_pick: false } }]);
  assert.deepEqual(arbitrationModeSteps(unmeasuredFree(), 'auto'),
    [{ kind: 'auto_pick', body: { auto_pick: true } }]);
  assert.deepEqual(arbitrationModeSteps(unmeasuredFree({ manual_only: true }), 'auto'),
    [{ kind: 'manual_only', body: { manual_only: false } }, { kind: 'auto_pick', body: { auto_pick: true } }]);

  for (const steps of [arbitrationModeSteps({ suspended: true, manual_only: true }, 'manual'),
    arbitrationModeSteps(unmeasuredFree({ manual_only: true }), 'auto'),
    arbitrationModeSteps({ billing_tier: 'paid' }, 'suspended')]) {
    assert.doesNotMatch(JSON.stringify(steps), /https?:\/\//, 'no hardcoded URL in a step');
  }
});

test('the new scroll and arbitration keys exist in both catalogs', () => {
  for (const key of ['forfaits.scroll_left_aria', 'forfaits.scroll_right_aria',
    'abonnements.arb_auto', 'abonnements.arb_manual', 'abonnements.arb_suspended', 'abonnements.arb_aria']) {
    assert.ok(DICT.fr[key], `missing French translation: ${key}`);
    assert.ok(DICT.en[key], `missing English translation: ${key}`);
  }
  assert.equal(DICT.fr['abonnements.arb_auto'], 'Auto');
  assert.equal(DICT.en['abonnements.arb_suspended'], 'Suspended');
  assert.match(DICT.fr['abonnements.arb_aria'], /\{account\}/);
});

test('sessions renders Work, Idle, To end columns, top-bar Sort/View toggles, and list-only state chips', async () => {
  const nowIso = new Date().toISOString();
  const sessionsPayload = {
    sessions: [
      { id: 1, code: 'aaaaa', name: 'Worker', tool: 'claude-code', machine: 'desk', state: 'working', last_seen_at: nowIso, context_pct: 20 },
      { id: 2, code: 'bbbbb', name: 'Sleeper', tool: 'codex', machine: 'desk', state: 'idle', last_seen_at: nowIso, context_pct: 10 },
      { id: 3, code: 'ccccc', name: 'Orphan', tool: 'gemini', machine: 'desk', no_open_thread: true, last_seen_at: nowIso, context_pct: 5 },
    ],
    active: true,
  };
  const dom = installFakeDom(async (url) => {
    if (url.startsWith('/api/v3/ui/sessions')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => sessionsPayload };
    }
    if (url.startsWith('/api/v3/ui/overview')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ threads: [], sessions: [] }) };
    }
    if (url.startsWith('/api/v3/ui/activity') || url.startsWith('/api/v3/activity')) {
      return {
        ok: true,
        status: 200,
        headers: { get: () => null },
        json: async () => ({
          machines: [{ machine: 'desk', sessions: [{ id: 1, in_turn: true, last_message_at: nowIso }] }],
        }),
      };
    }
    return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({}) };
  });

  try {
    const viewEl = new dom.FakeNode('div');
    viewEl.id = 'view-sessions';
    dom.body.appendChild(viewEl);

    const { loadSessions } = await import('../../../web/js/sessions/sessions.js');
    setAppLanguage('en');
    await loadSessions();

    const cols = viewEl.querySelectorAll('.ss-col');
    assert.equal(cols.length, 3, 'three open-session columns rendered');
    assert.deepEqual(
      cols.map((c) => c.querySelector('h2').textContent),
      ['Working', 'Available', 'To end'],
      'Work first, then Idle, then To end',
    );
    assert.ok(viewEl.querySelector('.ss-controls .ss-layout'), 'Sort/View toggles live inside .ss-controls');
    assert.equal(viewEl.querySelector('.fb-rest .fb-seg'), null, 'state chips do not show in columns view');

    // Switch to List view: state chips lead the filter bar in Working, Available, To end order.
    const viewBtns = viewEl.querySelectorAll('.ss-layout button');
    const listBtn = viewBtns.find((b) => b.textContent === 'List');
    const colsBtn = viewBtns.find((b) => b.textContent === 'Columns');
    assert.ok(listBtn && colsBtn, 'View toggle buttons rendered');
    listBtn.click();
    const stateLabels = viewEl.querySelectorAll('.fb-rest .fb-seg button').map((b) => b.textContent);
    assert.equal(stateLabels.length, 4);
    assert.ok(stateLabels[1].startsWith('Working') && stateLabels[2].startsWith('Available') && stateLabels[3].startsWith('To end'));

    // Choose a single state filter in List view, then switch back to Columns: filter clears.
    viewEl.querySelectorAll('.fb-rest .fb-seg button')[1].click();
    const listRows = viewEl.querySelectorAll('.ss-list .ss-l').filter((n) => !n.classList.contains('ss-head'));
    assert.equal(listRows.length, 1, 'list view filtered to Working');
    colsBtn.click();
    assert.equal(viewEl.querySelectorAll('.ss-col').length, 3, 'returning to columns releases the list state filter');
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});

test('ribbon wraps the strip and updates scroll buttons and overflow dataset on scroll', async () => {
  const freshIso = new Date().toISOString();
  const acc = {
    id: 501,
    provider: 'anthropic',
    label: 'Claude',
    machines: [{ machine: 'desk', tools: ['claude-code'], state: 'confirmed' }],
    quotas: [{ window: 'week', utilization: 25, measured_at: freshIso }],
  };
  const dom = installFakeDom(async (url) => {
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
    await refreshPlans();

    const wrap = host.querySelector('.pl-track-wrap');
    const track = host.querySelector('.pl-track');
    const btnL = host.querySelector('[data-dir="left"]');
    const btnR = host.querySelector('[data-dir="right"]');
    assert.ok(wrap && track && btnL && btnR, 'wrapped strip and both scroll buttons rendered');
    assert.equal(btnL.getAttribute('aria-label'), DICT.en['forfaits.scroll_left_aria']);
    assert.equal(btnR.getAttribute('aria-label'), DICT.en['forfaits.scroll_right_aria']);

    track.scrollWidth = 1000;
    track.clientWidth = 400;
    track.scrollLeft = 0;
    track.dispatchEvent(new globalThis.Event('scroll'));
    assert.equal(wrap.dataset.overflowLeft, 'false');
    assert.equal(wrap.dataset.overflowRight, 'true');
    assert.equal(btnL.disabled, true);
    assert.equal(btnR.disabled, false);

    track.scrollLeft = 300;
    track.dispatchEvent(new globalThis.Event('scroll'));
    assert.equal(wrap.dataset.overflowLeft, 'true');
    assert.equal(wrap.dataset.overflowRight, 'true');
    assert.equal(btnL.disabled, false);
    assert.equal(btnR.disabled, false);

    track.scrollLeft = 600;
    track.dispatchEvent(new globalThis.Event('scroll'));
    assert.equal(wrap.dataset.overflowLeft, 'true');
    assert.equal(wrap.dataset.overflowRight, 'false');
    assert.equal(btnL.disabled, false);
    assert.equal(btnR.disabled, true);
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});

test('subscriptions keeps ribbon order, renders segmented arbitration selector, and calls the three endpoints in order', async () => {
  const freshIso = new Date().toISOString();
  const posts = [];
  const accounts = [
    { id: 16, provider: 'anthropic', label: 'Suspended One', billing_tier: 'paid', suspended: true, manual_only: true, machines: [{ machine: 'desk', tools: ['claude-code'], state: 'confirmed' }], quotas: [] },
    { id: 13, provider: 'openai', label: 'Paid One', billing_tier: 'paid', machines: [{ machine: 'desk', tools: ['codex'], state: 'confirmed' }], quotas: [{ window: 'week', utilization: 20, measured_at: freshIso }] },
    { id: 12, provider: 'opencode', label: 'Free Unmeasured', billing_tier: 'free', filling_known: false, auto_pick: true, machines: [{ machine: 'desk', tools: ['opencode'], state: 'confirmed' }], quotas: [] },
    { id: 11, provider: 'ollama', label: 'Local One', type: 'local', billing_tier: 'local', installations: [{ tool: 'opencode', accounts: [{ tool_account_id: 11, available: true, status: 'ready', max_slots: 2, available_slots: 2 }] }], quotas: [] },
  ];

  const dom = installFakeDom(async (url, init = {}) => {
    const method = (init.method || 'GET').toUpperCase();
    if (method === 'POST') {
      posts.push({ url, body: JSON.parse(init.body) });
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ ok: true }) };
    }
    if (url.startsWith('/api/v3/machines') || url.startsWith('/api/v3/ui/tool-accounts') || url.startsWith('/api/v3/ui/quotas')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: accounts }) };
    }
    if (url.startsWith('/api/v3/ui/model-selection/panel')) {
      return {
        ok: true,
        status: 200,
        headers: { get: () => null },
        json: async () => ({
          models: [{ id: 'gpt-6', provider: 'openai', libelle: 'GPT-6' }],
          choices: [],
          accounts: [],
        }),
      };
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

    // Summary table columns follow ribbon order: Local (11) -> Free (12) -> Paid (13) -> Suspended (16).
    const colLabels = viewEl.querySelectorAll('.sp-matrix-col-name').map((n) => n.textContent);
    assert.deepEqual(colLabels, ['Local One', 'OpenCode Zen', 'OpenAI', 'Claude']);

    // Selecting Suspended + Manual account (16) and clicking Auto clears /suspended then /manual-only.
    viewEl.querySelector('#sp-account-16').click();
    const arbGroup = viewEl.querySelector('.sp-arb [role="group"]');
    assert.ok(arbGroup, 'segmented arbitration group rendered in drawer');
    assert.equal(arbGroup.getAttribute('aria-label'), 'Arbitration mode of Suspended One');
    const autoBtn = arbGroup.querySelectorAll('button').find((b) => b.dataset.mode === 'auto');
    autoBtn.click();
    await new Promise((r) => setTimeout(r, 20));
    assert.deepEqual(posts, [
      { url: '/api/v3/ui/tool-accounts/16/suspended', body: { suspended: false } },
      { url: '/api/v3/ui/tool-accounts/16/manual-only', body: { manual_only: false } },
    ]);

    // Selecting unmeasured free account with auto_pick (12) and clicking Manual calls /auto-pick.
    posts.length = 0;
    viewEl.querySelector('#sp-account-12').click();
    const manualBtn = viewEl.querySelector('.sp-arb [role="group"]').querySelectorAll('button')
      .find((b) => b.dataset.mode === 'manual');
    manualBtn.click();
    await new Promise((r) => setTimeout(r, 20));
    assert.deepEqual(posts, [
      { url: '/api/v3/ui/tool-accounts/12/auto-pick', body: { auto_pick: false } },
    ]);
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});
