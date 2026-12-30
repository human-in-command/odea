import assert from 'node:assert/strict';
import test from 'node:test';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { DECK_PANELS_SHOWN, deckPanels, deckRichPanels } from '../../../web/js/for-you/for-you-deck-pure.ts';

const card = (id, content, options = null) => ({ id, type: 'card', content, status: options ? 'open' : null,
  ...(options ? { choices: options.map((label, key) => ({ key: String(key), label })) } : {}) });
const text = (id, content, panel = null) => ({ id, type: 'text', content, panel });
const section = (id, heading) => ({ id, type: 'section', heading, archived: false });
const chapter = (id) => ({ id, type: 'text', heading_only: true, content: `Chapter ${id}` });

test('each card opens a panel, with the options of its decision', () => {
  const blocks = [card(1, 'Scope?', ['A', 'B']), text(2, 'Some reading.', 1), card(3, 'Budget?', ['X', 'Y', 'Z'])];
  assert.deepEqual(deckPanels(blocks), {
    panels: [{ title: 'Scope?', choices: 2 }, { title: 'Budget?', choices: 3 }],
    more: 0,
  });
});

test('a panel that asks no decision is "to read": it has zero choices', () => {
  assert.deepEqual(deckPanels([text(1, 'Context.')]).panels, [{ title: 'Context.', choices: 0 }]);
});

test('sections and chapter headings are not panels', () => {
  const blocks = [chapter(1), section(2, 'Chapter A'), card(3, 'First?', ['A']), section(4, 'Chapter B'), card(5, 'Second?')];
  assert.deepEqual(deckPanels(blocks).panels.map((p) => p.title), ['First?', 'Second?']);
});

test('contents filed in a panel do not open one of their own', () => {
  const blocks = [card(1, 'Scope?', ['A']), text(2, 'More.', 1), text(3, 'Still more.', 1)];
  assert.equal(deckPanels(blocks).panels.length, 1);
});

test('an archived panel is not listed', () => {
  const blocks = [card(1, 'Kept?'), { ...card(2, 'Old?'), archived: true }, card(3, 'Also kept?')];
  assert.deepEqual(deckPanels(blocks).panels.map((p) => p.title), ['Kept?', 'Also kept?']);
});

test('twelve panels or fewer are all listed, with nothing left over', () => {
  const twelve = Array.from({ length: 12 }, (_, i) => card(i + 1, `P${i + 1}`));
  assert.equal(DECK_PANELS_SHOWN, 12);
  assert.deepEqual(deckPanels(twelve), { panels: twelve.map((c) => ({ title: c.content, choices: 0 })), more: 0 });
});

test('over twelve panels, the first twelve and how many are left', () => {
  const thirteen = Array.from({ length: 13 }, (_, i) => card(i + 1, `P${i + 1}`));
  const got = deckPanels(thirteen);
  assert.deepEqual(got.panels.map((p) => p.title), thirteen.slice(0, 12).map((c) => c.content));
  assert.equal(got.more, 1);
});

test('an empty or missing document has no panel', () => {
  assert.deepEqual(deckPanels([]), { panels: [], more: 0 });
  assert.deepEqual(deckPanels(null), { panels: [], more: 0 });
  assert.deepEqual(deckPanels(undefined), { panels: [], more: 0 });
});

test('deckRichPanels extracts number, title, body excerpt, choices, verdict, and child images for all panels', () => {
  setAppLanguage('en');
  try {
    const blocks = [
      card(1, '# Scope?\nLead decision details.', ['A', 'B']),
      text(2, 'Second paragraph of panel 1.', 1),
      { id: 3, type: 'attachment', panel: 1, attachment: { id: 42, type: 'image/png', name: 'shot.png' } },
      text(4, 'Reading only panel'),
      { ...card(5, '# Verdict panel\nReviewed', ['A']), status: 'kept' },
    ];
    assert.deepEqual(deckRichPanels(blocks), [
      { id: 1, number: 1, title: 'Scope?', excerpt: 'Lead decision details. Second paragraph of panel 1.', choices: 2, verdict: '', imageIds: [42] },
      { id: 4, number: 2, title: 'Reading only panel', excerpt: '', choices: 0, verdict: '', imageIds: [] },
      { id: 5, number: 3, title: 'Verdict panel', excerpt: 'Reviewed', choices: 1, verdict: 'Keep', imageIds: [] },
    ]);
    const twentyFour = Array.from({ length: 24 }, (_, i) => card(100 + i, `Panel ${i + 1}`, ['A']));
    assert.equal(deckRichPanels(twentyFour).length, 24);
  } finally {
    setAppLanguage('fr');
  }
});

test('deckPanels and deckRichPanels fall back to block caption or attachment name for image panels without markdown title', () => {
  const blocks = [
    card(1, '# Intro\nOverview', ['A']),
    { id: 2, type: 'attachment', caption: 'Hero layout mobile', attachment: { id: 10, type: 'image/png', name: 'mobile.png' } },
    { id: 3, type: 'attachment', caption: '', attachment: { id: 11, type: 'image/png', name: 'desktop.png' } },
    { id: 4, type: 'attachment', caption: '', attachment: { id: 12, type: 'image/png' } },
  ];
  assert.deepEqual(deckPanels(blocks).panels.map((p) => p.title), [
    'Intro',
    'Hero layout mobile',
    'desktop.png',
    '',
  ]);
  assert.deepEqual(deckRichPanels(blocks).map((p) => p.title), [
    'Intro',
    'Hero layout mobile',
    'desktop.png',
    '',
  ]);
});
