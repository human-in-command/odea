import test from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

const data = (text) => ({
  questions: [{ request_id: 7, thread_id: 7, thread_subject: 's', author_handle: 'agent@host', content: text,
    created_at: '2026-12-25T00:00:00Z' }],
  decks: [],
  threads: [],
});

test('a read during the press of Send is drawn once the press is over', async (t) => {
  const extraKeys = ['matchMedia', 'addEventListener', 'Element', 'CustomEvent', 'ResizeObserver', 'MutationObserver'];
  const saved = Object.fromEntries(extraKeys.map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]));
  const { dom, restore } = installDom();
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

  const { ptState } = await import('../../../web/js/for-you/for-you-shared.ts');
  const savedCallbacks = { ...ptState.callbacks };
  let FY = null;
  t.mock.timers.enable({ apis: ['setTimeout'] });
  try {
    const { setCurrent } = await import('../../../web/js/shell/state.ts');
    FY = await import('../../../web/js/for-you/for-you.ts?world=for-you-held-paint');
    setCurrent('pourtoi');
    await FY.refreshForYou(true, undefined, Promise.resolve(data('before')));
    view.dispatchEvent({ type: 'pointerdown' });
    await FY.refreshForYou(undefined, undefined, Promise.resolve(data('after')));
    assert.ok(!view.textContent.includes('after'), 'not drawn under the press');
    for (const f of handlers.pointerup || []) f({ type: 'pointerup' });
    for (let step = 0; step < 4; step++) {
      t.mock.timers.tick(250);
      await new Promise((r) => setImmediate(r));
    }
    assert.ok(view.textContent.includes('after'), 'drawn once the press is over');
  } finally {
    FY?.forgetForYou();
    ptState.press = false;
    t.mock.timers.reset();
    for (const k of Object.keys(ptState.callbacks)) delete ptState.callbacks[k];
    Object.assign(ptState.callbacks, savedCallbacks);
    restore();
    for (const k of extraKeys) {
      if (saved[k]) Object.defineProperty(globalThis, k, saved[k]);
      else delete globalThis[k];
    }
  }
});
