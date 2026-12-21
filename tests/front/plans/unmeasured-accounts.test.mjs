// Pure unit and fake-DOM tests of the connected accounts whose quota nothing measures:
// the Subscriptions screen keeps them — to set their marks, their levels, their suspension
// or "Manual only" — and says "quota not measured" where a failing reading warns; the header
// ribbon gives them a sober entry that leads to that screen, after the measured accounts
// and before the suspended ones.
//
// COMMAND (from the repository root):
//   node --test tests/front/plans/unmeasured-accounts.test.mjs

import { test } from 'node:test';
import assert from 'node:assert/strict';

import { quotaUnmeasured, shownAccounts } from '../../../web/js/machines/machines-pure.js';
import { bareSuspendedEntry, bareUnmeasuredEntry, orderProvidersByImportance,
  ribbonKeepsAccount } from '../../../web/js/plans/plan-metering.js';
import { DICT, setAppLanguage, translate } from '../../../web/js/i18n/i18n-pure.js';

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
    history: globalThis.history,
    getComputedStyle: globalThis.getComputedStyle,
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
      for (const [k, v] of Object.entries(saved)) {
        if (v === undefined) delete globalThis[k];
        else globalThis[k] = v;
      }
    },
  };
}

const account = (provider, extra = {}) => ({
  id: provider, provider, label: provider, filling_known: false, machines: [], quotas: [], ...extra,
});
const onMachine = (provider, extra = {}) => account(provider,
  { machines: [{ machine: 'desk', tools: [], state: 'confirmed' }], ...extra });
const measured = (provider, extra = {}) => account(provider,
  { filling_known: true, quotas: [{ window: '5h', utilization: 12 }], ...extra });

// -- the Subscriptions screen ------------------------------------------------------------

test('shownAccounts: a connected account nothing measures shows beside the measured ones', () => {
  const shown = shownAccounts([measured('anthropic'), onMachine('xai'), onMachine('openai')]);
  assert.deepEqual(shown.map((c) => c.provider), ['anthropic', 'xai', 'openai']);
});

test('shownAccounts: a ghost row (no machine, no quota, not suspended) stays out', () => {
  const shown = shownAccounts([measured('anthropic'), account('xai'), account('openai')]);
  assert.deepEqual(shown.map((c) => c.provider), ['anthropic']);
});

test('shownAccounts: a suspended account shows with no machine nor quota', () => {
  const shown = shownAccounts([measured('anthropic'), account('xai', { suspended: true })]);
  assert.deepEqual(shown.map((c) => c.provider), ['anthropic', 'xai']);
});

test('shownAccounts: an account read once shows though no machine declares it anymore', () => {
  const read = account('xai', { quotas: [{ window: 'week', utilization: 100 }] });
  const shown = shownAccounts([measured('anthropic'), read]);
  assert.deepEqual(shown.map((c) => c.provider), ['anthropic', 'xai']);
});

test('shownAccounts: the only subscription of its owner always shows, even a bare one', () => {
  const alone = account('xai');
  assert.deepEqual(shownAccounts([alone]), [alone]);
  const second = account('xai', { id: 'xai-2' });
  assert.deepEqual(shownAccounts([alone, second]), [alone, second]);
});

test('shownAccounts: a bare account of a measured provider stays, it is the one to attach', () => {
  const local = account('anthropic', { id: 'anthropic-local' });
  const shown = shownAccounts([measured('anthropic'), local, account('xai')]);
  assert.deepEqual(shown.map((c) => c.id), ['anthropic', 'anthropic-local']);
});

test('shownAccounts: hides unbound orphan duplicates when provider has an active machine-bound account (#515)', () => {
  const orphanWithQuota = account('xai', {
    id: 'xai-legacy',
    filling_known: true,
    quotas: [{ window: '5h', utilization: 100, source: 'out_of_credit' }],
  });
  const active = onMachine('xai', { id: 'xai-active', filling_known: true });
  const other = onMachine('anthropic', { id: 'anthropic-active', filling_known: true });
  assert.deepEqual(
    shownAccounts([orphanWithQuota, active, other]).map((c) => c.id),
    ['xai-active', 'anthropic-active'],
  );

  assert.deepEqual(
    shownAccounts([orphanWithQuota, active]).map((c) => c.id),
    ['xai-active'],
  );

  const suspendedOrphan = account('xai', { id: 'xai-suspended', suspended: true });
  assert.deepEqual(
    shownAccounts([orphanWithQuota, suspendedOrphan, active]).map((c) => c.id),
    ['xai-suspended', 'xai-active'],
  );

  const suspendedActive = onMachine('xai', { id: 'xai-bound-suspended', suspended: true });
  assert.deepEqual(
    shownAccounts([orphanWithQuota, suspendedActive, other]).map((c) => c.id),
    ['xai-legacy', 'xai-bound-suspended', 'anthropic-active'],
  );
});

test('quotaUnmeasured: an unknown filling that nothing ever measured, nothing else', () => {
  assert.equal(quotaUnmeasured(onMachine('xai')), true);
  assert.equal(quotaUnmeasured(onMachine('xai', { quotas: [{ window: '5h', utilization: 40 }] })), false);
  assert.equal(quotaUnmeasured(onMachine('anthropic', { filling_known: true })), false);
  assert.equal(quotaUnmeasured(null), false);
  assert.equal(quotaUnmeasured({}), false);
});

test('Subscriptions renders "Quota not measured" for unmeasured accounts, warns on read failures, and never weighs unmeasured ones', async () => {
  const nowIso = new Date().toISOString();
  const measuredOne = {
    id: 201,
    provider: 'anthropic',
    provider_label: 'Claude',
    label: 'Claude Pro',
    billing_tier: 'paid',
    filling_known: true,
    machines: [{ machine: 'desk', tools: ['claude-code'], state: 'confirmed' }],
    quotas: [{ window: 'week', utilization: 30, measured_at: nowIso }],
    quota_readable: { state: 'yes' },
  };
  const unmeasuredOne = {
    id: 202,
    provider: 'xai',
    provider_label: 'Grok',
    label: 'Grok',
    billing_tier: 'paid',
    filling_known: false,
    machines: [{ machine: 'desk', tools: ['grok'], state: 'confirmed' }],
    quotas: [],
  };
  const failingOne = {
    id: 203,
    provider: 'google',
    provider_label: 'Google',
    label: 'Google AI',
    billing_tier: 'paid',
    filling_known: true,
    manual_only: true,
    machines: [{ machine: 'desk', tools: ['gemini'], state: 'confirmed' }],
    quotas: [],
    quota_readable: { state: 'no', code: 'read_failed' },
  };

  const dom = installFakeDom(async (url) => {
    if (url.startsWith('/api/v3/machines') || url.startsWith('/api/v3/ui/tool-accounts') || url.startsWith('/api/v3/ui/quotas')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: [measuredOne, unmeasuredOne, failingOne] }) };
    }
    if (url.startsWith('/api/v3/ui/model-selection/panel')) {
      return {
        ok: true,
        status: 200,
        headers: { get: () => null },
        json: async () => ({
          models: [],
          choices: [],
          accounts: [
            { id: 201, provider: 'anthropic', weight: 'normal' },
            { id: 202, provider: 'xai', weight: 'normal' },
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

    const unmCard = viewEl.querySelector('#sp-account-202');
    assert.ok(unmCard, 'unmeasured account card rendered');
    const unmLine = unmCard.querySelector('.cp-unmeasured');
    assert.ok(unmLine, 'neutral unmeasured line rendered');
    assert.equal(unmLine.textContent, 'Quota not measured');

    const failCard = viewEl.querySelector('#sp-account-203');
    assert.ok(failCard, 'failing account card rendered');
    assert.ok(failCard.querySelector('.sp-badge.is-warn'), 'failing read renders warning badge');

    // Only measuredOne (201) and failingOne (203) are weighable; wait: failingOne has no
    // weight in panel view, and unmeasuredOne has filling_known: false, so unmeasuredOne is
    // excluded from weighable and measuredOne alone (< 2 weighable) renders no .sp-weight.
    viewEl.querySelector('#sp-account-201').click();
    assert.equal(viewEl.querySelector('.sp-weight'), null, 'unmeasured account does not make up a second weighable peer');
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});

// -- the header ribbon --------------------------------------------------------------------

test('ribbonKeepsAccount: a machine declaring the account is enough, with no quota window', () => {
  assert.equal(ribbonKeepsAccount(onMachine('xai')), true);
  assert.equal(ribbonKeepsAccount(measured('anthropic')), true);
  assert.equal(ribbonKeepsAccount(account('xai', { suspended: true })), true);
  assert.equal(ribbonKeepsAccount(account('xai')), false);
  assert.equal(ribbonKeepsAccount(null), false);
});

test('bareUnmeasuredEntry: carries billing tier and backup flag for a provider nothing measures', () => {
  const cs = [onMachine('xai')];
  assert.deepEqual(bareUnmeasuredEntry(cs, 'Grok'),
    { provider: 'xai', name: 'Grok', unmeasured: true, billingTier: 'paid', backup: false, manualOnly: false, tokens7d: 0, cs });
  const freeCs = [onMachine('opencode', { billing_tier: 'free' })];
  assert.equal(bareUnmeasuredEntry(freeCs, 'OpenCode Zen').billingTier, 'free');
  const planFreeCs = [onMachine('openai', { plan: 'free' })];
  assert.equal(bareUnmeasuredEntry(planFreeCs, 'OpenAI').billingTier, 'paid');
});

test('bareUnmeasuredEntry: null when the measured entry or the suspended one says it instead', () => {
  assert.equal(bareUnmeasuredEntry([measured('zai')], 'GLM'), null);
  assert.equal(bareUnmeasuredEntry([onMachine('xai', { suspended: true })], 'Grok'), null);
  assert.equal(bareUnmeasuredEntry([onMachine('xai'), account('xai', { quotas: [{ window: 'week', utilization: 3 }] })], 'Grok'), null);
  assert.equal(bareSuspendedEntry([onMachine('xai', { suspended: true })], 'Grok').suspended, true);
  assert.equal(bareUnmeasuredEntry([], 'Grok'), null);
  assert.equal(bareUnmeasuredEntry(null, 'Grok'), null);
});

test('bareUnmeasuredEntry: manual only is read like the measured entries read it', () => {
  assert.equal(bareUnmeasuredEntry([onMachine('xai', { id: 21 })], 'Grok', new Set([21])).manualOnly, true);
  assert.equal(bareUnmeasuredEntry([onMachine('xai', { manual_only: true })], 'Grok').manualOnly, true);
  assert.equal(bareUnmeasuredEntry([onMachine('xai', { id: 21 })], 'Grok', new Set([22])).manualOnly, false);
});

test('orderProvidersByImportance: unmeasured accounts sit in their Free/Paid tier after measured ones, suspended last', () => {
  const entries = [
    { provider: 'anthropic', name: 'Claude', suspended: true },
    { provider: 'xai', name: 'Grok', unmeasured: true, billingTier: 'paid' },
    { provider: 'opencode', name: 'OpenCode Zen', unmeasured: true, billingTier: 'free' },
    { provider: 'openai', name: 'Codex', unmeasured: true, billingTier: 'free', manualOnly: true },
    { provider: 'custom', name: 'Custom', manualOnly: true, tokens7d: 10 },
    { provider: 'openrouter', name: 'OpenRouter', backup: true, tokens7d: 50 },
    { provider: 'zai', name: 'GLM', billingTier: 'paid', tokens7d: 20 },
  ];
  const ordered = orderProvidersByImportance(entries);
  assert.deepEqual(ordered.map((x) => x.provider), ['opencode', 'zai', 'xai', 'openrouter', 'custom', 'openai', 'anthropic']);
  assert.deepEqual(entries.map((x) => x.provider), ['anthropic', 'xai', 'opencode', 'openai', 'custom', 'openrouter', 'zai'], 'the input stays untouched');

  const orderedManual = orderProvidersByImportance([
    { provider: 'openai', name: 'Codex', unmeasured: true, billingTier: 'free', manualOnly: true },
    { provider: 'xai', name: 'Grok', unmeasured: true, billingTier: 'paid' },
  ]);
  assert.deepEqual(orderedManual.map((x) => x.name), ['Grok', 'Codex']);
});

test('ribbon renders unmeasured, backup, manual-only, and suspended accounts as unified cards opening the Subscriptions popover', async () => {
  const freshIso = new Date().toISOString();
  const accounts = [
    { id: 301, provider: 'zai', label: 'GLM', billing_tier: 'paid', machines: [{ machine: 'desk', tools: ['zcode'], state: 'confirmed' }], quotas: [{ window: '5h', utilization: 15, measured_at: freshIso }] },
    { id: 302, provider: 'xai', label: 'Grok', billing_tier: 'paid', filling_known: false, machines: [{ machine: 'desk', tools: ['grok'], state: 'confirmed' }], quotas: [] },
    { id: 303, provider: 'openrouter', label: 'OpenRouter', billing_tier: 'paid', backup: true, filling_known: false, machines: [{ machine: 'desk', tools: ['opencode'], state: 'confirmed' }], quotas: [] },
    { id: 304, provider: 'openai', label: 'Codex', billing_tier: 'paid', manual_only: true, filling_known: false, machines: [{ machine: 'desk', tools: ['codex'], state: 'confirmed' }], quotas: [] },
    { id: 305, provider: 'anthropic', label: 'Claude', billing_tier: 'paid', suspended: true, machines: [{ machine: 'desk', tools: ['claude-code'], state: 'confirmed' }], quotas: [] },
  ];

  const dom = installFakeDom(async (url) => {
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
  });

  try {
    const host = new dom.FakeNode('div');
    host.id = 'forfaits';
    dom.body.appendChild(host);

    const { refreshPlans } = await import('../../../web/js/plans/plans.js');
    setAppLanguage('en');
    await refreshPlans();

    // Group order: GLM (measured), Grok (unmeasured), Backup sep + OpenRouter, Manual sep + Codex, Claude (suspended).
    const cardIds = host.querySelectorAll('.pl-card').map((c) => c.dataset.provider);
    assert.deepEqual(cardIds, ['zai:301', 'xai:302', 'openrouter:303', 'openai:304', 'anthropic:305']);
    const tags = host.querySelectorAll('.pl-group-tag').map((t) => t.textContent);
    assert.deepEqual(tags, ['Backup', 'Manual']);

    // Unmeasured card has no gauge bar and no direct /subscriptions link on the card itself.
    const unmCard = host.querySelector('[data-provider="xai:302"]');
    assert.equal(unmCard.querySelector('.pl-gauge-long'), null);
    assert.equal(unmCard.querySelector('a[href="/subscriptions"]'), null);

    // Every card kind opens the same detail popover with a link to /subscriptions.
    for (const key of ['zai:301', 'xai:302', 'anthropic:305']) {
      host.querySelector(`[data-provider="${key}"]`).click();
      await new Promise((r) => setTimeout(r, 10));
      const pop = host.querySelector('.pl-pop');
      assert.ok(pop, `popover opens for ${key}`);
      const link = pop.querySelector('.pl-pop-open');
      assert.ok(link && link.getAttribute('href') === '/subscriptions', `popover for ${key} links to /subscriptions`);
    }
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});

// -- the words ----------------------------------------------------------------------------

test('the new keys read in FR and EN, each in its own language', () => {
  for (const k of ['machines.quota_unmeasured', 'machines.quota_unmeasured_tip',
    'forfaits.unmeasured_tip']) {
    assert.ok(DICT.fr[k], `missing FR key: ${k}`);
    assert.ok(DICT.en[k], `missing EN key: ${k}`);
    assert.notEqual(DICT.fr[k], DICT.en[k], `FR and EN alike: ${k}`);
    assert.doesNotMatch(DICT.fr[k] + DICT.en[k], /\{[a-z_]+\}/, `no variable to interpolate: ${k}`);
  }
  assert.equal(translate('fr', 'machines.quota_unmeasured'), 'Quota non mesuré');
  assert.equal(translate('en', 'machines.quota_unmeasured'), 'Quota not measured');
});
