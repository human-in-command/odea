import test, { afterEach } from 'node:test';
import assert from 'node:assert/strict';

import { installFakeDom } from './fake-dom.mjs';

const el = (tag = 'div') => globalThis.document.createElement(tag);
const nothing = () => {};
const block = (id) => ({ id, type: 'text', content: `Panel ${id}`, version: 1, remarks: [] });

async function screen(server = {}) {
  const calls = [];
  const deck = { round: 1, state: 'ready', view: null, newer: false, ...server };
  const restore = installFakeDom(async (url, opts) => {
    const at = new URL(url, 'http://localhost');
    const method = opts.method || 'GET';
    calls.push({ method, path: at.pathname, round: at.searchParams.get('round') });
    if (method === 'GET' && at.pathname.endsWith('/remarks')) return { body: { items: [] } };
    if (method === 'GET') {
      const current = !at.searchParams.has('round');
      return { body: { id: 5, round: deck.round, state: deck.state, blocks: [block(1), block(2)], version_view: current ? deck.view : null } };
    }
    if (at.pathname.endsWith('/documents/file')) return { body: deck.newer ? { newer: [5] } : {} };
    return { body: {} };
  });
  const { createWorkState } = await import('../../../web/js/decks/decks-screen-work.ts');
  const { createDeckRead } = await import('../../../web/js/decks/decks-screen-read.ts');
  const state = createWorkState();
  const visits = [];
  const local = { threadState: 'open', actionsSig: '', tracking: 0, upToTargeted: 0 };
  const { read } = createDeckRead({
    state, local, tid: 42, docId: 5, backLine: el(), draw: nothing, right: el(), sheet: el(), mSom: el(), help: el(),
    SHORTCUTS: { trancher: () => [], lire: () => [] }, onDocument: null, visitLine: el(), hostName: el(), lineState: el(),
    drawRoundTabs: nothing, drawActions: nothing, drawAnswer: nothing, readOnlyReasonFor: () => '', docBanner: el(),
    reopenThread: nothing, archiveAction: nothing, listAction: nothing, detachAction: nothing,
    announceVisit: async () => { visits.push(state.doc.round); },
  });
  const settle = () => new Promise((done) => { setImmediate(done); });
  return { state, local, deck, calls, visits, read, restore, settle };
}

const shown = (s) => s.state.blocks.map((b) => b.id);
const last = (s, end) => s.calls.filter((c) => c.path.endsWith(end)).at(-1);

afterEach(async () => { const { setAppLanguage } = await import('../../../web/js/i18n/i18n-pure.ts'); setAppLanguage('fr'); });

test('the version on screen stays when the next one arrives, and the reader is shown the way to it', async () => {
  const s = await screen();
  try {
    await s.read();
    s.deck.round = 2;
    await s.read();
    await s.read();
    assert.equal(s.state.heldRound, 1);
    assert.equal(s.state.doc.round, 1);
    assert.equal(last(s, '/decks/5').round, '1');
    assert.equal(s.state.latestRound, 2);
    assert.deepEqual(s.visits, [1]);
  } finally { s.restore(); }
});

test('"See it" lets the held version go and visits the one it shows, hiding what did not change', async () => {
  const s = await screen();
  try {
    const { createDeckReview } = await import('../../../web/js/decks/decks-screen-review.ts');
    const tabs = el();
    const { drawRoundTabs } = createDeckReview({
      state: s.state, roundTabsEl: tabs, read: s.read, local: s.local, tid: 42, thread: null, onThread: null,
      lineState: el(), setBanner: nothing, drawActions: nothing, draw: nothing, actionError: nothing,
    });
    await s.read();
    s.deck.round = 2;
    s.deck.view = { since: 1, hidden: [1], removed: [] };
    await s.read();
    assert.deepEqual(shown(s), [1, 2]);
    drawRoundTabs();
    const see = tabs.children.filter((c) => c.tagName === 'BUTTON').at(-1);
    see.listeners.click[0]();
    await s.settle();
    await s.settle();
    assert.equal(s.state.doc.round, 2);
    assert.deepEqual(shown(s), [2]);
    assert.deepEqual(s.visits, [1, 2]);
  } finally { s.restore(); }
});

test('back from a previous version returns to the current one, which is not held back', async () => {
  const s = await screen({ round: 2 });
  try {
    const { createDeckReview } = await import('../../../web/js/decks/decks-screen-review.ts');
    const tabs = el();
    const { drawRoundTabs } = createDeckReview({
      state: s.state, roundTabsEl: tabs, read: s.read, local: s.local, tid: 42, thread: null, onThread: null,
      lineState: el(), setBanner: nothing, drawActions: nothing, draw: nothing, actionError: nothing,
    });
    const press = async () => {
      drawRoundTabs();
      tabs.children.filter((c) => c.tagName === 'BUTTON').at(-1).listeners.click[0]();
      await s.settle();
      await s.settle();
    };
    await s.read();
    await press();
    assert.equal(s.state.selectedRound, 1);
    await press();
    assert.equal(s.state.heldRound, null);
    assert.equal(s.state.doc.round, 2);
    assert.equal(last(s, '/decks/5').round, null);
  } finally { s.restore(); }
});

async function actions(s) {
  const { createDeckActions } = await import('../../../web/js/decks/decks-screen-actions.ts');
  return createDeckActions({
    tid: 42, docId: 5, state: s.state, back: nothing, read: s.read, words: () => ({}), lineState: el(), setBanner: nothing,
    signalDoc: nothing, draw: nothing, drawMenu: nothing, local: s.local,
    brs: { has: () => false, read: () => '', keep: nothing, readDocument: () => '', keepDocument: nothing },
    sendRemark: async () => ({}), box: el(), canWrite: () => true, pinB: el('button'), docActions: el(),
  });
}

test('filing names the version on screen, and goes to the newer one, from a previous version too', async () => {
  const s = await screen({ round: 2 });
  try {
    const { listAction } = await actions(s);
    s.state.selectedRound = 1;
    await s.read();
    s.deck.newer = true;
    assert.equal(await listAction('file'), false);
    await s.settle();
    await s.settle();
    assert.equal(last(s, '/documents/file').round, '1');
    assert.equal(s.state.selectedRound, null);
    assert.equal(s.state.doc.round, 2);
  } finally { s.restore(); }
});

test('a verdict, a remark, an archive and the answer name the version on screen', async () => {
  const s = await screen();
  try {
    const { createDeckDecide } = await import('../../../web/js/decks/decks-screen-decide.ts');
    const { createRemarkSend } = await import('../../../web/js/decks/decks-remark-send.ts');
    await s.read();
    s.deck.round = 2;
    await s.read();
    const find = (id) => s.state.blocks.find((b) => b.id === id) || null;
    const { decide, decideMany } = createDeckDecide({
      signal: el(), setCurrent: nothing, panelOf: (id) => id, draw: nothing, state: s.state, center: el(), ids: () => [1, 2],
      stack: el(), block: find, canWrite: () => true, syncLiveDrafts: nothing, tid: 42, docId: 5, words: () => ({}), read: s.read,
    });
    await decide(1, 'kept', false);
    assert.equal(last(s, '/blocks/1/status').round, '1');
    await decideMany([2], 'kept');
    assert.equal(last(s, '/verdicts').round, '1');
    const { envoyerRemarque } = createRemarkSend({ state: s.state, tid: 42, docId: 5, block: find, read: s.read, words: () => ({}) });
    await envoyerRemarque(1, null, 'Rework');
    assert.equal(s.calls.filter((c) => c.method === 'POST' && c.path.endsWith('/remarks')).at(-1).round, '1');
    const { archiveAction, exitPast } = await actions(s);
    await archiveAction('archive');
    assert.equal(s.calls.filter((c) => c.method === 'POST').at(-1).round, '1');
    await exitPast();
    assert.equal(last(s, '/feedback').round, '1');

    const { createDeckRemarks } = await import('../../../web/js/decks/decks-screen-remarks.ts');
    const composition = el();
    s.state.target = null;
    const { drawRemarks } = createDeckRemarks({
      state: s.state, sheet: el(), openSheet: nothing, headRem: el(), listRem: el(), composition, right: el(), block: find,
      canWrite: () => true, words: () => ({}), blockLink: el, passageQuote: () => null, readingNote: () => '', blockChip: el,
      pendingPassage: () => null, brs: { has: () => false, read: () => '', keep: nothing, readDocument: () => '', keepDocument: nothing },
      docId: 5, draw: nothing, tid: 42, read: s.read, sendRemark: async () => ({}), showRefusal: nothing,
    });
    drawRemarks();
    const all = (node) => [node, ...node.children.flatMap(all)];
    all(composition).find((n) => n.tagName === 'TEXTAREA').value = 'Again';
    const sent = s.calls.length;
    all(composition).find((n) => n.tagName === 'BUTTON').listeners.click[0]();
    await s.settle();
    assert.equal(s.calls.slice(sent).find((c) => c.path.endsWith('/remarks') && c.method === 'POST').round, '1');

    const { createDeckKeys } = await import('../../../web/js/decks/decks-screen-keys.ts');
    const { announceVisit } = createDeckKeys({ state: s.state, tid: 42, docId: 5, signalDoc: nothing, drawActions: nothing, visitLine: el() });
    await announceVisit();
    assert.equal(last(s, '/visit').round, '1');
  } finally { s.restore(); }
});

test('a version without a question is offered to read, with no count and nothing to decide', async () => {
  const { chooseLanguage } = await import('../../../web/js/i18n/i18n.ts');
  const restore = installFakeDom(async () => ({ body: {} }));
  try {
    const { ptAssemblages } = await import('../../../web/js/for-you/for-you-ops.ts');
    await chooseLanguage('en');
    const text = (node) => `${node._textContent || ''} ${node.children.map(text).join(' ')}`;
    const read = text(ptAssemblages([{ id: 5, thread_id: 42, title: 'Notes', blocks: 3 }]));
    assert.match(read, /to read/);
    assert.doesNotMatch(read, /to decide|0 panels|\bReview\b(?! deck)/);
  } finally {
    await chooseLanguage('fr');
    restore();
  }
});
