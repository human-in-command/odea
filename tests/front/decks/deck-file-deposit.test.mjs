// Pure unit tests: a file deposited directly into a review deck — its route, what is
// refused before sending, the server refusals said plainly, the progress of a
// multi-file upload, the grouped line of the thread ("X a ajouté N fichiers à « T »")
// and the refusal to delete a file filed in a document.
//
// COMMAND (from the repository root):
//   node --test tests/front/decks/deck-file-deposit.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const js = (nom) => fileURLToPath(new URL(`../../../web/js/${nom}`, import.meta.url));
const T = await import(js('decks/decks-pure.js'));
const D = await import(js('documents/documents-pure.js'));

const erreur = (status, body) => ({ status, body });

test('route: encoded name, collapsed caption, omitted when empty', () => {
  assert.equal(T.fileDepositPath(143, 4, 'plan v2.png', ''),
    '/api/v3/ui/threads/143/decks/4/files?name=plan%20v2.png');
  assert.equal(T.fileDepositPath(143, 4, 'a.png', '  Vue   de face \n'),
    '/api/v3/ui/threads/143/decks/4/files?name=a.png&caption=Vue%20de%20face');
});

test('before sending: type, size, empty; an accepted file passes', () => {
  assert.equal(T.refusalBeforeDeposit({ name: 'a.png', type: 'image/png', size: 10 }), null);
  assert.equal(T.refusalBeforeDeposit({ name: 'devis.docx', type: '', size: 10 }), null); // the server decides
  // every type is sent; the server makes a generic file of it.
  assert.equal(T.refusalBeforeDeposit({ name: 'film.mp4', type: 'video/mp4', size: 10 }), null);
  assert.match(T.refusalBeforeDeposit({ name: 'gros.png', type: 'image/png', size: 101 * 1024 * 1024 }),
    /^gros\.png fait 101 Mo : un fichier est limité à 100 Mo/);
  assert.equal(T.refusalBeforeDeposit({ name: 'v.png', type: 'image/png', size: 0 }), 'v.png est vide : rien à ajouter.');
});

test('server refusals, in plain language, per file', () => {
  // An older server still refused the type.
  assert.match(T.depositRefusal(erreur(415, { error: 'type_refuse' }), 'x.bin'), /^x\.bin : ce type de fichier n’est pas accepté/);
  assert.match(T.depositRefusal(erreur(413, { error: 'attachment_too_large' }), 'g.png', 120 * 1024 * 1024), /g\.png fait 120 Mo/);
  assert.match(T.depositRefusal(erreur(413, { error: 'attachment_too_large' }), 'g.png'), /g\.png est trop gros/);
  // a size under the known ceiling is not said (it would contradict the refusal)
  assert.match(T.depositRefusal(erreur(413, { error: 'attachment_too_large' }), 'g.png', 200 * 1024), /^g\.png est trop gros : un fichier est limité à 100 Mo/);
  assert.equal(T.depositRefusal(erreur(422, { error: 'empty_attachment' }), 'v.png'), 'v.png est vide : rien à ajouter.');
  assert.match(T.depositRefusal(erreur(422, { error: 'invalid_field', fields: [{ name: 'caption' }] }), 'a.png'),
    /la légende est trop longue \(500 caractères au plus\)/);
  assert.match(T.depositRefusal(erreur(422, { error: 'invalid_field', fields: [{ name: 'name' }] }), 'a.png'), /son nom n’est pas accepté/);
  assert.match(T.depositRefusal(erreur(404, { error: 'not_found' }), 'a.png'), /introuvable ou inaccessible/);
  assert.match(T.depositRefusal(erreur(409, { error: 'thread_closed' }), 'a.png'), /le fil est fermé/);
  assert.match(T.depositRefusal(erreur(0, { error: 'reseau' }), 'a.png'), /Odea ne répond pas/);
  assert.match(T.depositRefusal(erreur(422, { error: 'secret_refuse' }), 'a.png'), /ressemble à un secret/);
  // an unexpected refusal keeps the server's reason
  assert.equal(T.depositRefusal(erreur(500, { error: 'x', why: 'Panne.' }), 'a.png'), 'a.png n’a pas été ajouté : Panne.');
});

test('progress: pending, uploading, done, with refusals', () => {
  const l = (...etats) => etats.map((e, i) => ({ state: e, name: `f${i}.png` }));
  assert.equal(T.progression(l('attente', 'attente', 'attente')).text, '3 fichiers à ajouter');
  assert.equal(T.progression(l('ok', 'envoi', 'attente')).text, '1 / 3 envoyé — envoi de f1.png…');
  assert.equal(T.progression(l('ok', 'ok', 'envoi')).text, '2 / 3 envoyés — envoi de f2.png…');
  const fini = T.progression(l('ok', 'ok', 'ok'));
  assert.equal(fini.text, '3 fichiers ajoutés à l’assemblage');
  assert.equal(fini.finished, true);
  assert.equal(T.progression(l('ok')).text, '1 fichier ajouté à l’assemblage');
  assert.equal(T.progression(l('ok', 'refus', 'ok')).text, '2 fichiers ajoutés à l’assemblage, 1 refusé');
  assert.equal(T.progression(l('refus', 'refus')).text, 'Aucun fichier ajouté, 2 refusés');
  assert.equal(T.progression(l('ok', 'attente')).text, '1 / 2 envoyé · 1 fichier à ajouter');
  // a refusal before sending does not enter "n / N envoyés"
  const avant = [{ state: 'refus', before: true, name: 'v.mp4' }, { state: 'attente', name: 'a.png' }];
  assert.equal(T.progression(avant).text, '1 fichier à ajouter · 1 refusé');
  assert.equal(T.progression([avant[0]]).text, '1 fichier refusé');
  assert.equal(T.progression([avant[0]]).finished, false);
  assert.equal(T.progression([avant[0], { state: 'ok', name: 'a.png' }]).text, '1 fichier ajouté à l’assemblage, 1 refusé');
  assert.equal(T.addLabel(1), 'Ajouter le fichier à l’assemblage');
  assert.equal(T.addLabel(3), 'Ajouter 3 fichiers à l’assemblage');
});

const ligne = (data, extra = {}) => ({ id: 9536, thread_id: 143, kind: 'system', event: 'document',
  content: 'texte du serveur', created_at: '2026-10-09T21:36:00Z', event_data: data, ...extra });

test('grouped line: recognized, clickable toward the working document', () => {
  const m = ligne({ actor: { name: 'expert-agora#k3' }, title: 'Maquettes', files: 2, document_id: 1, blocks: [76, 77], last_at: '2026-10-09T21:36:30Z' });
  assert.equal(T.isFilesLine(m), true);
  assert.equal(T.isDeckLine(m), true); // leads to the document, like its opening
  assert.equal(D.isDepositLine(m), false); // not a deposited Markdown document
  assert.equal(T.lineDocument(m, []), 1);
  // the opening and the deposit of a document are not this line
  assert.equal(T.isFilesLine(ligne({ actor: { name: 'x' }, title: 'Maquettes', deck: true, document_id: 1 })), false);
  assert.equal(D.isDepositLine(ligne({ actor: { name: 'x' }, title: 'Notes' })), true);
});

test('still-extensible grouped lines are re-read', () => {
  const t0 = Date.parse('2026-10-09T21:40:00Z');
  const recente = ligne({ actor: { name: 'x' }, title: 'M', files: 2, document_id: 1, blocks: [1, 2], last_at: '2026-10-09T21:38:00Z' });
  const vieille = ligne({ actor: { name: 'x' }, title: 'M', files: 1, document_id: 1, blocks: [3], last_at: '2026-10-09T21:20:00Z' }, { id: 9000 });
  const autre = ligne({ actor: { name: 'x' }, title: 'M', deck: true, document_id: 1 }, { id: 9001, created_at: '2026-10-09T21:39:00Z' });
  assert.deepEqual(T.linesToReread([recente, vieille, autre], t0), [9536]);
});

test('a handoff line in a transitional stage is re-read when first seen, whatever its age', () => {
  const t0 = Date.parse('2026-10-09T22:10:00Z');
  const rel = (stage, extra = {}) => ligne(
    { handoff: stage ? { handoff_id: 77, stage } : { handoff_id: 77, successor: 'y@m#2' } },
    { id: 9600, event: 'invited', created_at: '2026-10-09T21:00:00Z', ...extra });
  assert.equal(T.isHandoffStageLine(rel('note_deposited')), true);
  assert.equal(T.isHandoffStageLine(rel('launch_requested')), true);
  assert.equal(T.isHandoffStageLine(rel(null)), false); // completed takeover: no stage
  assert.equal(T.isHandoffStageLine(ligne({ handoff: { handoff_id: 77, stage: 'note_deposited' } })), false); // not invited
  assert.deepEqual(T.linesToReread([rel('note_deposited'), rel('launch_requested', { id: 9601 }), rel(null, { id: 9602 })], t0), [9600, 9601]);
});

test('a handoff line is no longer re-read after thirty minutes at the same stage', () => {
  const t0 = Date.parse('2026-10-09T22:00:00Z');
  const minutes = (n) => t0 + n * 60_000;
  const line = (stage, extra = {}) => ligne(
    { handoff: stage ? { handoff_id: 77, stage, ...extra } : { handoff_id: 77 } },
    { id: 9600, event: 'invited' });
  const reread = (seen, m, at) => T.linesToReread([m], minutes(at), 300, seen).length === 1;

  const abandoned = new Map();
  assert.equal(reread(abandoned, line('note_deposited'), 0), true);
  assert.equal(reread(abandoned, line('note_deposited'), 30), true);
  assert.equal(reread(abandoned, line('note_deposited'), 31), false);

  const sleeping = new Map();
  const asleep = line('note_deposited', { hibernated: true });
  assert.equal(reread(sleeping, asleep, 0), true);
  assert.equal(reread(sleeping, asleep, 180), true);
  // Woken after three hours: re-read until the final stage, which stops it.
  assert.equal(reread(sleeping, line('launch_requested', { hibernated: true }), 181), true);
  assert.equal(reread(sleeping, line(null), 182), false);

  // A new stage starts the thirty minutes again.
  const late = new Map();
  assert.equal(reread(late, line('note_deposited'), 0), true);
  assert.equal(reread(late, line('launch_requested'), 29), true);
  assert.equal(reread(late, line('launch_requested'), 59), true);
  assert.equal(reread(late, line('launch_requested'), 60), false);
});

test('a file filed in a document cannot be deleted; the 409 is stated plainly', () => {
  assert.equal(D.deletable({ genre: 'image', id: 80, message_id: null }), false);
  assert.equal(D.deletable({ genre: 'pdf', id: 81 }), false);
  assert.equal(D.deletable({ genre: 'image', id: 82, message_id: 9400 }), true);
  assert.equal(D.deletable({ genre: 'texte', id: 3 }), true);
  const e = erreur(409, { error: 'document_attachment' });
  assert.equal(D.deletionRefusal(e, 'Maquettes'), 'Ce fichier appartient à l’assemblage « Maquettes » : archiver son bloc dans l’assemblage.');
  assert.match(D.deletionRefusal(e), /appartient à un assemblage/);
  assert.equal(D.deletionRefusal(erreur(409, { error: 'autre' })), null);
});
