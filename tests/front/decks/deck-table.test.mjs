import test from 'node:test';
import assert from 'node:assert/strict';
import { followVerdicts, recommendedCounts, rowText, tableGroups, tableSegments } from '../../../web/js/decks/decks-table-pure.js';

const SORT = [{ key: 'now', label: 'Now' }, { key: 'later', label: 'Later' }];
const OTHER = [{ key: 'yes', label: 'Yes' }, { key: 'no', label: 'No' }];
const panel = (id, choices = SORT, more = {}) => ({ id, type: 'text', content: `## Item ${id}\nWhy ${id}`, choices,
  status: choices.length ? 'to_review' : null, version: 1, ...more });
const ids = (groups) => [...groups.keys()];

test('three panels in a row with the same choices are one table, two are not', () => {
  assert.deepEqual(ids(tableGroups([panel(1), panel(2), panel(3)])), [1, 2, 3]);
  assert.deepEqual(ids(tableGroups([panel(1), panel(2)])), []);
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

test('a content of a panel does not cut the run; another label does', () => {
  const content = { id: 7, type: 'text', content: 'more', panel: 1, status: null };
  assert.deepEqual(ids(tableGroups([panel(1), content, panel(2), panel(3)])), [1, 2, 3]);
  const renamed = [SORT[0], { key: 'later', label: 'Never' }];
  assert.deepEqual(ids(tableGroups([panel(1), panel(2), panel(3, renamed)])), []);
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
    panel(4, SORT),
    panel(5, SORT, { recommended: 1, remarks: [{ id: 1, author: { agent_type: 'human' } }] }),
  ];
  assert.deepEqual(followVerdicts(blocks), [
    { block_id: 1, status: 'now', version: 1 },
    { block_id: 2, status: 'later', version: 1 },
  ]);
  assert.deepEqual(recommendedCounts(blocks, SORT), [{ key: 'now', label: 'Now', n: 3 }, { key: 'later', label: 'Later', n: 1 }]);
});

test('a row says the title and the first line of its panel', () => {
  assert.deepEqual(rowText(panel(1)), { title: 'Item 1', line: 'Why 1' });
  assert.deepEqual(rowText({ id: 2, type: 'text', content: '**Bold** start\nsecond' }), { title: 'Bold start', line: 'second' });
  assert.deepEqual(rowText({ id: 3, type: 'attachment', caption: 'Logo' }), { title: 'Logo', line: '' });
});
