import assert from 'node:assert/strict';
import test from 'node:test';

const STATIC = new URL('../../../web/', import.meta.url).href;

class MockNode {
  constructor() {
    this.nodeType = 1;
    this.children = [];
    this.parentNode = null;
  }
}

function makeDom() {
  class MockElement extends MockNode {
    constructor(tag) {
      super();
      this.tagName = String(tag).toUpperCase();
      this._listeners = new Map();
      this._attrs = new Map();
      this._classes = new Set();
      this.style = { setProperty: () => {} };
      this.dataset = {};
      this.hidden = false;
      this.disabled = false;
      this._text = '';
      this.classList = {
        add: (...cs) => cs.forEach((c) => this._classes.add(c)),
        remove: (...cs) => cs.forEach((c) => this._classes.delete(c)),
        contains: (c) => this._classes.has(c),
        toggle: (c, f) => (f === undefined ? (this._classes.has(c) ? (this._classes.delete(c), false) : (this._classes.add(c), true)) : (f ? (this._classes.add(c), true) : (this._classes.delete(c), false))),
      };
    }
    get id() { return this._attrs.get('id') || ''; }
    set id(v) { this._attrs.set('id', String(v)); }
    get className() { return [...this._classes].join(' '); }
    set className(v) { this._classes.clear(); String(v || '').split(/\s+/).filter(Boolean).forEach((c) => this._classes.add(c)); }
    get firstChild() { return this.children[0] || null; }
    get isConnected() { return this === body || Boolean(this.parentNode && this.parentNode.isConnected); }
    get textContent() { return this._text + this.children.map((c) => c.textContent).join(''); }
    set textContent(v) { this.children = []; this._text = String(v ?? ''); }
    appendChild(c) {
      if (!c) return c;
      c.parentNode = this;
      this.children.push(c);
      return c;
    }
    append(...cs) { cs.forEach((c) => this.appendChild(c)); }
    removeChild(c) {
      this.children = this.children.filter((x) => x !== c);
      if (c) c.parentNode = null;
      return c;
    }
    replaceChildren(...cs) { this.children = []; this._text = ''; cs.forEach((c) => this.appendChild(c)); }
    remove() {
      if (this.parentNode) {
        this.parentNode.children = this.parentNode.children.filter((x) => x !== this);
        this.parentNode = null;
      }
    }
    setAttribute(k, v) {
      if (k === 'class') this.className = v;
      else this._attrs.set(k, String(v));
    }
    getAttribute(k) { return k === 'class' ? this.className : (this._attrs.get(k) ?? null); }
    removeAttribute(k) { this._attrs.delete(k); }
    addEventListener(ev, fn) {
      if (!this._listeners.has(ev)) this._listeners.set(ev, []);
      this._listeners.get(ev).push(fn);
    }
    removeEventListener(ev, fn) {
      if (!this._listeners.has(ev)) return;
      this._listeners.set(ev, this._listeners.get(ev).filter((f) => f !== fn));
    }
    dispatchEvent(ev) {
      const list = this._listeners.get(ev.type) || [];
      for (const fn of list) fn(ev);
    }
    click() { if (this.disabled || this.getAttribute?.('disabled') != null) return; this.dispatchEvent({ type: 'click', stopPropagation: () => {}, preventDefault: () => {} }); }
    focus() { doc.activeElement = this; }
    contains(other) {
      let cur = other;
      while (cur) { if (cur === this) return true; cur = cur.parentNode; }
      return false;
    }
    closest() { return null; }
    getBoundingClientRect() { return { top: 0, left: 0, right: 20, bottom: 20, width: 20, height: 20 }; }
    querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
    querySelectorAll(sel) {
      const out = [];
      const parts = sel.trim().split(/\s+/);
      const matchOne = (n, s) => {
        if (s.startsWith('#')) return n._attrs && n._attrs.get('id') === s.slice(1);
        return s.split('.').filter(Boolean).every((cls) => n.classList && n.classList.contains(cls));
      };
      const walk = (n) => {
        for (const c of n.children || []) {
          if (parts.length === 1 && matchOne(c, parts[0])) out.push(c);
          walk(c);
        }
      };
      if (parts.length > 1) {
        const roots = this.querySelectorAll(parts[0]);
        const rest = parts.slice(1).join(' ');
        for (const r of roots) out.push(...r.querySelectorAll(rest));
        return out;
      }
      walk(this);
      return out;
    }
  }
  const makeEl = (tag) => new MockElement(tag);
  const body = makeEl('body');
  const doc = {
    body,
    documentElement: makeEl('html'),
    activeElement: null,
    createElement: makeEl,
    createElementNS: (_ns, tag) => makeEl(tag),
    createTextNode: (t) => Object.assign(new MockNode(), { nodeType: 3, textContent: String(t ?? ''), children: [] }),
    querySelector: (sel) => body.querySelector(sel),
    querySelectorAll: (sel) => body.querySelectorAll(sel),
    getElementById: (id) => body.querySelector(`#${id}`),
    addEventListener: () => {},
    removeEventListener: () => {},
  };
  return { doc, body };
}

async function withMockDom(fn) {
  const prevNode = globalThis.Node;
  const prevDoc = globalThis.document;
  const prevWin = globalThis.window;
  const prevLoc = globalThis.location;
  const prevFetch = globalThis.fetch;
  const prevStorage = globalThis.localStorage;
  const prevAdd = globalThis.addEventListener;
  const prevRem = globalThis.removeEventListener;
  const prevMatch = globalThis.matchMedia;
  const { doc, body } = makeDom();
  globalThis.Node = MockNode;
  globalThis.document = doc;
  globalThis.location = { origin: 'http://localhost', pathname: '/', hash: '' };
  globalThis.window = {
    innerWidth: 1200,
    innerHeight: 800,
    location: globalThis.location,
    addEventListener: () => {},
    removeEventListener: () => {},
    matchMedia: () => ({ matches: false, addEventListener: () => {}, removeEventListener: () => {} }),
  };
  globalThis.matchMedia = globalThis.window.matchMedia;
  globalThis.addEventListener = () => {};
  globalThis.removeEventListener = () => {};
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  globalThis.fetch = async () => ({
    ok: true,
    status: 200,
    headers: new Headers({ 'content-type': 'application/json' }),
    json: async () => ({ sessions: [], items: [] }),
  });
  try {
    await fn({ doc, body });
  } finally {
    globalThis.Node = prevNode;
    globalThis.document = prevDoc;
    globalThis.window = prevWin;
    globalThis.location = prevLoc;
    globalThis.fetch = prevFetch;
    globalThis.localStorage = prevStorage;
    globalThis.addEventListener = prevAdd;
    globalThis.removeEventListener = prevRem;
    globalThis.matchMedia = prevMatch;
  }
}

test('all ⋯ menus pass { title, items } so .gs-menu-title renders', async () => {
  await withMockDom(async ({ doc, body }) => {
    const { setCurrentUser } = await import(STATIC + 'js/shell/state.ts');
    const { closeMenu } = await import(STATIC + 'js/sessions/session-actions.ts');
    const { peopleCard } = await import(STATIC + 'js/participants/participants.ts');
    const { createDrawerCells } = await import(STATIC + 'js/machines/machines-cells-drawer.ts');
    const { renderOvThreads } = await import(STATIC + 'js/network/network-panels.ts');
    const { loadSessions } = await import(STATIC + 'js/sessions/sessions.ts');
    const { tp } = await import(STATIC + 'js/i18n/i18n-pure.ts');

    setCurrentUser({ id: 1, login: 'alex', display_name: 'Alex' });
    const teamCard = peopleCard({
      id: 42,
      state: 'open',
      scope: 'team',
      me_participant: true,
      participants: [
        { handle: 'alex', name: 'Alex', agent_type: 'human', is_me: true },
        { id: 9, session_id: 101, session_code: 'abcd', session_role: 'Reviewer', handle: 'bot@host-a', agent_type: 'claude' },
      ],
    });
    teamCard.querySelector('.ppl-you-pill').click();
    await new Promise((r) => setTimeout(r, 0));
    assert.ok(body.querySelectorAll('.gs-menu-title').map((el) => el.textContent).some((t) => t.includes('Alex')));

    const pplMenus = teamCard.querySelectorAll('.ppl .gs-more');
    pplMenus[0].click();
    await new Promise((r) => setTimeout(r, 0));
    assert.ok(body.querySelectorAll('.gs-menu-title').map((el) => el.textContent).includes(tp('ppl.you_in_thread')));

    pplMenus[1].click();
    await new Promise((r) => setTimeout(r, 0));
    assert.ok(body.querySelectorAll('.gs-menu-title').map((el) => el.textContent).includes('Reviewer'));

    const drawer = createDrawerCells({ openMachineTab: () => {}, connectView: {} });
    drawer.machineMenu({ id: 'm1', name: 'host-a', health: 'online', host: { sessions: [] } }, { tokensList: [] }).click();
    await new Promise((r) => setTimeout(r, 0));
    assert.ok(body.querySelectorAll('.gs-menu-title').map((el) => el.textContent).includes('host-a'));

    const ovScene = doc.createElement('div');
    ovScene.id = 'overview-scene';
    body.appendChild(ovScene);
    const ovPanel = doc.createElement('div');
    ovPanel.id = 'ov-threads-panel';
    body.appendChild(ovPanel);
    renderOvThreads({
      sessions: [{
        session_id: 201,
        agent_handle: 'worker@host-a',
        code: 'wxyz',
        role: 'Builder',
        machine: 'host-a',
        agent_type: 'claude',
        state: 'working',
        last_activity_at: '2026-12-25T10:00:00Z',
      }],
      threads: [],
      thresholds: {},
    }, {
      getOvSessSel: () => 201,
      getOvSessUi: () => null,
      getStripSheet: () => null,
      getOvThreadSel: () => null,
      clearSessSel: () => {},
      clearThreadSel: () => {},
      periodLabel: () => '3 h',
      openOvSessionSheet: () => {},
      setStripSheet: () => {},
      redrawThreadsPanel: () => {},
      oneProposeForOne: () => {},
      recentsText: () => '',
    });
    ovPanel.querySelector('.gs-more').click();
    await new Promise((r) => setTimeout(r, 0));
    assert.ok(body.querySelectorAll('.gs-menu-title').map((el) => el.textContent).some((t) => t.includes('Builder')));

    const sessView = doc.createElement('div');
    sessView.id = 'view-sessions';
    body.appendChild(sessView);
    globalThis.fetch = async (url) => {
      const u = String(url);
      const payload = u.includes('/ui/sessions')
        ? { sessions: [{ id: 301, code: 'qrst', handle: 'runner@host-a', role: 'Runner', machine: 'host-a', agent_type: 'claude', state: 'ended', ended_at: '2026-12-25T10:00:00Z', threads: { open: [], closed: [] } }] }
        : (u.includes('/ui/overview') ? { window: { sessions: [] } } : {});
      return {
        ok: true,
        status: 200,
        headers: new Headers({ 'content-type': 'application/json' }),
        json: async () => payload,
      };
    };
    await loadSessions(true);
    sessView.querySelector('.sb-ended').click();
    sessView.querySelector('.gs-more').click();
    await new Promise((r) => setTimeout(r, 0));
    assert.ok(body.querySelectorAll('.gs-menu-title').map((el) => el.textContent).some((t) => t.includes('Runner')));
    closeMenu();
  });
});

test('fileCard suppression() receives { title: p.name } for aria-label and confirmation question', async () => {
  await withMockDom(async ({ doc }) => {
    globalThis.fetch = async () => ({
      ok: true,
      status: 200,
      headers: new Headers({ 'content-type': 'application/json' }),
      json: async () => ({
        items: [{
          id: 77,
          name: 'devis-final.pdf',
          type: 'application/pdf',
          size: 2048,
          message_id: 901,
          author: 'alex',
          created_at: '2026-12-25T10:00:00Z',
        }],
        total: 1,
      }),
    });

    const { mountFiles } = await import(STATIC + 'js/documents/documents-screen-views.ts');
    const corps = doc.createElement('div');
    const layer = { tid: 10, ref: 'files', corps, archivees: false };
    await mountFiles({
      getLayer: () => layer,
      readThread: async () => ({ id: 10, state: 'open', participants: [] }),
      threadHuman: () => true,
    });

    const delBtn = corps.querySelector('.doc-del-b');
    assert.ok(delBtn, 'expected .doc-del-b button');
    const aria = delBtn.getAttribute('aria-label') || '';
    assert.ok(aria.includes('devis-final.pdf'), `expected file name in aria-label, got "${aria}"`);
    assert.ok(!aria.includes('undefined'), `unexpected "undefined" in aria-label: "${aria}"`);

    const delQuestion = corps.querySelector('.doc-del-q');
    assert.ok(delQuestion, 'expected .doc-del-q confirmation text');
    assert.ok(delQuestion.textContent.includes('devis-final.pdf'), `expected file name in question, got "${delQuestion.textContent}"`);
    assert.ok(!delQuestion.textContent.includes('undefined'), `unexpected "undefined" in question: "${delQuestion.textContent}"`);
    await new Promise((r) => setTimeout(r, 20));
  });
});

test('messages-events.js reads l.key (not l.cle) in threadDocsSignature', async () => {
  await withMockDom(async ({ doc, body }) => {
    const { createEventPills } = await import(STATIC + 'js/messages/messages-events.ts');
    const messagesBox = doc.createElement('div');
    messagesBox.className = 'messages';
    const pillNode = doc.createElement('div');
    pillNode.className = 'msg-sys evt-document';
    pillNode.dataset = { mid: '1', docStatut: 'stale' };
    let replaced = 0;
    pillNode.replaceWith = () => { replaced += 1; };
    messagesBox.appendChild(pillNode);
    body.appendChild(messagesBox);

    const msg = {
      id: 1,
      thread_id: 55,
      kind: 'system',
      event: 'document',
      event_data: { document_id: 42, title: 'Plan' },
      created_at: '2026-12-25T10:00:00Z',
    };
    const pills = createEventPills({
      getMsgsById: () => new Map([[1, msg]]),
      renderText: () => [],
      renderMessageEl: () => doc.createElement('div'),
    });
    pills.refreshPillsDocuments(55, [{ key: 'd42', id: 42, genre: 'texte', title: 'Plan', nature: 'read', audience: 'human' }]);
    assert.equal(replaced, 1);

    pills.refreshPillsDocuments(55, [{ key: 'd43', id: 42, genre: 'texte', title: 'Plan', nature: 'read', audience: 'human' }]);
    assert.equal(replaced, 2, 'expected key change to invalidate threadDocsSignature');
  });
});
