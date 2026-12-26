
import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/documents/documents-pure.js', import.meta.url));
const D = await import(chemin);

const n = (added, modified, remarks, replies) => ({ added, modified, remarks, replies });

test('nothing, or zeros: empty line', () => {
  assert.equal(D.whatsNewLabel(null), '');
  assert.equal(D.whatsNewLabel(undefined), '');
  assert.equal(D.whatsNewLabel({}), '');
  assert.equal(D.whatsNewLabel(n(0, 0, 0, 0)), '');
});

test('single counter, singular, others omitted', () => {
  assert.equal(D.whatsNewLabel(n(1, 0, 0, 0)), '1 panneau ajouté');
  assert.equal(D.whatsNewLabel(n(0, 1, 0, 0)), '1 panneau modifié');
  assert.equal(D.whatsNewLabel(n(0, 0, 1, 0)), '1 remarque');
  assert.equal(D.whatsNewLabel(n(0, 0, 0, 1)), '1 réponse');
});

test('plurals and order: added, modified, remarks, replies', () => {
  assert.equal(D.whatsNewLabel(n(3, 1, 2, 1)),
    '3 panneaux ajoutés, 1 panneau modifié, 2 remarques, 1 réponse');
  assert.equal(D.whatsNewLabel(n(3, 0, 0, 2)), '3 panneaux ajoutés, 2 réponses');
  assert.equal(D.whatsNewLabel({ modified: 2, replies: 2 }), '2 panneaux modifiés, 2 réponses');
});

test('missing or unreadable value counts as zero', () => {
  assert.equal(D.whatsNewLabel({ added: 2 }), '2 panneaux ajoutés');
  assert.equal(D.whatsNewLabel(n('x', -1, 0, 1)), '1 réponse');
});

test('counters only read the thread, including filed (view=all)', () => {
  assert.equal(D.countersPath(140),
    '/api/v3/ui/documents?limit=200&thread_id=140&view=all');
  assert.equal(D.countersPath(140, 'c1'),
    '/api/v3/ui/documents?limit=200&thread_id=140&view=all&after=c1');
  assert.equal(D.countersPath(140, ''),
    '/api/v3/ui/documents?limit=200&thread_id=140&view=all');
});
