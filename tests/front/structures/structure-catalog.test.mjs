import { test } from 'node:test';
import assert from 'node:assert/strict';
import { installFakeDom } from '../decks/fake-dom.mjs';

installFakeDom(() => ({ body: {} }));
const view = document.createElement('section');
view.id = 'view-structures';
document.body.appendChild(view);

const { chooseStructure, shownStructure } = await import('../../../web/js/structures/structure-catalog-pure.ts');
const { paintStructures } = await import('../../../web/js/structures/structure-catalog.ts');

const line = (id, name, state = 'draft') => ({ id, name, state, version: id, purpose: `Purpose of ${name}` });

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
  const paint = (unsaved) => paintStructures(panel, [line(1, 'Support'), line(2, 'Help', 'validated')], 1, unsaved, (id) => opened.push(id), () => {});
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
