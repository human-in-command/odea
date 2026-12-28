
import { api } from '../core/core.js';
import { threadId } from '../shell/state.js';
import { depositDocument, openingRef, presentLines } from './documents-pure.ts';
import { lineDocument } from '../decks/decks-pure.ts';
import { readWorksRail, setDocuments } from './documents-rail-store.ts';

export type Routes = import('../../../tests/front/types/api.generated.js').Routes;
export type RailEl = import('./documents-rail-store.ts').RailEl;

const openDocumentsScreen = (tid: number, ref: string) => import('./documents-screen.ts').then((m) => m.openDocumentsScreen(tid, ref));

export async function loadDocuments(rail: RailEl, t: { id: number }) {
  let docList: Routes['GET /api/v3/threads/{thread_id}/documents'] | undefined;
  try {
    docList = await api('GET', `/api/v3/threads/${t.id}/documents?limit=200&order=recent`);
  } catch (e) {
    return;
  }
  const attachmentsReply: Promise<Routes['GET /api/v3/threads/{thread_id}/attachments'] | null> = api('GET', `/api/v3/threads/${t.id}/attachments?limit=200&order=recent`).catch(() => null);
  const [attachments, decks] = await Promise.all([attachmentsReply, readWorksRail(t.id)]);
  if (threadId !== t.id || !docList || !docList.items) return;
  setDocuments(rail, t.id, { ...docList, items: presentLines(docList.items) },
    attachments && { ...attachments, items: presentLines(attachments.items) }, decks);
}

addEventListener('odea:document', async (ev) => {
  const { tid, message } = (ev as CustomEvent).detail || {};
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
    const r: Routes['GET /api/v3/threads/{thread_id}/documents'] | null = await api('GET', `/api/v3/threads/${tid}/documents?limit=200&order=recent`).catch(() => null);
    const items = presentLines(r && r.items);
    id = depositDocument(message, items);
    const found = items.find((d) => d.id === id);
    deckId = found && found.deck_id;
  }
  const ref = openingRef(id, deckId);
  if (ref) openDocumentsScreen(tid, ref);
});

addEventListener('odea:travail', async (ev) => {
  const { tid, message } = (ev as CustomEvent).detail || {};
  if (!tid || !message) return;
  const ed = message.event_data || {};
  let id = ed.deck_id || ed.document_id;
  if (!id) {
    id = lineDocument(message, (((await readWorksRail(tid)) || []) as Parameters<typeof lineDocument>[1]));
  }
  if (id) openDocumentsScreen(tid, `t${id}`);
});
