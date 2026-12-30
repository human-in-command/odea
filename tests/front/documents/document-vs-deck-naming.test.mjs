
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const js = (f) => fileURLToPath(new URL(`../../../web/js/${f}`, import.meta.url));
const D = await import(js('documents/documents-pure.ts'));
const T = await import(js('decks/decks-pure.ts'));
const V = await import(js('documents/all-documents-pure.ts'));
const P = await import(js('for-you/for-you-pure.ts'));

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

cas('unified model: every document (to read or to decide, 1 or N panels) uses "document"', () => {
  assert.equal(D.readKind({ id: 145, nature: 'decide', block_count: 1 }), 'document');
  assert.equal(D.readKind({ id: 140, nature: 'read', block_count: 6 }), 'document');
  assert.equal(D.readKind({ id: 141, nature: 'read', block_count: 1 }), 'document');
  assert.equal(D.readKind({ id: 9, nature: 'read', block_count: 0 }), 'document');
  assert.equal(D.readKind({ genre: 'travail', nature: 'read', blocks: 2 }), 'document');
  assert.equal(D.readKind({ genre: 'travail', nature: 'read', blocks: 1 }), 'document');
  assert.equal(D.readKind({ genre: 'travail', blocks: 1 }), 'document');
  assert.equal(D.readKind({ genre: 'texte' }), 'document');
  assert.equal(D.readKind({ nature: 'decide' }), 'document');
  assert.equal(D.readKind({ nature: 'read' }), 'document');
  assert.equal(D.readKind(null), 'document');
});

cas('articles follow the unified Document noun regardless of mode or panel count', () => {
  const a = D.wordsOf({ nature: 'decide' });
  const d = D.wordsOf({ nature: 'read', block_count: 1 });
  assert.deepEqual([a.ce, a.Ce, a.le, a.du, a.au, a.Noun], ['ce document', 'Ce document', 'le document',
    'du document', 'au document', 'Document']);
  assert.deepEqual([d.ce, d.Ce, d.le, d.du, d.au, d.Noun], ['ce document', 'Ce document', 'le document',
    'du document', 'au document', 'Document']);
});

cas('the sign states what is being read in its tooltip', () => {
  const asked = { reader: { state: 'to_answer', remaining: 2 } };
  assert.equal(D.documentSign('decide', asked).aide, 'document à trancher, 2 panneaux à voir');
  assert.equal(D.documentSign('read').aide, 'document à lire');
  assert.equal(D.documentSign('read', { reader: { state: 'filed' }, state: 'filed', comment: 'read' }).aide, 'document lu, hors de ta liste');
  assert.equal(D.lineHelp({ genre: 'travail', title: 'Vague 2', nature: 'read', blocks: 6 }), 'Vague 2 — document à lire');
  assert.equal(D.lineHelp({ genre: 'travail', title: 'Plan', nature: 'read', blocks: 1 }), 'Plan — document à lire');
});

cas('Documents view marks each line uniformly as document, empty state says no documents', () => {
  const t = V.line({ id: 5, thread_id: 152, title: 'Arbitrage', thread_subject: 'Demo', nature: 'decide', reader: { state: 'to_answer', remaining: 5 } });
  const l = V.line({ id: 141, thread_id: 140, title: 'Plan', thread_subject: 'Refonte', nature: 'read' });
  assert.equal(t.genre, 'document');
  assert.equal(l.genre, 'document');
  assert.equal(t.aide, 'document à trancher, 5 panneaux à voir');
  assert.equal(V.emptyLabel({}), 'Aucun document.');
});

cas('Documents view: multi-panel read documents stay documents, mode drives read vs decide', () => {
  const item = { id: 140, thread_id: 140, title: 'Vague 2', thread_subject: 'Refonte', nature: 'read' };
  const vague = V.line({ ...item, blocks: 6 });
  assert.equal(vague.genre, 'document');
  assert.equal(vague.aide, 'document à lire');
  assert.equal(vague.lecture, true);
  assert.equal(V.line({ ...item, blocks: 1 }).genre, 'document');
  assert.equal(V.line({ ...item, blocks: 0 }).genre, 'document');
  assert.equal(V.line(item).genre, 'document');
  assert.equal(V.line({ ...item, blocks: null }).aide, 'document à lire');
  assert.equal(V.line({ ...item, nature: 'decide', blocks: 1 }).genre, 'document');
  assert.equal(V.line({ ...item, nature: 'decide', blocks: 1 }).lecture, false);
});

cas('For you: an API document stays "document" regardless of panel count', () => {
  const vague = { id: 140, thread_id: 140, title: 'Vague 2', nature: 'read', blocks: 6 };
  const plan = { id: 141, thread_id: 140, title: 'Plan', nature: 'read', blocks: 1 };
  assert.equal(D.wordsOf(vague).noun, 'document');
  assert.equal(D.wordsOf(plan).noun, 'document');
  const { blocks, ...sans } = vague;
  assert.equal(D.wordsOf(sans).noun, 'document');
});

cas('refusals name what is being written', () => {
  const e = { status: 409, body: { error: 'document_archived' } };
  assert.equal(D.archivedDocumentMessage(e), 'Ce document est archivé. Restaure-le pour y écrire.');
  assert.equal(D.archivedDocumentMessage(e, D.WORDS.document), 'Ce document est archivé. Restaure-le pour y écrire.');
  assert.equal(T.correctionRefusal(e, D.WORDS.document), 'Ce document est archivé : restaure-le pour l’écrire.');
  assert.equal(T.correctionRefusal({ status: 409, body: { error: 'thread_closed' } }), 'Le fil est fermé : le document ne s’écrit plus.');
  assert.equal(T.filingRefusal({ status: 409, body: { error: 'document_archived' } }),
    'Ce document est archivé : restaure-le pour le ranger.');
  assert.match(T.depositRefusal(e, 'photo.png'), /ce document est archivé/);
});

console.log(`${n - echecs}/${n} cas`);
if (echecs) throw new Error(`${echecs} failure(s)`);
