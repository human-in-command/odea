import test from 'node:test';
import assert from 'node:assert/strict';

import { presenceLine, isGatewayParticipant } from '../../web/js/participants/guest-presence-pure.js';
import { secretState } from '../../web/js/messages/secret-pure.js';
import { bubble, whoText } from '../../web/js/messages/reactions-pure.js';
import { setAppLanguage, tp } from '../../web/js/i18n/i18n-pure.js';

class FakeNode {
  constructor(tag) {
    this.tagName = String(tag).toUpperCase();
    this.children = [];
    this.parentNode = null;
    this.attributes = {};
    this.dataset = {};
    this.style = {};
    this.hidden = false;
    this.className = '';
    this.textContent = '';
    this.listeners = {};
    this.classList = {
      add: (...cls) => {
        const set = new Set(this.className.split(/\s+/).filter(Boolean));
        for (const c of cls) set.add(c);
        this.className = [...set].join(' ');
      },
      remove: (...cls) => {
        const drop = new Set(cls);
        this.className = this.className.split(/\s+/).filter((c) => c && !drop.has(c)).join(' ');
      },
      contains: (c) => this.className.split(/\s+/).includes(c),
    };
  }

  appendChild(child) {
    if (child && child.tagName === '#DOCUMENT-FRAGMENT') {
      for (const grand of child.children) this.appendChild(grand);
      child.children = [];
      return child;
    }
    if (child) {
      child.parentNode = this;
      this.children.push(child);
    }
    return child;
  }

  insertBefore(child, ref) {
    if (!ref) return this.appendChild(child);
    const idx = this.children.indexOf(ref);
    if (idx === -1) return this.appendChild(child);
    child.parentNode = this;
    this.children.splice(idx, 0, child);
    return child;
  }

  append(...nodes) {
    for (const n of nodes) {
      if (n == null) continue;
      if (typeof n === 'string') {
        const t = new FakeNode('#text');
        t.textContent = n;
        this.appendChild(t);
      } else {
        this.appendChild(n);
      }
    }
  }

  after(node) {
    if (!this.parentNode) return;
    const idx = this.parentNode.children.indexOf(this);
    if (idx === -1) return;
    node.parentNode = this.parentNode;
    this.parentNode.children.splice(idx + 1, 0, node);
  }

  setAttribute(k, v) {
    this.attributes[k] = String(v);
    if (k.startsWith('data-')) {
      const camel = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
      this.dataset[camel] = String(v);
    }
  }

  getAttribute(k) { return this.attributes[k] ?? null; }
  addEventListener(type, fn) { (this.listeners[type] ||= []).push(fn); }
  removeEventListener(type, fn) {
    if (!this.listeners[type]) return;
    this.listeners[type] = this.listeners[type].filter((f) => f !== fn);
  }
  contains(other) {
    let cur = other;
    while (cur) {
      if (cur === this) return true;
      cur = cur.parentNode;
    }
    return false;
  }

  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }

  querySelectorAll(sel) {
    const selectors = sel.split(',').map((s) => s.trim()).filter(Boolean);
    const matches = (node, s) => {
      if (s === '.msg-sys-x') return node.classList.contains('msg-sys-x');
      if (s === '.msg-sys-tag') return node.classList.contains('msg-sys-tag');
      if (s === '.msg-sys.evt-waiting_turn[data-mid]') {
        return node.classList.contains('msg-sys') && node.classList.contains('evt-waiting_turn') && node.dataset.mid !== undefined;
      }
      if (s === '.msg-sys.evt-attente_tour[data-mid]') {
        return node.classList.contains('msg-sys') && node.classList.contains('evt-attente_tour') && node.dataset.mid !== undefined;
      }
      return false;
    };
    const out = [];
    const walk = (node) => {
      for (const child of node.children) {
        if (selectors.some((s) => matches(child, s))) out.push(child);
        walk(child);
      }
    };
    walk(this);
    return out;
  }
}

function installFakeDom() {
  const saved = {
    window: globalThis.window,
    document: globalThis.document,
    Node: globalThis.Node,
    addEventListener: globalThis.addEventListener,
    removeEventListener: globalThis.removeEventListener,
    dispatchEvent: globalThis.dispatchEvent,
    localStorage: globalThis.localStorage,
    location: globalThis.location,
    history: globalThis.history,
    matchMedia: globalThis.matchMedia,
    getComputedStyle: globalThis.getComputedStyle,
    CustomEvent: globalThis.CustomEvent,
  };

  const eventTarget = new FakeNode('window');
  globalThis.window = globalThis;
  globalThis.innerWidth = 1280;
  globalThis.Node = FakeNode;
  globalThis.CustomEvent = class CustomEvent {
    constructor(type, opts) {
      this.type = type;
      Object.assign(this, opts);
    }
  };
  globalThis.addEventListener = (t, fn) => eventTarget.addEventListener(t, fn);
  globalThis.removeEventListener = (t, fn) => eventTarget.removeEventListener(t, fn);
  globalThis.dispatchEvent = (ev) => {
    for (const fn of eventTarget.listeners[ev.type] || []) fn(ev);
    return true;
  };
  globalThis.localStorage = {
    _m: new Map(),
    getItem(k) { return this._m.has(k) ? this._m.get(k) : null; },
    setItem(k, v) { this._m.set(k, String(v)); },
    removeItem(k) { this._m.delete(k); },
  };
  globalThis.location = { hash: '', pathname: '/threads/1', href: 'http://odea.test/threads/1' };
  globalThis.history = { replaceState() {}, pushState() {} };
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {}, addListener() {} });
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
  globalThis.document = {
    head: new FakeNode('head'),
    body: new FakeNode('body'),
    documentElement: new FakeNode('html'),
    createElement: (tag) => new FakeNode(tag),
    createElementNS: (_ns, tag) => new FakeNode(tag),
    createTextNode: (v) => {
      const t = new FakeNode('#text');
      t.textContent = String(v);
      return t;
    },
    createDocumentFragment: () => new FakeNode('#document-fragment'),
    querySelector: () => null,
    querySelectorAll: () => [],
    addEventListener: (t, fn) => eventTarget.addEventListener(t, fn),
    removeEventListener: (t, fn) => eventTarget.removeEventListener(t, fn),
    dispatchEvent: (ev) => globalThis.dispatchEvent(ev),
  };

  return () => {
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  };
}

test('guest presence recognizes both to_activate and legacy a_activer states', () => {
  const canonical = presenceLine({ name: 'guest-a', state: 'to_activate', presence: null });
  const legacy = presenceLine({ name: 'guest-a', state: 'a_activer', presence: null });
  assert.equal(canonical.etat, 'jamais');
  assert.equal(canonical.texte, legacy.texte);
});

test('guest presence formats pace_s and read_up_to from Go payload', () => {
  const line = presenceLine({
    name: 'guest-b',
    state: 'active',
    presence: { state: 'active', since_s: 12, pace_s: 45, read_up_to: 88 },
  });
  assert.equal(line.etat, 'actif');
  assert.match(line.texte, /45/);
  assert.match(line.texte, /88/);
});

test('guest participant detection accepts both guest and invite agent types', () => {
  assert.equal(isGatewayParticipant({ agent_type: 'guest' }), true);
  assert.equal(isGatewayParticipant({ agent_type: 'invite' }), true);
  assert.equal(isGatewayParticipant({ agent_type: 'claude' }), false);
});

test('secretState accepts both canonical English and legacy French fields', () => {
  const pendingEn = secretState({ state: 'pending', recipients: 3, received: 1 });
  const pendingFr = secretState({ etat: 'en_attente', destinataires: 3, recus: 1 });
  assert.equal(pendingEn, pendingFr);

  const erasedEn = secretState({ state: 'erased', recipients: 2, received: 2, reason: 'delivered' });
  const erasedFr = secretState({ etat: 'efface', destinataires: 2, recus: 2, raison: 'livre' });
  assert.equal(erasedEn, erasedFr);

  const timeoutEn = secretState({ state: 'erased', recipients: 2, received: 1, reason: 'timeout' });
  const timeoutFr = secretState({ etat: 'efface', destinataires: 2, recus: 1, raison: 'delai' });
  assert.equal(timeoutEn, timeoutFr);
});

test('reaction helpers format who and label fields from Go server payload', () => {
  const pill = {
    emoji: '👍',
    label: 'Agree',
    count: 2,
    mine: true,
    who: [{ name: 'operator', me: true }, { name: 'worker', me: false }],
  };
  assert.match(whoText(pill), /worker/);
  const tip = bubble(pill);
  assert.ok(tip.qui.length > 0);
  assert.ok(tip.libelle.length > 0);
});

test('followReactions stamps delivered tags on both evt-waiting_turn and evt-attente_tour system pills', async (t) => {
  t.after(installFakeDom());

  const { followReactions } = await import('../../web/js/messages/reactions.js');
  setAppLanguage('en');
  const box = new FakeNode('div');

  const pillEn = new FakeNode('div');
  pillEn.className = 'msg-sys evt-waiting_turn';
  pillEn.dataset.mid = '101';
  const textEn = new FakeNode('span');
  textEn.className = 'msg-sys-x';
  pillEn.appendChild(textEn);
  box.appendChild(pillEn);

  const pillFr = new FakeNode('div');
  pillFr.className = 'msg-sys evt-attente_tour';
  pillFr.dataset.mid = '102';
  const textFr = new FakeNode('span');
  textFr.className = 'msg-sys-x';
  pillFr.appendChild(textFr);
  box.appendChild(pillFr);

  const byId = new Map([
    [101, { id: 101, kind: 'system', event: 'waiting_turn' }],
    [102, { id: 102, kind: 'system', event: 'waiting_turn' }],
  ]);
  const card = { 101: [{ emoji: '✅' }], 102: [{ emoji: '✅' }] };

  followReactions(box, card, byId);

  assert.equal(pillEn.querySelector('.msg-sys-tag')?.textContent, tp('ev.remis'));
  assert.equal(pillFr.querySelector('.msg-sys-tag')?.textContent, tp('ev.remis'));
});

test('messageEl excludes author.external from the local human mine styling', async (t) => {
  t.after(installFakeDom());

  const { createMessageCardRenderer } = await import('../../web/js/messages/messages-card.js');
  setAppLanguage('en');
  const { messageEl } = createMessageCardRenderer({
    getMsgsById: () => new Map(),
    summaryFlipStore: { isExpanded: () => false, setExpanded: () => {} },
    renderText: (s) => s,
    refNodes: (s) => s,
    renderLazyBlocks: () => {},
    pillEl: () => new FakeNode('div'),
    actions: {
      viewHidden: () => false,
      hiddenLine: () => new FakeNode('div'),
      hiddenHead: () => new FakeNode('div'),
      menuMessage: () => ({ bouton: null, panneau: null }),
      deleteControl: () => ({ bouton: null, panneau: null }),
      replyable: () => false,
      quickReplyButton: () => new FakeNode('button'),
      messageText: (m) => m.content || '',
    },
  });

  const localHuman = messageEl({
    id: 1,
    kind: 'message',
    author: { agent_type: 'human', name: 'Owner', external: false },
    content: 'Local',
    created_at: '2026-01-01T00:00:00Z',
  });
  const externalHuman = messageEl({
    id: 2,
    kind: 'message',
    author: { agent_type: 'human', name: 'Guest', external: true },
    content: 'External',
    created_at: '2026-01-01T00:00:00Z',
  });

  assert.equal(localHuman.classList.contains('mine'), true);
  assert.equal(externalHuman.classList.contains('mine'), false);
});
