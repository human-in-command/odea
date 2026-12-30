import assert from 'node:assert/strict';
import test from 'node:test';
import {
  carouselProgress, filesToLoad, loadWindow, nextUndecided, sectionJumps, undecidedIds,
} from '../../../web/js/decks/decks-carousel-pure.ts';
import { filteredView, phoneView } from '../../../web/js/decks/decks-blocks-pure.ts';

const choices = [{ key: 'kept', label: 'Keep' }, { key: 'discarded', label: 'Discard' }];
const panel = (id, extra = {}) => ({ id, type: 'text', content: `p${id}`, status: 'to_review', choices, ...extra });
const section = (id, heading) => ({ id, type: 'section', heading });
const orderOf = (blocks) => phoneView(filteredView(blocks, 'tout')).cards.map((b) => b.id);

test('a panel awaits a choice only when it has choices, no verdict and no human remark', () => {
  const blocks = [panel(1), panel(2, { status: 'kept' }), panel(3, { choices: [] }),
    panel(4, { remarks: [{ author: { agent_type: 'human' } }] }), panel(5, { archived: true })];
  assert.deepEqual([...undecidedIds(blocks)], [1]);
});

test('progress gives the position in the order and what is left to decide', () => {
  const blocks = [panel(1, { status: 'kept' }), panel(2), panel(3, { choices: [] })];
  assert.deepEqual(carouselProgress([1, 2, 3], 3, blocks), { position: 3, total: 3, left: 1 });
  assert.deepEqual(carouselProgress([], null, []), { position: 0, total: 0, left: 0 });
});

test('next undecided goes forward, skips decided panels and wraps after the last one', () => {
  assert.equal(nextUndecided([1, 2, 3, 4], new Set([1, 4]), 2), 4);
  assert.equal(nextUndecided([1, 2, 3, 4], new Set([2]), 4), 2);
});

test('next undecided is null when everything is decided or only the panel itself is left', () => {
  assert.equal(nextUndecided([1, 2], new Set(), 1), null);
  assert.equal(nextUndecided([1, 2], new Set([2]), 2), null);
});

test('sections are the groups, and a section without panels stays reachable as a panel', () => {
  const blocks = [panel(1), section(10, 'A'), panel(2), panel(3), section(20, 'Empty')];
  assert.deepEqual(orderOf(blocks), [1, 2, 3, 20]);
  const jumps = sectionJumps(phoneView(filteredView(blocks, 'tout')).sections, 3);
  assert.deepEqual(jumps.map((j) => [j.head, j.first, j.current]), [[null, 1, false], [10, 2, true], [null, 20, false]]);
});

test('the load window is the current panel and its two neighbors, whatever the deck size', () => {
  const images = Array.from({ length: 500 }, (_, i) => panel(i + 1, { type: 'attachment', attachment: { id: i } }));
  const order = orderOf(images);
  assert.deepEqual(loadWindow(order, 1), [1, 2]);
  assert.deepEqual(loadWindow(order, 250), [250, 249, 251]);
  assert.deepEqual(loadWindow(order, 500), [500, 499]);
  assert.deepEqual(loadWindow(order, null), []);
  const window = loadWindow(order, 250).map((id) => images[id - 1]);
  assert.equal(filesToLoad(window).length, 3);
});

test('files to load include those of the further contents of a panel', () => {
  const b = panel(1, { contents: [panel(2, { type: 'attachment', attachment: { id: 7 } })] });
  assert.deepEqual(filesToLoad([b]).map((x) => x.id), [2]);
});
