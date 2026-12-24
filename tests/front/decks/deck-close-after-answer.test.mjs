// The deck closes once the server has confirmed its answer or its filing (#2449), and stays open
// with its error when the server refuses. The actions run against a small fake DOM and a
// stubbed fetch: no browser.
//
// COMMAND (from the repository root):
//   TZ=UTC node --test tests/front/decks/deck-close-after-answer.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';

import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';

class FakeNode {
  constructor(nodeType, tag = '#text') {
    this.nodeType = nodeType;
    this.tagName = String(tag).toUpperCase();
    this.children = [];
    this.parentNode = null;
    this.attrs = {};
    this.listeners = {};
    this.dataset = {};
    this.style = { setProperty() {} };
    this.classList = { add() {}, remove() {}, toggle() {}, contains: () => false };
    this.className = '';
    this.hidden = false;
    this.disabled = false;
    this.value = '';
    this._text = '';
  }
  get firstChild() { return this.children[0] || null; }
  get childNodes() { return this.children; }
  get textContent() { return this._text + this.children.map((c) => c.textContent).join(''); }
  set textContent(v) { this._text = String(v ?? ''); this.children = []; }
  appendChild(child) {
    if (child.parentNode) child.parentNode.removeChild(child);
    child.parentNode = this;
    this.children.push(child);
    return child;
  }
  removeChild(child) {
    const i = this.children.indexOf(child);
    if (i >= 0) this.children.splice(i, 1);
    child.parentNode = null;
    return child;
  }
  replaceChildren(...items) {
    for (const c of this.children) c.parentNode = null;
    this.children = [];
    for (const item of items) if (item) this.appendChild(item);
  }
  setAttribute(k, v) { this.attrs[k] = String(v); }
  getAttribute(k) { return k in this.attrs ? this.attrs[k] : null; }
  addEventListener(type, fn) { (this.listeners[type] ||= []).push(fn); }
  removeEventListener() {}
  focus() {}
  remove() { if (this.parentNode) this.parentNode.removeChild(this); }
  querySelector() { return null; }
  querySelectorAll() { return []; }
  contains() { return false; }
}

/** Installs the globals the deck modules touch; returns the function that restores them. */
function installFakeDom(fetchHandler) {
  const store = new Map();
  const storage = {
    getItem: (k) => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => store.set(k, String(v)),
    removeItem: (k) => store.delete(k),
    clear: () => store.clear(),
  };
  const noop = () => {};
  const document = {
    createElement: (tag) => new FakeNode(1, tag),
    createTextNode: (text) => { const n = new FakeNode(3); n._text = String(text); return n; },
    body: new FakeNode(1, 'body'),
    documentElement: new FakeNode(1, 'html'),
    activeElement: null,
    head: new FakeNode(1, 'head'),
    querySelector: () => null,
    querySelectorAll: () => [],
    getElementById: () => null,
    addEventListener: noop,
    removeEventListener: noop,
    dispatchEvent: noop,
  };
  const location = { href: 'http://odea.test/', pathname: '/', search: '', hash: '' };
  const history = { pushState: noop, replaceState: noop, back: noop };
  const matchMedia = () => ({ matches: false, addEventListener: noop, removeEventListener: noop });
  const requestAnimationFrame = (cb) => setTimeout(cb, 0);
  const globals = {
    window: { addEventListener: noop, removeEventListener: noop, dispatchEvent: noop, innerWidth: 1200, localStorage: storage, sessionStorage: storage, location, history, matchMedia, requestAnimationFrame },
    document,
    localStorage: storage,
    sessionStorage: storage,
    Node: FakeNode,
    location,
    history,
    innerWidth: 1200,
    matchMedia,
    addEventListener: noop,
    removeEventListener: noop,
    dispatchEvent: noop,
    getComputedStyle: () => ({}),
    requestAnimationFrame,
    cancelAnimationFrame: noop,
    fetch: async (url, opts = {}) => {
      const res = await fetchHandler(String(url), { ...opts, method: (opts.method || 'GET').toUpperCase() });
      return {
        ok: res.status < 400,
        status: res.status,
        headers: { get: () => 'application/json' },
        json: async () => res.body,
        text: async () => JSON.stringify(res.body),
      };
    },
  };
  const saved = {};
  for (const [k, v] of Object.entries(globals)) {
    saved[k] = globalThis[k];
    globalThis[k] = v;
  }
  return () => {
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  };
}

const CHOICES = [{ key: 'kept', label: 'Keep it' }, { key: 'to_redo', label: 'Redo it', resume: true }];
const panel = (id, status) => ({ id, type: 'text', content: 'A', status, choices: CHOICES });

/**
 * Runs `use` with the actions of a deck, `back` counted, every write recorded. `refuse` is the
 * status the server answers to a write: 200 confirms it.
 */
async function withDeck(refuse, use) {
  setAppLanguage('en');
  const posts = [];
  const restore = installFakeDom(async (url, opts) => {
    if (opts.method === 'POST') {
      posts.push({ url, body: opts.body ? JSON.parse(opts.body) : null });
      return refuse === 200 ? { status: 200, body: { id: 5, state: 'reviewed', comment: 'read' } } : { status: refuse, body: { error: 'refused', why: 'nope' } };
    }
    return { status: 200, body: { items: [] } };
  });
  try {
    const { createDeckActions } = await import('../../../web/js/decks/decks-screen-actions.js');
    let draft = '';
    const counts = { back: 0 };
    const state = {
      doc: { id: 5, nature: 'decide', title: 'Deck', question: 'Which one?', state: 'ready', pending_remarks: 0, pending_remark_ids: [] },
      blocks: [panel(1, 'kept'), panel(2, 'to_review')],
      busy: false,
      sending: new Set(),
      silentChoices: 0,
      unmounted: false,
      menu: false,
      mode: 'wide',
      human: null,
      next: null,
    };
    const lineState = new FakeNode(1, 'div');
    lineState.hidden = true; // the error line of the screen starts hidden
    const actions = createDeckActions({
      tid: 42,
      docId: 5,
      state,
      back: () => { counts.back += 1; },
      read: () => {},
      words: () => ({ Nom: 'Deck', ce: 'this deck' }),
      lineState,
      setBanner: () => {},
      signalDoc: () => {},
      draw: () => {},
      drawMenu: () => {},
      local: {},
      brs: { readDocument: () => draft, keepDocument: (_id, v) => { draft = v; }, garderDocument: (_id, v) => { draft = v; } },
      sendRemark: async () => {},
      afterBack: (then) => then(),
      box: new FakeNode(1, 'div'),
      canWrite: () => true,
      pinB: new FakeNode(1, 'button'),
      docActions: new FakeNode(1, 'div'),
    });
    await use({ actions, state, counts, lineState, posts, setDraft: (v) => { draft = v; } });
  } finally {
    restore();
  }
}

test('a confirmed "Send my answers" closes the deck once; a refused one keeps it open, with its error', async () => {
  await withDeck(200, async ({ actions, counts, lineState, posts, state }) => {
    await actions.exitPast();
    assert.equal(counts.back, 1, 'closed once');
    assert.equal(posts.length, 1, 'one feedback sent');
    assert.equal(lineState.hidden, true, 'no error shown');
    assert.equal(state.busy, false);
  });
  await withDeck(422, async ({ actions, counts, lineState, state }) => {
    await actions.exitPast();
    assert.equal(counts.back, 0, 'stays open');
    assert.equal(lineState.hidden, false, 'the refusal is shown');
    assert.equal(state.busy, false, 'the gesture is over, so the reader can send again');
  });
});

test('a remark sent with the answer closes the deck too', async () => {
  await withDeck(200, async ({ actions, counts, setDraft, state }) => {
    setDraft('one remark');
    await actions.exitPast();
    assert.equal(counts.back, 1);
    assert.equal(state.feedbackSent, true);
  });
});

test('"File without replying" closes the deck once the filing is confirmed; a refused filing keeps it open', async () => {
  await withDeck(200, async ({ actions, counts, state }) => {
    await actions.fileUnanswered(false);
    assert.equal(counts.back, 1, 'closed once');
    assert.equal(state.human && state.human.state, 'filed');
  });
  await withDeck(422, async ({ actions, counts, lineState, state }) => {
    await actions.fileUnanswered(false);
    assert.equal(counts.back, 0, 'stays open');
    assert.equal(lineState.hidden, false, 'the refusal is shown');
    assert.equal(state.human, null, 'not shown as filed');
  });
});
