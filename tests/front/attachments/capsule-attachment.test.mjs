import test, { afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { tokenPath, attachmentPath } from '../../../web/js/attachments/attachments-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

const root = new URL('../../../web/', import.meta.url);

class FakeNode {
  constructor(tag) {
    this.tagName = String(tag).toUpperCase();
    this.children = [];
    this.parentNode = null;
    this.attributes = {};
    this.dataset = {};
    this.style = {};
    this.hidden = false;
    this.className = '';
    this.textContent = '';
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
    };
  }

  appendChild(child) {
    if (child && child.tagName === '#DOCUMENT-FRAGMENT') {
      for (const grand of child.children) this.appendChild(grand);
      child.children = [];
      return child;
    }
    if (child) {
      child.parentNode = this;
      this.children.push(child);
    }
    return child;
  }

  insertBefore(child, ref) {
    if (!ref) return this.appendChild(child);
    const idx = this.children.indexOf(ref);
    if (idx === -1) return this.appendChild(child);
    child.parentNode = this;
    this.children.splice(idx, 0, child);
    return child;
  }

  setAttribute(k, v) {
    this.attributes[k] = String(v);
    if (k.startsWith('data-')) {
      const camel = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
      this.dataset[camel] = String(v);
    }
  }

  getAttribute(k) { return this.attributes[k] ?? null; }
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
}

function findAll(rootNode, pred, out = []) {
  if (!rootNode) return out;
  if (pred(rootNode)) out.push(rootNode);
  for (const child of rootNode.children || []) findAll(child, pred, out);
  return out;
}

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
    location: globalThis.location,
    history: globalThis.history,
    matchMedia: globalThis.matchMedia,
    getComputedStyle: globalThis.getComputedStyle,
    CustomEvent: globalThis.CustomEvent,
  };

  const eventTarget = new FakeNode('window');
  globalThis.window = globalThis;
  globalThis.innerWidth = 1280;
  globalThis.Node = FakeNode;
  globalThis.CustomEvent = class CustomEvent {
    constructor(type, opts) {
      this.type = type;
      Object.assign(this, opts);
    }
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
  globalThis.location = { hash: '', pathname: '/threads/42', href: 'http://odea.test/threads/42' };
  globalThis.history = { replaceState() {}, pushState() {} };
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {}, addListener() {} });
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
  globalThis.document = {
    head: new FakeNode('head'),
    body: new FakeNode('body'),
    documentElement: new FakeNode('html'),
    createElement: (tag) => new FakeNode(tag),
    createElementNS: (_ns, tag) => new FakeNode(tag),
    createTextNode: (v) => {
      const t = new FakeNode('#text');
      t.textContent = String(v);
      return t;
    },
    createDocumentFragment: () => new FakeNode('#document-fragment'),
    querySelector: () => null,
    querySelectorAll: () => [],
    addEventListener: (t, fn) => eventTarget.addEventListener(t, fn),
    removeEventListener: (t, fn) => eventTarget.removeEventListener(t, fn),
    dispatchEvent: (ev) => globalThis.dispatchEvent(ev),
  };

  return () => {
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  };
}

afterEach(() => setAppLanguage('fr'));

test('non-image attachment capsule opens via signed attachment token URL', async (t) => {
  t.after(installFakeDom());

  const fetchCalls = [];
  const openedUrls = [];
  globalThis.fetch = async (url, init = {}) => {
    fetchCalls.push({ method: init.method || 'GET', url: String(url) });
    return {
      ok: true,
      status: 200,
      headers: { get: () => 'application/json' },
      json: async () => ({ token: 'tok+123' }),
      text: async () => JSON.stringify({ token: 'tok+123' }),
    };
  };
  globalThis.window.open = (...args) => { openedUrls.push(args); };

  const { createMessageCardRenderer } = await import('../../../web/js/messages/messages-card.ts');
  setAppLanguage('en');
  const { messageEl } = createMessageCardRenderer({
    getMsgsById: () => new Map(),
    summaryFlipStore: { isExpanded: () => false, setExpanded: () => {} },
    renderText: (s) => s,
    refNodes: (s) => s,
    renderLazyBlocks: () => {},
    pillEl: () => new FakeNode('div'),
    actions: {
      viewHidden: () => false,
      hiddenLine: () => new FakeNode('div'),
      hiddenHead: () => new FakeNode('div'),
      menuMessage: () => ({ bouton: null, panneau: null }),
      deleteControl: () => ({ bouton: null, panneau: null }),
      replyable: () => false,
      quickReplyButton: () => new FakeNode('button'),
      messageText: (m) => m.content || '',
    },
  });

  const el = messageEl({
    id: 99,
    thread_id: 42,
    kind: 'message',
    author: { agent_type: 'claude', name: 'odea-claude' },
    content: '',
    created_at: '2026-01-01T00:00:00Z',
    files: [{ id: 7, name: 'report.pdf', type: 'application/pdf', size: 1024 }],
  });

  const btn = findAll(el, (n) => n.classList.contains('msg-capsule-btn'))[0];
  assert.ok(btn, 'standalone non-image attachment must render a capsule button');
  const onClick = btn.onclick || (btn.listeners.click && btn.listeners.click[0]);
  assert.equal(typeof onClick, 'function');

  await onClick({ stopPropagation() {} });

  assert.deepEqual(fetchCalls, [{ method: 'GET', url: tokenPath(42, 7) }]);
  assert.deepEqual(openedUrls, [[`${attachmentPath(42, 7)}?token=tok%2B123`, '_blank', 'noopener']]);
});

test('service worker RESERVED prefixes cover guest, gateway, and operational probes', () => {
  const swSrc = readFileSync(fileURLToPath(new URL('pwa/sw.js', root)), 'utf8');
  const match = swSrc.match(/const\s+RESERVED\s*=\s*\[([^\]]+)\]/);
  assert.ok(match, 'RESERVED array must be defined in sw.js');
  const entries = [...match[1].matchAll(/'([^']+)'/g)].map((m) => m[1]);
  for (const prefix of ['/guest', '/passerelle', '/gateway', '/healthz', '/readyz', '/metrics']) {
    assert.ok(entries.includes(prefix), `sw.js RESERVED must include ${prefix}`);
  }
});
