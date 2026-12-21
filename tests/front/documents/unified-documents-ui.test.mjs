// Pure unit tests for unified documents & files frontend logic:
// - 90-second human carrier + text message merging
// - Standalone carrier capsule detection
// - Document `action === "ready"` event classification, round > 1 badge, draft file-pill hiding
// - Viewer default (G/R/E) and custom (1-4) choice keyboard shortcut mapping
// - Document view filters (draft & agent-note default exclusion, progress bar, round badge)
// - Multi-round review tabs

import test from 'node:test';
import assert from 'node:assert/strict';

import {
  CARRIER_MERGE_WINDOW_MS,
  messageFiles,
  isCarrierMessage,
  isDeckCarrierBubble,
  canMergeCarrierIntoText,
  groupHumanCarriers,
  isStandaloneCarrier,
} from '../../../web/js/attachments/attachments-pure.js';
import {
  classifyEvent,
  eventRendering,
  isDraftFilePill,
} from '../../../web/js/events/events-pure.js';
import {
  isDefaultChoiceSet,
  viewerChoiceShortcut,
  viewerKeyStroke,
} from '../../../web/js/viewer/viewer-pure.js';
import {
  DOC_FILTERS,
  CONTENT_TYPES,
  docProgress,
  docRound,
  docPreviewAttachmentIds,
  docExcerpt,
  matchesContentType,
  filterBy,
} from '../../../web/js/documents/all-documents-pure.js';
import {
  deckRoundTabs,
  isDeckLine,
} from '../../../web/js/decks/decks-pure.js';

const HUMAN = { handle: 'operator@odea', agent_type: 'human' };
const AGENT = { handle: 'worker-claude@host', agent_type: 'agent' };

function makeHumanCarrier(id, iso, file, extra = {}) {
  return {
    id,
    kind: 'message',
    author: HUMAN,
    content: '',
    carrier: true,
    files: [
      {
        id: file.id || id * 10,
        name: file.name || 'capture.png',
        content_type: file.content_type || 'image/png',
        size_bytes: file.size_bytes || 42000,
        archived: false,
      },
    ],
    created_at: iso,
    ...extra,
  };
}

function makeTextMsg(id, iso, content, author = HUMAN, extra = {}) {
  return {
    id,
    kind: 'message',
    author,
    content,
    carrier: false,
    files: [],
    created_at: iso,
    ...extra,
  };
}

test('human carrier followed within 90s by same-author text merges into one bubble', () => {
  assert.equal(CARRIER_MERGE_WINDOW_MS, 90_000);
  const c1 = makeHumanCarrier(10, '2026-12-03T10:00:00Z', { id: 100, name: 'shot.png' });
  const t1 = makeTextMsg(11, '2026-12-03T10:01:25Z', 'Look at this alignment bug');

  assert.equal(canMergeCarrierIntoText(c1, t1), true);
  const grouped = groupHumanCarriers([c1, t1]);
  assert.equal(grouped.length, 1);
  assert.equal(grouped[0].id, 11);
  assert.equal(grouped[0].content, 'Look at this alignment bug');
  assert.equal(messageFiles(grouped[0]).length, 1);
  assert.equal(messageFiles(grouped[0])[0].id, 100);
  assert.equal(messageFiles(grouped[0])[0].name, 'shot.png');
  assert.equal(messageFiles(grouped[0])[0].type, 'image/png');
  assert.equal(messageFiles(grouped[0])[0].size, 42000);
});

test('multiple consecutive human carriers within 90s merge into the following text bubble', () => {
  const c1 = makeHumanCarrier(20, '2026-12-03T10:00:00Z', { id: 201, name: 'a.png' });
  const c2 = makeHumanCarrier(21, '2026-12-03T10:00:15Z', { id: 202, name: 'b.png' });
  const t1 = makeTextMsg(22, '2026-12-03T10:01:00Z', 'Two screenshots here');

  const grouped = groupHumanCarriers([c1, c2, t1]);
  assert.equal(grouped.length, 1);
  assert.equal(grouped[0].id, 22);
  assert.deepEqual(messageFiles(grouped[0]).map((f) => f.id), [201, 202]);
});

test('human carrier does not merge beyond 90s or across different authors; stays standalone capsule', () => {
  const cLate = makeHumanCarrier(30, '2026-12-03T10:00:00Z', { id: 301, name: 'late.png' });
  const tLate = makeTextMsg(31, '2026-12-03T10:01:31Z', 'Too late to merge');
  assert.equal(canMergeCarrierIntoText(cLate, tLate), false);

  const groupedLate = groupHumanCarriers([cLate, tLate]);
  assert.equal(groupedLate.length, 2);
  assert.equal(isStandaloneCarrier(groupedLate[0]), true);
  assert.equal(isStandaloneCarrier(groupedLate[1]), false);

  const cDiff = makeHumanCarrier(40, '2026-12-03T10:00:00Z', { id: 401, name: 'other.png' });
  const tAgent = makeTextMsg(41, '2026-12-03T10:00:10Z', 'Agent reply', AGENT);
  assert.equal(canMergeCarrierIntoText(cDiff, tAgent), false);
  const groupedDiff = groupHumanCarriers([cDiff, tAgent]);
  assert.equal(groupedDiff.length, 2);
  assert.equal(isStandaloneCarrier(groupedDiff[0]), true);
});

test('standalone carrier detection respects deck carrier hiding and non-carrier messages', () => {
  const solo = makeHumanCarrier(50, '2026-12-03T10:00:00Z', { id: 501, name: 'solo.png' });
  assert.equal(isCarrierMessage(solo), true);
  assert.equal(isStandaloneCarrier(solo), true);

  const deckCarrier = {
    id: 51,
    kind: 'message',
    author: AGENT,
    content: '1 attachment: slide.png (1234 B, image/png)',
    carrier: true,
    attachment: { id: 502, name: 'slide.png', type: 'image/png', size: 1234, in_deck: true, deck_id: 9 },
    created_at: '2026-12-03T10:00:05Z',
  };
  assert.equal(isDeckCarrierBubble(deckCarrier), true);
  assert.equal(isStandaloneCarrier(deckCarrier), false);

  const normalWithFiles = makeTextMsg(52, '2026-12-03T10:00:10Z', 'Here are the exports', AGENT, {
    files: [{ id: 503, name: 'report.pdf', content_type: 'application/pdf', size_bytes: 9000, archived: false }],
  });
  assert.equal(isCarrierMessage(normalWithFiles), false);
  assert.equal(isStandaloneCarrier(normalWithFiles), false);
});

test('classifyEvent handles action === "ready" with nature, round > 1 badge, and attachment thumbnails', () => {
  const readyRound1 = {
    id: 60,
    kind: 'system',
    event: 'document',
    event_data: { actor: { name: 'worker-claude@host' }, title: 'Design Spec', files: 2, document_id: 77, blocks: 3, action: 'ready', round: 1, nature: 'read', attachment_ids: [11, 12] },
    created_at: '2026-12-03T10:05:00Z',
  };
  assert.equal(isDeckLine(readyRound1), true);
  const c1 = classifyEvent(readyRound1);
  assert.ok(c1);
  assert.equal(c1.niveau, 'action');
  assert.equal(c1.sousTitre, 'Design Spec');
  assert.equal(c1.nature, 'read');
  assert.equal(c1.round, null);
  assert.deepEqual(c1.attachmentIds, [11, 12]);

  const readyRound2 = {
    ...readyRound1,
    id: 61,
    event_data: { ...readyRound1.event_data, round: 2, nature: 'decide', attachment_ids: [21, 22, 23, 24, 25, 26] },
  };
  const c2 = classifyEvent(readyRound2);
  assert.ok(c2);
  assert.equal(c2.niveau, 'action');
  assert.equal(c2.nature, 'decide');
  assert.equal(c2.round, 2);
  assert.equal(c2.attachmentIds.length, 6);

  // Reviewed document drops back to discreet Level 3 pill
  assert.equal(classifyEvent(readyRound2, { regle: true }), null);

  // eventRendering produces a readable document sentence
  const r = eventRendering(readyRound1);
  assert.equal(r.famille, 'document');
  assert.match(r.texte, /Design Spec/);
});

test('isDraftFilePill hides draft file-addition pills while keeping historical pills visible', () => {
  const draftPill = {
    id: 70,
    kind: 'system',
    event: 'document',
    event_data: { actor: { name: 'worker-claude@host' }, title: 'Draft Deck', files: 2, document_id: 88, state: 'draft' },
  };
  assert.equal(isDraftFilePill(draftPill), true);
  assert.equal(classifyEvent(draftPill), null);

  const draftViaState = {
    id: 71,
    kind: 'system',
    event: 'document',
    event_data: { actor: { name: 'worker-claude@host' }, title: 'Draft Deck', files: 1, document_id: 88 },
  };
  assert.equal(isDraftFilePill(draftViaState, { state: 'draft' }), true);
  assert.equal(classifyEvent(draftViaState, { state: 'draft' }), null);

  const historicalPill = {
    id: 72,
    kind: 'system',
    event: 'document',
    event_data: { actor: { name: 'worker-claude@host' }, title: 'Legacy Deck', files: 3, document_id: 89 },
  };
  assert.equal(isDraftFilePill(historicalPill), false);
  assert.equal(classifyEvent(historicalPill)?.niveau, 'action');
});

test('viewer choice shortcuts map G/R/E for default 3 choices and 1-4 for custom choices', () => {
  const defaultChoices = [
    { cle: 'kept', libelle: 'Garder' },
    { cle: 'to_redo', libelle: 'Reprendre' },
    { cle: 'discarded', libelle: 'Écarter' },
  ];
  assert.equal(isDefaultChoiceSet(defaultChoices), true);
  assert.deepEqual(
    defaultChoices.map((c, i) => viewerChoiceShortcut(c, i, defaultChoices)),
    ['G', 'R', 'E'],
  );
  assert.deepEqual(viewerKeyStroke('g', defaultChoices), { statut: 'kept' });
  assert.deepEqual(viewerKeyStroke('G', defaultChoices), { statut: 'kept' });
  assert.deepEqual(viewerKeyStroke('r', defaultChoices), { statut: 'to_redo' });
  assert.deepEqual(viewerKeyStroke('e', defaultChoices), { statut: 'discarded' });
  assert.deepEqual(viewerKeyStroke('1', defaultChoices), { statut: 'kept' });
  assert.deepEqual(viewerKeyStroke('2', defaultChoices), { statut: 'to_redo' });
  assert.deepEqual(viewerKeyStroke('3', defaultChoices), { statut: 'discarded' });
  assert.equal(viewerKeyStroke('4', defaultChoices), null);

  const customChoices = [
    { cle: 'track_a', libelle: 'Track A' },
    { cle: 'track_b', libelle: 'Track B' },
    { cle: 'rework', libelle: 'Rework' },
    { cle: 'skip', libelle: 'Skip' },
  ];
  assert.equal(isDefaultChoiceSet(customChoices), false);
  assert.deepEqual(
    customChoices.map((c, i) => viewerChoiceShortcut(c, i, customChoices)),
    ['1', '2', '3', '4'],
  );
  assert.deepEqual(viewerKeyStroke('1', customChoices), { statut: 'track_a' });
  assert.deepEqual(viewerKeyStroke('4', customChoices), { statut: 'skip' });
  assert.equal(viewerKeyStroke('g', customChoices), null);
  assert.equal(viewerKeyStroke('r', customChoices), null);
  assert.equal(viewerKeyStroke('e', customChoices), null);
});


test('deckRoundTabs returns tabs only for multi-round documents', () => {
  assert.deepEqual(deckRoundTabs({ round: 1, rounds: [{ n: 1 }] }), []);
  const tabs = deckRoundTabs({
    round: 2,
    state: 'ready',
    rounds: [
      { n: 1, ready_at: '2026-12-01T10:00:00Z', reviewed_at: '2026-12-01T11:00:00Z' },
      { n: 2, ready_at: '2026-12-02T10:00:00Z', reviewed_at: null },
    ],
  });
  assert.equal(tabs.length, 2);
  assert.equal(tabs[0].n, 1);
  assert.equal(tabs[0].reviewed, true);
  assert.equal(tabs[0].current, false);
  assert.equal(tabs[1].n, 2);
  assert.equal(tabs[1].reviewed, false);
  assert.equal(tabs[1].current, true);
});

test('document preview helpers extract preview_attachment_ids, excerpt, and filter by content type', () => {
  assert.deepEqual(CONTENT_TYPES.map((c) => c.cle), ['', 'images', 'text', 'files']);

  const imgDeck = {
    id: 10,
    nature: 'decide',
    audience: 'human',
    state: 'ready',
    preview_attachment_ids: [101, 102, 103, 104],
    has_images: true,
    has_files: true,
  };
  const singleImgDeck = {
    id: 11,
    nature: 'decide',
    audience: 'human',
    state: 'ready',
    preview_attachment_id: 201,
  };
  const mdDoc = {
    id: 12,
    nature: 'read',
    audience: 'human',
    state: 'ready',
    excerpt: '  Framework   for the universe\nand art direction.  ',
    has_text: true,
  };
  const fileDoc = {
    id: 13,
    nature: 'read',
    audience: 'human',
    state: 'ready',
    has_files: true,
    files_count: 2,
  };

  assert.deepEqual(docPreviewAttachmentIds(imgDeck), [101, 102, 103, 104]);
  assert.deepEqual(docPreviewAttachmentIds(singleImgDeck), [201]);
  assert.deepEqual(docPreviewAttachmentIds(mdDoc), []);
  assert.equal(docExcerpt(mdDoc), 'Framework for the universe and art direction.');
  assert.equal(docExcerpt(imgDeck), '');

  assert.equal(matchesContentType(imgDeck, 'images'), true);
  assert.equal(matchesContentType(singleImgDeck, 'images'), true);
  assert.equal(matchesContentType(mdDoc, 'images'), false);
  assert.equal(matchesContentType(mdDoc, 'text'), true);
  assert.equal(matchesContentType(imgDeck, 'text'), false);
  assert.equal(matchesContentType(fileDoc, 'files'), true);
  assert.equal(matchesContentType(imgDeck, 'files'), true);
  assert.equal(matchesContentType(mdDoc, 'files'), false);

  const all = [imgDeck, singleImgDeck, mdDoc, fileDoc];
  assert.deepEqual(filterBy(all, { filters: { kind: ['images'] } }).map((i) => i.id), [10, 11]);
  assert.deepEqual(filterBy(all, { filters: { kind: ['text'] } }).map((i) => i.id), [12, 13]);
  assert.deepEqual(filterBy(all, { filters: { kind: ['files'] } }).map((i) => i.id), [10, 11, 13]);
});

test('global Documents view renders unified document-card and omits obsolete shape filter', async () => {
  const allDocsPure = await import('../../../web/js/documents/all-documents-pure.js');
  assert.equal('SHAPES' in allDocsPure, false);
  assert.equal('forme' in allDocsPure.viewState({ forme: 'assemblage' }), false);

  class FakeNode {
    constructor() {
      this.children = [];
      this._textContent = '';
      this.parentNode = null;
    }
    get textContent() {
      if (this.nodeType === 3) return this._textContent;
      return this._textContent + this.children.map((c) => c.textContent).join('');
    }
    set textContent(v) {
      this._textContent = String(v ?? '');
      this.children = [];
    }
    get firstChild() { return this.children[0] || null; }
    appendChild(c) { c.parentNode = this; this.children.push(c); return c; }
    removeChild(c) {
      const i = this.children.indexOf(c);
      if (i >= 0) this.children.splice(i, 1);
      c.parentNode = null;
      return c;
    }
    append(...ns) {
      for (const n of ns) {
        if (n == null || n === false) continue;
        this.appendChild(n instanceof FakeNode ? n : createTextNode(String(n)));
      }
    }
    replaceChildren(...ns) { this.children = []; this.append(...ns); }
    contains(other) {
      if (!other) return false;
      if (other === this) return true;
      return this.children.some((c) => c === other || (c.contains && c.contains(other)));
    }
  }
  const createTextNode = (t) => Object.assign(new FakeNode(), { nodeType: 3, textContent: String(t) });
  function makeEl(tag) {
    const el = new FakeNode();
    el.nodeType = 1;
    el.tagName = tag.toUpperCase();
    el.attrs = {};
    el.dataset = {};
    el.style = {};
    el._classes = new Set();
    el.hidden = false;
    el.classList = {
      add: (...cs) => cs.forEach((c) => el._classes.add(c)),
      remove: (...cs) => cs.forEach((c) => el._classes.delete(c)),
      toggle: (c, f) => {
        const on = f === undefined ? !el._classes.has(c) : !!f;
        if (on) el._classes.add(c); else el._classes.delete(c);
        return on;
      },
      contains: (c) => el._classes.has(c),
    };
    Object.defineProperty(el, 'className', {
      get: () => [...el._classes].join(' '),
      set: (v) => { el._classes = new Set(String(v || '').split(/\s+/).filter(Boolean)); },
    });
    el.setAttribute = (k, v) => { el.attrs[k] = String(v); };
    el.getAttribute = (k) => (k in el.attrs ? el.attrs[k] : null);
    el.addEventListener = () => {};
    el.removeEventListener = () => {};
    el.querySelector = () => null;
    el.querySelectorAll = () => [];
    el.closest = () => null;
    return el;
  }
  const findAll = (root, pred, out = []) => {
    if (!root || !root.children) return out;
    for (const c of root.children) {
      if (c.nodeType === 1 && pred(c)) out.push(c);
      findAll(c, pred, out);
    }
    return out;
  };

  const prevDoc = globalThis.document;
  const prevWin = globalThis.window;
  const prevNode = globalThis.Node;
  const prevLocalStorage = globalThis.localStorage;
  const prevMatchMedia = globalThis.matchMedia;
  const prevAdd = globalThis.addEventListener;
  globalThis.Node = FakeNode;
  globalThis.document = {
    createElement: makeEl,
    createElementNS: (_ns, tag) => makeEl(tag),
    createTextNode,
    querySelector: () => null,
    querySelectorAll: () => [],
    addEventListener: () => {},
  };
  globalThis.window = {
    addEventListener: () => {},
    removeEventListener: () => {},
    matchMedia: () => ({ matches: false, addEventListener: () => {}, removeEventListener: () => {} }),
  };
  globalThis.matchMedia = globalThis.window.matchMedia;
  if (!globalThis.addEventListener) globalThis.addEventListener = () => {};
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };

  try {
    const { mount } = await import('../../../web/js/documents/all-documents.js');
    const root = makeEl('div');
    const ctrl = mount(root, {
      lire: async () => ({
        items: [{
          id: 901,
          thread_id: 12,
          thread_subject: 'Design',
          genre: 'document',
          nature: 'read',
          audience: 'human',
          state: 'ready',
          title: 'Architecture Spec',
          modified_at: '2026-12-03T10:00:00Z',
        }],
      }),
      surComptes: () => {},
      maintenant: () => new Date('2026-12-03T12:00:00Z'),
    });
    await ctrl.relire();

    const cards = findAll(root, (n) => n.classList.contains('docs-r-link'));
    assert.equal(cards.length, 1);
    const titles = findAll(cards[0], (n) => n.classList.contains('docs-r-title'));
    assert.equal(titles[0]?.textContent, 'Architecture Spec');
    assert.equal(findAll(root, (n) => n.classList.contains('docs-shapes') || 'forme' in n.dataset).length, 0);
  } finally {
    if (prevDoc === undefined) delete globalThis.document; else globalThis.document = prevDoc;
    if (prevWin === undefined) delete globalThis.window; else globalThis.window = prevWin;
    if (prevNode === undefined) delete globalThis.Node; else globalThis.Node = prevNode;
    if (prevLocalStorage === undefined) delete globalThis.localStorage; else globalThis.localStorage = prevLocalStorage;
    if (prevMatchMedia === undefined) delete globalThis.matchMedia; else globalThis.matchMedia = prevMatchMedia;
    if (prevAdd === undefined) delete globalThis.addEventListener; else globalThis.addEventListener = prevAdd;
  }
});
