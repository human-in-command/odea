import test from 'node:test';
import assert from 'node:assert/strict';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

class FakeNode {
  constructor(tag) {
    this.tagName = String(tag).toUpperCase();
    this.children = [];
    this.parentNode = null;
    this.attributes = {};
    this.dataset = {};
    this.style = {
      cssText: '',
      setProperty: (k, v) => {
        this.style.cssText += `${this.style.cssText ? ';' : ''}${k}:${v}`;
      },
    };
    this.hidden = false;
    this.className = '';
    this.textContent = '';
    this.classList = {
      add: (...cls) => {
        const set = new Set(this.className.split(/\s+/).filter(Boolean));
        for (const c of cls) set.add(c);
        this.className = [...set].join(' ');
      },
      remove: (...cls) => {
        const set = new Set(this.className.split(/\s+/).filter(Boolean));
        for (const c of cls) set.delete(c);
        this.className = [...set].join(' ');
      },
      contains: (c) => this.className.split(/\s+/).filter(Boolean).includes(c),
    };
  }
  appendChild(child) {
    if (child == null) return child;
    child.parentNode = this;
    this.children.push(child);
    return child;
  }
  insertBefore(child, ref) {
    if (!ref) return this.appendChild(child);
    const i = this.children.indexOf(ref);
    if (i < 0) return this.appendChild(child);
    child.parentNode = this;
    this.children.splice(i, 0, child);
    return child;
  }
  setAttribute(k, v) {
    const val = String(v);
    this.attributes[k] = val;
    if (k === 'class') this.className = val;
    if (k === 'style') this.style.cssText = val;
  }
  getAttribute(k) { return this.attributes[k] ?? null; }
  addEventListener() {}
  querySelector() { return null; }
  querySelectorAll() { return []; }
}

function findAll(node, pred, out = []) {
  if (!node || typeof node !== 'object') return out;
  if (pred(node)) out.push(node);
  for (const c of node.children || []) findAll(c, pred, out);
  return out;
}

function installFakeDom() {
  const prevDoc = globalThis.document;
  const prevWin = globalThis.window;
  const prevAdd = globalThis.addEventListener;
  const prevNode = globalThis.Node;
  globalThis.Node = /** @type {any} */ (FakeNode);
  globalThis.document = {
    documentElement: new FakeNode('html'),
    createElement: (tag) => new FakeNode(tag),
    createElementNS: (_ns, tag) => new FakeNode(tag),
    createTextNode: (text) => ({ nodeType: 3, textContent: String(text), children: [] }),
    querySelector: () => null,
    querySelectorAll: () => [],
  };
  globalThis.window = {
    location: { origin: 'http://localhost' },
    matchMedia: () => ({ matches: false }),
    addEventListener: () => {},
  };
  globalThis.addEventListener = () => {};
  return () => {
    globalThis.document = prevDoc;
    globalThis.window = prevWin;
    globalThis.addEventListener = prevAdd;
    globalThis.Node = prevNode;
  };
}

test('quoted human (.msg-reply-who) keeps .humain class and does not inherit agent --sess', async (t) => {
  t.after(installFakeDom());
  const { createMessageCardRenderer } = await import('../../../web/js/messages/messages-card.ts');
  setAppLanguage('en');

  const humanParent = {
    id: 10,
    thread_id: 1,
    kind: 'message',
    author: { agent_type: 'human', display_name: 'Louis', handle: 'louis@sentinel' },
    content: 'Check this shade.',
    created_at: '2026-01-01T00:00:00Z',
  };
  const agentParent = {
    id: 11,
    thread_id: 1,
    kind: 'message',
    author: { agent_type: 'claude', name: 'odea-claude', session_code: 'abc12', repo: 'odea' },
    content: 'Agent message.',
    created_at: '2026-01-01T00:01:00Z',
  };
  const byId = new Map([[10, humanParent], [11, agentParent]]);

  const { messageEl } = createMessageCardRenderer({
    getMsgsById: () => byId,
    summaryFlipStore: { isExpanded: () => false, setExpanded: () => {} },
    renderText: (s) => { const p = new FakeNode('p'); p.textContent = s; return p; },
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

  const agentReplyToHuman = messageEl({
    id: 12,
    thread_id: 1,
    kind: 'message',
    reply_to: 10,
    author: { agent_type: 'gemini', name: 'odea-gemini', session_code: 'v4mff', repo: 'odea' },
    content: 'Done.',
    created_at: '2026-01-01T00:02:00Z',
  });
  const whoHuman = findAll(agentReplyToHuman, (n) => n.classList?.contains('msg-reply-who'))[0];
  assert.ok(whoHuman, 'quoted human renders .msg-reply-who');
  assert.ok(whoHuman.classList.contains('humain'), 'quoted human has .humain class');
  assert.equal(whoHuman.textContent, '@Louis', 'quoted human name is prefixed with @');
  assert.equal(whoHuman.style.cssText, '', 'quoted human has no --sess inline style');

  const agentReplyToAgent = messageEl({
    id: 13,
    thread_id: 1,
    kind: 'message',
    reply_to: 11,
    author: { agent_type: 'gemini', name: 'odea-gemini', session_code: 'v4mff', repo: 'odea' },
    content: 'Ack.',
    created_at: '2026-01-01T00:03:00Z',
  });
  const whoAgent = findAll(agentReplyToAgent, (n) => n.classList?.contains('msg-reply-who'))[0];
  assert.ok(whoAgent, 'quoted agent renders .msg-reply-who');
  assert.ok(!whoAgent.classList.contains('humain'), 'quoted agent does not have .humain class');
  assert.match(whoAgent.style.cssText, /--sess:/, 'quoted agent keeps its own --sess style');
});
