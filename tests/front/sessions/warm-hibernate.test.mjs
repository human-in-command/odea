// Pure unit tests: warm hibernation operator settings & distinct Hibernated session state (#478).
//
// COMMAND (from the repository root):
//   node --test tests/front/sessions/warm-hibernate.test.mjs

import assert from 'node:assert/strict';
import { test } from 'node:test';

const web = (rel) => new URL(`../../../web/${rel}`, import.meta.url).href;
const WH = await import(web('js/sessions/warm-hibernate-pure.js'));
const S = await import(web('js/sessions/sessions-pure.js'));
const H = await import(web('js/sessions/handoff-pure.js'));
const I = await import(web('js/i18n/i18n-pure.js'));

class FakeNode {
  constructor(tag) {
    this.tagName = String(tag).toUpperCase();
    this.children = [];
    this.parentNode = null;
    this.attributes = {};
    this.dataset = {};
    this.style = { setProperty(k, v) { this[k] = v; } };
    this.hidden = false;
    this.className = '';
    this.textContent = '';
    this.title = '';
    this.value = '';
    this.name = '';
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
      toggle: (c, force) => {
        const has = this.classList.contains(c);
        const on = force === undefined ? !has : Boolean(force);
        if (on) this.classList.add(c);
        else this.classList.remove(c);
        return on;
      },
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
  append(...items) {
    for (const item of items) {
      if (typeof item === 'string') {
        const t = new FakeNode('#text');
        t.textContent = item;
        this.appendChild(t);
      } else if (item) {
        this.appendChild(item);
      }
    }
  }
  get firstChild() { return this.children[0] || null; }
  get firstElementChild() { return this.children[0] || null; }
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

const textOf = (n) => (n ? (n.textContent || '') + (n.children || []).map(textOf).join('') : '');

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
  for (const id of ['releve-auto', 'releve-auto-btn', 'releve-auto-pop', 'wakeups-paused-ind', 'view-sessions']) {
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

test('WARM_HIBERNATE_BOUNDS matches server domain bounds and defaults', () => {
  assert.deepEqual(WH.WARM_HIBERNATE_BOUNDS.idleMinutes, { min: 10, max: 240, default: 45 });
  assert.deepEqual(WH.WARM_HIBERNATE_BOUNDS.contextMin, { min: 10000, max: 500000, default: 50000 });
  assert.deepEqual(WH.WARM_HIBERNATE_BOUNDS.fallbackRequests, { min: 1, max: 10000, default: 15 });
  assert.deepEqual(WH.WARM_HIBERNATE_BOUNDS.fallbackTokens, { min: 1000, max: 100000000, default: 150000 });
});

test('warmHibernateState normalizes defaults and populated server settings', () => {
  const def = WH.warmHibernateState(null);
  assert.equal(def.enabled, false);
  assert.equal(def.idleMinutes, 45);
  assert.equal(def.contextMin, 50000);
  assert.equal(def.fallbackRequests, null);
  assert.equal(def.fallbackTokens, null);
  assert.equal(def.effectiveFallbackRequests, 15);
  assert.equal(def.effectiveFallbackTokens, 150000);

  const custom = WH.warmHibernateState({
    warm_hibernate_enabled: true,
    warm_hibernate_idle_minutes: 30,
    warm_hibernate_context_min: 75000,
    warm_hibernate_fallback_requests: 20,
    warm_hibernate_fallback_tokens: 200000,
  });
  assert.equal(custom.enabled, true);
  assert.equal(custom.idleMinutes, 30);
  assert.equal(custom.contextMin, 75000);
  assert.equal(custom.fallbackRequests, 20);
  assert.equal(custom.fallbackTokens, 200000);
  assert.equal(custom.effectiveFallbackRequests, 20);
  assert.equal(custom.effectiveFallbackTokens, 200000);
});

test('validateWarmHibernateForm enforces exact server bounds and optional fallbacks', () => {
  const prev = I.currentAppLanguage();
  try {
    I.setAppLanguage('en');

    // Exact min bounds pass, blank fallbacks omitted
    const minOk = WH.validateWarmHibernateForm({
      idleMinutes: '10',
      contextMin: '10000',
      fallbackRequests: '',
      fallbackTokens: '',
    });
    assert.equal(minOk.ok, true);
    assert.deepEqual(minOk.payload, {
      warm_hibernate_idle_minutes: 10,
      warm_hibernate_context_min: 10000,
    });

    // Exact max bounds pass with fallbacks
    const maxOk = WH.validateWarmHibernateForm({
      idleMinutes: '240',
      contextMin: '500000',
      fallbackRequests: '10000',
      fallbackTokens: '100000000',
    });
    assert.equal(maxOk.ok, true);
    assert.deepEqual(maxOk.payload, {
      warm_hibernate_idle_minutes: 240,
      warm_hibernate_context_min: 500000,
      warm_hibernate_fallback_requests: 10000,
      warm_hibernate_fallback_tokens: 100000000,
    });

    // Out-of-range idle delay
    const idleLow = WH.validateWarmHibernateForm({ idleMinutes: '9', contextMin: '50000' });
    assert.equal(idleLow.ok, false);
    assert.equal(idleLow.field, 'idleMinutes');
    assert.match(idleLow.error, /10.*240/);

    const idleHigh = WH.validateWarmHibernateForm({ idleMinutes: '241', contextMin: '50000' });
    assert.equal(idleHigh.ok, false);
    assert.equal(idleHigh.field, 'idleMinutes');

    // Out-of-range context floor
    const ctxLow = WH.validateWarmHibernateForm({ idleMinutes: '45', contextMin: '9999' });
    assert.equal(ctxLow.ok, false);
    assert.equal(ctxLow.field, 'contextMin');

    const ctxHigh = WH.validateWarmHibernateForm({ idleMinutes: '45', contextMin: '500001' });
    assert.equal(ctxHigh.ok, false);
    assert.equal(ctxHigh.field, 'contextMin');

    // Out-of-range fallback floors
    const reqLow = WH.validateWarmHibernateForm({ idleMinutes: '45', contextMin: '50000', fallbackRequests: '0' });
    assert.equal(reqLow.ok, false);
    assert.equal(reqLow.field, 'fallbackRequests');

    const reqHigh = WH.validateWarmHibernateForm({ idleMinutes: '45', contextMin: '50000', fallbackRequests: '10001' });
    assert.equal(reqHigh.ok, false);
    assert.equal(reqHigh.field, 'fallbackRequests');

    const tokLow = WH.validateWarmHibernateForm({ idleMinutes: '45', contextMin: '50000', fallbackTokens: '999' });
    assert.equal(tokLow.ok, false);
    assert.equal(tokLow.field, 'fallbackTokens');

    const tokHigh = WH.validateWarmHibernateForm({ idleMinutes: '45', contextMin: '50000', fallbackTokens: '100000001' });
    assert.equal(tokHigh.ok, false);
    assert.equal(tokHigh.field, 'fallbackTokens');

    // Non-integer rejected
    const badFloat = WH.validateWarmHibernateForm({ idleMinutes: '45.5', contextMin: '50000' });
    assert.equal(badFloat.ok, false);
    assert.equal(badFloat.field, 'idleMinutes');
  } finally {
    I.setAppLanguage(prev);
  }
});

test('warmHibernatePayloadDiff emits only modified fields or null when unchanged', () => {
  const current = {
    warm_hibernate_enabled: true,
    warm_hibernate_idle_minutes: 45,
    warm_hibernate_context_min: 50000,
    warm_hibernate_fallback_requests: null,
    warm_hibernate_fallback_tokens: null,
  };
  assert.equal(
    WH.warmHibernatePayloadDiff(current, {
      warm_hibernate_idle_minutes: 45,
      warm_hibernate_context_min: 50000,
    }),
    null,
  );
  assert.deepEqual(
    WH.warmHibernatePayloadDiff(current, {
      warm_hibernate_idle_minutes: 50,
      warm_hibernate_context_min: 50000,
      warm_hibernate_fallback_requests: 25,
    }),
    {
      warm_hibernate_idle_minutes: 50,
      warm_hibernate_fallback_requests: 25,
    },
  );
});

test('strict ground truth: hibernated sessions are never classified as open or active', () => {
  const active = { id: 1, state: 'listening', ended_at: null, metrics: { percent: 40 } };
  const hibEnded = { id: 2, state: 'ended', ended_at: '2026-12-13T12:00:00Z', handoff: { id: 9, state: 'hibernated', trigger: 'hibernate', has_note: true } };
  const hibNoEnd = { id: 3, state: 'listening', ended_at: null, hibernated: true };
  const ended = { id: 4, state: 'ended', ended_at: '2026-12-13T11:00:00Z' };

  assert.equal(WH.isHibernatedSession(active), false);
  assert.equal(WH.isHibernatedSession(hibEnded), true);
  assert.equal(WH.isHibernatedSession(hibNoEnd), true);
  assert.equal(WH.isHibernatedSession(ended), false);

  const tabs = WH.splitSessionTabs([active, hibEnded, hibNoEnd, ended]);
  assert.deepEqual(tabs.open.map((s) => s.id), [1]);
  assert.deepEqual(tabs.hibernated.map((s) => s.id), [2, 3]);
  assert.deepEqual(tabs.ended.map((s) => s.id), [4]);

  // sessions-pure never counts or arranges hibernated sessions as active
  assert.equal(S.lineState(hibEnded), 'injoignable');
  assert.equal(S.lineState(hibNoEnd), 'injoignable');
  const summary = S.openSummary([active, hibEnded, hibNoEnd, ended]);
  assert.equal(summary.ouvertes, 1);
  assert.equal(summary.ecoute, 1);

  const arranged = S.arrangeSessions([active, hibEnded, hibNoEnd, ended], Date.now());
  assert.equal(arranged.travail.length + arranged.veille.length + arranged.nettoyer.length, 1);
});

test('hibernatedBadge and handoffTag localize cleanly in FR and EN', () => {
  const prev = I.currentAppLanguage();
  const hib = { id: 2, handoff: { id: 9, state: 'hibernated', trigger: 'hibernate', has_note: true } };
  try {
    I.setAppLanguage('fr');
    const bFr = WH.hibernatedBadge(hib);
    assert.ok(bFr);
    assert.equal(bFr.text, 'Hibernée');
    assert.match(bFr.tip, /réveille/i);
    assert.match(bFr.tip, /note de passation/i);
    assert.match(bFr.wakeNote, /message/i);
    const vFr = WH.hibernatedContextView();
    assert.equal(vFr.part, 0);
    assert.match(vFr.texte, /note de passation/i);
    assert.equal(H.handoffTag(hib.handoff).texte, 'Hibernée');

    I.setAppLanguage('en');
    const bEn = WH.hibernatedBadge(hib);
    assert.ok(bEn);
    assert.equal(bEn.text, 'Hibernated');
    assert.match(bEn.tip, /wakes/i);
    assert.match(bEn.tip, /handoff note/i);
    assert.match(bEn.wakeNote, /message/i);
    assert.match(WH.hibernatedContextView().texte, /handoff note/i);
    assert.equal(H.handoffTag(hib.handoff).texte, 'Hibernated');
    assert.notEqual(bEn.text, bFr.text);
    assert.notEqual(bEn.tip, bFr.tip);
  } finally {
    I.setAppLanguage(prev);
  }
});

test('UI controllers render warm hibernation controls, hibernated sessions tab and participant badge', async (t) => {
  const { elementsById, restore } = installFakeDom();
  t.after(restore);

  let autoHandoffState = {
    active: true,
    threshold: 500000,
    today: 0,
    on_quota: false,
    on_unavailable: false,
    wakeups_paused: false,
    warm_hibernate_enabled: false,
    warm_hibernate_idle_minutes: 45,
    warm_hibernate_context_min: 50000,
    warm_hibernate_fallback_requests: 15,
    warm_hibernate_fallback_tokens: 150000,
  };
  const putBodies = [];
  const jsonRes = (body) => ({
    ok: true,
    status: 200,
    headers: { get: () => 'application/json' },
    json: async () => body,
    text: async () => JSON.stringify(body),
  });

  const hibernatedSession = {
    id: 42,
    code: 'hib42',
    role: 'Worker',
    agent_type: 'claude',
    machine: 'local',
    state: 'ended',
    ended_at: '2026-12-13T12:00:00Z',
    handoff: { id: 9, state: 'hibernated', trigger: 'hibernate', has_note: true },
  };

  globalThis.fetch = async (url, init = {}) => {
    const method = (init && init.method) || 'GET';
    const path = String(url);
    if (method === 'GET' && path.startsWith('/api/v3/ui/settings/auto-handoff')) return jsonRes(autoHandoffState);
    if (method === 'PUT' && path.startsWith('/api/v3/ui/settings/auto-handoff')) {
      const body = JSON.parse(init.body);
      putBodies.push(body);
      autoHandoffState = { ...autoHandoffState, ...body };
      return jsonRes(autoHandoffState);
    }
    if (method === 'GET' && path.startsWith('/api/v3/ui/sessions')) {
      return jsonRes({ sessions: [hibernatedSession], machines: [], threads: [] });
    }
    if (method === 'GET' && path.startsWith('/api/v3/ui/overview')) {
      return jsonRes({
        window: { sessions: [hibernatedSession] },
        machines: [],
        threads: [],
        handoffs: [],
      });
    }
    if (method === 'GET' && path.startsWith('/api/v3/activity')) {
      return jsonRes({ sessions: [], threads: [], machines: [] });
    }
    return { ok: false, status: 500, headers: { get: () => 'application/json' }, json: async () => ({ error: 'unexpected', why: path }), text: async () => path };
  };

  const { unregisterPoll } = await import(web('js/core/poll.js'));
  const { startSuccessorAuto } = await import(web('js/sessions/auto-handoff.js'));
  const { loadSessions } = await import(web('js/sessions/sessions.js'));
  const { peopleCard } = await import(web('js/participants/participants.js'));
  t.after(() => unregisterPoll('auto-handoff'));

  // 1. auto-handoff renders warm-hibernate fields and toggles warm_hibernate_enabled.
  startSuccessorAuto();
  await new Promise((r) => setTimeout(r, 0));
  elementsById.get('releve-auto-btn').listeners.click[0]({ stopPropagation() {} });
  const pop = elementsById.get('releve-auto-pop');
  const inputNames = findAll(pop, (n) => n.tagName === 'INPUT').map((n) => n.name || n.attributes.name);
  for (const field of [
    'warm_hibernate_idle_minutes',
    'warm_hibernate_context_min',
    'warm_hibernate_fallback_requests',
    'warm_hibernate_fallback_tokens',
  ]) {
    assert.ok(inputNames.includes(field), `${field} input must be rendered`);
  }
  const whToggle = findAll(pop, (n) => n.tagName === 'BUTTON' && n.getAttribute('role') === 'switch' && n.getAttribute('aria-label') === I.tp('wh.title'))[0];
  assert.ok(whToggle, 'warm hibernate switch must be rendered');
  await whToggle.listeners.click[0]({ stopPropagation() {} });
  assert.deepEqual(putBodies[0], { warm_hibernate_enabled: true });

  // 2. sessions.js renders the hibernated tab with .ss-hib-badge.
  await loadSessions(true);
  const viewSessions = elementsById.get('view-sessions');
  const hibTab = findAll(viewSessions, (n) => n.tagName === 'BUTTON' && textOf(n).startsWith(I.tp('wh.tab')))[0];
  assert.ok(hibTab, 'Hibernated tab must be rendered');
  hibTab.listeners.click[0]({ stopPropagation() {} });
  assert.ok(findAll(viewSessions, (n) => n.classList.contains('ss-hib-badge')).length >= 1, 'ss-hib-badge must render on hibernated session row');

  // 3. participants.js renders .ppl-hib and .lm.hibernated for a hibernated participant.
  const card = peopleCard({
    id: 10,
    state: 'active',
    participants: [{
      agent_type: 'claude',
      handle: 'odea-claude@local',
      session_id: 42,
      session_code: 'hib42',
      state: 'ended',
      handoff: { id: 9, state: 'hibernated', trigger: 'hibernate', has_note: true },
    }],
  }, new Set());
  assert.ok(findAll(card, (n) => n.classList.contains('ppl-hib')).length === 1, 'ppl-hib badge must render');
  assert.ok(findAll(card, (n) => n.classList.contains('lm') && n.classList.contains('hibernated')).length === 1, 'lm hibernated line must render');
});
