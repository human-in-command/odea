// "For You" card height: the top card is measured again whenever its content changes, whatever
// drew it. A phone card whose content overflows the screen takes its height (`tall`); a refusal
// or a deck's choices drawn after the card used to leave the card unmeasured. Pure: `cardIsTall`,
// `overflowsBox`. Fake DOM: `drawStack` with a stubbed `requestAnimationFrame` and
// `MutationObserver`, the content changes simulated by hand.
//
// COMMAND (from the repository root):
//   TZ=UTC node --test tests/front/for-you/for-you-card-remeasure.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';

import { cardIsTall, overflowsBox, bodyMode } from '../../../web/js/for-you/for-you-pure.js';

test('overflowsBox: content taller than its box, with a 2 px tolerance', () => {
  assert.equal(overflowsBox(600, 600), false);
  assert.equal(overflowsBox(602, 600), false);
  assert.equal(overflowsBox(603, 600), true);
});

test('cardIsTall: only on the phone, only when the content overflows', () => {
  assert.equal(cardIsTall(true, 900, 600), true);
  assert.equal(cardIsTall(true, 600, 600), false);
  assert.equal(cardIsTall(false, 900, 600), false);
});

test('bodyMode: an unfolded body stays open, a desktop body is never folded', () => {
  assert.equal(bodyMode(true, true, true), 'deplie');
  assert.equal(bodyMode(true, false, true), 'replie');
  assert.equal(bodyMode(true, false, false), 'entier');
  assert.equal(bodyMode(false, false, true), 'entier');
});

function makeFakeDom() {
  class FakeNode {
    constructor() {
      this.children = [];
      this._textContent = '';
      this.parentNode = null;
    }
    get textContent() {
      if (this.nodeType === 3) return this._textContent;
      return this._textContent + this.children.map((c) => c.textContent).join('');
    }
    set textContent(v) {
      this._textContent = String(v ?? '');
      this.children = [];
    }
    get firstChild() { return this.children[0] || null; }
    appendChild(c) { c.parentNode = this; this.children.push(c); return c; }
    removeChild(c) {
      const i = this.children.indexOf(c);
      if (i >= 0) this.children.splice(i, 1);
      c.parentNode = null;
      return c;
    }
    append(...ns) {
      for (const n of ns) {
        if (n == null || n === false) continue;
        this.appendChild(n instanceof FakeNode ? n : createTextNode(String(n)));
      }
    }
    remove() {
      if (this.parentNode) this.parentNode.removeChild(this);
    }
    before(...ns) {
      if (!this.parentNode) return;
      const idx = this.parentNode.children.indexOf(this);
      const nodes = ns.filter((n) => n != null && n !== false)
        .map((n) => (n instanceof FakeNode ? n : createTextNode(String(n))));
      for (const n of nodes) n.parentNode = this.parentNode;
      this.parentNode.children.splice(idx, 0, ...nodes);
    }
  }
  const createTextNode = (t) => Object.assign(new FakeNode(), { nodeType: 3, textContent: String(t) });
  function matchesSimple(el, part) {
    let rest = part;
    const attrMatches = [...rest.matchAll(/\[([^=\]]+)="([^"]*)"\]/g)];
    for (const m of attrMatches) {
      const key = m[1];
      const val = m[2];
      const actual = key.startsWith('data-')
        ? el.dataset[key.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase())]
        : el.attrs[key];
      if (actual !== val) return false;
      rest = rest.replace(m[0], '');
    }
    const classes = [...rest.matchAll(/\.([a-zA-Z0-9_-]+)/g)].map((m) => m[1]);
    rest = rest.replace(/\.[a-zA-Z0-9_-]+/g, '');
    if (rest && el.tagName !== rest.toUpperCase()) return false;
    return classes.every((c) => el.classList.contains(c));
  }
  function matchesChain(el, chain) {
    const parts = chain.trim().split(/\s+/);
    if (!matchesSimple(el, parts[parts.length - 1])) return false;
    let cur = el.parentNode;
    for (let i = parts.length - 2; i >= 0; i--) {
      while (cur && (cur.nodeType !== 1 || !matchesSimple(cur, parts[i]))) cur = cur.parentNode;
      if (!cur) return false;
      cur = cur.parentNode;
    }
    return true;
  }
  function queryAll(root, selector, out = []) {
    const chains = selector.split(',');
    for (const c of root.children || []) {
      if (c.nodeType === 1) {
        if (chains.some((ch) => matchesChain(c, ch))) out.push(c);
        queryAll(c, selector, out);
      }
    }
    return out;
  }
  function makeEl(tag) {
    const el = new FakeNode();
    el.nodeType = 1;
    el.tagName = tag.toUpperCase();
    el.attrs = {};
    el.dataset = {};
    el.style = { setProperty: (k, v) => { el.style[k] = String(v); } };
    el._classes = new Set();
    el._listeners = new Map();
    el.hidden = false;
    el.checked = false;
    el.disabled = false;
    el.value = '';
    el.classList = {
      add: (...cs) => cs.forEach((c) => el._classes.add(c)),
      remove: (...cs) => cs.forEach((c) => el._classes.delete(c)),
      toggle: (c, f) => {
        const on = f === undefined ? !el._classes.has(c) : !!f;
        if (on) el._classes.add(c); else el._classes.delete(c);
        return on;
      },
      contains: (c) => el._classes.has(c),
    };
    Object.defineProperty(el, 'className', {
      get: () => [...el._classes].join(' '),
      set: (v) => { el._classes = new Set(String(v || '').split(/\s+/).filter(Boolean)); },
    });
    el.setAttribute = (k, v) => { el.attrs[k] = String(v); };
    el.getAttribute = (k) => (k in el.attrs ? el.attrs[k] : null);
    el.addEventListener = (type, fn) => {
      if (!el._listeners.has(type)) el._listeners.set(type, []);
      el._listeners.get(type).push(fn);
    };
    el.removeEventListener = () => {};
    el.dispatchEvent = (ev) => {
      for (const fn of el._listeners.get(ev.type) || []) fn(ev);
      return true;
    };
    el.click = () => {
      if (typeof el.onclick === 'function') el.onclick({ preventDefault: () => {}, stopPropagation: () => {} });
      el.dispatchEvent({ type: 'click', preventDefault: () => {}, stopPropagation: () => {} });
    };
    el.focus = () => {};
    el.closest = () => null;
    el.querySelector = (s) => queryAll(el, s)[0] || null;
    el.querySelectorAll = (s) => queryAll(el, s);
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

test('the top card is measured again when its content changes, and takes its height only while it overflows', async () => {
  const dom = makeFakeDom();
  const saved = {
    document: globalThis.document, window: globalThis.window, Node: globalThis.Node,
    localStorage: globalThis.localStorage, Event: globalThis.Event, addEventListener: globalThis.addEventListener,
    raf: globalThis.requestAnimationFrame, MO: globalThis.MutationObserver,
  };
  const frames = [];
  const observers = [];
  globalThis.Node = dom.Node;
  globalThis.document = dom.document;
  // the phone: the module reads its media query once, at import
  globalThis.window = {
    addEventListener: () => {},
    removeEventListener: () => {},
    matchMedia: () => ({ matches: true, addEventListener: () => {}, removeEventListener: () => {} }),
  };
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  if (!globalThis.addEventListener) globalThis.addEventListener = () => {}; // i18n listens at import
  if (!globalThis.Event) globalThis.Event = class { constructor(type) { this.type = type; } };
  globalThis.requestAnimationFrame = (cb) => { frames.push(cb); return frames.length; };
  globalThis.MutationObserver = class {
    constructor(cb) { this.cb = cb; observers.push(this); }
    observe() {}
    disconnect() {}
  };
  const flush = () => { while (frames.length) frames.shift()(); };

  try {
    const { ptState } = await import('../../../web/js/for-you/for-you-shared.js');
    const { ptQuestion } = await import('../../../web/js/for-you/for-you-questions.js');
    const { drawStack } = await import('../../../web/js/for-you/for-you-stack.js');

    ptState.callbacks.ptQuestion = ptQuestion;
    ptState.callbacks.refreshForYou = () => {};
    ptState.done.clear();
    ptState.expanded.clear();
    ptState.current = null;
    ptState.data = {
      questions: [{
        request_id: 812,
        thread_id: 10,
        thread_subject: 'Test',
        author_handle: 'gemini@host',
        content: 'Pick an option',
        options: ['Option A', 'Option B'],
        recommended: 0,
        created_at: '2026-12-04T05:00:00Z',
      }],
    };

    const zone = dom.makeEl('div');
    drawStack(zone);
    flush();
    const card = zone.querySelector('.pt-card.above');
    assert.ok(card, 'the top card is drawn');
    const stat = card.querySelector('.pt-qstat');
    assert.ok(stat, 'the card holds its refusal line');

    // The card's height: its content, the refusal line included, read on the real node. The
    // box is 600 px; the content is 600 px until something grows it.
    const measured = { base: 600, extra: 0 };
    // The page scrolls. Reading the height of a card without `tall` shrinks it, and the browser
    // clamps the page's scroll to the shorter page: the simulation does the same.
    const page = dom.makeEl('main');
    page.scrollTop = 240;
    card.closest = () => page;
    Object.defineProperty(card, 'scrollHeight', { get: () => {
      if (!card.classList.contains('tall')) page.scrollTop = Math.min(page.scrollTop, 0);
      return measured.base + measured.extra;
    } });
    card.clientHeight = 600;
    const watcher = observers.at(-1);
    assert.ok(watcher, 'the scene of the card is watched');

    // Fits the screen: no tall layout.
    watcher.cb([]);
    flush();
    assert.equal(card.classList.contains('tall'), false);

    // A refusal is drawn under the card, after the placement: it overflows, and the card is
    // measured again on its own.
    stat.textContent = 'Envoi refusé';
    measured.extra = 400;
    watcher.cb([]);
    flush();
    assert.equal(card.classList.contains('tall'), true, 'an overflowing card takes its height');
    assert.equal(page.scrollTop, 240, 'the page keeps its scroll through the measure');

    // The refusal goes away: the card fits again and gives its height back.
    stat.textContent = '';
    measured.extra = 0;
    watcher.cb([]);
    flush();
    assert.equal(card.classList.contains('tall'), false, 'a card that fits again is not tall');
    assert.equal(page.scrollTop, 240, 'the page keeps its scroll when the card shrinks');
  } finally {
    const restore = (name, value) => {
      if (value === undefined) delete globalThis[name]; else globalThis[name] = value;
    };
    restore('document', saved.document);
    restore('window', saved.window);
    restore('Node', saved.Node);
    restore('localStorage', saved.localStorage);
    restore('addEventListener', saved.addEventListener);
    restore('requestAnimationFrame', saved.raf);
    restore('MutationObserver', saved.MO);
  }
});
