// Unit and regression tests for emoji reaction palette portal placement:
// - places below the trigger button when space permits,
// - flips above the trigger button when near the bottom viewport edge,
// - clamps horizontally and vertically within viewport padding,
// - mounts desktop palette on document.body and closes on external scroll via bindMenu.
//
// COMMAND (from the repository root):
//   node --test tests/front/messages/reactions-palette-position.test.mjs

import test, { after } from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const { computePalettePosition } = await import(fileURLToPath(new URL(
  '../../../web/js/messages/reactions-pure.js', import.meta.url)));

test('places palette below trigger when space below is sufficient', () => {
  const pos = computePalettePosition(
    { top: 200, bottom: 222, left: 500, right: 528 },
    { width: 256, height: 160 },
    { width: 1200, height: 800 },
    { align: 'right' },
  );
  assert.equal(pos.placement, 'below');
  assert.equal(pos.top, 228);
  assert.equal(pos.left, 272);
});

test('flips palette above trigger when near bottom viewport edge', () => {
  const pos = computePalettePosition(
    { top: 720, bottom: 742, left: 500, right: 528 },
    { width: 256, height: 160 },
    { width: 1200, height: 800 },
    { align: 'right' },
  );
  assert.equal(pos.placement, 'above');
  assert.equal(pos.top, 554);
  assert.equal(pos.left, 272);
});

test('flips expanded full emoji picker above trigger when bottom space is too small', () => {
  const pos = computePalettePosition(
    { top: 520, bottom: 542, left: 480, right: 508 },
    { width: 320, height: 420 },
    { width: 1200, height: 800 },
    { align: 'right' },
  );
  assert.equal(pos.placement, 'above');
  assert.equal(pos.top, 94);
  assert.equal(pos.left, 188);
});

test('clamps horizontally to left viewport padding when right-aligned near left edge', () => {
  const pos = computePalettePosition(
    { top: 200, bottom: 222, left: 10, right: 38 },
    { width: 256, height: 160 },
    { width: 1200, height: 800 },
    { align: 'right' },
  );
  assert.equal(pos.left, 8);
  assert.equal(pos.placement, 'below');
});

test('clamps horizontally to right viewport padding when left-aligned near right edge', () => {
  const pos = computePalettePosition(
    { top: 200, bottom: 222, left: 1120, right: 1148 },
    { width: 256, height: 160 },
    { width: 1200, height: 800 },
    { align: 'left' },
  );
  assert.equal(pos.left, 1200 - 256 - 8);
  assert.equal(pos.placement, 'below');
});

test('keeps left >= padding when viewport is narrower than palette', () => {
  const pos = computePalettePosition(
    { top: 100, bottom: 122, left: 40, right: 68 },
    { width: 320, height: 160 },
    { width: 300, height: 600 },
    { align: 'right' },
  );
  assert.equal(pos.left, 8);
});

test('clamps top within viewport when neither above nor below fully fits', () => {
  // More space above than below: flips above and clamps top to padding.
  const above = computePalettePosition(
    { top: 250, bottom: 272, left: 200, right: 228 },
    { width: 256, height: 340 },
    { width: 800, height: 400 },
    { align: 'left' },
  );
  assert.equal(above.placement, 'above');
  assert.equal(above.top, 8);

  // More space below than above: stays below and clamps inside viewport.
  const below = computePalettePosition(
    { top: 40, bottom: 62, left: 200, right: 228 },
    { width: 256, height: 340 },
    { width: 800, height: 400 },
    { align: 'left' },
  );
  assert.equal(below.placement, 'below');
  assert.equal(below.top, 400 - 340 - 8);
});

class FakeNode {
  constructor(doc, tag) {
    this.ownerDocument = doc;
    this.tagName = tag.startsWith('#') ? tag : tag.toUpperCase();
    this.nodeType = tag === '#text' ? 3 : tag === '#document' ? 9 : tag === '#document-fragment' ? 11 : 1;
    this.childNodes = [];
    this.parentNode = null;
    this.attributes = {};
    this.listeners = new Map();
    this.data = '';
    this.style = { left: '', top: '', setProperty() {}, removeProperty() {} };
    this.offsetWidth = 256;
    this.offsetHeight = 160;
    this.offsetParent = null;
  }
  get isConnected() {
    let n = this;
    while (n.parentNode) n = n.parentNode;
    return n.nodeType === 9;
  }
  get className() { return this.attributes.class || ''; }
  set className(v) { this.setAttribute('class', String(v)); }
  get classList() {
    const node = this;
    const names = () => node.className.split(/\s+/).filter(Boolean);
    const write = (all) => { node.className = all.join(' '); };
    return {
      add: (...cls) => { const all = names(); write(all.concat(cls.filter((c) => !all.includes(c)))); },
      remove: (...cls) => { write(names().filter((c) => !cls.includes(c))); },
      contains: (c) => names().includes(c),
      toggle: (c, force) => {
        const all = names();
        const on = force === undefined ? !all.includes(c) : !!force;
        write(on ? all.concat(all.includes(c) ? [] : [c]) : all.filter((n) => n !== c));
        return on;
      },
    };
  }
  get dataset() {
    const node = this;
    const attr = (k) => 'data-' + String(k).replace(/[A-Z]/g, (c) => '-' + c.toLowerCase());
    return new Proxy({}, {
      get: (_t, k) => node.getAttribute(attr(k)),
      set: (_t, k, v) => { node.setAttribute(attr(k), String(v)); return true; },
      has: (_t, k) => node.hasAttribute(attr(k)),
    });
  }
  getAttribute(name) {
    const key = Object.keys(this.attributes).find((k) => k.toLowerCase() === String(name).toLowerCase());
    return key === undefined ? null : this.attributes[key];
  }
  setAttribute(name, value) { this.attributes[name] = String(value); }
  hasAttribute(name) { return this.getAttribute(name) !== null; }
  get textContent() { return this.nodeType === 3 ? this.data : this.childNodes.map((c) => c.textContent).join(''); }
  set textContent(v) {
    this.childNodes = [];
    if (v !== null && v !== undefined && v !== '') {
      this.appendChild(this.ownerDocument.createTextNode(String(v)));
    }
  }
  get firstChild() { return this.childNodes[0] || null; }
  get nextSibling() {
    const p = this.parentNode;
    return p ? p.childNodes[p.childNodes.indexOf(this) + 1] || null : null;
  }
  contains(node) {
    for (let n = node; n; n = n.parentNode) if (n === this) return true;
    return false;
  }
  insertBefore(node, ref) {
    if (node.nodeType === 11) {
      for (const c of [...node.childNodes]) this.insertBefore(c, ref);
      return node;
    }
    if (node.parentNode) node.parentNode.removeChild(node);
    const i = ref === null ? -1 : this.childNodes.indexOf(ref);
    if (i < 0) this.childNodes.push(node); else this.childNodes.splice(i, 0, node);
    node.parentNode = this;
    return node;
  }
  appendChild(node) { return this.insertBefore(node, null); }
  append(...nodes) {
    for (const n of nodes) this.appendChild(typeof n === 'string' ? this.ownerDocument.createTextNode(n) : n);
  }
  removeChild(node) {
    const i = this.childNodes.indexOf(node);
    if (i >= 0) { this.childNodes.splice(i, 1); node.parentNode = null; }
    return node;
  }
  replaceChildren(...nodes) {
    while (this.firstChild) this.removeChild(this.firstChild);
    this.append(...nodes);
  }
  after(...nodes) {
    if (!this.parentNode) return;
    const ref = this.nextSibling;
    for (const n of nodes) {
      this.parentNode.insertBefore(typeof n === 'string' ? this.ownerDocument.createTextNode(n) : n, ref);
    }
  }
  before(...nodes) {
    if (!this.parentNode) return;
    for (const n of nodes) {
      this.parentNode.insertBefore(typeof n === 'string' ? this.ownerDocument.createTextNode(n) : n, this);
    }
  }
  replaceWith(...nodes) {
    if (!this.parentNode) return;
    this.before(...nodes);
    this.parentNode.removeChild(this);
  }
  remove() { if (this.parentNode) this.parentNode.removeChild(this); }
  focus() {}
  getBoundingClientRect() {
    return { top: 0, bottom: 0, left: 0, right: 0, width: this.offsetWidth, height: this.offsetHeight };
  }
  addEventListener(type, fn, opts) {
    const capture = typeof opts === 'boolean' ? opts : Boolean(opts && opts.capture);
    if (!this.listeners.has(type)) this.listeners.set(type, new Set());
    this.listeners.get(type).add({ fn, capture });
  }
  removeEventListener(type, fn, opts) {
    const capture = typeof opts === 'boolean' ? opts : Boolean(opts && opts.capture);
    const set = this.listeners.get(type);
    if (!set) return;
    for (const entry of set) {
      if (entry.fn === fn && entry.capture === capture) set.delete(entry);
    }
  }
  dispatchCaptureScroll(target) {
    const ev = { type: 'scroll', target, preventDefault() {}, stopPropagation() {} };
    for (const entry of [...(this.listeners.get('scroll') || [])]) {
      if (entry.capture) entry.fn.call(this, ev);
    }
  }
  closest(sel) {
    const cls = sel.startsWith('.') ? sel.slice(1) : null;
    for (let n = this; n; n = n.parentNode) {
      if (n.nodeType === 1 && cls && n.classList.contains(cls)) return n;
    }
    return null;
  }
  querySelectorAll(sel) {
    const out = [];
    const cls = sel.startsWith('.') ? sel.slice(1) : null;
    const walk = (node) => {
      for (const c of node.childNodes) {
        if (c.nodeType === 1) {
          if (cls ? c.classList.contains(cls) : c.tagName === sel.toUpperCase()) out.push(c);
          walk(c);
        }
      }
    };
    walk(this);
    return out;
  }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
}

class FakeDocument extends FakeNode {
  constructor() {
    super(null, '#document');
    this.ownerDocument = this;
    this.documentElement = this.createElement('html');
    this.head = this.createElement('head');
    this.body = this.createElement('body');
    this.documentElement.append(this.head, this.body);
    FakeNode.prototype.appendChild.call(this, this.documentElement);
  }
  createElement(tag) { return new FakeNode(this, tag); }
  createElementNS(_ns, tag) { return new FakeNode(this, tag); }
  createTextNode(data) { const n = new FakeNode(this, '#text'); n.data = String(data); return n; }
  createDocumentFragment() { return new FakeNode(this, '#document-fragment'); }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || new FakeNode(this, 'div'); }
}

const GLOBALS = ['window', 'document', 'Node', 'Element', 'DOMParser', 'addEventListener',
  'removeEventListener', 'matchMedia', 'getComputedStyle', 'location', 'history', 'fetch',
  'localStorage', 'CustomEvent', 'setInterval', 'innerWidth', 'innerHeight'];

function installWorld() {
  const saved = GLOBALS.map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]);
  const timers = new Set();
  const nativeSetInterval = globalThis.setInterval;
  const doc = new FakeDocument();
  globalThis.window = globalThis;
  globalThis.document = doc;
  globalThis.Node = FakeNode;
  globalThis.Element = FakeNode;
  globalThis.DOMParser = class { parseFromString(text) { return text; } };
  globalThis.addEventListener = () => {};
  globalThis.removeEventListener = () => {};
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {}, addListener() {} });
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
  globalThis.location = { hash: '', pathname: '/', href: 'http://odea.test/' };
  globalThis.history = { replaceState() {}, pushState() {} };
  globalThis.fetch = () => new Promise(() => {});
  globalThis.localStorage = { getItem: () => null, setItem() {}, removeItem() {} };
  globalThis.CustomEvent = class CustomEvent { constructor(type, opts) { this.type = type; Object.assign(this, opts); } };
  globalThis.innerWidth = 1200;
  globalThis.innerHeight = 800;
  globalThis.setInterval = (fn, ms, ...args) => {
    const t = nativeSetInterval(fn, ms, ...args);
    t.unref();
    timers.add(t);
    return t;
  };
  return {
    doc,
    restore() {
      for (const t of timers) clearInterval(t);
      for (const [name, d] of saved) {
        if (d) Object.defineProperty(globalThis, name, d);
        else delete globalThis[name];
      }
    },
  };
}

let world = null;
after(() => { if (world) world.restore(); });

test('reactions.js mounts desktop palette as a body portal and closes on external scroll', async () => {
  world = installWorld();
  const { doc } = world;
  await import(fileURLToPath(new URL('../../../web/js/app.js', import.meta.url)));
  const { openPalette } = await import(fileURLToPath(new URL('../../../web/js/messages/reactions.js', import.meta.url)));

  const threadScroller = doc.createElement('div');
  const msgEl = doc.createElement('article');
  msgEl.className = 'msg';
  msgEl.dataset.mid = '101';
  const anchor = doc.createElement('button');
  anchor.className = 'rx-add';
  anchor.offsetParent = msgEl;
  anchor.getBoundingClientRect = () => ({ top: 200, bottom: 222, left: 500, right: 528, width: 28, height: 22 });
  msgEl.appendChild(anchor);
  threadScroller.appendChild(msgEl);
  doc.body.appendChild(threadScroller);

  openPalette({ id: 101, thread_id: 7, kind: 'message', reactions: [] }, anchor);

  const palette = doc.body.querySelector('.rx-palette');
  assert.ok(palette, 'palette should be mounted on document.body');
  assert.equal(palette.parentNode, doc.body);
  assert.equal(palette.dataset.placement, 'below');
  assert.equal(palette.style.top, '228px');
  assert.equal(palette.style.left, '272px');
  assert.equal(anchor.getAttribute('aria-expanded'), 'true');

  // Scrolling inside the palette itself keeps it open.
  const innerRow = palette.querySelector('.ligne');
  assert.ok(innerRow);
  doc.dispatchCaptureScroll(innerRow);
  assert.equal(palette.parentNode, doc.body, 'internal scroll must not close palette');

  // Scrolling an external container closes the portal and resets aria-expanded.
  doc.dispatchCaptureScroll(threadScroller);
  assert.equal(palette.parentNode, null, 'external scroll must remove palette from body');
  assert.equal(anchor.getAttribute('aria-expanded'), 'false');
});
