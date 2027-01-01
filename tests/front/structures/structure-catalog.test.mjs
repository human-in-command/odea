import { test } from 'node:test';
import assert from 'node:assert/strict';
import { installFakeDom } from '../decks/fake-dom.mjs';

installFakeDom(() => ({ body: {} }));
const view = document.createElement('section');
view.id = 'view-structures';
document.body.appendChild(view);

const { archivedLines, chooseStructure, shownStructure, structureLines } = await import('../../../web/js/structures/structure-catalog-pure.ts');
const { archivedSection, paintStructures } = await import('../../../web/js/structures/structure-catalog.ts');

const line = (id, name, state = 'draft') => ({ id, name, state, version: id, purpose: `Purpose of ${name}` });

const shelf = (lines, more = {}) => ({ lines, reasons: {}, open: true, failure: '', toggle() {}, restore: null, duplicate: null, ...more });
const away = { ...line(3, 'Old help'), archived_at: '2026-12-29T10:00:00Z' };

test('an archived structure leaves the list and is never the one shown', () => {
  chooseStructure(3);
  assert.equal(shownStructure([away, line(1, 'Support')]).id, 1);
  assert.deepEqual(structureLines().map((entry) => entry.id), [1]);
  assert.deepEqual(archivedLines().map((entry) => entry.id), [3]);
});

test('an archived card says why, and offers its gestures only where the sheet can be changed', () => {
  const box = document.createElement('div');
  const done = [];
  const paint = (more, unsaved = false) => box.replaceChildren(...archivedSection(shelf([away], more), unsaved).filter(Boolean));
  const acts = () => box.querySelectorAll('button').filter((button) => button.dataset.structure);
  paint({ reasons: { 3: 'replaced by Support' } });
  assert.match(box.textContent, /1.*Old help.*29.*replaced by Support/);
  assert.equal(acts().length, 0);
  paint({ restore: (id) => done.push(id), duplicate: (entry) => done.push(entry.name) });
  for (const button of acts()) button.click();
  assert.deepEqual(done, [3, 'Old help']);
  paint({ restore() {}, duplicate() {} }, true);
  assert.deepEqual(acts().map((button) => button.disabled), [false, true]);
  paint({ open: false });
  assert.equal(box.querySelector('li'), null);
  assert.deepEqual(archivedSection(shelf([]), false), []);
});

test('the chosen structure is the one shown again, and the first when it is gone', () => {
  const lines = [line(1, 'Support'), line(2, 'Help')];
  assert.equal(shownStructure(lines).id, 1);
  chooseStructure(2);
  assert.equal(shownStructure(lines).id, 2);
  assert.equal(shownStructure([lines[0]]).id, 1);
  assert.equal(shownStructure(null), undefined);
});

test('a card opens its structure, and no card does while changes are not saved', () => {
  const panel = document.createElement('aside');
  const opened = [];
  const paint = (unsaved) => paintStructures(panel, [line(1, 'Support'), line(2, 'Help', 'validated')], 1, unsaved, (id) => opened.push(id), () => {}, shelf([]));
  const cards = () => panel.querySelectorAll('button').filter((button) => button.dataset.structure);
  paint(false);
  assert.match(cards()[0].textContent, /Support.*Purpose of Support/);
  assert.ok(cards()[0].classList.contains('st-current'));
  cards()[1].click();
  assert.deepEqual(opened, [2]);
  assert.equal(panel.querySelector('.st-note'), null);
  paint(true);
  assert.ok(cards().every((card) => card.disabled));
  assert.ok(panel.querySelector('.st-note'));
});
