import assert from 'node:assert/strict';
import { afterEach, beforeEach, test } from 'node:test';

const web = (rel) => new URL(`../../../web/${rel}`, import.meta.url).href;
const I = await import(web('js/i18n/i18n-pure.ts'));
const P = await import(web('js/sessions/sessions-pure.ts'));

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
    this.scrollLeft = 0;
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
  get isConnected() {
    let cur = this;
    while (cur) {
      if (cur.tagName === 'BODY' || cur.id === 'view-sessions') return true;
      cur = cur.parentNode;
    }
    return false;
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

function textOf(node) {
  if (!node) return '';
  if (node.tagName === '#TEXT') return node.textContent;
  let out = node.textContent || '';
  for (const c of node.children || []) out += textOf(c);
  return out;
}

const GLOBAL_KEYS = [
  'window', 'document', 'Node', 'location', 'navigator', 'localStorage',
  'matchMedia', 'addEventListener', 'fetch', 'CustomEvent', 'Event', 'requestAnimationFrame',
];

let savedGlobals = {};
let elementsById = new Map();

function installDomEnv() {
  savedGlobals = Object.fromEntries(GLOBAL_KEYS.map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]));
  elementsById = new Map();
  const viewSessions = new FakeNode('div');
  viewSessions.id = 'view-sessions';
  elementsById.set('view-sessions', viewSessions);

  const doc = {
    body: new FakeNode('body'),
    activeElement: null,
    createElement: (tag) => new FakeNode(tag),
    createTextNode: (t) => { const n = new FakeNode('#text'); n.textContent = String(t); return n; },
    createDocumentFragment: () => new FakeNode('#DOCUMENT-FRAGMENT'),
    getElementById: (id) => elementsById.get(id) || null,
    querySelector: (sel) => (sel === '#view-sessions' ? viewSessions : viewSessions.querySelector(sel)),
    querySelectorAll: (sel) => viewSessions.querySelectorAll(sel),
    addEventListener: () => {},
    removeEventListener: () => {},
  };

  globalThis.window = globalThis;
  globalThis.document = doc;
  globalThis.Node = FakeNode;
  globalThis.location = { pathname: '/sessions', search: '', hash: '' };
  Object.defineProperty(globalThis, 'navigator', {
    value: { userAgent: 'node', language: 'fr-FR' },
    writable: true,
    configurable: true,
  });
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {}, removeEventListener() {} });
  globalThis.addEventListener = () => {};
  globalThis.CustomEvent = class CustomEvent { constructor(type, init) { this.type = type; this.detail = init?.detail; } };
  globalThis.Event = class Event { constructor(type) { this.type = type; } };
  globalThis.requestAnimationFrame = (fn) => { fn(); return 1; };
  globalThis.fetch = async () => ({
    ok: true,
    status: 200,
    headers: { get: () => 'application/json' },
    json: async () => ({}),
    text: async () => '{}',
  });
}

function restoreDomEnv() {
  for (const k of GLOBAL_KEYS) {
    if (savedGlobals[k]) Object.defineProperty(globalThis, k, savedGlobals[k]);
    else delete globalThis[k];
  }
  I.setAppLanguage('fr');
}

beforeEach(() => {
  installDomEnv();
});

afterEach(() => {
  restoreDomEnv();
});

function buildSyntheticDataset(sessionCount, threadCount) {
  const threads = Array.from({ length: threadCount }, (_, j) => ({
    id: 1000 + j,
    subject: `Synthetic thread ${j}`,
    recent: j % 7,
    last_activity_at: new Date(Date.UTC(2026, 11, 1, 0, j % 60, 0)).toISOString(),
    sessions: [
      { session_id: 1 + (j % sessionCount), recent: (j % 4) + 1 },
      { code: `c-${1 + ((j + 3) % sessionCount)}`, recent: j % 3 },
    ],
  }));

  const sessions = Array.from({ length: sessionCount }, (_, i) => {
    const id = i + 1;
    const t1 = threads[i % threadCount];
    const t2 = threads[(i * 7 + 13) % threadCount];
    const open = i % 10 === 0
      ? [{ id: 99999 + i, subject: null, participating: false }]
      : [
          { id: t1.id, subject: t1.subject, participating: true },
          { id: t2.id, subject: i % 5 === 0 ? null : t2.subject, participating: i % 2 === 0 },
          { id: 88888 + i, subject: 'Ignored', participating: false },
        ];
    return {
      id,
      code: `c-${id}`,
      role: `worker-${id}`,
      repo: `repo-${i % 6}`,
      machine: `host-${i % 4}`,
      agent_type: 'claude',
      state: i % 3 === 0 ? 'busy' : 'listening',
      ended_at: null,
      metrics: null,
      threads: { open },
    };
  });

  return { sessions, threads };
}

test('O(S + T) thread index matches groupByThread on 300 sessions x 200 overview threads in one pass', async () => {
  const { sessions, threads } = buildSyntheticDataset(300, 200);
  const index = P.indexOverviewThreads(threads);
  assert.equal(index.size, 200);

  for (const s of sessions) {
    const [expectedGroup] = P.groupByThread([s], threads);
    const actual = P.resolveSessionThread(s, index);
    assert.deepEqual(actual ? { id: actual.id, subject: actual.subject } : null, expectedGroup.fil,
      `session ${s.id} must resolve identically to groupByThread`);
  }

  const B = await import(web('js/sessions/sessions-board-pure.ts'));
  const { board } = await import(web('js/sessions/sessions-board.ts'));
  let viewReads = 0;
  const ctx = {
    selected: new Set(),
    checkable: () => true,
    endRequested: () => false,
    render: () => {},
    getSetView: () => {
      viewReads += 1;
      return { window: { threads, sessions: [] } };
    },
  };
  const order = B.orderBoard(null, sessions, 'project', 'activity');
  const rows = B.boardRows(order, sessions, 'project');
  const columns = B.boardColumns(sessions);
  const el = board(ctx, {
    rows,
    columns,
    sessions,
    view: 'project',
    sort: 'activity',
    focused: null,
    searching: false,
    linkedRow: null,
  }, { focus: () => {}, thread: () => {}, end: () => {} });

  assert.equal(viewReads, 1, 'board() must read overview threads once per render, not once per chip');
  const chips = findAll(el, (n) => n.classList.contains('sb-chip'));
  assert.equal(chips.length, 300);

  const byId = new Map(sessions.map((s) => [s.id, s]));
  for (const chip of chips) {
    const s = byId.get(Number(chip.dataset.id));
    const [expectedGroup] = P.groupByThread([s], threads);
    const expectedText = !expectedGroup.fil
      ? I.tp('ss.no_open_thread')
      : (expectedGroup.fil.subject || I.tp('ss.thread_n', { id: expectedGroup.fil.id }));
    const subjNode = findAll(chip, (n) => n.classList.contains('sb-subject'))[0];
    assert.equal(textOf(subjNode), expectedText);
  }
});

test('render() short-circuits on unchanged polls and rebuilds when data, filter, selection, focus or language changes', async () => {
  const { sessions, threads } = buildSyntheticDataset(12, 6);
  let snapshot = {
    sessions: structuredClone(sessions),
    machines: [],
    threads: [],
    unread: { total: 0 },
    active: true,
  };
  let overview = { window: { sessions: [], threads: structuredClone(threads) }, machines: [], threads: [], handoffs: [] };

  globalThis.fetch = async (url) => {
    const path = String(url);
    const body = path.startsWith('/api/v3/ui/sessions') ? snapshot
      : path.startsWith('/api/v3/ui/overview') ? overview
        : { sessions: [], threads: [], machines: [] };
    return {
      ok: true,
      status: 200,
      headers: { get: () => 'application/json' },
      json: async () => structuredClone(body),
      text: async () => JSON.stringify(body),
    };
  };

  const { loadSessions } = await import(web('js/sessions/sessions.ts?world=perf-3769'));
  const viewSessions = elementsById.get('view-sessions');
  const currentTable = () => findAll(viewSessions, (n) => n.classList.contains('sb-table'))[0];

  await loadSessions(true);
  const table1 = currentTable();
  assert.ok(table1, 'initial render must mount the board table');

  await loadSessions(false);
  assert.equal(currentTable(), table1, 'unchanged poll must short-circuit render() and preserve DOM nodes');

  snapshot.sessions[0].state = snapshot.sessions[0].state === 'busy' ? 'listening' : 'busy';
  await loadSessions(false);
  const table2 = currentTable();
  assert.notEqual(table2, table1, 'session state change must trigger re-render');

  await loadSessions(false);
  assert.equal(currentTable(), table2, 'subsequent unchanged poll must short-circuit again');

  const searchInput = findAll(viewSessions, (n) => n.classList.contains('sb-search'))[0];
  searchInput.value = 'worker-1';
  searchInput.listeners.input[0]();
  const table3 = currentTable();
  assert.notEqual(table3, table2, 'search filter change must trigger re-render');
  searchInput.value = '';
  searchInput.listeners.input[0]();
  const table4 = currentTable();

  const firstSlot = findAll(viewSessions, (n) => n.classList.contains('ss-slot'))[0];
  firstSlot.checked = true;
  firstSlot.listeners.change[0]();
  const table5 = currentTable();
  assert.notEqual(table5, table4, 'selection change must trigger re-render');

  const nameBtn = findAll(viewSessions, (n) => n.classList.contains('sb-name'))[0];
  nameBtn.listeners.click[0]();
  const table6 = currentTable();
  assert.notEqual(table6, table5, 'focus change must trigger re-render');

  await loadSessions(false);
  assert.equal(currentTable(), table6, 'unchanged poll with active selection/focus must short-circuit');

  I.setAppLanguage('en');
  await loadSessions(false);
  const table7 = currentTable();
  assert.notEqual(table7, table6, 'language change must trigger re-render');
});

test('sessionsRenderSignature captures relative restText ticks and strip replacement', () => {
  const base = {
    data: { sessions: [{ id: 1, state: 'hibernated' }] },
    overviewWindow: { threads: [], sessions: [] },
    ended: false,
    endedPage: 1,
    view: 'project',
    sortBy: 'activity',
    search: '',
    stateShown: '',
    focused: null,
    pathMachine: null,
    selected: [],
    requested: [],
    stripId: 0,
    phone: false,
    lang: 'fr',
    restTexts: [[1, '4 min']],
  };
  const sig1 = P.sessionsRenderSignature(base);
  const sig2 = P.sessionsRenderSignature({ ...base, restTexts: [[1, '4 min']] });
  const sig3 = P.sessionsRenderSignature({ ...base, restTexts: [[1, '5 min']] });
  const sigStrip1 = P.sessionsRenderSignature({ ...base, stripId: 1 });
  const sigStrip2 = P.sessionsRenderSignature({ ...base, stripId: 2 });
  assert.equal(sig1, sig2);
  assert.notEqual(sig1, sig3);
  assert.notEqual(sig1, sigStrip1);
  assert.notEqual(sigStrip1, sigStrip2);
});
