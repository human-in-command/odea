import { test } from 'node:test';
import assert from 'node:assert/strict';
import { installFakeDom } from '../decks/fake-dom.mjs';

installFakeDom(() => ({ body: {} }));
const view = document.createElement('section');
view.id = 'view-structures';
document.body.appendChild(view);

const { aimStructure, loadStructures } = await import('../../../web/js/structures/structures.ts');
const { shownStructure } = await import('../../../web/js/structures/structure-catalog-pure.ts');
const { source } = await import('../../../web/js/structures/structure-source.ts');
const { server } = await import('./structure-memory.mjs');

const live = { id: 1, name: 'Delivery', state: 'draft', version: 1 };
const gone = { id: 2, name: 'Support client', state: 'validated', version: 3, archived_at: '2027-01-01T10:00:00Z' };
let listed = [];
Object.assign(source, {
  load: async () => (shownStructure(listed) ? server.view : null),
  archiveReason: async () => 'merged into Delivery',
});

const settle = () => new Promise((done) => setImmediate(done));
async function follow(id) {
  aimStructure(id, 5);
  await loadStructures();
  await settle();
}
const shelf = () => view.querySelectorAll('button').find((button) => button.dataset.act === 'shelf');
const card = () => view.querySelectorAll('li').find((line) => line.dataset.archived === '2');

test('with every structure archived, the link unfolds the shelf of the empty sheet', async () => {
  listed = [gone];
  await loadStructures();
  assert.equal(shelf().getAttribute('aria-expanded'), 'false');
  await follow(2);
  assert.equal(shelf().getAttribute('aria-expanded'), 'true');
  assert.match(card().textContent, /Support client.*merged into Delivery/);
  shelf().click();
});

test('the link of a live structure opens its drawing, with no list', async () => {
  listed = [live, gone];
  await follow(1);
  assert.equal(view.querySelector('.st-panel').hidden, true);
});

test('the link of an archived structure opens the list, shelf unfolded on it', async () => {
  await follow(2);
  assert.equal(view.querySelector('.st-panel').hidden, false);
  assert.equal(shelf().getAttribute('aria-expanded'), 'true');
  assert.match(card().textContent, /Support client.*merged into Delivery/);
  view.querySelector('.st-close').click();
  await loadStructures();
  assert.equal(view.querySelector('.st-panel').hidden, true);
});
