import test from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

const { dom } = installDom();
let isWide = true;
const makeMatchMedia = (q = '') => ({
  matches: String(q).includes('min-width: 1024px') ? isWide : false,
  addEventListener() {},
  removeEventListener() {},
});
globalThis.window.matchMedia = makeMatchMedia;
globalThis.matchMedia = makeMatchMedia;
globalThis.window.innerHeight = 900;
globalThis.window.dispatchEvent = () => true;
globalThis.addEventListener ??= () => {};
globalThis.Element ??= globalThis.Node;
globalThis.CustomEvent ??= class { constructor(type) { this.type = type; } };
globalThis.ResizeObserver ??= class { observe() {} disconnect() {} };
globalThis.MutationObserver ??= class { observe() {} disconnect() {} };
const store = new Map();
globalThis.sessionStorage = { getItem: () => null, setItem() {} };
globalThis.localStorage = {
  getItem: (k) => store.get(k) ?? null,
  setItem: (k, v) => store.set(k, v),
  removeItem: (k) => store.delete(k),
  get length() { return store.size; },
  key: (i) => [...store.keys()][i],
};
globalThis.fetch = async () => new Response('{"items":[]}', { status: 200, headers: { 'Content-Type': 'application/json' } });
globalThis.document.documentElement = { clientWidth: 1440, classList: { add() {}, remove() {}, toggle() {} }, dataset: {} };

const mainEl = dom.makeEl('main');
mainEl.scrollTop = 0;
mainEl.getBoundingClientRect = () => ({ top: 0, bottom: 900 });
const view = dom.makeEl('div');
view.id = 'view-pourtoi';
mainEl.appendChild(view);

const proto = Object.getPrototypeOf(view);
proto.insertBefore = function insertBefore(node, ref) {
  if (node.parentNode) node.parentNode.removeChild(node);
  node.parentNode = this;
  const at = ref ? this.children.indexOf(ref) : -1;
  if (at < 0) this.children.push(node); else this.children.splice(at, 0, node);
  return node;
};
proto.closest = function closest(sel) {
  for (let n = this; n && n.nodeType === 1; n = n.parentNode) if (n.matches(sel)) return n;
  return null;
};
proto.removeAttribute = function removeAttribute(k) { delete this.attrs[k]; };
proto.contains = function contains(other) {
  for (let n = other; n; n = n.parentNode) if (n === this) return true;
  return false;
};
proto.cloneNode = function cloneNode() {
  const c = dom.makeEl(this.tagName.toLowerCase());
  c.attrs = { ...this.attrs };
  c.dataset = { ...this.dataset };
  return c;
};
proto.getBoundingClientRect = () => ({ top: 100, bottom: 200 });
proto.value = '';
Object.defineProperty(proto, 'firstChild', { get() { return this.children[0] || null; }, configurable: true });
Object.defineProperty(proto, 'isConnected', {
  get() { for (let n = this; n; n = n.parentNode) if (n === mainEl) return true; return false; },
  configurable: true,
});
globalThis.window.requestAnimationFrame ??= () => 0;

const app = dom.makeEl('div');
app.hidden = false;
globalThis.document.querySelector = (sel) => (sel === '#view-pourtoi' ? view : sel === '#app' ? app
  : sel.startsWith('#view-pourtoi ') ? view.querySelector(sel.slice('#view-pourtoi '.length)) : null);

const { setCurrent } = await import('../../../web/js/shell/state.js');
const FY = await import('../../../web/js/for-you/for-you.js');
const { ptState } = await import('../../../web/js/for-you/for-you-shared.js');

const makeQuestion = (id) => ({
  request_id: id,
  thread_id: id,
  thread_subject: `Thread ${id}`,
  author_handle: 'claude@host',
  content: `Decision ${id}\nChoose an option.`,
  options: ['Option A — fast', 'Option B — safe'],
  created_at: `2026-12-25T10:${String(id).padStart(2, '0')}:00Z`,
});

const makeThread = (id) => ({
  thread_id: id,
  subject: `Thread ${id}`,
  last_activity_at: `2026-12-25T10:${String(id).padStart(2, '0')}:00Z`,
  me_participant: true,
  pinned: id === 1,
  excerpts: [{ author: 'claude@host', excerpt: `Update ${id}`, created_at: `2026-12-25T10:${String(id).padStart(2, '0')}:00Z` }],
});

test('wide screen renders only shownThreads cards and keeps layout/card/bottom nodes when a new question arrives', async () => {
  isWide = true;
  setCurrent('pourtoi');
  store.clear();
  ptState.done.clear();
  ptState.current = null;
  const threads = Array.from({ length: 20 }, (_, i) => makeThread(i + 1));

  try {
    await FY.refreshForYou(true, undefined, Promise.resolve({
      questions: [makeQuestion(1)],
      decks: [],
      threads,
    }));

    const layoutBefore = view.querySelector('.pt-layout');
    const bottomBefore = view.querySelector('.pt-bottom');
    const cardBefore = view.querySelector('.pt-card.above');
    const renderedCardsBefore = view.querySelectorAll('.pt-thread');
    assert.equal(renderedCardsBefore.length, 6, 'wide frieze renders only the 6 shown threads');

    const optBtn = cardBefore.querySelector('.pt-copt');
    globalThis.document.activeElement = optBtn;
    mainEl.scrollTop = 240;

    await FY.refreshForYou(undefined, undefined, Promise.resolve({
      questions: [makeQuestion(2), makeQuestion(1)],
      decks: [],
      threads,
    }));

    assert.equal(view.querySelector('.pt-layout'), layoutBefore, '.pt-layout node is preserved');
    assert.equal(view.querySelector('.pt-bottom'), bottomBefore, '.pt-bottom node is preserved');
    assert.equal(view.querySelector('.pt-card.above'), cardBefore, 'open question card node is preserved');
    assert.equal(globalThis.document.activeElement, optBtn, 'focus on open card option survives refresh');
    assert.equal(mainEl.scrollTop, 240, 'scroll position survives refresh');
    assert.equal(view.querySelectorAll('.pt-thread')[0], renderedCardsBefore[0], 'thread card nodes stay untouched');
  } finally {
    globalThis.document.activeElement = null;
    FY.forgetForYou();
  }
});

test('refresh never drops typed input, focus, or an open menu', async () => {
  isWide = false;
  setCurrent('pourtoi');
  store.clear();
  ptState.done.clear();
  ptState.current = null;
  const threads = [makeThread(1), makeThread(2)];

  try {
    await FY.refreshForYou(true, undefined, Promise.resolve({
      questions: [makeQuestion(1)],
      decks: [],
      threads,
    }));

    const textarea = view.querySelector('.pt-card.above .pt-text');
    textarea.tagName = 'TEXTAREA';
    textarea.value = 'Draft in progress';
    globalThis.document.activeElement = textarea;

    const menu = view.querySelector('.pt-thread .pt-pmenu');
    delete menu.attrs.hidden;
    menu.hidden = false;
    mainEl.scrollTop = 180;

    await FY.refreshForYou(undefined, undefined, Promise.resolve({
      questions: [makeQuestion(2), makeQuestion(1)],
      decks: [],
      threads: [makeThread(1), { ...makeThread(2), excerpts: [{ author: 'claude@host', excerpt: 'Changed', created_at: '2026-12-25T11:00:00Z' }] }],
    }));

    assert.equal(view.querySelector('.pt-card.above .pt-text'), textarea, 'textarea node kept while typing');
    assert.equal(textarea.value, 'Draft in progress', 'typed text kept');
    assert.equal(globalThis.document.activeElement, textarea, 'focus kept');
    assert.equal(menu.hidden, false, 'open preset menu kept');
    assert.equal(mainEl.scrollTop, 180, 'scroll kept');
  } finally {
    globalThis.document.activeElement = null;
    FY.forgetForYou();
  }
});

test('return navigation (renderForYou(true)) followed by refresh keeps a single .pt-stack and updates it', async () => {
  isWide = true;
  setCurrent('pourtoi');
  store.clear();
  ptState.done.clear();
  ptState.current = null;
  const threads = [makeThread(1), makeThread(2)];

  try {
    await FY.refreshForYou(true, undefined, Promise.resolve({
      questions: [makeQuestion(1), makeQuestion(2)],
      decks: [],
      threads,
    }));
    const firstStack = view.querySelector('.pt-stack');
    assert.ok(firstStack);

    await FY.refreshForYou(true, undefined, Promise.resolve({
      questions: [makeQuestion(1), makeQuestion(2)],
      decks: [],
      threads,
    }));
    const stacksAfterReturn = view.querySelectorAll('.pt-stack');
    assert.equal(stacksAfterReturn.length, 1, 'return navigation leaves strictly one .pt-stack');
    assert.notEqual(stacksAfterReturn[0], firstStack, 'old .pt-stack is not retained in .p2-carousel-stage');
    assert.equal(view.querySelectorAll('.p2-carousel-stage').length, 1);
    assert.equal(view.querySelectorAll('.p2-peeks').length, 1);
    assert.equal(view.querySelectorAll('.pt-fr-head-bar').length, 1);
    assert.equal(view.querySelectorAll('.p2-history-panel').length, 1);

    await FY.refreshForYou(false, undefined, Promise.resolve({
      questions: [makeQuestion(2)],
      decks: [],
      threads,
    }));
    assert.equal(view.querySelectorAll('.pt-stack').length, 1);
    const activeCard = view.querySelector('.pt-stack .pt-card.above');
    assert.ok(activeCard);
    assert.ok(activeCard.textContent.includes('Decision 2'), 'single stack shows updated Decision 2');
    assert.ok(!activeCard.textContent.includes('Decision 1'), 'stale Decision 1 is gone');
  } finally {
    FY.forgetForYou();
  }
});
