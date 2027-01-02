import test from 'node:test';
import assert from 'node:assert/strict';

import {
  buildMessageIndex,
  createIndexedMessageMap,
  hasDocumentFilesFor,
  repliesForParent,
} from '../../../web/js/messages/message-index-pure.ts';
import {
  SLICE,
  maxElementMessageId,
  slice,
  sliceAroundAnchor,
  sliceForward,
} from '../../../web/js/messages/mounting-pure.ts';
import { createMessageStream, tailMaxMessageId } from '../../../web/js/messages/messages-stream.ts';
import { messageRenderSig } from '../../../web/js/messages/message-diff-pure.ts';
import { createEventPills } from '../../../web/js/messages/messages-events.ts';
import { requestOptionsEl } from '../../../web/js/messages/messages-card-parts.ts';
import { currentAppLanguage, setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { installFakeDom } from '../network/network-test-helpers.mjs';

function buildSyntheticStream(total = 500) {
  const map = createIndexedMessageMap();
  const docEvents = [];
  const questions = [];
  const threadId = 77;

  for (let i = 1; i <= total; i++) {
    if (i <= 40) {
      const m = {
        id: i,
        thread_id: threadId,
        kind: 'system',
        event: 'document',
        content: `deck-${i}`,
        created_at: '2026-12-26T10:00:00Z',
        event_data: i <= 20
          ? { deck: true, document_id: 1000 + i, title: `Doc ${i}` }
          : { deck: true, title: `TitleOnly ${i}` },
      };
      map.set(i, m);
      docEvents.push(m);
    } else if (i <= 80) {
      const target = i - 40;
      const m = {
        id: i,
        thread_id: threadId,
        kind: 'system',
        event: 'document',
        content: `files-${target}`,
        created_at: '2026-12-26T10:01:00Z',
        event_data: target <= 20
          ? { files: 3, document_id: 1000 + target }
          : (target <= 30 ? { files: 2, title: `TitleOnly ${target}` } : { files: 1, document_id: 99999 }),
      };
      map.set(i, m);
      docEvents.push(m);
    } else if (i <= 120) {
      const q = {
        id: i,
        thread_id: threadId,
        kind: 'request',
        content: `Question ${i}`,
        created_at: '2026-12-26T10:02:00Z',
        request: { options: ['Option Alpha', 'Option Beta', 'Option Gamma'] },
      };
      map.set(i, q);
      questions.push(q);
    } else if (i <= 160) {
      const qid = i - 40;
      const m = {
        id: i,
        thread_id: threadId,
        kind: 'message',
        reply_to: qid,
        content: (qid % 2 === 0) ? 'Option Beta' : 'Option Alpha',
        deleted_at: qid === 120 ? '2026-12-26T10:03:00Z' : null,
        hidden_at: qid === 119 ? '2026-12-26T10:03:00Z' : null,
        created_at: '2026-12-26T10:02:30Z',
      };
      map.set(i, m);
    } else {
      map.set(i, {
        id: i,
        thread_id: threadId,
        kind: 'message',
        content: `Regular message ${i}`,
        created_at: '2026-12-26T10:05:00Z',
      });
    }
  }
  return { map, docEvents, questions };
}

test('O(N) message index resolves 80 doc events and 40 questions in 500 messages with one map scan and O(1) incremental updates', () => {
  const { map, docEvents, questions } = buildSyntheticStream(500);
  let valuesScans = 0;
  let entriesScans = 0;
  const origValues = map.values.bind(map);
  const origEntries = map.entries.bind(map);
  map.values = () => { valuesScans += 1; return origValues(); };
  map.entries = () => { entriesScans += 1; return origEntries(); };

  const pills = createEventPills({
    getMsgsById: () => map,
    renderText: () => [],
    renderMessageEl: () => ({}),
  });

  for (const ev of docEvents) {
    const state = pills.pillDocumentState(ev);
    const shouldFollow = ev.id <= 30;
    assert.equal(Boolean(state && state.filesFollowed), shouldFollow, `doc event ${ev.id}`);
  }
  assert.equal(entriesScans, 1);
  assert.equal(valuesScans, 0);

  const prevLang = currentAppLanguage();
  const dom = installFakeDom();
  try {
    for (const q of questions) {
      const el = requestOptionsEl(q, map, (s) => [s]);
      assert.ok(el);
      const chosenItems = el.querySelectorAll('.msg-opt-ro.chosen');
      if (q.id === 119 || q.id === 120) {
        assert.equal(chosenItems.length, 0);
      } else {
        assert.equal(chosenItems.length, 1);
      }
    }
    assert.equal(entriesScans, 1);
    assert.equal(valuesScans, 0);
  } finally {
    setAppLanguage(prevLang);
    dom.restore();
  }

  assert.equal(hasDocumentFilesFor(map.getIndex(), docEvents[35]), false);
  map.set(501, {
    id: 501,
    thread_id: 77,
    kind: 'system',
    event: 'document',
    content: 'files-36',
    event_data: { files: 4, title: 'TitleOnly 36' },
  });
  assert.equal(hasDocumentFilesFor(map.getIndex(), docEvents[35]), true);

  assert.equal([...repliesForParent(map.getIndex(), 120)].length, 0);
  map.set(160, { ...map.get(160), deleted_at: null });
  assert.equal([...repliesForParent(map.getIndex(), 120)].length, 1);
  map.delete(160);
  assert.equal([...repliesForParent(map.getIndex(), 120)].length, 0);
  assert.equal(entriesScans, 1);

  const fromIter = buildMessageIndex(origValues());
  assert.equal(hasDocumentFilesFor(fromIter, docEvents[0]), true);
  assert.equal([...repliesForParent(fromIter, 81)].length, 1);
});

test('sliceAroundAnchor and sliceForward cover all 500 items once in chronological order while keeping anchor in first slice', () => {
  const settings = { budgetMs: 12, min: 2, max: 12 };
  for (const anchorIndex of [0, 1, 250, 495, 499]) {
    let clock = 0;
    const now = () => clock;
    const render = (i) => { clock += 2; return i; };
    const first = sliceAroundAnchor(500, anchorIndex, render, now, settings);
    assert.ok(first.elements.includes(anchorIndex));
    assert.ok(first.elements.length <= settings.max);
    assert.equal(first.elements.length, first.afterStart - first.beforeEnd);

    const beforeChunks = [];
    let beforeEnd = first.beforeEnd;
    while (beforeEnd > 0) {
      const r = slice(beforeEnd, render, now, settings);
      beforeEnd = r.debut;
      beforeChunks.unshift(...r.elements);
    }
    const afterChunks = [];
    let afterStart = first.afterStart;
    while (afterStart < 500) {
      const r = sliceForward(afterStart, 500, render, now, settings);
      afterStart = r.nextStart;
      afterChunks.push(...r.elements);
    }
    const all = [...beforeChunks, ...first.elements, ...afterChunks];
    assert.equal(all.length, 500);
    for (let i = 0; i < 500; i++) {
      assert.equal(all[i], i);
    }
  }

  let slowClock = 0;
  const slow = sliceAroundAnchor(500, 123, (i) => { slowClock += 50; return i; }, () => slowClock, settings);
  assert.ok(slow.elements.includes(123));
  assert.equal(slow.elements.length, settings.min);
});

function createLinkedBox() {
  const children = [];
  let querySelectorCalls = 0;
  let querySelectorAllCalls = 0;
  let siblingSteps = 0;

  function makeNode(kind, mid, extra = {}) {
    const node = {
      nodeType: kind === 'comment' ? 8 : 1,
      className: extra.className || (kind === 'comment' ? '' : kind),
      dataset: mid != null ? { mid: String(mid), ...(extra.dataset || {}) } : { ...(extra.dataset || {}) },
      children: [],
      isConnected: true,
      classList: {
        contains: (c) => node.className.split(/\s+/).includes(c),
        add: (c) => { if (!node.classList.contains(c)) node.className = (node.className + ' ' + c).trim(); },
      },
      matches: (sel) => sel.split(',').some((s) => {
        const trimmed = s.trim();
        if (trimmed === '.msg') return node.classList.contains('msg');
        if (trimmed === '.msg-sys') return node.classList.contains('msg-sys');
        if (trimmed === '.msg.request') return node.classList.contains('msg') && node.classList.contains('request');
        return false;
      }),
      get previousElementSibling() {
        siblingSteps += 1;
        let idx = children.indexOf(node) - 1;
        while (idx >= 0 && children[idx].nodeType !== 1) idx -= 1;
        return idx >= 0 ? children[idx] : null;
      },
      before(...nodes) {
        const idx = children.indexOf(node);
        if (idx >= 0) children.splice(idx, 0, ...nodes);
      },
      after(...nodes) {
        const idx = children.indexOf(node);
        if (idx >= 0) children.splice(idx + 1, 0, ...nodes);
      },
      replaceWith(next) {
        const idx = children.indexOf(node);
        if (idx >= 0) children.splice(idx, 1, next);
      },
      remove() {
        const idx = children.indexOf(node);
        if (idx >= 0) children.splice(idx, 1);
        node.isConnected = false;
      },
    };
    return node;
  }

  const streamWin = {
    scrollTop: 400,
    __stuck: false,
    get scrollHeight() {
      return children.filter((n) => n.nodeType === 1).length * 40;
    },
  };

  const box = {
    children,
    streamWin,
    isConnected: true,
    makeNode,
    resetCounters() { querySelectorCalls = 0; querySelectorAllCalls = 0; siblingSteps = 0; },
    get counts() { return { querySelectorCalls, querySelectorAllCalls, siblingSteps }; },
    get firstChild() { return children[0] || null; },
    get firstElementChild() { return children.find((n) => n.nodeType === 1) || null; },
    get lastElementChild() {
      for (let i = children.length - 1; i >= 0; i--) {
        if (children[i].nodeType === 1) return children[i];
      }
      return null;
    },
    closest(sel) { return sel === '.thread-stream' ? streamWin : null; },
    appendChild(node) {
      if (node && node._fragChildren) {
        children.push(...node._fragChildren);
        node._fragChildren.length = 0;
        return node;
      }
      children.push(node);
      return node;
    },
    insertBefore(node, ref) {
      const idx = ref ? children.indexOf(ref) : -1;
      const list = node && node._fragChildren ? node._fragChildren.splice(0) : [node];
      if (idx >= 0) children.splice(idx, 0, ...list);
      else children.push(...list);
      return node;
    },
    querySelector(sel) {
      querySelectorCalls += 1;
      const m = /data-mid="(\d+)"/.exec(sel);
      if (m) return children.find((n) => n.nodeType === 1 && n.dataset.mid === m[1]) || null;
      if (sel.includes('data-local-id')) return children.find((n) => n.nodeType === 1 && n.dataset.localId !== undefined) || null;
      return null;
    },
    querySelectorAll(sel) {
      querySelectorAllCalls += 1;
      if (sel.includes('data-mid')) return children.filter((n) => n.nodeType === 1 && n.dataset.mid !== undefined);
      return [];
    },
  };
  return box;
}

test('addMessage inserts tail arrivals in O(1) without querySelector scans and handles local-first, out-of-order, and groups', () => {
  const msgsById = createIndexedMessageMap();
  const box = createLinkedBox();
  for (let i = 1; i <= 500; i++) {
    const m = { id: i, thread_id: 1, kind: 'message', content: `m${i}`, author: { agent_type: 'agent', name: 'A' } };
    msgsById.set(i, m);
    const el = box.makeNode('msg message', i);
    el.dataset.renderSig = messageRenderSig(m);
    box.appendChild(el);
  }
  const stream = createMessageStream({
    getMsgsById: () => msgsById,
    rememberMessagePageRefs: () => {},
    hiddenParam: () => '',
    pillDocumentState: () => null,
    pillEl: () => box.makeNode('msg-sys', 0),
    addEvent: () => box.makeNode('msg-sys', 0),
    messageEl: (m) => {
      const el = box.makeNode('msg message', m.id);
      el.dataset.renderSig = messageRenderSig(m);
      return el;
    },
    renderMermaid: () => {},
  });

  box.resetCounters();
  const m501 = { id: 501, thread_id: 1, kind: 'message', content: 'tail-1', author: { agent_type: 'agent', name: 'A' } };
  msgsById.set(501, m501);
  stream.addMessage(box, m501);
  assert.equal(box.counts.querySelectorCalls, 0);
  assert.equal(box.counts.querySelectorAllCalls, 0);
  assert.equal(box.counts.siblingSteps, 0);
  assert.equal(box.lastElementChild.dataset.mid, '501');

  const localEl = box.makeNode('msg message msg-local', null, { dataset: { localId: 'local-1' } });
  box.appendChild(localEl);
  box.resetCounters();
  const m502 = { id: 502, thread_id: 1, kind: 'message', content: 'tail-2', author: { agent_type: 'agent', name: 'A' } };
  msgsById.set(502, m502);
  stream.addMessage(box, m502);
  assert.equal(box.counts.querySelectorCalls, 0);
  assert.equal(box.counts.querySelectorAllCalls, 0);
  assert.equal(box.counts.siblingSteps, 1);
  assert.equal(box.children[box.children.length - 2].dataset.mid, '502');
  assert.equal(box.children[box.children.length - 1].dataset.localId, 'local-1');

  box.children.splice(497, 1);
  box.resetCounters();
  const m498 = { id: 498, thread_id: 1, kind: 'message', content: 'gap-498', author: { agent_type: 'agent', name: 'A' } };
  msgsById.set(498, m498);
  stream.addMessage(box, m498);
  assert.equal(box.counts.querySelectorAllCalls, 0);
  assert.ok(box.counts.siblingSteps <= 6);
  assert.equal(box.children[497].dataset.mid, '498');
  assert.equal(box.children[498].dataset.mid, '499');

  const groupedEl = box.makeNode('msg message', 503, { dataset: { groupe: '503,504,505' } });
  box.appendChild(groupedEl);
  assert.equal(maxElementMessageId('503', '503,504,505'), 505);
  assert.equal(tailMaxMessageId(box), 505);
});

test('loadMessages with anchor on 10 pages mounts bounded window around anchor immediately and drains remaining slices cleanly', async () => {
  const prevLang = currentAppLanguage();
  const dom = installFakeDom({
    fetchHandler: async (url) => {
      const m = /before=(\d+)/.exec(String(url));
      const before = Number(m[1]);
      const start = Math.max(1, before - 50);
      const items = [];
      for (let id = start; id < before; id++) {
        items.push({
          id,
          thread_id: 88,
          kind: 'message',
          content: `msg-${id}`,
          created_at: '2026-12-26T10:00:00Z',
          author: { agent_type: 'agent', name: `Agent-${id % 2}` },
        });
      }
      const body = { items, has_more: start > 1 };
      return {
        ok: true,
        status: 200,
        headers: new Headers(),
        json: async () => body,
        text: async () => JSON.stringify(body),
      };
    },
  });

  const savedRaf = globalThis.requestAnimationFrame;
  const savedSetTimeout = globalThis.setTimeout;
  const savedCreateFrag = globalThis.document.createDocumentFragment;
  const savedCreateComment = globalThis.document.createComment;
  const queued = [];
  const box = createLinkedBox();
  globalThis.requestAnimationFrame = (cb) => { queued.push(cb); return queued.length; };
  globalThis.setTimeout = (cb) => { queued.push(cb); return queued.length; };
  globalThis.document.createDocumentFragment = () => {
    const frag = {
      _fragChildren: [],
      appendChild(n) { frag._fragChildren.push(n); return n; },
      append(...ns) { frag._fragChildren.push(...ns); },
    };
    return frag;
  };
  globalThis.document.createComment = () => box.makeNode('comment', null);

  try {
    const msgsById = createIndexedMessageMap();
    const stream = createMessageStream({
      getMsgsById: () => msgsById,
      rememberMessagePageRefs: () => {},
      hiddenParam: () => '',
      pillDocumentState: () => null,
      pillEl: () => box.makeNode('msg-sys', 0),
      addEvent: () => box.makeNode('msg-sys', 0),
      messageEl: (msg) => box.makeNode('msg message', msg.id),
      renderMermaid: () => {},
    });

    const anchorId = 45;
    const found = await stream.loadMessages({ id: 88, last_message_id: 500 }, box, null, anchorId);
    assert.equal(found, true);

    const initialElements = box.children.filter((n) => n.nodeType === 1);
    assert.ok(initialElements.length <= SLICE.max, `expected <= ${SLICE.max} initial mounted elements, got ${initialElements.length}`);
    assert.ok(initialElements.some((n) => n.dataset.mid === String(anchorId)), 'anchor element must be mounted synchronously');

    const initialTop = box.streamWin.scrollTop;
    let guard = 0;
    while (queued.length && guard < 1000) {
      guard += 1;
      const fn = queued.shift();
      fn();
    }
    assert.equal(queued.length, 0);

    const finalElements = box.children.filter((n) => n.nodeType === 1);
    const remainingComments = box.children.filter((n) => n.nodeType === 8);
    assert.equal(remainingComments.length, 0);
    assert.equal(finalElements.length, 500);
    for (let i = 0; i < 500; i++) {
      assert.equal(Number(finalElements[i].dataset.mid), i + 1);
    }
    assert.ok(box.streamWin.scrollTop > initialTop, 'scrollTop must compensate height added above anchor');
  } finally {
    globalThis.requestAnimationFrame = savedRaf;
    globalThis.setTimeout = savedSetTimeout;
    globalThis.document.createDocumentFragment = savedCreateFrag;
    globalThis.document.createComment = savedCreateComment;
    setAppLanguage(prevLang);
    dom.restore();
  }
});
