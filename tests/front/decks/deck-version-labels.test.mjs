
import assert from 'node:assert/strict';
import { afterEach, test } from 'node:test';

import { DICT, setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { documentVersionBadge } from '../../../web/js/decks/decks-pure.ts';

function withLang(lang, fn) {
  setAppLanguage(lang);
  try {
    return fn();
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
        const val = m[1] === 'hidden' ? (el.hidden ? '' : null) : el.getAttribute(m[1]);
        if (m[2] !== undefined ? val !== m[2] : val === null) return false;
        rest = rest.slice(m[0].length);
      } else {
        return false;
      }
    }
    return true;
  }

  function matchSelector(el, sel, scopeRoot) {
    const alts = sel.split(',').map((s) => s.trim()).filter(Boolean);
    return alts.some((alt) => {
      const hasScope = alt.startsWith(':scope');
      const cleaned = hasScope ? alt.replace(/^:scope\s*>?\s*/, '') : alt;
      const parts = cleaned.split(/\s*>\s*/);
      if (parts.length === 1) return matchSimple(el, parts[0]);
      let cur = el;
      for (let i = parts.length - 1; i >= 0; i -= 1) {
        if (!cur || !matchSimple(cur, parts[i])) return false;
        cur = cur.parentElement;
      }
      return !hasScope || cur === scopeRoot;
    });
  }

  function createElement(tag) {
    const el = new FakeNode(1);
    el.tagName = String(tag).toUpperCase();
    el.nodeName = el.tagName;
    el.attributes = {};
    el.dataset = {};
    el.style = {};
    el.hidden = false;
    el.disabled = false;
    el.id = '';
    el.title = '';
    el.listeners = {};
    el._classes = new Set();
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
    el.click = () => { if (!el.disabled && el.getAttribute?.('disabled') == null) el.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} }); };
    el.focus = () => { fakeDoc.activeElement = el; };
    el.matches = (sel) => matchSelector(el, sel, el);
    el.closest = (sel) => {
      let cur = el;
      while (cur) {
        if (matchSelector(cur, sel, cur)) return cur;
        cur = cur.parentElement;
      }
      return null;
    };
    el.querySelectorAll = (sel) => {
      const out = [];
      const walk = (node) => {
        for (const c of node.children) {
          if (c.nodeType === 1) {
            if (matchSelector(c, sel, el)) out.push(c);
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

afterEach(() => setAppLanguage('fr'));

test('version labels read "Version N" in both languages', () => {
  assert.equal(DICT.en['docs.round_n'], 'Version {n}');
  assert.equal(DICT.fr['docs.round_n'], 'Version {n}');
  for (const lang of ['en', 'fr']) {
    for (const k of ['te.rounds_aria', 'te.version_previous', 'te.round_past_ro']) {
      assert.doesNotMatch(DICT[lang][k], /\b(tours?|rounds?)\b/i, `${lang} ${k}`);
    }
  }
  assert.match(DICT.fr['te.round_past_ro'], /version \{n\}/);
  assert.match(DICT.en['te.round_past_ro'], /version \{n\}/);
});

test('documentVersionBadge emits a single badge: Version N suppresses vN', () => {
  withLang('en', () => {
    assert.deepEqual(documentVersionBadge({ versionMax: 4, round: 2 }), { cls: 'round', text: 'Version 2' });
    assert.deepEqual(documentVersionBadge({ versionMax: 4, round: null }), { cls: 'ver', text: 'v4' });
    assert.equal(documentVersionBadge({ versionMax: null, round: null }), null);
    assert.equal(documentVersionBadge({}), null);
  });
  withLang('fr', () => {
    assert.deepEqual(documentVersionBadge({ versionMax: 3, round: 3 }), { cls: 'round', text: 'Version 3' });
  });
});

test('buildDocumentCard renders a single version badge when a round is present', async () => {
  const restore = installFakeDom();
  try {
    const { buildDocumentCard } = await import('../../../web/js/documents/document-card.ts');
    setAppLanguage('en');

    const withRound = buildDocumentCard({ title: 'Spec', versionMax: 4, round: 2 });
    const roundSigns = withRound.querySelectorAll('.doc-sign.round');
    const verSigns = withRound.querySelectorAll('.doc-sign.ver');
    assert.equal(roundSigns.length, 1);
    assert.equal(roundSigns[0].textContent, 'Version 2');
    assert.equal(verSigns.length, 0);

    const withoutRound = buildDocumentCard({ title: 'Spec', versionMax: 4, round: null });
    assert.equal(withoutRound.querySelectorAll('.doc-sign.round').length, 0);
    assert.equal(withoutRound.querySelectorAll('.doc-sign.ver').length, 1);
    assert.equal(withoutRound.querySelectorAll('.doc-sign.ver')[0].textContent, 'v4');

    const neither = buildDocumentCard({ title: 'Spec', versionMax: null, round: null });
    assert.equal(neither.querySelectorAll('.doc-sign.round').length, 0);
    assert.equal(neither.querySelectorAll('.doc-sign.ver').length, 0);
  } finally {
    restore();
  }
});

test('diff is hidden by default and the toggle starts off until clicked', async () => {
  const restore = installFakeDom();
  try {
    const { createWorkState } = await import('../../../web/js/decks/decks-screen-work.ts');
    const { createDeckTop } = await import('../../../web/js/decks/decks-screen-top.ts');
    const { createDeckDraw } = await import('../../../web/js/decks/decks-screen-draw.ts');
    setAppLanguage('en');

    const state = createWorkState();
    assert.equal(state.hideDiff, true);

    const hostName = globalThis.document.createElement('div');
    let redraws = 0;
    const drawMock = () => { redraws += 1; };
    const top = createDeckTop({
      quit: () => {},
      state,
      drawMenu: () => {},
      draw: drawMock,
      setView: () => {},
      hostName,
    });
    assert.equal(top.bDiff.classList.contains('trv-diff-btn'), true);
    assert.equal(top.bDiff.classList.contains('on'), false);

    state.doc = { id: 10, title: 'Deck', nature: 'decide' };
    state.blocks = [
      { id: 1, type: 'text', content: 'A', status: 'to_review', version: 2, archived: false, remarks: [] },
    ];

    const seg = top.seg;
    const segG = top.segG;
    const drawApi = createDeckDraw({
      local: { threadState: 'open' },
      isPastRound: () => false,
      state,
      modeDoc: () => 'planche',
      boardCols: () => 1,
      laidOut: () => false,
      choice: () => [{ key: 'kept', label: 'Kept' }, { key: 'to_redo', label: 'To redo' }, { key: 'discarded', label: 'Discarded' }],
      brs: { has: () => false, keep: () => {}, keepDocument: () => {} },
      left: globalThis.document.createElement('aside'),
      center: globalThis.document.createElement('main'),
      stack: globalThis.document.createElement('div'),
      actionsM: globalThis.document.createElement('div'),
      mSom: globalThis.document.createElement('nav'),
      bModal: globalThis.document.createElement('div'),
      hostName,
      composition: globalThis.document.createElement('div'),
      docId: 10,
      signalDoc: () => {},
      drawActions: () => {},
      drawAnswer: () => {},
      grid: () => false,
      visible: () => ({ cards: state.blocks, sections: [] }),
      drawBack: () => {},
      updateHelp: () => {},
      drawLeft: () => {},
      drawCenter: () => {},
      drawMobile: () => {},
      paintCardPassages: () => {},
      drawRemarks: () => {},
      title: top.title,
      onTitle: top.onTitle,
      words: () => ({ Nom: 'Deck' }),
      thread: { subject: 'Thread' },
      toggle: top.toggle,
      mToggle: top.mToggle,
      colsBar: top.colsBar,
      sizeBar: top.sizeBar,
      bDiff: top.bDiff,
      bOne: top.bOne,
      isNatureReading: () => false,
      seg,
      aShow: () => state.blocks,
      segG,
      choose: () => {},
      openSheet: () => {},
      focusInput: () => {},
      bMenu: top.bMenu,
      menu: top.menu,
      menuCtrl: top.menuCtrl,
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

    drawApi.draw(true);
    assert.equal(top.bDiff.hidden, false);
    assert.equal(top.bDiff.classList.contains('on'), false);

    top.bDiff.click();
    assert.equal(state.hideDiff, false);
    assert.equal(top.bDiff.classList.contains('on'), true);
    assert.equal(redraws, 1);

    top.destroyTop();
  } finally {
    restore();
  }
});

test('the image size selector is labelled in the language of the screen', async () => {
  const restore = installFakeDom();
  try {
    const { createWorkState } = await import('../../../web/js/decks/decks-screen-work.ts');
    const { createDeckTop } = await import('../../../web/js/decks/decks-screen-top.ts');
    for (const [lang, group, tip] of [['fr', 'Taille des images', 'Taille d’image M'], ['en', 'Image size', 'Image size M']]) {
      setAppLanguage(lang);
      const { sizeBar } = createDeckTop({
        quit: () => {}, state: createWorkState(), drawMenu: () => {}, draw: () => {},
        hostName: globalThis.document.createElement('div'),
      });
      assert.equal(sizeBar.getAttribute('aria-label'), group);
      assert.equal(sizeBar.children[1].getAttribute('title'), tip);
    }
  } finally {
    setAppLanguage('en');
    restore();
  }
});
