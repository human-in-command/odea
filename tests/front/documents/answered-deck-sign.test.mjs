import { afterEach, test } from 'node:test';
import assert from 'node:assert/strict';
import { documentSign } from '../../../web/js/documents/documents-names-pure.ts';
import { classifyCard, indexThreadDocuments, threadLineDocumentStatus } from '../../../web/js/documents/documents-thread-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

const filed = { state: 'filed', comment: 'read' };
const delivered = { id: 9, kind: 'system', event: 'document', thread_id: 1,
  event_data: { action: 'ready', deck: true, document_id: 1, title: 'Layouts', nature: 'decide', actor: { name: 'writer' } } };
const lineStatus = (line) => threadLineDocumentStatus(delivered, indexThreadDocuments([line]));

const reader = (state, extra = {}) => ({ state, remaining: 0, unread: false, answered: false, ...extra });
const sent = reader('answered', { answered: true });
const sentThenFiled = reader('filed', { answered: true });

afterEach(() => setAppLanguage('fr'));

test('a deck answered then filed stays "sent"; filed without answering never does', () => {
  setAppLanguage('en');
  const line = { genre: 'travail', id: 1, nature: 'decide', blocks: 2, to_review: 1, deck_state: 'reviewed', human_state: filed };
  for (const nature of ['decide', 'read']) {
    assert.equal(documentSign(nature, { reader: sentThenFiled }).label, 'sent', nature);
  }
  assert.notEqual(documentSign('decide', { reader: reader('filed') }).label, 'sent');
  assert.equal(lineStatus({ ...line, reader: sentThenFiled }).label, 'sent');
  assert.notEqual(lineStatus({ ...line, reader: reader('filed') }).label, 'sent');
});

test('the thread column: an answered deck is not "For you" and, once filed, stays among the filed', () => {
  const read = { genre: 'travail', id: 2, nature: 'read', blocks: 1, reader: sent };
  const column = classifyCard([read, { ...read, id: 3, reader: sentThenFiled, human_state: filed }]);
  assert.deepEqual([column.pourToi.length, column.sent.map((l) => l.id), column.ranges.map((l) => l.id)], [0, [2], [3]]);
});
