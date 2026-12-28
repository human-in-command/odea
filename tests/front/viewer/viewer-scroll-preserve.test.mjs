import test from 'node:test';
import assert from 'node:assert/strict';

class FakeClassList {
  constructor() { this.set = new Set(); }
  add(...cs) { cs.forEach((c) => this.set.add(c)); }
  remove(...cs) { cs.forEach((c) => this.set.delete(c)); }
  toggle(c, force) {
    if (force === undefined) {
      if (this.set.has(c)) { this.set.delete(c); return false; }
      this.set.add(c); return true;
    }
    if (force) this.set.add(c); else this.set.delete(c);
    return !!force;
  }
  contains(c) { return this.set.has(c); }
}

class FakeNode {
  constructor(tag = '') {
    this.tagName = tag;
    this.children = [];
    this.className = '';
    this.classList = new FakeClassList();
    this.attributes = {};
    this.style = { setProperty() {} };
    this.dataset = {};
    this.parentElement = null;
    this.isConnected = false;
    this.scrollTop = 0;
    this.scrollLeft = 0;
    this.listeners = new Map();
    this.focusCalls = [];
  }
  setAttribute(k, v) { this.attributes[k] = String(v); if (k === 'class') this.className = String(v); }
  getAttribute(k) { return this.attributes[k] ?? null; }
  removeAttribute(k) { delete this.attributes[k]; }
  addEventListener(type, fn) {
    if (!this.listeners.has(type)) this.listeners.set(type, []);
    this.listeners.get(type).push(fn);
  }
  removeEventListener(type, fn) {
    const arr = this.listeners.get(type);
    if (arr) this.listeners.set(type, arr.filter((f) => f !== fn));
  }
  dispatchEvent(ev) {
    for (const fn of [...(this.listeners.get(ev.type) || [])]) fn(ev);
  }
  appendChild(c) { c.parentElement = this; c.isConnected = true; this.children.push(c); return c; }
  append(...cs) { cs.forEach((c) => this.appendChild(c)); }
  insertBefore(c) { return this.appendChild(c); }
  remove() { this.isConnected = false; }
  focus(opts) { this.focusCalls.push(opts || {}); }
  getBoundingClientRect() { return { width: 800, height: 600, top: 0, left: 0 }; }
  querySelector(sel) {
    if (sel.startsWith('.')) {
      const cls = sel.slice(1);
      if (this.className.split(/\s+/).includes(cls) || this.classList.contains(cls)) return this;
    } else if (this.tagName === sel) return this;
    for (const c of this.children) {
      const found = c.querySelector && c.querySelector(sel);
      if (found) return found;
    }
    return null;
  }
  querySelectorAll() { return []; }
}

test('closing the viewer preserves thread and window scroll and removes video-open before history.back()', async () => {
  const saved = {
    document: globalThis.document,
    window: globalThis.window,
    history: globalThis.history,
    location: globalThis.location,
    Node: globalThis.Node,
    HTMLElement: globalThis.HTMLElement,
    Element: globalThis.Element,
    matchMedia: globalThis.matchMedia,
  };

  const docEl = new FakeNode('html');
  docEl.isConnected = true;
  const body = new FakeNode('body');
  body.isConnected = true;
  const threadScroll = new FakeNode('div');
  threadScroll.scrollTop = 1420;
  const triggerBtn = new FakeNode('button');
  body.appendChild(threadScroll);
  threadScroll.appendChild(triggerBtn);

  const winListeners = new Map();
  let winScrollX = 0;
  let winScrollY = 380;
  const events = [];

  globalThis.Node = FakeNode;
  globalThis.HTMLElement = FakeNode;
  globalThis.Element = FakeNode;
  globalThis.matchMedia = () => ({ matches: false });
  globalThis.location = { href: 'https://odea.test/t/1' };
  globalThis.document = {
    documentElement: docEl,
    body,
    activeElement: triggerBtn,
    createElement: (t) => new FakeNode(t),
    createElementNS: (_ns, t) => new FakeNode(t),
    createTextNode: () => new FakeNode('#text'),
    addEventListener() {},
    removeEventListener() {},
    querySelector: () => null,
    querySelectorAll: () => [],
  };
  globalThis.window = {
    get scrollX() { return winScrollX; },
    get scrollY() { return winScrollY; },
    scrollTo(x, y) { winScrollX = x; winScrollY = y; },
    addEventListener(type, fn) {
      if (!winListeners.has(type)) winListeners.set(type, []);
      winListeners.get(type).push(fn);
    },
    removeEventListener(type, fn) {
      const arr = winListeners.get(type);
      if (arr) winListeners.set(type, arr.filter((f) => f !== fn));
    },
  };
  globalThis.history = {
    state: null,
    scrollRestoration: 'auto',
    pushState(s) { this.state = s; },
    back() {
      events.push({ type: 'history.back', videoOpen: docEl.classList.contains('video-open'), scrollRestoration: this.scrollRestoration });
      threadScroll.scrollTop = 120;
      winScrollY = 0;
      for (const fn of [...(winListeners.get('popstate') || [])]) {
        fn({ type: 'popstate', stopImmediatePropagation() {} });
      }
    },
  };

  try {
    const { openImage } = await import('../../../web/js/viewer/viewer.ts');
    openImage(1, { id: 1, name: 'img.png', type: 'image/png' }, () => '/img/1');

    assert.equal(globalThis.history.scrollRestoration, 'manual');
    assert.equal(docEl.classList.contains('video-open'), true);

    const closeBtn = body.querySelector('.video-x') || docEl.querySelector('.video-x');
    assert.ok(closeBtn, 'close button should be rendered');
    closeBtn.dispatchEvent({ type: 'click', stopPropagation() {}, preventDefault() {} });

    assert.equal(events.length, 1);
    assert.equal(events[0].videoOpen, false, 'html.video-open must be removed before history.back()');
    assert.equal(events[0].scrollRestoration, 'manual', 'scrollRestoration must be manual during history.back()');
    assert.equal(threadScroll.scrollTop, 1420, 'thread scrollTop must be preserved');
    assert.equal(winScrollY, 380, 'window scrollY must be preserved');
    assert.equal(globalThis.history.scrollRestoration, 'auto', 'scrollRestoration must be restored');
    assert.deepEqual(triggerBtn.focusCalls, [{ preventScroll: true }]);
  } finally {
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  }
});
