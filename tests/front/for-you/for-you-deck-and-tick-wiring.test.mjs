// Deck panels and the grey tick, wired on a fake DOM (#2360).
import test from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

const listened = [];
installDom();
globalThis.window.addEventListener = (type) => listened.push(type);
globalThis.addEventListener ??= (type) => listened.push(type);
globalThis.removeEventListener ??= () => {};
const { dressCard, fitCard } = await import('../../../web/js/for-you/for-you-card.js');
const { deckCard } = await import('../../../web/js/for-you/for-you-deck.js');
const { pastCard } = await import('../../../web/js/for-you/for-you-past-card.js');
await import('../../../web/js/for-you/for-you-frieze.js');

const card = (id, content, options = null) => ({ id, type: 'card', content, status: 'open', choices: (options || ['A']).map((label, key) => ({ key: String(key), label })) });
const text = (id, content) => ({ id, type: 'text', content });

test('the panel list of a deck sits in the answer column of its wide card', () => {
  const { dom, restore } = installDom();
  try {
    const article = dom.makeEl('article');
    article.classList.add('pt-card');
    const title = dom.makeEl('h2');
    title.classList.add('pt-ctitle');
    const body = dom.makeEl('div');
    body.classList.add('pt-cbody');
    const panels = dom.makeEl('ul');
    panels.classList.add('pt-dk-panels');
    article.appendChild(title);
    article.appendChild(body);
    article.appendChild(panels);
    dressCard(article, undefined);
    const side = article.querySelector('.pt-oc-side');
    assert.ok(side, 'the answer column exists');
    assert.equal(panels.parentNode, side, 'the panel list moved to the answer column');
    assert.equal(body.parentNode.classList.contains('pt-oc-text'), true, 'the text stays on the left');
  } finally {
    restore();
  }
});

test('the panels are listed once the document is read, and the screen is told so', async () => {
  const { dom, restore } = installDom();
  const told = [];
  const realFetch = globalThis.fetch;
  const doc = { blocks: [card(1, 'Scope?', ['A', 'B']), text(2, 'Budget')] };
  globalThis.fetch = async () => ({ ok: true, status: 200, headers: { get: () => 'application/json' },
    json: async () => doc, text: async () => JSON.stringify(doc) });
  globalThis.window.dispatchEvent = (ev) => told.push(ev.type);
  try {
    const entry = { request_id: -9, thread_id: 3, created_at: '2026-12-20T10:00:00Z',
      deck: { id: 9, thread_id: 3, thread_subject: 'Plan', title: 'A deck', author: 'writer',
        question: null, decisions: 2, round: 1, turn: 'human', nature: 'decide', to_review: 1,
        created_at: '2026-12-20T10:00:00Z' } };
    const card = deckCard(entry);
    for (let i = 0; i < 20 && !told.length; i++) await new Promise((r) => setTimeout(r, 0));
    const rows = card.querySelectorAll('.pt-dk-panel');
    assert.deepEqual(rows.map((li) => li.querySelector('.pt-dk-ptitle').textContent), ['Scope?', 'Budget']);
    assert.equal(rows[0].querySelector('.pt-dk-pchoices').textContent, '2 choices');
    assert.equal(rows[1].querySelector('.pt-dk-pchoices').classList.contains('faint'), true);
    assert.deepEqual(told, ['pt-boards-read'], 'the screen is asked to measure the card again');
  } finally {
    globalThis.fetch = realFetch;
    restore();
  }
});

test('an answer settled by an automatic rule is ticked in the grey of the automatic answers', () => {
  const { dom, restore } = installDom();
  try {
    const item = { request_id: 701, thread_id: 10, thread_subject: 'Test', author_handle: 'gemini@host',
      content: 'Pick an option', options: ['Option A', 'Option B'], created_at: '2026-12-04T05:00:00Z',
      answered_at: '2026-12-04T06:00:00Z', answer_options: [1],
      auto: { status: 'sent', option: 1, sent_at: '2026-12-04T06:00:00Z' } };
    const card = pastCard(item);
    const chosen = card.querySelector('.pt-copt.chosen');
    assert.ok(chosen, 'the chosen answer is marked');
    assert.equal(chosen.classList.contains('by-auto'), true);
    assert.equal(chosen.querySelector('.pt-k').textContent, '✓');
    const other = card.querySelectorAll('.pt-copt').find((o) => !o.classList.contains('chosen'));
    assert.equal(other.querySelector('.pt-k').textContent, 'A');
  } finally {
    restore();
  }
});

test('the wide screen listens for the panel-read event that draws the open card again', () => {
  assert.ok(listened.includes('pt-boards-read'), 'the screen listens for the event of the panel list');
});

test('an open card whose panel list is filled is measured again and grows to hold it', () => {
  const { dom, restore } = installDom();
  try {
    const card = dom.makeEl('article');
    card.classList.add('pt-card', 'pt-fr-shown');
    const body = dom.makeEl('div');
    body.classList.add('pt-cbody');
    card.appendChild(body);
    Object.defineProperty(card, 'scrollHeight', { get: () => 300 + 22 * card.querySelectorAll('.pt-dk-panel').length });
    const layout = { zone: 660, narrow: false, cardWidth: 700 };
    const before = fitCard(card, layout);
    const panels = dom.makeEl('ul');
    panels.classList.add('pt-dk-panels');
    for (let i = 0; i < 13; i++) {
      const li = dom.makeEl('li');
      li.classList.add('pt-dk-panel');
      li.textContent = `Panel ${i + 1}`;
      panels.appendChild(li);
    }
    card.appendChild(panels);
    const after = fitCard(card, layout);
    assert.equal(before, 452);
    assert.equal(after, 586, 'the card holds the thirteen panels: its height follows the content');
  } finally {
    restore();
  }
});
