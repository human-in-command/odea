// The remark count of a card line ("N blocks · N remarks") is served by the server
// (`remarks`, computed in SQL) — opening a thread no longer re-reads messages
// in pages of 200.
//
// COMMAND (from the repository root):
//   node --test tests/front/documents/remarks-rail.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';

import * as P from '../../../web/js/documents/documents-pure.js';

function makeFakeDom() {
  class FakeNode {
    constructor() {
      this.children = [];
      this._textContent = '';
    }
    get textContent() {
      if (this.nodeType === 3) return this._textContent;
      return this._textContent + this.children.map((c) => c.textContent).join('');
    }
    set textContent(v) {
      this._textContent = String(v ?? '');
      this.children = [];
    }
    appendChild(child) {
      this.children.push(child);
      return child;
    }
    insertBefore(child, ref) {
      const idx = ref ? this.children.indexOf(ref) : -1;
      if (idx >= 0) this.children.splice(idx, 0, child);
      else this.children.push(child);
      return child;
    }
    get firstChild() { return this.children[0] || null; }
    append(...nodes) {
      for (const n of nodes) {
        if (n == null || n === false) continue;
        this.appendChild(n instanceof FakeNode ? n : createTextNode(String(n)));
      }
    }
  }
  const createTextNode = (t) => Object.assign(new FakeNode(), { nodeType: 3, textContent: String(t) });
  function makeEl(tag) {
    const el = new FakeNode();
    el.nodeType = 1;
    el.tagName = tag.toUpperCase();
    el.attrs = {};
    el.dataset = {};
    el.style = {};
    el.className = '';
    el.hidden = false;
    el.setAttribute = (k, v) => { el.attrs[k] = String(v); };
    el.getAttribute = (k) => (k in el.attrs ? el.attrs[k] : null);
    el.addEventListener = () => {};
    el.querySelector = () => null;
    el.querySelectorAll = () => [];
    return el;
  }
  return {
    Node: FakeNode,
    makeEl,
    document: {
      createElement: makeEl,
      createElementNS: (_ns, tag) => makeEl(tag),
      createTextNode,
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener: () => {},
    },
  };
}

// -- documents.js: opening a thread loads documents/attachments/decks without reading messages --

test('loadDocuments fetches documents, attachments, and decks without querying /messages or before=', async () => {
  const dom = makeFakeDom();
  const prevDoc = globalThis.document;
  const prevWin = globalThis.window;
  const prevNode = globalThis.Node;
  const prevFetch = globalThis.fetch;
  const prevAdd = globalThis.addEventListener;
  const prevLocalStorage = globalThis.localStorage;

  const calls = [];
  globalThis.Node = dom.Node;
  globalThis.document = dom.document;
  globalThis.window = {
    addEventListener: () => {},
    removeEventListener: () => {},
    matchMedia: () => ({ matches: false, addEventListener: () => {}, removeEventListener: () => {} }),
  };
  if (!globalThis.addEventListener) globalThis.addEventListener = () => {};
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  globalThis.fetch = async (url) => {
    calls.push(String(url));
    if (String(url).includes('/decks')) {
      return {
        ok: true,
        status: 200,
        headers: new Headers({ 'content-type': 'application/json' }),
        json: async () => ({
          items: [{ id: 3, title: 'Deck', created_at: '2026-10-01T10:00:00Z', modified_at: '2026-10-09T12:00:00Z', block_count: 4, remarks: 7 }],
        }),
      };
    }
    return {
      ok: true,
      status: 200,
      headers: new Headers({ 'content-type': 'application/json' }),
      json: async () => ({ items: [] }),
    };
  };

  try {
    const state = await import('../../../web/js/shell/state.js');
    const { loadDocuments } = await import('../../../web/js/documents/documents.js');
    state.setThreadId(42);
    const rail = dom.makeEl('div');
    await loadDocuments(rail, { id: 42 });

    assert.ok(calls.some((u) => u.includes('/api/v3/threads/42/documents?')));
    assert.ok(calls.some((u) => u.includes('/api/v3/threads/42/attachments?')));
    assert.ok(calls.some((u) => u.includes('/api/v3/threads/42/decks?')));
    assert.equal(calls.some((u) => u.includes('/messages')), false);
    assert.equal(calls.some((u) => u.includes('before=')), false);
    assert.ok(rail.children.length > 0);
  } finally {
    if (prevDoc === undefined) delete globalThis.document; else globalThis.document = prevDoc;
    if (prevWin === undefined) delete globalThis.window; else globalThis.window = prevWin;
    if (prevNode === undefined) delete globalThis.Node; else globalThis.Node = prevNode;
    if (prevFetch === undefined) delete globalThis.fetch; else globalThis.fetch = prevFetch;
    if (prevAdd === undefined) delete globalThis.addEventListener; else globalThis.addEventListener = prevAdd;
    if (prevLocalStorage === undefined) delete globalThis.localStorage; else globalThis.localStorage = prevLocalStorage;
  }
});

// -- documents-pure.js: the line carries the count ----------------------------------------------

const doc = (id, created_at) => ({ id, title: `doc ${id}`, created_at, author: { name: 'a' },
  remarks: 3 });
const trv = (id, modified_at) => ({ id, title: `travail ${id}`, created_at: '2026-10-01T10:00:00Z',
  modified_at, block_count: 4, owner: { name: 'agent' }, remarks: 7 });

test('merge: lines carry the served count (remarks)', () => {
  const t = P.merge(null, null, [{ ...trv(3, '2026-10-09T12:00:00Z'), nature: 'read' }]);
  assert.equal(t[0].remarks, 7);
  const d = P.merge([doc(1, '2026-10-09T10:00:00Z')], null, []);
  assert.equal(d[0].remarks, 3);
});

test('merge: an older server without the field does not carry it', () => {
  const l = P.merge([{ id: 1, title: 'x', created_at: '2026-10-09T10:00:00Z' }], null,
    [{ id: 3, title: 'y', created_at: '2026-10-01T10:00:00Z', modified_at: null, block_count: 1 }]);
  assert.equal(l[0].remarks, undefined);
  assert.equal(l[1].remarks, undefined);
});

test('remarkSummaries: total for each line, 0 without field', () => {
  const l = P.merge(null, null, [trv(3, '2026-10-09T12:00:00Z'),
    { id: 4, title: 'x', created_at: '2026-10-08T10:00:00Z', block_count: 1 }]);
  const b = P.remarkSummaries(l);
  assert.equal(b.get('t3').total, 7);
  assert.equal(b.get('t4').total, 0);
  assert.equal(P.remarkSummaries([]).size, 0);
  assert.equal(P.remarkSummaries(null).size, 0);
});
