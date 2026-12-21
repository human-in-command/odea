// Pure unit tests: attached video is recognized and played in the thread. Accepted
// types and their extensions, rendering of a video attachment (player, dimension
// preview for the real ratio), kind of a pending file (browser announcement or
// extension, never for a .mkv), labels of the line and the carrier, route of the
// playback token. The server remains the judge of the type on the bytes:
// test_video_143.py.
//
// COMMAND (from the repository root):
//   node tests/front/attachments/video-attachment-rendering.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const path = fileURLToPath(new URL(
  '../../../web/js/attachments/attachments-pure.js', import.meta.url));
let P;
try { P = await import(path); } catch (e) { console.error(`FAIL: ${e.message}`); process.exit(1); }

let n = 0; let failures = 0;
function cas(name, f) {
  n += 1;
  try { f(); } catch (e) { failures += 1; console.error(`FAIL: ${name}\n  ${e.message}`); }
}

cas('video has its types and extensions', () => {
  assert.deepEqual(P.TYPES['video/mp4'], ['mp4', 'm4v', 'mov']);
  assert.deepEqual(P.TYPES['video/webm'], ['webm']);
});

cas('video attachment rendering: player and preview for dimensions', () => {
  for (const type of ['video/mp4', 'video/webm']) {
    assert.equal(P.rendered({ type }), 'video', type);
    assert.equal(P.lineKind({ type }), 'video', type);
    // the server returns dimensions and duration, for the real ratio.
    assert.equal(P.hasPreview({ type }), true, `${type} : un aperçu à demander`);
  }
  assert.equal(P.hasPreview({ type: 'application/pdf' }), true);
  assert.equal(P.rendered({ type: P.GENERIC }), 'fichier');
});

cas('pending file kind', () => {
  assert.equal(P.fileKind({ name: 'clip.mp4', type: 'video/mp4' }), 'video');
  assert.equal(P.fileKind({ name: 'film.mov', type: 'video/quicktime' }), 'video');
  assert.equal(P.fileKind({ name: 'film.webm', type: 'video/webm' }), 'video');
  assert.equal(P.fileKind({ name: 'extrait.mp4', type: '' }), 'video');
  assert.equal(P.fileKind({ name: 'video.M4V', type: '' }), 'video');
  // The server does not recognize a Matroska: no player promised.
  assert.equal(P.fileKind({ name: 'film.mkv', type: 'video/x-matroska' }), 'fichier');
  assert.equal(P.fileKind({ name: 'film.mkv', type: '' }), 'fichier');
  // a .txt is text, read in the thread.
  assert.equal(P.fileKind({ name: 'note.txt', type: '' }), 'texte');
});

cas('short type label for video', () => {
  assert.equal(P.brief('video/mp4'), 'vidéo MP4');
  assert.equal(P.brief('video/webm'), 'vidéo WebM');
  assert.equal(P.brief('application/pdf'), 'PDF');
  assert.equal(P.brief('video/x-matroska'), 'video/x-matroska');
});

cas('video attachment label', () => {
  assert.equal(P.label({ name: 'clip.mp4', size: 3_400_000, type: 'video/mp4' }),
    'clip.mp4 · 3,2 Mo · vidéo MP4');
});

cas('thread line says video', () => {
  assert.equal(P.lineHead([{ type: 'video/mp4' }]), '1 vidéo');
  assert.equal(P.lineHead([{ type: 'video/mp4' }, { type: 'video/webm' }]), '2 vidéos');
  assert.equal(P.lineLabel([{ name: 'a.mp4', type: 'video/mp4' },
    { name: 'b.webm', type: 'video/webm' }]), '2 vidéos : a.mp4, b.webm');
});

cas('parsed carrier says "Vidéo : …"', () => {
  const texte = '1 pièce jointe : clip.mp4 (3,2 Mo, video/mp4) — `odea piece 894 7`';
  assert.equal(P.readCarrier(texte).type, 'video/mp4');
  assert.equal(P.carrierSummary(texte), 'Vidéo : clip.mp4 (3,2 Mo)');
  assert.equal(P.carrierSummary('1 pièce jointe : p.png (1 Ko, image/png) — `odea piece 1 1`'),
    'Image : p.png (1 Ko)');
});

cas('playback token route', () => {
  assert.equal(P.tokenPath(894, 7), '/api/v3/threads/894/attachments/7/token');
  assert.equal(P.attachmentPath(894, 7), '/api/v3/threads/894/attachments/7');
});

cas('attached video groups like other attachments', () => {
  const m = (id, type) => ({ id, kind: 'message', attachment: { id, type, name: 'v.mp4', size: 10 },
    thread_id: 1, created_at: '2026-11-03T17:00:00Z', author: { handle: 'a', session_id: 1 } });
  assert.equal(P.singleAttachment(m(1, 'video/mp4')), true);
  assert.equal(P.continuationOf(m(1, 'video/mp4'), m(2, 'video/mp4')), true);
});

console.log(`${n - failures}/${n} cases`);
process.exit(failures ? 1 : 0);
