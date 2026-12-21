// Fast unit test: clicking a project space pill (setContextTags) refreshes the header
// spaces selector without a double GET or page reload, hiding an emptied default space.
// COMMAND: node --test tests/front/projects/set-context-tags-spaces-sync.test.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import { spaceChoices } from '../../../web/js/core/context-filter-pure.js';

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

  get firstChild() { return this.children[0] || null; }

  removeChild(child) {
    const idx = this.children.indexOf(child);
    if (idx !== -1) {
      this.children.splice(idx, 1);
      child.parentNode = null;
    }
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
  focus() {}
}

function findAll(root, pred, out = []) {
  if (!root) return out;
  if (pred(root)) out.push(root);
  for (const child of root.children || []) findAll(child, pred, out);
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
    CustomEvent: globalThis.CustomEvent,
    location: globalThis.location,
    history: globalThis.history,
    matchMedia: globalThis.matchMedia,
    getComputedStyle: globalThis.getComputedStyle,
  };

  const elementsById = new Map();
  for (const id of ['view-depots', 'context-filter', 'context-filter-btn', 'context-filter-pop']) {
    const node = new FakeNode('div');
    node.id = id;
    elementsById.set(id, node);
  }
  const eventTarget = new FakeNode('window');

  globalThis.window = globalThis;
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
  globalThis.location = { hash: '', pathname: '/projects', href: 'http://odea.test/projects' };
  globalThis.history = { replaceState() {}, pushState() {} };
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {}, addListener() {} });
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
  globalThis.document = {
    head: new FakeNode('head'),
    documentElement: new FakeNode('html'),
    createElement: (tag) => new FakeNode(tag),
    createElementNS: (_ns, tag) => new FakeNode(tag),
    createTextNode: (v) => {
      const t = new FakeNode('#text');
      t.textContent = String(v);
      return t;
    },
    createDocumentFragment: () => new FakeNode('#document-fragment'),
    querySelector: (sel) => {
      if (sel && sel.startsWith('#')) return elementsById.get(sel.slice(1)) || null;
      return null;
    },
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

test('setContextTags refreshes header spaces once and hides an emptied default space', async (t) => {
  const { elementsById, restore } = installFakeDom();
  t.after(restore);

  let spacesOnServer = [
    { key: 'default', label: 'Défaut', is_default: true, project_count: 1 },
    { key: 'work', label: 'Pro', is_default: false, project_count: 2 },
  ];
  const calls = [];
  const jsonRes = (body) => ({
    ok: true,
    status: 200,
    headers: { get: () => 'application/json' },
    json: async () => body,
    text: async () => JSON.stringify(body),
  });

  globalThis.fetch = async (url, init = {}) => {
    const method = (init && init.method) || 'GET';
    const path = String(url);
    calls.push(`${method} ${path}`);

    if (method === 'GET' && path.startsWith('/api/v3/ui/spaces')) {
      return jsonRes({ items: spacesOnServer });
    }
    if (method === 'GET' && path.startsWith('/api/v3/ui/projects')) {
      return jsonRes({
        items: [{
          id: 1,
          display_name: 'pro/demo',
          status: 'active',
          current_version: 1,
          spaces: ['default'],
          all_spaces: false,
          sheet: { title: 'Demo', mission: 'Demo project' },
        }],
        summary: { total: 1, to_review: 0, stale: 0 },
        forge_aliases: [],
      });
    }
    if (method === 'GET' && path === '/api/v3/machines') {
      return jsonRes({ machines: [] });
    }
    if (method === 'PUT' && path === '/api/v3/ui/projects/1/spaces') {
      spacesOnServer = [
        { key: 'default', label: 'Défaut', is_default: true, project_count: 0 },
        { key: 'work', label: 'Pro', is_default: false, project_count: 3 },
      ];
      return jsonRes({ id: 1, spaces: ['work'], all_spaces: false });
    }
    throw new Error(`Unexpected fetch: ${method} ${path}`);
  };

  const cf = await import('../../../web/js/core/context-filter.js');
  const repos = await import('../../../web/js/projects/repositories.js');

  cf.startContextFilter();
  await cf.refreshSpaces();
  await repos.loadRepositories();

  // Before the click, the default space has project_count 1 and is visible in the selector.
  assert.deepEqual(
    spaceChoices(cf.currentContextFilter(), cf.currentSpaces(), 'fr').map((c) => c.mode),
    ['all', 'default', 'work'],
  );

  // Open the header popover to verify live DOM re-render on refreshSpaces().
  const cfPop = elementsById.get('context-filter-pop');
  cfPop.hidden = false;

  const viewDepots = elementsById.get('view-depots');
  const workBtn = findAll(viewDepots, (n) => n.attributes['data-space-key'] === 'work')[0];
  assert.ok(workBtn, 'work space pill must be rendered on the project card');

  calls.length = 0;
  const onClick = workBtn.onclick || (workBtn.listeners.click && workBtn.listeners.click[0]);
  assert.equal(typeof onClick, 'function', 'work space pill must have a click handler');
  onClick({ stopPropagation() {} });
  await new Promise((r) => setTimeout(r, 0));

  // Exactly one PUT followed by one GET /api/v3/ui/spaces (no double call).
  assert.deepEqual(calls, [
    'PUT /api/v3/ui/projects/1/spaces',
    'GET /api/v3/ui/spaces?context=all',
  ]);

  // The emptied default space is immediately hidden from the header selector.
  assert.deepEqual(
    spaceChoices(cf.currentContextFilter(), cf.currentSpaces(), 'fr').map((c) => c.mode),
    ['all', 'work'],
  );
  const renderedModes = findAll(cfPop, (n) => n.classList.contains('cf-opt')).map((n) => n.attributes['data-mode']);
  assert.deepEqual(renderedModes, ['all', 'work']);
});
