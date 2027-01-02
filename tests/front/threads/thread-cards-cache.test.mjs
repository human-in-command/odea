import test from 'node:test';
import assert from 'node:assert/strict';

import { shownSections } from '../../../web/js/threads/thread-list-gestures-pure.ts';

function withBrowserStorage(run) {
  return async () => {
    const saved = {
      localStorage: Object.getOwnPropertyDescriptor(globalThis, 'localStorage'),
      window: Object.getOwnPropertyDescriptor(globalThis, 'window'),
      document: Object.getOwnPropertyDescriptor(globalThis, 'document'),
      addEventListener: Object.getOwnPropertyDescriptor(globalThis, 'addEventListener'),
      removeEventListener: Object.getOwnPropertyDescriptor(globalThis, 'removeEventListener'),
    };
    const rawStore = new Map();
    const getCounts = new Map();
    const listeners = new Map();
    const storage = {
      getItem(key) {
        getCounts.set(key, (getCounts.get(key) || 0) + 1);
        return rawStore.has(key) ? rawStore.get(key) : null;
      },
      setItem(key, value) {
        rawStore.set(key, String(value));
      },
      removeItem(key) {
        rawStore.delete(key);
      },
    };
    const fakeWindow = {
      addEventListener(type, fn) {
        const list = listeners.get(type) || [];
        list.push(fn);
        listeners.set(type, list);
      },
      removeEventListener(type, fn) {
        const list = listeners.get(type) || [];
        const idx = list.indexOf(fn);
        if (idx >= 0) list.splice(idx, 1);
      },
      dispatchStorage(key) {
        for (const fn of listeners.get('storage') || []) fn({ key });
      },
    };
    globalThis.localStorage = storage;
    globalThis.window = fakeWindow;
    globalThis.document = {
      hidden: false,
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener: () => {},
      removeEventListener: () => {},
      documentElement: { dataset: {} },
    };
    globalThis.addEventListener = fakeWindow.addEventListener;
    globalThis.removeEventListener = fakeWindow.removeEventListener;
    try {
      const cards = await import('../../../web/js/threads/thread-cards.ts');
      await run({ cards, rawStore, getCounts, fakeWindow });
    } finally {
      for (const [key, desc] of Object.entries(saved)) {
        if (desc) Object.defineProperty(globalThis, key, desc);
        else delete globalThis[key];
      }
    }
  };
}

test('thread-cards caches odea.vu and odea.sections.* with local write and cross-tab storage invalidation', withBrowserStorage(({ cards, rawStore, getCounts, fakeWindow }) => {
  rawStore.set('odea.vu', JSON.stringify({ 10: 50 }));
  rawStore.set('odea.sections.fils', JSON.stringify({ agents: false }));

  assert.equal(cards.unreadThread(10, { last_visible_message_id: 50 }), false);
  assert.equal(cards.unreadThread(10, { last_visible_message_id: 51 }), true);
  assert.equal(getCounts.get('odea.vu'), 1);

  cards.markSeen(10, 51);
  assert.equal(cards.unreadThread(10, { last_visible_message_id: 51 }), false);
  assert.equal(JSON.parse(rawStore.get('odea.vu'))['10'], 51);
  assert.equal(getCounts.get('odea.vu'), 1);

  rawStore.set('odea.vu', JSON.stringify({ 10: 60 }));
  fakeWindow.dispatchStorage('odea.vu');
  assert.equal(cards.unreadThread(10, { last_visible_message_id: 60 }), false);
  assert.equal(getCounts.get('odea.vu'), 2);

  const sec = { key: 'agents', foldedByDefault: true };
  assert.equal(cards.foldedSection(sec, 'fils'), false);
  assert.equal(cards.foldedSection(sec, 'fils'), false);
  assert.equal(getCounts.get('odea.sections.fils'), 1);

  cards.saveFold('fils', 'agents', true);
  assert.equal(cards.foldedSection(sec, 'fils'), true);
  assert.equal(getCounts.get('odea.sections.fils'), 1);

  rawStore.set('odea.sections.fils', JSON.stringify({ agents: false }));
  fakeWindow.dispatchStorage('odea.sections.fils');
  assert.equal(cards.foldedSection(sec, 'fils'), false);
  assert.equal(getCounts.get('odea.sections.fils'), 2);

  rawStore.clear();
  fakeWindow.dispatchStorage(null);
  assert.equal(cards.unreadThread(10, { last_visible_message_id: 1 }), true);
  assert.equal(cards.foldedSection(sec, 'fils'), true);
}));

test('synthetic 500-thread list with 2000 odea.vu keys reads localStorage at most once across refreshes', withBrowserStorage(({ cards, rawStore, getCounts }) => {
  const seen = {};
  for (let i = 1; i <= 2000; i++) seen[String(i)] = 1000 + i;
  rawStore.set('odea.vu', JSON.stringify(seen));
  rawStore.set('odea.sections.fils', JSON.stringify({ miens: false, agents: true }));

  const nowMs = Date.parse('2026-10-08T16:00:00Z');
  const recent = new Date(nowMs - 60_000).toISOString();
  const threads = Array.from({ length: 500 }, (_, i) => ({
    id: i + 1,
    state: 'open',
    subject: `Thread ${i + 1}`,
    last_activity_at: recent,
    last_visible_message_id: i % 5 === 0 ? 1000 + i + 2 : 1000 + i + 1,
    participants: [{ handle: `agent-${i % 7}@host` }],
  }));

  let nameOfCalls = 0;
  for (let pass = 0; pass < 2; pass++) {
    const unreadById = new Map();
    const isUnread = (t) => {
      const hit = unreadById.get(t.id);
      if (hit !== undefined) return hit;
      const val = cards.unreadThread(t.id, t);
      unreadById.set(t.id, val);
      return val;
    };
    const sections = shownSections(threads, {
      search: 'thread',
      nowMs,
      nameOf: () => { nameOfCalls += 1; return []; },
      takesPart: (t) => t.id % 2 === 0,
      isUnread,
      folded: (s) => cards.foldedSection(s, 'fils'),
      filtered: true,
    });
    assert.ok(sections.length > 0);
    for (const s of sections) {
      assert.equal(s.folded, false);
      for (const t of s.items) isUnread(t);
    }
  }

  assert.equal(nameOfCalls, 0);
  assert.ok((getCounts.get('odea.vu') || 0) <= 1, `expected <= 1 odea.vu read, got ${getCounts.get('odea.vu')}`);
  assert.ok((getCounts.get('odea.sections.fils') || 0) <= 1, `expected <= 1 odea.sections.fils read, got ${getCounts.get('odea.sections.fils')}`);
}));
