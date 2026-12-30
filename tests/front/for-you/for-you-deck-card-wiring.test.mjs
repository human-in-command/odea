import nodeTest from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

let deckCard;

function test(name, fn) {
  return nodeTest(name, async (t) => {
    const prevAdd = Object.getOwnPropertyDescriptor(globalThis, 'addEventListener');
    const prevRemove = Object.getOwnPropertyDescriptor(globalThis, 'removeEventListener');
    const { restore } = installDom();
    globalThis.addEventListener ??= () => {};
    globalThis.removeEventListener ??= () => {};
    const { chooseLanguage } = await import('../../../web/js/i18n/i18n.ts');
    await chooseLanguage('en');
    ({ deckCard } = await import('../../../web/js/for-you/for-you-deck.ts'));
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
        preview_attachment_ids: [11, 12], question: null, decisions: 2, round: 1, reader: { state: 'to_answer', remaining: 1, unread: false }, nature: 'decide',
        created_at: '2026-12-20T10:00:00Z' } };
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
        preview_attachment_ids: [], question: null, decisions: 0, round: 1, reader: { state: 'to_answer', remaining: 1, unread: false }, nature: 'read',
        created_at: '2026-12-20T10:00:00Z' } };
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
        preview_attachment_ids: [], question: null, decisions: 0, round: 1, reader: { state: 'to_answer', remaining: 1, unread: false }, nature: 'decide',
        created_at: '2026-12-20T10:00:00Z' } };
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
        preview_attachment_ids: [11, 12], question: null, decisions: 0, round: 1, reader: { state: 'to_answer', remaining: 1, unread: false }, nature: 'decide',
        created_at: '2026-12-20T10:00:00Z' } };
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
        preview_attachment_ids: [100, 101], question: null, decisions: 0, round: 1, reader: { state: 'to_answer', remaining: 1, unread: false }, nature: 'decide',
        created_at: '2026-12-20T10:00:00Z' } };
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

test('an image-less deck paints an explicit loading placeholder before hydration and removes it once panels arrive', async () => {
  const { restore } = installDom();
  const realFetch = globalThis.fetch;
  let resolveFetch;
  const doc = { blocks: [card(1, 'Audio take 1'), card(2, 'Audio take 2')] };
  globalThis.fetch = () => new Promise((r) => {
    resolveFetch = () => r({ ok: true, status: 200, headers: { get: () => 'application/json' },
      json: async () => doc, text: async () => JSON.stringify(doc) });
  });
  try {
    const entry = { request_id: -14, thread_id: 3, created_at: '2026-12-20T10:00:00Z',
      deck: { id: 14, thread_id: 3, thread_subject: 'Audio', title: 'Voiceover', author: 'writer', excerpt: '',
        preview_attachment_ids: [], question: null, decisions: 2, round: 1, reader: { state: 'to_answer', remaining: 1, unread: false }, nature: 'decide',
        created_at: '2026-12-20T10:00:00Z' } };
    const cardEl = deckCard(entry);
    assert.equal(cardEl.classList.contains('is-loading'), true);
    assert.equal(cardEl.getAttribute('aria-busy'), 'true');
    const loading = cardEl.querySelector('.pt-cbody .pt-dk-loading');
    assert.ok(loading, 'renders explicit loading placeholder inside .pt-cbody before hydration');
    assert.equal(loading.querySelector('.pt-dk-loading-label').textContent, 'Loading panels…');
    assert.equal(loading.querySelectorAll('.pt-dk-skel-row').length, 2);

    for (let i = 0; i < 10 && !resolveFetch; i++) await new Promise((r) => setTimeout(r, 0));
    resolveFetch();
    for (let i = 0; i < 20 && cardEl.querySelector('.pt-dk-loading'); i++) await new Promise((r) => setTimeout(r, 0));
    assert.equal(cardEl.querySelector('.pt-dk-loading'), null);
    assert.equal(cardEl.classList.contains('is-loading'), false);
    assert.notEqual(cardEl.getAttribute('aria-busy'), 'true');
    assert.equal(cardEl.querySelectorAll('.pt-dk-panel').length, 2);
  } finally {
    globalThis.fetch = realFetch;
    restore();
  }
});

test('re-rendering a deck with the same deckSignature reuses cached detail synchronously without re-fetching, and refetches when signature changes', async () => {
  const { restore } = installDom();
  const realFetch = globalThis.fetch;
  let fetches = 0;
  let round = 1;
  globalThis.fetch = async () => {
    fetches += 1;
    const doc = { blocks: [card(1, `Round ${round} panel`)] };
    return { ok: true, status: 200, headers: { get: () => 'application/json' },
      json: async () => doc, text: async () => JSON.stringify(doc) };
  };
  try {
    const baseDeck = { id: 15, thread_id: 3, thread_subject: 'Plan', title: 'Cached deck', author: 'writer', excerpt: '',
      preview_attachment_ids: [], question: null, decisions: 1, round: 1, reader: { state: 'to_answer', remaining: 1, unread: false }, nature: 'decide',
      created_at: '2026-12-20T10:00:00Z', ready_at: '2026-12-20T10:00:00Z' };
    const first = deckCard({ request_id: -15, thread_id: 3, created_at: '2026-12-20T10:00:00Z', deck: baseDeck });
    for (let i = 0; i < 20 && first.querySelector('.pt-dk-loading'); i++) await new Promise((r) => setTimeout(r, 0));
    assert.equal(fetches, 1);

    const sameSig = deckCard({ request_id: -15, thread_id: 3, created_at: '2026-12-20T10:00:00Z',
      deck: { ...baseDeck } });
    assert.equal(fetches, 1, 'unchanged deckSignature does not re-fetch');
    assert.equal(sameSig.querySelector('.pt-dk-loading'), null, 'hydrated synchronously from cache without loading flash');
    assert.equal(sameSig.querySelector('.pt-dk-ptitle').textContent, 'Round 1 panel');

    round = 2;
    const nextSig = deckCard({ request_id: -15, thread_id: 3, created_at: '2026-12-20T10:00:00Z',
      deck: { ...baseDeck, round: 2 } });
    assert.ok(nextSig.querySelector('.pt-dk-loading'), 'new signature shows loading while fetching');
    for (let i = 0; i < 20 && nextSig.querySelector('.pt-dk-loading'); i++) await new Promise((r) => setTimeout(r, 0));
    assert.equal(fetches, 2);
    assert.equal(nextSig.querySelector('.pt-dk-ptitle').textContent, 'Round 2 panel');
  } finally {
    globalThis.fetch = realFetch;
    restore();
  }
});

test('a failing deck detail fetch still clears the loading placeholder', async () => {
  const { restore } = installDom();
  const realFetch = globalThis.fetch;
  globalThis.fetch = async () => ({ ok: false, status: 500, headers: { get: () => 'text/plain' },
    json: async () => ({}), text: async () => '' });
  try {
    const cardEl = deckCard({ request_id: -16, thread_id: 3, created_at: '2026-12-20T10:00:00Z',
      deck: { id: 16, thread_id: 3, thread_subject: 'Plan', title: 'Broken fetch', author: 'writer', excerpt: '',
        preview_attachment_ids: [], question: null, decisions: 1, round: 1, reader: { state: 'to_answer', remaining: 1, unread: false }, nature: 'decide',
        created_at: '2026-12-20T10:00:00Z' } });
    assert.ok(cardEl.querySelector('.pt-dk-loading'));
    for (let i = 0; i < 20 && cardEl.querySelector('.pt-dk-loading'); i++) await new Promise((r) => setTimeout(r, 0));
    assert.equal(cardEl.querySelector('.pt-dk-loading'), null);
    assert.equal(cardEl.classList.contains('is-loading'), false);
  } finally {
    globalThis.fetch = realFetch;
    restore();
  }
});
