import test from 'node:test';
import assert from 'node:assert/strict';

class MockNode {}

function makeEl(tagName) {
  const listeners = new Map();
  const attrs = new Map();
  const el = Object.assign(new MockNode(), {
    tagName: String(tagName).toUpperCase(),
    nodeType: 1,
    children: [],
    className: '',
    textContent: '',
    type: '',
    title: '',
    hidden: false,
    disabled: false,
    dataset: {},
    style: { props: {}, setProperty(k, v) { this.props[k] = v; } },
    classList: {
      add(...cls) {
        const s = new Set(el.className.split(/\s+/).filter(Boolean));
        for (const c of cls) s.add(c);
        el.className = [...s].join(' ');
      },
      remove(...cls) {
        const s = new Set(el.className.split(/\s+/).filter(Boolean));
        for (const c of cls) s.delete(c);
        el.className = [...s].join(' ');
      },
      contains(c) { return el.className.split(/\s+/).includes(c); },
    },
    setAttribute(k, v) {
      attrs.set(k, String(v));
      if (k === 'class') el.className = String(v);
      if (k === 'hidden') el.hidden = true;
    },
    getAttribute(k) { return attrs.get(k) ?? null; },
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push(fn);
    },
    removeEventListener() {},
    dispatchEvent(ev) {
      for (const fn of listeners.get(ev?.type) || []) fn(ev);
      return true;
    },
    click() { if (this.disabled || this.getAttribute?.('disabled') != null) return; el.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} }); },
    focus() {},
    append(...nodes) {
      for (const n of nodes) {
        if (n == null) continue;
        el.children.push(typeof n === 'string' ? Object.assign(new MockNode(), { nodeType: 3, textContent: n, children: [] }) : n);
      }
    },
    appendChild(n) { el.append(n); return n; },
    removeChild(c) { el.children = el.children.filter((x) => x !== c); return c; },
    replaceChildren(...nodes) { el.children = []; el.append(...nodes); },
    querySelectorAll(sel) {
      const cls = sel.startsWith('.') ? sel.slice(1) : null;
      const out = [];
      const walk = (node) => {
        if (!node || typeof node !== 'object') return;
        if (cls && typeof node.className === 'string' && node.className.split(/\s+/).includes(cls)) out.push(node);
        for (const c of node.children || []) walk(c);
      };
      walk(el);
      return out;
    },
    querySelector(sel) { return el.querySelectorAll(sel)[0] || null; },
  });
  Object.defineProperty(el, 'firstChild', { get() { return el.children[0] || null; } });
  return el;
}

test('windowPanel button carries the chip class', async () => {
  const saved = {
    document: globalThis.document,
    Node: globalThis.Node,
    window: globalThis.window,
    location: globalThis.location,
    addEventListener: globalThis.addEventListener,
    removeEventListener: globalThis.removeEventListener,
    dispatchEvent: globalThis.dispatchEvent,
    matchMedia: globalThis.matchMedia,
    MutationObserver: globalThis.MutationObserver,
  };
  globalThis.Node = MockNode;
  globalThis.document = {
    documentElement: makeEl('html'),
    body: makeEl('body'),
    querySelector: () => null,
    querySelectorAll: () => [],
    addEventListener: () => {},
    removeEventListener: () => {},
    createElement: (tag) => makeEl(tag),
    createElementNS: (_ns, tag) => makeEl(tag),
    createTextNode: (t) => Object.assign(new MockNode(), { nodeType: 3, textContent: t, children: [] }),
  };
  globalThis.window = globalThis;
  globalThis.location = { search: '' };
  globalThis.addEventListener = () => {};
  globalThis.removeEventListener = () => {};
  globalThis.dispatchEvent = () => true;
  globalThis.matchMedia = () => ({ matches: false, addEventListener: () => {}, removeEventListener: () => {} });
  globalThis.MutationObserver = class { observe() {} disconnect() {} };

  try {
    const { windowPanel } = await import('../../../web/js/threads/thread-panels.ts');
    const res = windowPanel({ id: 7 });
    assert.ok(res, 'windowPanel rendered on desktop');
    assert.ok(res.button.className.split(/\s+/).includes('chip'), 'windowPanel button has chip class');
    assert.ok(res.button.className.split(/\s+/).includes('thread-window-open'), 'keeps thread-window-open class');
  } finally {
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  }
});