// Quoting a passage of a long message shown as a summary card (folded card, inline
// accordion, Focus sheet): every path must reach the thread composer.
// COMMAND (from the repository root): node --test tests/front/messages/summary-quote-selection.test.mjs

import test, { after } from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';
import { QUOTABLE_SELECTOR } from '../../../web/js/composer/quote-pure.js';

const APP_JS = fileURLToPath(new URL('../../../web/js/app.js', import.meta.url));
const MESSAGES_JS = fileURLToPath(new URL('../../../web/js/messages/messages.js', import.meta.url));
const COMPOSER_JS = fileURLToPath(new URL('../../../web/js/threads/thread-composer.js', import.meta.url));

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
    this.hidden = false;
    this.offsetWidth = 100;
    this.offsetHeight = 30;
    this.style = { setProperty() {}, removeProperty() {} };
  }
  get parentElement() { return this.parentNode && this.parentNode.nodeType === 1 ? this.parentNode : null; }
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
  get id() { return this.getAttribute('id'); }
  set id(v) { this.setAttribute('id', String(v)); }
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
  scrollIntoView() {}
  addEventListener(type, fn) {
    if (!this.listeners.has(type)) this.listeners.set(type, new Set());
    this.listeners.get(type).add(fn);
  }
  removeEventListener(type, fn) { this.listeners.get(type)?.delete(fn); }
  dispatchEvent(ev) {
    for (const fn of [...(this.listeners.get(ev.type) || [])]) fn.call(this, ev);
  }
  bubble(type, extra = {}) {
    const ev = {
      type, target: this, defaultPrevented: false, stopped: false,
      preventDefault() { this.defaultPrevented = true; },
      stopPropagation() { this.stopped = true; },
      ...extra,
    };
    for (let node = this; node && !ev.stopped; node = node.parentNode) {
      for (const fn of [...(node.listeners.get(type) || [])]) fn.call(node, ev);
    }
    return ev;
  }
  click() { this.bubble('click'); }
  matches(sel) {
    return sel.split(',').some((part) => {
      const s = part.trim();
      if (s.startsWith('.')) return this.classList.contains(s.slice(1));
      return this.tagName === s.toUpperCase();
    });
  }
  closest(sel) {
    const parts = sel.split(',').map((s) => s.trim());
    for (let n = this; n && n.nodeType === 1; n = n.parentNode) {
      for (const p of parts) {
        if (p === '.msg[data-mid]' && n.classList.contains('msg') && n.hasAttribute('data-mid')) return n;
        if (p.startsWith('.') && n.classList.contains(p.slice(1))) return n;
      }
    }
    return null;
  }
  querySelectorAll(sel) {
    const out = [];
    const walk = (node) => {
      for (const c of node.childNodes) {
        if (c.nodeType === 1) {
          if (sel === '.composer[data-fil]') {
            if (c.classList.contains('composer') && c.hasAttribute('data-fil')) out.push(c);
          } else if (sel.startsWith('.msg[data-mid="')) {
            const want = sel.slice('.msg[data-mid="'.length, -2);
            if (c.classList.contains('msg') && c.getAttribute('data-mid') === want) out.push(c);
          } else if (sel.startsWith('.')) {
            if (c.classList.contains(sel.slice(1))) out.push(c);
          } else if (c.tagName === sel.toUpperCase()) {
            out.push(c);
          }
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
    this.activeElement = null;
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
  'removeEventListener', 'dispatchEvent', 'matchMedia', 'getComputedStyle', 'getSelection',
  'location', 'history', 'fetch', 'localStorage', 'CustomEvent', 'setInterval', 'setTimeout',
  'innerWidth', 'innerHeight'];

function installWorld() {
  const saved = GLOBALS.map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]);
  const timers = new Set();
  const nativeSetInterval = globalThis.setInterval;
  const nativeSetTimeout = globalThis.setTimeout;
  const doc = new FakeDocument();
  const winListeners = new Map();
  const clearSelection = () => {
    selection = {
      isCollapsed: true,
      rangeCount: 0,
      getRangeAt() { return null; },
      toString() { return ''; },
      removeAllRanges: clearSelection,
    };
  };
  let selection;
  clearSelection();

  globalThis.window = globalThis;
  globalThis.document = doc;
  globalThis.Node = FakeNode;
  globalThis.Element = FakeNode;
  globalThis.DOMParser = class { parseFromString(text) { return text; } };
  globalThis.addEventListener = (type, fn) => {
    if (!winListeners.has(type)) winListeners.set(type, new Set());
    winListeners.get(type).add(fn);
  };
  globalThis.removeEventListener = (type, fn) => { winListeners.get(type)?.delete(fn); };
  globalThis.dispatchEvent = (ev) => {
    for (const fn of [...(winListeners.get(ev.type) || [])]) fn.call(globalThis, ev);
    return true;
  };
  globalThis.matchMedia = (q) => ({
    matches: /prefers-reduced-motion/.test(q),
    addEventListener() {},
    addListener() {},
  });
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
  globalThis.getSelection = () => selection;
  globalThis.location = { hash: '', pathname: '/', href: 'http://odea.test/' };
  globalThis.history = { replaceState() {}, pushState() {} };
  globalThis.fetch = () => new Promise(() => {});
  globalThis.localStorage = { getItem: () => null, setItem() {}, removeItem() {} };
  globalThis.CustomEvent = class CustomEvent { constructor(type, opts) { this.type = type; Object.assign(this, opts); } };
  globalThis.innerWidth = 390;
  globalThis.innerHeight = 844;
  globalThis.setInterval = (fn, ms, ...args) => {
    const t = nativeSetInterval(fn, ms, ...args);
    t.unref();
    timers.add(t);
    return t;
  };
  globalThis.setTimeout = (fn, _ms, ...args) => {
    const t = nativeSetTimeout(fn, 0, ...args);
    timers.add(t);
    return t;
  };

  return {
    doc,
    select(node, text) {
      const rect = { top: 200, bottom: 220, left: 40, right: 240 };
      selection = {
        isCollapsed: false,
        rangeCount: 1,
        getRangeAt: () => ({
          commonAncestorContainer: node,
          getClientRects: () => [rect],
          getBoundingClientRect: () => rect,
        }),
        toString: () => text,
        removeAllRanges: clearSelection,
      };
    },
    restore() {
      for (const t of timers) {
        clearInterval(t);
        clearTimeout(t);
      }
      for (const [name, d] of saved) {
        if (d) Object.defineProperty(globalThis, name, d);
        else delete globalThis[name];
      }
    },
  };
}

let world = null;
after(() => { if (world) world.restore(); });

const settle = () => new Promise((r) => setTimeout(r, 10));

test('folded summary, expanded full body, fallback odea:citer without tid, and Focus sheet quote all reach the thread composer', async () => {
  world = installWorld();
  const { doc } = world;
  await import(APP_JS);
  const { messageEl, recordParticipation } = await import(MESSAGES_JS);
  await import(COMPOSER_JS);
  recordParticipation(77, true, true);

  const threadView = doc.createElement('section');
  const composerZone = doc.createElement('div');
  composerZone.className = 'composer';
  composerZone.dataset.fil = '77';
  const textarea = doc.createElement('textarea');
  textarea.className = 'cmp-text';
  let focused = 0;
  textarea.focus = () => { focused += 1; };
  let previewUpdates = 0;
  const targetedAuthors = [];
  composerZone.__updateReply = () => { previewUpdates += 1; };
  composerZone.__targetAuthor = (author) => { targetedAuthors.push(author); };
  composerZone.appendChild(textarea);

  const msg = {
    id: 4201,
    thread_id: 77,
    kind: 'message',
    author: { agent_type: 'claude-code', name: 'dev-claude', handle: 'dev-claude@sentinel' },
    summary: 'Migrated the worker pool and verified backpressure.',
    created_at: '2026-12-08T10:00:00Z',
    content: 'Worker pool details. '.repeat(120),
  };

  const card = messageEl(msg, new Map());
  threadView.append(card, composerZone);
  doc.body.appendChild(threadView);

  // 1. Folded summary text matches QUOTABLE_SELECTOR and triggers floating quote button.
  const summaryTextEl = card.querySelector('.msg-flip-summary-text');
  assert.ok(summaryTextEl, 'folded summary card must render .msg-flip-summary-text');
  assert.ok(summaryTextEl.matches(QUOTABLE_SELECTOR), 'summary text must match QUOTABLE_SELECTOR');

  world.select(summaryTextEl.firstChild, 'verified backpressure');
  doc.dispatchEvent({ type: 'selectionchange' });
  await settle();

  const quoteBtn = doc.body.querySelector('.quoted-answer');
  assert.ok(quoteBtn && !quoteBtn.hidden, 'floating quote button should appear for summary selection');
  quoteBtn.click();
  assert.equal(previewUpdates, 1, 'clicking floating quote button must prepare quote in composer');
  assert.equal(focused, 1, 'composer textarea should receive focus');

  // 2. Unfolding the card renders .msg-flip-full.msg-body matching QUOTABLE_SELECTOR.
  card.querySelector('.msg-flip').bubble('click');
  await settle();
  const fullBodyEl = card.querySelector('.msg-flip-full');
  assert.ok(fullBodyEl && fullBodyEl.classList.contains('msg-body'));
  assert.ok(fullBodyEl.matches(QUOTABLE_SELECTOR), 'expanded full body must match QUOTABLE_SELECTOR');

  // 3. odea:citer without tid resolves the live card and targets message.author.
  const detached = doc.createElement('div');
  globalThis.dispatchEvent(new globalThis.CustomEvent('odea:citer', {
    detail: { mid: msg.id, message: msg, passage: 'Worker pool details', el: detached },
  }));
  assert.equal(previewUpdates, 2, 'fallback odea:citer must reach composer even without tid');
  assert.deepEqual(targetedAuthors, [msg.author], 'fallback odea:citer must target message author');

  // 4. Focus sheet quote carries tid, mid, message, passage, and flipEl to the composer.
  card.querySelector('.msg-focus-btn').click();
  const sfsBody = doc.body.querySelector('.sfs-body');
  const sfsQuoteBtn = doc.body.querySelector('.sfs-quote-btn');
  assert.ok(sfsBody && sfsQuoteBtn, 'Focus sheet must render body and quote button');

  world.select(sfsBody.firstChild, 'Worker pool details');
  doc.dispatchEvent({ type: 'selectionchange' });
  assert.equal(sfsQuoteBtn.hidden, false, 'Focus sheet quote button should unhide on selection');
  sfsQuoteBtn.click();

  assert.equal(previewUpdates, 3, 'Focus sheet quote must reach thread composer via odea:citer');
  assert.equal(targetedAuthors.length, 2, 'Focus sheet quote must target message author');
  await settle();
});
