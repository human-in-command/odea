/*
 * Odea v2 — the user's interface, documents.js:
 * Thread documents rail loader (`loadDocuments`) and system-line document/deck openers.
 * Rail state/rendering lives in `documents-rail-store.js`; reading/remarks helpers live in
 * `documents-remarks.js`.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { api } from '../core/core.js';
import { threadId } from '../shell/state.js';
import { depositDocument, openingRef, presentLines } from './documents-pure.js';
import { lineDocument } from '../decks/decks-pure.js';
import { readWorksRail, setDocuments } from './documents-rail-store.js';

/**
 * @typedef {import('../../../tests/front/types/api.generated.js').Routes} Routes
 * @typedef {import('./documents-rail-store.js').RailEl} RailEl
 */

/**
 * Opens the documents layer of the thread on a reference.
 * @param {number} tid
 * @param {string} ref
 */
const openDocumentsScreen = (tid, ref) => import('./documents-screen.js').then((m) => m.openDocumentsScreen(tid, ref));

/**
 * Loads the documents and attachments of the thread and places the rail card.
 * @param {RailEl} rail
 * @param {{ id: number }} t
 */
export async function loadDocuments(rail, t) {
  /** @type {Routes['GET /api/v3/threads/{thread_id}/documents'] | undefined} */
  let docList;
  try {
    docList = await api('GET', `/api/v3/threads/${t.id}/documents?limit=200&order=recent`);
  } catch (e) {
    return;
  }
  /** @type {Promise<Routes['GET /api/v3/threads/{thread_id}/attachments'] | null>} */
  const attachmentsReply = api('GET', `/api/v3/threads/${t.id}/attachments?limit=200&order=recent`).catch(() => null);
  const [attachments, decks] = await Promise.all([attachmentsReply, readWorksRail(t.id)]);
  if (threadId !== t.id || !docList || !docList.items) return;
  setDocuments(rail, t.id, { ...docList, items: presentLines(docList.items) },
    attachments && { ...attachments, items: presentLines(attachments.items) }, decks);
}

// -- system-line openers leading to the document layer ------------------------------------

addEventListener('odea:document', async (ev) => {
  const { tid, message } = /** @type {CustomEvent} */ (ev).detail || {};
  if (!tid || !message) return;
  const ed = message.event_data || {};
  if (ed.deck_id) {
    const ref = openingRef(ed.document_id, ed.deck_id);
    if (ref) openDocumentsScreen(tid, ref);
    return;
  }
  let id = ed.document_id;
  let deckId = null;
  if (!id) {
    /** @type {Routes['GET /api/v3/threads/{thread_id}/documents'] | null} */
    const r = await api('GET', `/api/v3/threads/${tid}/documents?limit=200&order=recent`).catch(() => null);
    const items = presentLines(r && r.items);
    id = depositDocument(message, items);
    const found = items.find((d) => d.id === id);
    deckId = found && found.deck_id;
  }
  const ref = openingRef(id, deckId);
  if (ref) openDocumentsScreen(tid, ref);
});

addEventListener('odea:travail', async (ev) => {
  const { tid, message } = /** @type {CustomEvent} */ (ev).detail || {};
  if (!tid || !message) return;
  const ed = message.event_data || {};
  let id = ed.deck_id || ed.document_id;
  if (!id) {
    const r = await api('GET', `/api/v3/threads/${tid}/decks?limit=200`).catch(() => null);
    id = lineDocument(message, (r && r.items) || []);
  }
  if (id) openDocumentsScreen(tid, `t${id}`);
});
