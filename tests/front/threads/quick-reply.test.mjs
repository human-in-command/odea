// Unit tests for quick one-click Reply on agent messages in a thread.
// COMMAND (from the repository root): node --test tests/front/threads/quick-reply.test.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import {
  canQuickReply,
  resolveReplyTarget,
  quickReplyState,
} from '../../../web/js/composer/quote-pure.js';
import { setAppLanguage, currentAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.js';

test('canQuickReply allows non-human agent messages only in open threads where the human participates', () => {
  const agentMsg = {
    id: 42,
    kind: 'message',
    author: { agent_type: 'agent', handle: 'worker@host', session_code: 'abc12' },
    content: 'Ready for review.',
  };

  assert.equal(canQuickReply(agentMsg, { participating: true, open: true }), true);
  assert.equal(canQuickReply({ ...agentMsg, kind: 'request' }, { participating: true, open: true }), true);

  // Thread closed or human not participating
  assert.equal(canQuickReply(agentMsg, { participating: true, open: false }), false);
  assert.equal(canQuickReply(agentMsg, { participating: false, open: true }), false);
  assert.equal(canQuickReply(agentMsg), false);

  // System lines, tombstones, hidden messages, withdrawn requests, local placeholders
  assert.equal(canQuickReply({ ...agentMsg, kind: 'system' }, { participating: true, open: true }), false);
  assert.equal(canQuickReply({ ...agentMsg, deleted: true }, { participating: true, open: true }), false);
  assert.equal(canQuickReply({ ...agentMsg, hidden: true }, { participating: true, open: true }), false);
  assert.equal(canQuickReply({ ...agentMsg, removed_at: '2026-12-07T00:00:00Z' }, { participating: true, open: true }), false);
  assert.equal(canQuickReply({ ...agentMsg, _local: true }, { participating: true, open: true }), false);

  // Human and guest authors
  assert.equal(canQuickReply({
    ...agentMsg,
    author: { agent_type: 'human', handle: 'user@host' },
  }, { participating: true, open: true }), false);
  assert.equal(canQuickReply({
    ...agentMsg,
    author: { agent_type: 'humain', handle: 'user@host' },
  }, { participating: true, open: true }), false);
  assert.equal(canQuickReply({
    ...agentMsg,
    author: { agent_type: 'guest', handle: 'guest@host' },
  }, { participating: true, open: true }), false);
  assert.equal(canQuickReply({
    ...agentMsg,
    author: { agent_type: 'invite', handle: 'guest@host' },
  }, { participating: true, open: true }), false);

  // Missing author or handle
  assert.equal(canQuickReply({ ...agentMsg, author: null }, { participating: true, open: true }), false);
  assert.equal(canQuickReply({ ...agentMsg, author: { agent_type: 'agent' } }, { participating: true, open: true }), false);
});

test('resolveReplyTarget prefers exact session, falls back to whole agent, avoids sibling sessions', () => {
  const author = { handle: 'alpha@host', session_code: 's1a2b' };

  // Active session is listed
  assert.equal(
    resolveReplyTarget(author, ['beta@host#99999', 'alpha@host#s1a2b', 'alpha@host']),
    'alpha@host#s1a2b',
  );

  // Session ended / not listed -> fallback to whole agent handle
  assert.equal(
    resolveReplyTarget(author, ['beta@host#99999', 'alpha@host']),
    'alpha@host',
  );

  // Author without session_code -> whole agent handle
  assert.equal(
    resolveReplyTarget({ handle: 'alpha@host' }, ['alpha@host', 'beta@host#11111']),
    'alpha@host',
  );

  // Session ended and no whole-agent fallback (only a different sibling session) -> empty string (all)
  assert.equal(
    resolveReplyTarget(author, ['alpha@host#other', 'beta@host#99999']),
    '',
  );

  // Invalid inputs
  assert.equal(resolveReplyTarget(null, ['alpha@host']), '');
  assert.equal(resolveReplyTarget(author, []), '');
});

test('quickReplyState builds unquoted reply banner state with cleaned preview', () => {
  const state = quickReplyState({
    id: 501,
    content: '## Summary\n**Done** with `tests`.\nSecond line.',
    author: { handle: 'alpha@host' },
  }, 'Builder');

  assert.deepEqual(state, {
    message_id: 501,
    author: 'Builder',
    preview: 'Summary Done with tests. Second line.',
  });
  assert.equal('citation' in state, false);

  const emptyContent = quickReplyState({ id: 502, content: '', author: { handle: 'alpha@host' } });
  assert.deepEqual(emptyContent, {
    message_id: 502,
    author: 'alpha@host',
    preview: '',
  });

  assert.equal(quickReplyState(null), null);
});

test('i18n dictionaries provide FR and EN strings for quick reply', () => {
  const prev = currentAppLanguage();
  try {
    setAppLanguage('fr');
    assert.equal(tp('msg.reply_menu', { nom: 'Builder' }), 'Répondre à Builder');
    assert.equal(tp('msg.reply_tip', { nom: 'Builder' }), 'Répondre directement à Builder');
    assert.equal(tp('fil.reply_to_agent', { nom: 'Builder', n: 42 }), '↩ En réponse à Builder (#42)');
    assert.equal(tp('fil.stop_replying_message'), 'Ne plus répondre à ce message');

    setAppLanguage('en');
    assert.equal(tp('msg.reply_menu', { nom: 'Builder' }), 'Reply to Builder');
    assert.equal(tp('msg.reply_tip', { nom: 'Builder' }), 'Reply directly to Builder');
    assert.equal(tp('fil.reply_to_agent', { nom: 'Builder', n: 42 }), '↩ Replying to Builder (#42)');
    assert.equal(tp('fil.stop_replying_message'), 'Stop replying to this message');
  } finally {
    setAppLanguage(prev);
  }
});

class MockNode {}

function makeEl(tagName) {
  const listeners = new Map();
  const attrs = new Map();
  const el = Object.assign(new MockNode(), {
    tagName: String(tagName).toUpperCase(),
    nodeType: 1,
    children: [],
    className: '',
    textContent: '',
    value: '',
    hidden: false,
    disabled: false,
    isConnected: true,
    dataset: {},
    style: { props: {}, setProperty(k, v) { this.props[k] = v; } },
    classList: {
      add(...cls) {
        const s = new Set(el.className.split(/\s+/).filter(Boolean));
        for (const c of cls) s.add(c);
        el.className = [...s].join(' ');
      },
      remove(...cls) {
        const s = new Set(el.className.split(/\s+/).filter(Boolean));
        for (const c of cls) s.delete(c);
        el.className = [...s].join(' ');
      },
      toggle(c, force) {
        const s = new Set(el.className.split(/\s+/).filter(Boolean));
        const want = force === undefined ? !s.has(c) : Boolean(force);
        if (want) s.add(c); else s.delete(c);
        el.className = [...s].join(' ');
        return want;
      },
      contains(c) { return el.className.split(/\s+/).includes(c); },
    },
    setAttribute(k, v) {
      attrs.set(k, String(v));
      if (k === 'class') el.className = String(v);
      if (k === 'hidden') el.hidden = true;
      if (k === 'value') el.value = String(v);
    },
    getAttribute(k) { return attrs.get(k) ?? null; },
    removeAttribute(k) {
      attrs.delete(k);
      if (k === 'hidden') el.hidden = false;
    },
    hasAttribute(k) { return attrs.has(k); },
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push(fn);
    },
    removeEventListener(type, fn) {
      const arr = listeners.get(type);
      if (arr) listeners.set(type, arr.filter((f) => f !== fn));
    },
    dispatchEvent(ev) {
      for (const fn of listeners.get(ev.type) || []) fn(ev);
      return true;
    },
    click() { el.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} }); },
    focus() {},
    scrollIntoView() {},
    getContext() {
      return {
        scale() {}, clearRect() {}, beginPath() {}, moveTo() {}, lineTo() {},
        stroke() {}, fillRect() {}, lineCap: 'round', lineJoin: 'round',
      };
    },
    append(...nodes) {
      for (const n of nodes) {
        if (n == null) continue;
        el.children.push(typeof n === 'string' ? Object.assign(new MockNode(), { nodeType: 3, textContent: n, children: [] }) : n);
      }
    },
    appendChild(n) { el.append(n); return n; },
    removeChild(c) { el.children = el.children.filter((x) => x !== c); return c; },
    replaceChildren(...nodes) { el.children = []; el.append(...nodes); },
    querySelectorAll(sel) {
      const cls = sel.startsWith('.') ? sel.slice(1) : null;
      const out = [];
      const walk = (node) => {
        if (!node || typeof node !== 'object') return;
        if (cls && typeof node.className === 'string' && node.className.split(/\s+/).includes(cls)) out.push(node);
        for (const c of node.children || []) walk(c);
      };
      walk(el);
      return out;
    },
    querySelector(sel) { return el.querySelectorAll(sel)[0] || null; },
  });
  Object.defineProperty(el, 'firstChild', { get() { return el.children[0] || null; } });
  Object.defineProperty(el, 'options', { get() { return el.children.filter((c) => c.tagName === 'OPTION'); } });
  return el;
}

test('quick reply button dispatches odea:repondre-message and targets the agent in the composer', async () => {
  const prevLang = currentAppLanguage();
  const saved = {
    document: globalThis.document,
    Node: globalThis.Node,
    window: globalThis.window,
    addEventListener: globalThis.addEventListener,
    removeEventListener: globalThis.removeEventListener,
    dispatchEvent: globalThis.dispatchEvent,
    matchMedia: globalThis.matchMedia,
    localStorage: globalThis.localStorage,
    sessionStorage: globalThis.sessionStorage,
    fetch: globalThis.fetch,
    requestAnimationFrame: globalThis.requestAnimationFrame,
    innerHeight: globalThis.innerHeight,
  };
  const winListeners = new Map();
  let composerZone = null;
  globalThis.Node = MockNode;
  globalThis.document = {
    documentElement: makeEl('html'),
    body: makeEl('body'),
    querySelector: (sel) => (sel === '.dep-voile-t' ? makeEl('b') : null),
    querySelectorAll: (sel) => (sel === '.composer' && composerZone ? [composerZone] : []),
    addEventListener: () => {},
    removeEventListener: () => {},
    createElement: (tag) => makeEl(tag),
    createElementNS: (_ns, tag) => makeEl(tag),
    createTextNode: (t) => Object.assign(new MockNode(), { nodeType: 3, textContent: t, children: [] }),
  };
  globalThis.window = globalThis;
  globalThis.addEventListener = (type, fn) => {
    if (!winListeners.has(type)) winListeners.set(type, []);
    winListeners.get(type).push(fn);
  };
  globalThis.removeEventListener = (type, fn) => {
    const arr = winListeners.get(type);
    if (arr) winListeners.set(type, arr.filter((f) => f !== fn));
  };
  globalThis.dispatchEvent = (ev) => {
    for (const fn of winListeners.get(ev.type) || []) fn(ev);
    return true;
  };
  globalThis.matchMedia = () => ({ matches: false, addEventListener: () => {}, removeEventListener: () => {} });
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  globalThis.sessionStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  globalThis.requestAnimationFrame = (fn) => fn();
  globalThis.innerHeight = 800;
  globalThis.fetch = async () => ({
    ok: true,
    status: 200,
    headers: { get: () => null },
    text: async () => JSON.stringify({ presets: [] }),
    json: async () => ({ presets: [] }),
  });

  try {
    const { createMessageActions } = await import('../../../web/js/messages/messages-actions.js');
    const { compose } = await import('../../../web/js/threads/thread-composer.js');
    setAppLanguage('en');

    const msg = {
      id: 42,
      thread_id: 7,
      kind: 'message',
      author: { agent_type: 'agent', handle: 'alpha@host', session_code: 's1a2b', name: 'Alpha' },
      content: 'Ready for review.',
    };
    const actions = createMessageActions({
      getMsgsById: () => new Map([[42, msg]]),
      authorName: (a) => (a && (a.name || a.handle)) || '',
      msgHead: () => makeEl('div'),
      replyLine: () => makeEl('div'),
      refNodes: () => [],
      renderMessageEl: () => makeEl('div'),
      renderElementsOf: () => {},
      renderLazyBlocks: () => {},
    });
    actions.recordParticipation(7, true, true);
    assert.equal(actions.replyable(msg), true);

    composerZone = compose({
      id: 7,
      state: 'open',
      participants: [
        { agent_type: 'human', handle: 'human@host', name: 'Human' },
        { agent_type: 'agent', handle: 'alpha@host', session_code: 's1a2b', name: 'Alpha' },
        { agent_type: 'agent', handle: 'beta@host', session_code: 'b9999', name: 'Beta' },
      ],
    }, { getTrackingThread: () => null, goAtBottom: () => {} });

    const btn = actions.quickReplyButton(msg);
    assert.equal(btn.className, 'msg-reply-b');
    btn.click();

    const bannerText = composerZone.querySelector('.cmp-reply-line') || composerZone;
    const allText = [];
    const collectText = (n) => {
      if (!n) return;
      if (n.textContent) allText.push(n.textContent);
      for (const c of n.children || []) collectText(c);
    };
    collectText(bannerText);
    assert.match(allText.join('\n'), /Replying to s1a2b \(#42\)/, 'reply banner shows Replying to s1a2b (#42)');

    const targetSelect = composerZone.querySelector('.pt-for-sel');
    assert.ok(targetSelect, 'target selector rendered');
    assert.equal(targetSelect.value, 'alpha@host');
    await new Promise((r) => setTimeout(r, 20));
  } finally {
    setAppLanguage(prevLang);
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  }
});
