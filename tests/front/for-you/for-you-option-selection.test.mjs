// Unit and fake-DOM behavior tests for the visible selection of a question option
// on a "For You" card: pure `optionButtonState` plus `drawStack` option click
// toggling `.chosen`, `.checked`, key text (letter, never a tick), and `aria-pressed`.
//
// COMMAND (from the repository root):
//   node --test tests/front/for-you/for-you-option-selection.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';

import { optionButtonState } from '../../../web/js/for-you/for-you-pure.js';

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
    if (rest.endsWith(':checked')) {
      if (!el.checked) return false;
      rest = rest.slice(0, -':checked'.length);
    }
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
    // An event reaches the ancestors only when it bubbles, as in a browser.
    el.dispatchEvent = (ev) => {
      for (let n = el; n; n = ev.bubbles ? n.parentNode : null) {
        for (const fn of n._listeners?.get(ev.type) || []) fn(ev);
      }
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

/** Puts a fake DOM in the globals; `restore` puts the former ones back. */
function installDom() {
  const dom = makeFakeDom();
  const prevDoc = globalThis.document;
  const prevWin = globalThis.window;
  const prevNode = globalThis.Node;
  const prevAdd = globalThis.addEventListener;
  const prevLocalStorage = globalThis.localStorage;
  const prevMatchMedia = globalThis.matchMedia;
  const prevEvent = globalThis.Event;
  const prevRaf = globalThis.requestAnimationFrame;

  globalThis.Node = dom.Node;
  globalThis.document = dom.document;
  globalThis.window = {
    addEventListener: () => {},
    removeEventListener: () => {},
    matchMedia: () => ({ matches: false, addEventListener: () => {}, removeEventListener: () => {} }),
  };
  globalThis.matchMedia = globalThis.window.matchMedia;
  if (!globalThis.addEventListener) globalThis.addEventListener = () => {};
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  if (!globalThis.Event) globalThis.Event = class { constructor(type) { this.type = type; } };
  globalThis.requestAnimationFrame = () => 0;

  const restore = () => {
    if (prevDoc === undefined) delete globalThis.document; else globalThis.document = prevDoc;
    if (prevWin === undefined) delete globalThis.window; else globalThis.window = prevWin;
    if (prevNode === undefined) delete globalThis.Node; else globalThis.Node = prevNode;
    if (prevAdd === undefined) delete globalThis.addEventListener; else globalThis.addEventListener = prevAdd;
    if (prevLocalStorage === undefined) delete globalThis.localStorage; else globalThis.localStorage = prevLocalStorage;
    if (prevMatchMedia === undefined) delete globalThis.matchMedia; else globalThis.matchMedia = prevMatchMedia;
    if (prevEvent === undefined) delete globalThis.Event; else globalThis.Event = prevEvent;
    if (prevRaf === undefined) delete globalThis.requestAnimationFrame; else globalThis.requestAnimationFrame = prevRaf;
  };
  return { dom, restore };
}

test('optionButtonState computes chosen/checked classes, key text, and aria-pressed', () => {
  assert.deepEqual(
    optionButtonState({ checked: false, multi: false, index: 0, recommended: true }),
    { chosen: false, checked: false, keyText: 'A', ariaPressed: 'false', titleKey: 'pt.opt_tip_reco' },
  );
  assert.deepEqual(
    optionButtonState({ checked: true, multi: false, index: 1, recommended: false }),
    { chosen: true, checked: false, keyText: 'B', ariaPressed: 'true', titleKey: 'pt.opt_tip_single' },
  );
  assert.deepEqual(
    optionButtonState({ checked: true, multi: true, index: 1, recommended: true }),
    { chosen: false, checked: true, keyText: 'B', ariaPressed: 'true', titleKey: 'pt.opt_tip_multi' },
  );
});

test('drawStack option click keeps the letter of a chosen option, and preserves letters in multi mode', async () => {
  const { dom, restore } = installDom();

  try {
    const { ptState } = await import('../../../web/js/for-you/for-you-shared.js');
    const { ptQuestion } = await import('../../../web/js/for-you/for-you-questions.js');
    const { drawStack } = await import('../../../web/js/for-you/for-you-stack.js');

    ptState.callbacks.ptQuestion = ptQuestion;
    ptState.callbacks.refreshForYou = () => {};
    ptState.done.clear();
    ptState.current = null;
    ptState.data = {
      questions: [{
        request_id: 701,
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

    const optA = zone.querySelector('.pt-copt[data-i="0"]');
    const optB = zone.querySelector('.pt-copt[data-i="1"]');
    assert.ok(optA && optB);
    assert.ok(optA.classList.contains('reco'));
    assert.equal(optA.querySelector('.pt-k').textContent, 'A');
    assert.equal(optB.querySelector('.pt-k').textContent, 'B');

    // Single-choice click on B: B becomes chosen and keeps its letter, A keeps letter A.
    optB.click();
    assert.equal(optB.classList.contains('chosen'), true);
    assert.equal(optB.classList.contains('checked'), false);
    assert.equal(optB.getAttribute('aria-pressed'), 'true');
    assert.equal(optB.querySelector('.pt-k').textContent, 'B');
    assert.equal(optA.classList.contains('chosen'), false);
    assert.equal(optA.querySelector('.pt-k').textContent, 'A');

    // Second click on B cancels selection: B returns to letter B.
    optB.click();
    assert.equal(optB.classList.contains('chosen'), false);
    assert.equal(optB.getAttribute('aria-pressed'), 'false');
    assert.equal(optB.querySelector('.pt-k').textContent, 'B');

    // Multi-choice mode: keeps letters and toggles `.checked`.
    const card = zone.querySelector('.pt-card');
    card.classList.add('multi');
    optA.click();
    assert.equal(optA.classList.contains('chosen'), false);
    assert.equal(optA.classList.contains('checked'), true);
    assert.equal(optA.getAttribute('aria-pressed'), 'true');
    assert.equal(optA.querySelector('.pt-k').textContent, 'A');
  } finally {
    restore();
  }
});

test('"Send" follows the ticks of a decision card as they are made and undone', async () => {
  const { dom, restore } = installDom();
  try {
    const { ptState } = await import('../../../web/js/for-you/for-you-shared.js');
    const { ptQuestion } = await import('../../../web/js/for-you/for-you-questions.js');
    const { drawStack } = await import('../../../web/js/for-you/for-you-stack.js');
    const { armCard } = await import('../../../web/js/for-you/for-you-card.js');

    ptState.callbacks.ptQuestion = ptQuestion;
    ptState.callbacks.refreshForYou = () => {};
    ptState.done.clear();
    ptState.multi.clear();
    ptState.current = null;
    ptState.data = { questions: [{ request_id: 702, thread_id: 10, thread_subject: 'Test', author_handle: 'writer@demo',
      content: 'Pick an option', options: ['Option A', 'Option B'], created_at: '2026-12-04T05:00:00Z' }] };

    const zone = dom.makeEl('div');
    drawStack(zone);
    dom.document.querySelector = () => zone;
    const card = zone.querySelector('.pt-card');
    armCard(card);
    const send = card.querySelector('.pt-reply .btn.primary');
    const [optA, optB] = [0, 1].map((i) => card.querySelector(`.pt-copt[data-i="${i}"]`));
    const several = card.querySelector('.pt-multi-b');
    assert.equal(send.disabled, true, 'nothing to send yet');

    optB.click();
    assert.equal(send.disabled, false, 'one choice made');
    optB.click();
    assert.equal(send.disabled, true, 'the choice taken back');

    optA.click();
    card.dispatchEvent({ type: 'keydown', key: 'Escape', preventDefault: () => {}, stopPropagation: () => {} });
    assert.equal(send.disabled, true, 'the choice cancelled with Escape');

    several.click();
    optA.click();
    optB.click();
    assert.equal(send.disabled, false, 'two choices made');
    optA.click();
    assert.equal(send.disabled, false, 'one choice left');
    several.click();
    assert.equal(send.disabled, true, 'leaving several choices unticks everything');
  } finally {
    restore();
  }
});
