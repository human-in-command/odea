// Unit and DOM behavior tests for read-only deck/document UX:
// - Explicit read-only cause and localized reason (FR/EN)
// - Closed/archived thread banner state and reopen endpoint
// - Block comment bubble disabled vs read-only modal behavior (zero dead clicks)
// - Verdict button tooltip in writable vs read-only mode
// - Document vs review deck bottom bar wording (read-kind vs decide-kind)
// - Real DOM wiring in decks-screen-{read,review,card,block-modal}.js and documents-screen.js
//
// COMMAND (from the repository root):
//   LANG=en_US.UTF-8 node --test tests/front/decks/decks-readonly-ux.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';

import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';
import {
  threadReopenPath,
  isReadOnlyKind,
  readOnlyCause,
  readOnlyReason,
  threadBannerState,
  blockCommentButtonState,
  verdictButtonTitle,
} from '../../../web/js/decks/decks-pure.js';
import { answerLabels } from '../../../web/js/decks/decks-answer-pure.js';
import { installFakeDom } from './fake-dom.mjs';

function withLang(lang, fn) {
  setAppLanguage(lang);
  try {
    fn();
  } finally {
    setAppLanguage('en');
  }
}

test('readOnlyCause and readOnlyReason cover all five read-only causes in FR and EN', () => {
  assert.equal(readOnlyCause({ threadState: 'open', doc: { nature: 'decide' } }), null);
  assert.equal(readOnlyReason({ threadState: 'open', doc: { nature: 'decide' } }), '');

  assert.equal(readOnlyCause({ threadState: 'closed' }), 'thread_closed');
  assert.equal(readOnlyCause({ threadState: 'archived' }), 'thread_archived');
  assert.equal(readOnlyCause({ threadState: 'open', doc: { archived_at: '2026-12-01T10:00:00Z' } }), 'doc_archived');
  assert.equal(readOnlyCause({ threadState: 'open', isPastRound: true }), 'past_version');
  assert.equal(readOnlyCause({ threadState: 'open', block: { archived: true } }), 'block_archived');

  // Thread state takes precedence over doc/block archive and past version.
  assert.equal(
    readOnlyCause({
      threadState: 'archived',
      doc: { archived_at: '2026-12-01T10:00:00Z' },
      isPastRound: true,
      block: { archived: true },
    }),
    'thread_archived',
  );

  withLang('fr', () => {
    assert.equal(readOnlyReason({ threadState: 'closed' }), 'Fil fermé — lecture seule.');
    assert.equal(readOnlyReason({ threadState: 'archived' }), 'Fil archivé — lecture seule.');
    assert.match(readOnlyReason({ threadState: 'open', doc: { nature: 'read', archived_at: '2026-12-01T10:00:00Z' } }), /Document archivé/);
    assert.match(readOnlyReason({ threadState: 'open', doc: { nature: 'decide', archived_at: '2026-12-01T10:00:00Z' } }), /Assemblage archivé/);
    assert.equal(readOnlyReason({ threadState: 'open', isPastRound: true, selectedRound: 2 }), 'Consultation de la version 2 (lecture seule)');
    assert.equal(readOnlyReason({ threadState: 'open', isPastRound: true }), 'Ancienne version — lecture seule.');
    assert.match(readOnlyReason({ threadState: 'open', block: { archived: true } }), /Bloc archivé/);
  });

  withLang('en', () => {
    assert.equal(readOnlyReason({ threadState: 'closed' }), 'Thread closed — read-only.');
    assert.equal(readOnlyReason({ threadState: 'archived' }), 'Thread archived — read-only.');
    assert.match(readOnlyReason({ threadState: 'open', doc: { nature: 'read', archived_at: '2026-12-01T10:00:00Z' } }), /Document archived/);
    assert.match(readOnlyReason({ threadState: 'open', doc: { nature: 'decide', archived_at: '2026-12-01T10:00:00Z' } }), /Review deck archived/);
    assert.equal(readOnlyReason({ threadState: 'open', isPastRound: true, selectedRound: 2 }), 'Viewing version 2 (read-only)');
    assert.equal(readOnlyReason({ threadState: 'open', isPastRound: true }), 'Previous version — read-only.');
    assert.match(readOnlyReason({ threadState: 'open', block: { archived: true } }), /Archived block/);
  });
});

test('threadBannerState and threadReopenPath expose closed reopen action and archived read-only banner', () => {
  assert.equal(threadReopenPath(42), '/api/v3/admin/threads/42/reopen');
  assert.equal(threadBannerState(null), null);
  assert.equal(threadBannerState({ state: 'open' }), null);

  withLang('fr', () => {
    const closed = threadBannerState({ state: 'closed' });
    assert.equal(closed.state, 'closed');
    assert.equal(closed.text, 'Fil fermé — lecture seule.');
    assert.equal(closed.canReopen, true);
    assert.equal(closed.reopenLabel, 'Rouvrir le fil pour commenter');
    assert.equal(closed.reopenShortLabel, 'Rouvrir le fil');

    const archived = threadBannerState({ state: 'archived' });
    assert.equal(archived.state, 'archived');
    assert.equal(archived.text, 'Fil archivé — lecture seule.');
    assert.equal(archived.canReopen, false);
  });

  withLang('en', () => {
    const closed = threadBannerState({ state: 'closed' });
    assert.equal(closed.text, 'Thread closed — read-only.');
    assert.equal(closed.canReopen, true);
    assert.equal(closed.reopenLabel, 'Reopen thread to comment');
    assert.equal(closed.reopenShortLabel, 'Reopen thread');

    const archived = threadBannerState({ state: 'archived' });
    assert.equal(archived.text, 'Thread archived — read-only.');
    assert.equal(archived.canReopen, false);
  });
});

test('blockCommentButtonState prevents dead clicks and misleading tooltips in read-only mode', () => {
  withLang('fr', () => {
    const writable = blockCommentButtonState({ readOnlyReason: '', remarkCount: 0 });
    assert.equal(writable.disabled, false);
    assert.equal(writable.mode, 'write');
    assert.equal(writable.title, 'Écrire sur ce bloc (C)');

    const roEmpty = blockCommentButtonState({ readOnlyReason: 'Fil fermé — lecture seule.', remarkCount: 0 });
    assert.equal(roEmpty.disabled, true);
    assert.equal(roEmpty.mode, 'disabled');
    assert.equal(roEmpty.title, 'Fil fermé — lecture seule.');
    assert.notEqual(roEmpty.title, 'Écrire sur ce bloc (C)');

    const roWithRemarks = blockCommentButtonState({ readOnlyReason: 'Fil fermé — lecture seule.', remarkCount: 3 });
    assert.equal(roWithRemarks.disabled, false);
    assert.equal(roWithRemarks.mode, 'modal_readonly');
    assert.equal(roWithRemarks.title, 'Voir les remarques — Fil fermé — lecture seule.');
  });

  withLang('en', () => {
    const roEmpty = blockCommentButtonState({ readOnlyReason: 'Thread closed — read-only.', remarkCount: 0 });
    assert.equal(roEmpty.disabled, true);
    assert.equal(roEmpty.mode, 'disabled');
    assert.equal(roEmpty.title, 'Thread closed — read-only.');

    const roWithRemarks = blockCommentButtonState({ readOnlyReason: 'Thread closed — read-only.', remarkCount: 1 });
    assert.equal(roWithRemarks.disabled, false);
    assert.equal(roWithRemarks.mode, 'modal_readonly');
    assert.equal(roWithRemarks.title, 'View remarks — Thread closed — read-only.');
  });
});

test('verdictButtonTitle uses readOnlyReason when blocked and shortcut label when writable', () => {
  withLang('fr', () => {
    assert.equal(
      verdictButtonTitle({ choiceLabel: 'Retenu', shortcut: 'R', isActive: false, readOnlyReason: '' }),
      'Retenu (R)',
    );
    assert.equal(
      verdictButtonTitle({ choiceLabel: 'Retenu', shortcut: 'R', isActive: true, readOnlyReason: '' }),
      'Remettre à voir (R)',
    );
    assert.equal(
      verdictButtonTitle({ choiceLabel: 'Retenu', shortcut: 'R', isActive: false, readOnlyReason: 'Fil fermé — lecture seule.' }),
      'Fil fermé — lecture seule.',
    );
  });

  withLang('en', () => {
    assert.equal(
      verdictButtonTitle({ choiceLabel: 'Kept', shortcut: 'R', isActive: false, readOnlyReason: 'Thread closed — read-only.' }),
      'Thread closed — read-only.',
    );
  });
});

test('the remark field speaks of a document for read-kind documents and of a deck otherwise', () => {
  assert.equal(isReadOnlyKind({ nature: 'read' }), true);
  assert.equal(isReadOnlyKind({ kind: 'read' }), true);
  assert.equal(isReadOnlyKind({ nature: 'decide' }), false);
  withLang('fr', () => {
    assert.equal(answerLabels({ nature: 'read' }).placeholder, 'Remarque sur le document…');
    assert.equal(answerLabels({ nature: 'decide' }).placeholder, 'Remarque sur tout l’assemblage…');
  });
  withLang('en', () => {
    assert.equal(answerLabels({ kind: 'read' }).placeholder, 'Remark on the document…');
    assert.equal(answerLabels({ nature: 'decide' }).placeholder, 'Remark on the whole deck…');
  });
});

test('deck and document screens wire reopen banner, read-only footer, and modal notice in DOM', async () => {
  const posts = [];
  const restore = installFakeDom(async (url, opts) => {
    const method = (opts.method || 'GET').toUpperCase();
    if (method === 'POST') {
      posts.push({ url, body: opts.body ? JSON.parse(opts.body) : null });
      return { status: 200, body: { id: 42, state: 'open' } };
    }
    if (url.endsWith('/api/v3/threads/42')) {
      return { status: 200, body: { id: 42, state: 'closed', subject: 'Closed thread', participants: [] } };
    }
    if (url.endsWith('/api/v3/threads/42/documents/9')) {
      return {
        status: 200,
        body: {
          id: 9,
          thread_id: 42,
          title: 'Markdown doc',
          content: 'Body text',
          author: { handle: 'a@b', agent_type: 'agent' },
          created_at: '2026-12-01T10:00:00Z',
        },
      };
    }
    if (url.includes('/remarks')) {
      return { status: 200, body: { items: [] } };
    }
    return { status: 200, body: {} };
  });

  try {
    const { createWorkGuards } = await import('../../../web/js/decks/decks-screen-work.js');
    const { createDeckRead } = await import('../../../web/js/decks/decks-screen-read.js');
    const { createDeckReview } = await import('../../../web/js/decks/decks-screen-review.js');
    const { createDeckAnswer } = await import('../../../web/js/decks/decks-screen-answer.js');
    const { createDeckCard } = await import('../../../web/js/decks/decks-screen-card.js');
    const { createDeckBlockModal } = await import('../../../web/js/decks/decks-screen-block-modal.js');
    const { updateLayerDocument } = await import('../../../web/js/documents/documents-screen.js');
    setAppLanguage('en');

    const blockChoicesList = [
      { key: 'kept', label: 'Kept' },
      { key: 'to_redo', label: 'To redo' },
      { key: 'discarded', label: 'Discarded' },
    ];
    const emptyBlock = { id: 1, type: 'text', content: 'Empty block', status: 'to_review', remarks: [], choices: blockChoicesList };
    const commentedBlock = {
      id: 2,
      type: 'text',
      content: 'Commented block',
      status: 'to_review',
      choices: blockChoicesList,
      remarks: [{ id: 10, body: 'Existing note', author: { handle: 'h@o', agent_type: 'human' } }],
    };
    const state = {
      doc: { id: 5, title: 'Deck', nature: 'decide' },
      blocks: [emptyBlock, commentedBlock],
      mode: 'bureau',
      filter: 'tout',
      remarks: [],
      sending: new Set(),
      notes: new Map(),
      openInputs: new Set(),
      selectedRound: null,
      latestRound: 1,
      allRounds: [],
      human: null,
      modalBlock: null,
      unmounted: false,
    };
    const local = { threadState: 'closed' };
    const guards = createWorkGuards(state, local);
    assert.equal(guards.canWrite(), false);
    assert.equal(guards.readOnlyCauseFor(emptyBlock), 'thread_closed');
    assert.equal(guards.readOnlyReasonFor(emptyBlock), 'Thread closed — read-only.');

    const docBanner = globalThis.document.createElement('div');
    const reviewBarEl = globalThis.document.createElement('div');
    const bModal = globalThis.document.createElement('div');
    const lineState = globalThis.document.createElement('div');
    const hostName = globalThis.document.createElement('div');
    globalThis.document.body.append(hostName);

    let readApi;
    const reviewApi = createDeckReview({
      state,
      roundTabsEl: globalThis.document.createElement('div'),
      isPastRound: guards.isPastRound,
      read: () => {},
      local,
      tid: 42,
      thread: { id: 42, state: 'closed' },
      onThread: () => {},
      lineState,
      setBanner: () => readApi.setBanner(),
      drawActions: () => {},
      draw: () => {},
      actionError: () => {},
    });
    const answerApi = createDeckAnswer({
      state,
      local,
      answerEl: reviewBarEl,
      center: globalThis.document.createElement('main'),
      tid: 42,
      docId: 5,
      brs: { readDocument: () => '', keepDocument: () => {} },
      isPastRound: guards.isPastRound,
      canWrite: guards.canWrite,
      readOnlyReasonFor: guards.readOnlyReasonFor,
      openThread: guards.openThread,
      reopenThread: reviewApi.reopenThread,
      read: () => {},
      archiveAction: () => {},
      listAction: () => {},
      choice: () => [{ key: 'kept', label: 'Kept' }],
      isNatureReading: () => false,
      words: () => ({ Nom: 'Deck' }),
      block: () => null,
      choose: () => {},
      decide: () => {},
      exitPast: () => {},
    });

    readApi = createDeckRead({
      state,
      backLine: globalThis.document.createElement('div'),
      draw: () => {},
      right: globalThis.document.createElement('aside'),
      sheet: globalThis.document.createElement('div'),
      margin: globalThis.document.createElement('aside'),
      mSom: globalThis.document.createElement('nav'),
      help: globalThis.document.createElement('div'),
      SHORTCUTS: { trancher: () => [], read: () => [] },
      stack: globalThis.document.createElement('div'),
      center: globalThis.document.createElement('main'),
      tid: 42,
      docId: 5,
      onDocument: () => {},
      visitLine: globalThis.document.createElement('p'),
      hostName,
      lineState,
      drawRoundTabs: () => {},
      drawActions: () => {},
      drawAnswer: answerApi.drawAnswer,
      readOnlyReasonFor: guards.readOnlyReasonFor,
      docBanner,
      local,
      reopenThread: reviewApi.reopenThread,
      archiveAction: () => {},
      listAction: () => {},
      detachAction: () => {},
    });

    let modalApi;
    const cardApi = createDeckCard({
      sectionBody: () => globalThis.document.createElement('div'),
      renderedText: () => globalThis.document.createElement('div'),
      tid: 42,
      state,
      mediaViewer: () => ({}),
      renders: { take: (_k, fn) => fn() },
      isNatureReading: () => false,
      pill: () => globalThis.document.createElement('span'),
      previousVerdictAndDiff: () => null,
      versionsButton: () => null,
      blockActions: () => null,
      openPassageDiscussion: () => {},
      choose: () => {},
      brs: { has: () => false, read: () => '', keep: () => {} },
      passageQuote: () => null,
      openBlockModal: (id) => modalApi.openBlockModal(id),
      draw: () => {},
      canWrite: guards.canWrite,
      pendingPassage: () => null,
      sendRemark: async () => ({}),
      showRefusal: () => {},
      readOnlyReasonFor: guards.readOnlyReasonFor,
      grid: () => false,
      center: globalThis.document.createElement('main'),
      openSheet: () => {},
      focusInput: () => {},
      decide: () => {},
    });

    modalApi = createDeckBlockModal({
      state,
      stack: globalThis.document.createElement('div'),
      openSheet: () => {},
      actionsM: globalThis.document.createElement('div'),
      selBar: globalThis.document.createElement('div'),
      selQ: globalThis.document.createElement('div'),
      bModal,
      block: (id) => state.blocks.find((b) => b.id === id) || null,
      visible: () => ({ cards: state.blocks, sections: [] }),
      tid: 42,
      blockBody: cardApi.blockBody,
      passageQuote: () => null,
      canWrite: guards.canWrite,
      brs: { has: () => false, read: () => '', keep: () => {} },
      sendRemark: async () => ({}),
      draw: () => {},
      showRefusal: () => {},
      readOnlyReasonFor: guards.readOnlyReasonFor,
      readOnlyCauseFor: guards.readOnlyCauseFor,
      reopenThread: reviewApi.reopenThread,
      decision: cardApi.decision,
      panelOf: (id) => id,
    });

    // Deck read-only banner + footer + card + modal notice.
    readApi.setBanner();
    const bannerBtn = docBanner.querySelector('.doc-thread-ro.doc-thread-closed .trv-reopen-btn');
    assert.ok(bannerBtn);
    assert.equal(bannerBtn.textContent, 'Reopen thread to comment');

    answerApi.drawAnswer();
    assert.equal(reviewBarEl.classList.contains('is-readonly'), true);
    assert.equal(reviewBarEl.querySelector('.trv-review-ro-reason').textContent, 'Thread closed — read-only.');
    assert.ok(reviewBarEl.querySelector('.trv-review-reopen'));

    const decEmpty = cardApi.decision(emptyBlock);
    const keptBtn = decEmpty.querySelector('[data-f="s1-kept"]');
    assert.ok(keptBtn);
    assert.equal(keptBtn.disabled, true);
    assert.equal(keptBtn.title, 'Thread closed — read-only.');
    assert.equal(decEmpty.querySelector('.trv-rq').disabled, true);

    const decCommented = cardApi.decision(commentedBlock);
    const rqCommented = decCommented.querySelector('.trv-rq');
    assert.equal(rqCommented.disabled, false);
    rqCommented.click();
    const modalRo = bModal.querySelector('.trv-bmodal-ro');
    assert.ok(modalRo);
    assert.equal(modalRo.querySelector('span').textContent, 'Thread closed — read-only.');
    assert.ok(modalRo.querySelector('button'));
    const titles = bModal.querySelector('.trv-bmodal-nav').querySelectorAll('button').map((x) => x.getAttribute('title') || x.title);
    assert.deepEqual(titles, ['Previous block (←)', 'Next block (→)', 'Full screen', 'Close (Esc)']);
    modalApi.openBlockModal(1);
    assert.equal(bModal.querySelector('.trv-bmodal-empty').textContent, 'No remarks on this block.');
    modalApi.closeBlockModal(false);

    // Clicking the deck reopen banner triggers POST /api/v3/admin/threads/42/reopen.
    bannerBtn.click();
    await new Promise((r) => setTimeout(r, 0));
    assert.equal(posts.length, 1);
    assert.equal(posts[0].url, '/api/v3/admin/threads/42/reopen');

    // Markdown document layer in documents-screen.js renders the reopen banner too.
    const layout = globalThis.document.createElement('div');
    layout.id = 'threads-layout';
    const threadMain = globalThis.document.createElement('div');
    threadMain.id = 'thread-main';
    layout.appendChild(threadMain);
    globalThis.document.body.appendChild(layout);

    updateLayerDocument({ tid: 42, ref: 'd9' });
    await new Promise((r) => setTimeout(r, 20));
    const docReopenBtn = layout.querySelector('.doc-thread-ro.doc-thread-closed .trv-reopen-btn');
    assert.ok(docReopenBtn);
    docReopenBtn.click();
    await new Promise((r) => setTimeout(r, 0));
    assert.equal(posts.length, 2);
    assert.equal(posts[1].url, '/api/v3/admin/threads/42/reopen');
    updateLayerDocument(null);
  } finally {
    restore();
  }
});
