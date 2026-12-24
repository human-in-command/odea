// The phone page of a deck: drawing a card finds the section it belongs to and shows its
// title above the card (#2036). Runs the screen module on a minimal DOM.
//
// COMMAND (from the repository root):
//   node --test tests/front/decks/deck-mobile-section.test.mjs
import test from 'node:test';
import assert from 'node:assert/strict';

class FakeElement {
  constructor(tag = '') {
    this.tag = tag;
    this.children = [];
    this.dataset = {};
    this.attributes = {};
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
  removeAttribute(name) { delete this.attributes[name]; }
  addEventListener() {}
  removeEventListener() {}
  querySelector() { return null; }
  querySelectorAll() { return []; }
}

globalThis.Node = FakeElement;
globalThis.document = {
  body: new FakeElement('body'),
  documentElement: new FakeElement('html'),
  createElement: (tag) => new FakeElement(tag),
  createElementNS: (_, tag) => new FakeElement(tag),
  createTextNode: (text) => Object.assign(new FakeElement('#text'), { ownText: String(text) }),
  querySelector: () => null,
  querySelectorAll: () => [],
  addEventListener() {},
  removeEventListener() {},
};
globalThis.window = globalThis;
globalThis.addEventListener = () => {};
globalThis.removeEventListener = () => {};
globalThis.matchMedia = () => ({ matches: false, addEventListener() {}, removeEventListener() {} });

const { createDeckMobile } = await import('../../../web/js/decks/decks-screen-mobile.js');
const { filteredView, DEFAULT_CHOICE } = await import('../../../web/js/decks/decks-pure.js');

test('a card drawn on a phone shows the title of its section', () => {
  const blocks = [
    { id: 1, type: 'section', heading: 'Delivery', version: 1 },
    { id: 2, type: 'text', content: 'A card of the section.', status: 'to_review', version: 1 },
  ];
  const view = filteredView(blocks, 'tout', DEFAULT_CHOICE);
  const state = { blocks: blocks, current: 2, later: new Set(), sending: new Set(), atEnd: false, mode: 'mobile' };
  const el = () => new FakeElement('div');
  const page = { stack: el(), sheet: el(), mProg: el(), mSom: el(), mSec: el(), filterM: el(), actionsM: el(), mToggle: el() };
  const { drawMobile } = createDeckMobile({
    ...page, state, center: el(), selBar: el(),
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
    answersLabel: () => "",
  });

  drawMobile(view);

  assert.equal(page.mSec.hidden, false);
  assert.match(page.mSec.textContent, /Delivery/);
  assert.equal(page.stack.children.length, 1);
});

test('a card drawn on a phone asks for its diagrams to be drawn (#2337)', async () => {
  const blocks = [{ id: 1, type: 'text', content: '```mermaid\ngraph TD; A-->B\n```', status: 'to_review', version: 1 }];
  const view = filteredView(blocks, 'tout', DEFAULT_CHOICE);
  const state = { blocks, current: 1, later: new Set(), sending: new Set(), atEnd: false, mode: 'mobile' };
  const el = () => new FakeElement('div');
  const page = { stack: el(), sheet: el(), mProg: el(), mSom: el(), mSec: el(), filterM: el(), actionsM: el(), mToggle: el() };
  const seen = [];
  const realQuerySelectorAll = document.querySelectorAll;
  document.querySelectorAll = (sel) => { seen.push(sel); return []; };
  try {
    const { drawMobile } = createDeckMobile({
      ...page, state, center: el(), selBar: el(),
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
      answersLabel: () => "",
    });
    drawMobile(view);
    // renderMermaid runs its pass asynchronously: wait for the queued microtasks
    await new Promise((resolve) => setTimeout(resolve, 0));
    assert.ok(seen.includes('.mermaid-block'), 'the phone page must ask for the diagrams to be drawn');
  } finally {
    document.querySelectorAll = realQuerySelectorAll;
  }
});
