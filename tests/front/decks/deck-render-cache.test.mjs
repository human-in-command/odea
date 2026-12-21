// Pure unit tests: in an open document, a click (block, status, bubble) redrew the
// column and recreated images and diagrams; the scroll put back on the shortened column
// went up, then down again. The rendered bodies are kept from one rendering to the
// next.
//
// COMMAND (from the repository root):
//   node --test tests/front/decks/deck-render-cache.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/decks/decks-pure.js', import.meta.url));
const T = await import(chemin);

test('a body shown on two consecutive renders is the same element, built once', () => {
  const r = T.keptRenders();
  let faits = 0;
  const faire = () => ({ n: ++faits });
  let a, b;
  r.rendre(() => { a = r.prendre('p218|90|1', faire); });
  r.rendre(() => { b = r.prendre('p218|90|1', faire); });
  assert.equal(a, b);
  assert.equal(faits, 1);
});

test('a full render forgets what it did not show (filter, removed block)', () => {
  const r = T.keptRenders();
  r.rendre(() => { r.prendre('a', () => 1); r.prendre('b', () => 2); });
  assert.equal(r.taille, 2);
  r.rendre(() => { r.prendre('a', () => 1); });
  assert.equal(r.taille, 1);
  let refait = false;
  r.rendre(() => { r.prendre('b', () => { refait = true; return 3; }); });
  assert.ok(refait);
});

test('outside a full render, keep without forgetting anything', () => {
  const r = T.keptRenders();
  r.rendre(() => { r.prendre('a', () => 1); });
  assert.equal(r.prendre('b', () => 2), 2);
  assert.equal(r.taille, 2);
});

test('a throwing render does not prevent forgetting and leaves the cache usable', () => {
  const r = T.keptRenders();
  r.rendre(() => { r.prendre('a', () => 1); });
  assert.throws(() => r.rendre(() => { r.prendre('b', () => 2); throw new Error('rendu'); }));
  assert.equal(r.taille, 1);
  assert.equal(r.prendre('b', () => 9), 2);
});

test('changed text renders anew; identical text keeps its key', () => {
  assert.equal(T.textKey(5, 'msg-body trv-md', 'Bonjour'), T.textKey(5, 'msg-body trv-md', 'Bonjour'));
  assert.notEqual(T.textKey(5, 'msg-body trv-md', 'Bonjour'), T.textKey(5, 'msg-body trv-md', 'Bonjour !'));
  assert.notEqual(T.textKey(5, 'msg-body trv-md', 'x'), T.textKey(5, 'msg-body doc-body', 'x'));
  assert.notEqual(T.textKey(5, 'c', 'x'), T.textKey(6, 'c', 'x'));
  assert.equal(T.textKey(5, 'c', null), T.textKey(5, 'c', ''));
});

test('an attachment frame changes with the attachment, or when it is no longer an image', () => {
  const b = { id: 218, type: 'attachment', attachment: { id: 90, type: 'image/png' } };
  assert.equal(T.attachmentKey(b), T.attachmentKey({ ...b, status: 'kept', version: 3 }));
  assert.notEqual(T.attachmentKey(b), T.attachmentKey({ ...b, attachment: { id: 91, type: 'image/png' } }));
  assert.notEqual(T.attachmentKey(b), T.attachmentKey({ ...b, attachment: { ...b.attachment, deleted: true } }));
  assert.notEqual(T.attachmentKey(b), T.attachmentKey({ ...b, attachment: { id: 90, type: 'application/pdf' } }));
  const pdf = { id: 219, type: 'attachment', attachment: { id: 92, type: 'application/pdf' } };
  assert.notEqual(T.attachmentKey(pdf), T.attachmentKey({ ...pdf, attachment: { ...pdf.attachment, deleted: true } }));
});

// a re-read (agent answer, V2) redraws the page; what was being read comes back to the
// same place on screen, even if some content grew above.
test('the read passage stays in place when a block grows above', () => {
  const avant = [{ cle: 'b1', haut: -900 }, { cle: 't1|P|a', haut: -40 }, { cle: 't1|P|b', haut: 120 }, { cle: 't1|P|c', haut: 300 }];
  const reperes = T.readingMarkers(avant, 800);
  assert.deepEqual(reperes.map((r) => r.cle), ['t1|P|b', 't1|P|c']);
  const apres = [{ cle: 'b1', haut: -900 }, { cle: 't1|P|a', haut: -3 }, { cle: 't1|P|b', haut: 157 }, { cle: 't1|P|c', haut: 337 }];
  assert.equal(T.readOffset(reperes, apres), 37);
});

test('the commented passage comes first; a changed read text yields to the next marker', () => {
  const avant = [{ cle: 't1|P|b', haut: 100 }, { cle: 'mneuve', haut: 420 }, { cle: 't1|P|c', haut: 500 }];
  const reperes = T.readingMarkers(avant, 800, 'mneuve');
  assert.equal(reperes[0].cle, 'mneuve');
  assert.equal(T.readOffset(reperes, [{ cle: 't1|P|b2', haut: 100 }, { cle: 'mneuve', haut: 450 }]), 30);
  assert.equal(T.readOffset(T.readingMarkers(avant, 800), [{ cle: 't1|P|b2', haut: 100 }, { cle: 't1|P|c', haut: 510 }]), 10);
  assert.equal(T.readOffset(reperes, [{ cle: 'autre', haut: 0 }]), null);
  // a single long paragraph on screen: the innermost one started above
  assert.deepEqual(T.readingMarkers([{ cle: 'b1', haut: -2000 }, { cle: 't1|P|long', haut: -300 }], 800).map((r) => r.cle), ['t1|P|long']);
});
