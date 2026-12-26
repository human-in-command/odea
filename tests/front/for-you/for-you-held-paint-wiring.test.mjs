import test from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

const { dom } = installDom();
const handlers = {};
const flat = () => ({ matches: false, addEventListener() {}, removeEventListener() {} });
globalThis.window.matchMedia = flat;
globalThis.matchMedia = flat;
globalThis.window.addEventListener = (type, fn) => { (handlers[type] ||= []).push(fn); };
globalThis.addEventListener ??= () => {};
globalThis.Element ??= globalThis.Node;
globalThis.document.documentElement = { clientWidth: 1600, classList: { add() {}, remove() {}, toggle() {} }, dataset: {} };
globalThis.window.innerHeight = 900;
globalThis.window.dispatchEvent = () => true;
globalThis.CustomEvent ??= class { constructor(type) { this.type = type; } };
globalThis.ResizeObserver ??= class { observe() {} disconnect() {} };
globalThis.MutationObserver ??= class { observe() {} disconnect() {} };

const view = dom.makeEl('div');
view.setAttribute('id', 'view-pourtoi');
const proto = Object.getPrototypeOf(view);
proto.insertBefore = function insertBefore(node, ref) {
  if (node.parentNode) node.parentNode.removeChild(node);
  node.parentNode = this;
  const at = ref ? this.children.indexOf(ref) : -1;
  if (at < 0) this.children.push(node); else this.children.splice(at, 0, node);
  return node;
};
const app = dom.makeEl('div');
app.hidden = false;
globalThis.document.querySelector = (sel) => (sel === '#view-pourtoi' ? view : sel === '#app' ? app
  : sel.startsWith('#view-pourtoi ') ? view.querySelector(sel.slice('#view-pourtoi '.length)) : null);

const { setCurrent } = await import('../../../web/js/shell/state.js');
const FY = await import('../../../web/js/for-you/for-you.js');

const data = (text) => ({
  questions: [{ request_id: 7, thread_id: 7, thread_subject: 's', author_handle: 'agent@host', content: text,
    created_at: '2026-12-25T00:00:00Z' }],
  decks: [],
  threads: [],
});

test('a read during the press of Send is drawn once the press is over', async () => {
  setCurrent('pourtoi');
  try {
    await FY.refreshForYou(true, undefined, Promise.resolve(data('before')));
    view.dispatchEvent({ type: 'pointerdown' });
    await FY.refreshForYou(undefined, undefined, Promise.resolve(data('after')));
    assert.ok(!view.textContent.includes('after'), 'not drawn under the press');
    for (const f of handlers.pointerup || []) f({ type: 'pointerup' });
    await new Promise((r) => setTimeout(r, 900));
    assert.ok(view.textContent.includes('after'), 'drawn once the press is over');
  } finally {
    FY.forgetForYou();
  }
});
