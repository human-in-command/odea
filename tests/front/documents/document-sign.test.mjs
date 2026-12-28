
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const js = (f) => fileURLToPath(new URL(`../../../web/js/${f}`, import.meta.url));
let D; let T; let P;
try {
  D = await import(js('documents/documents-pure.ts'));
  T = await import(js('documents/all-documents-pure.ts'));
  P = await import(js('decks/decks-pure.ts'));
} catch (e) { console.error(`ÉCHEC : ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

const reader = (state, extra = {}) => ({ state, remaining: 0, unread: false, answered: false, ...extra });
const asked = (remaining) => ({ reader: reader('to_answer', { remaining }) });

cas('to decide: remaining count after middle dot', () => {
  assert.deepEqual(D.documentSign('decide', asked(3)),
    { label: 'à trancher · 3', classe: 'trancher', aide: 'document à trancher, 3 panneaux à voir' });
  assert.equal(D.documentSign('decide', asked(1)).aide, 'document à trancher, 1 panneau à voir');
});

cas('nothing left to review before sending: "à envoyer" with awaiting class', () => {
  assert.deepEqual(D.documentSign('decide', asked(0)),
    { label: 'à envoyer', classe: 'trancher', aide: 'document prêt à envoyer' });
});

cas('a line the server could not read says only what its nature asks', () => {
  for (const line of [undefined, {}, { to_review: 2, deck_state: 'reviewed', state: 'filed' }]) {
    assert.deepEqual(D.documentSign('decide', line),
      { label: 'à trancher', classe: 'trancher', aide: 'document à trancher, panneau par panneau' });
    assert.deepEqual(D.documentSign('read', line), { label: 'à lire', classe: 'lire', aide: 'document à lire' });
  }
});

const RIEN = { added: 0, modified: 0, remarks: 0, replies: 0 };
const lu = { reader: reader('filed'), state: 'filed', comment: 'read' };

cas('thread card: a filed reading line is "lu"', () => {
  const l = { cle: 't141', titre: 't', genre: 'travail', nature: 'read', reader: reader('to_read') };
  assert.equal(D.sign(l), 'à lire');
  assert.equal(D.sign({ ...l, ...lu }), 'lu');
  assert.equal(D.signClass({ ...l, ...lu }), 'lu');
});

cas('Documents view: a read item follows its state', () => {
  const it = { id: 141, thread_id: 140, title: 'x', nature: 'read', activity_at: '2026-10-10T07:04:00Z', news: RIEN };
  assert.equal(T.line({ ...it, ...lu }).signe, 'lu');
  assert.equal(T.line({ ...it, reader: reader('to_read') }).signe, 'à lire');
});

cas('thread card: the line carries the state, sign and class follow it', () => {
  const [l] = D.merge([], null, [{ id: 138, title: 't', nature: 'decide', block_count: 3,
    created_at: '2026-10-10T08:00:00Z', owner: {}, ...asked(0) }]);
  assert.equal(D.sign(l), 'à envoyer');
  assert.equal(D.signClass(l), 'trancher');
  assert.equal(D.sign({ ...l, ...asked(2) }), 'à trancher · 2');
  const [unread] = D.merge([], null, [{ id: 3, title: 't', created_at: '2026-10-10T08:00:00Z' }]);
  assert.equal(D.sign(unread), 'à trancher');
});

cas('Documents view: item line follows the remaining choices', () => {
  const it = { id: 7, thread_id: 140, title: 'x', nature: 'decide', activity_at: '2026-10-10T07:04:00Z' };
  const t = T.line({ ...it, ...asked(0) });
  assert.equal(t.signe, 'à envoyer');
  assert.equal(t.classe, 'trancher');
  assert.equal(t.aide, 'document prêt à envoyer');
  assert.equal(t.lecture, false);
  assert.equal(T.line({ ...it, ...asked(5) }).signe, 'à trancher · 5');
  assert.equal(T.line(it).signe, 'à trancher');
});

cas('a sent answer reads "envoyé", filed or not: nothing is awaited from the human', () => {
  for (const state of ['answered', 'filed']) {
    assert.deepEqual(D.documentSign('decide', { reader: reader(state, { answered: true }) }),
      { label: 'envoyé', classe: 'tranche', aide: 'document envoyé à son auteur' }, state);
  }
  // Filed without answering is reviewed too: a filed line never claims an answer left.
  assert.notEqual(D.documentSign('decide', { reader: reader('filed'), deck_state: 'reviewed' }).label, 'envoyé');
});

cas('the pill of a sent deck in the thread flow reads "envoyé" too', () => {
  const pill = (deck) => D.threadLineDocumentStatus({ event: 'document', event_data: { document_id: 7, deck: true } },
    D.indexThreadDocuments([{ genre: 'travail', id: 7, title: 'Essai', nature: 'decide', blocks: 3, ...deck }]));
  assert.equal(pill({ reader: reader('answered', { answered: true }) }).label, 'envoyé');
  assert.equal(pill(asked(0)).settled, false);
});

console.log(`${n - echecs}/${n} cas`);
process.exit(echecs ? 1 : 0);
