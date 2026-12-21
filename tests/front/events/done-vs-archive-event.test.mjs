// Pure unit tests: the thread line of the human's "J'ai fini" says "a fini avec",
// that of an archiving stays "a archivé". Twin of `domain/events.py::_document`.
// Neither DOM nor network.
//
// COMMAND (from the repository root):
//   node tests/front/events/done-vs-archive-event.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const js = (f) => fileURLToPath(new URL(`../../../web/js/${f}`, import.meta.url));
let E; let D;
try {
  E = await import(js('events/events-pure.js'));
  D = await import(js('documents/documents-pure.js'));
} catch (e) { console.error(`FAIL: ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`FAIL: ${nom}\n  ${e.message}`); }
}
const TITRE = 'Réagir à un message par un émoji';
const ligne = (data) => ({ id: 1, kind: 'system', event: 'document', event_data: data, content: 'texte du serveur' });
const FINI = { archive_action: 'archive', document_id: 168, done: true, actor: { name: 'Emma' }, title: TITRE, deck: true };
const ARCHIVE = { archive_action: 'archive', document_id: 168, actor: { name: 'Emma' }, title: TITRE, deck: true };

cas('"J\'ai fini": "Emma a fini avec « ... »"', () => {
  assert.equal(E.eventRendering(ligne(FINI)).texte, `Emma a fini avec « ${TITRE} »`);
});

cas('archiving without "J\'ai fini" stays "a archivé"', () => {
  assert.equal(E.eventRendering(ligne(ARCHIVE)).texte, `Emma a archivé « ${TITRE} »`);
});

cas('the "J\'ai fini" line stays an archive line (not a deposit)', () => {
  assert.equal(D.isArchiveLine(ligne(FINI)), true);
});

console.log(`${n - echecs}/${n} cas passent`);
if (echecs) process.exit(1);
