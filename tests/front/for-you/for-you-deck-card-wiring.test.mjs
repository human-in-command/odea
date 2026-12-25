import test from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

installDom();
globalThis.window.addEventListener ??= () => {};
globalThis.addEventListener ??= () => {};
globalThis.removeEventListener ??= () => {};
const { deckCard } = await import('../../../web/js/for-you/for-you-deck.js');

const section = (id, heading) => ({ id, type: 'section', heading, archived: false });
const image = (id, attachmentId, caption, panel = null) => ({ id, type: 'attachment', caption, panel,
  attachment: { id: attachmentId, type: 'image/png', name: `${attachmentId}.png` } });

test('the card shows the excerpt, its images with panel number and caption, and the remarks not sent', async () => {
  const { restore } = installDom();
  const realFetch = globalThis.fetch;
  const doc = { pending_remarks: 1, blocks: [section(1, 'Scope'), image(2, 11, 'Plan'), section(3, 'Budget'), image(4, 12, 'Vue', 3)] };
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
    const labels = card.querySelectorAll('.pt-dk-thumb-cap').map((c) => c.textContent);
    assert.deepEqual(labels, ['1 · Plan', '2 · Vue']);
    assert.equal(card.querySelector('.pt-dk-unsent').textContent, '1 comment not sent yet');
    assert.equal(card.querySelectorAll('.pt-dk-thumb').length, 2);
  } finally {
    globalThis.fetch = realFetch;
    restore();
  }
});
