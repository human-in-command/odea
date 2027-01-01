
import assert from 'node:assert/strict';
import { test as nodeTest } from 'node:test';
import { fileURLToPath } from 'node:url';

import { isLocalAccount, shownAccounts } from '../../../web/js/machines/machines-pure.ts';
import { formatAgentAddress } from '../../../web/js/participants/agent-address-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));

const test = (name, body) => nodeTest(name, async (t) => {
  setAppLanguage('en');
  try { await body(t); } finally { setAppLanguage('fr'); }
});

test('isLocalAccount and shownAccounts keep local provider accounts visible', () => {
  const local = { id: 1, provider: 'local-llm', type: 'local', billing_tier: 'local', filling_known: false, machines: [], quotas: [] };
  const paid = { id: 2, provider: 'anthropic', type: 'subscription', billing_tier: 'paid', filling_known: true, machines: [], quotas: [{ window: '5h', utilization: 20 }] };
  const ghost = { id: 3, provider: 'xai', type: 'subscription', billing_tier: 'paid', filling_known: false, machines: [], quotas: [] };
  assert.equal(isLocalAccount(local), true);
  assert.equal(isLocalAccount(paid), false);
  assert.deepEqual(shownAccounts([paid, local, ghost]).map((c) => c.id), [2, 1]);
});


test('formatAgentAddress formats tool and subscription cleanly for 3D Network view', () => {
  const opts = { includeMachine: false, includeModel: false, includeId: false };
  assert.equal(formatAgentAddress({ agent_type: 'claude-code', model: 'claude-opus-5-5' }, opts), 'Claude Code · Claude');
  assert.equal(formatAgentAddress({ agent_type: 'opencode', provider: 'openrouter', model: 'openrouter/free' }, opts), 'OpenCode · OpenRouter');
  assert.equal(formatAgentAddress({ agent_type: 'opencode', provider: 'opencode', account_label: 'OpenCode Zen' }, opts), 'OpenCode · OpenCode Zen');
  assert.equal(formatAgentAddress({ agent_type: 'opencode', provider: 'local', account_label: 'Local GPU' }, opts), 'OpenCode · Local GPU');
  assert.equal(formatAgentAddress({ agent_type: 'opencode', provider: 'requesty', account_label: 'Requesty' }, opts), 'OpenCode · Requesty');
  assert.equal(formatAgentAddress({ agent_type: 'opencode', provider: 'kilo', account_label: 'Kilo Gateway' }, opts), 'OpenCode · Kilo Gateway');
  assert.equal(formatAgentAddress({ agent_type: 'zcode', model: 'glm-5.3' }, opts), 'ZCode · GLM');
  assert.equal(formatAgentAddress({ agent_type: 'cursor-agent', model: 'claude-sonnet-5-5' }, opts), 'Cursor');
  assert.equal(formatAgentAddress(null, opts), '');
});

test('subscriptions-drawer and network-panels wire #466 controls, errorBox, and formatAgentAddress', async () => {
  class FakeNode {
    constructor() {
      this.children = [];
      this.parentNode = null;
      this._text = '';
    }
    get textContent() {
      return this.nodeType === 3 ? this._text : this._text + this.children.map((c) => c.textContent).join('');
    }
    set textContent(v) {
      this._text = String(v);
      this.children = [];
    }
    appendChild(c) {
      c.parentNode = this;
      this.children.push(c);
      return c;
    }
    append(...nodes) {
      for (const n of nodes) if (n != null) this.appendChild(typeof n === 'string' ? makeText(n) : n);
    }
    replaceChildren(...nodes) {
      this.children = [];
      this.append(...nodes);
    }
  }
  const makeText = (t) => Object.assign(new FakeNode(), { nodeType: 3, _text: String(t) });
  const walk = (node, pred, out = []) => {
    if (!node || node.nodeType !== 1) return out;
    if (pred(node)) out.push(node);
    for (const ch of node.children) walk(ch, pred, out);
    return out;
  };
  const makeEl = (tag) => {
    const el = new FakeNode();
    el.nodeType = 1;
    el.tagName = tag.toUpperCase();
    el.attrs = {};
    el.className = '';
    el.id = '';
    el.value = '';
    el.disabled = false;
    el.style = { setProperty: () => {} };
    el.listeners = {};
    el.dataset = new Proxy({}, {
      set(t, k, v) {
        t[k] = String(v);
        el.attrs[`data-${String(k).replace(/[A-Z]/g, (m) => `-${m.toLowerCase()}`)}`] = String(v);
        return true;
      },
    });
    el.setAttribute = (k, v) => { el.attrs[k] = String(v); if (k === 'id') el.id = String(v); };
    el.getAttribute = (k) => (k in el.attrs ? el.attrs[k] : null);
    el.hasAttribute = (k) => k in el.attrs;
    el.addEventListener = (ev, fn) => { (el.listeners[ev] ||= []).push(fn); };
    el.dispatchEvent = async (ev) => {
      for (const fn of el.listeners[ev.type] || []) await fn(ev);
    };
    el.classList = {
      add: (...c) => { el.className = [el.className, ...c].filter(Boolean).join(' '); },
      contains: (c) => el.className.split(/\s+/).includes(c),
    };
    return el;
  };

  const sessSub = makeEl('div');
  const sessList = makeEl('div');
  const elements = { '#ov-sess-sub': sessSub, '#ov-sess-list': sessList };
  const calls = [];
  let failNext = false;

  const GLOBAL_KEYS = ['document', 'window', 'Node', 'localStorage', 'fetch', 'addEventListener', 'dispatchEvent', 'getComputedStyle'];
  const saved = new Map(GLOBAL_KEYS.map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]));
  globalThis.document = {
    documentElement: makeEl('html'),
    createElement: (t) => makeEl(t),
    createElementNS: (_ns, t) => makeEl(t),
    createTextNode: makeText,
    querySelector: (sel) => elements[sel] || null,
    querySelectorAll: () => [],
    body: makeEl('body'),
  };
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
  globalThis.window = {
    addEventListener: () => {},
    dispatchEvent: () => {},
    matchMedia: () => ({ matches: false, addEventListener: () => {} }),
  };
  globalThis.addEventListener = () => {};
  globalThis.dispatchEvent = () => {};
  globalThis.Node = FakeNode;
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  globalThis.fetch = async (url, init) => {
    calls.push({ url: String(url), method: init?.method || 'GET', body: init?.body ? JSON.parse(init.body) : null });
    if (failNext) {
      failNext = false;
      return { ok: false, status: 409, headers: { get: () => 'application/json' }, json: async () => ({ error: 'conflict' }) };
    }
    return { ok: true, status: 200, headers: { get: () => 'application/json' }, json: async () => ({ ok: true }) };
  };

  try {
    const { localStatusBlock, renderAccountDrawer } = await import(STATIC + 'js/subscriptions/subscriptions-drawer.ts');
    const { renderOvSessions } = await import(STATIC + 'js/network/network-panels.ts');

    const localAcc = { id: 9, provider: 'local-llm', provider_label: 'Local', label: 'GPU', type: 'local', billing_tier: 'local',
      manual_only: true, filling_known: false, local_status: { state: 'ready', slots_used: 1, slots_total: 2 }, machines: [], quotas: [] };
    const statusEl = localStatusBlock(localAcc);
    assert.ok(statusEl && statusEl.classList.contains('cp-local'), 'localStatusBlock renders .cp-local');

    const drawer = renderAccountDrawer({ account: localAcc, all: [localAcc], view: { accounts: [] }, onClose: () => {}, onReload: async () => {} });
    const toolSel = walk(drawer, (n) => n.tagName === 'SELECT' && n.classList.contains('cp-tool-sel'))[0];
    assert.ok(toolSel, 'preferred-tool selector rendered');
    toolSel.value = 'opencode';
    await toolSel.dispatchEvent({ type: 'change' });
    assert.ok(calls.some((c) => c.url.endsWith('/api/v3/ui/tool-accounts/9/preferred-tool')));

    failNext = true;
    toolSel.value = 'codex';
    await toolSel.dispatchEvent({ type: 'change' });
    assert.ok(walk(drawer, (n) => n.classList.contains('error-line')).length > 0, 'errorBox(e) renders on API error');

    const freeAcc = { id: 10, provider: 'anthropic', provider_label: 'Anthropic', label: 'free', type: 'subscription',
      billing_tier: 'free', mode: 'manual', machines: [], quotas: [] };
    const freeDrawer = renderAccountDrawer({ account: freeAcc, all: [freeAcc], view: { accounts: [] }, onClose: () => {}, onReload: async () => {} });
    const autoBtn = walk(freeDrawer, (n) => n.tagName === 'BUTTON' && n.attrs['data-mode'] === 'auto')[0];
    assert.ok(autoBtn, 'auto arbitration button rendered');
    await autoBtn.dispatchEvent({ type: 'click' });
    assert.ok(calls.some((c) => c.url.endsWith('/api/v3/ui/tool-accounts/10/mode')));

    const termsOf = (node) => walk(node, (n) => n.classList.contains('sp-dr-terms'));
    assert.equal(termsOf(freeDrawer).length + termsOf(drawer).length, 0, 'only an API key has the two choices');
    const keyAcc = { id: 11, provider: 'anthropic', provider_label: 'Anthropic', label: 'Alice', type: 'api',
      unused_credit: 'lost', at_zero: null, machines: [], quotas: [] };
    const keyDrawer = renderAccountDrawer({ account: keyAcc, all: [keyAcc], view: { accounts: [] }, onClose: () => {}, onReload: async () => {} });
    const notesOf = (node) => walk(termsOf(node)[0], (n) => n.attrs.role === 'note' && !('data-credit' in n.attrs));
    assert.equal(notesOf(keyDrawer).length, 0);
    const bills = walk(termsOf(keyDrawer)[0], (n) => n.tagName === 'BUTTON' && n.attrs['data-value'] === 'bills')[0];
    const clicked = bills.dispatchEvent({ type: 'click' });
    assert.ok(walk(termsOf(keyDrawer)[0], (n) => n.tagName === 'BUTTON').every((n) => n.disabled), 'both rows wait for the save');
    await clicked;
    const sent = calls.find((c) => c.url.endsWith('/api/v3/ui/tool-accounts/11/key-terms'));
    assert.deepEqual(sent?.body, { unused_credit: 'lost', at_zero: 'bills' });
    const billing = { ...keyAcc, at_zero: 'bills' };
    const billingDrawer = renderAccountDrawer({ account: billing, all: [billing], view: { accounts: [] }, onClose: () => {}, onReload: async () => {} });
    assert.equal(notesOf(billingDrawer).length, 1, 'the sheet says why the key is not picked');

    const inputsOf = (node) => walk(termsOf(node)[0], (n) => n.tagName === 'INPUT');
    assert.equal(inputsOf(keyDrawer).length, 2, 'a lost credit has an amount and a date');
    const keptAcc = { ...keyAcc, unused_credit: 'kept' };
    const keptDrawer = renderAccountDrawer({ account: keptAcc, all: [keptAcc], view: { accounts: [] }, onClose: () => {}, onReload: async () => {} });
    assert.equal(inputsOf(keptDrawer).length, 0);
    const stated = { ...keyAcc, id: 12, credit_per_month_usd: 100, credit_renews_on: '2027-02-01', credit_used_percent: 42 };
    const statedDrawer = renderAccountDrawer({ account: stated, all: [stated], view: { accounts: [] }, onClose: () => {}, onReload: async () => {} });
    const [amount, date] = inputsOf(statedDrawer);
    assert.equal(amount.attrs.min, '0.01', 'the browser refuses 0, which would not erase');
    amount.value = '';
    date.value = '2027-02-01';
    await walk(termsOf(statedDrawer)[0], (n) => n.tagName === 'FORM')[0].dispatchEvent({ type: 'submit', preventDefault: () => {} });
    assert.deepEqual(calls.find((c) => c.url.endsWith('/api/v3/ui/tool-accounts/12/key-terms'))?.body,
      { unused_credit: 'lost', at_zero: null, credit_per_month_usd: null });

    renderOvSessions({
      humans: [],
      sessions: [{ session_id: 42, code: 's42', agent_type: 'claude-code', model: 'claude-opus-5-5',
        state: 'listening', messages: 3, threads: [], created_at: '2026-12-20T10:00:00Z' }],
    }, {
      periodLabel: () => '24h',
      getShowTerminated: () => true,
      terminatedFilter: () => null,
      openOvSessionSheet: () => {},
      hlSession: () => {},
      relayedText: () => '',
      recentsText: () => '',
      recentsMark: () => null,
    });
    const rows = walk(sessList, (n) => n.classList.contains('ov-srow'));
    assert.equal(rows.length, 1);
    assert.match(rows[0].attrs.title || '', /Claude Code · Claude/);
    await new Promise((r) => setTimeout(r, 20));
  } finally {
    for (const [k, d] of saved) {
      if (d) Object.defineProperty(globalThis, k, d);
      else delete globalThis[k];
    }
  }
});
