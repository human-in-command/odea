import test from 'node:test';
import assert from 'node:assert/strict';
import { installFakeDom } from '../network/network-test-helpers.mjs';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

const MESSAGE = {
  id: 901,
  thread_id: 7,
  kind: 'message',
  content: 'bonjour',
  author: { agent_type: 'human', handle: 'moi@odea', name: 'moi' },
  created_at: '2026-12-23T10:00:00Z',
};

const fetchHandler = async () => {
  const body = { message: MESSAGE };
  return { ok: true, status: 201, headers: new Headers(), json: async () => body, text: async () => JSON.stringify(body) };
};

async function withDraftDom(fn) {
  const dom = installFakeDom({ fetchHandler });
  Object.defineProperty(globalThis.Node.prototype, 'isConnected', {
    configurable: true,
    get() {
      let cur = this;
      while (cur.parentNode) cur = cur.parentNode;
      return cur === globalThis.document.documentElement;
    },
  });
  try {
    const { postFromComposer } = await import('../../../web/js/threads/thread-send.ts');
    const { lengthWarning } = await import('../../../web/js/composer/composer.ts');
    await fn({ postFromComposer, lengthWarning });
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
}

function openThread(typed, lengthWarning) {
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
  doc.body.appendChild(ta);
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
  await withDraftDom(async ({ postFromComposer, lengthWarning }) => {
    const { ctx, ta, warning } = openThread('bonjour', lengthWarning);
    const ok = await postFromComposer(ctx, 'bonjour', { btn: null, keepDraft: false });
    assert.equal(ok, true);
    assert.equal(ta.value, '');
    assert.equal(warning.textContent, '');
  });
});

test('the draft is cleared only once the local message is shown in the stream', async () => {
  await withDraftDom(async ({ postFromComposer, lengthWarning }) => {
    const { ctx, clears } = openThread('bonjour', lengthWarning);
    await postFromComposer(ctx, 'bonjour', { btn: null, keepDraft: false });
    assert.ok(clears.length >= 1, 'the draft was cleared');
    for (const shown of clears) {
      assert.equal(shown, 1, 'the local message was already in the stream when the draft was cleared');
    }
  });
});

test('a shortcut (keepDraft) leaves the writing area untouched', async () => {
  await withDraftDom(async ({ postFromComposer, lengthWarning }) => {
    const { ctx, ta, clears } = openThread('brouillon en cours', lengthWarning);
    await postFromComposer(ctx, 'Où ça en est ?', { btn: null, keepDraft: true });
    assert.equal(ta.value, 'brouillon en cours');
    assert.deepEqual(clears, []);
  });
});
