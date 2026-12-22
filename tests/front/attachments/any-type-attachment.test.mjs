// Pure unit tests: an attachment of any type. The selector has no filter any more,
// nothing is refused on the announced type (size and emptiness only); a file the server
// does not recognize (`application/octet-stream`) shows as a generic "file" card,
// always downloaded, without preview.
//
// COMMAND (from the repository root):
//   node --test tests/front/attachments/any-type-attachment.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const js = (nom) => fileURLToPath(new URL(`../../../web/js/${nom}`, import.meta.url));
const P = await import(js('attachments/attachments-pure.js'));
const T = await import(js('decks/decks-pure.js'));
const D = await import(js('documents/documents-pure.js'));

const MO = 1024 * 1024;
const GEN = 'application/octet-stream';

test('the file picker accepts any file', () => {
  assert.equal(P.ACCEPT, '');
});

test('no announced type is refused before sending', () => {
  for (const type of ['text/markdown', 'text/plain', 'text/html', 'image/svg+xml',
    'application/x-msdownload', 'application/gzip', 'video/mp4', '']) {
    assert.equal(P.refusalBeforeSend({ name: 'x', type, size: 10 }), null, type);
    assert.equal(T.refusalBeforeDeposit({ name: 'x', type, size: 10 }), null, type);
  }
});

test('oversized and empty files are still refused', () => {
  assert.match(P.refusalBeforeSend({ name: 'notes.md', type: 'text/markdown', size: 0 }), /vide/);
  assert.match(P.refusalBeforeSend({ name: 'film.mp4', type: 'video/mp4', size: 100 * MO + 1 }), /100 Mo/);
  assert.match(T.refusalBeforeDeposit({ name: 'film.mp4', type: 'video/mp4', size: 100 * MO + 1 }), /100 Mo/);
  assert.match(T.refusalBeforeDeposit({ name: 'v.md', type: 'text/markdown', size: 0 }), /vide/);
});

test('generic files render as a "file" card', () => {
  assert.equal(P.GENERIC, GEN);
  assert.equal(P.rendered({ type: GEN }), 'fichier');
  assert.equal(P.lineKind({ type: GEN }), 'fichier');
  assert.equal(P.label({ name: 'notes.md', size: 2048, type: GEN }), 'notes.md · 2 Ko · fichier');
  assert.equal(P.lineHead([{ type: GEN }, { type: GEN }]), '2 fichiers');
  // A type the server never renders stays without rendering.
  assert.equal(P.rendered({ type: 'image/svg+xml' }), null);
});

test('generic files have no preview to request', () => {
  assert.equal(P.hasPreview({ type: GEN }), false);
  for (const type of ['image/png', 'application/pdf', 'application/zip']) assert.equal(P.hasPreview({ type }), true, type);
  assert.equal(P.hasPreview(null), false);
});

test('the agent carrier line of a generic file is parsed', () => {
  const l = '1 pièce jointe : notes.md (2 Ko, application/octet-stream) — `odea piece 88 14`';
  assert.deepEqual(P.readCarrier(l), { name: 'notes.md', size: '2 Ko', type: GEN, thread: 88, attachment: 14 });
  assert.equal(P.noCarrierText(l), '');
  assert.equal(P.carrierSummary(l), 'Fichier : notes.md (2 Ko)');
});

test('in a deck: a file card, grouped like a PDF', () => {
  const b = { id: 3, type: 'attachment', attachment: { id: 9, type: GEN, name: 'notes.md' } };
  assert.equal(T.attachmentKind(b), 'fichier');
  assert.equal(D.attachmentKind(GEN), 'fichier');
});

