// Pure and DOM behavior tests: the sections of a document (a `section` block: title,
// description, no status), the human who adds some and who moves a block or a section with
// its blocks; without a v65 server (neither `section` nor `choix`), today's display and
// actions; reading passage selection, highlights, and no decision verdicts on sections.
//
// COMMAND (from the repository root):
//   LANG=en_US.UTF-8 node --test tests/front/decks/deck-sections.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';

import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';
import * as T from '../../../web/js/decks/decks-pure.js';

function installFakeDom() {
  const saved = {
    window: globalThis.window,
    document: globalThis.document,
    Node: globalThis.Node,
    NodeFilter: globalThis.NodeFilter,
    location: globalThis.location,
    localStorage: globalThis.localStorage,
    CustomEvent: globalThis.CustomEvent,
    innerWidth: globalThis.innerWidth,
    matchMedia: globalThis.matchMedia,
    requestAnimationFrame: globalThis.requestAnimationFrame,
    cancelAnimationFrame: globalThis.cancelAnimationFrame,
    getComputedStyle: globalThis.getComputedStyle,
    getSelection: globalThis.getSelection,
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
    insertBefore(newNode, refNode) {
      if (!refNode) return this.appendChild(newNode);
      if (newNode.parentNode) newNode.parentNode.removeChild(newNode);
      const idx = this.children.indexOf(refNode);
      if (idx < 0) return this.appendChild(newNode);
      newNode.parentNode = this;
      this.children.splice(idx, 0, newNode);
      return newNode;
    }
    removeChild(child) {
      const idx = this.children.indexOf(child);
      if (idx >= 0) {
        this.children.splice(idx, 1);
        child.parentNode = null;
      }
      return child;
    }
    remove() {
      if (this.parentNode) this.parentNode.removeChild(this);
    }
    replaceWith(...items) {
      const parent = this.parentNode;
      if (!parent) return;
      const nodes = items.map((n) => (n instanceof FakeNode ? n : createTextNode(String(n))));
      for (const n of nodes) parent.insertBefore(n, this);
      parent.removeChild(this);
    }
    normalize() {
      for (let i = 0; i < this.children.length; i += 1) {
        const cur = this.children[i];
        if (cur.nodeType === 1) { cur.normalize(); continue; }
        if (cur.nodeType === 3) {
          while (i + 1 < this.children.length && this.children[i + 1].nodeType === 3) {
            cur.data = cur.data + this.children[i + 1].data;
            this.removeChild(this.children[i + 1]);
          }
          if (!cur.data) {
            this.removeChild(cur);
            i -= 1;
          }
        }
      }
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
    Object.defineProperty(n, 'data', {
      get: () => n._textContent,
      set: (v) => { n._textContent = String(v ?? ''); },
    });
    n.splitText = (offset) => {
      const rest = createTextNode(n._textContent.slice(offset));
      n._textContent = n._textContent.slice(0, offset);
      if (n.parentNode) {
        const idx = n.parentNode.children.indexOf(n);
        n.parentNode.insertBefore(rest, n.parentNode.children[idx + 1] || null);
      }
      return rest;
    };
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
    el.style = { setProperty(k, v) { this[k] = v; } };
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

  const NodeFilterObj = { SHOW_TEXT: 4, FILTER_ACCEPT: 1, FILTER_REJECT: 2 };
  const fakeDoc = {
    activeElement: null,
    listeners: {},
    createElement,
    createElementNS: (_ns, tag) => createElement(tag),
    createTextNode,
    createDocumentFragment: () => new FakeNode(11),
    createTreeWalker(root, whatToShow, filter) {
      const nodes = [];
      const walk = (node) => {
        for (const c of node.children) {
          if (whatToShow === NodeFilterObj.SHOW_TEXT && c.nodeType === 3) {
            const verdict = filter && filter.acceptNode ? filter.acceptNode(c) : NodeFilterObj.FILTER_ACCEPT;
            if (verdict === NodeFilterObj.FILTER_ACCEPT) nodes.push(c);
          } else if (c.nodeType === 1) {
            walk(c);
          }
        }
      };
      walk(root);
      let idx = -1;
      return {
        nextNode() {
          idx += 1;
          return idx < nodes.length ? nodes[idx] : null;
        },
      };
    },
    addEventListener: () => {},
    removeEventListener: () => {},
    dispatchEvent: () => true,
    querySelector: (sel) => fakeDoc.documentElement.querySelector(sel),
    querySelectorAll: (sel) => fakeDoc.documentElement.querySelectorAll(sel),
  };
  fakeDoc.body = createElement('body');
  fakeDoc.documentElement = createElement('html');
  fakeDoc.documentElement.appendChild(fakeDoc.body);

  globalThis.Node = FakeNode;
  globalThis.NodeFilter = NodeFilterObj;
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
  globalThis.getSelection = () => null;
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

const texte = (id, content, extra = {}) => ({ id, type: 'text', content, status: 'to_review', version: 1, archived: false,
  remarks: [], section: null, ...extra });
const section = (id, titre, description = '', extra = {}) => ({ id, type: 'section', content: description ? `${titre}\n${description}` : titre,
  heading: titre, description, status: null, version: 1, archived: false, remarks: [], section: id, ...extra });
// 1 (outside a section) · S10 [2, 3] · S20 archived (cuts nothing) [4] · S30 [5]
const BLOCS = [texte(1, 'Avant tout'), section(10, 'Contexte', 'Ce qu’on sait'), texte(2, 'Un'), texte(3, 'Deux'),
  section(20, 'Ancienne', '', { archived: true }), texte(4, 'Trois'), section(30, 'Décision'), texte(5, 'Quatre')];

test('a section is a header, named by its title and described by its description', () => {
  const s = section(10, 'Le **contexte**', 'Ce qu’on sait déjà');
  assert.equal(T.isSection(s), true);
  assert.equal(T.isHeader(s), true);
  assert.equal(T.headerTitle(s), 'Le contexte');
  assert.equal(T.headerBody(s), 'Ce qu’on sait déjà');
  assert.equal(T.isCard(s), false);
  assert.equal(T.isLiveSection(section(1, 'x', '', { archived: true })), false);
  // a section is not decided: neither to see nor counted
  const c = T.accounts([s, texte(2, 'Un')]);
  assert.equal(c.to_review, 1);
});

test('groups: a live section splits, an archived one stays in the previous group', () => {
  const g = T.sections(BLOCS);
  assert.deepEqual(g.map((s) => s.entete && s.entete.id), [null, 10, 30]);
  assert.deepEqual(g.map((s) => s.blocs.map((b) => b.id)), [[1], [2, 3, 20, 4], [5]]);
  assert.equal(g[1].titre, 'Contexte');
  // a document to read: its live sections only; a Markdown heading stays text
  const lire = [texte(1, '## Un titre\nCourt', { heading_only: true }), section(10, 'Contexte'), texte(2, 'Un')];
  assert.deepEqual(T.sections(lire, T.isLiveSection).map((s) => s.entete && s.entete.id), [null, 10]);
  assert.deepEqual(T.sections(lire).map((s) => s.entete && s.entete.id), [1, 10]);
});

test('pre-v65 server: nothing to file, Markdown headings form groups as before', () => {
  const ancien = [{ id: 1, type: 'text', content: '## Titre\nCourt', heading_only: true, status: null, version: 1 },
    { id: 2, type: 'text', content: 'Corps', status: 'to_review', version: 1 }];
  assert.equal(T.fileable({ blocks: ancien }), false);
  assert.equal(T.fileable(null), false);
  assert.equal(T.fileable({ choices: [], blocks: ancien }), true);
  // `section` on the blocks, without `choix`: the filing routes are not there yet
  assert.equal(T.fileable({ blocks: [texte(1, 'x')] }), false);
  assert.deepEqual(T.sections(ancien).map((s) => s.entete && s.entete.id), [1]);
});

test('adding a section: content (title, then description) and its bounds', () => {
  assert.deepEqual(T.sectionContent('  Le   titre ', ' Une description\r\nsur deux lignes '), { content: 'Le titre\nUne description\nsur deux lignes' });
  assert.deepEqual(T.sectionContent('Seul', '   '), { content: 'Seul' });
  assert.match(T.sectionContent('  ', 'x').erreur, /titre/);
  assert.match(T.sectionContent('x'.repeat(T.SECTION_TITLE_MAX + 1), '').erreur, /200 au plus/);
  assert.equal(T.sectionContent('x'.repeat(T.SECTION_TITLE_MAX), '').content.length, T.SECTION_TITLE_MAX);
  assert.match(T.sectionContent('x', 'y'.repeat(T.SECTION_DESCRIPTION_MAX + 1)).erreur, /description/);
});

test('section placement: before the chosen block (skipping archived), at head, or at end', () => {
  assert.equal(T.afterForSection(BLOCS, 2), 10);
  assert.equal(T.afterForSection(BLOCS, 4), 3); // the archived section 20 does not count
  assert.equal(T.afterForSection(BLOCS, 1), 0);
  assert.equal(T.afterForSection(BLOCS, null), 5);
  assert.equal(T.afterForSection(BLOCS, 99), 5);
  assert.equal(T.afterForSection([], null), 0);
});

test('blocks of a section: up to the next live section, including archived ones', () => {
  assert.deepEqual(T.sectionBlocks(BLOCS, 10).map((b) => b.id), [2, 3, 20, 4]);
  assert.deepEqual(T.sectionBlocks(BLOCS, 30).map((b) => b.id), [5]);
  assert.deepEqual(T.sectionBlocks(BLOCS, 2), []);
  assert.deepEqual(T.sectionBlocks(BLOCS, 20), []);
});

test('where to move: a block after any live block, a section with its blocks after another', () => {
  const d = T.targetsList(BLOCS, 3, false);
  assert.deepEqual(d.map((x) => x.after), [0, 1, 10, 2, 4, 30, 5]);
  assert.deepEqual(d.filter((x) => x.actuelle).map((x) => x.after), [2]);
  assert.match(d.find((x) => x.after === 10).libelle, /la section « #10 »/);
  const s = T.targetsList(BLOCS, 30, true, T.headerTitle);
  assert.deepEqual(s.map((x) => x.after), [0, 10]);
  assert.deepEqual(s.filter((x) => x.actuelle).map((x) => x.after), [10]);
  assert.equal(s[1].libelle, 'Après la section « Contexte » et ses blocs');
  assert.deepEqual(T.targetsList(BLOCS, 10, true).filter((x) => x.actuelle).map((x) => x.after), [0]);
  assert.deepEqual(T.targetsList(BLOCS, 1, false).filter((x) => x.actuelle).map((x) => x.after), [0]);
});

test('drop in the contents: a block after target, a section onto a section with its blocks', () => {
  assert.deepEqual(T.depositMove({ id: 3, section: false }, { id: 5, section: false }), { after: 5 });
  assert.deepEqual(T.depositMove({ id: 3, section: false }, { id: 30, section: true }), { after: 30 });
  assert.deepEqual(T.depositMove({ id: 10, section: true }, { id: 30, section: true }), { after: 30, with_blocks: true });
  assert.equal(T.depositMove({ id: 10, section: true }, { id: 5, section: false }), null);
  assert.equal(T.depositMove({ id: 3, section: false }, { id: 3, section: false }), null);
  assert.equal(T.depositMove(null, { id: 3 }), null);
});

test('filing API calls: /api/v3/ui paths, bodies, plain refusals', () => {
  assert.equal(T.movePath(140, 7), '/api/v3/ui/threads/140/blocks/7/move');
  assert.equal(T.sectionsPath(140, 138), '/api/v3/ui/threads/140/decks/138/sections');
  assert.deepEqual(T.moveBody({ version: 4 }, 0, false), { version: 4, after: 0 });
  assert.deepEqual(T.moveBody({ version: 4 }, 30, true), { version: 4, after: 30, with_blocks: true });
  assert.match(T.filingRefusal({ status: 409, body: { error: 'stale_version' } }), /relu/);
  assert.match(T.filingRefusal({ status: 404, body: {} }), /ne sait pas encore ranger/);
  assert.match(T.filingRefusal({ status: 404, body: { error: 'not_found', why: 'Aucune route ne repond' } }), /ne sait pas encore ranger/);
  assert.match(T.filingRefusal({ status: 404, body: { error: 'bloc_inconnu', why: 'Pas de bloc 9' } }), /Pas de bloc 9/);
  assert.match(T.filingRefusal({ status: 0 }), /ne répond pas/);
  assert.equal(T.filingRefusal({ status: 422, body: { error: 'invalid_field', why: 'apres : pas une section' } }), 'apres : pas une section');
});

test('section blocks support reading passage selection and highlights without decision verdicts', async () => {
  const restore = installFakeDom();
  try {
    const { createDeckCardHead } = await import('../../../web/js/decks/decks-screen-card-head.js');
    const { createDeckCard } = await import('../../../web/js/decks/decks-screen-card.js');
    const { createDeckPage } = await import('../../../web/js/decks/decks-screen-page.js');
    const { mountMargin } = await import('../../../web/js/decks/decks-margin.js');
    setAppLanguage('en');

    const sec = section(10, 'Context', 'Important context for reviewers.');
    assert.deepEqual(T.blockChoices(sec), []);

    let isReading = false;
    const textCol = globalThis.document.createElement('div');
    const center = globalThis.document.createElement('main');
    const state = {
      doc: { id: 1, title: 'Deck', nature: 'read' },
      blocs: [sec],
      mode: 'bureau',
      courant: 10,
      garde: null,
      entete: null,
      fils: [
        {
          cle: 'p1',
          bloc: 10,
          genre: 'passage',
          ancre: { quote: 'Important context', before: '', after: ' for' },
          resolue: false,
          remarques: [{ id: 1, body: 'Clarify', author: { handle: 'u@h', agent_type: 'human' } }],
        },
      ],
      neuve: null,
      remarques: [],
      envoi: new Set(),
      notes: new Map(),
      saisieCarte: new Set(),
      remOuvertes: new Set(),
      masquerDiff: true,
    };

    const renderedText = (_id, txt, cssClass) => {
      const box = globalThis.document.createElement('div');
      box.className = cssClass;
      const p = globalThis.document.createElement('p');
      p.append(txt);
      box.appendChild(p);
      return box;
    };

    const cardHead = createDeckCardHead({
      boardCols: () => 1,
      keepReading: () => () => {},
      center,
      state,
      words: () => ({ Ce: 'This' }),
      isNatureReading: () => false,
      seg: globalThis.document.createElement('div'),
      banner: () => null,
      draftBanner: () => null,
      laidOut: () => false,
      card: () => globalThis.document.createElement('article'),
      renderBlockModal: () => {},
      readOnlyReasonFor: () => '',
      brs: { a: () => false, lire: () => '', garder: () => {} },
      openBlockModal: () => {},
      focusInput: () => {},
      renderedText,
      draw: () => {},
      openSheet: () => {},
      renders: { prendre: (_k, fn) => fn() },
      tid: 1,
      reading: () => isReading,
      canFile: () => false,
      moveDialog: () => {},
      canCorrect: () => false,
      correctDialog: () => {},
      propositionDialog: () => {},
      block: (id) => (id === 10 ? sec : null),
      openWindow: () => {},
      closeWindow: () => {},
      canWrite: () => true,
      panelOf: (id) => id,
      decide: () => {},
      sendRemark: async () => ({}),
    });

    // In board mode, section description does not carry .doc-body.
    isReading = false;
    const boardSection = cardHead.sectionBody(sec);
    assert.equal(boardSection.querySelector('.trv-section-d').classList.contains('doc-body'), false);

    // In reading mode, section description carries .doc-body for selection and passage painting.
    isReading = true;
    const readSection = cardHead.sectionBody(sec);
    const descEl = readSection.querySelector('.trv-section-d');
    assert.equal(descEl.classList.contains('doc-body'), true);

    // Section blocks render no verdict buttons in decision().
    const cardApi = createDeckCard({
      sectionBody: cardHead.sectionBody,
      reading: () => false,
      renderedText,
      tid: 1,
      state,
      videoWorkshop: () => ({}),
      renders: { prendre: (_k, fn) => fn() },
      isNatureReading: () => false,
      pill: () => globalThis.document.createElement('span'),
      previousVerdictAndDiff: () => null,
      versionsButton: () => null,
      blockActions: () => null,
      openPassageDiscussion: () => {},
      choose: () => {},
      brs: { a: () => false, lire: () => '', garder: () => {} },
      passageQuote: () => null,
      openBlockModal: () => {},
      draw: () => {},
      canWrite: () => true,
      pendingPassage: () => null,
      sendRemark: async () => ({}),
      showRefusal: () => {},
      readOnlyReasonFor: () => '',
      grid: () => false,
      center,
      openSheet: () => {},
      focusInput: () => {},
      decide: () => {},
    });
    const decEl = cardApi.decision(sec);
    assert.equal(decEl.classList.contains('lire'), true);
    assert.equal(decEl.querySelectorAll('button').length, 1);
    assert.ok(decEl.querySelector('.trv-rq'));

    // Mount section inside a reading block (.trv-bl) for textSelection() and paintPassages().
    const blockEl = globalThis.document.createElement('section');
    blockEl.className = 'trv-bl trv-bl-section';
    blockEl.setAttribute('data-bloc', '10');
    blockEl.appendChild(readSection);
    textCol.appendChild(blockEl);
    center.appendChild(textCol);

    const margin = mountMargin({
      etat: state,
      tid: 1,
      docId: 1,
      hote: globalThis.document.createElement('div'),
      centre: center,
      colTexte: textCol,
      lu: globalThis.document.createElement('div'),
      margeTete: globalThis.document.createElement('div'),
      margeCartes: globalThis.document.createElement('div'),
      ic: () => globalThis.document.createElement('span'),
      abreger: (s) => s,
      nomCourt: () => 'Context',
      bloc: (id) => (id === 10 ? sec : null),
      lecture: () => true,
      mots: () => ({}),
      peutEcrire: () => true,
      visibles: () => ({ cartes: [sec], sections: [] }),
      zoneLecture: () => textCol,
      lire: () => {},
      dessiner: () => {},
      dessinerRemarques: () => {},
      dialogueAgent: () => {},
      dialogueHistorique: () => {},
      fermerSaisie: () => {},
      ouvrirVue: () => {},
    });

    const page = createDeckPage({
      state,
      mToggle: globalThis.document.createElement('div'),
      brs: { a: () => false },
      choose: () => {},
      openSheet: () => {},
      focusInput: () => {},
      visible: () => ({ cartes: [sec], sections: [] }),
      previousVerdictAndDiff: () => null,
      blockBody: () => readSection,
      versionsButton: () => null,
      blockActions: () => null,
      note: () => null,
      words: () => ({}),
      center,
      textCol,
      wasRead: globalThis.document.createElement('div'),
      paintPassages: margin.peindrePassages,
      drawMargin: () => {},
      place: () => {},
      setReading: () => {},
      stack: globalThis.document.createElement('div'),
      reading: () => true,
      local: { upToTargeted: 0 },
      left: globalThis.document.createElement('div'),
      mSom: globalThis.document.createElement('nav'),
      hostName: globalThis.document.createElement('div'),
      textModel: margin.modeleTexte,
      docId: 1,
      canWrite: () => true,
      block: (id) => (id === 10 ? sec : null),
      flow: globalThis.document.createElement('button'),
    });

    // textSelection() selects inside the section's .doc-body.
    const textNode = descEl.querySelector('p').firstChild;
    const range = {
      commonAncestorContainer: textNode,
      startContainer: textNode,
      startOffset: 0,
      endContainer: textNode,
      endOffset: 17,
      intersectsNode: (n) => n === textNode,
      cloneRange() { return this; },
    };
    globalThis.getSelection = () => ({ isCollapsed: false, rangeCount: 1, getRangeAt: () => range });
    const sel = page.textSelection();
    assert.ok(sel);
    assert.equal(sel.bloc, 10);
    assert.equal(sel.ancre.quote, 'Important context');

    // paintPassages() highlights the section passage with <mark class="trv-pas">.
    margin.peindrePassages(textCol);
    const marks = descEl.querySelectorAll('mark.trv-pas');
    assert.equal(marks.length, 1);
    assert.equal(marks[0].textContent, 'Important context');
  } finally {
    restore();
  }
});
