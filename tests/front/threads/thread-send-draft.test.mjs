// Sending a written message from an open thread (web/js/threads/thread-send.js, #2108):
// the composer's warning is refreshed with `refresh()` (the old `maj()` no longer exists
// since #2037), and the draft is cleared only once the local message is on screen.
// Fake DOM (network-test-helpers.mjs), real composer and send modules, network stubbed.
//
// COMMAND (from the repository root):
//   TZ=UTC node --test tests/front/threads/thread-send-draft.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { installFakeDom } from '../network/network-test-helpers.mjs';

const MESSAGE = {
  id: 901,
  thread_id: 7,
  kind: 'message',
  content: 'bonjour',
  author: { agent_type: 'human', handle: 'moi@odea', name: 'moi' },
  created_at: '2026-12-23T10:00:00Z',
};

installFakeDom({
  fetchHandler: async () => {
    const body = { message: MESSAGE };
    return { ok: true, status: 201, headers: new Headers(), json: async () => body, text: async () => JSON.stringify(body) };
  },
});

// The fake DOM has no `isConnected`: a node counts as connected when its root is the document.
Object.defineProperty(globalThis.Node.prototype, 'isConnected', {
  configurable: true,
  get() {
    let cur = this;
    while (cur.parentNode) cur = cur.parentNode;
    return cur === globalThis.document.documentElement;
  },
});

const { postFromComposer } = await import('../../../web/js/threads/thread-send.js');
const { lengthWarning } = await import('../../../web/js/composer/composer.js');

/**
 * A thread sheet open on screen, with its writing area holding `typed`.
 * `clears` records the message count of the stream at each time the draft is emptied.
 */
function openThread(typed) {
  const doc = globalThis.document;
  const box = doc.createElement('div');
  doc.body.appendChild(box);
  const stream = doc.createElement('div');
  stream.__stuck = false;
  const ta = doc.createElement('textarea');
  let draft = typed;
  const clears = [];
  Object.defineProperty(ta, 'value', {
    configurable: true,
    get: () => draft,
    set: (v) => {
      if (v === '') clears.push(box.childNodes.filter((n) => n.nodeType === 1).length);
      draft = v;
    },
  });
  const warning = lengthWarning(ta);
  const status = doc.createElement('div');
  const target = { value: '' };
  const thread = { id: 7, box, stream };
  const ctx = {
    t: { id: 7, participants: [] },
    ta,
    status,
    warning,
    adjust: () => {},
    target,
    getTrackingThread: () => thread,
    goAtBottom: () => {},
    toggleTray: () => {},
  };
  return { ctx, box, ta, clears, warning };
}

test('a written message is posted: the draft is cleared and the warning refreshed, without error', async () => {
  const { ctx, ta, warning } = openThread('bonjour');
  const ok = await postFromComposer(ctx, 'bonjour', { btn: null, keepDraft: false });
  assert.equal(ok, true);
  assert.equal(ta.value, '');
  assert.equal(warning.textContent, '');
});

test('the draft is cleared only once the local message is shown in the stream', async () => {
  const { ctx, clears } = openThread('bonjour');
  await postFromComposer(ctx, 'bonjour', { btn: null, keepDraft: false });
  assert.ok(clears.length >= 1, 'the draft was cleared');
  for (const shown of clears) {
    assert.equal(shown, 1, 'the local message was already in the stream when the draft was cleared');
  }
});

test('a shortcut (keepDraft) leaves the writing area untouched', async () => {
  const { ctx, ta, clears } = openThread('brouillon en cours');
  await postFromComposer(ctx, 'Où ça en est ?', { btn: null, keepDraft: true });
  assert.equal(ta.value, 'brouillon en cours');
  assert.deepEqual(clears, []);
});
