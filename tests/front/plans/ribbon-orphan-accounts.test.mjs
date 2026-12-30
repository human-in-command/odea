
import { test } from 'node:test';
import assert from 'node:assert/strict';

import { ribbonAccounts, ribbonKeepsAccount } from '../../../web/js/plans/plan-metering.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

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
    }
    getAttribute(k) { return k in this.attributes ? this.attributes[k] : null; }
    removeAttribute(k) { delete this.attributes[k]; }
    addEventListener(t, fn) { (this.listeners[t] ||= []).push(fn); }
    removeEventListener(t, fn) {
      if (this.listeners[t]) this.listeners[t] = this.listeners[t].filter((f) => f !== fn);
    }
    querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
    querySelectorAll(sel) {
      const out = [];
      const wantClass = sel.startsWith('.') ? sel.slice(1) : null;
      const wantId = sel.startsWith('#') ? sel.slice(1) : null;
      const walk = (node) => {
        for (const child of node.children || []) {
          if ((wantClass && child.classList.contains(wantClass)) || (wantId && child.id === wantId)) {
            out.push(child);
          }
          walk(child);
        }
      };
      walk(this);
      return out;
    }
    getBoundingClientRect() { return { top: 0, left: 0, right: 0, bottom: 0, width: 0, height: 0, x: 0, y: 0 }; }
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
    addEventListener() {},
    removeEventListener() {},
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

const account = (provider, extra = {}) => ({
  id: provider, provider, label: provider, machines: [], quotas: [], ...extra,
});
const onMachine = (provider, extra = {}) => account(provider,
  { machines: [{ machine: 'desk', tools: [], state: 'confirmed' }], ...extra });

const staleOrphan = (provider) => account(provider, {
  id: `${provider}-legacy`,
  quotas: [{ window: 'week', utilization: 100, source: 'out_of_credit' }],
});

test('ribbonAccounts: a stale out_of_credit orphan is dropped beside an active machine-bound account', () => {
  const orphan = staleOrphan('xai');
  const active = onMachine('xai', { id: 'xai-active' });
  const kept = ribbonAccounts([orphan, active]);
  assert.deepEqual(kept.map((c) => c.id), ['xai-active']);
  assert.ok(kept.every((c) => ribbonKeepsAccount(c)));
});

test('ribbonAccounts: an orphan alone keeps its place when no account of the provider is bound', () => {
  const orphan = staleOrphan('xai');
  assert.deepEqual(ribbonAccounts([orphan]).map((c) => c.id), ['xai-legacy']);
  const second = account('xai', { id: 'xai-2' });
  assert.deepEqual(ribbonAccounts([orphan, second]).map((c) => c.id), ['xai-legacy', 'xai-2']);
});

test('ribbonAccounts: a suspended account always stays visible', () => {
  const orphan = staleOrphan('xai');
  const active = onMachine('xai', { id: 'xai-active' });
  const suspended = account('xai', { id: 'xai-suspended', suspended: true });
  assert.deepEqual(
    ribbonAccounts([orphan, suspended, active]).map((c) => c.id),
    ['xai-suspended', 'xai-active'],
  );
  const suspendedActive = onMachine('xai', { id: 'xai-bound-suspended', suspended: true });
  assert.deepEqual(
    ribbonAccounts([orphan, suspendedActive]).map((c) => c.id),
    ['xai-legacy', 'xai-bound-suspended'],
  );
});

test('ribbonAccounts: an installation counts as a real binding, like a machine', () => {
  const orphan = staleOrphan('xai');
  const installed = account('xai', {
    id: 'xai-installed',
    installations: [{ tool: 'codex', state: 'present' }],
  });
  assert.deepEqual(ribbonAccounts([orphan, installed]).map((c) => c.id), ['xai-installed']);
});

test('ribbonAccounts: null or empty input stays empty', () => {
  assert.deepEqual(ribbonAccounts(null), []);
  assert.deepEqual(ribbonAccounts([]), []);
});

test('refreshPlans drops unbound orphan duplicates before rendering ribbon cards (#526)', async () => {
  const orphan = {
    id: 901,
    provider: 'xai',
    label: 'xAI Legacy',
    machines: [],
    quotas: [{ window: 'week', utilization: 100, source: 'out_of_credit' }],
  };
  const active = {
    id: 902,
    provider: 'xai',
    label: 'Grok Active',
    machines: [{ machine: 'desk', tools: ['grok'], state: 'confirmed' }],
    quotas: [],
  };

  const dom = installFakeDom(async (url) => {
    if (url.startsWith('/api/v3/ui/quotas')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: [orphan, active] }) };
    }
    if (url.startsWith('/api/v3/ui/tool-accounts')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: [orphan, active] }) };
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

    const { refreshPlans } = await import('../../../web/js/plans/plans.ts');
    setAppLanguage('en');
    await refreshPlans();

    const cards = host.querySelectorAll('.pl-card');
    assert.equal(cards.length, 1, 'only the active machine-bound account renders a ribbon card');
    assert.equal(cards[0].dataset.provider, 'xai:902');
    await new Promise((resolve) => setTimeout(resolve, 0));
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});

const suspendedRibbonFetch = (accounts) => async (url) => {
  if (url.startsWith('/api/v3/ui/quotas/history')) {
    return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ measurements: [] }) };
  }
  if (url.startsWith('/api/v3/ui/quotas/forecast')) {
    return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ forecasts: [] }) };
  }
  if (url.startsWith('/api/v3/ui/quotas') || url.startsWith('/api/v3/ui/tool-accounts')) {
    return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: accounts }) };
  }
  if (url.startsWith('/api/v3/ui/model-selection')) {
    return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: [], levels: {} }) };
  }
  return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ sessions: [] }) };
};

test('the ribbon drops suspended subscriptions even when they still hold quotas or machines', async () => {
  const freshIso = new Date().toISOString();
  const accounts = [
    { id: 911, provider: 'xai', label: 'Grok old', suspended: true, machines: [{ machine: 'desk', tools: ['grok'], state: 'confirmed' }], quotas: [{ window: 'week', utilization: 40, measured_at: freshIso }] },
    { id: 912, provider: 'xai', label: 'Grok', machines: [{ machine: 'desk', tools: ['grok'], state: 'confirmed' }], quotas: [] },
    { id: 913, provider: 'zai', label: 'GLM', suspended: true, machines: [], quotas: [{ window: '5h', utilization: 15, measured_at: freshIso }] },
  ];
  const dom = installFakeDom(suspendedRibbonFetch(accounts));
  try {
    const host = new dom.FakeNode('div');
    host.id = 'forfaits';
    dom.body.appendChild(host);

    const { refreshPlans } = await import('../../../web/js/plans/plans.ts');
    setAppLanguage('en');
    await refreshPlans();

    assert.deepEqual(host.querySelectorAll('.pl-card').map((c) => c.dataset.provider), ['xai:912']);
    assert.equal(host.querySelector('[data-provider="xai:911"]'), null);
    assert.equal(host.querySelector('[data-provider="zai:913"]'), null);
    assert.equal(host.hidden, false, 'the ribbon stays visible for the sibling');
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});

test('the ribbon hides itself when every subscription is suspended and nothing is unread', async () => {
  const freshIso = new Date().toISOString();
  const accounts = [
    { id: 921, provider: 'anthropic', label: 'Claude', suspended: true, machines: [{ machine: 'desk', tools: ['claude-code'], state: 'confirmed' }], quotas: [] },
    { id: 922, provider: 'openai', label: 'Codex', suspended: true, machines: [{ machine: 'desk', tools: ['codex'], state: 'confirmed' }], quotas: [{ window: 'week', utilization: 20, measured_at: freshIso }] },
  ];
  const dom = installFakeDom(suspendedRibbonFetch(accounts));
  try {
    const host = new dom.FakeNode('div');
    host.id = 'forfaits';
    dom.body.appendChild(host);

    const { refreshPlans } = await import('../../../web/js/plans/plans.ts');
    setAppLanguage('en');
    await refreshPlans();

    assert.equal(host.querySelectorAll('.pl-card').length, 0);
    assert.equal(host.hidden, true);
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});

test('the ribbon keeps the unmeasured and measured siblings of a provider whose other account is suspended', async () => {
  const freshIso = new Date().toISOString();
  const accounts = [
    { id: 941, provider: 'openai', label: 'Codex old', suspended: true, machines: [{ machine: 'desk', tools: ['codex'], state: 'confirmed' }], quotas: [] },
    { id: 942, provider: 'openai', label: 'Codex', machines: [{ machine: 'desk', tools: ['codex'], state: 'confirmed' }], quotas: [{ window: 'week', utilization: 30, measured_at: freshIso }] },
    { id: 943, provider: 'google', label: 'Gemini', machines: [{ machine: 'desk', tools: ['gemini'], state: 'confirmed' }], quotas: [] },
  ];
  const dom = installFakeDom(suspendedRibbonFetch(accounts));
  try {
    const host = new dom.FakeNode('div');
    host.id = 'forfaits';
    dom.body.appendChild(host);

    const { refreshPlans } = await import('../../../web/js/plans/plans.ts');
    setAppLanguage('en');
    await refreshPlans();

    const cardIds = host.querySelectorAll('.pl-card').map((c) => c.dataset.provider);
    assert.ok(cardIds.includes('openai:942'), 'the measured sibling stays on the ribbon');
    assert.ok(cardIds.includes('google:943'), 'an unrelated provider stays on the ribbon');
    assert.equal(host.querySelector('[data-provider="openai:941"]'), null);
    assert.equal(host.hidden, false);
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});
