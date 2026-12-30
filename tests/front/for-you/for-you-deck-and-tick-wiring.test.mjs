// Deck panels and the grey tick, wired on a fake DOM (#2360).
import nodeTest from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

let dressCard, fitCard, deckCard, pastCard;

function test(name, fn) {
  return nodeTest(name, async (t) => {
    const prevAdd = Object.getOwnPropertyDescriptor(globalThis, 'addEventListener');
    const prevRemove = Object.getOwnPropertyDescriptor(globalThis, 'removeEventListener');
    const { restore } = installDom();
    globalThis.addEventListener ??= () => {};
    globalThis.removeEventListener ??= () => {};
    const { chooseLanguage } = await import('../../../web/js/i18n/i18n.ts');
    await chooseLanguage('en');
    ({ dressCard, fitCard } = await import('../../../web/js/for-you/for-you-card-dress.ts'));
    ({ deckCard } = await import('../../../web/js/for-you/for-you-deck.ts?world=for-you-deck-and-tick'));
    ({ pastCard } = await import('../../../web/js/for-you/for-you-past-card.ts'));
    try {
      return await fn(t);
    } finally {
      await chooseLanguage('fr');
      restore();
      if (prevAdd) Object.defineProperty(globalThis, 'addEventListener', prevAdd);
      else delete globalThis.addEventListener;
      if (prevRemove) Object.defineProperty(globalThis, 'removeEventListener', prevRemove);
      else delete globalThis.removeEventListener;
    }
  });
}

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
        question: null, decisions: 2, round: 1, reader: { state: 'to_answer', remaining: 1, unread: false }, nature: 'decide',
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

test('the card of a next version counts and pictures only what that version shows', async () => {
  const { restore } = installDom();
  const realFetch = globalThis.fetch;
  const panel = (id, content) => ({ id, type: 'card', content, status: 'open', choices: [{ key: 'a', label: 'A' }] });
  const image = (id, attachmentId, of) => ({ id, type: 'attachment', caption: `c${attachmentId}`, panel: of,
    attachment: { id: attachmentId, type: 'image/png', name: `${attachmentId}.png` } });
  const read = async (blocks, hidden, round = 1) => {
    const told = [];
    const doc = { blocks, version_view: { since: 1, hidden, removed: [] } };
    globalThis.fetch = async () => ({ ok: true, status: 200, headers: { get: () => 'application/json' },
      json: async () => doc, text: async () => JSON.stringify(doc) });
    globalThis.window.dispatchEvent = (ev) => told.push(ev.type);
    const card = deckCard({ request_id: -9, thread_id: 3, created_at: '2026-12-20T10:00:00Z',
      deck: { id: 9, thread_id: 3, title: 'A deck', round, decisions: 1, nature: 'decide', preview_attachment_ids: [11] } });
    for (let i = 0; i < 20 && !told.length; i++) await new Promise((r) => setTimeout(r, 0));
    return { titles: card.querySelectorAll('.pt-dk-ptitle').map((n) => n.textContent),
      images: card.querySelectorAll('.pt-dk-thumb-cap').map((n) => n.textContent) };
  };
  try {
    const old = [panel(1, 'Scope'), image(2, 11, 1)];
    assert.deepEqual(await read([...old, panel(3, 'Budget'), image(4, 12, 3)], [1, 2], 1),
      { titles: ['Budget'], images: ['1 · c12'] });
    assert.deepEqual(await read([...old, panel(3, 'Budget')], [1, 2], 2), { titles: ['Budget'], images: [] });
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

test('the wide screen listens for the panel-read event that draws the open card again', async () => {
  const { restore } = installDom();
  const listened = [];
  globalThis.window.addEventListener = (type) => listened.push(type);
  try {
    await import('../../../web/js/for-you/for-you-frieze.ts?world=for-you-deck-and-tick');
    assert.ok(listened.includes('pt-boards-read'), 'the screen listens for the event of the panel list');
  } finally {
    restore();
  }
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
