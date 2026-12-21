// Unit and DOM behavior tests for the deck/document end-of-review bar (GH #415):
// - Main button is "Send and file away" on wide (1440 px) and narrow (390 px) layouts, keeping pending count
// - Secondary menu holds "Send (wait for a round)" then "Send and discuss"
// - Tooltips in FR and EN state whether the deck/document is filed, and "Send and discuss" states it stays open
// - Real DOM rendering and menu wiring in decks-screen-review.js (drawReviewBar, bindMenu, destroyReviewMenu)
//
// COMMAND (from the repository root):
//   LANG=en_US.UTF-8 node --test tests/front/decks/deck-review-end-bar.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';

import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';
import {
  reviewBarLabels,
  reviewBarPrimaryLabel,
  reviewBarEndActions,
} from '../../../web/js/decks/decks-pure.js';

function withLang(lang, fn) {
  setAppLanguage(lang);
  try {
    fn();
  } finally {
    setAppLanguage('en');
  }
}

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

test('reviewBarPrimaryLabel appends pending count only when positive', () => {
  assert.equal(reviewBarPrimaryLabel('Envoyer et ranger', 0), 'Envoyer et ranger');
  assert.equal(reviewBarPrimaryLabel('Envoyer et ranger', -2), 'Envoyer et ranger');
  assert.equal(reviewBarPrimaryLabel('Envoyer et ranger', 4), 'Envoyer et ranger · 4');
  assert.equal(reviewBarPrimaryLabel('Send and file away', 1), 'Send and file away · 1');
});

test('reviewBarEndActions exposes Send and file away as main action and the three ways in order on 1440 px and 390 px', () => {
  for (const [layout, expectedLayout, expectedControls, includesGen] of [
    [1440, 'wide', ['meta', 'general_remark', 'more', 'primary'], false],
    ['wide', 'wide', ['meta', 'general_remark', 'more', 'primary'], false],
    ['bureau', 'wide', ['meta', 'general_remark', 'more', 'primary'], false],
    [390, 'narrow', ['more', 'primary'], true],
    ['narrow', 'narrow', ['more', 'primary'], true],
    ['mobile', 'narrow', ['more', 'primary'], true],
  ]) {
    withLang('fr', () => {
      const bar = reviewBarEndActions({ nature: 'decide' }, { pendingCount: 3, layout });
      assert.equal(bar.layout, expectedLayout);
      assert.deepEqual(bar.barControls, expectedControls);
      assert.equal(bar.secondaryMenu.includesGeneralRemark, includesGen);

      assert.equal(bar.primary.action, 'validate');
      assert.equal(bar.primary.files, true);
      assert.equal(bar.primary.staysOpen, false);
      assert.equal(bar.primary.baseLabel, 'Envoyer et ranger');
      assert.equal(bar.primary.label, 'Envoyer et ranger · 3');

      assert.deepEqual(
        bar.secondaryMenu.items.map((x) => x.action),
        ['send', 'discuss'],
      );
      assert.deepEqual(
        bar.secondaryMenu.items.map((x) => x.label),
        ['Envoyer (attendre un tour)', 'Envoyer et en discuter'],
      );
      assert.deepEqual(
        bar.secondaryMenu.items.map((x) => x.files),
        [false, false],
      );
      assert.deepEqual(
        bar.secondaryMenu.items.map((x) => x.staysOpen),
        [true, true],
      );

      assert.deepEqual(
        bar.ways.map((x) => x.action),
        ['validate', 'send', 'discuss'],
      );
    });

    withLang('en', () => {
      const bar = reviewBarEndActions({ nature: 'decide' }, { pendingCount: 2, layout });
      assert.equal(bar.layout, expectedLayout);
      assert.equal(bar.primary.action, 'validate');
      assert.equal(bar.primary.baseLabel, 'Send and file away');
      assert.equal(bar.primary.label, 'Send and file away · 2');
      assert.deepEqual(
        bar.secondaryMenu.items.map((x) => x.label),
        ['Send (wait for a round)', 'Send and discuss'],
      );
      assert.deepEqual(
        bar.ways.map((x) => x.action),
        ['validate', 'send', 'discuss'],
      );
    });
  }
});

test('review bar tooltips state whether the deck or document is filed and that Send and discuss keeps it open (FR/EN)', () => {
  withLang('fr', () => {
    const deck = reviewBarLabels({ nature: 'decide' });
    assert.equal(deck.finishLabel, 'Envoyer et ranger');
    assert.equal(deck.sendLabel, 'Envoyer (attendre un tour)');
    assert.equal(deck.discussLabel, 'Envoyer et en discuter');
    assert.match(deck.finishTip, /range l’assemblage/i);
    assert.match(deck.sendTip, /sans le ranger/i);
    assert.match(deck.discussTip, /sans ranger l’assemblage/i);
    assert.match(deck.discussTip, /reste ouvert/i);

    const doc = reviewBarLabels({ nature: 'read' });
    assert.match(doc.finishTip, /range le document/i);
    assert.match(doc.sendTip, /sans le ranger/i);
    assert.match(doc.discussTip, /sans ranger le document/i);
    assert.match(doc.discussTip, /reste ouvert/i);
    assert.doesNotMatch(doc.discussTip, /assemblage/i);
  });

  withLang('en', () => {
    const deck = reviewBarLabels({ nature: 'decide' });
    assert.equal(deck.finishLabel, 'Send and file away');
    assert.equal(deck.sendLabel, 'Send (wait for a round)');
    assert.equal(deck.discussLabel, 'Send and discuss');
    assert.match(deck.finishTip, /files the review deck/i);
    assert.match(deck.sendTip, /without filing it/i);
    assert.match(deck.discussTip, /without filing the review deck/i);
    assert.match(deck.discussTip, /stays open/i);

    const doc = reviewBarLabels({ nature: 'read' });
    assert.match(doc.finishTip, /files the document/i);
    assert.match(doc.sendTip, /without filing it/i);
    assert.match(doc.discussTip, /without filing the document/i);
    assert.match(doc.discussTip, /stays open/i);
    assert.doesNotMatch(doc.discussTip, /review deck/i);
  });
});

test('drawReviewBar wires the main button, live pending count, and secondary menu via bindMenu in wide and narrow modes', async () => {
  const restore = installFakeDom();
  try {
    const { createDeckReview } = await import('../../../web/js/decks/decks-screen-review.js');
    setAppLanguage('en');

    let docDraft = '';
    const exits = [];
    let syncCount = 0;
    const reviewBarEl = globalThis.document.createElement('div');
    reviewBarEl.className = 'trv-review-bar';
    globalThis.document.body.appendChild(reviewBarEl);

    const state = {
      doc: { id: 12, nature: 'decide' },
      blocs: [{ id: 1, type: 'text', status: 'kept', remarks: [] }],
      remarques: [],
      mode: 'bureau',
      passeChoix: 2,
      passeNotes: 0,
      selectedRound: null,
      latestRound: 1,
      allRounds: [],
      humain: null,
    };
    const local = { threadState: 'open', reviewMore: false, reviewGenInput: null };
    const review = createDeckReview({
      state,
      roundTabsEl: globalThis.document.createElement('div'),
      isPastRound: () => false,
      read: () => {},
      local,
      reviewBarEl,
      syncBack: () => { syncCount += 1; },
      brs: {
        lireDocument: () => docDraft,
        garderDocument: (_id, val) => { docDraft = val; },
      },
      docId: 12,
      tid: 42,
      thread: { id: 42, state: 'open' },
      onThread: () => {},
      lineState: globalThis.document.createElement('div'),
      setBanner: () => {},
      drawActions: () => {},
      draw: () => {},
      actionError: () => {},
      canWrite: () => true,
      readOnlyReasonFor: () => '',
      openThread: () => true,
      archiveAction: () => {},
      listAction: () => {},
      choice: () => [{ cle: 'kept', libelle: 'Kept' }, { cle: 'to_redo', libelle: 'To redo' }, { cle: 'discarded', libelle: 'Discarded' }],
      isNatureReading: () => false,
      words: () => ({ Nom: 'Deck' }),
      exitPast: (action) => exits.push(action),
    });

    for (const mode of ['bureau', 'mobile']) {
      state.mode = mode;
      review.drawReviewBar();
      const finishBtn = reviewBarEl.querySelector('.trv-review-finish');
      const moreBtn = reviewBarEl.querySelector('.trv-review-more');
      const menuEl = reviewBarEl.querySelector('.trv-review-menu');
      const menuItems = reviewBarEl.querySelectorAll('.trv-review-menu-item');
      const genInput = reviewBarEl.querySelector('.trv-review-gen');

      assert.ok(finishBtn);
      assert.equal(finishBtn.classList.contains('primary'), true);
      assert.equal(finishBtn.classList.contains('sends-agent'), true);
      assert.equal(finishBtn.textContent, 'Send and file away · 2');

      assert.ok(moreBtn);
      assert.equal(moreBtn.getAttribute('aria-haspopup'), 'menu');
      assert.equal(moreBtn.getAttribute('aria-expanded'), 'false');
      assert.equal(menuEl.hidden, true);
      assert.equal(menuItems.length, 2);
      assert.deepEqual(menuItems.map((b) => b.getAttribute('role')), ['menuitem', 'menuitem']);

      // Typing a general remark updates the live count on the main button.
      genInput.value = 'Needs tighter crop';
      genInput.dispatchEvent({ type: 'input' });
      assert.equal(docDraft, 'Needs tighter crop');
      assert.equal(finishBtn.textContent, 'Send and file away · 3');

      // Clicking the secondary trigger opens the menu through bindMenu.
      moreBtn.click();
      assert.equal(local.reviewMore, true);
      assert.equal(moreBtn.getAttribute('aria-expanded'), 'true');
      assert.equal(menuEl.hidden, false);
      assert.equal(reviewBarEl.classList.contains('is-open'), true);
      assert.ok(syncCount > 0);

      // Clicking a secondary item closes the menu and invokes exitPast with its action.
      menuItems[0].click();
      assert.equal(local.reviewMore, false);
      assert.equal(menuEl.hidden, true);

      // Re-open to exercise the second item too, then clear draft for the next mode pass.
      moreBtn.click();
      menuItems[1].click();
      finishBtn.click();
      docDraft = '';
      local.reviewGenInput = null;
    }

    assert.deepEqual(exits, ['send', 'discuss', 'validate', 'send', 'discuss', 'validate']);
    review.destroyReviewMenu();
  } finally {
    restore();
  }
});
