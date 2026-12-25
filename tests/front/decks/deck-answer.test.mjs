// The answer to a deck (#1674, #2307): one "Send" whose action follows the remarks, the panels
// sent back and those left empty, "Your answers" beside the content, filing without answering.
//
// COMMAND (from the repository root):
//   node --test tests/front/decks/deck-answer.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';

import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';
import {
  answerElsewhere, sentElsewhere, choicesElsewhere, answerCount, answerLines, emptyChoices, recommendedKey, unsentAnswer,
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

test('"Your answers": the choice made, else a remark, else empty; a panel without choices is left out', () => {
  setAppLanguage('en');
  const remark = (id, agent_type = 'human') => ({ id, body: 'x', author: { handle: 'h@o', agent_type } });
  const blocks = [
    panel(1, 'kept'),
    panel(2, 'to_review', { remarks: [remark(10)] }),
    panel(3, 'to_review', { contents: [{ id: 30, type: 'attachment', remarks: [remark(11)] }] }),
    panel(4, 'to_review', { remarks: [remark(12, 'ai'), { ...remark(13), resolved_at: '2026-12-01T10:00:00Z' }] }),
    { id: 5, type: 'text', content: 'No choice', choices: [] },
  ];
  assert.deepEqual(answerLines(blocks).map((l) => [l.block.id, l.kind, l.label]),
    [[1, 'choice', 'Keep it'], [2, 'remark', 'comment'], [3, 'remark', 'comment'], [4, 'empty', 'empty']]);
  assert.deepEqual(answerLines(blocks, [11]).map((l) => l.kind), ['choice', 'empty', 'remark', 'empty'],
    'a remark already sent does not count');
  assert.equal(emptyChoices(blocks), 3);
});

test('"Your answers": a choice with a remark on the panel or on an image says "comment" after its name, in both languages', () => {
  const remark = (id) => ({ id, body: 'x', author: { handle: 'h@o', agent_type: 'human' } });
  const blocks = [
    panel(1, 'kept'),
    panel(2, 'kept', { remarks: [remark(10)] }),
    panel(3, 'kept', { contents: [{ id: 30, type: 'attachment', remarks: [remark(11)] }] }),
    panel(4, 'to_review', { contents: [{ id: 40, type: 'attachment', remarks: [remark(12)] }] }),
  ];
  const cases = (round) => answerLines(blocks, round).map((l) => [l.kind, l.label, l.note]);
  setAppLanguage('en');
  assert.deepEqual(cases(), [
    ['choice', 'Keep it', ''],
    ['choice', 'Keep it', 'comment'],
    ['choice', 'Keep it', 'comment'],
    ['remark', 'comment', ''],
  ]);
  assert.deepEqual(cases([10, 11]), [
    ['choice', 'Keep it', ''],
    ['choice', 'Keep it', 'comment'],
    ['choice', 'Keep it', 'comment'],
    ['empty', 'empty', ''],
  ], 'a remark already sent does not count, with a choice either');
  setAppLanguage('fr');
  assert.deepEqual(answerLines(blocks.slice(1, 2)).map((l) => [l.label, l.note]), [['Keep it', 'commentaire']]);
  setAppLanguage('en');
});

test('count, recommended choice and what is still unsent', () => {
  assert.equal(answerCount({ blocks: [panel(1, 'kept'), panel(2, 'to_redo'), panel(3, 'to_review')], remarks: 1, draft: 'x' }), 4);
  assert.equal(answerCount(), 0);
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

test('"Your answers" of a read-only deck does not count the choices made in its own thread', async () => {
  const restore = installFakeDom();
  try {
    const { answersLabelOf } = await import('../../../web/js/decks/decks-screen-answer.js');
    const state = {
      doc: { id: 5, is_origin: false, origin_thread_id: 7, access_mode: 'read' },
      blocks: [panel(1, 'kept')],
    };
    assert.match(answersLabelOf({ state, brs: { read: () => '', readDocument: () => '' }, docId: 5 }), /· 0$/);
  } finally {
    restore();
  }
});

test('the column lists the answers, keeps the field across rereads, sends, then says the answer left', async () => {
  const restore = installFakeDom();
  try {
    const { createDeckAnswer } = await import('../../../web/js/decks/decks-screen-answer.js');
    setAppLanguage('en');
    let draft = '';
    let sent = 0;
    let shown = 0;
    const filing = [];
    const answerEl = globalThis.document.createElement('section');
    globalThis.document.body.appendChild(answerEl);
    const state = {
      doc: { id: 5, nature: 'decide', title: 'Deck', question: 'Which one?', state: 'ready', pending_remarks: 0 },
      blocks: [panel(1, 'to_review'), panel(2, 'to_review')], sending: new Set(), busy: false, silentChoices: 0,
    };
    const answer = createDeckAnswer({
      state, local: { threadState: 'open' }, answerEl, closeAnswers: () => {}, tid: 42, docId: 5,
      brs: { read: () => '', keep: () => {}, readDocument: () => draft, keepDocument: (_id, v) => { draft = v; } },
      isPastRound: () => false, canWrite: () => true, readOnlyReasonFor: () => '', openThread: () => true,
      reopenThread: () => {}, read: () => {}, archiveAction: () => {}, listAction: () => {},
      isNatureReading: () => false, showBlock: (id) => { shown = id; }, fileUnanswered: (unsent) => filing.push(unsent),
      exitPast: async () => { sent += 1; state.doc = { ...state.doc, state: 'reviewed', pending_remarks: 0 }; state.feedbackSent = true; },
    });
    const one = (sel) => answerEl.querySelector(sel);

    answer.drawAnswer();
    assert.ok(!answerEl.textContent.includes('Which one?'), 'the deck question is gone');
    assert.equal(answerEl.querySelectorAll('.sends-agent').length, 1);
    assert.equal(one('.trv-ans-discuss').getAttribute('href'), '/threads/42');
    const send = one('.trv-ans-send');
    const outcome = one('.trv-ans-outcome');
    assert.equal(send.textContent, 'Send my answers');
    assert.equal(send.disabled, true, 'nothing chosen, nothing written');
    one('.trv-ans-file').click();

    state.blocks = [panel(1, 'kept'), panel(2, 'to_review')];
    answer.drawAnswer();
    assert.equal(send.textContent, 'Send my answers · 1');
    assert.equal(send.disabled, false);
    assert.equal(outcome.textContent, '1 choice left empty: the agent will know');
    assert.deepEqual(answerEl.querySelectorAll('.trv-ans-value').map((x) => x.textContent), ['Keep it', 'empty']);
    answerEl.querySelectorAll('.trv-ans-line')[1].click();
    assert.equal(shown, 2);
    one('.trv-ans-file').click();
    assert.deepEqual(filing, [false, true]);
    state.blocks = [panel(1, 'kept'), panel(2, 'to_review', { remarks: [{ id: 9, body: 'x', author: { handle: 'h@o', agent_type: 'human' } }] })];
    state.doc = { ...state.doc, pending_remarks: 1, pending_remark_ids: [9] };
    answer.drawAnswer();
    assert.equal(outcome.textContent, 'Goes back to the agent', 'a remarked panel is not told as empty');
    state.blocks = [panel(1, 'kept'), panel(2, 'to_review')];
    state.doc = { ...state.doc, pending_remarks: 0, pending_remark_ids: [] };
    answer.drawAnswer();

    const field = one('.trv-ans-text');
    field.value = 'why?';
    field.dispatchEvent({ type: 'input' });
    assert.equal(draft, 'why?');
    assert.equal(send.textContent, 'Send my answers · 2');
    assert.equal(field.classList.contains('mine'), true);
    answer.drawAnswer();
    assert.equal(one('.trv-ans-text'), field, 'the field is not rebuilt');

    draft = '';
    send.click();
    assert.equal(sent, 1);
    await new Promise((r) => setTimeout(r, 0));
    assert.match(one('.trv-ans-sent').textContent, /^SentThe agent has it/);
    assert.equal(send.textContent, 'Send the addition');
    assert.equal(send.disabled, true);
    assert.equal(one('.trv-ans-file').hidden, true);
    field.value = 'one more thing';
    field.dispatchEvent({ type: 'input' });
    assert.equal(send.disabled, false);
    field.value = '';
    field.dispatchEvent({ type: 'input' });
    state.doc = { ...state.doc, pending_remarks: 1, pending_remark_ids: [11] };
    answer.drawAnswer();
    assert.equal(send.disabled, false, 'a remark written on a panel after the send can leave');

    // after a reload, only what the server records says the answer left
    state.doc = { ...state.doc, pending_remarks: 0, pending_remark_ids: [], answered: true };
    state.feedbackSent = false;
    state.human = { state: 'filed', comment: 'read' };
    answer.drawAnswer();
    assert.equal(answerEl.classList.contains('is-sent'), true);
    state.doc = { ...state.doc, answered: false };
    answer.drawAnswer();
    assert.equal(answerEl.classList.contains('is-sent'), false, 'filed without answering claims nothing');
  } finally {
    restore();
  }
});

test('a deck attached read-only: where to answer it, and what is said once the remark left', () => {
  setAppLanguage('en');
  const attached = { id: 4, is_origin: false, origin_thread_id: 12, access_mode: 'read' };
  assert.deepEqual(answerElsewhere({ ...attached, origin_answerable: true }),
    { href: '/threads/12/doc/t4', text: 'Answer in the original thread' });
  assert.deepEqual(answerElsewhere(attached),
    { href: null, text: 'Read-only here: the choices are made in the original thread.' });
  assert.equal(choicesElsewhere({ ...attached, access_mode: 'edit', origin_has_active_gateway: true }), true);
  assert.equal(answerElsewhere({ ...attached, access_mode: 'edit' }), null);
  assert.equal(answerElsewhere({ id: 4, is_origin: true, access_mode: 'read' }), null);
  assert.equal(sentElsewhere([panel(1, 'to_review')]),
    'The agent has your remark. The deck still waits for your choices in the original thread.');
  assert.equal(sentElsewhere([]), 'The agent has your remark.');
});
