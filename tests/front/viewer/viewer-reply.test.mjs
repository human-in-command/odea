// Replying to an image without leaving full screen: a started text is kept per image, and is
// dropped only once the thread has accepted it.
//
// COMMAND (from the repository root):
//   node --test tests/front/viewer/viewer-reply.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';

class FakeNode {
  constructor(tag = '') {
    this.tagName = tag; this.children = []; this.attributes = {}; this.listeners = {}; this.value = '';
    this.classes = new Set();
    this.classList = { toggle: (c, on) => { if (on) this.classes.add(c); else this.classes.delete(c); }, remove: (c) => this.classes.delete(c) };
  }
  setAttribute(k, v) { this.attributes[k] = String(v); if (k === 'hidden') this.hidden = true; }
  addEventListener(type, f) { this.listeners[type] = f; }
  appendChild(c) { this.children.push(c); return c; }
  append(...cs) { cs.forEach((c) => this.appendChild(c)); }
  removeChild(c) { this.children.splice(this.children.indexOf(c), 1); }
  get firstChild() { return this.children[0] || null; }
  focus() {}
  fire(type) { return this.listeners[type]?.({ stopPropagation() {}, preventDefault() {} }); }
}

test('a draft stays with its image and leaves only once sent', async () => {
  const saved = { document: globalThis.document, Node: globalThis.Node, localStorage: globalThis.localStorage };
  const store = new Map();
  globalThis.Node = FakeNode;
  globalThis.localStorage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v), removeItem: (k) => store.delete(k) };
  globalThis.document = { createElement: (t) => new FakeNode(t), createElementNS: (_n, t) => new FakeNode(t),
    createTextNode: () => new FakeNode('#text'), addEventListener() {}, querySelector: () => null,
    querySelectorAll: () => [], documentElement: new FakeNode('html') };
  try {
    const { createReply } = await import('../../../web/js/viewer/viewer-reply.js');
    const root = new FakeNode('div');
    const images = [{ id: 1, message_id: 41 }, { id: 2, message_id: 42 }, { id: 3 }];
    let i = 0;
    let accept = false;
    const sent = [];
    const reply = createReply({ tid: 7, getItem: () => images[i], getRoot: () => root, measure() {},
      send: async (tid, image, text) => { sent.push([tid, image.id, text]); return accept; } });
    const [, body] = reply.el.children;
    const [input, send] = body.children;
    const show = (n) => { i = n; reply.update(); };

    show(0);
    assert.equal(reply.el.hidden, true);
    reply.open.fire('click');
    assert.equal(reply.el.hidden, false);
    assert.ok(root.classes.has('replying'));
    input.value = 'Move this button';
    input.fire('input');

    show(1);
    assert.equal(input.value, '');
    show(2); // carried by no message: nothing to reply to
    assert.equal(reply.el.hidden, true);
    assert.equal(reply.open.hidden, true);
    show(0);
    assert.equal(input.value, 'Move this button');

    await send.fire('click');
    await new Promise((r) => setTimeout(r, 0));
    assert.equal(input.value, 'Move this button', 'a refused reply is kept');
    accept = true;
    await send.fire('click');
    await new Promise((r) => setTimeout(r, 0));
    assert.deepEqual(sent.at(-1), [7, 1, 'Move this button']);
    assert.equal(input.value, '');
    assert.equal(store.size, 0);
  } finally {
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  }
});
