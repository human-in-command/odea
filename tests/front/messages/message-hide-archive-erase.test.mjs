
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';
import { currentAppLanguage, setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

const js = (f) => fileURLToPath(new URL(`../../../web/js/${f}`, import.meta.url));
const D = await import(js('documents/documents-pure.ts'));
const P = await import(js('attachments/attachments-pure.ts'));

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`FAIL: ${nom}\n  ${e.message}`); }
}

cas('a server without hide/archive support is detected by missing fields', () => {
  assert.equal(D.carriesHide({ id: 1, content: 'x' }), false);
  assert.equal(D.carriesHide({ id: 1, hidden: false }), true);
  assert.equal(D.carriesHide(null), false);
  assert.equal(D.carriesAttachmentArchive({ id: 3, name: 'a.png' }), false);
  assert.equal(D.carriesAttachmentArchive({ id: 3, archived_at: null }), true);
});

cas('routes: /api/v3, never /v2; hide and erase do not use DELETE', () => {
  assert.equal(D.hidePath(140, 9, true), '/api/v3/threads/140/messages/9/hide');
  assert.equal(D.hidePath(140, 9, false), '/api/v3/threads/140/messages/9/unhide');
  assert.equal(D.attachmentArchivePath(140, 12, 'archiver'), '/api/v3/ui/threads/140/attachments/12/archiver');
  assert.equal(D.attachmentArchivePath(140, 12, 'restaurer'), '/api/v3/ui/threads/140/attachments/12/restaurer');
  assert.equal(D.erasePath(140, 'message', 9), '/api/v3/ui/threads/140/messages/9/erase');
  assert.equal(D.erasePath(140, 'piece', 12), '/api/v3/ui/threads/140/attachments/12/erase');
  assert.equal(D.erasePath(140, 'document', 133), '/api/v3/ui/threads/140/documents/133/erase');
  assert.deepEqual(D.eraseBody('document', 'x'), { reason: 'x' });
  assert.deepEqual(D.eraseBody('piece', 'x'), { reason: 'x' });
});

cas('hidden message line shows who and when', () => {
  assert.equal(D.hiderName('emma@odea', 'emma@odea', 'Emma'), 'Emma');
  assert.equal(D.hiderName('emma@odea', 'claude@host', 'Expert'), 'emma');
  assert.equal(D.hiderName('operateur:host'), 'l’opérateur');
  assert.equal(D.hiderName(null), 'quelqu’un');
  assert.equal(D.hiddenLabel('Emma', '10/10 12:12'), 'Message masqué par Emma · 10/10 12:12');
  assert.equal(D.hiddenLabel('Emma', ''), 'Message masqué par Emma');
});

cas('archived attachments are separated and counted by the filter', () => {
  const p = D.partitionAttachments([{ id: 1 }, { id: 2, archived_at: '2026-10-10T10:00:00Z' }, { id: 3, archived_at: null }]);
  assert.deepEqual(p.vivantes.map((x) => x.id), [1, 3]);
  assert.deepEqual(p.archivees.map((x) => x.id), [2]);
  assert.equal(D.archivedOnesLabel(2), 'Archivées · 2');
  assert.equal(D.archivedAttachmentLabel('emma@odea', '10/10 12:12'), 'Archivée par emma · 10/10 12:12');
  assert.equal(D.archiveReturn('plan.pdf'), '« plan.pdf » archivée');
  assert.equal(P.archivedLabel({ name: 'a.png' }), 'Pièce archivée · a.png');
  assert.equal(P.archivedLabel({}), 'Pièce archivée');
});

cas('erasure reason is mandatory, at most 500 characters', () => {
  assert.equal(D.erasureCause(''), null);
  assert.equal(D.erasureCause('   \n '), null);
  assert.equal(D.erasureCause('  un jeton publié  '), 'un jeton publié');
  assert.equal(D.erasureCause('x'.repeat(500)).length, 500);
  assert.equal(D.erasureCause('x'.repeat(501)), null);
});

cas('dialog warns of irreversibility and points to the reversible action', () => {
  const m = D.eraseText('message', '');
  assert.equal(m.titre, 'Effacer définitivement ce message');
  assert.match(m.avis, /^Le contenu/);
  assert.match(m.avis, /ne se défait pas/);
  assert.match(m.avis, /secret/);
  assert.match(m.avis, /masque-le/);
  assert.doesNotMatch(D.eraseText('message', '', false).avis, /masque/);
  const p = D.eraseText('piece', 'cle.txt');
  assert.match(p.avis, /^« cle\.txt » : le contenu/);
  assert.match(p.avis, /archive-le/);
  assert.equal(D.eraseText('document', 'Plan').titre, 'Effacer définitivement ce document');
});

cas('422 reason_required and 409 system_line are explained plainly, others go to the error box', () => {
  const e = (status, error) => ({ status, body: { error } });
  assert.match(D.eraseRefusal(e(422, 'reason_required')), /raison est obligatoire/);
  assert.match(D.eraseRefusal(e(409, 'system_line')), /ne s’efface pas/);
  assert.equal(D.eraseRefusal(e(403, 'humain_non_participant')), null);
  assert.equal(D.eraseRefusal(null), null);
});

cas('erasure uses the active language only when no refusal or API message is available', () => {
  const previous = currentAppLanguage();
  try {
    setAppLanguage('en');
    assert.equal(D.eraseErrorText({}), 'Error.');
    assert.equal(D.eraseErrorText({ message: 'Offline' }), 'Offline');
    const refusal = { status: 422, body: { error: 'reason_required' }, message: 'Invalid' };
    assert.equal(D.eraseErrorText(refusal), D.eraseRefusal(refusal));
    setAppLanguage('fr');
    assert.equal(D.eraseErrorText({}), 'Erreur.');
  } finally {
    setAppLanguage(previous);
  }
});

console.log(`${n - echecs}/${n} cases`);
if (echecs) throw new Error(`${echecs} failure(s)`);
