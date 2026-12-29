
import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const T = await import(fileURLToPath(new URL('../../../web/js/decks/decks-pure.ts', import.meta.url)));

const texte = (id, content, extra = {}) => ({ id, type: 'text', content, status: 'to_review', version: 3, archived: false,
  remarks: [], open_proposals: [], ...extra });
const piece = (id, caption, extra = {}) => ({ id, type: 'attachment', content: null, caption, attachment: { id: 9, name: 'a.png' },
  status: 'to_review', version: 2, archived: false, remarks: [], open_proposals: [], ...extra });

test('a v65 server is recognized by blocks carrying open_proposals', () => {
  assert.equal(T.proposable(texte(1, 'x')), true);
  const avant = texte(1, 'x');
  delete avant.open_proposals;
  assert.equal(T.proposable(avant), false);
  assert.deepEqual(T.openOnesOf(avant), []);
  assert.deepEqual(T.openOnesOf(texte(1, 'x', { open_proposals: [15, 'x', 16] })), [15, 16]);
  assert.equal(T.proposable(null), false);
});

test('proposal count of a document: an integer from the server, 0 otherwise', () => {
  assert.equal(T.documentProposals({ open_proposals: 2 }), 2);
  assert.equal(T.documentProposals({}), 0);
  assert.equal(T.documentProposals(null), 0);
  assert.equal(T.proposalsLabel(1), '1 proposition');
  assert.equal(T.proposalsLabel(3), '3 propositions');
});

test('routes: UI write routes, under /api/v3, never /v2', () => {
  assert.equal(T.proposalPath(140, 15), '/api/v3/threads/140/proposals/15');
  assert.equal(T.decidePath(140, 15, 'accept'), '/api/v3/ui/threads/140/proposals/15/accept');
  assert.equal(T.decidePath(140, 15, 'reject'), '/api/v3/ui/threads/140/proposals/15/reject');
});

test('unified diff into readable lines: additions, removals, context, gaps between hunks', () => {
  const diff = '--- bloc #412 v3\n+++ proposition #15\n@@ -1,3 +1,3 @@\n Avant\n-Ancien\n+Nouveau\n+Ajout\n'
    + '@@ -10,2 +11,2 @@\n Loin\n-Fin\n \n';
  const l = T.diffLines(diff);
  assert.deepEqual(l.map((x) => x.kind), ['contexte', 'retrait', 'ajout', 'ajout', 'saut', 'contexte', 'retrait', 'contexte']);
  assert.deepEqual(l.slice(0, 4).map((x) => x.text), ['Avant', 'Ancien', 'Nouveau', 'Ajout']);
  assert.equal(l[7].text, '');
  assert.deepEqual(T.diffSummary(l), { additions: 2, removals: 2 });
  assert.deepEqual(T.diffLines(''), []);
  assert.deepEqual(T.diffLines(null), []);
  assert.deepEqual(T.diffLines('\\ No newline at end of file\n'), []);
});

test('a replaced line: removal before addition, even if the diff gives them in reverse order', () => {
  const l = T.diffLines('@@ -1,4 +1,4 @@\n Avant\n+Nouveau\n+Autre\n-Ancien\n Milieu\n+Seul\n-Vieux\n-Vieux 2\n Fin\n');
  assert.deepEqual(l.map((x) => `${x.kind[0]}${x.text}`),
    ['cAvant', 'rAncien', 'aNouveau', 'aAutre', 'cMilieu', 'rVieux', 'rVieux 2', 'aSeul', 'cFin']);
  const s = T.diffLines('@@ -1 +1 @@\n+Un\n@@ -9 +9 @@\n-Deux\n');
  assert.deepEqual(s.map((x) => x.kind), ['ajout', 'saut', 'retrait']);
});

test('a read proposal: what it proposes, stated plainly', () => {
  const nommer = (a) => a && a.name;
  const p = { id: 15, block: 412, operation: 'edit', author: { name: 'Nexus' }, reason: 'coquille', state: 'open',
    stale: false, base_version: 3, block_version: 3 };
  assert.equal(T.proposalTitle(p, nommer), 'Nexus propose une modification');
  assert.equal(T.proposalTitle({ ...p, operation: 'archive' }, nommer), 'Nexus propose d’archiver ce panneau');
  assert.equal(T.proposalTitle({ ...p, author: null }, nommer), 'Quelqu’un propose une modification');
  assert.equal(T.staleNotice(p), null);
  assert.match(T.staleNotice({ ...p, stale: true, block_version: 5 }), /texte antérieur du panneau/);
  assert.equal(T.decidableItem(p), true);
  assert.equal(T.decidableItem({ ...p, state: 'accepted' }), false);
});

test('refusals of a correction or decision, stated plainly', () => {
  const e = (status, body) => ({ status, body });
  assert.match(T.proposalRefusal(e(0, null)), /Odea ne répond pas/);
  assert.match(T.proposalRefusal(e(422, { error: 'secret_refuse' })), /secret/);
  assert.match(T.proposalRefusal(e(409, { error: 'proposal_closed', state: 'rejected' })), /déjà refusée/);
  assert.match(T.proposalRefusal(e(409, { error: 'proposal_closed', state: 'accepted' })), /déjà acceptée/);
  assert.match(T.proposalRefusal(e(409, { error: 'thread_closed' })), /fermé/);
  assert.match(T.proposalRefusal(e(409, { error: 'document_archived' })), /archivé/);
  assert.match(T.proposalRefusal(e(409, { error: 'block_archived' })), /archivé/);
  assert.match(T.proposalRefusal(e(404, { error: 'not_found' })), /ne sait pas encore/);
  assert.match(T.proposalRefusal(e(405, {})), /ne sait pas encore/);
  assert.equal(T.proposalRefusal(e(422, { error: 'invalid_field', why: 'contenu : trop long' })), 'contenu : trop long');
});

test('current state of a stale refusal: stale_version (correction) or proposal_stale (decision)', () => {
  const bloc = { id: 412, version: 5, content: 'Le texte actuel' };
  assert.deepEqual(T.staleState({ status: 409, body: { error: 'stale_version', block: bloc, current_version: 5 } }),
    { bloc, version: 5 });
  assert.deepEqual(T.staleState({ status: 409, body: { error: 'proposal_stale', block: bloc, current_version: 5, base_version: 3 } }),
    { bloc, version: 5 });
  assert.equal(T.staleState({ status: 409, body: { error: 'proposal_closed' } }), null);
  assert.equal(T.staleState({ status: 409, body: { error: 'stale_version' } }), null);
  assert.equal(T.staleState(null), null);
});
