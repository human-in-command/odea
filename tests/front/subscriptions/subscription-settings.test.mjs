import assert from 'node:assert/strict';
import { test } from 'node:test';

const web = (rel) => new URL(`../../../web/${rel}`, import.meta.url).href;
const P = await import(web('js/subscriptions/subscription-settings-pure.ts'));
const I = await import(web('js/i18n/i18n-pure.ts'));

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
    this.className = '';
    this.textContent = '';
    this.title = '';
    this.value = '';
    this.name = '';
    this.type = '';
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
        const on = force === undefined ? !has : Boolean(force);
        if (on) this.classList.add(c);
        else this.classList.remove(c);
        return on;
      },
    };
  }
  appendChild(child) {
    if (child && child.tagName === '#DOCUMENT-FRAGMENT') {
      for (const grand of child.children) this.appendChild(grand);
      child.children = [];
      return child;
    }
    if (child) {
      if (child.parentNode) child.parentNode.removeChild(child);
      child.parentNode = this;
      this.children.push(child);
    }
    return child;
  }
  append(...items) {
    for (const item of items) {
      if (typeof item === 'string') {
        const t = new FakeNode('#text');
        t.textContent = item;
        this.appendChild(t);
      } else if (item) {
        this.appendChild(item);
      }
    }
  }
  replaceChildren(...items) {
    for (const old of [...this.children]) this.removeChild(old);
    this.append(...items);
  }
  get firstChild() { return this.children[0] || null; }
  get firstElementChild() { return this.children[0] || null; }
  removeChild(child) {
    const idx = this.children.indexOf(child);
    if (idx !== -1) {
      this.children.splice(idx, 1);
      child.parentNode = null;
      const active = globalThis.document && globalThis.document.activeElement;
      if (active && child.contains(active)) globalThis.document.activeElement = globalThis.document.body;
    }
    return child;
  }
  setAttribute(k, v) {
    this.attributes[k] = String(v);
    if (k === 'value') this.value = String(v);
    if (k === 'hidden') this.hidden = true;
  }
  getAttribute(k) { return this.attributes[k] ?? null; }
  hasAttribute(k) { return k in this.attributes; }
  removeAttribute(k) {
    delete this.attributes[k];
    if (k === 'hidden') this.hidden = false;
  }
  addEventListener(type, fn) { (this.listeners[type] ||= []).push(fn); }
  removeEventListener(type, fn) {
    if (!this.listeners[type]) return;
    this.listeners[type] = this.listeners[type].filter((f) => f !== fn);
  }
  contains(other) {
    let cur = other;
    while (cur) {
      if (cur === this) return true;
      cur = cur.parentNode;
    }
    return false;
  }
  matches(sel) {
    return sel.split(',').some((part) => {
      const s = part.trim().toUpperCase();
      return s === this.tagName;
    });
  }
  querySelector(sel) { return findAll(this, (n) => matchesSel(n, sel))[0] || null; }
  querySelectorAll(sel) { return findAll(this, (n) => matchesSel(n, sel)); }
  focus() { globalThis.document.activeElement = this; }
}

function matchesSel(n, sel) {
  if (!sel || !n) return false;
  return sel.split(',').some((part) => {
    const s = part.trim();
    if (s.startsWith('#')) return n.id === s.slice(1);
    if (s.startsWith('.')) return n.classList && n.classList.contains(s.split('[')[0].slice(1));
    return n.tagName === s.toUpperCase();
  });
}

function findAll(root, pred, out = []) {
  if (!root) return out;
  if (pred(root)) out.push(root);
  for (const child of root.children || []) findAll(child, pred, out);
  return out;
}

const textOf = (n) => (n ? (n.textContent || '') + (n.children || []).map(textOf).join('') : '');

function installFakeDom() {
  const saved = {
    window: globalThis.window,
    document: globalThis.document,
    Node: globalThis.Node,
    addEventListener: globalThis.addEventListener,
    removeEventListener: globalThis.removeEventListener,
    dispatchEvent: globalThis.dispatchEvent,
    fetch: globalThis.fetch,
    localStorage: globalThis.localStorage,
    CustomEvent: globalThis.CustomEvent,
    location: globalThis.location,
    history: globalThis.history,
    matchMedia: globalThis.matchMedia,
    getComputedStyle: globalThis.getComputedStyle,
  };
  const elementsById = new Map();
  for (const id of ['view-abonnements', 'plans-ribbon']) {
    const node = new FakeNode('div');
    node.id = id;
    if (id === 'view-abonnements') node.classList.add('on');
    elementsById.set(id, node);
  }
  const eventTarget = new FakeNode('window');
  globalThis.window = globalThis;
  globalThis.Node = FakeNode;
  globalThis.CustomEvent = class CustomEvent {
    constructor(type, opts) { this.type = type; Object.assign(this, opts); }
  };
  globalThis.addEventListener = (t, fn) => eventTarget.addEventListener(t, fn);
  globalThis.removeEventListener = (t, fn) => eventTarget.removeEventListener(t, fn);
  globalThis.dispatchEvent = (ev) => {
    for (const fn of eventTarget.listeners[ev.type] || []) fn(ev);
    return true;
  };
  globalThis.localStorage = {
    _m: new Map(),
    getItem(k) { return this._m.has(k) ? this._m.get(k) : null; },
    setItem(k, v) { this._m.set(k, String(v)); },
    removeItem(k) { this._m.delete(k); },
  };
  globalThis.location = { hash: '#/abonnements', pathname: '/', href: 'http://odea.test/#/abonnements' };
  globalThis.history = { replaceState() {}, pushState() {} };
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {}, addListener() {} });
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
  globalThis.document = {
    head: new FakeNode('head'),
    body: new FakeNode('body'),
    documentElement: new FakeNode('html'),
    visibilityState: 'visible',
    activeElement: null,
    createElement: (tag) => new FakeNode(tag),
    createElementNS: (_ns, tag) => new FakeNode(tag),
    createTextNode: (v) => { const t = new FakeNode('#text'); t.textContent = String(v); return t; },
    createDocumentFragment: () => new FakeNode('#document-fragment'),
    querySelector: (sel) => (sel && sel.startsWith('#') ? elementsById.get(sel.slice(1)) || null : null),
    querySelectorAll: () => [],
    addEventListener: (t, fn) => eventTarget.addEventListener(t, fn),
    removeEventListener: (t, fn) => eventTarget.removeEventListener(t, fn),
    dispatchEvent: (ev) => globalThis.dispatchEvent(ev),
  };
  return {
    elementsById,
    restore: () => {
      for (const [k, v] of Object.entries(saved)) {
        if (v === undefined) delete globalThis[k];
        else globalThis[k] = v;
      }
    },
  };
}

test('subscription-settings-pure builds view models, error text, and editing guard', () => {
  const prev = I.currentAppLanguage();
  try {
    I.setAppLanguage('en');
    const errView = P.buildSubscriptionSettingsView(null, { loadFailed: true });
    assert.equal(errView.status, 'error');
    assert.equal(errView.loadError, I.tp('abonnements.settings_failed'));

    const readyView = P.buildSubscriptionSettingsView({
      active: true,
      threshold: 300000,
      on_unavailable: true,
      wakeups_paused: false,
      warm_hibernate_enabled: true,
      warm_hibernate_idle_minutes: 60,
      warm_hibernate_context_min: 80000,
      warm_hibernate_fallback_requests: 20,
      warm_hibernate_fallback_tokens: 250000,
    });
    assert.equal(readyView.status, 'ready');
    assert.equal(readyView.loadError, null);
    assert.equal(readyView.unavailable.enabled, true);
    assert.deepEqual(readyView.unavailable.nextPayload, { on_unavailable: false });
    assert.equal(readyView.draft.idleMinutes, '60');
    assert.equal(readyView.draft.contextMin, '80000');
    assert.equal(readyView.draft.fallbackRequests, '20');
    assert.equal(readyView.draft.fallbackTokens, '250000');

    assert.equal(P.formatSubscriptionSettingsError({ why: 'Policy locked' }), 'Policy locked');
    assert.equal(P.formatSubscriptionSettingsError(null), I.tp('ra.err_not_set'));

  } finally {
    I.setAppLanguage(prev);
  }
});

test('Subscriptions screen renders settings block above cards, saves, handles refusals, and preserves typing on refresh', async (t) => {
  const { elementsById, restore } = installFakeDom();
  const prevLang = I.currentAppLanguage();
  t.after(() => { I.setAppLanguage(prevLang); restore(); });
  I.setAppLanguage('en');

  let settingState = {
    active: true,
    threshold: 300000,
    today: 0,
    on_quota: false,
    on_unavailable: false,
    wakeups_paused: false,
    warm_hibernate_enabled: false,
    warm_hibernate_idle_minutes: 45,
    warm_hibernate_context_min: 50000,
    warm_hibernate_fallback_requests: 15,
    warm_hibernate_fallback_tokens: 150000,
  };
  let refuseNextPut = null;
  let failSettingsGet = false;
  const putBodies = [];

  const jsonRes = (body, status = 200) => ({
    ok: status >= 200 && status < 300,
    status,
    headers: { get: () => 'application/json' },
    json: async () => body,
    text: async () => JSON.stringify(body),
  });

  const sampleAccount = {
    id: 1,
    name: 'Claude Pro',
    provider: 'anthropic',
    tool: 'claude-code',
    tier: 'paid',
    suspended: false,
    quotas: [{ scope: '', window: '5h', utilization: 25, resets_at: '2026-12-30T05:00:00Z' }],
    machines: [{ machine: 'local', tools: ['claude-code'], state: 'confirmed' }],
  };

  globalThis.fetch = async (url, init = {}) => {
    const method = (init && init.method) || 'GET';
    const path = String(url);
    if (method === 'GET' && path.startsWith('/api/v3/ui/settings/auto-handoff')) {
      if (failSettingsGet) return jsonRes({ error: 'unavailable', why: 'settings store down' }, 500);
      return jsonRes(settingState);
    }
    if (method === 'PUT' && path.startsWith('/api/v3/ui/settings/auto-handoff')) {
      if (refuseNextPut) {
        const err = refuseNextPut;
        refuseNextPut = null;
        return jsonRes(err, 409);
      }
      const body = JSON.parse(init.body);
      putBodies.push(body);
      settingState = { ...settingState, ...body };
      return jsonRes(settingState);
    }
    if (method === 'GET' && path.startsWith('/api/v3/machines')) {
      return jsonRes({ tool_accounts: [sampleAccount], machines: [], unread: [] });
    }
    if (method === 'GET' && path.startsWith('/api/v3/ui/model-selection/panel')) {
      return jsonRes({ models: [], choices: [], level_slots: [], unread: [] });
    }
    if (method === 'GET' && path.startsWith('/api/v3/ui/tool-accounts')) {
      return jsonRes({ tool_accounts: [sampleAccount] });
    }
    if (method === 'GET' && path.startsWith('/api/v3/ui/quotas')) {
      return jsonRes({ tool_accounts: [], unread: [] });
    }
    if (method === 'GET' && path.startsWith('/api/v3/ui/plans')) {
      return jsonRes({ plans: [], unread: [] });
    }
    return jsonRes({ error: 'unexpected', why: path }, 500);
  };

  const { loadSubscriptions } = await import(web('js/subscriptions/subscriptions.ts?world=subscription-settings'));
  await loadSubscriptions();

  const viewEl = elementsById.get('view-abonnements');
  const mainPane = findAll(viewEl, (n) => n.classList.contains('sp-main-pane'))[0];
  assert.ok(mainPane, 'sp-main-pane must render');
  const settingsBlock = mainPane.children[0];
  assert.ok(settingsBlock.classList.contains('sp-settings-block'), 'settings block must be first in sp-main-pane above cards');
  assert.ok(findAll(viewEl, (n) => n.classList.contains('sp-card')).length >= 1, 'subscription card must render');

  const unavailBtn = findAll(settingsBlock, (n) => n.tagName === 'BUTTON' && n.getAttribute('aria-label') === I.tp('ra.unavailable_title'))[0];
  assert.ok(unavailBtn, 'unavailable-subscription switch must render');
  unavailBtn.focus();
  await unavailBtn.listeners.click[0]();
  assert.deepEqual(putBodies.at(-1), { on_unavailable: true });
  assert.equal(globalThis.document.activeElement.getAttribute('data-setting-focus'), 'unavail-toggle', 'focus must return to unavailable switch after toggle');

  const whBtn = findAll(settingsBlock, (n) => n.tagName === 'BUTTON' && n.getAttribute('aria-label') === I.tp('wh.title'))[0];
  assert.ok(whBtn, 'warm hibernate switch must render');
  whBtn.focus();
  await whBtn.listeners.click[0]();
  assert.deepEqual(putBodies.at(-1), { warm_hibernate_enabled: true });
  assert.equal(globalThis.document.activeElement.getAttribute('data-setting-focus'), 'wh-toggle', 'focus must return to warm hibernate switch after toggle');

  const idleBeforeSwitch = findAll(settingsBlock, (n) => n.tagName === 'INPUT' && n.attributes.name === 'warm_hibernate_idle_minutes')[0];
  idleBeforeSwitch.value = '55';
  const unavailWhileTyping = findAll(settingsBlock, (n) => n.tagName === 'BUTTON' && n.getAttribute('data-setting-focus') === 'unavail-toggle')[0];
  unavailWhileTyping.focus();
  await unavailWhileTyping.listeners.click[0]();
  const idleAfterSwitch = findAll(settingsBlock, (n) => n.tagName === 'INPUT' && n.attributes.name === 'warm_hibernate_idle_minutes')[0];
  assert.equal(idleAfterSwitch.value, '55', 'toggling switch must not erase unsaved input');
  assert.equal(globalThis.document.activeElement.getAttribute('data-setting-focus'), 'unavail-toggle', 'focus must stay on toggled switch');

  const form = findAll(settingsBlock, (n) => n.tagName === 'FORM')[0];
  const saveBtn = findAll(settingsBlock, (n) => n.tagName === 'BUTTON' && n.getAttribute('data-setting-focus') === 'wh-save')[0];
  const idleInput = findAll(settingsBlock, (n) => n.tagName === 'INPUT' && n.attributes.name === 'warm_hibernate_idle_minutes')[0];
  assert.ok(form && saveBtn && idleInput);
  idleInput.value = '75';
  refuseNextPut = { error: 'conflict', why: 'Save refused' };
  saveBtn.focus();
  form.listeners.submit[0]({ preventDefault() {} });
  await new Promise((r) => setTimeout(r, 0));
  const idleAfterRefusal = findAll(settingsBlock, (n) => n.tagName === 'INPUT' && n.attributes.name === 'warm_hibernate_idle_minutes')[0];
  assert.equal(idleAfterRefusal.value, '75', 'refused form save must not erase typed input');
  assert.equal(globalThis.document.activeElement.getAttribute('data-setting-focus'), 'wh-save', 'focus must return to Save button after refused save');

  const form2 = findAll(settingsBlock, (n) => n.tagName === 'FORM')[0];
  const saveBtn2 = findAll(settingsBlock, (n) => n.tagName === 'BUTTON' && n.getAttribute('data-setting-focus') === 'wh-save')[0];
  const idleInput2 = findAll(settingsBlock, (n) => n.tagName === 'INPUT' && n.attributes.name === 'warm_hibernate_idle_minutes')[0];
  idleInput2.value = '60';
  saveBtn2.focus();
  form2.listeners.submit[0]({ preventDefault() {} });
  await new Promise((r) => setTimeout(r, 0));
  assert.deepEqual(putBodies.at(-1), { warm_hibernate_idle_minutes: 60 });
  assert.equal(globalThis.document.activeElement.getAttribute('data-setting-focus'), 'wh-save', 'focus must return to Save button after save');

  globalThis.document.activeElement = null;

  await loadSubscriptions();
  const reloadedIdle = findAll(viewEl, (n) => n.tagName === 'INPUT' && n.attributes.name === 'warm_hibernate_idle_minutes')[0];
  assert.equal(reloadedIdle.value, '60');
  const savedAfterReload = findAll(viewEl, (n) => n.classList.contains('wh-saved') && !n.hidden);
  assert.equal(savedAfterReload.length, 0, 'saved banner must clear on fresh screen open');

  refuseNextPut = { error: 'conflict', why: 'Locked by operator' };
  const unavailBtn2 = findAll(viewEl, (n) => n.tagName === 'BUTTON' && n.getAttribute('aria-label') === I.tp('ra.unavailable_title'))[0];
  await unavailBtn2.listeners.click[0]();
  const alerts = findAll(viewEl, (n) => n.getAttribute('role') === 'alert' && !n.hidden);
  assert.ok(alerts.some((a) => textOf(a).includes('Locked by operator')), 'refusal reason must be displayed');

  await loadSubscriptions();
  assert.equal(findAll(viewEl, (n) => n.getAttribute('role') === 'alert' && !n.hidden).length, 0, 'refusal alert must clear on fresh screen open');

  const typingInput = findAll(viewEl, (n) => n.tagName === 'INPUT' && n.attributes.name === 'warm_hibernate_idle_minutes')[0];
  typingInput.focus();
  typingInput.value = '95';
  settingState = { ...settingState, warm_hibernate_idle_minutes: 30 };
  await loadSubscriptions({ delayMs: 15000 });
  assert.equal(globalThis.document.activeElement, typingInput, 'focus must stay on input during polling refresh');
  assert.equal(typingInput.value, '95', 'typed value must not be overwritten during polling refresh');

  const switchInBlock = findAll(viewEl, (n) => n.tagName === 'BUTTON' && n.getAttribute('role') === 'switch')[0];
  const switchFocusKey = switchInBlock.getAttribute('data-setting-focus');
  switchInBlock.focus();
  await loadSubscriptions({ delayMs: 15000 });
  const focusedAfterPoll = globalThis.document.activeElement;
  assert.ok(findAll(viewEl, (n) => n === focusedAfterPoll).length === 1, 'focused switch must be in the redrawn screen');
  assert.equal(focusedAfterPoll.getAttribute('data-setting-focus'), switchFocusKey, 'focus must return to the same switch after a background refresh');
  assert.equal(findAll(viewEl, (n) => n.tagName === 'INPUT' && n.attributes.name === 'warm_hibernate_idle_minutes')[0].value, '95', 'dirty input must keep its typed value while focus is on a switch');

  globalThis.document.activeElement = null;
  typingInput.value = String(settingState.warm_hibernate_idle_minutes);
  failSettingsGet = true;
  await loadSubscriptions();
  const errAlerts = findAll(viewEl, (n) => n.classList.contains('sp-settings-err') && !n.hidden);
  assert.equal(errAlerts.length, 1, 'settings block must show error when unreadable');
  assert.match(textOf(errAlerts[0]), new RegExp(I.tp('abonnements.settings_failed')));
  assert.ok(findAll(viewEl, (n) => n.classList.contains('sp-card')).length >= 1, 'subscription cards must still show when settings fail');
});

test('typed warm-hibernate input survives a local redraw, and a change made elsewhere reaches an untouched form', async (t) => {
  const { elementsById, restore } = installFakeDom();
  const prevLang = I.currentAppLanguage();
  t.after(() => { I.setAppLanguage(prevLang); restore(); });
  I.setAppLanguage('en');

  let settingState = {
    active: true,
    threshold: 300000,
    today: 0,
    on_quota: false,
    on_unavailable: false,
    wakeups_paused: false,
    warm_hibernate_enabled: false,
    warm_hibernate_idle_minutes: 40,
    warm_hibernate_context_min: 50000,
    warm_hibernate_fallback_requests: 15,
    warm_hibernate_fallback_tokens: 150000,
  };
  const jsonRes = (body, status = 200) => ({
    ok: status >= 200 && status < 300,
    status,
    headers: { get: () => 'application/json' },
    json: async () => body,
    text: async () => JSON.stringify(body),
  });
  const sampleAccount = {
    id: 1,
    name: 'Alice Pro',
    provider: 'anthropic',
    tool: 'claude-code',
    tier: 'paid',
    suspended: false,
    quotas: [{ scope: '', window: '5h', utilization: 25, resets_at: '2026-12-30T05:00:00Z' }],
    machines: [{ machine: 'local', tools: ['claude-code'], state: 'confirmed' }],
  };
  globalThis.fetch = async (url, init = {}) => {
    const method = (init && init.method) || 'GET';
    const path = String(url);
    if (method === 'GET' && path.startsWith('/api/v3/ui/settings/auto-handoff')) return jsonRes(settingState);
    if (method === 'GET' && path.startsWith('/api/v3/machines')) return jsonRes({ tool_accounts: [sampleAccount], machines: [], unread: [] });
    if (method === 'GET' && path.startsWith('/api/v3/ui/model-selection/panel')) return jsonRes({ models: [], choices: [], level_slots: [], unread: [] });
    if (method === 'GET' && path.startsWith('/api/v3/ui/tool-accounts')) return jsonRes({ tool_accounts: [sampleAccount] });
    if (method === 'GET' && path.startsWith('/api/v3/ui/quotas')) return jsonRes({ tool_accounts: [], unread: [] });
    if (method === 'GET' && path.startsWith('/api/v3/ui/plans')) return jsonRes({ plans: [], unread: [] });
    return jsonRes({ error: 'unexpected', why: path }, 500);
  };

  const { loadSubscriptions } = await import(web('js/subscriptions/subscriptions.ts?world=subscription-settings'));
  const { renderSubscriptionSettingsBlock } = await import(web('js/subscriptions/subscription-settings.ts?world=subscription-settings'));
  const viewEl = elementsById.get('view-abonnements');
  const idleInput = () => findAll(viewEl, (n) => n.tagName === 'INPUT' && n.attributes.name === 'warm_hibernate_idle_minutes')[0];

  await loadSubscriptions(undefined, true);
  assert.equal(idleInput().value, '40');

  idleInput().value = '66';
  renderSubscriptionSettingsBlock();
  assert.equal(idleInput().value, '66', 'a local redraw (card click) must keep the typed value');

  await loadSubscriptions();
  assert.equal(idleInput().value, '66', 'a reload without a screen entry must keep the typed value');

  idleInput().value = '40';
  settingState = { ...settingState, warm_hibernate_idle_minutes: 90 };
  globalThis.document.activeElement = null;
  await loadSubscriptions({ delayMs: 15000 });
  assert.equal(idleInput().value, '90', 'an untouched form must show the value changed elsewhere');

  idleInput().value = '12';
  await loadSubscriptions(undefined, true);
  assert.equal(idleInput().value, '90', 'a screen entry must start from the server values');
});

test('a field left untouched takes the value read from the server while another field is being typed', async (t) => {
  const { elementsById, restore } = installFakeDom();
  const prevLang = I.currentAppLanguage();
  t.after(() => { I.setAppLanguage(prevLang); restore(); });
  I.setAppLanguage('en');

  let settingState = {
    active: true,
    threshold: 300000,
    today: 0,
    on_quota: false,
    on_unavailable: false,
    wakeups_paused: false,
    warm_hibernate_enabled: true,
    warm_hibernate_idle_minutes: 40,
    warm_hibernate_context_min: 50000,
    warm_hibernate_fallback_requests: 15,
    warm_hibernate_fallback_tokens: 150000,
  };
  const putBodies = [];
  const jsonRes = (body, status = 200) => ({
    ok: status >= 200 && status < 300,
    status,
    headers: { get: () => 'application/json' },
    json: async () => body,
    text: async () => JSON.stringify(body),
  });
  const sampleAccount = {
    id: 1,
    name: 'Alice Pro',
    provider: 'anthropic',
    tool: 'claude-code',
    tier: 'paid',
    suspended: false,
    quotas: [{ scope: '', window: '5h', utilization: 25, resets_at: '2026-12-30T05:00:00Z' }],
    machines: [{ machine: 'local', tools: ['claude-code'], state: 'confirmed' }],
  };
  globalThis.fetch = async (url, init = {}) => {
    const method = (init && init.method) || 'GET';
    const path = String(url);
    if (method === 'GET' && path.startsWith('/api/v3/ui/settings/auto-handoff')) return jsonRes(settingState);
    if (method === 'PUT' && path.startsWith('/api/v3/ui/settings/auto-handoff')) {
      const body = JSON.parse(init.body);
      putBodies.push(body);
      settingState = { ...settingState, ...body };
      return jsonRes(settingState);
    }
    if (method === 'GET' && path.startsWith('/api/v3/machines')) return jsonRes({ tool_accounts: [sampleAccount], machines: [], unread: [] });
    if (method === 'GET' && path.startsWith('/api/v3/ui/model-selection/panel')) return jsonRes({ models: [], choices: [], level_slots: [], unread: [] });
    if (method === 'GET' && path.startsWith('/api/v3/ui/tool-accounts')) return jsonRes({ tool_accounts: [sampleAccount] });
    if (method === 'GET' && path.startsWith('/api/v3/ui/quotas')) return jsonRes({ tool_accounts: [], unread: [] });
    if (method === 'GET' && path.startsWith('/api/v3/ui/plans')) return jsonRes({ plans: [], unread: [] });
    return jsonRes({ error: 'unexpected', why: path }, 500);
  };

  const { loadSubscriptions } = await import(web('js/subscriptions/subscriptions.ts?world=subscription-settings'));
  const viewEl = elementsById.get('view-abonnements');
  const named = (name) => findAll(viewEl, (n) => n.tagName === 'INPUT' && n.attributes.name === name)[0];

  await loadSubscriptions(undefined, true);
  named('warm_hibernate_idle_minutes').value = '66';
  settingState = { ...settingState, warm_hibernate_context_min: 60000 };
  await loadSubscriptions({ delayMs: 15000 });
  assert.equal(named('warm_hibernate_idle_minutes').value, '66', 'the typed field must keep the typed value');
  assert.equal(named('warm_hibernate_context_min').value, '60000', 'an untouched field must show the value changed elsewhere');

  const form = findAll(viewEl, (n) => n.tagName === 'FORM')[0];
  form.listeners.submit[0]({ preventDefault() {} });
  await new Promise((r) => setTimeout(r, 0));
  assert.deepEqual(putBodies.at(-1), { warm_hibernate_idle_minutes: 66 }, 'saving must send only the typed field');
});

test('a background refresh redraws the screen with server changes and returns focus to the same switch', async (t) => {
  const { elementsById, restore } = installFakeDom();
  const prevLang = I.currentAppLanguage();
  t.after(() => { I.setAppLanguage(prevLang); restore(); });
  I.setAppLanguage('en');

  let settingState = {
    active: true,
    threshold: 300000,
    today: 0,
    on_quota: false,
    on_unavailable: false,
    wakeups_paused: false,
    warm_hibernate_enabled: false,
    warm_hibernate_idle_minutes: 40,
    warm_hibernate_context_min: 50000,
    warm_hibernate_fallback_requests: 15,
    warm_hibernate_fallback_tokens: 150000,
  };
  let utilization = 25;
  const jsonRes = (body, status = 200) => ({
    ok: status >= 200 && status < 300,
    status,
    headers: { get: () => 'application/json' },
    json: async () => body,
    text: async () => JSON.stringify(body),
  });
  const account = () => ({
    id: 1,
    name: 'Alice Pro',
    provider: 'anthropic',
    tool: 'claude-code',
    tier: 'paid',
    suspended: false,
    quotas: [{ scope: '', window: '5h', utilization, resets_at: '2026-12-30T05:00:00Z' }],
    machines: [{ machine: 'local', tools: ['claude-code'], state: 'confirmed' }],
  });
  globalThis.fetch = async (url, init = {}) => {
    const method = (init && init.method) || 'GET';
    const path = String(url);
    if (method === 'GET' && path.startsWith('/api/v3/ui/settings/auto-handoff')) return jsonRes(settingState);
    if (method === 'GET' && path.startsWith('/api/v3/machines')) return jsonRes({ tool_accounts: [account()], machines: [], unread: [] });
    if (method === 'GET' && path.startsWith('/api/v3/ui/model-selection/panel')) return jsonRes({ models: [], choices: [], level_slots: [], unread: [] });
    if (method === 'GET' && path.startsWith('/api/v3/ui/tool-accounts')) return jsonRes({ tool_accounts: [account()] });
    if (method === 'GET' && path.startsWith('/api/v3/ui/quotas')) return jsonRes({ tool_accounts: [], unread: [] });
    if (method === 'GET' && path.startsWith('/api/v3/ui/plans')) return jsonRes({ plans: [], unread: [] });
    return jsonRes({ error: 'unexpected', why: path }, 500);
  };

  const { loadSubscriptions } = await import(web('js/subscriptions/subscriptions.ts?world=subscription-settings'));
  const viewEl = elementsById.get('view-abonnements');
  await loadSubscriptions(undefined, true);
  assert.ok(!textOf(viewEl).includes('60%'), 'the first render must show the initial quota');

  const whSwitch = findAll(viewEl, (n) => n.tagName === 'BUTTON' && n.getAttribute('data-setting-focus') === 'wh-toggle')[0];
  assert.ok(whSwitch, 'warm hibernate switch must render');
  whSwitch.focus();
  settingState = { ...settingState, warm_hibernate_idle_minutes: 90 };
  utilization = 60;
  await loadSubscriptions({ delayMs: 15000 });

  const focused = globalThis.document.activeElement;
  assert.ok(findAll(viewEl, (n) => n === focused).length === 1, 'focused switch must be in the redrawn screen');
  assert.equal(focused.getAttribute('data-setting-focus'), 'wh-toggle', 'focus must return to the same switch');
  const idle = findAll(viewEl, (n) => n.tagName === 'INPUT' && n.attributes.name === 'warm_hibernate_idle_minutes')[0];
  assert.equal(idle.value, '90', 'settings must show the server change');
  assert.ok(textOf(viewEl).includes('60%'), 'cards must show the server change');

  const elsewhere = new FakeNode('button');
  elsewhere.focus();
  settingState = { ...settingState, warm_hibernate_idle_minutes: 70 };
  await loadSubscriptions({ delayMs: 15000 });
  assert.equal(globalThis.document.activeElement, elsewhere, 'a redraw must not take focus that was outside the settings block');
});
