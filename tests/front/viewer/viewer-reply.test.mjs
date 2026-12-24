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

/** Runs `run(mount, store)` on a fake page; `mount` builds a viewer's reply over three images. */
async function onFakePage(run) {
  const saved = { document: globalThis.document, Node: globalThis.Node, localStorage: globalThis.localStorage };
  const store = new Map();
  globalThis.Node = FakeNode;
  globalThis.localStorage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v), removeItem: (k) => store.delete(k) };
  globalThis.document = { createElement: (t) => new FakeNode(t), createElementNS: (_n, t) => new FakeNode(t),
    createTextNode: () => new FakeNode('#text'), addEventListener() {}, querySelector: () => null,
    querySelectorAll: () => [], documentElement: new FakeNode('html') };
  try {
    const { createReply } = await import('../../../web/js/viewer/viewer-reply.js');
    const images = [{ id: 1, message_id: 41 }, { id: 2, message_id: 42 }, { id: 3 }];
    const mount = (send, tid = 7) => {
      const root = new FakeNode('div');
      let i = 0;
      const reply = createReply({ tid, getItem: () => images[i], getRoot: () => root, measure() {}, send });
      const [, body] = reply.el.children;
      const [input, button, status] = body.children;
      const show = (n) => { i = n; reply.update(); };
      const type = (text) => { input.value = text; input.fire('input'); };
      return { reply, root, input, button, status, show, type };
    };
    await run(mount, store);
  } finally {
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  }
}

const settle = () => new Promise((r) => setTimeout(r, 0));

test('a draft stays with its image and leaves only once sent', () => onFakePage(async (mount, store) => {
  let accept = false;
  const sent = [];
  const { reply, root, input, button, show, type } = mount(async (tid, image, text) => { sent.push([tid, image.id, text]); return accept; });
  show(0);
  assert.equal(reply.el.hidden, true);
  reply.open.fire('click');
  assert.equal(reply.el.hidden, false);
  assert.ok(root.classes.has('replying'));
  type('Move this button');

  show(1);
  assert.equal(input.value, '');
  show(2); // carried by no message: nothing to reply to
  assert.equal(reply.el.hidden, true);
  assert.equal(reply.open.hidden, true);
  show(0);
  assert.equal(input.value, 'Move this button');

  button.fire('click');
  await settle();
  assert.equal(input.value, 'Move this button', 'a refused reply is kept');
  accept = true;
  button.fire('click');
  await settle();
  assert.deepEqual(sent.at(-1), [7, 1, 'Move this button']);
  assert.equal(input.value, '');
  assert.equal(store.size, 0);
}));

test('closing and reopening during a send cannot send twice', () => onFakePage(async (mount) => {
  let answer;
  let posts = 0;
  const send = () => { posts++; return new Promise((r) => { answer = r; }); };
  const first = mount(send, 8);
  first.show(0);
  first.type('Once only');
  first.button.fire('click');

  const again = mount(send, 8); // the viewer closed, then opened on the same image
  again.show(0);
  assert.equal(again.input.value, 'Once only');
  assert.equal(again.button.disabled, true);
  again.button.fire('click');
  assert.equal(posts, 1);
  answer(true);
  await settle();
  assert.equal(again.input.value, '');
}));

test('a refusal that comes back after moving to another image shows on coming back', () => onFakePage(async (mount) => {
  let answer;
  const { reply, input, status, button, show, type } = mount((_tid, _image, _text, out) => new Promise((r) => {
    answer = () => { out.textContent = 'thread closed'; r(false); };
  }), 9);
  show(0);
  type('Too late');
  button.fire('click');
  show(1);
  answer();
  await settle();
  assert.equal(status.children.length, 0, 'not said on the other image');
  show(0);
  assert.equal(reply.el.hidden, false);
  assert.equal(input.value, 'Too late');
  assert.equal(status.children[0].textContent, 'thread closed');
}));
