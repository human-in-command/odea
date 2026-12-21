// Wave 3b: the unused "Default" space is hidden, and project spaces are visually
// separated from ZDR/compliance marks on the Projects screen.
// COMMAND: node --test tests/front/projects/projects-spaces-zdr.test.mjs
import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  visibleSpaces,
  spacePills,
  spaceChoices,
  nextProjectSpaces,
} from '../../../web/js/core/context-filter-pure.js';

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
  globalThis.location = { hash: '', pathname: '/projects', href: 'http://odea.test/projects' };
  globalThis.history = { replaceState() {}, pushState() {} };
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {}, addListener() {} });
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
  globalThis.document = {
    head: new FakeNode('head'),
    documentElement: new FakeNode('html'),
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

const UNUSED_DEFAULT_SPACES = [
  { key: 'default', label: 'Default', is_default: true, project_count: 0 },
  { key: 'work', label: 'Pro', is_default: false, project_count: 5 },
  { key: 'personal', label: 'Perso', is_default: false, project_count: 2 },
];

const USED_DEFAULT_SPACES = [
  { key: 'default', label: 'Default', is_default: true, project_count: 1 },
  { key: 'work', label: 'Pro', is_default: false, project_count: 5 },
];

const NO_COUNT_SPACES = [
  { key: 'default', label: 'Default', is_default: true },
  { key: 'work', label: 'Pro', is_default: false },
];

const ONLY_DEFAULT_SPACES = [
  { key: 'default', label: 'Default', is_default: true, project_count: 0 },
];

const keysOf = (spaces) => spaces.map((s) => s.key);

test('visibleSpaces hides the unused default space when another space exists', () => {
  assert.deepEqual(keysOf(visibleSpaces(UNUSED_DEFAULT_SPACES)), ['work', 'personal']);
  // A non-default space with no project is never hidden: only the default is.
  const withEmptyOther = [
    { key: 'default', label: 'Default', is_default: true, project_count: 0 },
    { key: 'labo', label: 'Labo', is_default: false, project_count: 0 },
  ];
  assert.deepEqual(keysOf(visibleSpaces(withEmptyOther)), ['labo']);
});

test('visibleSpaces keeps the default when it carries a project or is kept explicitly', () => {
  assert.deepEqual(keysOf(visibleSpaces(USED_DEFAULT_SPACES)), ['default', 'work']);
  assert.deepEqual(
    keysOf(visibleSpaces(UNUSED_DEFAULT_SPACES, ['default'])),
    ['default', 'work', 'personal'],
  );
});

test('visibleSpaces never reads a missing project_count as unused, and never hides the only space', () => {
  assert.deepEqual(keysOf(visibleSpaces(NO_COUNT_SPACES)), ['default', 'work']);
  assert.deepEqual(keysOf(visibleSpaces(ONLY_DEFAULT_SPACES)), ['default']);
  assert.deepEqual(visibleSpaces(null), []);
  assert.deepEqual(visibleSpaces(undefined), []);
  assert.deepEqual(visibleSpaces([]), []);
});

test('spacePills hides the unused default unless the project carries it', () => {
  const pills = spacePills([], false, UNUSED_DEFAULT_SPACES, 'en');
  assert.deepEqual(pills.map((p) => p.key), ['work', 'personal', 'all']);
  assert.equal(pills.find((p) => p.isAll).label, 'All');

  const attached = spacePills(['default'], false, UNUSED_DEFAULT_SPACES, 'en');
  assert.deepEqual(attached.map((p) => p.key), ['default', 'work', 'personal', 'all']);
  assert.equal(attached.find((p) => p.key === 'default').on, true);

  const usedDefault = spacePills([], false, USED_DEFAULT_SPACES, 'en');
  assert.deepEqual(usedDefault.map((p) => p.key), ['default', 'work', 'all']);
});

test('spaceChoices hides the unused default from the header menu unless it is the active mode', () => {
  const all = spaceChoices({ mode: 'all' }, UNUSED_DEFAULT_SPACES, 'en');
  assert.deepEqual(all.map((c) => c.mode), ['all', 'work', 'personal']);
  assert.equal(all[0].on, true);

  const active = spaceChoices({ mode: 'default' }, UNUSED_DEFAULT_SPACES, 'en');
  assert.deepEqual(active.map((c) => c.mode), ['all', 'default', 'work', 'personal']);
  assert.equal(active.find((c) => c.mode === 'default').on, true);
  assert.equal(active[0].on, false);

  const used = spaceChoices({ mode: 'all' }, USED_DEFAULT_SPACES, 'en');
  assert.deepEqual(used.map((c) => c.mode), ['all', 'default', 'work']);
});

test('nextProjectSpaces falls back to the first visible non-default space when "All" is turned off', () => {
  // Unused default: the first visible non-default space takes its place.
  assert.deepEqual(nextProjectSpaces([], true, 'all', UNUSED_DEFAULT_SPACES), {
    spaces: ['work'],
    all_spaces: false,
  });
  // Used default (project_count 1): the historical behavior is preserved.
  assert.deepEqual(nextProjectSpaces([], true, 'all', USED_DEFAULT_SPACES), {
    spaces: ['default'],
    all_spaces: false,
  });
  // Missing count is never read as unused.
  assert.deepEqual(nextProjectSpaces([], true, 'all', NO_COUNT_SPACES), {
    spaces: ['default'],
    all_spaces: false,
  });
  // The default is the only space: it stays, nothing is hidden.
  assert.deepEqual(nextProjectSpaces([], true, 'all', ONLY_DEFAULT_SPACES), {
    spaces: ['default'],
    all_spaces: false,
  });
  // The other transitions are unchanged.
  assert.deepEqual(nextProjectSpaces(['work'], false, 'all', UNUSED_DEFAULT_SPACES), {
    spaces: [],
    all_spaces: true,
  });
  assert.deepEqual(nextProjectSpaces([], true, 'work', UNUSED_DEFAULT_SPACES), {
    spaces: ['work'],
    all_spaces: false,
  });
});

test('the Projects controls render spaces and compliance as two separate aria groups', async (t) => {
  const { elementsById, restore } = installFakeDom();
  t.after(restore);

  const jsonRes = (body) => ({
    ok: true,
    status: 200,
    headers: { get: () => 'application/json' },
    json: async () => body,
    text: async () => JSON.stringify(body),
  });

  globalThis.fetch = async (url) => {
    const path = String(url);
    if (path.startsWith('/api/v3/ui/spaces')) {
      return jsonRes({
        items: [
          { key: 'work', label: 'Pro', is_default: false, project_count: 1 },
          { key: 'personal', label: 'Perso', is_default: false, project_count: 0 },
        ],
      });
    }
    if (path.startsWith('/api/v3/ui/projects')) {
      return jsonRes({
        items: [{
          id: 1,
          display_name: 'pro/demo',
          status: 'active',
          current_version: 1,
          spaces: ['work'],
          all_spaces: false,
          client_zdr: true,
          no_supervised: false,
          sheet: { title: 'Demo', mission: 'Demo project' },
        }],
        summary: { total: 1, to_review: 0, stale: 0 },
        forge_aliases: [],
      });
    }
    if (path === '/api/v3/machines') return jsonRes({ machines: [] });
    throw new Error(`Unexpected fetch: ${path}`);
  };

  const cf = await import('../../../web/js/core/context-filter.js');
  const repos = await import('../../../web/js/projects/repositories.js');

  cf.startContextFilter();
  await cf.refreshSpaces();
  await repos.loadRepositories();

  const viewDepots = elementsById.get('view-depots');
  const controls = findAll(viewDepots, (n) => n.classList.contains('rp-card-controls'))[0];
  assert.ok(controls, 'card controls container must be rendered');

  const spacesGroup = findAll(controls, (n) => n.classList.contains('rp-ctx-tags'))[0];
  const policyGroup = findAll(controls, (n) => n.classList.contains('rp-policy-tags'))[0];
  assert.ok(spacesGroup, 'spaces group must be rendered');
  assert.ok(policyGroup, 'compliance policy group must be rendered');

  assert.equal(spacesGroup.getAttribute('role'), 'group');
  assert.equal(policyGroup.getAttribute('role'), 'group');
  assert.ok(spacesGroup.getAttribute('aria-label'));
  assert.ok(policyGroup.getAttribute('aria-label'));
  assert.notEqual(spacesGroup.getAttribute('aria-label'), policyGroup.getAttribute('aria-label'));

  const childIdx = (p, c) => p.children.indexOf(c);
  assert.ok(childIdx(controls, spacesGroup) < childIdx(controls, policyGroup), 'spaces group precedes policy group');

  assert.ok(findAll(spacesGroup, (n) => n.classList.contains('rp-ctx-pill')).length > 0);
  assert.equal(findAll(spacesGroup, (n) => n.classList.contains('rp-policy-pill')).length, 0);
  assert.ok(findAll(policyGroup, (n) => n.classList.contains('rp-policy-pill')).length >= 1);
  assert.equal(findAll(policyGroup, (n) => n.classList.contains('rp-ctx-pill')).length, 0);
});
