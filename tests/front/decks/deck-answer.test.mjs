// The answer to a deck (#1674): one "Send" whose action follows the remarks and the panels
// sent back, the question beside the content, the recommended choice marked.
//
// COMMAND (from the repository root):
//   node --test tests/front/decks/deck-answer.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';

import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';
import {
  answerAction, answerCount, answerQuestion, panelInView, recommendedKey, sendsBack, unsentAnswer,
} from '../../../web/js/decks/decks-answer-pure.js';
import { isUntitledDiagram, outlineShown } from '../../../web/js/decks/decks-blocks-pure.js';

const CHOICES = [{ key: 'kept', label: 'Keep it' }, { key: 'to_redo', label: 'Redo it', resume: true }];
const panel = (id, status, extra = {}) => ({ id, type: 'text', content: 'A', status, choices: CHOICES, ...extra });

function installFakeDom() {
  const saved = {
    window: globalThis.window,
    document: globalThis.document,
    Node: globalThis.Node,
    location: globalThis.location,
    localStorage: globalThis.localStorage,
    CustomEvent: globalThis.CustomEvent,
    innerWidth: globalThis.innerWidth,
    matchMedia: globalThis.matchMedia,
    requestAnimationFrame: globalThis.requestAnimationFrame,
    cancelAnimationFrame: globalThis.cancelAnimationFrame,
    getComputedStyle: globalThis.getComputedStyle,
    addEventListener: globalThis.addEventListener,
    removeEventListener: globalThis.removeEventListener,
    dispatchEvent: globalThis.dispatchEvent,
  };

  class FakeNode {
    constructor(nodeType) {
      this.nodeType = nodeType;
      this.children = [];
      this.parentNode = null;
      this._textContent = '';
    }
    get parentElement() {
      return this.parentNode && this.parentNode.nodeType === 1 ? this.parentNode : null;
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
    appendChild(child) {
      if (child && child.nodeType === 11) {
        for (const grand of [...child.children]) this.appendChild(grand);
        return child;
      }
      if (child) {
        if (child.parentNode) child.parentNode.removeChild(child);
        child.parentNode = this;
        this.children.push(child);
      }
      return child;
    }
    removeChild(child) {
      const idx = this.children.indexOf(child);
      if (idx >= 0) {
        this.children.splice(idx, 1);
        child.parentNode = null;
      }
      return child;
    }
    append(...items) {
      for (const item of items) {
        if (item == null || item === false) continue;
        this.appendChild(item instanceof FakeNode ? item : createTextNode(String(item)));
      }
    }
    replaceChildren(...items) {
      for (const c of [...this.children]) c.parentNode = null;
      this.children = [];
      this._textContent = '';
      this.append(...items);
    }
    contains(other) {
      if (!other) return false;
      if (other === this) return true;
      return this.children.some((c) => c === other || (c.contains && c.contains(other)));
    }
  }

  function createTextNode(t) {
    const n = new FakeNode(3);
    n.nodeName = '#text';
    n._textContent = String(t ?? '');
    return n;
  }

  function matchSimple(el, sel) {
    if (!el || el.nodeType !== 1) return false;
    let rest = sel.trim();
    if (!rest) return false;
    const tagMatch = rest.match(/^([a-zA-Z][\w-]*)/);
    if (tagMatch) {
      if (el.tagName !== tagMatch[1].toUpperCase()) return false;
      rest = rest.slice(tagMatch[1].length);
    }
    while (rest) {
      if (rest[0] === '.') {
        const m = rest.match(/^\.([\w-]+)/);
        if (!m || !el.classList.contains(m[1])) return false;
        rest = rest.slice(m[0].length);
      } else if (rest[0] === '#') {
        const m = rest.match(/^#([\w-]+)/);
        if (!m || el.id !== m[1]) return false;
        rest = rest.slice(m[0].length);
      } else if (rest.startsWith(':not(')) {
        const end = rest.indexOf(')');
        const inner = rest.slice(5, end);
        if (matchSimple(el, inner)) return false;
        rest = rest.slice(end + 1);
      } else if (rest[0] === '[') {
        const m = rest.match(/^\[([\w-]+)(?:="([^"]*)")?\]/);
        if (!m) return false;
        const val = m[1] === 'hidden' ? (el.hidden ? '' : null)
          : m[1] === 'disabled' ? (el.disabled ? '' : null)
          : el.getAttribute(m[1]);
        if (m[2] !== undefined ? val !== m[2] : val === null) return false;
        rest = rest.slice(m[0].length);
      } else {
        return false;
      }
    }
    return true;
  }

  function matchSelector(el, sel) {
    return sel.split(',').map((s) => s.trim()).filter(Boolean).some((alt) => matchSimple(el, alt));
  }

  function createElement(tag) {
    const el = new FakeNode(1);
    el.tagName = String(tag).toUpperCase();
    el.nodeName = el.tagName;
    el.attributes = {};
    el.dataset = {};
    el.style = { setProperty(k, v) { this[k] = v; }, removeProperty(k) { delete this[k]; } };
    el.hidden = false;
    el.disabled = false;
    el.id = '';
    el.title = '';
    el.value = '';
    el.listeners = {};
    el._classes = new Set();
    Object.defineProperty(el, 'offsetParent', {
      get: () => (el.hidden ? null : {}),
    });
    el.classList = {
      add: (...cs) => cs.forEach((c) => { if (c) el._classes.add(c); }),
      remove: (...cs) => cs.forEach((c) => el._classes.delete(c)),
      contains: (c) => el._classes.has(c),
      toggle: (c, f) => {
        const on = f === undefined ? !el._classes.has(c) : !!f;
        if (on) el._classes.add(c); else el._classes.delete(c);
        return on;
      },
    };
    Object.defineProperty(el, 'className', {
      get: () => [...el._classes].join(' '),
      set: (v) => { el._classes = new Set(String(v || '').split(/\s+/).filter(Boolean)); },
    });
    el.setAttribute = (k, v) => {
      if (k === 'href') el.href = String(v);
      el.attributes[k] = String(v);
      if (k === 'id') el.id = String(v);
      if (k === 'title') el.title = String(v);
      if (k === 'hidden') el.hidden = true;
    };
    el.getAttribute = (k) => (k in el.attributes ? el.attributes[k] : null);
    el.removeAttribute = (k) => {
      delete el.attributes[k];
      if (k === 'hidden') el.hidden = false;
    };
    el.addEventListener = (type, fn) => {
      if (!el.listeners[type]) el.listeners[type] = [];
      el.listeners[type].push(fn);
    };
    el.removeEventListener = (type, fn) => {
      if (!el.listeners[type]) return;
      el.listeners[type] = el.listeners[type].filter((f) => f !== fn);
    };
    el.dispatchEvent = (ev) => {
      ev.target = ev.target || el;
      ev.currentTarget = el;
      for (const fn of [...(el.listeners[ev.type] || [])]) fn(ev);
      return true;
    };
    el.click = () => el.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });
    el.focus = () => { fakeDoc.activeElement = el; };
    el.getBoundingClientRect = () => ({ left: 0, top: 0, right: 100, bottom: 30, width: 100, height: 30 });
    el.matches = (sel) => matchSelector(el, sel);
    el.closest = (sel) => {
      let cur = el;
      while (cur) {
        if (matchSelector(cur, sel)) return cur;
        cur = cur.parentElement;
      }
      return null;
    };
    el.querySelectorAll = (sel) => {
      const out = [];
      const walk = (node) => {
        for (const c of node.children) {
          if (c.nodeType === 1) {
            if (matchSelector(c, sel)) out.push(c);
            walk(c);
          }
        }
      };
      walk(el);
      return out;
    };
    el.querySelector = (sel) => el.querySelectorAll(sel)[0] || null;
    return el;
  }

  const fakeDoc = {
    activeElement: null,
    listeners: {},
    createElement,
    createElementNS: (_ns, tag) => createElement(tag),
    createTextNode,
    createDocumentFragment: () => new FakeNode(11),
    addEventListener: (type, fn) => {
      if (!fakeDoc.listeners[type]) fakeDoc.listeners[type] = [];
      fakeDoc.listeners[type].push(fn);
    },
    removeEventListener: (type, fn) => {
      if (!fakeDoc.listeners[type]) return;
      fakeDoc.listeners[type] = fakeDoc.listeners[type].filter((f) => f !== fn);
    },
    dispatchEvent: (ev) => {
      for (const fn of [...(fakeDoc.listeners[ev.type] || [])]) fn(ev);
      return true;
    },
    querySelector: () => null,
    querySelectorAll: () => [],
  };
  fakeDoc.body = createElement('body');
  fakeDoc.documentElement = createElement('html');
  fakeDoc.documentElement.appendChild(fakeDoc.body);

  globalThis.Node = FakeNode;
  globalThis.document = fakeDoc;
  globalThis.window = globalThis;
  globalThis.innerWidth = 1280;
  globalThis.location = { pathname: '/', search: '', hash: '', href: 'http://localhost/' };
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  globalThis.CustomEvent = class CustomEvent {
    constructor(type, init = {}) { this.type = type; this.detail = init.detail; }
  };
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {}, removeEventListener() {} });
  globalThis.requestAnimationFrame = (cb) => setTimeout(cb, 0);
  globalThis.cancelAnimationFrame = (id) => clearTimeout(id);
  globalThis.getComputedStyle = () => ({ position: 'static' });
  globalThis.addEventListener = fakeDoc.addEventListener;
  globalThis.removeEventListener = fakeDoc.removeEventListener;
  globalThis.dispatchEvent = fakeDoc.dispatchEvent;

  return () => {
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  };
}

test('one Send: a remark or a panel sent back returns to the agent, otherwise the deck is filed', () => {
  const kept = [panel(1, 'kept'), panel(2, 'to_review')];
  const redone = [panel(1, 'kept'), panel(2, 'to_redo')];
  for (const [remarks, draft, blocks, action] of [
    [0, '', [], 'validate'],
    [0, '', kept, 'validate'],
    [0, '   ', kept, 'validate'],
    [1, '', kept, 'send'],
    [0, 'why this one?', kept, 'send'],
    [0, '', redone, 'send'],
    [2, 'and this', redone, 'send'],
    [1, '', [], 'send'],
  ]) assert.equal(answerAction({ remarks, draft, blocks }), action, JSON.stringify([remarks, draft, blocks]));
});

test('only a live panel whose verdict resumes the work is sent back', () => {
  assert.equal(sendsBack(panel(1, 'to_redo')), true);
  assert.equal(sendsBack(panel(1, 'kept')), false);
  assert.equal(sendsBack(panel(1, 'to_redo', { archived: true })), false);
  assert.equal(sendsBack(panel(1, 'to_redo', { panel: 9 })), false);
});

test('count, question, recommended choice and what is still unsent', () => {
  assert.equal(answerCount({ verdicts: 2, remarks: 1, draft: 'x' }), 4);
  assert.equal(answerCount(), 0);
  assert.equal(answerQuestion({ question: 'Which one?', title: 'T' }), 'Which one?');
  assert.equal(answerQuestion({ question: null, title: 'T' }), 'T');
  assert.equal(recommendedKey(panel(1, 'to_review', { recommended: 2 })), 'to_redo');
  assert.equal(recommendedKey(panel(1, 'to_review', { recommended: null })), null);
  assert.equal(recommendedKey(panel(1, 'to_review', { recommended: 3 })), null);
  assert.equal(unsentAnswer({ state: 'ready' }, 0), true);
  assert.equal(unsentAnswer({ state: 'reviewed' }, 0), false);
  assert.equal(unsentAnswer({ state: 'reviewed' }, 1), true);
});

test('no outline up to 5 panels, and an untitled diagram is named', () => {
  const many = (n) => Array.from({ length: n }, (_, i) => panel(i + 1, 'to_review'));
  assert.equal(outlineShown(many(5)), false);
  assert.equal(outlineShown(many(6)), true);
  assert.equal(outlineShown([...many(5), panel(9, 'kept', { archived: true })]), false);
  assert.equal(isUntitledDiagram({ type: 'text', content: '\n```mermaid\nflowchart LR\n```' }), true);
  assert.equal(isUntitledDiagram({ type: 'text', title: 'Flow', content: '```mermaid\nx\n```' }), false);
  assert.equal(isUntitledDiagram({ type: 'text', content: '## Flow\n```mermaid\nx\n```' }), false);
});

test('the column follows the panel being read', () => {
  const cards = [{ id: 1, top: -500, bottom: -10 }, { id: 2, top: 0, bottom: 600 }, { id: 3, top: 620, bottom: 900 }];
  assert.equal(panelInView(cards, 1, 800), 2);
  assert.equal(panelInView(cards, 3, 700), 2);
  assert.equal(panelInView(cards, 3, 800), 3);
  assert.equal(panelInView(cards, 1, 0), 1);
});

test('the column shows the question and one Send, keeps the field across rereads, and follows the remark', async () => {
  const restore = installFakeDom();
  try {
    const { createDeckAnswer } = await import('../../../web/js/decks/decks-screen-answer.js');
    setAppLanguage('en');
    let draft = '';
    let sent = 0;
    const answerEl = globalThis.document.createElement('section');
    const center = globalThis.document.createElement('main');
    center.getBoundingClientRect = () => ({ top: 0, height: 800 });
    globalThis.document.body.appendChild(answerEl);
    const b = panel(1, 'kept', { recommended: 2 });
    const state = {
      doc: { id: 5, nature: 'decide', title: 'Deck', question: 'Which one?', state: 'ready', pending_remarks: 0 },
      blocks: [b], remarks: [], mode: 'bureau', current: 1, sectionHeader: null, sending: new Set(), busy: false, silentChoices: 0,
    };
    const answer = createDeckAnswer({
      state, local: { threadState: 'open' }, answerEl, center, tid: 42, docId: 5,
      brs: { readDocument: () => draft, keepDocument: (_id, v) => { draft = v; } },
      isPastRound: () => false, canWrite: () => true, readOnlyReasonFor: () => '', openThread: () => true,
      reopenThread: () => {}, read: () => {}, archiveAction: () => {}, listAction: () => {},
      choice: () => CHOICES, isNatureReading: () => false, words: () => ({ Nom: 'Deck' }),
      block: () => b, choose: () => {}, decide: () => {}, exitPast: async () => { sent += 1; },
    });

    answer.drawAnswer();
    assert.equal(answerEl.querySelector('.trv-ans-q').textContent, 'Which one?');
    assert.equal(answerEl.querySelectorAll('.sends-agent').length, 1);
    assert.equal(answerEl.querySelector('.trv-ans-discuss').getAttribute('href'), '/threads/42');
    const choices = answerEl.querySelectorAll('.trv-ans-choice');
    assert.deepEqual(choices.map((c) => c.classList.contains('reco')), [false, true]);
    assert.deepEqual(choices.map((c) => c.classList.contains('mine')), [true, false]);
    const send = answerEl.querySelector('.trv-ans-send');
    const outcome = answerEl.querySelector('.trv-ans-outcome');
    assert.equal(send.textContent, 'Send');
    assert.equal(outcome.textContent, 'Settled: the deck will be filed away');

    const field = answerEl.querySelector('.trv-ans-text');
    field.value = 'why?';
    field.dispatchEvent({ type: 'input' });
    assert.equal(draft, 'why?');
    assert.equal(send.textContent, 'Send · 1');
    assert.equal(outcome.textContent, 'Goes back to the agent');
    assert.equal(field.classList.contains('mine'), true);

    state.doc = { ...state.doc, pending_remarks: 2 };
    answer.drawAnswer();
    assert.equal(answerEl.querySelector('.trv-ans-text'), field, 'the field is not rebuilt');
    assert.equal(send.textContent, 'Send · 3');

    send.click();
    assert.equal(sent, 1);
  } finally {
    restore();
  }
});
