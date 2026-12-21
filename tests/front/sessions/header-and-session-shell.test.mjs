// Behavioral contracts for header widgets and the Sessions shell.
import assert from 'node:assert/strict';
import { test } from 'node:test';

const web = (rel) => new URL(`../../../web/${rel}`, import.meta.url).href;
const I = await import(web('js/i18n/i18n-pure.js'));
const { SCREENS } = await import(web('js/shell/screens-pure.js'));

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
    this.checked = false;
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
  remove() {
    if (this.parentNode) this.parentNode.removeChild(this);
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
  matches(sel) { return matchesSel(this, sel); }
  focus() {}
  scrollIntoView() {}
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
  for (const id of [
    'releve-auto', 'releve-auto-btn', 'releve-auto-pop', 'wakeups-paused-ind',
    'activite', 'activite-btn', 'activite-pop', 'view-sessions',
  ]) {
    const node = new FakeNode('div');
    node.id = id;
    if (id.endsWith('-pop')) node.hidden = true;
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

const jsonRes = (body) => ({
  ok: true,
  status: 200,
  headers: { get: () => 'application/json' },
  json: async () => body,
  text: async () => JSON.stringify(body),
});

test('Projects screen entry is registered and translated in FR and EN', () => {
  const prev = I.currentAppLanguage();
  try {
    const screen = SCREENS.find((s) => s.id === 'depots');
    assert.ok(screen, 'depots screen must be registered in SCREENS');
    assert.equal(screen.titleKey, 'nav.depots');
    I.setAppLanguage('fr');
    const fr = I.tp('nav.depots');
    I.setAppLanguage('en');
    const en = I.tp('nav.depots');
    assert.equal(fr, 'Projets');
    assert.equal(en, 'Projects');
  } finally {
    I.setAppLanguage(prev);
  }
});

test('header widgets redraw on language changes', async (t) => {
  const { elementsById, restore } = installFakeDom();
  const prevLang = I.currentAppLanguage();
  t.after(() => { I.setAppLanguage(prevLang); restore(); });

  globalThis.fetch = async (url) => {
    const path = String(url);
    if (path.startsWith('/api/v3/ui/settings/auto-handoff')) {
      return jsonRes({ active: true, threshold: 500000, today: 0, wakeups_paused: false });
    }
    if (path.startsWith('/api/v3/activity')) {
      return jsonRes({
        sessions: [{ id: 1, code: 's1', role: 'Dev', agent_type: 'claude', machine: 'local', state: 'working', working: true }],
        threads: [],
        machines: [],
      });
    }
    return { ok: false, status: 500, headers: { get: () => 'application/json' }, json: async () => ({ error: 'unexpected' }), text: async () => path };
  };

  const { unregisterPoll } = await import(web('js/core/poll.js'));
  const { chooseLanguage } = await import(web('js/i18n/i18n.js'));
  const { startSuccessorAuto } = await import(web('js/sessions/auto-handoff.js'));
  const { startActivity, readActivity } = await import(web('js/activity/activity.js'));
  t.after(() => { unregisterPoll('auto-handoff'); unregisterPoll('activity'); });

  chooseLanguage('fr');
  startSuccessorAuto();
  startActivity();
  await readActivity();
  await new Promise((r) => setTimeout(r, 0));

  const raBtn = elementsById.get('releve-auto-btn');
  const actBtn = elementsById.get('activite-btn');
  const actPop = elementsById.get('activite-pop');
  actBtn.listeners.click[0]({ stopPropagation() {} });
  assert.equal(actPop.hidden, false);

  const frRaText = textOf(raBtn);
  const frActText = textOf(actBtn);
  const frPopText = textOf(actPop);

  chooseLanguage('en');

  assert.notEqual(textOf(raBtn), frRaText, 'auto-handoff button must redraw on odea:lang');
  assert.notEqual(textOf(actBtn), frActText, 'activity button must redraw on odea:lang');
  assert.notEqual(textOf(actPop), frPopText, 'open activity popover must redraw on odea:lang');
});

test('sessions prune tab filters, preserve action-strip focus and paginate ended rows', async (t) => {
  const { elementsById, restore } = installFakeDom();
  const prevLang = I.currentAppLanguage();
  t.after(() => { I.setAppLanguage(prevLang); restore(); });
  I.setAppLanguage('en');

  const openSession = {
    id: 1,
    code: 'op1',
    role: 'Open worker',
    agent_type: 'claude',
    machine: 'local',
    state: 'listening',
    ended_at: null,
    can_end: true,
    pid: 123,
  };
  const hibSession = {
    id: 2,
    code: 'hb2',
    role: 'Hib worker',
    agent_type: 'claude',
    machine: 'local',
    state: 'ended',
    ended_at: '2026-12-13T12:00:00Z',
    handoff: { id: 9, state: 'hibernated', trigger: 'hibernate', has_note: true },
  };
  const endedSessions = Array.from({ length: 55 }, (_, i) => ({
    id: 100 + i,
    code: `ed${i}`,
    role: `Ended ${i}`,
    agent_type: 'claude',
    machine: 'local',
    state: 'ended',
    ended_at: '2026-12-13T10:00:00Z',
    end_reason: 'user',
  }));
  const allSessions = [openSession, hibSession, ...endedSessions];

  globalThis.fetch = async (url) => {
    const path = String(url);
    if (path.startsWith('/api/v3/ui/sessions')) return jsonRes({ sessions: allSessions, machines: [], threads: [] });
    if (path.startsWith('/api/v3/ui/overview')) return jsonRes({ window: { sessions: allSessions }, machines: [], threads: [], handoffs: [] });
    if (path.startsWith('/api/v3/activity')) return jsonRes({ sessions: [], threads: [], machines: [] });
    return { ok: false, status: 500, headers: { get: () => 'application/json' }, json: async () => ({ error: 'unexpected' }), text: async () => path };
  };

  const { loadSessions } = await import(web('js/sessions/sessions.js'));
  await loadSessions(true);

  const viewSessions = elementsById.get('view-sessions');

  // 1. Open tab: select the open session, open terminate strip in .ss-dock, then reload and verify stripEl node reference is preserved.
  const openCheckbox = findAll(viewSessions, (n) => n.classList.contains('ss-slot') && n.getAttribute('aria-label') === I.tp('ss.select_aria', { nom: 'Open worker' }))[0];
  assert.ok(openCheckbox, 'open session checkbox must be rendered');
  openCheckbox.checked = true;
  openCheckbox.listeners.change[0]();
  const termBtn = findAll(viewSessions, (n) => n.classList.contains('ss-terminate'))[0];
  assert.ok(termBtn, 'terminate button in selection bar must be rendered');
  termBtn.listeners.click[0]({ stopPropagation() {} });
  const dock = findAll(viewSessions, (n) => n.classList.contains('ss-dock'))[0];
  assert.ok(dock, 'ss-dock must be rendered when action strip is open');
  const stripBefore = dock.children[0];
  assert.ok(stripBefore, 'action strip must be mounted in ss-dock');
  await loadSessions(true);
  const dockAfter = findAll(viewSessions, (n) => n.classList.contains('ss-dock'))[0];
  assert.equal(dockAfter, dock, 'existing ss-dock node must be reused on reload');
  assert.equal(dockAfter.children[0], stripBefore, 'active stripEl node must be preserved across reload');

  // 2. Hibernated tab: hides context and end filter dimensions.
  const hibTab = findAll(viewSessions, (n) => n.tagName === 'BUTTON' && textOf(n).startsWith(I.tp('wh.tab')))[0];
  assert.ok(hibTab);
  hibTab.listeners.click[0]({ stopPropagation() {} });
  const filterLabels = findAll(viewSessions, (n) => n.classList.contains('fb-dim')).map((n) => n.attributes['data-dim'] || textOf(n));
  assert.equal(filterLabels.some((l) => /context|end/i.test(l)), false, 'hibernated tab omits context and end filter dimensions');

  // 3. Ended tab: paginates 55 ended rows at 50 and shows "+ 5 more" button, which expands to all 55.
  const endedTab = findAll(viewSessions, (n) => n.tagName === 'BUTTON' && textOf(n).startsWith(I.tp('ss.tab_ended')))[0];
  assert.ok(endedTab);
  endedTab.listeners.click[0]({ stopPropagation() {} });

  assert.equal(findAll(viewSessions, (n) => n.classList.contains('ss-l') && !n.classList.contains('ss-head')).length, 50, 'ended tab paginates at 50 rows');
  const plusMoreBtn = findAll(viewSessions, (n) => n.tagName === 'BUTTON' && textOf(n) === I.tn('ss.plus_more', 5))[0];
  assert.ok(plusMoreBtn, 'ss.plus_more button must show remaining 5 ended rows');
  plusMoreBtn.listeners.click[0]({ stopPropagation() {} });
  assert.equal(findAll(viewSessions, (n) => n.classList.contains('ss-l') && !n.classList.contains('ss-head')).length, 55, 'clicking ss.plus_more reveals all 55 ended rows');
});
