import test from 'node:test';
import assert from 'node:assert/strict';
import { diagramRanks, followVerdicts, recommendedCounts, rowText, tableGroups, tableSegments } from '../../../web/js/decks/decks-table-pure.js';
import { PREVIEW_MAX, textPreview } from '../../../web/js/decks/decks-pure.js';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';

const SORT = [{ key: 'now', label: 'Now' }, { key: 'later', label: 'Later' }];
const OTHER = [{ key: 'yes', label: 'Yes' }, { key: 'no', label: 'No' }];
const panel = (id, choices = SORT, more = {}) => ({ id, type: 'text', content: `## Item ${id}\nWhy ${id}`, choices,
  status: choices.length ? 'to_review' : null, version: 1, recommended: 1, ...more });
const ids = (groups) => [...groups.keys()];

test('three panels in a row with the same choices are one table, two are not', () => {
  assert.deepEqual(ids(tableGroups([panel(1), panel(2), panel(3)])), [1, 2, 3]);
  assert.deepEqual(ids(tableGroups([panel(1), panel(2)])), []);
});

test('without a recommendation in the run there is no table', () => {
  const bare = (id) => panel(id, SORT, { recommended: null });
  assert.deepEqual(ids(tableGroups([bare(1), bare(2), bare(3)])), []);
  assert.deepEqual(ids(tableGroups([bare(1), panel(2), bare(3)])), [1, 2, 3]);
  assert.deepEqual(ids(tableGroups([panel(1, OTHER), bare(2), bare(3), bare(4)])), []);
});

test('a different panel in the middle cuts the run', () => {
  const blocks = [panel(1), panel(2), panel(3, OTHER), panel(4), panel(5), panel(6)];
  assert.deepEqual(ids(tableGroups(blocks)), [4, 5, 6]);
});

test('panels without choices, headings and sections are never in a table', () => {
  assert.deepEqual(ids(tableGroups([panel(1), panel(2), panel(3, []), panel(4)])), []);
  const section = { id: 9, type: 'section', heading: 'Next' };
  assert.deepEqual(ids(tableGroups([panel(1), panel(2), section, panel(3), panel(4)])), []);
  assert.deepEqual(ids(tableGroups([panel(1, []), panel(2, []), panel(3, [])])), []);
});

test('a panel with several contents stays a card and cuts the run; so does another label', () => {
  const content = { id: 7, type: 'text', content: 'more', panel: 1, status: null };
  assert.deepEqual(ids(tableGroups([panel(1), content, panel(2), panel(3)])), []);
  assert.deepEqual(ids(tableGroups([panel(1), content, panel(2), panel(3), panel(4)])), [2, 3, 4]);
  assert.deepEqual(ids(tableGroups([panel(1), { ...content, archived: true }, panel(2), panel(3)])), [1, 2, 3]);
  const renamed = [SORT[0], { key: 'later', label: 'Never' }];
  assert.deepEqual(ids(tableGroups([panel(1), panel(2), panel(3, renamed)])), []);
});

test('images in a row stay cards, filed or written in the text', () => {
  const image = (id) => panel(id, SORT, { type: 'attachment', content: null, attachment: { id, name: `v${id}.png`, type: 'image/png' } });
  assert.deepEqual(ids(tableGroups([image(1), image(2), image(3)])), []);
  const inline = (id) => panel(id, SORT, { content: `Look\n![v](v${id}.png)` });
  assert.deepEqual(ids(tableGroups([inline(1), inline(2), inline(3)])), []);
  assert.deepEqual(ids(tableGroups([panel(1), panel(2), image(3), panel(4), panel(5), panel(6)])), [4, 5, 6]);
});

test('texts side by side stay cards, the first of the row included', () => {
  const beside = { beside: true };
  assert.deepEqual(ids(tableGroups([panel(1), panel(2, SORT, beside), panel(3, SORT, beside)])), []);
  const blocks = [panel(1), panel(2), panel(3), panel(4), panel(5, SORT, beside)];
  assert.deepEqual(ids(tableGroups(blocks)), [1, 2, 3]);
});

test('the shown blocks are cut into tables and cards', () => {
  const blocks = [panel(1, OTHER), panel(2), panel(3), panel(4)];
  const parts = tableSegments(blocks, tableGroups(blocks));
  assert.deepEqual(parts.map((p) => [!!p.group, p.blocks.map((b) => b.id)]), [[false, [1]], [true, [2, 3, 4]]]);
});

test('following the recommendations fills the undecided rows only', () => {
  const blocks = [
    panel(1, SORT, { recommended: 1 }),
    panel(2, SORT, { recommended: 2 }),
    panel(3, SORT, { recommended: 1, status: 'later' }),
    panel(4, SORT, { recommended: null }),
    panel(5, SORT, { recommended: 1, remarks: [{ id: 1, author: { agent_type: 'human' } }] }),
  ];
  assert.deepEqual(followVerdicts(blocks), [
    { block_id: 1, status: 'now', version: 1 },
    { block_id: 2, status: 'later', version: 1 },
  ]);
  assert.deepEqual(recommendedCounts(blocks, SORT), [{ key: 'now', label: 'Now', n: 3 }, { key: 'later', label: 'Later', n: 1 }]);
});

test('a row says the title and the first line of its panel', () => {
  assert.deepEqual(rowText(panel(1)), { title: 'Item 1', line: 'Why 1', more: false });
  assert.deepEqual(rowText({ id: 2, type: 'text', content: '**Bold** start\nsecond' }), { title: 'Bold start', line: 'second', more: false });
  // a row that hides something offers to show it
  assert.equal(rowText({ id: 3, type: 'text', content: 'Title\nfirst\nsecond' }).more, true);
  assert.equal(rowText({ id: 4, type: 'text', content: `Title\n${'long '.repeat(30)}` }).more, true);
  // one long paragraph is the title itself: it hides as much
  assert.equal(rowText({ id: 5, type: 'text', content: 'long '.repeat(80) }).more, true);
});

test('an untitled diagram says its caption, else its rank in the deck, the same under a filter', () => {
  setAppLanguage('en');
  const mermaid = (id, extra = {}) => ({ id, type: 'text', content: '```mermaid\nflowchart LR\n```', ...extra });
  const deck = [mermaid(1), panel(2), mermaid(3, { caption: 'Flow of orders' }), mermaid(4), mermaid(5)];
  const ranks = diagramRanks(deck);
  assert.deepEqual([...ranks], [[1, 1], [3, 2], [4, 3], [5, 4]]);
  assert.equal(rowText(deck[0], ranks.get(1)).title, 'Diagram 1');
  assert.equal(rowText(deck[2], ranks.get(3)).title, 'Flow of orders');
  // A filtered view passes only some rows; the rank still comes from the whole deck.
  const shown = deck.filter((b) => b.id !== 1 && b.id !== 3);
  assert.equal(rowText(shown[1], diagramRanks(deck).get(4)).title, 'Diagram 3');
  assert.equal(rowText(mermaid(9)).title, 'Diagram');
});

test('preview of a text block: its title, then the start of its text without Markdown', () => {
  const a = textPreview({ id: 1, type: 'text', content: '## Contexte\n\nMesure **2026-10-09** sur `Demo`.\n\n| A | B |\n|---|---|\n| x | y |\n' });
  assert.equal(a.title, 'Contexte');
  assert.equal(a.excerpt, 'Mesure 2026-10-09 sur Demo. A B x y');
  const long = textPreview({ id: 2, type: 'text', content: `Sans titre ${'mot '.repeat(200)}` });
  assert.equal(long.title, null);
  assert.ok(long.excerpt.length <= PREVIEW_MAX + 1);
  assert.ok(long.excerpt.endsWith('…'));
  assert.deepEqual(textPreview({ id: 3, type: 'text', content: '' }), { title: null, excerpt: '' });
});
