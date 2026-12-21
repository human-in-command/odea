// Pure unit tests: attached audio is recognized and played in the thread. Accepted
// types and their extensions, rendering of an audio attachment (player, no preview
// requested from the server), kind of a pending file (browser announcement or
// extension, never for an ADTS .aac), labels of the line and the carrier, route of
// the playback token. The server remains the judge of the type on the bytes:
// test_audio_146.py.
//
// COMMAND (from the repository root):
//   node tests/front/attachments/audio-attachment-rendering.test.mjs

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

cas('audio has its types and extensions', () => {
  assert.deepEqual(P.TYPES['audio/mpeg'], ['mp3']);
  assert.deepEqual(P.TYPES['audio/wav'], ['wav']);
  assert.deepEqual(P.TYPES['audio/mp4'], ['m4a', 'm4b']);
  assert.deepEqual(P.TYPES['audio/ogg'], ['ogg', 'oga', 'opus']);
  assert.deepEqual(P.TYPES['audio/flac'], ['flac']);
});

cas('audio attachment rendering: player, no preview requested', () => {
  for (const type of ['audio/mpeg', 'audio/wav', 'audio/mp4', 'audio/ogg', 'audio/flac']) {
    assert.equal(P.rendered({ type }), 'audio', type);
    assert.equal(P.lineKind({ type }), 'audio', type);
    assert.equal(P.hasPreview({ type }), false, `${type} : aucun aperçu à demander`);
  }
  assert.equal(P.hasPreview({ type: 'application/pdf' }), true);
  assert.equal(P.rendered({ type: P.GENERIC }), 'fichier');
});

cas('pending file kind', () => {
  assert.equal(P.fileKind({ name: 'voix.mp3', type: 'audio/mpeg' }), 'audio');
  assert.equal(P.fileKind({ name: 'voix.mp3', type: '' }), 'audio');
  assert.equal(P.fileKind({ name: 'enregistrement.m4a', type: 'audio/mp4' }), 'audio');
  assert.equal(P.fileKind({ name: 'son.opus', type: '' }), 'audio');
  assert.equal(P.fileKind({ name: 'piste.FLAC', type: '' }), 'audio');
  assert.equal(P.fileKind({ name: 'son.wav', type: 'audio/x-wav' }), 'audio');
  // The server does not recognize a bare ADTS: no player promised.
  assert.equal(P.fileKind({ name: 'son.aac', type: '' }), 'fichier');
  // a .txt is text, read in the thread.
  assert.equal(P.fileKind({ name: 'note.txt', type: '' }), 'texte');
});

cas('short type label for audio', () => {
  assert.equal(P.brief('audio/mpeg'), 'audio MP3');
  assert.equal(P.brief('audio/mp4'), 'audio M4A');
  assert.equal(P.brief('audio/ogg'), 'audio OGG');
  assert.equal(P.brief('application/pdf'), 'PDF');
  assert.equal(P.brief('audio/x-aac'), 'audio/x-aac');
});

cas('audio attachment label', () => {
  assert.equal(P.label({ name: 'voix.mp3', size: 503_085, type: 'audio/mpeg' }),
    'voix.mp3 · 491 Ko · audio MP3');
});

cas('thread line says audio', () => {
  assert.equal(P.lineHead([{ type: 'audio/mpeg' }]), '1 audio');
  assert.equal(P.lineHead([{ type: 'audio/mpeg' }, { type: 'audio/ogg' }]), '2 audios');
  assert.equal(P.lineLabel([{ name: 'a.mp3', type: 'audio/mpeg' },
    { name: 'b.opus', type: 'audio/ogg' }]), '2 audios : a.mp3, b.opus');
});

cas('parsed carrier says "Audio : …"', () => {
  const texte = '1 pièce jointe : voix.mp3 (491 Ko, audio/mpeg) — `odea piece 906 834`';
  assert.equal(P.readCarrier(texte).type, 'audio/mpeg');
  assert.equal(P.carrierSummary(texte), 'Audio : voix.mp3 (491 Ko)');
  assert.equal(P.carrierSummary('1 pièce jointe : p.png (1 Ko, image/png) — `odea piece 1 1`'),
    'Image : p.png (1 Ko)');
  assert.equal(P.carrierSummary('1 pièce jointe : clip.mp4 (3,2 Mo, video/mp4) — `odea piece 894 7`'),
    'Vidéo : clip.mp4 (3,2 Mo)');
});

cas('playback token route matches video', () => {
  assert.equal(P.tokenPath(906, 834), '/api/v3/threads/906/attachments/834/token');
  assert.equal(P.attachmentPath(906, 834), '/api/v3/threads/906/attachments/834');
});

cas('attached audio groups like other attachments', () => {
  const m = (id, type) => ({ id, kind: 'message', attachment: { id, type, name: 'v.mp3', size: 10 },
    thread_id: 1, created_at: '2026-11-03T18:00:00Z', author: { handle: 'a', session_id: 1 } });
  assert.equal(P.singleAttachment(m(1, 'audio/mpeg')), true);
  assert.equal(P.continuationOf(m(1, 'audio/mpeg'), m(2, 'audio/ogg')), true);
});

console.log(`${n - failures}/${n} cases`);
process.exit(failures ? 1 : 0);
