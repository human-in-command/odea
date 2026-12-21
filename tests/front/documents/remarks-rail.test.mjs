// the remark count of a card line ("N blocs · N remarques") is served by the server
// (`remarques`, computed in SQL) — opening a thread no longer re-reads the messages
// in pages of 200 (253 KiB on opening a large thread, ~2.5 MB on a long one).
// Reading of the sources (documents.js) and of the pure rules (documents-pure.js):
// neither DOM nor network.
//
// COMMAND (from the repository root):
//   node --test tests/front/documents/remarks-rail.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const js = (f) => fileURLToPath(new URL(`../../../web/js/documents/${f}`, import.meta.url));
const source = ['documents.js', 'documents-rail-store.js', 'documents-remarks.js'].map((f) => readFileSync(js(f), 'utf8')).join('\n');
const P = await import(js('documents-pure.js'));

// -- documents.js: no more re-reading of the thread on opening -------------------------------

test('documents.js no longer reads messages to count remarks', () => {
  assert.ok(!source.includes('lireMessagesRemarques'), 'paginated reading is gone');
  assert.ok(!source.includes('messagesPourRemarques'), 'reading cache is gone');
  assert.ok(!source.includes('bilanRemarques'), 'the count is read on the line, no longer in messages');
});

test('on thread opening, no messages call, no before=', () => {
  const ecran = source.indexOf('async function documentRemarks');
  assert.ok(ecran > 0, 'document screen reading is present');
  const ouverture = source.slice(0, ecran);
  assert.ok(!ouverture.includes('/messages?'), 'thread opening does not query messages');
  assert.ok(!ouverture.includes('before='), 'thread opening does not paginate backwards');
  // The only remaining call is that of the document screen, on demand.
  const restants = [...source.matchAll(/limit=200&before=/g)].map((m) => m.index);
  assert.deepEqual(restants.length, 1);
  assert.ok(restants[0] > ecran);
});

// -- documents-pure.js: the line carries the count ----------------------------------------------

const doc = (id, created_at) => ({ id, title: `doc ${id}`, created_at, author: { name: 'a' },
  remarks: 3 });
const trv = (id, modified_at) => ({ id, title: `travail ${id}`, created_at: '2026-10-01T10:00:00Z',
  modified_at, block_count: 4, owner: { name: 'agent' }, remarks: 7 });

test('merge: lines carry the served count (remarks)', () => {
  const t = P.merge(null, null, [{ ...trv(3, '2026-10-09T12:00:00Z'), nature: 'read' }]);
  assert.equal(t[0].remarks, 7);
  const d = P.merge([doc(1, '2026-10-09T10:00:00Z')], null, []);
  assert.equal(d[0].remarks, 3);
});

test('merge: an older server without the field does not carry it', () => {
  const l = P.merge([{ id: 1, title: 'x', created_at: '2026-10-09T10:00:00Z' }], null,
    [{ id: 3, title: 'y', created_at: '2026-10-01T10:00:00Z', modified_at: null, block_count: 1 }]);
  assert.equal(l[0].remarks, undefined);
  assert.equal(l[1].remarks, undefined);
});

test('remarkSummaries: total for each line, 0 without field', () => {
  const l = P.merge(null, null, [trv(3, '2026-10-09T12:00:00Z'),
    { id: 4, title: 'x', created_at: '2026-10-08T10:00:00Z', block_count: 1 }]);
  const b = P.remarkSummaries(l);
  assert.equal(b.get('t3').total, 7);
  assert.equal(b.get('t4').total, 0);
  assert.equal(P.remarkSummaries([]).size, 0);
  assert.equal(P.remarkSummaries(null).size, 0);
});
