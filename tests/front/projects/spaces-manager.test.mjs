// Tests for user-defined spaces selector, inline manager, and project pills.
// COMMAND: node --test tests/front/projects/spaces-manager.test.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import {
  STORAGE_KEY,
  SPACE_ALL,
  loadFilter,
  normalizeFilter,
  reconcileFilter,
  spaceChoices,
  spacePills,
  nextProjectSpaces,
  projectSpaceLabel,
  withContextParam,
} from '../../../web/js/core/context-filter-pure.js';
import { tp } from '../../../web/js/i18n/i18n-pure.js';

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
    this.value = '';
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

const sharedEventTarget = new FakeNode('window');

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
    confirm: globalThis.confirm,
  };
  const elementsById = new Map();
  for (const id of ['view-depots', 'context-filter', 'context-filter-btn', 'context-filter-pop']) {
    const node = new FakeNode('div');
    node.id = id;
    elementsById.set(id, node);
  }
  const eventTarget = sharedEventTarget;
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
  globalThis.confirm = () => { throw new Error('window.confirm must not be called'); };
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

const jsonRes = (body, status = 200) => ({
  ok: status >= 200 && status < 300,
  status,
  headers: { get: () => 'application/json' },
  json: async () => body,
  text: async () => JSON.stringify(body),
});

const tick = () => new Promise((r) => setTimeout(r, 0));
const click = (el) => {
  const fn = el && (el.onclick || (el.listeners.click && el.listeners.click[0]));
  assert.equal(typeof fn, 'function', 'element must have a click handler');
  return fn({ stopPropagation() {}, preventDefault() {} });
};

const SPACES = [
  { key: 'default', label: 'Défaut', is_default: true, project_count: 1 },
  { key: 'clients-pro', label: 'Clients Pro', is_default: false, project_count: 2 },
  { key: 'labo', label: 'Labo', is_default: false, project_count: 0 },
];

test('v1 localStorage {work, personal} migrates cleanly to v2 {mode} and falls back when space is absent', () => {
  const mkStorage = (obj) => ({
    getItem: (k) => (k === STORAGE_KEY ? JSON.stringify(obj) : null),
  });
  const workFilter = loadFilter(mkStorage({ work: true, personal: false }));
  assert.deepEqual(workFilter, { mode: 'work' });
  // When user has no "work" space on server, reconcileFilter falls back to 'all' (never triggers 422).
  assert.deepEqual(reconcileFilter(workFilter, SPACES), {
    changed: true,
    filter: { mode: SPACE_ALL },
  });
  assert.deepEqual(normalizeFilter({ work: true, personal: true }), { mode: SPACE_ALL });
  assert.deepEqual(normalizeFilter({ work: false, personal: true }), { mode: 'personal' });
});

test('header selector builds dynamic menu and transmits space key in context param', () => {
  const choices = spaceChoices({ mode: 'clients-pro' }, SPACES, 'fr');
  assert.deepEqual(choices, [
    { mode: 'all', label: 'Tous', on: false },
    { mode: 'default', label: 'Défaut', on: false },
    { mode: 'clients-pro', label: 'Clients Pro', on: true },
    { mode: 'labo', label: 'Labo', on: false },
  ]);
  assert.equal(withContextParam('/api/v3/ui/projects', { mode: 'clients-pro' }), '/api/v3/ui/projects?context=clients-pro');
  assert.equal(withContextParam('/api/v3/ui/projects', { mode: 'all' }), '/api/v3/ui/projects');
});

test('project pills support multi-space union, All toggle, and resolved badge labels', () => {
  const pillsAll = spacePills([], true, SPACES, 'fr');
  assert.equal(pillsAll.find((p) => p.isAll).on, true);
  assert.equal(pillsAll.filter((p) => !p.isAll).every((p) => !p.on), true);

  // Turning All off falls back to default space.
  assert.deepEqual(nextProjectSpaces([], true, 'all', SPACES), {
    spaces: ['default'],
    all_spaces: false,
  });
  // Clicking a specific space while All is on selects that space and clears all_spaces.
  assert.deepEqual(nextProjectSpaces([], true, 'labo', SPACES), {
    spaces: ['labo'],
    all_spaces: false,
  });
  // Badge labels resolve space labels or "Tous" / "All".
  assert.equal(projectSpaceLabel(['clients-pro', 'labo'], false, SPACES, 'fr'), 'Clients Pro · Labo');
  assert.equal(projectSpaceLabel([], true, SPACES, 'fr'), 'Tous');
  assert.equal(projectSpaceLabel([], true, SPACES, 'en'), 'All');
});

test('Projects screen wires inline spaces manager, 409 space_in_use confirmation banner, and zero window.confirm', async (t) => {
  const { elementsById, restore } = installFakeDom();
  t.after(restore);

  let spacesOnServer = [
    { key: 'default', label: 'Défaut', is_default: true, project_count: 0 },
    { key: 'clients-pro', label: 'Clients Pro', is_default: false, project_count: 1 },
  ];
  const calls = [];
  globalThis.fetch = async (url, init = {}) => {
    const method = (init && init.method) || 'GET';
    const path = String(url);
    calls.push(`${method} ${path}`);
    if (method === 'GET' && path.startsWith('/api/v3/ui/spaces')) return jsonRes({ items: spacesOnServer });
    if (method === 'GET' && path.startsWith('/api/v3/ui/projects')) {
      return jsonRes({ items: [], summary: { total: 0, to_review: 0, stale: 0 }, forge_aliases: [] });
    }
    if (method === 'GET' && path === '/api/v3/machines') return jsonRes({ machines: [] });
    if (method === 'DELETE' && path === '/api/v3/ui/spaces/clients-pro') {
      return jsonRes({ error: 'space_in_use', why: 'Used by 1 project' }, 409);
    }
    if (method === 'DELETE' && path === '/api/v3/ui/spaces/clients-pro?confirm=true') {
      spacesOnServer = [{ key: 'default', label: 'Défaut', is_default: true, project_count: 0 }];
      return jsonRes({ ok: true });
    }
    throw new Error(`Unexpected fetch: ${method} ${path}`);
  };

  const cf = await import('../../../web/js/core/context-filter.js');
  const repos = await import('../../../web/js/projects/repositories.js');
  cf.startContextFilter();
  await cf.refreshSpaces();
  await repos.loadRepositories();

  const viewDepots = elementsById.get('view-depots');
  const spacesBtn = findAll(viewDepots, (n) => n.tagName === 'BUTTON' && n.textContent.startsWith(`${tp('repos.spaces')} (`))[0];
  assert.ok(spacesBtn, 'Spaces toggle button must be rendered');
  click(spacesBtn);

  const delBtn = findAll(viewDepots, (n) => n.tagName === 'BUTTON' && n.textContent === tp('repos.delete'))[0];
  assert.ok(delBtn, 'Delete button for non-default space must be rendered');
  await click(delBtn);

  const banner = findAll(viewDepots, (n) => n.classList.contains('rp-banner') && n.classList.contains('rp-tone-bad'))[0];
  assert.ok(banner, '409 space_in_use must render rp-banner rp-tone-bad');
  assert.equal(banner.getAttribute('role'), 'alert');

  const confirmBtn = findAll(banner, (n) => n.tagName === 'BUTTON' && n.textContent === tp('repos.space_delete_confirm'))[0];
  assert.ok(confirmBtn, 'confirm delete button must appear inside banner');
  calls.length = 0;
  await click(confirmBtn);
  assert.equal(calls[0], 'DELETE /api/v3/ui/spaces/clients-pro?confirm=true');
});

test('Projects manager awaits the selector refresh before reloading, so a deleted active space never reaches the API', async (t) => {
  const { elementsById, restore } = installFakeDom();
  t.after(restore);

  let spacesOnServer = [
    { key: 'default', label: 'Défaut', is_default: true, project_count: 1 },
    { key: 'clients-pro', label: 'Clients Pro', is_default: false, project_count: 0 },
  ];
  const calls = [];
  let releaseSpacesFetch;
  let holdSpacesFetch = false;

  globalThis.fetch = async (url, init = {}) => {
    const method = (init && init.method) || 'GET';
    const path = String(url);
    calls.push(`${method} ${path}`);
    if (method === 'GET' && path.startsWith('/api/v3/ui/spaces')) {
      if (holdSpacesFetch) await new Promise((r) => { releaseSpacesFetch = r; });
      return jsonRes({ items: spacesOnServer });
    }
    if (method === 'GET' && path.startsWith('/api/v3/ui/projects')) {
      return jsonRes({ items: [], summary: { total: 0, to_review: 0, stale: 0 }, forge_aliases: [] });
    }
    if (method === 'GET' && path === '/api/v3/machines') return jsonRes({ machines: [] });
    if (method === 'DELETE' && path === '/api/v3/ui/spaces/clients-pro') {
      spacesOnServer = [{ key: 'default', label: 'Défaut', is_default: true, project_count: 1 }];
      return jsonRes({ ok: true });
    }
    throw new Error(`Unexpected fetch: ${method} ${path}`);
  };

  const cf = await import('../../../web/js/core/context-filter.js');
  const repos = await import('../../../web/js/projects/repositories.js');
  cf.startContextFilter();
  await cf.refreshSpaces();
  click(elementsById.get('context-filter-btn'));
  const opt = findAll(elementsById.get('context-filter-pop'), (n) => n.attributes['data-mode'] === 'clients-pro')[0];
  assert.ok(opt, 'clients-pro option must be rendered in context filter');
  click(opt);
  await tick();
  assert.equal(cf.currentContextFilter().mode, 'clients-pro');
  await repos.loadRepositories();

  const viewDepots = elementsById.get('view-depots');
  const spacesBtn = findAll(viewDepots, (n) => n.tagName === 'BUTTON' && n.textContent.startsWith(`${tp('repos.spaces')} (`))[0];
  if (!findAll(viewDepots, (n) => n.classList.contains('rp-spaces-card')).length) click(spacesBtn);

  const delBtn = findAll(viewDepots, (n) => n.tagName === 'BUTTON' && n.textContent === tp('repos.delete'))[0];
  assert.ok(delBtn);

  calls.length = 0;
  holdSpacesFetch = true;
  const deletePromise = click(delBtn);
  await tick();
  // While refreshSpaces() is still pending, loadRepositories() has NOT been called yet.
  assert.deepEqual(calls, [
    'DELETE /api/v3/ui/spaces/clients-pro',
    'GET /api/v3/ui/spaces?context=all',
  ]);
  holdSpacesFetch = false;
  releaseSpacesFetch();
  await deletePromise;

  // After refreshSpaces() resolves and reconciles to 'all', /api/v3/ui/projects is called without ?context=clients-pro.
  assert.equal(cf.currentContextFilter().mode, SPACE_ALL);
  assert.equal(calls.includes('GET /api/v3/ui/projects'), true);
  assert.equal(calls.some((c) => c.includes('/api/v3/ui/projects?context=clients-pro')), false);
});

test('header selector reloads on odea:spaces-changed and Machines screen resolves project space badges', async (t) => {
  const { elementsById, restore } = installFakeDom();
  t.after(restore);

  let spacesOnServer = [
    { key: 'default', label: 'Défaut', is_default: true, project_count: 1 },
    { key: 'clients-pro', label: 'Clients Pro', is_default: false, project_count: 2 },
  ];
  const calls = [];
  globalThis.fetch = async (url) => {
    const path = String(url);
    calls.push(path);
    if (path.startsWith('/api/v3/ui/spaces')) return jsonRes({ items: spacesOnServer });
    if (path.startsWith('/api/v3/ui/projects')) {
      return jsonRes({ items: [], summary: { total: 0, to_review: 0, stale: 0 }, forge_aliases: [] });
    }
    if (path === '/api/v3/machines') return jsonRes({ machines: [] });
    throw new Error(`Unexpected fetch: ${path}`);
  };

  const cf = await import('../../../web/js/core/context-filter.js');
  const mi = await import('../../../web/js/machines/machines-inventory.js');

  cf.startContextFilter();
  await cf.refreshSpaces();
  click(elementsById.get('context-filter-btn'));
  const opt = findAll(elementsById.get('context-filter-pop'), (n) => n.attributes['data-mode'] === 'clients-pro')[0];
  assert.ok(opt);
  click(opt);
  await tick();
  assert.equal(cf.currentContextFilter().mode, 'clients-pro');

  const badge = mi.contextBadge({ spaces: ['clients-pro'], all_spaces: false });
  assert.ok(badge, 'Machines contextBadge must render for a project with spaces');
  assert.equal(badge.textContent, 'Clients Pro');

  // When spaces change externally, odea:spaces-changed reloads and reconciles an absent mode.
  spacesOnServer = [{ key: 'default', label: 'Défaut', is_default: true, project_count: 1 }];
  calls.length = 0;
  window.dispatchEvent(new CustomEvent('odea:spaces-changed'));
  await tick();
  assert.equal(calls.some((p) => p.startsWith('/api/v3/ui/spaces')), true, `calls=${JSON.stringify(calls)} listeners=${(sharedEventTarget.listeners['odea:spaces-changed'] || []).length}`);
  assert.equal(cf.currentContextFilter().mode, SPACE_ALL);
});

test('a project whose services cannot be read says so on its card, with no button', async () => {
  const { elementsById, restore } = installFakeDom();
  try {
    globalThis.fetch = async (url) => {
      if (url.includes('/api/v3/ui/services')) return jsonRes({ detail: 'down' }, 500);
      if (url.includes('/api/v3/ui/projects/7')) return jsonRes({ id: 7, name: 'demo' });
      if (url.includes('/api/v3/machines')) return jsonRes({ machines: [] });
      return jsonRes({ items: [] });
    };
    const repos = await import('../../../web/js/projects/repositories.js');
    repos.askProject({ id: 7 });
    await repos.loadRepositories();
    const [card] = findAll(elementsById.get('view-depots'), (n) => n.className.includes('rp-services-card'));
    assert.ok(card, 'the services card is shown');
    assert.equal(findAll(card, (n) => n.textContent === tp('repos.services_unread')).length, 1);
    assert.equal(findAll(card, (n) => n.tagName === 'BUTTON').length, 0);
    // The cards that read on their own finish before the fake DOM goes.
    for (let i = 0; i < 5; i += 1) await tick();
  } finally {
    restore();
  }
});
