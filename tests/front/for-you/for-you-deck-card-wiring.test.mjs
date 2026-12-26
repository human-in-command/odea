import test from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

installDom();
globalThis.window.addEventListener ??= () => {};
globalThis.addEventListener ??= () => {};
globalThis.removeEventListener ??= () => {};
const { deckCard } = await import('../../../web/js/for-you/for-you-deck.js');

const card = (id, content) => ({ id, type: 'card', content, status: 'open', choices: [{ key: 'a', label: 'A' }] });
const image = (id, attachmentId, caption, panel = null) => ({ id, type: 'attachment', caption, panel,
  attachment: { id: attachmentId, type: 'image/png', name: `${attachmentId}.png` } });

test('the card shows the excerpt, its images with panel number and caption, and the remarks not sent', async () => {
  const { restore } = installDom();
  const realFetch = globalThis.fetch;
  const doc = { pending_remarks: 1, blocks: [card(1, 'Scope'), image(2, 11, 'Plan', 1), card(3, 'Budget'), image(4, 12, 'Vue', 3)] };
  globalThis.fetch = async () => ({ ok: true, status: 200, headers: { get: () => 'application/json' },
    json: async () => doc, text: async () => JSON.stringify(doc) });
  try {
    const entry = { request_id: -9, thread_id: 3, created_at: '2026-12-20T10:00:00Z',
      deck: { id: 9, thread_id: 3, thread_subject: 'Plan', title: 'A deck', author: 'writer', excerpt: 'Start of the text.',
        preview_attachment_ids: [11, 12], question: null, decisions: 2, round: 1, turn: 'human', nature: 'decide',
        to_review: 1, created_at: '2026-12-20T10:00:00Z' } };
    const card = deckCard(entry);
    for (let i = 0; i < 20 && !card.querySelector('.pt-dk-unsent').textContent; i++) await new Promise((r) => setTimeout(r, 0));
    assert.equal(card.querySelector('.pt-dk-excerpt').textContent, 'Start of the text.');
    assert.equal(card.querySelector('.pt-cbody .pt-dk-excerpt')?.textContent, 'Start of the text.');
    assert.ok(card.querySelector('.pt-cbody .pt-dk-thumbs'), 'thumbs live inside .pt-cbody for internal scrolling');
    const labels = card.querySelectorAll('.pt-dk-thumb-cap').map((c) => c.textContent);
    assert.deepEqual(labels, ['1 · Plan', '2 · Vue']);
    assert.equal(card.querySelector('.pt-dk-unsent').textContent, '1 comment not sent yet');
    assert.equal(card.querySelectorAll('.pt-dk-thumb').length, 2);
  } finally {
    globalThis.fetch = realFetch;
    restore();
  }
});

test('the deck excerpt strips raw markdown formatting', () => {
  const { restore } = installDom();
  const realFetch = globalThis.fetch;
  globalThis.fetch = async () => ({ ok: true, status: 200, headers: { get: () => 'application/json' },
    json: async () => ({ blocks: [] }), text: async () => '{}' });
  try {
    const entry = { request_id: -13, thread_id: 3, created_at: '2026-12-20T10:00:00Z',
      deck: { id: 13, thread_id: 3, thread_subject: 'Plan', title: 'Md deck', author: 'writer',
        excerpt: '## Heading\n**Bold** and `code`',
        preview_attachment_ids: [], question: null, decisions: 0, round: 1, turn: 'human', nature: 'read',
        to_review: 0, created_at: '2026-12-20T10:00:00Z' } };
    const card = deckCard(entry);
    const text = card.querySelector('.pt-dk-excerpt').textContent;
    assert.ok(!text.includes('##') && !text.includes('**'), `raw markdown leaked: ${text}`);
    assert.match(text, /Heading.*Bold.*code/);
  } finally {
    globalThis.fetch = realFetch;
    restore();
  }
});

test('ten images in the document: eight thumbnails and a "+2" tile, drawn once the document is read', async () => {
  const { restore } = installDom();
  const realFetch = globalThis.fetch;
  const blocks = [card(1, 'Scope'), ...Array.from({ length: 10 }, (_, i) => image(10 + i, 100 + i, `c${i}`, 1))];
  const doc = { pending_remarks: 0, blocks };
  globalThis.fetch = async () => ({ ok: true, status: 200, headers: { get: () => 'application/json' },
    json: async () => doc, text: async () => JSON.stringify(doc) });
  try {
    const entry = { request_id: -10, thread_id: 3, created_at: '2026-12-20T10:00:00Z',
      deck: { id: 10, thread_id: 3, thread_subject: 'Plan', title: 'A deck', author: 'writer', excerpt: '',
        preview_attachment_ids: [], question: null, decisions: 0, round: 1, turn: 'human', nature: 'decide',
        to_review: 1, created_at: '2026-12-20T10:00:00Z' } };
    const card = deckCard(entry);
    for (let i = 0; i < 20 && card.querySelectorAll('.pt-dk-thumb').length < 9; i++) await new Promise((r) => setTimeout(r, 0));
    const cells = card.querySelectorAll('.pt-dk-thumb');
    assert.equal(cells.length, 9);
    assert.equal(cells[8].textContent, '+ 2');
    assert.equal(cells[0].querySelector('.pt-dk-thumb-cap').textContent, '1 · c0');
  } finally {
    globalThis.fetch = realFetch;
    restore();
  }
});

test('the card is tall with images, and a failing image keeps its place with its button', async () => {
  const { restore } = installDom();
  const realFetch = globalThis.fetch;
  const calls = [];
  const pushed = [];
  const realLocation = globalThis.location;
  const realHistory = globalThis.history;
  globalThis.location = { pathname: '/', search: '', hash: '', href: '/' };
  globalThis.history = { pushState: (_s, _t, url) => pushed.push(String(url)), replaceState: () => {} };
  const realDispatch = globalThis.dispatchEvent;
  globalThis.dispatchEvent = () => true;
  globalThis.fetch = async (url) => { calls.push(String(url)); return { ok: false, status: 404, headers: { get: () => 'text/plain' },
    json: async () => ({}), text: async () => '' }; };
  try {
    const entry = { request_id: -11, thread_id: 3, created_at: '2026-12-20T10:00:00Z',
      deck: { id: 11, thread_id: 3, thread_subject: 'Plan', title: 'A deck', author: 'writer', excerpt: '',
        preview_attachment_ids: [11, 12], question: null, decisions: 0, round: 1, turn: 'human', nature: 'decide',
        to_review: 1, created_at: '2026-12-20T10:00:00Z' } };
    const card = deckCard(entry);
    assert.equal(card.classList.contains('tall'), true);
    for (let i = 0; i < 20 && card.querySelectorAll('.pt-dk-thumb-missing').length < 2; i++) await new Promise((r) => setTimeout(r, 0));
    assert.equal(card.querySelectorAll('.pt-dk-thumb-missing').length, 2);
    assert.equal(card.querySelectorAll('.pt-dk-thumb').length, 2);
    const open = card.querySelector('.pt-dk-thumb-open');
    open.dispatchEvent({ type: 'click' });
    assert.deepEqual(pushed, ['/threads/3/doc/t11']);
  } finally {
    globalThis.fetch = realFetch;
    globalThis.location = realLocation;
    globalThis.history = realHistory;
    restore();
  }
});

test('a thumbnail already drawn stays the same element when the document brings more', async () => {
  const { restore } = installDom();
  const realFetch = globalThis.fetch;
  const blocks = [card(1, 'Scope'), ...Array.from({ length: 10 }, (_, i) => image(10 + i, 100 + i, `c${i}`, 1))];
  const doc = { pending_remarks: 0, blocks };
  globalThis.fetch = async () => ({ ok: true, status: 200, headers: { get: () => 'application/json' },
    json: async () => doc, text: async () => JSON.stringify(doc) });
  try {
    const entry = { request_id: -12, thread_id: 3, created_at: '2026-12-20T10:00:00Z',
      deck: { id: 12, thread_id: 3, thread_subject: 'Plan', title: 'A deck', author: 'writer', excerpt: '',
        preview_attachment_ids: [100, 101], question: null, decisions: 0, round: 1, turn: 'human', nature: 'decide',
        to_review: 1, created_at: '2026-12-20T10:00:00Z' } };
    const card = deckCard(entry);
    const first = card.querySelectorAll('.pt-dk-thumb')[0];
    for (let i = 0; i < 20 && card.querySelectorAll('.pt-dk-thumb').length < 9; i++) await new Promise((r) => setTimeout(r, 0));
    assert.equal(card.querySelectorAll('.pt-dk-thumb').length, 9);
    assert.equal(card.querySelectorAll('.pt-dk-thumb')[0], first);
  } finally {
    globalThis.fetch = realFetch;
    restore();
  }
});
