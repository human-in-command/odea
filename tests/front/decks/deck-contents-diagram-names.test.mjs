import test from 'node:test';
import assert from 'node:assert/strict';
import { diagramName, diagramRanks } from '../../../web/js/decks/decks-table-pure.js';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';

setAppLanguage('fr');

const diagram = (id) => ({ id, type: 'text', content: '```mermaid\ngraph TD; A-->B\n```' });

test('the contents number untitled diagrams as the table does', () => {
  const blocks = [diagram(4), diagram(7), diagram(9)];
  const ranks = diagramRanks(blocks);
  assert.equal(diagramName(ranks.get(4)), 'Diagramme 1');
  assert.equal(diagramName(ranks.get(7)), 'Diagramme 2');
  assert.equal(diagramName(ranks.get(9)), 'Diagramme 3');
});

test('without a rank an untitled diagram keeps the plain name', () => {
  assert.equal(diagramName(), 'Diagramme');
});
