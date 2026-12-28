
import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const js = (f) => fileURLToPath(new URL(`../../../web/js/documents/${f}`, import.meta.url));
const P = await import(js('documents-pure.js'));

const l = (id, plus = {}) => ({ genre: 'travail', cle: `t${id}`, id, titre: `D${id}`, nature: 'read', audience: 'human', ...plus });
const reader = (state, extra = {}) => ({ state, remaining: 0, unread: false, answered: false, ...extra });
const unread = reader('to_read', { unread: true });
const gone = reader('filed');

test('classifyCard: user list takes precedence over thread human state; archived and filed together', () => {
  const c = P.classifyCard([
    l(1, { state: 'new', reader: unread }),
    l(2, { state: 'open', reader: reader('to_read'), human_state: { state: 'filed', comment: 'read' } }),
    l(3, { human_state: { state: 'filed', comment: 'automatic' }, reader: gone }),
    l(4, { audience: 'agents', state: 'new', reader: unread }),
    l(5, { archived_at: '2026-10-30T10:00:00Z', state: 'open' }),
    l(6, { nature: 'decide', audience: 'agents', to_review: 2, state: 'new', reader: unread }),
    l(7, { state: 'modified' }),
  ]);
  assert.deepEqual(c.pourToi.map((x) => x.id), [1, 2, 6, 7]);
  assert.deepEqual(c.notes.map((x) => x.id), [4]);
  assert.deepEqual(c.ranges.map((x) => x.id), [3, 5]);
  assert.equal(c.nouveaux, 2);
});

test('classifyCard: only what the server says unread is new', () => {
  const c = P.classifyCard([l(1, { reader: unread }), l(2, { reader: reader('to_read') })]);
  assert.equal(c.pourToi.length, 2);
  assert.equal(c.nouveaux, 1);
});

test('files are no longer at the bottom of the card: Attachments (N), separate line under the card', () => {
  assert.equal(P.attachmentsLabel(56), 'Pièces jointes (56)');
  assert.equal(P.libellePiedFichiers, undefined);
  assert.equal(P.jumpLabel(0, 56), 'Fichiers (56)');
});

test('line words: state, filing', () => {
  assert.equal(P.stateWord(l(1, { state: 'modified' })), 'modifié');
  assert.equal(P.stateWord(l(1, { nature: 'decide', state: 'new' })), '');
  assert.equal(P.filedWord(l(1, { reader: gone, state: 'filed', comment: 'unopened' })), 'rangé sans ouvrir');
  assert.equal(P.filedWord(l(1, { reader: gone, human_state: { state: 'filed', comment: 'automatic' } })), 'rangé d’office');
  assert.equal(P.filedWord(l(1, { archived_at: 'x', state: 'filed', comment: 'read' })), 'archivé pour tous');
  assert.equal(P.newOnesLabel(1), '1 nouveau');
  assert.equal(P.newOnesLabel(3), '3 nouveaux');
  assert.equal(P.newOnesLabel(0), '');
  assert.equal(P.filingFeedback(['A']), '« A » rangé');
  assert.equal(P.filingFeedback(['A', 'B']), '2 documents rangés');
});


test('nextInList: previous order survives filing the document', () => {
  const x = (thread_id, id) => ({ thread_id, id });
  const avant = [x(1, 10), x(98, 486), x(2, 20), x(3, 30)];
  assert.deepEqual(P.nextInList(avant, [x(1, 10), x(2, 20), x(3, 30)], '98:486'), x(2, 20));
  assert.deepEqual(P.nextInList(avant, [x(1, 10), x(3, 30)], '98:486'), x(3, 30));
  assert.deepEqual(P.nextInList([x(1, 10), x(98, 486)], [x(1, 10)], '98:486'), x(1, 10));
  assert.equal(P.nextInList(avant, [x(98, 486)], '98:486'), null);
});

test('classifyCard: a sent deck leaves "For you", a document and a filed deck keep their group', () => {
  const deck = (id, extra) => ({ genre: 'travail', id, cle: `t${id}`, ...extra });
  const c = P.classifyCard([
    deck(1, { reader: reader('to_answer') }), deck(2, { reader: reader('answered', { answered: true }) }),
    deck(3, { reader: gone }),
    { genre: 'texte', id: 4, cle: 'd4' },
  ]);
  assert.deepEqual(c.pourToi.map((l) => l.id), [1, 4]);
  assert.deepEqual(c.sent.map((l) => l.id), [2]);
  assert.deepEqual(c.ranges.map((l) => l.id), [3]);
});
