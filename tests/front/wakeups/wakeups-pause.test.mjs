// Pure unit tests: global "Pause wake-ups" switch and discreet header indicator.
//
// COMMAND (from the repository root):
//   node --test tests/front/wakeups/wakeups-pause.test.mjs

import assert from 'node:assert/strict';
import { test } from 'node:test';

const web = (rel) => new URL(`../../../web/${rel}`, import.meta.url).href;
const P = await import(web('js/sessions/auto-handoff-pure.js'));
const I = await import(web('js/i18n/i18n-pure.js'));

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
    this.title = '';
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
  setAttribute(k, v) { this.attributes[k] = String(v); }
  getAttribute(k) { return this.attributes[k] ?? null; }
  hasAttribute(k) { return k in this.attributes; }
  removeAttribute(k) { delete this.attributes[k]; }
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
  querySelector(sel) { return findAll(this, (n) => matchesSel(n, sel))[0] || null; }
  querySelectorAll(sel) { return findAll(this, (n) => matchesSel(n, sel)); }
  focus() {}
}

function matchesSel(n, sel) {
  if (!sel || !n) return false;
  if (sel.startsWith('#')) return n.id === sel.slice(1);
  if (sel.startsWith('.')) return n.classList && n.classList.contains(sel.slice(1));
  return false;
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
  for (const id of ['releve-auto', 'releve-auto-btn', 'releve-auto-pop', 'wakeups-paused-ind']) {
    const node = new FakeNode('div');
    node.id = id;
    if (id === 'releve-auto-pop') node.hidden = true;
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
  globalThis.location = { hash: '', pathname: '/sessions', href: 'http://odea.test/sessions' };
  globalThis.history = { replaceState() {}, pushState() {} };
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {}, addListener() {} });
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
  globalThis.document = {
    head: new FakeNode('head'),
    body: new FakeNode('body'),
    documentElement: new FakeNode('html'),
    visibilityState: 'hidden',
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

test('wakeupsPauseIndicator is hidden unless wakeups_paused is true', () => {
  assert.equal(P.wakeupsPauseIndicator(null), null);
  assert.equal(P.wakeupsPauseIndicator({}), null);
  assert.equal(P.wakeupsPauseIndicator({ wakeups_paused: false }), null);
});

test('wakeupsPauseIndicator and wakeupsPauseSwitch localize in FR and EN', () => {
  const prev = I.currentAppLanguage();
  try {
    I.setAppLanguage('fr');
    const indFr = P.wakeupsPauseIndicator({ wakeups_paused: true });
    assert.ok(indFr);
    assert.equal(indFr.texte, 'Réveils en pause');
    assert.match(indFr.titre, /pause/i);

    const swFrOff = P.wakeupsPauseSwitch({ wakeups_paused: false });
    assert.equal(swFrOff.actif, false);
    assert.equal(swFrOff.label, 'Pause des réveils');
    assert.deepEqual(swFrOff.prochain, { wakeups_paused: true });
    assert.ok(swFrOff.aide.length > 20);

    const swFrOn = P.wakeupsPauseSwitch({ wakeups_paused: true });
    assert.equal(swFrOn.actif, true);
    assert.deepEqual(swFrOn.prochain, { wakeups_paused: false });

    I.setAppLanguage('en');
    const indEn = P.wakeupsPauseIndicator({ wakeups_paused: true });
    assert.ok(indEn);
    assert.equal(indEn.texte, 'Wake-ups paused');
    assert.match(indEn.titre, /paused/i);
    assert.notEqual(indEn.texte, indFr.texte);

    const swEn = P.wakeupsPauseSwitch({ wakeups_paused: false });
    assert.equal(swEn.label, 'Pause wake-ups');
    assert.notEqual(swEn.label, swFrOff.label);
    assert.notEqual(swEn.aide, swFrOff.aide);
  } finally {
    I.setAppLanguage(prev);
  }
});

test('auto-handoff controller renders the pause indicator and toggles wakeups_paused', async (t) => {
  const { elementsById, restore } = installFakeDom();
  const prevLang = I.currentAppLanguage();
  t.after(() => { I.setAppLanguage(prevLang); restore(); });
  I.setAppLanguage('en');

  let state = {
    active: true,
    threshold: 500000,
    today: 0,
    on_quota: false,
    on_unavailable: false,
    wakeups_paused: true,
    warm_hibernate_enabled: false,
    warm_hibernate_idle_minutes: 45,
    warm_hibernate_context_min: 50000,
  };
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
    calls.push({ method, path, body: init.body ? JSON.parse(init.body) : null });
    if (method === 'GET' && path.startsWith('/api/v3/ui/settings/auto-handoff')) return jsonRes(state);
    if (method === 'PUT' && path.startsWith('/api/v3/ui/settings/auto-handoff')) {
      state = { ...state, ...JSON.parse(init.body) };
      return jsonRes(state);
    }
    throw new Error(`Unexpected fetch: ${method} ${path}`);
  };

  const { unregisterPoll } = await import(web('js/core/poll.js'));
  const { startSuccessorAuto } = await import(web('js/sessions/auto-handoff.js'));
  t.after(() => unregisterPoll('auto-handoff'));
  I.setAppLanguage('en');

  startSuccessorAuto();
  await new Promise((r) => setTimeout(r, 0));

  const ind = elementsById.get('wakeups-paused-ind');
  assert.equal(ind.hidden, false);
  assert.ok(findAll(ind, (n) => n.classList.contains('wk-pause-dot')).length === 1);
  assert.equal(findAll(ind, (n) => n.classList.contains('wk-pause-txt'))[0].textContent, 'Wake-ups paused');

  // Open the popover and toggle the pause switch.
  const btn = elementsById.get('releve-auto-btn');
  const pop = elementsById.get('releve-auto-pop');
  btn.listeners.click[0]({ stopPropagation() {} });
  assert.equal(pop.hidden, false);

  const pauseSwitch = findAll(pop, (n) => n.classList.contains('ra-inter-warn'))[0];
  assert.ok(pauseSwitch, 'pause switch must be rendered inside popover');
  await pauseSwitch.listeners.click[0]({ stopPropagation() {} });

  const put = calls.find((c) => c.method === 'PUT');
  assert.ok(put, 'PUT must be sent when toggling wakeups_paused');
  assert.deepEqual(put.body, { wakeups_paused: false });
  assert.equal(ind.hidden, true);
});
