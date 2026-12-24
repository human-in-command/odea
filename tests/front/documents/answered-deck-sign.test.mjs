import { test } from 'node:test';
import assert from 'node:assert/strict';
import { documentSign } from '../../../web/js/documents/documents-names-pure.js';
import { classifyCard, indexThreadDocuments, threadLineDocumentStatus } from '../../../web/js/documents/documents-thread-pure.js';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';

const filed = { state: 'filed', comment: 'read' };
const delivered = { id: 9, kind: 'system', event: 'document', thread_id: 1,
  event_data: { action: 'ready', deck: true, document_id: 1, title: 'Layouts', nature: 'decide', actor: { name: 'writer' } } };
const lineStatus = (line) => threadLineDocumentStatus(delivered, indexThreadDocuments([line]));

test('a deck answered then filed stays "sent"; filed without answering never does', () => {
  setAppLanguage('en');
  const line = { genre: 'travail', id: 1, nature: 'decide', blocks: 2, to_review: 1, deck_state: 'reviewed', human_state: filed };
  for (const nature of ['decide', 'read']) {
    assert.equal(documentSign(nature, 1, { answered: true, human_state: filed }, null).libelle, 'sent', nature);
  }
  assert.notEqual(documentSign('decide', 1, { deck_state: 'reviewed', human_state: filed }, null).libelle, 'sent');
  assert.equal(lineStatus({ ...line, answered: true }).libelle, 'sent');
  assert.notEqual(lineStatus(line).libelle, 'sent');
});

test('the thread column: an answered deck is not "For you" and, once filed, stays among the filed', () => {
  const read = { genre: 'travail', id: 2, nature: 'read', blocks: 1, answered: true };
  const column = classifyCard([read, { ...read, id: 3, human_state: filed }]);
  assert.deepEqual([column.pourToi.length, column.sent.map((l) => l.id), column.ranges.map((l) => l.id)], [0, [2], [3]]);
});
