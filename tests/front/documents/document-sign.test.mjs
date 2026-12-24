// Pure unit tests: the sign of a document says what remains — "à trancher · N",
// "tranché", "à lire" — according to `nature` and `a_voir`; without `a_voir` (older
// server), the former sign. The thread card, the Documents view and the document
// screen all go through `signeDocument`.
//
// COMMAND (from the repository root):
//   node tests/front/documents/document-sign.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const js = (f) => fileURLToPath(new URL(`../../../web/js/${f}`, import.meta.url));
let D; let T; let P;
try {
  D = await import(js('documents/documents-pure.js'));
  T = await import(js('documents/all-documents-pure.js'));
  P = await import(js('decks/decks-pure.js'));
} catch (e) { console.error(`ÉCHEC : ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

cas('to decide: remaining count after middle dot', () => {
  assert.deepEqual(D.documentSign('decide', 3),
    { libelle: 'à trancher · 3', classe: 'trancher', aide: 'assemblage à trancher, 3 blocs à voir' });
  assert.equal(D.documentSign('decide', 1).aide, 'assemblage à trancher, 1 bloc à voir');
});

cas('nothing left to review: "tranché" with its own class', () => {
  assert.deepEqual(D.documentSign('decide', 0),
    { libelle: 'tranché', classe: 'tranche', aide: 'assemblage tranché, plus rien à voir' });
});

cas('without to_review (older server) or invalid value: "à trancher" as before', () => {
  for (const x of [undefined, null, '', '2', -1, 1.5, NaN]) {
    assert.deepEqual(D.documentSign('decide', x),
      { libelle: 'à trancher', classe: 'trancher', aide: 'assemblage à trancher, bloc par bloc' }, String(x));
  }
});

cas('to read: "à lire", even with to_review', () => {
  for (const x of [undefined, 0, 4]) {
    assert.deepEqual(D.documentSign('read', x), { libelle: 'à lire', classe: 'lire', aide: 'document à lire' });
  }
});

const RIEN = { added: 0, modified: 0, remarks: 0, replies: 0 };

cas('to read, opened and nothing new since: "lu"', () => {
  assert.deepEqual(D.documentSign('read', 0, { seen_at: '2026-10-10T09:55:42Z', news: RIEN }),
    { libelle: 'lu', classe: 'lu', aide: 'document lu, rien de neuf depuis' });
  assert.equal(D.documentSign('read', 0, { seen_at: '2026-10-10T09:55:42Z' }).libelle, 'lu');
});

cas('to read, never opened, news since, or unknown: "à lire"', () => {
  for (const vu of [undefined, null, {}, { seen_at: null, news: RIEN },
    { seen_at: '2026-10-10T09:55:42Z', news: { ...RIEN, added: 1 } }]) {
    assert.equal(D.documentSign('read', 0, vu).libelle, 'à lire', JSON.stringify(vu));
  }
});

cas('"lu" only applies to a to-read document', () => {
  assert.equal(D.documentSign('decide', 2, { seen_at: '2026-10-10T09:55:42Z', news: RIEN }).libelle, 'à trancher · 2');
});

cas('thread card: a seen line without news is "lu"', () => {
  const l = { cle: 't141', titre: 't', genre: 'travail', nature: 'read', to_review: 0 };
  assert.equal(D.sign(l), 'à lire');
  assert.equal(D.sign({ ...l, seen_at: '2026-10-10T09:55:42Z' }), 'lu');
  assert.equal(D.signClass({ ...l, seen_at: '2026-10-10T09:55:42Z' }), 'lu');
});

cas('Documents view: seen_at and news on item', () => {
  const it = { id: 141, thread_id: 140, title: 'x', nature: 'read', to_review: 0, activity_at: '2026-10-10T07:04:00Z' };
  assert.equal(T.line({ ...it, seen_at: '2026-10-10T09:55:42Z', news: RIEN }).signe, 'lu');
  assert.equal(T.line({ ...it, seen_at: null, news: RIEN }).signe, 'à lire');
  assert.equal(T.line({ ...it, seen_at: '2026-10-10T09:55:42Z', news: { ...RIEN, remarks: 2 } }).signe, 'à lire');
});

cas('thread card: line carries to_review, sign and class follow it', () => {
  const [l] = D.merge([], null, [{ id: 138, title: 't', nature: 'decide', to_review: 0, block_count: 3,
    created_at: '2026-10-10T08:00:00Z', owner: {} }]);
  assert.equal(l.to_review, 0);
  assert.equal(D.sign(l), 'tranché');
  assert.equal(D.signClass(l), 'tranche');
  assert.equal(D.sign({ ...l, to_review: 2 }), 'à trancher · 2');
  const [ancien] = D.merge([], null, [{ id: 3, title: 't', created_at: '2026-10-10T08:00:00Z' }]);
  assert.equal('to_review' in ancien, false);
  assert.equal(D.sign(ancien), 'à trancher');
});

cas('Documents view: item line follows to_review', () => {
  const it = { id: 7, thread_id: 140, title: 'x', nature: 'decide', activity_at: '2026-10-10T07:04:00Z' };
  const t = T.line({ ...it, to_review: 0 });
  assert.equal(t.signe, 'tranché');
  assert.equal(t.classe, 'tranche');
  assert.equal(t.aide, 'assemblage tranché, plus rien à voir');
  assert.equal(t.lecture, false);
  assert.equal(T.line({ ...it, to_review: 5 }).signe, 'à trancher · 5');
  assert.equal(T.line(it).signe, 'à trancher');
  assert.equal(T.line({ ...it, nature: 'read', to_review: 1 }).signe, 'à lire');
});

cas('document screen: remaining count recomputed from blocks, including headings and human remarks', () => {
  const humain = { author: { agent_type: 'human' } };
  const blocs = [
    { id: 1, type: 'text', content: '## Section\ncourt', heading_only: true, status: null },
    { id: 2, type: 'text', content: 'à voir', status: 'to_review' },
    { id: 3, type: 'text', content: 'commenté', status: 'to_review', remarks: [humain] },
    { id: 4, type: 'text', content: 'kept', status: 'kept' },
    { id: 5, type: 'text', content: 'archivé', status: 'to_review', archived: true },
  ];
  assert.equal(P.leftToReview({ nature: 'decide', to_review: 9 }, blocs), 1);
  assert.equal(P.leftToReview({ nature: 'decide', to_review: 1 }, blocs.filter((b) => b.id !== 2)), 0);
  assert.equal(P.leftToReview({ nature: 'decide' }, blocs), null, 'serveur d’avant : on ne devine pas');
  assert.equal(P.leftToReview(null, blocs), null);
});

cas('a sent answer reads "envoyé", whatever remains to see: nothing is awaited from the human', () => {
  for (const x of [2, 0, undefined]) {
    assert.deepEqual(D.documentSign('decide', x, { deck_state: 'reviewed' }),
      { libelle: 'envoyé', classe: 'tranche', aide: 'assemblage envoyé à son auteur' }, String(x));
  }
  assert.equal(D.documentSign('decide', 2, { deck_state: 'ready' }).libelle, 'à trancher · 2');
  assert.equal(D.sign({ genre: 'travail', nature: 'decide', blocks: 3, to_review: 2, deck_state: 'reviewed' }), 'envoyé');
  assert.equal(D.documentSign('read', 0, { deck_state: 'reviewed', state: 'filed' }).libelle, 'lu');
  // Filed without answering is reviewed too: a filed line never claims an answer left.
  assert.equal(D.documentSign('decide', 2, { deck_state: 'reviewed', state: 'filed' }).libelle, 'à trancher · 2');
  assert.equal(D.documentSign('decide', 2, { deck_state: 'reviewed', human_state: { state: 'filed' } }).libelle, 'à trancher · 2');
});

cas('the pill of a sent deck in the thread flow reads "envoyé" too', () => {
  const pill = (deck) => D.threadLineDocumentStatus({ event: 'document', event_data: { document_id: 7, deck: true } },
    D.indexThreadDocuments([{ genre: 'travail', id: 7, titre: 'Essai', nature: 'decide', blocks: 3, ...deck }]));
  for (const to_review of [2, 0]) assert.equal(pill({ deck_state: 'reviewed', to_review }).libelle, 'envoyé', String(to_review));
  assert.equal(pill({ deck_state: 'ready', to_review: 0 }).libelle, 'tranché');
});

console.log(`${n - echecs}/${n} cas`);
process.exit(echecs ? 1 : 0);
