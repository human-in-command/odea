// Unit and DOM behavior tests for read-only deck/document UX:
// - Explicit read-only cause and localized reason (FR/EN)
// - Closed/archived thread banner state and reopen endpoint
// - Block comment bubble disabled vs read-only modal behavior (zero dead clicks)
// - Verdict button tooltip in writable vs read-only mode
// - Document vs review deck bottom bar wording (read-kind vs decide-kind)
// - Real DOM wiring in decks-screen-{read,review,card,block-modal}.js and documents-screen.js
//
// COMMAND (from the repository root):
//   LANG=en_US.UTF-8 node --test tests/front/decks/decks-readonly-ux.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';

import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';
import {
  threadReopenPath,
  isReadOnlyKind,
  readOnlyCause,
  readOnlyReason,
  threadBannerState,
  blockCommentButtonState,
  verdictButtonTitle,
  reviewBarLabels,
} from '../../../web/js/decks/decks-pure.js';

function withLang(lang, fn) {
  setAppLanguage(lang);
  try {
    fn();
  } finally {
    setAppLanguage('en');
  }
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
    history: globalThis.history,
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
    remove() {
      if (this.parentNode) this.parentNode.removeChild(this);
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
    return sel.split(',').map((s) => s.trim()).filter(Boolean).some((alt) => {
      const tokens = alt.replace(/\s*>\s*/g, ' > ').trim().split(/\s+/);
      let cur = el;
      let i = tokens.length - 1;
      if (!matchSimple(cur, tokens[i])) return false;
      i -= 1;
      while (i >= 0) {
        if (tokens[i] === '>') {
          i -= 1;
          cur = cur.parentElement;
          if (!cur || !matchSimple(cur, tokens[i])) return false;
          i -= 1;
        } else {
          cur = cur.parentElement;
          while (cur && !matchSimple(cur, tokens[i])) cur = cur.parentElement;
          if (!cur) return false;
          i -= 1;
        }
      }
      return true;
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
    el.inert = false;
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
      if (k === 'disabled') el.disabled = true;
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
      if (k === 'disabled') el.disabled = false;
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
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  globalThis.history = { pushState: () => {}, replaceState: () => {} };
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

test('readOnlyCause and readOnlyReason cover all five read-only causes in FR and EN', () => {
  assert.equal(readOnlyCause({ threadState: 'open', doc: { nature: 'decide' } }), null);
  assert.equal(readOnlyReason({ threadState: 'open', doc: { nature: 'decide' } }), '');

  assert.equal(readOnlyCause({ threadState: 'closed' }), 'thread_closed');
  assert.equal(readOnlyCause({ threadState: 'archived' }), 'thread_archived');
  assert.equal(readOnlyCause({ threadState: 'open', doc: { archived_at: '2026-12-01T10:00:00Z' } }), 'doc_archived');
  assert.equal(readOnlyCause({ threadState: 'open', isPastRound: true }), 'past_version');
  assert.equal(readOnlyCause({ threadState: 'open', block: { archived: true } }), 'block_archived');

  // Thread state takes precedence over doc/block archive and past version.
  assert.equal(
    readOnlyCause({
      threadState: 'archived',
      doc: { archived_at: '2026-12-01T10:00:00Z' },
      isPastRound: true,
      block: { archived: true },
    }),
    'thread_archived',
  );

  withLang('fr', () => {
    assert.equal(readOnlyReason({ threadState: 'closed' }), 'Fil fermé — lecture seule.');
    assert.equal(readOnlyReason({ threadState: 'archived' }), 'Fil archivé — lecture seule.');
    assert.match(readOnlyReason({ threadState: 'open', doc: { nature: 'read', archived_at: '2026-12-01T10:00:00Z' } }), /Document archivé/);
    assert.match(readOnlyReason({ threadState: 'open', doc: { nature: 'decide', archived_at: '2026-12-01T10:00:00Z' } }), /Assemblage archivé/);
    assert.equal(readOnlyReason({ threadState: 'open', isPastRound: true, selectedRound: 2 }), 'Consultation de la version 2 (lecture seule)');
    assert.equal(readOnlyReason({ threadState: 'open', isPastRound: true }), 'Ancienne version — lecture seule.');
    assert.match(readOnlyReason({ threadState: 'open', block: { archived: true } }), /Bloc archivé/);
  });

  withLang('en', () => {
    assert.equal(readOnlyReason({ threadState: 'closed' }), 'Thread closed — read-only.');
    assert.equal(readOnlyReason({ threadState: 'archived' }), 'Thread archived — read-only.');
    assert.match(readOnlyReason({ threadState: 'open', doc: { nature: 'read', archived_at: '2026-12-01T10:00:00Z' } }), /Document archived/);
    assert.match(readOnlyReason({ threadState: 'open', doc: { nature: 'decide', archived_at: '2026-12-01T10:00:00Z' } }), /Review deck archived/);
    assert.equal(readOnlyReason({ threadState: 'open', isPastRound: true, selectedRound: 2 }), 'Viewing version 2 (read-only)');
    assert.equal(readOnlyReason({ threadState: 'open', isPastRound: true }), 'Previous version — read-only.');
    assert.match(readOnlyReason({ threadState: 'open', block: { archived: true } }), /Archived block/);
  });
});

test('threadBannerState and threadReopenPath expose closed reopen action and archived read-only banner', () => {
  assert.equal(threadReopenPath(42), '/api/v3/admin/threads/42/reopen');
  assert.equal(threadBannerState(null), null);
  assert.equal(threadBannerState({ state: 'open' }), null);

  withLang('fr', () => {
    const closed = threadBannerState({ state: 'closed' });
    assert.equal(closed.state, 'closed');
    assert.equal(closed.text, 'Fil fermé — lecture seule.');
    assert.equal(closed.canReopen, true);
    assert.equal(closed.reopenLabel, 'Rouvrir le fil pour commenter');
    assert.equal(closed.reopenShortLabel, 'Rouvrir le fil');

    const archived = threadBannerState({ state: 'archived' });
    assert.equal(archived.state, 'archived');
    assert.equal(archived.text, 'Fil archivé — lecture seule.');
    assert.equal(archived.canReopen, false);
  });

  withLang('en', () => {
    const closed = threadBannerState({ state: 'closed' });
    assert.equal(closed.text, 'Thread closed — read-only.');
    assert.equal(closed.canReopen, true);
    assert.equal(closed.reopenLabel, 'Reopen thread to comment');
    assert.equal(closed.reopenShortLabel, 'Reopen thread');

    const archived = threadBannerState({ state: 'archived' });
    assert.equal(archived.text, 'Thread archived — read-only.');
    assert.equal(archived.canReopen, false);
  });
});

test('blockCommentButtonState prevents dead clicks and misleading tooltips in read-only mode', () => {
  withLang('fr', () => {
    const writable = blockCommentButtonState({ readOnlyReason: '', remarkCount: 0 });
    assert.equal(writable.disabled, false);
    assert.equal(writable.mode, 'write');
    assert.equal(writable.title, 'Écrire sur ce bloc (C)');

    const roEmpty = blockCommentButtonState({ readOnlyReason: 'Fil fermé — lecture seule.', remarkCount: 0 });
    assert.equal(roEmpty.disabled, true);
    assert.equal(roEmpty.mode, 'disabled');
    assert.equal(roEmpty.title, 'Fil fermé — lecture seule.');
    assert.notEqual(roEmpty.title, 'Écrire sur ce bloc (C)');

    const roWithRemarks = blockCommentButtonState({ readOnlyReason: 'Fil fermé — lecture seule.', remarkCount: 3 });
    assert.equal(roWithRemarks.disabled, false);
    assert.equal(roWithRemarks.mode, 'modal_readonly');
    assert.equal(roWithRemarks.title, 'Voir les remarques — Fil fermé — lecture seule.');
  });

  withLang('en', () => {
    const roEmpty = blockCommentButtonState({ readOnlyReason: 'Thread closed — read-only.', remarkCount: 0 });
    assert.equal(roEmpty.disabled, true);
    assert.equal(roEmpty.mode, 'disabled');
    assert.equal(roEmpty.title, 'Thread closed — read-only.');

    const roWithRemarks = blockCommentButtonState({ readOnlyReason: 'Thread closed — read-only.', remarkCount: 1 });
    assert.equal(roWithRemarks.disabled, false);
    assert.equal(roWithRemarks.mode, 'modal_readonly');
    assert.equal(roWithRemarks.title, 'View remarks — Thread closed — read-only.');
  });
});

test('verdictButtonTitle uses readOnlyReason when blocked and shortcut label when writable', () => {
  withLang('fr', () => {
    assert.equal(
      verdictButtonTitle({ choiceLabel: 'Retenu', shortcut: 'R', isActive: false, readOnlyReason: '' }),
      'Retenu (R)',
    );
    assert.equal(
      verdictButtonTitle({ choiceLabel: 'Retenu', shortcut: 'R', isActive: true, readOnlyReason: '' }),
      'Remettre à voir (R)',
    );
    assert.equal(
      verdictButtonTitle({ choiceLabel: 'Retenu', shortcut: 'R', isActive: false, readOnlyReason: 'Fil fermé — lecture seule.' }),
      'Fil fermé — lecture seule.',
    );
  });

  withLang('en', () => {
    assert.equal(
      verdictButtonTitle({ choiceLabel: 'Kept', shortcut: 'R', isActive: false, readOnlyReason: 'Thread closed — read-only.' }),
      'Thread closed — read-only.',
    );
  });
});

test('reviewBarLabels uses document wording for read-kind documents and deck wording for decide-kind decks', () => {
  assert.equal(isReadOnlyKind({ nature: 'read' }), true);
  assert.equal(isReadOnlyKind({ kind: 'read' }), true);
  assert.equal(isReadOnlyKind({ nature: 'decide' }), false);

  withLang('fr', () => {
    const docLabels = reviewBarLabels({ nature: 'read' });
    assert.equal(docLabels.placeholder, 'Remarque générale sur le document…');
    assert.doesNotMatch(docLabels.placeholder, /assemblage/i);
    assert.doesNotMatch(docLabels.sendTip, /assemblage|verdict/i);
    assert.match(docLabels.sendTip, /document/i);
    assert.doesNotMatch(docLabels.finishTip, /assemblage/i);
    assert.doesNotMatch(docLabels.discussTip, /assemblage/i);

    const kindReadLabels = reviewBarLabels({ kind: 'read' });
    assert.equal(kindReadLabels.placeholder, 'Remarque générale sur le document…');

    const deckLabels = reviewBarLabels({ nature: 'decide' });
    assert.equal(deckLabels.placeholder, 'Remarque générale sur l’assemblage…');
    assert.match(deckLabels.sendTip, /verdicts/i);
    assert.match(deckLabels.sendTip, /assemblage/i);
  });

  withLang('en', () => {
    const docLabels = reviewBarLabels({ nature: 'read' });
    assert.equal(docLabels.placeholder, 'General remark on the document…');
    assert.doesNotMatch(docLabels.sendTip, /verdict|review deck/i);
    assert.match(docLabels.sendTip, /document/i);

    const deckLabels = reviewBarLabels({ nature: 'decide' });
    assert.equal(deckLabels.placeholder, 'General remark on the review deck…');
    assert.match(deckLabels.sendTip, /verdicts/i);
  });
});

test('deck and document screens wire reopen banner, read-only footer, and modal notice in DOM', async () => {
  const posts = [];
  const restore = installFakeDom(async (url, opts) => {
    const method = (opts.method || 'GET').toUpperCase();
    if (method === 'POST') {
      posts.push({ url, body: opts.body ? JSON.parse(opts.body) : null });
      return { status: 200, body: { id: 42, state: 'open' } };
    }
    if (url.endsWith('/api/v3/threads/42')) {
      return { status: 200, body: { id: 42, state: 'closed', subject: 'Closed thread', participants: [] } };
    }
    if (url.endsWith('/api/v3/threads/42/documents/9')) {
      return {
        status: 200,
        body: {
          id: 9,
          thread_id: 42,
          title: 'Markdown doc',
          content: 'Body text',
          author: { handle: 'a@b', agent_type: 'agent' },
          created_at: '2026-12-01T10:00:00Z',
        },
      };
    }
    if (url.includes('/remarks')) {
      return { status: 200, body: { items: [] } };
    }
    return { status: 200, body: {} };
  });

  try {
    const { createWorkGuards } = await import('../../../web/js/decks/decks-screen-work.js');
    const { createDeckRead } = await import('../../../web/js/decks/decks-screen-read.js');
    const { createDeckReview } = await import('../../../web/js/decks/decks-screen-review.js');
    const { createDeckCard } = await import('../../../web/js/decks/decks-screen-card.js');
    const { createDeckBlockModal } = await import('../../../web/js/decks/decks-screen-block-modal.js');
    const { updateLayerDocument } = await import('../../../web/js/documents/documents-screen.js');
    setAppLanguage('en');

    const blockChoicesList = [
      { key: 'kept', label: 'Kept' },
      { key: 'to_redo', label: 'To redo' },
      { key: 'discarded', label: 'Discarded' },
    ];
    const emptyBlock = { id: 1, type: 'text', content: 'Empty block', status: 'to_review', remarks: [], choices: blockChoicesList };
    const commentedBlock = {
      id: 2,
      type: 'text',
      content: 'Commented block',
      status: 'to_review',
      choices: blockChoicesList,
      remarks: [{ id: 10, body: 'Existing note', author: { handle: 'h@o', agent_type: 'human' } }],
    };
    const state = {
      doc: { id: 5, title: 'Deck', nature: 'decide' },
      blocs: [emptyBlock, commentedBlock],
      mode: 'bureau',
      filtre: 'tout',
      remarques: [],
      envoi: new Set(),
      notes: new Map(),
      saisieCarte: new Set(),
      selectedRound: null,
      latestRound: 1,
      allRounds: [],
      humain: null,
      modalBloc: null,
      remarqueIdInitial: null,
      demonte: false,
    };
    const local = { threadState: 'closed', reviewMore: false, reviewGenInput: null };
    const guards = createWorkGuards(state, local);
    assert.equal(guards.canWrite(), false);
    assert.equal(guards.readOnlyCauseFor(emptyBlock), 'thread_closed');
    assert.equal(guards.readOnlyReasonFor(emptyBlock), 'Thread closed — read-only.');

    const docBanner = globalThis.document.createElement('div');
    const reviewBarEl = globalThis.document.createElement('div');
    const bModal = globalThis.document.createElement('div');
    const lineState = globalThis.document.createElement('div');
    const hostName = globalThis.document.createElement('div');
    globalThis.document.body.append(hostName);

    let readApi;
    const reviewApi = createDeckReview({
      state,
      roundTabsEl: globalThis.document.createElement('div'),
      isPastRound: guards.isPastRound,
      read: () => {},
      local,
      reviewBarEl,
      syncBack: () => {},
      brs: { lireDocument: () => '', garderDocument: () => {} },
      docId: 5,
      tid: 42,
      thread: { id: 42, state: 'closed' },
      onThread: () => {},
      lineState,
      setBanner: () => readApi.setBanner(),
      drawActions: () => {},
      draw: () => {},
      actionError: () => {},
      canWrite: guards.canWrite,
      readOnlyReasonFor: guards.readOnlyReasonFor,
      openThread: guards.openThread,
      archiveAction: () => {},
      listAction: () => {},
      choice: () => [{ cle: 'kept', libelle: 'Kept' }],
      isNatureReading: () => false,
      words: () => ({ Nom: 'Deck' }),
      exitPast: () => {},
    });

    readApi = createDeckRead({
      state,
      backLine: globalThis.document.createElement('div'),
      draw: () => {},
      right: globalThis.document.createElement('aside'),
      sheet: globalThis.document.createElement('div'),
      margin: globalThis.document.createElement('aside'),
      mSom: globalThis.document.createElement('nav'),
      help: globalThis.document.createElement('div'),
      SHORTCUTS: { trancher: () => [], lire: () => [] },
      stack: globalThis.document.createElement('div'),
      center: globalThis.document.createElement('main'),
      tid: 42,
      docId: 5,
      onDocument: () => {},
      visitLine: globalThis.document.createElement('p'),
      hostName,
      lineState,
      drawRoundTabs: () => {},
      drawActions: () => {},
      drawReviewBar: reviewApi.drawReviewBar,
      readOnlyReasonFor: guards.readOnlyReasonFor,
      docBanner,
      local,
      reopenThread: reviewApi.reopenThread,
      archiveAction: () => {},
      listAction: () => {},
      detachAction: () => {},
    });

    let modalApi;
    const cardApi = createDeckCard({
      sectionBody: () => globalThis.document.createElement('div'),
      reading: () => false,
      renderedText: () => globalThis.document.createElement('div'),
      tid: 42,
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
      openBlockModal: (id) => modalApi.openBlockModal(id),
      draw: () => {},
      canWrite: guards.canWrite,
      pendingPassage: () => null,
      sendRemark: async () => ({}),
      showRefusal: () => {},
      readOnlyReasonFor: guards.readOnlyReasonFor,
      grid: () => false,
      center: globalThis.document.createElement('main'),
      openSheet: () => {},
      focusInput: () => {},
      decide: () => {},
    });

    modalApi = createDeckBlockModal({
      state,
      stack: globalThis.document.createElement('div'),
      openSheet: () => {},
      actionsM: globalThis.document.createElement('div'),
      selBar: globalThis.document.createElement('div'),
      selQ: globalThis.document.createElement('div'),
      bModal,
      block: (id) => state.blocs.find((b) => b.id === id) || null,
      visible: () => ({ cartes: state.blocs, sections: [] }),
      tid: 42,
      blockBody: cardApi.blockBody,
      passageQuote: () => null,
      canWrite: guards.canWrite,
      brs: { a: () => false, lire: () => '', garder: () => {} },
      sendRemark: async () => ({}),
      draw: () => {},
      showRefusal: () => {},
      readOnlyReasonFor: guards.readOnlyReasonFor,
      readOnlyCauseFor: guards.readOnlyCauseFor,
      reopenThread: reviewApi.reopenThread,
      decision: cardApi.decision,
      panelOf: (id) => id,
    });

    // Deck read-only banner + footer + card + modal notice.
    readApi.setBanner();
    const bannerBtn = docBanner.querySelector('.doc-thread-ro.doc-thread-closed .trv-reopen-btn');
    assert.ok(bannerBtn);
    assert.equal(bannerBtn.textContent, 'Reopen thread to comment');

    reviewApi.drawReviewBar();
    assert.equal(reviewBarEl.classList.contains('is-readonly'), true);
    assert.equal(reviewBarEl.querySelector('.trv-review-ro-reason').textContent, 'Thread closed — read-only.');
    assert.ok(reviewBarEl.querySelector('.trv-review-reopen'));

    const decEmpty = cardApi.decision(emptyBlock);
    const keptBtn = decEmpty.querySelector('[data-f="s1-kept"]');
    assert.ok(keptBtn);
    assert.equal(keptBtn.disabled, true);
    assert.equal(keptBtn.title, 'Thread closed — read-only.');
    assert.equal(decEmpty.querySelector('.trv-rq').disabled, true);

    const decCommented = cardApi.decision(commentedBlock);
    const rqCommented = decCommented.querySelector('.trv-rq');
    assert.equal(rqCommented.disabled, false);
    rqCommented.click();
    const modalRo = bModal.querySelector('.trv-bmodal-ro');
    assert.ok(modalRo);
    assert.equal(modalRo.querySelector('span').textContent, 'Thread closed — read-only.');
    assert.ok(modalRo.querySelector('button'));
    modalApi.closeBlockModal(false);

    // Clicking the deck reopen banner triggers POST /api/v3/admin/threads/42/reopen.
    bannerBtn.click();
    await new Promise((r) => setTimeout(r, 0));
    assert.equal(posts.length, 1);
    assert.equal(posts[0].url, '/api/v3/admin/threads/42/reopen');

    // Markdown document layer in documents-screen.js renders the reopen banner too.
    const layout = globalThis.document.createElement('div');
    layout.id = 'threads-layout';
    const threadMain = globalThis.document.createElement('div');
    threadMain.id = 'thread-main';
    layout.appendChild(threadMain);
    globalThis.document.body.appendChild(layout);

    updateLayerDocument({ tid: 42, ref: 'd9' });
    await new Promise((r) => setTimeout(r, 20));
    const docReopenBtn = layout.querySelector('.doc-thread-ro.doc-thread-closed .trv-reopen-btn');
    assert.ok(docReopenBtn);
    docReopenBtn.click();
    await new Promise((r) => setTimeout(r, 0));
    assert.equal(posts.length, 2);
    assert.equal(posts[1].url, '/api/v3/admin/threads/42/reopen');
    updateLayerDocument(null);
  } finally {
    restore();
  }
});

test('only the main send-and-file button is primary sends-agent; secondary exits stay in the menu', async () => {
  const restore = installFakeDom(async () => ({ status: 200, body: {} }));
  try {
    const { createDeckReview } = await import('../../../web/js/decks/decks-screen-review.js');
    setAppLanguage('en');

    const reviewBarEl = globalThis.document.createElement('div');
    globalThis.document.body.appendChild(reviewBarEl);
    const state = {
      doc: { id: 5, nature: 'decide' },
      blocs: [{ id: 1, type: 'text', status: 'kept', remarks: [] }],
      remarques: [],
      mode: 'bureau',
      passeChoix: 0,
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
      syncBack: () => {},
      brs: { lireDocument: () => '', garderDocument: () => {} },
      docId: 5,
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
      choice: () => [{ cle: 'kept', libelle: 'Kept' }],
      isNatureReading: () => false,
      words: () => ({ Nom: 'Deck' }),
      exitPast: () => {},
    });

    review.drawReviewBar();
    const primarySigned = reviewBarEl.querySelectorAll('.btn.primary.sends-agent');
    assert.equal(primarySigned.length, 1);
    assert.equal(primarySigned[0].classList.contains('trv-review-finish'), true);

    const allSigned = reviewBarEl.querySelectorAll('.sends-agent');
    assert.equal(allSigned.length, 3);
    const menuSigned = reviewBarEl.querySelectorAll('.trv-review-menu-item.sends-agent');
    assert.equal(menuSigned.length, 2);
    for (const item of menuSigned) assert.equal(item.classList.contains('primary'), false);
    assert.equal(reviewBarEl.querySelector('.trv-review-more').classList.contains('sends-agent'), false);

    review.destroyReviewMenu();
  } finally {
    restore();
  }
});
