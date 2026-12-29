import test from 'node:test';
import assert from 'node:assert/strict';
import { installFakeDom } from './fake-dom.mjs';

test('buildWorkDom mounts .trv-pin-b in standalone header and embedded bar', async () => {
  const restore = installFakeDom(async () => ({ status: 200, body: {} }));
  try {
    const { createWorkState, buildWorkDom } = await import('../../../web/js/decks/decks-screen-work.ts');
    const el = (cls) => {
      const n = document.createElement('div');
      n.className = cls;
      return n;
    };
    const topControls = () => ({
      backB: el('trv-retour'),
      onTitle: el('trv-overtitle'),
      title: el('trv-title'),
      sizeBar: el('trv-size-bar'),
      bDiff: el('trv-diff-btn'),
      docActions: el('trv-gdoc'),
      corner: el('trv-menu-corner'),
    });

    const hostStandalone = el('host');
    const domStandalone = buildWorkDom(hostStandalone, createWorkState(), false, null, topControls(), { onTogglePin: () => {} });
    const top = hostStandalone.children.find((c) => c.className === 'trv-top');
    assert.ok(top && top.children.includes(domStandalone.pinB), 'pinB is mounted in standalone .trv-top');

    const hostEmbedded = el('host');
    const bar = el('breadcrumb-tools');
    const domEmbedded = buildWorkDom(hostEmbedded, createWorkState(), true, bar, topControls(), { onTogglePin: () => {} });
    assert.ok(bar.children.includes(domEmbedded.pinB), 'pinB is mounted in embedded bar');
  } finally {
    restore();
  }
});

test('drawActions shows .trv-pin-b only when thread is open and deck non-archived; togglePin waits for server', async () => {
  let resolvePost;
  const posts = [];
  const restore = installFakeDom(async (url, opts) => {
    if (opts && opts.method === 'POST') {
      posts.push({ url, opts });
      return new Promise((resolve) => { resolvePost = resolve; });
    }
    return { status: 200, body: {} };
  });
  try {
    const { createDeckActions } = await import('../../../web/js/decks/decks-screen-actions.ts');
    const state = {
      doc: { id: 5, nature: 'decide', title: 'Deck', archived_at: null, pinned_at: null, pinned_by: null },
      blocks: [],
      busy: false,
      sending: new Set(),
      unmounted: false,
      menu: false,
      mode: 'bureau',
      human: null,
      next: null,
    };
    const local = { threadState: 'open', actionsSig: '', tracking: 0, upToTargeted: 0 };
    const pinB = document.createElement('button');
    pinB.hidden = true;
    const lineState = document.createElement('div');
    lineState.hidden = true;
    const actions = createDeckActions({
      tid: 42,
      docId: 5,
      state,
      back: () => {},
      read: async () => true,
      words: () => ({ Nom: 'Deck', ce: 'this deck' }),
      lineState,
      setBanner: () => {},
      signalDoc: () => {},
      draw: () => {},
      drawMenu: () => {},
      local,
      brs: { read: () => '', keep: () => {}, readDocument: () => '', keepDocument: () => {} },
      sendRemark: async () => {},
      box: document.createElement('div'),
      canWrite: () => true,
      pinB,
      docActions: document.createElement('div'),
    });

    actions.drawActions();
    assert.equal(pinB.hidden, false, 'visible when thread is open and deck is not archived');
    assert.equal(pinB.classList.contains('on'), false);
    assert.equal(pinB.getAttribute('aria-pressed'), 'false');

    const pending = actions.togglePin();
    assert.equal(posts.length, 1);
    assert.equal(posts[0].url, '/api/v3/ui/threads/42/decks/5/pin');
    assert.equal(state.doc.pinned_at, null, 'no optimistic pinned_at before server response');
    assert.equal(pinB.classList.contains('on'), false, 'no optimistic .on class before server response');

    resolvePost({ status: 200, body: { id: 5, pinned_at: '2026-12-29T00:00:00Z', pinned_by: 'louis@sentinel' } });
    await pending;
    assert.equal(state.doc.pinned_at, '2026-12-29T00:00:00Z');
    assert.equal(pinB.classList.contains('on'), true);
    assert.equal(pinB.getAttribute('aria-pressed'), 'true');

    local.threadState = 'closed';
    actions.drawActions();
    assert.equal(pinB.hidden, true, 'hidden when thread is closed');

    local.threadState = 'open';
    state.doc = { ...state.doc, archived_at: '2026-12-29T00:05:00Z' };
    actions.drawActions();
    assert.equal(pinB.hidden, true, 'hidden when deck is archived');
  } finally {
    restore();
  }
});
