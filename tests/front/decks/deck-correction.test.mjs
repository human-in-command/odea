
import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const T = await import(fileURLToPath(new URL('../../../web/js/decks/decks-pure.ts', import.meta.url)));
const { answerCount, answerParts } = await import(fileURLToPath(new URL('../../../web/js/decks/decks-answer-pure.ts', import.meta.url)));

const texte = (id, content, extra = {}) => ({ id, type: 'text', content, status: 'to_review', version: 3, archived: false,
  remarks: [], open_proposals: [], ...extra });
const piece = (id, caption, extra = {}) => ({ id, type: 'attachment', content: null, caption, attachment: { id: 9, name: 'a.png' },
  status: 'to_review', version: 2, archived: false, remarks: [], open_proposals: [], ...extra });

test('what can be corrected: text of a block or section, caption of an attachment', () => {
  assert.equal(T.correctedField(texte(1, 'x')), 'content');
  assert.equal(T.correctedField({ type: 'section', content: 'T' }), 'content');
  assert.equal(T.correctedField(piece(2, 'L')), 'caption');
  assert.equal(T.isCaptionCorrection(piece(2, 'L')), true);
  assert.equal(T.isCaptionCorrection(texte(1, 'x')), false);
  assert.equal(T.isCaptionCorrection({ type: 'section', content: 'T' }), false);
  assert.equal(T.textToCorrect(piece(2, null)), '');
  assert.equal(T.textToCorrect(texte(1, '## T\nCorps')), '## T\nCorps');
});

test('correction body: read version and only the changed field', () => {
  const b = texte(412, 'Un texte\n');
  assert.deepEqual(T.correctionBody(b, 'Un texte corrigé\n'), { body: { version: 3, content: 'Un texte corrigé\n' } });
  assert.deepEqual(T.correctionBody(b, 'Autre\r\nligne'), { body: { version: 3, content: 'Autre\nligne' } });
  assert.deepEqual(T.correctionBody(piece(5, 'Avant'), ' Après '), { body: { version: 2, caption: 'Après' } });
  assert.deepEqual(T.correctionBody(piece(5, 'Avant'), '  '), { body: { version: 2, caption: '' } });
  assert.equal(T.correctionPath(140, 412), '/api/v3/ui/threads/140/blocks/412');
  assert.equal(T.versionsPath(140, 412), '/api/v3/threads/140/blocks/412/versions');
});

test('a correction refused upfront: nothing changed, empty text, too long', () => {
  const b = texte(1, 'Pareil');
  assert.match(T.correctionBody(b, ' Pareil \n').error, /Rien n’a changé/);
  assert.match(T.correctionBody(b, '   ').error, /vide/);
  assert.match(T.correctionBody(b, 'x'.repeat(T.CONTENT_MAX + 1)).error, /100000/);
  assert.match(T.correctionBody(piece(2, 'a'), 'b'.repeat(T.CAPTION_MAX + 1)).error, /500/);
  const s = { id: 3, type: 'section', content: 'Titre', version: 1 };
  assert.match(T.correctionBody(s, 't'.repeat(201)).error, /titre/);
  assert.match(T.correctionBody(s, `Titre\n${'d'.repeat(401)}`).error, /description/);
  assert.ok(T.correctionBody(s, '## Nouveau titre\nUne description').body);
});

test('refusals of a correction, stated plainly', () => {
  const e = (status, body) => ({ status, body });
  assert.match(T.correctionRefusal(e(0, null)), /Odea ne répond pas/);
  assert.match(T.correctionRefusal(e(422, { error: 'secret_refuse' })), /secret/);
  assert.match(T.correctionRefusal(e(409, { error: 'thread_closed' })), /fermé/);
  assert.match(T.correctionRefusal(e(409, { error: 'document_archived' })), /archivé/);
  assert.match(T.correctionRefusal(e(409, { error: 'block_archived' })), /archivé/);
  assert.equal(T.correctionRefusal(e(422, { error: 'invalid_field', why: 'trop long' })), 'trop long');
});

const corrected = (b, correction) => ({ ...b, correction: { content: null, caption: null, from_version: 2, rewritten: false, ...correction } });

test('gold is measured against the text before the correction, until someone else rewrites the panel', () => {
  const b = corrected(texte(1, '## Titre\nNeuf'), { content: '## Titre\nAncien' });
  assert.equal(T.textBeforeCorrection(b), '## Titre\nAncien');
  assert.equal(T.shownTextBefore(b, b.content), '## Titre\nAncien');
  assert.equal(T.shownTextBefore(b, 'Neuf'), 'Ancien');
  assert.equal(T.titleCorrected(b), false);
  assert.equal(T.titleCorrected(corrected(texte(1, '## Autre\nNeuf'), { content: '## Titre\nNeuf' })), true);
  assert.equal(T.textBeforeCorrection(corrected(texte(1, 'x'), { content: 'y', rewritten: true })), null);
  assert.equal(T.textBeforeCorrection(texte(1, 'x')), null);
  assert.equal(T.captionCorrected(corrected(piece(2, 'Neuve'), { caption: 'Avant' })), true);
  assert.equal(T.captionCorrected(corrected(piece(2, 'Avant'), { caption: 'Avant' })), false);
});

test('a section image is redrawn when its caption changes and when its gold leaves', () => {
  const section = { id: 7, type: 'attachment', caption: 'Avant', attachment: { id: 9, name: 'a.png' } };
  const fixed = corrected({ ...section, caption: 'Après' }, { caption: 'Avant' });
  const sent = { ...section, caption: 'Après' };
  const keys = [section, fixed, sent].map((b) => T.sectionAttachmentKey(b));
  assert.equal(new Set(keys).size, 3);
});

test('corrected panels are counted and named by the Send button', () => {
  const blocks = [corrected(texte(1, 'a'), { content: 'b' }), corrected(texte(2, 'a', { archived: true }), { content: 'b' }), texte(3, 'c')];
  assert.equal(T.correctedPanels(blocks), 1);
  assert.equal(answerParts({ blocks }), '1 correction');
  assert.equal(answerParts({ blocks, remarks: 2 }), '2 remarques, 1 correction');
  assert.equal(answerCount({ blocks }), 1);
});

test('a single-block reply keeps the pending correction while its text stands', () => {
  const known = corrected(texte(1, 'a'), { content: 'b' });
  assert.deepEqual(T.mergeBlockUpdate(known, texte(1, 'a')).correction, known.correction);
  assert.equal(T.mergeBlockUpdate(known, texte(1, 'z', { version: 4 })).correction, undefined);
  const chosen = T.mergeBlockUpdate(known, texte(1, 'a', { version: 4, status: 'kept' }));
  assert.deepEqual(chosen.correction, known.correction);
});

test('history: each version states its action, and one from a proposal says so', () => {
  const nommer = (a) => a && a.name;
  const v = (version, operation, extra = {}) => ({ version, operation, by: { name: 'Emma' }, at: '2026-10-10T09:00:00Z', proposal: null,
    status: 'to_review', archived: false, ...extra });
  assert.equal(T.versionLine(v(1, 'add'), nommer).what, 'Ajouté par Emma');
  assert.equal(T.versionLine(v(2, 'edit'), nommer).what, 'Modifié par Emma');
  assert.equal(T.versionLine(v(2, 'edit'), nommer).proposal, null);
  const p = T.versionLine(v(3, 'edit', { proposal: 15 }), nommer);
  assert.equal(p.what, 'Modifié par Emma');
  assert.equal(p.proposal, 'issue de la proposition #15');
  assert.equal(T.versionLine(v(4, 'archive', { proposal: 16 }), nommer).what, 'Archivé par Emma');
  assert.equal(T.versionLine(v(5, 'status', { status: 'kept' }), nommer, T.DEFAULT_CHOICE).what, 'Garder par Emma');
  assert.equal(T.versionLine(v(6, 'status', { status: 'to_review' }), nommer).what, 'Remis à voir par Emma');
  assert.equal(T.versionLine(v(7, 'move'), nommer).what, 'Déplacé par Emma');
  assert.equal(T.versionLine(v(8, 'restore'), nommer).what, 'Restauré par Emma');
  assert.equal(T.versionLine(v(9, 'inconnu'), nommer).what, 'inconnu par Emma');
  assert.deepEqual(T.recentVersions([v(1, 'add'), v(3, 'status'), v(2, 'edit')]).map((x) => x.version), [3, 2, 1]);
});
