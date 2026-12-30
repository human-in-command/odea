import assert from 'node:assert/strict';
import test, { afterEach } from 'node:test';
import { blockMenuActions } from '../../../web/js/decks/decks-pure.ts';
import { installFakeDom } from './fake-dom.mjs';

afterEach(async () => { const { setAppLanguage } = await import('../../../web/js/i18n/i18n-pure.ts'); setAppLanguage('fr'); });

test('blockMenuActions computes 0, 1 (full-screen or history), or 2 actions without edit/move', () => {
  assert.deepEqual(blockMenuActions(null), []);
  assert.deepEqual(blockMenuActions({ id: 1, type: 'section', heading: 'Sec', version: 1 }), []);
  assert.deepEqual(blockMenuActions({ id: 2, type: 'text', content: 'Archived', archived: true, version: 1 }), []);
  assert.deepEqual(blockMenuActions({ id: 3, type: 'text', content: 'Panel', version: 1 }), ['full']);
  assert.deepEqual(blockMenuActions({ id: 4, type: 'text', content: 'Child', panel: 3 }), ['full']);
  assert.deepEqual(blockMenuActions({ id: 5, type: 'attachment', attachment: { id: 9 } }), ['full']);
  assert.deepEqual(blockMenuActions({ id: 6, type: 'section', heading: 'Sec v2', version: 2 }), ['history']);
  assert.deepEqual(blockMenuActions({ id: 7, type: 'text', content: 'Archived v3', archived: true, version: 3 }), ['history']);
  assert.deepEqual(blockMenuActions({ id: 8, type: 'card', content: 'Panel v2', version: 2 }), ['full', 'history']);
});

test('createDeckCardHead renders null for 0 actions, direct button for 1 action, and 2-item menu for v2+', async () => {
  const restore = installFakeDom();
  const openedHistory = [];
  const { setAppLanguage } = await import('../../../web/js/i18n/i18n-pure.ts');
  setAppLanguage('en');
  const { createDeckCardHead } = await import('../../../web/js/decks/decks-screen-card-head.ts');
  const { createWorkState } = await import('../../../web/js/decks/decks-screen-work.ts');
  try {
    const state = createWorkState();
    const el = (tag = 'div') => globalThis.document.createElement(tag);
    const head = createDeckCardHead({
      boardCols: () => 1,
      center: el(),
      state,
      words: () => ({ Ce: 'This' }),
      isNatureReading: () => false,
      seg: el(),
      banner: () => null,
      draftBanner: () => null,
      laidOut: () => false,
      card: () => el(),
      renderBlockModal: () => {},
      readOnlyReasonFor: () => null,
      brs: { has: () => false, read: () => '', type: () => {} },
      openBlockModal: () => {},
      focusInput: () => {},
      renderedText: (_id, text, cls) => { const d = el(); d.className = cls; d.textContent = text; return d; },
      draw: () => {},
      openSheet: () => {},
      renders: { take: (_k, fn) => fn() },
      tid: 1,
      content: () => el(),
      propositionDialog: () => {},
      block: () => null,
      openWindow: () => {},
      closeWindow: () => {},
      canWrite: () => true,
      panelOf: (id) => id,
      decide: () => {},
      sendRemark: () => {},
      drawTable: () => el(),
      canCorrect: (b) => b.id === 99,
      correctDialog: () => {},
    });

    const secActions = head.blockActions({ id: 1, type: 'section', heading: 'Intro', version: 1, open_proposals: [] });
    assert.equal(secActions, null);

    const editable = head.blockActions({ id: 99, type: 'text', content: 'Panel', version: 1, open_proposals: [] });
    assert.equal(editable.querySelector('[data-f="edit99"]').textContent, 'Edit');

    const v1Actions = head.blockActions({ id: 10, type: 'text', content: 'Panel 1', version: 1, open_proposals: [] });
    assert.ok(v1Actions);
    assert.equal(v1Actions.querySelector('.trv-menu3'), null);
    const directFull = v1Actions.querySelector('[data-f="x10-full"]');
    assert.ok(directFull && directFull.classList.contains('trv-menu3-direct'));
    assert.equal(directFull.getAttribute('aria-label'), 'Full screen');
    assert.equal(directFull.title, 'Full screen');

    const archV2Actions = head.blockActions({ id: 11, type: 'text', content: 'Old', archived: true, version: 2, open_proposals: [] });
    assert.ok(archV2Actions);
    assert.equal(archV2Actions.querySelector('.trv-menu3'), null);
    const directHist = archV2Actions.querySelector('[data-f="x11-history"]');
    assert.ok(directHist && directHist.classList.contains('trv-menu3-direct'));
    assert.equal(directHist.getAttribute('aria-label'), 'History');

    const v2Actions = head.blockActions({ id: 12, type: 'text', content: 'Panel v2', version: 2, open_proposals: [] });
    assert.ok(v2Actions);
    const trigger = v2Actions.querySelector('[data-f="x12"]');
    const items = v2Actions.querySelectorAll('.trv-menu3-i');
    assert.ok(trigger);
    assert.deepEqual(items.map((el) => el.dataset.f), ['x12-full', 'x12-history']);
    assert.equal(v2Actions.querySelector('[data-f="x12-corriger"]'), null);
    assert.equal(v2Actions.querySelector('[data-f="x12-deplacer"]'), null);
    assert.equal(openedHistory.length, 0);
  } finally {
    restore();
  }
});
