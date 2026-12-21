// Unit tests of the owner's data marks (#211): the ZDR and "supervised" buttons of a
// subscription card, plus ZDR pill rendering on project cards.
//
// COMMAND (from the repository root):
//   node --test tests/front/data-marks.test.mjs

import { test } from 'node:test';
import assert from 'node:assert/strict';

import { classifyEvent, eventRendering } from '../../web/js/events/events-pure.js';
import { accountMarkToggles } from '../../web/js/machines/machines-pure.js';
import { DICT, setAppLanguage, tp } from '../../web/js/i18n/i18n-pure.js';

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

  const viewDepots = new FakeNode('div');
  viewDepots.id = 'view-depots';
  const elementsById = new Map([['view-depots', viewDepots]]);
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
    viewDepots,
    restore: () => {
      for (const [k, v] of Object.entries(saved)) {
        if (v === undefined) delete globalThis[k];
        else globalThis[k] = v;
      }
    },
  };
}

test('an unmarked subscription resolves to the strict no state, fail-closed to non-ZDR', () => {
  setAppLanguage('fr');
  for (const account of [{ label: 'Max' }, { label: 'Max', zdr: 'unknown', supervised: false }, null]) {
    const m = accountMarkToggles(account);
    assert.equal(m.zdrState, 'no');
    assert.deepEqual(m.zdr.map((b) => [b.label, b.on, b.body]), [
      ['oui', false, { zdr: 'yes' }],
      ['non', true, { zdr: 'no' }],
    ]);
    assert.equal(m.supervised.on, false);
    assert.deepEqual(m.supervised.body, { supervised: true });
    assert.match(m.zdrTip, /cet abonnement conserve des données/);
  }
  setAppLanguage('en');
  const en = accountMarkToggles({ label: 'Max' });
  assert.equal(en.zdrState, 'no');
  assert.match(en.zdrTip, /this subscription keeps data/);
  assert.equal(DICT.fr['abonnements.zdr_default_non'], undefined);
  assert.equal(DICT.en['abonnements.zdr_default_non'], undefined);
});

test('a mark in place stays a strict 2-state choice; supervised keeps toggling', () => {
  setAppLanguage('en');
  const m = accountMarkToggles({ label: 'Team', zdr: 'yes', supervised: true });
  assert.equal(m.zdrState, 'yes');
  assert.deepEqual(m.zdr.map((b) => [b.on, b.body, b.noopWhenOn]), [
    [true, { zdr: 'yes' }, true],
    [false, { zdr: 'no' }, true],
  ]);
  assert.equal(m.zdr[0].cssClass, 'cp-mark on');
  assert.equal(m.supervised.label, '✓ Supervised');
  assert.deepEqual(m.supervised.body, { supervised: false });
  assert.equal(m.supervised.noopWhenOn, undefined);
  assert.match(m.zdr[0].ariaLabel, /Team/);
});

test('renderZdrPill renders the ZDR pill only when client_zdr is strictly true', async (t) => {
  const { viewDepots, restore } = installFakeDom();
  t.after(restore);

  const jsonRes = (body) => ({
    ok: true,
    status: 200,
    headers: { get: () => 'application/json' },
    json: async () => body,
    text: async () => JSON.stringify(body),
  });

  globalThis.fetch = async (url) => {
    const u = String(url);
    if (u.startsWith('/api/v3/ui/projects')) {
      return jsonRes({
        items: [
          {
            id: 1,
            display_name: 'pro/zdr',
            status: 'active',
            current_version: 1,
            client_zdr: true,
            spaces: [],
            all_spaces: true,
            sheet: { title: 'ZDR', mission: 'ZDR' },
          },
          {
            id: 2,
            display_name: 'pro/legacy',
            status: 'active',
            current_version: 1,
            client_zdr: false,
            zdr_required: true,
            repository_zdr: true,
            spaces: [],
            all_spaces: true,
            sheet: { title: 'Legacy', mission: 'Legacy' },
          },
        ],
        summary: { total: 2, to_review: 0, stale: 0 },
        forge_aliases: [],
      });
    }
    if (u === '/api/v3/machines') return jsonRes({ machines: [] });
    if (u.startsWith('/api/v3/ui/spaces')) return jsonRes({ items: [] });
    throw new Error(`Unexpected fetch: ${u}`);
  };

  const repos = await import('../../web/js/projects/repositories.js');
  setAppLanguage('en');
  await repos.loadRepositories();

  const pills = findAll(viewDepots, (n) => n.classList.contains('rp-zdr-pill'));
  assert.equal(pills.length, 1);
  assert.equal(pills[0].textContent, tp('repos.client_zdr'));
});

test('a thread says which subscription is not ZDR', () => {
  setAppLanguage('fr');
  const sys = (d) => ({ id: 1, kind: 'system', event: 'invited', event_data: { cause: 'zdr', zdr: d }, content: '' });
  const talk = sys({ subscription: 'anthropic', label: 'Claude Code', client: false });
  assert.equal(eventRendering(talk).texte, 'Claude n’est pas ZDR : discutez librement, hors données confidentielles du client');
  assert.equal(classifyEvent(talk), null);
  const client = sys({ subscription: 'cursor:x', label: 'Cursor (x)', client: true, sessions: ['Dev'] });
  assert.match(eventRendering(client).texte, /^Dev .*Cursor \(x\)/);
  assert.equal(classifyEvent(client).niveau, 'alerte');
  assert.equal(classifyEvent(client).qui, 'Dev');
});
