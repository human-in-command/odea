import assert from 'node:assert/strict';
import test from 'node:test';
import { DECK_PANELS_SHOWN, deckPanels } from '../../../web/js/for-you/for-you-deck-pure.js';

const section = (id, heading) => ({ id, type: 'section', heading, archived: false });
const decision = (id) => ({ id, type: 'card', content: `Choose ${id}?`, status: 'open' });
const text = (id) => ({ id, type: 'text', content: `Some reading ${id}.` });

test('each heading opens a panel, with the number of its choices', () => {
  const blocks = [section(1, 'Scope'), decision(2), decision(3), text(4), section(5, 'Budget'), text(6)];
  assert.deepEqual(deckPanels(blocks), {
    panels: [{ title: 'Scope', choices: 2 }, { title: 'Budget', choices: 0 }],
    more: 0,
  });
});

test('a panel with no choice is "to read": it has zero choices', () => {
  const blocks = [section(1, 'Context'), text(2)];
  assert.deepEqual(deckPanels(blocks).panels, [{ title: 'Context', choices: 0 }]);
});

test('blocks before the first heading make an untitled panel', () => {
  const blocks = [decision(1), section(2, 'Next'), text(3)];
  assert.deepEqual(deckPanels(blocks).panels, [{ title: '', choices: 1 }, { title: 'Next', choices: 0 }]);
});

test('an archived section is not a panel, and its choices are not counted', () => {
  const blocks = [section(1, 'Kept'), decision(2), { ...section(3, 'Old'), archived: true }, decision(4)];
  assert.deepEqual(deckPanels(blocks).panels, [{ title: 'Kept', choices: 2 }]);
});

test('twelve panels or fewer are all listed, with nothing left over', () => {
  const twelve = Array.from({ length: 12 }, (_, i) => section(i + 1, `P${i + 1}`));
  assert.equal(DECK_PANELS_SHOWN, 12);
  assert.deepEqual(deckPanels(twelve), { panels: twelve.map((s) => ({ title: s.heading, choices: 0 })), more: 0 });
  const four = [1, 2, 3, 4].map((i) => section(i, `P${i}`));
  assert.deepEqual(deckPanels(four), { panels: four.map((s) => ({ title: s.heading, choices: 0 })), more: 0 });
});

test('over twelve panels, the first twelve and how many are left', () => {
  const thirteen = Array.from({ length: 13 }, (_, i) => section(i + 1, `P${i + 1}`));
  const got = deckPanels(thirteen);
  assert.deepEqual(got.panels.map((p) => p.title), thirteen.slice(0, 12).map((s) => s.heading));
  assert.equal(got.more, 1);
  const nine = Array.from({ length: 9 }, (_, i) => section(i + 1, `P${i + 1}`));
  assert.deepEqual(deckPanels(nine), { panels: nine.map((s) => ({ title: s.heading, choices: 0 })), more: 0 });
});

test('an empty or missing document has no panel', () => {
  assert.deepEqual(deckPanels([]), { panels: [], more: 0 });
  assert.deepEqual(deckPanels(null), { panels: [], more: 0 });
  assert.deepEqual(deckPanels(undefined), { panels: [], more: 0 });
});
