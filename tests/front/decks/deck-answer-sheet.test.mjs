import test, { afterEach, beforeEach } from 'node:test';
import assert from 'node:assert/strict';

class FakeElement {
  constructor(tag = '') {
    this.tag = tag;
    this.children = [];
    this.dataset = {};
    this.attributes = {};
    this.listeners = {};
    this.style = { setProperty() {}, removeProperty() {} };
    this.classList = { add() {}, remove() {}, toggle() {}, contains: () => false };
    this.hidden = false;
    this.ownText = '';
  }
  get textContent() { return this.ownText + this.children.map((c) => c.textContent).join(''); }
  set textContent(v) { this.ownText = String(v); this.children = []; }
  get firstChild() { return this.children[0] || null; }
  append(...nodes) {
    this.children.push(...nodes.map((n) => (n instanceof FakeElement ? n : Object.assign(new FakeElement('#text'), { ownText: String(n) }))));
  }
  appendChild(node) { this.append(node); return node; }
  removeChild(node) { this.children = this.children.filter((c) => c !== node); return node; }
  replaceChildren(...nodes) { this.children = []; this.ownText = ''; this.append(...nodes); }
  setAttribute(name, value) { this.attributes[name] = String(value); }
  getAttribute(name) { return this.attributes[name] ?? null; }
  removeAttribute(name) { delete this.attributes[name]; }
  addEventListener(type, fn) { (this.listeners[type] ||= []).push(fn); }
  removeEventListener() {}
  fire(type) { for (const fn of this.listeners[type] || []) fn({ type, target: this, preventDefault() {}, stopPropagation() {} }); }
  querySelector() { return null; }
  querySelectorAll() { return []; }
  focus() {}
  contains() { return false; }
  before() {}
}

function installDom() {
  const names = ['Node', 'document', 'window', 'innerWidth', 'addEventListener', 'removeEventListener', 'matchMedia'];
  const saved = names.map((n) => [n, Object.getOwnPropertyDescriptor(globalThis, n)]);
  globalThis.Node = FakeElement;
  globalThis.document = {
    body: new FakeElement('body'),
    documentElement: new FakeElement('html'),
    activeElement: null,
    createElement: (tag) => new FakeElement(tag),
    createElementNS: (_, tag) => new FakeElement(tag),
    createTextNode: (text) => Object.assign(new FakeElement('#text'), { ownText: String(text) }),
    querySelector: () => null,
    querySelectorAll: () => [],
    addEventListener() {},
    removeEventListener() {},
  };
  globalThis.window = globalThis;
  globalThis.innerWidth = 390;
  globalThis.addEventListener = () => {};
  globalThis.removeEventListener = () => {};
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {}, removeEventListener() {} });
  return () => {
    for (const [n, d] of saved) {
      if (d) Object.defineProperty(globalThis, n, d);
      else delete globalThis[n];
    }
  };
}
installDom();
let restoreDom = () => {};
beforeEach(() => { restoreDom = installDom(); });
afterEach(() => restoreDom());

const { createDeckMobile } = await import('../../../web/js/decks/decks-screen-mobile.ts');
const { filteredView, DEFAULT_CHOICE } = await import('../../../web/js/decks/decks-pure.ts');

function findByClass(node, name) {
  if (String(node.className || node.attributes.class || '').split(' ').includes(name)) return node;
  for (const c of node.children) {
    const hit = findByClass(c, name);
    if (hit) return hit;
  }
  return null;
}

function findByF(node, f) {
  if (node.dataset && node.dataset.f === f) return node;
  for (const c of node.children) {
    const hit = findByF(c, f);
    if (hit) return hit;
  }
  return null;
}

function mount(count, doc = null, atEnd = false) {
  const blocks = [{ id: 2, type: 'text', content: 'A card.', status: 'to_review', version: 1, choices: [{ key: 'kept', label: 'Keep' }, { key: 'to_redo', label: 'Redo' }] }];
  const state = { blocks, current: 2, later: new Set(), sending: new Set(), atEnd, mode: 'mobile', doc };
  const el = () => new FakeElement('div');
  const page = { stack: el(), sheet: el(), mProg: el(), mSom: el(), mSec: el(), filterM: el(), actionsM: el(), mToggle: el() };
  const answerEl = el();
  const { drawMobile, closeAnswers } = createDeckMobile({
    ...page, state, center: el(), selBar: el(), answerEl,
    brs: { has: () => false },
    block: (id) => blocks.find((b) => b.id === id) || null,
    choice: () => DEFAULT_CHOICE,
    words: () => ({}),
    canWrite: () => true,
    grid: () => false,
    banner: () => null,
    draftBanner: () => null,
    readOnlyReasonFor: () => '',
    blockActions: () => null,
    sectionAttachment: () => null,
    card: () => el(),
    decidable: () => true,
    aShow: () => blocks,
    ids: () => blocks.map((b) => b.id),
    answersLabel: () => `Vos réponses · ${count.value}`,
    syncBack: () => {},
    draw: () => {},
    drawRemarks: () => {},
    focusInput: () => {},
  });
  drawMobile(filteredView(blocks, 'tout', DEFAULT_CHOICE));
  const answersButton = findByF(page.actionsM, 'o-answers');
  page.actionsM.querySelector = (sel) => (sel === '[data-f="o-answers"]' ? answersButton : null);
  return { answerEl, answersButton, closeAnswers, actionsM: page.actionsM, stack: page.stack };
}

test('"Your answers" on a phone shows the count left after a general remark typed in the sheet', () => {
  const count = { value: 0 };
  const { answersButton, closeAnswers } = mount(count);
  assert.ok(answersButton, 'the phone page draws the "Your answers" button');
  answersButton.fire('click');
  count.value = 1;
  closeAnswers();
  assert.equal(answersButton.textContent, 'Vos réponses · 1');
});

test('the answer column is a dialog only while the phone sheet is open', () => {
  const { answerEl, answersButton, closeAnswers } = mount({ value: 0 });
  assert.equal(answerEl.attributes.role, undefined);
  assert.equal(answerEl.attributes['aria-label'], undefined);
  answersButton.fire('click');
  assert.equal(answerEl.attributes.role, 'dialog');
  closeAnswers();
  assert.equal(answerEl.attributes.role, undefined);
  assert.equal(answerEl.attributes['aria-label'], undefined);
});

test('a deck attached read-only offers no choice button on a phone, and keeps the arrows and "Your answers"', () => {
  const own = mount({ value: 0 }).actionsM;
  assert.ok(findByF(own, 'o-st-kept'), 'its own deck offers the choices');
  assert.equal(findByClass(own, 'trv-choices-ro'), null);
  const ro = mount({ value: 0 }, { is_origin: false, origin_thread_id: 7, access_mode: 'read' });
  assert.equal(findByF(ro.actionsM, 'o-st-kept'), null);
  assert.ok(ro.answersButton);
  assert.ok(findByF(ro.actionsM, 'o-nav1'));
  assert.ok(findByClass(ro.actionsM, 'trv-choices-ro'), 'the choices stay readable');
});

test('the end of the pile of a read-only deck keeps the arrows on a phone', () => {
  const doc = { is_origin: false, origin_thread_id: 7, access_mode: 'read' };
  const ro = mount({ value: 0 }, doc, true);
  assert.ok(findByClass(ro.stack, 'trv-end'));
  assert.ok(findByF(ro.actionsM, 'o-nav1'));
});
