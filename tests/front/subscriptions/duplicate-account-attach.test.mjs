import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
  drawerMergeSuggestion,
  duplicateMergeSuggestions,
} from '../../../web/js/subscriptions/subscriptions-view-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

function createFakeDom(fetchHandler) {
  const keys = [
    'window', 'document', 'Node', 'fetch', 'localStorage',
    'addEventListener', 'dispatchEvent', 'getComputedStyle',
  ];
  const saved = new Map(keys.map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]));
  class FakeNode {
    constructor(tag) {
      this.tagName = String(tag).toUpperCase();
      this.nodeType = 1;
      this.children = [];
      this.parentNode = null;
      this.attrs = {};
      this.dataset = {};
      this.style = { setProperty: () => {} };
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
        contains: (c) => this.className.split(/\s+/).includes(c),
      };
    }
    get textContent() { return this.nodeType === 3 ? this._text : (this._text || this.children.map((c) => c.textContent).join('')); }
    set textContent(v) { this.children = []; this._text = v == null ? '' : String(v); }
    appendChild(c) {
      if (!c) return c;
      if (c.tagName === '#DOCUMENT-FRAGMENT') {
        for (const ch of c.children) this.appendChild(ch);
        c.children = [];
        return c;
      }
      c.parentNode = this;
      this.children.push(c);
      return c;
    }
    append(...nodes) {
      for (const n of nodes) {
        if (n == null || n === false) continue;
        this.appendChild(typeof n === 'string' || typeof n === 'number' ? makeText(n) : n);
      }
    }
    replaceChildren(...nodes) { this.children = []; this.append(...nodes); }
    setAttribute(k, v) { this.attrs[k] = String(v); if (k === 'id') this.id = String(v); }
    getAttribute(k) { return k in this.attrs ? this.attrs[k] : null; }
    hasAttribute(k) { return k in this.attrs; }
    addEventListener(ev, fn) { (this.listeners[ev] ||= []).push(fn); }
    async dispatchEvent(ev) {
      for (const fn of this.listeners[ev.type] || []) await fn(ev);
    }
    click() { if (this.disabled || this.getAttribute?.('disabled') != null) return; return this.dispatchEvent({ type: 'click', target: this, currentTarget: this }); }
    matches(sel) {
      if (sel.startsWith('.')) return this.classList.contains(sel.slice(1));
      if (sel.startsWith('#')) return this.id === sel.slice(1);
      return this.tagName === sel.toUpperCase();
    }
    contains(node) {
      if (node === this) return true;
      return this.children.some((c) => c.contains && c.contains(node));
    }
    querySelectorAll(sel, out = []) {
      for (const c of this.children) {
        if (c.nodeType !== 1) continue;
        if (c.matches(sel)) out.push(c);
        c.querySelectorAll(sel, out);
      }
      return out;
    }
    querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
  }
  const makeText = (t) => Object.assign(new FakeNode('#TEXT'), { nodeType: 3, _text: String(t) });
  const body = new FakeNode('body');
  const docEl = new FakeNode('html');
  globalThis.Node = FakeNode;
  globalThis.document = {
    documentElement: docEl,
    body,
    activeElement: null,
    createElement: (t) => new FakeNode(t),
    createElementNS: (_ns, t) => new FakeNode(t),
    createDocumentFragment: () => new FakeNode('#DOCUMENT-FRAGMENT'),
    createTextNode: makeText,
    querySelector: (sel) => body.querySelector(sel),
    querySelectorAll: (sel) => body.querySelectorAll(sel),
    addEventListener: () => {},
  };
  globalThis.window = { addEventListener: () => {}, dispatchEvent: () => {}, matchMedia: () => ({ matches: false }) };
  globalThis.addEventListener = () => {};
  globalThis.dispatchEvent = () => {};
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  globalThis.fetch = fetchHandler;
  return {
    FakeNode,
    body,
    restore() {
      for (const [k, desc] of saved.entries()) {
        if (desc === undefined) delete globalThis[k];
        else Object.defineProperty(globalThis, k, desc);
      }
    },
  };
}

test('duplicateMergeSuggestions and drawerMergeSuggestion resolve matching accounts in FR and EN', () => {
  try {
    setAppLanguage('en');
    const accounts = [
      {
        id: 10,
        provider: 'google',
        provider_label: 'Google',
        label: 'Google (Antigravity)',
        stable_identifier: true,
        machines: [{ machine: 'sentinel', tools: ['gemini'], state: 'confirmed' }],
      },
      {
        id: 11,
        provider: 'google',
        provider_label: 'Google',
        label: 'Google (Antigravity)',
        stable_identifier: false,
        local_to: 'nomade',
        machines: [{ machine: 'nomade', tools: ['gemini'], state: 'detected' }],
        attach_suggestion: { target_id: 10, matched_scope: 'gemini', matched_window: 'week' },
      },
      {
        id: 12,
        provider: 'google',
        provider_label: 'Google',
        label: 'Suspended',
        suspended: true,
        attach_suggestion: { target_id: 10, matched_scope: 'gemini', matched_window: 'week' },
      },
    ];
    const suggestions = duplicateMergeSuggestions(accounts);
    assert.equal(suggestions.length, 1);
    assert.equal(suggestions[0].source.id, 11);
    assert.equal(suggestions[0].target.id, 10);
    assert.match(suggestions[0].windowLabel, /Gemini.*week/);
    assert.match(suggestions[0].sourceLabel, /nomade/);
    assert.match(suggestions[0].targetLabel, /sentinel/);

    const fromSrc = drawerMergeSuggestion(accounts[1], accounts);
    assert.equal(fromSrc?.isSource, true);
    assert.equal(fromSrc?.target.id, 10);

    const fromTarget = drawerMergeSuggestion(accounts[0], accounts);
    assert.equal(fromTarget?.isSource, false);
    assert.equal(fromTarget?.source.id, 11);

    setAppLanguage('fr');
    const frSuggestions = duplicateMergeSuggestions(accounts);
    assert.match(frSuggestions[0].windowLabel, /Gemini.*semaine/);
  } finally {
    setAppLanguage('fr');
  }
});

test('subscriptions drawer renders manual link for same-provider accounts without local_to and one-click merge works', async () => {
  const calls = [];
  const nowIso = '2026-12-26T22:00:00Z';
  let merged = false;
  const dom = createFakeDom(async (url, init) => {
    const method = init?.method || 'GET';
    const body = init?.body ? JSON.parse(init.body) : null;
    calls.push({ url: String(url), method, body });
    if (String(url).endsWith('/api/v3/ui/tool-accounts/11/attach')) {
      merged = true;
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ ok: true, attached: true }) };
    }
    const accs = merged ? [
      {
        id: 10, provider: 'google', provider_label: 'Google', label: 'Google (Antigravity)',
        billing_tier: 'paid', effective_billing_tier: 'paid', stable_identifier: true, local_to: null,
        attached: [{ machine: 'nomade', set_by: 'alice', set_at: nowIso }],
        machines: [{ machine: 'sentinel', tools: ['gemini'], state: 'confirmed' }, { machine: 'nomade', tools: ['gemini'], state: 'detected', attached: true }],
        quotas: [{ scope: 'gemini', window: 'week', utilization: 70, resets_at: '2026-12-27T09:00:23Z', measured_at: nowIso }],
        quota_readable: { state: 'yes' },
      },
    ] : [
      {
        id: 10, provider: 'google', provider_label: 'Google', label: 'Google (Antigravity)',
        billing_tier: 'paid', effective_billing_tier: 'paid', stable_identifier: true, local_to: null,
        machines: [{ machine: 'sentinel', tools: ['gemini'], state: 'confirmed' }],
        quotas: [{ scope: 'gemini', window: 'week', utilization: 70, resets_at: '2026-12-27T09:00:23Z', measured_at: nowIso }],
        quota_readable: { state: 'yes' },
      },
      {
        id: 11, provider: 'google', provider_label: 'Google', label: 'Google (Antigravity)',
        billing_tier: 'paid', effective_billing_tier: 'paid', stable_identifier: false, local_to: null,
        machines: [{ machine: 'nomade', tools: ['gemini'], state: 'detected' }],
        quotas: [{ scope: 'gemini', window: 'week', utilization: 71, resets_at: '2026-12-27T09:00:24Z', measured_at: nowIso }],
        quota_readable: { state: 'yes' },
        attach_suggestion: { target_id: 10, matched_scope: 'gemini', matched_window: 'week' },
      },
    ];
    if (String(url).startsWith('/api/v3/machines') || String(url).startsWith('/api/v3/ui/tool-accounts') || String(url).startsWith('/api/v3/ui/quotas')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: accs }) };
    }
    if (String(url).startsWith('/api/v3/ui/model-selection/panel')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ models: [], choices: [], accounts: accs }) };
    }
    return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({}) };
  });

  const { chooseLanguage } = await import('../../../web/js/i18n/i18n.ts');
  try {
    setAppLanguage('en');
    await chooseLanguage('en');
    const viewEl = new dom.FakeNode('div');
    viewEl.id = 'view-abonnements';
    dom.body.appendChild(viewEl);

    const { loadSubscriptions } = await import('../../../web/js/subscriptions/subscriptions.ts');
    await loadSubscriptions();

    const banner = viewEl.querySelector('.sp-dup-banner');
    assert.ok(banner, 'duplicate suggestions banner rendered');
    assert.match(banner.textContent, /Merge into one subscription/);

    const card11 = viewEl.querySelector('#sp-account-11');
    assert.ok(card11, 'card 11 rendered');
    await card11.click();

    const drawer = viewEl.querySelector('.sp-drawer');
    assert.ok(drawer, 'drawer opened');
    assert.ok(drawer.querySelector('.cpt-sel'), 'manual Same account as select rendered even when local_to is null');
    assert.ok(drawer.querySelector('.sp-dup-inline'), 'one-click merge block rendered inside drawer');

    const mergeBtn = banner.querySelector('.sp-dup-btn');
    assert.ok(mergeBtn, 'one-click merge button found');
    await mergeBtn.click();
    await new Promise((r) => setTimeout(r, 10));

    const attachCall = calls.find((c) => c.method === 'POST' && c.url.endsWith('/api/v3/ui/tool-accounts/11/attach'));
    assert.ok(attachCall, 'POST attach endpoint called');
    assert.deepEqual(attachCall.body, { to: 10 });
    assert.equal(viewEl.querySelector('.sp-dup-banner'), null, 'banner disappears after merge reload');
    assert.equal(viewEl.querySelector('#sp-account-11'), null, 'merged duplicate card disappears after reload');
  } finally {
    await chooseLanguage('fr');
    setAppLanguage('fr');
    dom.restore();
  }
});
