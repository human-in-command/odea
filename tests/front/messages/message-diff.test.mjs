import test from 'node:test';
import assert from 'node:assert/strict';

import {
  deliverySig,
  messageRenderSig,
  shouldRebuildMessage,
  shouldReplaceDelivery,
} from '../../../web/js/messages/message-diff-pure.js';
import { createMessageStream } from '../../../web/js/messages/messages-stream.js';

const baseMsg = () => ({
  id: 42,
  kind: 'message',
  content: 'Hello **world**',
  summary: null,
  deleted: false,
  hidden: false,
  removed_at: null,
  reply_to: null,
  created_at: '2026-12-26T10:00:00Z',
  author: {
    handle: 'odea-gemini@sentinel',
    name: 'Gemini',
    session_code: '2brwx',
    session_role: 'Perf',
    repo: 'odea',
    agent_type: 'gemini',
    external: false,
  },
  delivery: { lu: false, remis: true, busy: false },
  reactions: [{ emoji: '👍', count: 1, mine: true }],
});

test('shouldRebuildMessage skips identical messages when a DOM node is already present', () => {
  const a = baseMsg();
  const b = baseMsg();
  assert.equal(messageRenderSig(a), messageRenderSig(b));
  assert.equal(shouldRebuildMessage(a, b, true), false);
});

test('shouldRebuildMessage ignores delivery and reaction changes patched in place', () => {
  const a = baseMsg();
  const b = {
    ...baseMsg(),
    delivery: { lu: true, remis: true, busy: true },
    reactions: [{ emoji: '👍', count: 2, mine: true }],
  };
  assert.equal(shouldRebuildMessage(a, b, true), false);
});

test('shouldRebuildMessage rebuilds when content, summary, hidden, deleted, author identity, or DOM node is missing', () => {
  const a = baseMsg();
  assert.equal(shouldRebuildMessage(a, baseMsg(), false), true);
  assert.equal(shouldRebuildMessage(null, a, true), true);
  assert.equal(shouldRebuildMessage(a, { ...baseMsg(), content: 'Edited' }, true), true);
  assert.equal(shouldRebuildMessage(a, { ...baseMsg(), summary: 'Short summary' }, true), true);
  assert.equal(shouldRebuildMessage(a, { ...baseMsg(), hidden: true, hidden_at: '2026-12-26T10:01:00Z' }, true), true);
  assert.equal(shouldRebuildMessage(a, { ...baseMsg(), deleted: true, deleted_at: '2026-12-26T10:02:00Z' }, true), true);
  assert.equal(shouldRebuildMessage(a, { ...baseMsg(), files: [{ id: 9, name: 'a.txt' }] }, true), true);
  assert.equal(shouldRebuildMessage(a, { ...baseMsg(), author: { ...a.author, session_id: 99 } }, true), true);
});

test('shouldReplaceDelivery skips unchanged badges and updates only when flags change', () => {
  assert.equal(deliverySig({ lu: false, remis: true, busy: false }), '0|1|0');
  assert.equal(shouldReplaceDelivery({ lu: false, remis: true, busy: false }, { lu: false, remis: true, busy: false }, true), false);
  assert.equal(shouldReplaceDelivery({ lu: false, remis: true, busy: false }, { lu: true, remis: true, busy: false }, true), true);
  assert.equal(shouldReplaceDelivery(null, { lu: false, remis: true, busy: false }, true), true);
  assert.equal(shouldReplaceDelivery({ lu: false, remis: true, busy: false }, { lu: false, remis: true, busy: false }, false), true);
  assert.equal(shouldReplaceDelivery({ lu: false, remis: true, busy: false }, null, true), false);
});

test('shouldRebuildMessage accepts DOM renderSig strings and ignores client carrier-merge annotations', () => {
  const a = baseMsg();
  const sig = messageRenderSig(a);
  assert.equal(shouldRebuildMessage(sig, baseMsg(), true), false);
  assert.equal(shouldRebuildMessage(sig, { ...baseMsg(), content: 'Edited' }, true), true);
  assert.equal(shouldRebuildMessage('', baseMsg(), true), true);
  assert.equal(shouldRebuildMessage(undefined, baseMsg(), true), true);
  const merged = { ...a, _mergedFiles: [{ id: 9, name: 'a.txt' }], _mergedCarrierIds: [41] };
  assert.equal(messageRenderSig(merged), sig);
});

function fakeMsgBox() {
  const nodes = [];
  const makeNode = (cls, mid) => {
    const node = {
      className: cls,
      dataset: { mid: String(mid) },
      classList: { contains: (c) => node.className.split(/\s+/).includes(c) },
      matches: (sel) => sel.split(',').some((s) => {
        const trimmed = s.trim();
        if (trimmed.startsWith('.msg[data-mid')) return node.className.includes('msg') && !node.className.includes('msg-sys');
        if (trimmed.startsWith('.msg-sys[data-mid')) return node.className.includes('msg-sys');
        return false;
      }),
      replaceWith(next) {
        const idx = nodes.indexOf(node);
        if (idx >= 0) nodes.splice(idx, 1, next);
      },
    };
    return node;
  };
  return {
    nodes,
    makeNode,
    get lastElementChild() { return nodes[nodes.length - 1] || null; },
    appendChild(node) { nodes.push(node); return node; },
    insertBefore(node, ref) {
      const idx = nodes.indexOf(ref);
      if (idx >= 0) nodes.splice(idx, 0, node);
      else nodes.push(node);
      return node;
    },
    querySelector(sel) {
      const m = /data-mid="(\d+)"/.exec(sel);
      if (m) return nodes.find((n) => n.dataset.mid === m[1]) || null;
      return null;
    },
    querySelectorAll() { return []; },
  };
}

test('addMessage rebuilds an existing DOM node on update even when msgsById.set ran beforehand', () => {
  const msgsById = new Map();
  const box = fakeMsgBox();
  let renders = 0;
  const stream = createMessageStream({
    getMsgsById: () => msgsById,
    rememberMessagePageRefs: () => {},
    hiddenParam: () => '',
    pillDocumentState: () => null,
    pillEl: () => box.makeNode('msg-sys', 0),
    addEvent: () => box.makeNode('msg-sys', 0),
    messageEl: (m) => {
      renders += 1;
      const el = box.makeNode('msg message', m.id);
      el.dataset.renderSig = messageRenderSig(m);
      return el;
    },
    renderMermaid: () => {},
  });

  const v1 = baseMsg();
  msgsById.set(v1.id, v1);
  const firstEl = stream.addMessage(box, v1);
  assert.equal(renders, 1);
  assert.equal(firstEl.dataset.renderSig, messageRenderSig(v1));

  const v1DeliveryOnly = { ...baseMsg(), delivery: { lu: true, remis: true, busy: false } };
  msgsById.set(v1.id, v1DeliveryOnly);
  const keptEl = stream.addMessage(box, v1DeliveryOnly);
  assert.equal(keptEl, firstEl);
  assert.equal(renders, 1);

  const v2 = { ...baseMsg(), content: 'Edited after msgsById.set' };
  msgsById.set(v2.id, v2);
  const updatedEl = stream.addMessage(box, v2);
  assert.notEqual(updatedEl, firstEl);
  assert.equal(renders, 2);
  assert.equal(box.nodes.length, 1);
  assert.equal(box.nodes[0], updatedEl);
  assert.equal(updatedEl.dataset.renderSig, messageRenderSig(v2));

  delete updatedEl.dataset.renderSig;
  const v2Again = { ...baseMsg(), content: 'Edited after msgsById.set' };
  msgsById.set(v2Again.id, v2Again);
  const rebuiltEl = stream.addMessage(box, v2Again);
  assert.notEqual(rebuiltEl, updatedEl);
  assert.equal(renders, 3);
  assert.equal(rebuiltEl.dataset.renderSig, messageRenderSig(v2Again));
});
