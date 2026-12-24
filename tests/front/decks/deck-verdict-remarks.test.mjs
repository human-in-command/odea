// Unit and DOM behavior tests:
// - Pure merge helpers preserve saved remarks, previous_verdict, and open_proposals
// - Block draft store survives verdict updates and re-reads
// - Inline card and modal textareas flush live drafts via syncLiveDrafts() on draw() and decide()
// - decide() merges partial block responses via mergeBlockUpdate(), and sendRemark() in
//   decks-remark-send.js and decks-screen-remarks.js preserves remarks via mergeBlockRemark()
//
// COMMAND (from the repository root):
//   LANG=en_US.UTF-8 node --test tests/front/decks/deck-verdict-remarks.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';

import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';
import {
  drafts,
  mergeBlockRemark,
  mergeBlockUpdate,
  replaceBlock,
} from '../../../web/js/decks/decks-pure.js';

function memoryStorage() {
  const store = new Map();
  return {
    getItem: (k) => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => { store.set(k, String(v)); },
    removeItem: (k) => { store.delete(k); },
  };
}

function installFakeDom(fetchHandler) {
  const realSetTimeout = globalThis.setTimeout;
  const realClearTimeout = globalThis.clearTimeout;
  const timers = new Set();
  const saved = {
    window: globalThis.window,
    document: globalThis.document,
    Node: globalThis.Node,
    fetch: globalThis.fetch,
    location: globalThis.location,
    localStorage: globalThis.localStorage,
    CustomEvent: globalThis.CustomEvent,
    innerWidth: globalThis.innerWidth,
    matchMedia: globalThis.matchMedia,
    requestAnimationFrame: globalThis.requestAnimationFrame,
    cancelAnimationFrame: globalThis.cancelAnimationFrame,
    getComputedStyle: globalThis.getComputedStyle,
    getSelection: globalThis.getSelection,
    setTimeout: globalThis.setTimeout,
    clearTimeout: globalThis.clearTimeout,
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
    get childNodes() { return this.children; }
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
    get childElementCount() { return this.children.filter((c) => c.nodeType === 1).length; }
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
    el.style = { setProperty(k, v) { this[k] = v; } };
    el.hidden = false;
    el.disabled = false;
    el.id = '';
    el.title = '';
    el.value = '';
    el.scrollTop = 0;
    el.scrollHeight = 100;
    el.clientHeight = 100;
    el.listeners = {};
    el._classes = new Set();
    Object.defineProperty(el, 'isConnected', {
      get: () => fakeDoc.documentElement.contains(el),
    });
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
      el.attributes[k] = String(v);
      if (k === 'id') el.id = String(v);
      if (k === 'title') el.title = String(v);
      if (k === 'hidden') el.hidden = true;
      if (k.startsWith('data-')) {
        const camel = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
        el.dataset[camel] = String(v);
      }
    };
    el.getAttribute = (k) => {
      if (k in el.attributes) return el.attributes[k];
      if (k.startsWith('data-')) {
        const camel = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
        if (camel in el.dataset) return String(el.dataset[camel]);
      }
      return null;
    };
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
    el.setSelectionRange = () => {};
    el.scrollIntoView = () => {};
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
    querySelector: (sel) => fakeDoc.documentElement.querySelector(sel),
    querySelectorAll: (sel) => fakeDoc.documentElement.querySelectorAll(sel),
  };
  fakeDoc.body = createElement('body');
  const appRoot = createElement('div');
  appRoot.id = 'app';
  appRoot.hidden = true;
  fakeDoc.body.appendChild(appRoot);
  fakeDoc.documentElement = createElement('html');
  fakeDoc.documentElement.appendChild(fakeDoc.body);

  globalThis.Node = FakeNode;
  globalThis.document = fakeDoc;
  globalThis.window = globalThis;
  globalThis.innerWidth = 1280;
  globalThis.location = { pathname: '/', search: '', hash: '', href: 'http://localhost/' };
  globalThis.localStorage = memoryStorage();
  globalThis.CustomEvent = class CustomEvent {
    constructor(type, init = {}) { this.type = type; this.detail = init.detail; }
  };
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {}, removeEventListener() {} });
  globalThis.requestAnimationFrame = (cb) => realSetTimeout(cb, 0);
  globalThis.cancelAnimationFrame = (id) => realClearTimeout(id);
  globalThis.getComputedStyle = () => ({ position: 'static' });
  globalThis.getSelection = () => null;
  globalThis.setTimeout = (fn, ms, ...args) => {
    const t = realSetTimeout(fn, ms, ...args);
    timers.add(t);
    if (ms >= 100 && t && typeof t.unref === 'function') t.unref();
    return t;
  };
  globalThis.clearTimeout = (t) => {
    timers.delete(t);
    return realClearTimeout(t);
  };
  globalThis.fetch = async (url, opts) => {
    const res = await fetchHandler(String(url), opts || {});
    return {
      ok: (res.status || 200) < 400,
      status: res.status || 200,
      headers: { get: () => 'application/json' },
      json: async () => res.body,
      text: async () => JSON.stringify(res.body),
    };
  };
  globalThis.addEventListener = fakeDoc.addEventListener;
  globalThis.removeEventListener = fakeDoc.removeEventListener;
  globalThis.dispatchEvent = fakeDoc.dispatchEvent;

  return () => {
    for (const t of timers) realClearTimeout(t);
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  };
}

test('mergeBlockUpdate preserves saved remarks, previous_verdict, and open_proposals on status update', () => {
  const existingRemark = { id: 101, body: 'Tighten the crop on the left', author: { agent_type: 'human' } };
  const known = {
    id: 42,
    version: 1,
    status: 'to_review',
    remarks: [existingRemark],
    previous_verdict: { round: 1, version: 1, status: 'to_redo' },
    open_proposals: [7, 8],
  };

  // Single-block status endpoints return an updated block with empty remarks and proposals
  const serverResponse = {
    id: 42,
    version: 2,
    status: 'kept',
    remarks: [],
    open_proposals: [],
  };

  const merged = mergeBlockUpdate(known, serverResponse, { preserveProposals: true });
  assert.equal(merged.status, 'kept');
  assert.equal(merged.version, 2);
  assert.deepEqual(merged.remarks, [existingRemark]);
  assert.deepEqual(merged.previous_verdict, known.previous_verdict);
  assert.deepEqual(merged.open_proposals, [7, 8]);

  // Toggling verdict back to to_review or switching to a rating choice keeps remarks intact
  const toggled = mergeBlockUpdate(merged, { id: 42, version: 3, status: 'to_review', remarks: [] }, { preserveProposals: true });
  assert.equal(toggled.status, 'to_review');
  assert.equal(toggled.version, 3);
  assert.deepEqual(toggled.remarks, [existingRemark]);
  assert.deepEqual(toggled.open_proposals, [7, 8]);
});

test('replaceBlock preserves existing remarks when incoming block omits or empties remarks', () => {
  const r1 = { id: 10, body: 'Check contrast' };
  const r2 = { id: 11, body: 'Looks better now' };
  const blocks = [
    { id: 1, version: 1, status: 'to_review', remarks: [r1] },
    { id: 2, version: 1, status: 'to_review', remarks: [] },
  ];

  // Partial block response with empty remarks array
  const afterVerdict = replaceBlock(blocks, { id: 1, version: 2, status: 'rating_5', remarks: [] });
  assert.equal(afterVerdict[0].status, 'rating_5');
  assert.equal(afterVerdict[0].version, 2);
  assert.deepEqual(afterVerdict[0].remarks, [r1]);
  assert.equal(afterVerdict[1], blocks[1]);

  // Non-empty remarks from server are authoritative
  const afterFull = replaceBlock(afterVerdict, { id: 1, version: 3, status: 'kept', remarks: [r1, r2] });
  assert.deepEqual(afterFull[0].remarks, [r1, r2]);
});

test('mergeBlockRemark keeps prior remarks and appends the new remark without duplicates', () => {
  const r1 = { id: 1, body: 'First comment' };
  const r2 = { id: 2, body: 'Second comment' };
  const known = { id: 5, version: 1, status: 'to_review', remarks: [r1], open_proposals: [3] };

  // Server returns partial block without remarks alongside the created remark
  const withPartialBlock = mergeBlockRemark(known, { id: 5, version: 2, status: 'to_redo', remarks: [] }, r2);
  assert.equal(withPartialBlock.status, 'to_redo');
  assert.deepEqual(withPartialBlock.remarks, [r1, r2]);
  assert.deepEqual(withPartialBlock.open_proposals, [3]);

  // Server returns full block already containing r2: do not duplicate
  const withFullBlock = mergeBlockRemark(known, { id: 5, version: 2, status: 'to_redo', remarks: [r1, r2] }, r2);
  assert.deepEqual(withFullBlock.remarks, [r1, r2]);

  // Server returns only remark without block
  const withoutBlock = mergeBlockRemark(known, null, r2);
  assert.deepEqual(withoutBlock.remarks, [r1, r2]);
});

test('block draft text survives verdict updates and re-reads', () => {
  const d = drafts(memoryStorage());
  d.keep(42, 'Draft note typed before clicking rating');
  assert.equal(d.has(42), true);
  assert.equal(d.read(42), 'Draft note typed before clicking rating');

  // Simulating a block status update in state does not clear the draft store
  const blocks = [{ id: 42, version: 1, status: 'to_review', remarks: [] }];
  const updated = replaceBlock(blocks, { id: 42, version: 2, status: 'kept', remarks: [] });
  assert.equal(updated[0].status, 'kept');
  assert.equal(d.read(42), 'Draft note typed before clicking rating');
});

test('draw() and decide() flush live inline/modal drafts via syncLiveDrafts and mergeBlockUpdate preserves remarks', async () => {
  const requests = [];
  const existingRemark = { id: 101, body: 'Existing note', author: { handle: 'h@o', agent_type: 'human' }, created_at: '2026-12-01T10:00:00Z' };
  const restore = installFakeDom(async (url, opts) => {
    requests.push({ url, method: opts.method, body: JSON.parse(opts.body) });
    return {
      status: 200,
      body: {
        block: { id: 42, version: 2, status: 'kept', remarks: [], open_proposals: [] },
      },
    };
  });

  try {
    const { createDeckDraw } = await import('../../../web/js/decks/decks-screen-draw.js');
    const { createDeckDecide } = await import('../../../web/js/decks/decks-screen-decide.js');
    const { createDeckCard } = await import('../../../web/js/decks/decks-screen-card.js');
    const { createDeckBlockModal } = await import('../../../web/js/decks/decks-screen-block-modal.js');
    setAppLanguage('en');

    const brs = drafts(memoryStorage());
    const hostName = globalThis.document.createElement('div');
    const left = globalThis.document.createElement('aside');
    const center = globalThis.document.createElement('main');
    const stack = globalThis.document.createElement('div');
    const actionsM = globalThis.document.createElement('div');
    const mSom = globalThis.document.createElement('nav');
    const bModal = globalThis.document.createElement('div');
    const composition = globalThis.document.createElement('div');
    const signal = globalThis.document.createElement('div');
    hostName.append(left, center, stack, actionsM, mSom, bModal, composition, signal);
    globalThis.document.body.appendChild(hostName);

    const state = {
      doc: { id: 7, title: 'Deck', nature: 'decide', to_review: 1 },
      blocks: [{
        id: 42,
        type: 'text',
        content: 'Block body',
        version: 1,
        status: 'to_review',
        archived: false,
        remarks: [existingRemark],
        previous_verdict: { round: 1, version: 1, status: 'to_redo' },
        open_proposals: [7, 8],
      }],
      filter: 'tout',
      archives: false,
      current: 42,
      lastChosen: null,
      sectionHeader: null,
      target: null,
      mode: 'bureau',
      atEnd: false,
      later: new Set(),
      openRemarks: new Set(),
      remarks: [],
      remarksError: null,
      notes: new Map(),
      sending: new Set(),
      openInputs: new Set([42]),
      hideDiff: true,
      sig: '',
      sinceFeedback: false,
      modalBlock: null,
      silentChoices: 0,
    };

    const block = (id) => state.blocks.find((b) => b.id === id) || null;
    const choiceList = [{ key: 'kept', label: 'Kept' }, { key: 'to_redo', label: 'To redo' }, { key: 'discarded', label: 'Discarded' }];
    let cardApi;
    let modalApi;
    let drawApi;

    cardApi = createDeckCard({
      sectionBody: () => globalThis.document.createElement('div'),
      renderedText: (_id, txt, cssClass) => globalThis.document.createElement('div', { className: cssClass }),
      tid: 9,
      state,
      mediaViewer: () => ({}),
      renders: { take: (_k, fn) => fn() },
      isNatureReading: () => false,
      pill: () => globalThis.document.createElement('span'),
      previousVerdictAndDiff: () => null,
      versionsButton: () => null,
      blockActions: () => null,
      openPassageDiscussion: () => {},
      choose: () => {},
      brs,
      passageQuote: () => null,
      openBlockModal: (id) => modalApi.openBlockModal(id),
      draw: (...a) => drawApi.draw(...a),
      canWrite: () => true,
      pendingPassage: () => null,
      sendRemark: async () => ({}),
      showRefusal: () => {},
      readOnlyReasonFor: () => '',
      grid: () => false,
      center,
      openSheet: () => {},
      focusInput: () => {},
      decide: (...a) => decideApi.decide(...a),
    });

    modalApi = createDeckBlockModal({
      state,
      stack,
      openSheet: () => {},
      actionsM,
      selBar: globalThis.document.createElement('div'),
      selQ: globalThis.document.createElement('div'),
      bModal,
      block,
      visible: () => ({ cards: state.blocks, sections: [] }),
      tid: 9,
      blockBody: cardApi.blockBody,
      passageQuote: () => null,
      canWrite: () => true,
      brs,
      sendRemark: async () => ({}),
      draw: (...a) => drawApi.draw(...a),
      showRefusal: () => {},
      readOnlyReasonFor: () => '',
      readOnlyCauseFor: () => null,
      reopenThread: () => {},
      decision: cardApi.decision,
      panelOf: (id) => id,
    });

    drawApi = createDeckDraw({
      local: { threadState: 'open' },
      isPastRound: () => false,
      state,
      modeDoc: () => 'planche',
      boardCols: () => 1,
      laidOut: () => false,
      choice: () => choiceList,
      brs,
      left,
      center,
      stack,
      actionsM,
      mSom,
      bModal,
      hostName,
      composition,
      docId: 7,
      signalDoc: () => {},
      drawActions: () => {},
      drawAnswer: () => {},
      grid: () => false,
      visible: () => ({ cards: state.blocks, sections: [] }),
      drawBack: () => {},
      updateHelp: () => {},
      drawLeft: () => {},
      drawCenter: (v) => {
        center.replaceChildren(...v.cards.map((b) => cardApi.card(b)));
        if (state.modalBlock !== null) modalApi.renderBlockModal();
      },
      drawMobile: () => {},
      paintCardPassages: () => {},
      drawRemarks: () => {},
      title: globalThis.document.createElement('h2'),
      onTitle: globalThis.document.createElement('small'),
      words: () => ({ Nom: 'Deck' }),
      thread: { subject: 'Review' },
      toggle: globalThis.document.createElement('div'),
      mToggle: globalThis.document.createElement('div'),
      colsBar: globalThis.document.createElement('div'),
      sizeBar: globalThis.document.createElement('div'),
      bDiff: globalThis.document.createElement('button'),
      isNatureReading: () => false,
      seg: globalThis.document.createElement('div'),
      aShow: () => state.blocks,
      segG: globalThis.document.createElement('div'),
      choose: () => {},
      openSheet: () => {},
      focusInput: () => {},
      bMenu: globalThis.document.createElement('button'),
      menu: globalThis.document.createElement('div'),
      menuCtrl: { isOpen: () => false, open: () => {}, close: () => {} },
      read: () => {},
      canWrite: () => true,
      chooseFiles: () => {},
      detachAction: () => {},
      confirmArchiver: () => {},
      canFile: () => false,
      sectionDialog: () => {},
      openThread: () => true,
      togglePin: () => {},
      listAction: () => {},
      goNext: () => {},
      reclassify: () => {},
    });

    const decideApi = createDeckDecide({
      signal,
      setCurrent: (id) => { state.current = id; },
      panelOf: (id) => id,
      light: () => {},
      local: { threadState: 'open' },
      draw: (...a) => drawApi.draw(...a),
      readingZone: () => center,
      state,
      center,
      ids: () => state.blocks.map((b) => b.id),
      stack,
      block,
      canWrite: () => true,
      syncLiveDrafts: drawApi.syncLiveDrafts,
      tid: 9,
      words: () => ({ Nom: 'Deck' }),
      read: () => {},
    });

    // 1. Initial draw renders the inline textarea [data-bloc="42"][data-f="ta42"].
    drawApi.draw(true);
    const inlineTa = center.querySelector('textarea[data-bloc="42"][data-f="ta42"]');
    assert.ok(inlineTa);

    // Mutate inline textarea value without firing input event: draw() must flush via syncLiveDrafts().
    inlineTa.value = 'Inline draft before redraw';
    drawApi.draw(true);
    assert.equal(brs.read(42), 'Inline draft before redraw');

    // 2. Close inline composer, open block modal, locate modal textarea [data-bloc="42"][data-f="mta42"].
    state.openInputs.delete(42);
    brs.keep(42, '');
    drawApi.draw(true);
    assert.equal(center.querySelector('textarea[data-bloc="42"][data-f="ta42"]'), null);
    modalApi.openBlockModal(42);
    const modalTa = bModal.querySelector('textarea[data-bloc="42"][data-f="mta42"]');
    assert.ok(modalTa);

    // Mutate modal textarea value without firing input event and call decide().
    modalTa.value = 'Modal draft before verdict';
    await decideApi.decide(42, 'kept', false, true);

    assert.equal(requests.length, 1);
    assert.equal(requests[0].url, '/api/v3/ui/threads/9/blocks/42/status');
    assert.deepEqual(requests[0].body, { status: 'kept', version: 1, silent: true });

    // Live modal draft survived decide() + redraw, and remarks/proposals/previous_verdict were kept.
    assert.equal(brs.read(42), 'Modal draft before verdict');
    assert.equal(state.blocks[0].status, 'kept');
    assert.equal(state.blocks[0].version, 2);
    assert.deepEqual(state.blocks[0].remarks, [existingRemark]);
    assert.deepEqual(state.blocks[0].open_proposals, [7, 8]);
    assert.deepEqual(state.blocks[0].previous_verdict, { round: 1, version: 1, status: 'to_redo' });

    modalApi.closeBlockModal(false);
  } finally {
    restore();
  }
});

test('sendRemark in decks-remark-send and decks-screen-remarks preserves prior remarks via mergeBlockRemark', async () => {
  const existingRemark = { id: 101, body: 'Initial note', author: { handle: 'h@o', agent_type: 'human' } };
  let nextRemarkId = 200;
  const restore = installFakeDom(async () => {
    nextRemarkId += 1;
    return {
      status: 200,
      body: {
        block: { id: 42, version: nextRemarkId - 198, status: 'to_redo', remarks: [] },
        remark: {
          id: nextRemarkId,
          block_id: 42,
          body: `Note ${nextRemarkId}`,
          author: { handle: 'h@o', agent_type: 'human' },
          created_at: '2026-12-01T11:00:00Z',
        },
      },
    };
  });

  try {
    const { createRemarkSend } = await import('../../../web/js/decks/decks-remark-send.js');
    const { createDeckRemarks } = await import('../../../web/js/decks/decks-screen-remarks.js');
    setAppLanguage('en');

    const brs = drafts(memoryStorage());
    const state = {
      doc: { id: 7, title: 'Deck', nature: 'decide' },
      blocks: [{ id: 42, type: 'text', content: 'Text', version: 1, status: 'to_review', archived: false, remarks: [existingRemark], open_proposals: [3] }],
      remarks: [],
      remarksError: null,
      marginThreads: [],
      target: 42,
      mode: 'bureau',
      remarksSig: '',
      composerSig: '',
      listCount: 0,
      unmounted: false,
    };
    const block = (id) => state.blocks.find((b) => b.id === id) || null;

    // 1. Margin sendRemark preserves existingRemark and appends remark 201.
    const send = createRemarkSend({
      state,
      tid: 9,
      docId: 7,
      block,
      read: () => {},
      words: () => ({ ce: 'this', le: 'the' }),
    });

    await send.envoyerRemarque(42, null, 'Margin note');
    assert.deepEqual(state.blocks[0].remarks.map((r) => r.id), [101, 201]);
    assert.deepEqual(state.blocks[0].open_proposals, [3]);

    // 2. Remarks panel composer send click preserves [101, 201] and appends remark 202.
    const composition = globalThis.document.createElement('div');
    const right = globalThis.document.createElement('aside');
    const headRem = globalThis.document.createElement('div');
    const listRem = globalThis.document.createElement('div');
    globalThis.document.body.append(right);

    const remarksApi = createDeckRemarks({
      state,
      sheet: globalThis.document.createElement('div'),
      openSheet: () => {},
      headRem,
      listRem,
      composition,
      footerMargin: globalThis.document.createElement('div'),
      right,
      block,
      canWrite: () => true,
      threadCard: () => globalThis.document.createElement('div'),
      words: () => ({ ce: 'this', le: 'the' }),
      order: (x) => x,
      blockLink: () => globalThis.document.createElement('span'),
      passageQuote: () => null,
      readingNote: () => '',
      blockChip: () => globalThis.document.createElement('span'),
      pendingPassage: () => null,
      brs,
      docId: 7,
      draw: () => {},
      tid: 9,
      viewRemarkSent: () => {},
      read: () => {},
      sendRemark: send.envoyerRemarque,
      showRefusal: () => {},
    });

    remarksApi.drawRemarks();
    const compTa = composition.querySelector('.trv-composition-text');
    const sendBtn = composition.querySelector('.btn.primary');
    assert.ok(compTa);
    assert.ok(sendBtn);

    compTa.value = 'Panel remark text';
    sendBtn.click();
    await new Promise((r) => setTimeout(r, 0));

    assert.deepEqual(state.blocks[0].remarks.map((r) => r.id), [101, 201, 202]);
    assert.deepEqual(state.blocks[0].open_proposals, [3]);
  } finally {
    restore();
  }
});

test('each further content has its own comment button, and what is written on it stays reachable', async () => {
  const restore = installFakeDom(async () => ({ status: 200, body: {} }));
  try {
    const { createDeckCard } = await import('../../../web/js/decks/decks-screen-card.js');
    setAppLanguage('en');
    const brs = drafts(memoryStorage());
    const opened = [];
    const state = {
      doc: { id: 7, nature: 'decide' }, blocks: [], mode: 'bureau', notes: new Map(), sending: new Set(),
      openInputs: new Set(), current: 1, sectionHeader: null, target: null,
    };
    const card = createDeckCard({
      sectionBody: () => null,
      renderedText: () => globalThis.document.createElement('div'),
      tid: 9,
      state,
      mediaViewer: () => ({}),
      // the image frame loads its file after the test: an empty frame stands for it
      renders: { take: () => globalThis.document.createElement('div') },
      isNatureReading: () => false,
      pill: () => globalThis.document.createElement('span'),
      previousVerdictAndDiff: () => null,
      versionsButton: () => null,
      blockActions: () => {
        const actions = globalThis.document.createElement('span');
        actions.className = 'trv-gb';
        return actions;
      },
      openPassageDiscussion: () => {},
      choose: () => {},
      brs,
      passageQuote: () => null,
      openBlockModal: () => {},
      draw: () => {},
      canWrite: () => true,
      pendingPassage: () => null,
      sendRemark: async () => ({}),
      showRefusal: () => {},
      readOnlyReasonFor: () => '',
      grid: () => false,
      center: globalThis.document.createElement('main'),
      openSheet: () => opened.push(state.target),
      focusInput: () => {},
      decide: () => {},
    }).card;
    const remark = { id: 5, body: 'On the image', author: { handle: 'h@o', agent_type: 'human' } };
    const content = { id: 2, panel: 1, type: 'text', content: 'Attached', version: 1, remarks: [remark] };
    const panel = (extra = {}) => ({ id: 1, type: 'text', content: 'Title', version: 1, remarks: [], contents: [{ ...content, ...extra }] });
    const count = (el, sel) => el.querySelectorAll(sel).length;

    let el = card(panel());
    assert.equal(count(el, '.trv-rq'), 2, 'one for the panel, one for its content');
    assert.equal(count(el.querySelector('.trv-meta'), '.trv-rq'), 1, 'the panel on the signature line');
    assert.equal(count(el.querySelector('.trv-part'), '.trv-rq'), 1, 'the content on its own row');
    assert.equal(count(el, '.trv-dec'), 0, 'no row for the button alone');
    assert.equal(count(el.querySelector('.trv-part'), '.trv-rs-r'), 1, 'the remark on the content shows');
    assert.equal(count(el, 'textarea'), 0);

    brs.keep(2, 'a draft on the image');
    el = card(panel());
    assert.equal(count(el, 'textarea'), 0, 'a kept draft does not open its field by itself');
    assert.equal(count(el.querySelector('.trv-part'), '.trv-rs-r.draft-unsent'), 1);
    state.openInputs.add(2);
    el = card(panel());
    assert.equal(el.querySelector('.trv-part').querySelector('textarea').value, 'a draft on the image');
    state.openInputs.delete(2);

    const choices = [{ key: 'kept', label: 'Kept' }, { key: 'discarded', label: 'Discarded' }];
    el = card(panel({ choices }));
    assert.equal(count(el.querySelector('.trv-part').querySelector('.trv-dec'), 'button'), 3, 'its two choices and its comment button');
    assert.equal(count(el, '.trv-rq'), 2);

    // under an image with neither caption nor choices, the actions go on its corner
    const image = { type: 'attachment', attachment: { id: 'a', name: 'mockup.png', type: 'image/png' } };
    el = card(panel(image));
    assert.equal(count(el.querySelector('.trv-part-img'), '.trv-rq'), 1, 'the comment button on the corner');
    assert.equal(count(el.querySelector('.trv-part'), '.trv-part-f'), 0, 'no row under the image');
    el = card(panel({ ...image, caption: 'Mockup' }));
    assert.equal(count(el.querySelector('.trv-part-f'), '.trv-gb'), 1);
    assert.equal(count(el, '.trv-part-img'), 0);

    // the labels under a block follow the interface language
    el = card(panel({ remarks: [remark, { ...remark, id: 6 }, { ...remark, id: 7 }] }));
    const under = el.querySelector('.trv-part');
    assert.equal(under.querySelector('.trv-rs-more').textContent, '+ 1 more');
    assert.equal(under.querySelector('.trv-rs-r').getAttribute('title'), 'Open the full discussion');
    assert.match(under.textContent, /Draft.*not noted yet/);

    state.mode = 'mobile';
    el = card(panel());
    assert.equal(count(el, '.trv-rq'), 1);
    assert.equal(count(el.querySelector('.trv-meta'), '.trv-rq'), 0);
    el.querySelector('.trv-part').querySelector('.trv-rq').click();
    assert.deepEqual(opened, [2]);
    const lines = el.querySelector('.trv-part').querySelectorAll('.trv-rs-r');
    assert.equal(lines.length, 2, 'remark and draft');
    lines[1].click();
    assert.deepEqual(opened, [2, 2]);
  } finally {
    restore();
  }
});
