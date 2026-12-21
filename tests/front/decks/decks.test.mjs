// Pure unit tests: a review deck in the Documents view — section headers drawn from
// Markdown headings, cards to decide, filter, summary, pairs of attachments, keyboard
// and finger actions, status in one action, version conflict, link from the thread
// line.
//
// COMMAND (from the repository root):
//   node --test tests/front/decks/decks.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/decks/decks-pure.js', import.meta.url));
const T = await import(chemin);

const texte = (id, content, extra = {}) => ({ id, type: 'text', content, status: 'to_review', version: 1,
  archived: false, remarks: [], ...extra });
const piece = (id, extra = {}) => ({ id, type: 'attachment', content: null, attachment: { id: 100 + id, name: `c${id}.png`,
  type: 'image/png' }, caption: `capture ${id}`, status: 'to_review', version: 1, archived: false, remarks: [], ...extra });

const BLOCS = [
  texte(1, 'Introduction sans titre'),
  texte(2, '## 1 · Fils — liste aérée\n\n- Fonctionnel : de l’air', { heading_only: true }),
  piece(3, { status: 'kept' }),
  piece(4),
  texte(5, '# 2 · Réseau', { heading_only: true }),
  piece(6, { status: 'discarded' }),
  texte(7, 'Un avis à trancher', { status: 'to_redo' }),
  piece(8, { archived: true, status: 'kept' }),
];

test('isHeader: a section, or text marked by the server as heading_only', () => {
  assert.equal(T.isHeader(BLOCS[1]), true);
  assert.equal(T.isHeader({ id: 9, type: 'section' }), true);
  assert.equal(T.isHeader(BLOCS[0]), false);
  // the screen guesses nothing: a title the server does not mark is a card
  assert.equal(T.isHeader(texte(9, '## Titre', { heading_only: false })), false);
  assert.equal(T.isHeader(texte(9, '## Titre')), false);
});

test('headerTitle: first line without its hashes', () => {
  assert.equal(T.headerTitle(BLOCS[1]), '1 · Fils — liste aérée');
  assert.equal(T.headerTitle(texte(9, '### Titre ##')), 'Titre');
  // the inline Markdown of a heading is not shown raw (table of contents, phone)
  assert.equal(T.headerTitle(texte(9, '## 1 · Fils `taille S` **vite**')), '1 · Fils taille S vite');
});

test('isCard: any live block that is not a header', () => {
  assert.deepEqual(BLOCS.filter(T.isCard).map((b) => b.id), [1, 3, 4, 6, 7]);
});

test('sections: drawn from headings, blocks before the first heading separate', () => {
  const s = T.sections(BLOCS);
  assert.deepEqual(s.map((x) => x.entete && x.entete.id), [null, 2, 5]);
  assert.deepEqual(s.map((x) => x.titre), ['', '1 · Fils — liste aérée', '2 · Réseau']);
  assert.deepEqual(s.map((x) => x.blocs.map((b) => b.id)), [[1], [3, 4], [6, 7, 8]]);
});

test('sections: a document without blocks', () => {
  assert.deepEqual(T.sections([]), []);
});

test('filter: all, to_review, kept, discarded, to_redo, captures', () => {
  const ids = (f) => T.filteredView(BLOCS, f).cartes.map((b) => b.id);
  assert.deepEqual(ids('tout'), [1, 3, 4, 6, 7, 8]);
  assert.deepEqual(ids('to_review'), [1, 4]);
  assert.deepEqual(ids('kept'), [3]); // the archived one is never decided nor filtered
  assert.deepEqual(ids('discarded'), [6]);
  assert.deepEqual(ids('to_redo'), [7]);
  assert.deepEqual(ids('captures'), [3, 4, 6, 8]);
  assert.deepEqual(ids('nimporte'), [1, 3, 4, 6, 7, 8]);
});

test('filter: a section without kept cards disappears, its title too', () => {
  const v = T.filteredView(BLOCS, 'discarded');
  assert.deepEqual(v.sections.map((s) => s.titre), ['2 · Réseau']);
  assert.deepEqual(v.sections[0].blocs.map((b) => b.id), [6]);
  // without a filter, a section made of its heading alone stays
  const seul = T.filteredView([texte(1, '# Seul', { heading_only: true })], 'tout');
  assert.equal(seul.sections.length, 1);
});

test('phoneView: a heading without cards becomes a card, one with cards stays above them', () => {
  const alone = T.phoneView(T.filteredView([texte(1, '# One', { heading_only: true }), texte(2, '# Two', { heading_only: true })], 'tout'));
  assert.deepEqual(alone.cartes.map((b) => b.id), [1, 2]);
  assert.ok(alone.sections.every((s) => s.entete === null));
  const full = T.filteredView(BLOCS, 'tout');
  const shown = new Set(T.phoneView(full).sections.flatMap((s) => [s.entete, ...s.blocs].filter(Boolean).map((b) => b.id)));
  assert.deepEqual([...shown].sort((a, b) => a - b), full.sections.flatMap((s) => [s.entete, ...s.blocs].filter(Boolean).map((b) => b.id)).sort((a, b) => a - b));
});

test('counts: per filter, archived excluded', () => {
  assert.deepEqual(T.accounts(BLOCS), { tout: 5, to_review: 2, kept: 1, discarded: 1, to_redo: 1, captures: 3 });
});

test('summary: decided out of total, bar parts', () => {
  const b = T.summary(BLOCS);
  assert.equal(b.total, 5);
  assert.equal(b.tranches, 3);
  assert.deepEqual(b.parts.map((p) => [p.statut, p.pct]), [['kept', 20], ['to_redo', 20], ['discarded', 20], ['commente', 0]]);
  assert.deepEqual(T.summary([]).parts.map((p) => p.pct), [0, 0, 0, 0]);
});

test('rows: one block per row, two neighboring attachments no longer sit side by side', () => {
  const r = T.rows([piece(1), piece(2), piece(3), texte(4, 'x'), piece(5), piece(6)]);
  assert.deepEqual(r.map((x) => x.map((b) => b.id)), [[1], [2], [3], [4], [5], [6]]);
});

test('clickStatus: one action; clicking the already set status reverts to to_review', () => {
  assert.equal(T.clickStatus('to_review', 'kept'), 'kept');
  assert.equal(T.clickStatus('kept', 'discarded'), 'discarded');
  assert.equal(T.clickStatus('kept', 'kept'), 'to_review');
  assert.equal(T.clickStatus('to_review', 'to_review'), null);
});

test('keyStroke: R, F, E, space, J, K, C', () => {
  assert.deepEqual(T.keyStroke('r'), { statut: 'kept' });
  assert.deepEqual(T.keyStroke('R'), { statut: 'kept' });
  assert.deepEqual(T.keyStroke('f'), { statut: 'to_redo' });
  assert.deepEqual(T.keyStroke('e'), { statut: 'discarded' });
  assert.deepEqual(T.keyStroke(' '), { plusTard: true });
  assert.deepEqual(T.keyStroke('j'), { aller: 1 });
  assert.deepEqual(T.keyStroke('ArrowDown'), { aller: 1 });
  assert.deepEqual(T.keyStroke('k'), { aller: -1 });
  assert.deepEqual(T.keyStroke('c'), { remarque: true });
  assert.equal(T.keyStroke('x'), null);
});

test('swipe: left to the next card, right to the previous, never a decision', () => {
  assert.equal(T.swiped(-120, 10), 1);
  assert.equal(T.swiped(120, 10), -1);
  assert.equal(T.swiped(30, 5), null); // too short
  assert.equal(T.swiped(90, 80), null); // slanted
  assert.equal(T.swiped(5, -140), null); // up and down: the card scrolls
  assert.equal(T.swiped(5, 140), null);
});

test('neighbor: without wrapping', () => {
  const ids = [1, 3, 4];
  assert.equal(T.neighbor(ids, 3, 1), 4);
  assert.equal(T.neighbor(ids, 4, 1), null);
  assert.equal(T.neighbor(ids, 1, -1), null);
  assert.equal(T.neighbor(ids, 9, 1), 1);
  assert.equal(T.neighbor([], 9, 1), null);
});

test('nextAfter: the card that follows once the list changes', () => {
  // the decided block 3 leaves the "to see" filter: we move to 4
  assert.equal(T.nextAfter([1, 3, 4], 3, [1, 4]), 4);
  // it stays in the list: the next one
  assert.equal(T.nextAfter([1, 3, 4], 3, [1, 3, 4]), 4);
  // it was the last: the previous remaining one
  assert.equal(T.nextAfter([1, 3, 4], 4, [1, 3]), 3);
  assert.equal(T.nextAfter([1, 3, 4], 4, [1, 3, 4]), 4);
  assert.equal(T.nextAfter([3], 3, []), null);
});

test('replaceBlock: the block reread after a conflict takes its place, nothing else moves', () => {
  const frais = piece(4, { version: 3, status: 'kept' });
  const apres = T.replaceBlock(BLOCS, frais);
  assert.equal(apres.find((b) => b.id === 4).version, 3);
  assert.equal(apres.length, BLOCS.length);
  assert.equal(apres[0], BLOCS[0]);
  assert.equal(T.replaceBlock(BLOCS, piece(99)).length, BLOCS.length);
});

test('conflict: 409 stale_version returns the current block and a readable message', () => {
  const corps = { error: 'stale_version', why: 'Le bloc 4 a changé (version 3, tu as lu la 1).',
    block: piece(4, { version: 3, status: 'discarded' }) };
  const c = T.conflict({ status: 409, body: corps });
  assert.equal(c.bloc.version, 3);
  assert.match(c.message, /a changé/);
  assert.match(c.message, /écarter/);
  assert.equal(T.conflict({ status: 409, body: { error: 'block_archived' } }), null);
  assert.equal(T.conflict({ status: 500, body: {} }), null);
});

test('thread line: opening of a review deck, its ID', () => {
  const m = { kind: 'system', event: 'document', created_at: '2026-10-09T19:31:00Z',
    event_data: { title: 'Refonte', deck: true, document_id: 2 } };
  assert.equal(T.isDeckLine(m), true);
  assert.equal(T.lineDocument(m, []), 2);
  assert.equal(T.isDeckLine({ kind: 'system', event: 'document', event_data: { title: 'x' } }), false);
  assert.equal(T.isDeckLine({ kind: 'texte' }), false);
  // a line from before the number: the document with the same title opened at the same
  // instant
  const ancien = { ...m, event_data: { title: 'Refonte', deck: true } };
  const docs = [{ id: 1, title: 'Refonte', created_at: '2026-10-08T10:00:00Z' },
    { id: 5, title: 'Refonte', created_at: '2026-10-09T19:31:00Z' },
    { id: 6, title: 'Autre', created_at: '2026-10-09T19:31:00Z' }];
  assert.equal(T.lineDocument(ancien, docs), 5);
  // otherwise the last one with the same title
  assert.equal(T.lineDocument({ ...ancien, created_at: '2026-10-10T00:00:00Z' }, docs), 5);
  assert.equal(T.lineDocument({ ...ancien, event_data: { title: 'Inconnu', deck: true } }, docs), null);
});

test('labels: status, summary, remarks, position', () => {
  assert.equal(T.LABELS.to_redo, 'Reprendre');
  assert.equal(T.summaryLabel({ tranches: 4, total: 13 }), '4 / 13');
  assert.equal(T.remarksLabel(0), 'aucune remarque');
  assert.equal(T.remarksLabel(1), '1 remarque');
  assert.equal(T.remarksLabel(3), '3 remarques');
  assert.equal(T.positionLabel([1, 3, 4], 3), '2 / 3');
  assert.equal(T.positionLabel([1, 3, 4], 9), '— / 3');
});

test('stackBottom: all decided, or what remains and what was set aside for later', () => {
  const tout = [piece(1, { status: 'kept' }), piece(2, { status: 'discarded' }), texte(3, '# Titre', { heading_only: true })];
  assert.deepEqual(T.stackBottom(tout, new Set()), { titre: 'Tout est tranché.', sousTitre: '2 blocs tranchés sur 2.', plusTard: [] });
  const reste = [piece(1, { status: 'kept' }), piece(2), texte(4, 'avis'), piece(5, { archived: true })];
  const f = T.stackBottom(reste, new Set([2, 1]));
  assert.equal(f.titre, 'Fin de la pile.');
  assert.equal(f.sousTitre, '1 bloc tranché sur 3 · 2 à voir.');
  // "later": those set aside and still to see, in document order
  assert.deepEqual(f.plusTard.map((b) => b.id), [2]);
});

test('real headers (a real document): neither in summary, nor in filters, nor in Captures only', () => {
  // the shape of the real document: 13 "## …" headers followed by their text, 30
  // attachments
  const blocs = [];
  let id = 1;
  for (let s = 0; s < 13; s++) {
    blocs.push(texte(id++, `## ${s} · Section · taille S\n- **Fonctionnel** : quelque chose.\n- **Technique** : autre chose.`, { heading_only: true }));
    for (let p = 0; p < (s < 4 ? 3 : 2); p++) blocs.push(piece(id++));
  }
  assert.equal(blocs.filter((b) => b.type === 'attachment').length, 30);
  assert.equal(blocs.filter(T.isHeader).length, 13);
  assert.deepEqual(T.accounts(blocs), { tout: 30, to_review: 30, kept: 0, discarded: 0, to_redo: 0, captures: 30 });
  assert.equal(T.summaryLabel(T.summary(blocs)), '0 / 30');
  assert.equal(T.filteredView(blocs, 'captures').cartes.length, 30);
});

test('header: blank lines and leading spaces tolerated; ##attached is not a heading', () => {
  assert.equal(T.cardTitle(texte(1, '\n\n## Titre\ntexte')), 'Titre');
  assert.equal(T.cardTitle(texte(1, '  \r\n  ## Titre')), 'Titre');
  assert.equal(T.headerTitle(texte(1, '\n## Titre\ntexte')), 'Titre');
  assert.equal(T.cardTitle(texte(1, '##Titre')), null);
  assert.equal(T.cardTitle(texte(1, '')), null);
  assert.equal(T.headerBody(texte(1, '\n## Titre\nla suite\nencore')), 'la suite\nencore');
});

test('titled card: a heading followed by a table', () => {
  const b = texte(79, '## Tableau d’arbitrage\n\n| Dépôt | Décision |\n|---|---|\n| a | garder |');
  assert.equal(T.isHeader(b), false);
  assert.equal(T.isCard(b), true);
  assert.equal(T.cardTitle(b), 'Tableau d’arbitrage');
  assert.equal(T.headerBody(b).startsWith('| Dépôt'), true);
});

test('titled card: a heading followed by paragraphs', () => {
  const p = 'Ce dossier n’a pas de dépôt git ; il reste à décider de le garder ou non sur le poste. ';
  const corps = (p.repeat(6)).slice(0, 471);
  assert.equal(corps.length, 471);
  const b = texte(81, `## Dossiers sans dépôt git\n\n${corps.slice(0, 200)}\n\n${corps.slice(200)}`);
  assert.equal(T.isHeader(b), false);
  assert.equal(T.cardTitle(b), 'Dossiers sans dépôt git');
  // a heading names its group, not a card
  assert.equal(T.cardTitle(texte(1, '## Contexte', { heading_only: true })), null);
  assert.equal(T.cardTitle(texte(1, 'Pas de titre')), null);
});

test('laidOutRows: a panel stands beside the one before it, only where the agent said so', () => {
  const rows = (blocks, all = blocks) => T.laidOutRows(blocks, all).map((r) => r.map((b) => b.id));
  const p = (id, beside, extra = {}) => texte(id, `P${id}`, { beside, ...extra });
  assert.deepEqual(rows([p(1, false), p(2, true), p(3, true), p(4, false)]), [[1, 2, 3], [4]]);
  // nothing above to stand beside: the top of a deck, or of a chapter
  const heading = texte(2, '## Chapter', { heading_only: true });
  assert.deepEqual(rows([p(1, true), heading, p(3, true)]), [[1], [2], [3]]);
  // a panel older than agent-made layouts opens its own row, and can have a neighbor
  assert.deepEqual(rows([p(1, null), p(2, null), p(3, true)]), [[1], [2, 3]]);
  // a panel the filter hides still separates its neighbors; an archived one is gone
  const all = [p(1, false), p(2, false), p(3, true)];
  assert.deepEqual(rows([all[0], all[2]], all), [[1], [3]]);
  assert.deepEqual(rows([p(1, false), p(3, true)], [p(1, false), p(2, false, { archived: true }), p(3, true)]), [[1, 3]]);
});

test('a panel holds several contents: one card, one decision, remarks on each content', () => {
  const human = [{ id: 10, body: 'plus clair', author: { agent_type: 'human' } }];
  const content = (id, extra = {}) => piece(id, { panel: 1, status: null, choices: [], ...extra });
  const blocks = (extra) => T.withPanels([texte(1, '## C'), content(2), content(3, extra), texte(4, 'Suivant')]);
  const b = blocks();
  assert.deepEqual(T.panelContents(b[0]).map((x) => x.id), [1, 2, 3]);
  assert.deepEqual(T.filteredView(b, 'tout').cartes.map((x) => x.id), [1, 4]);
  // a filter on images finds the panel that holds some
  assert.deepEqual(T.filteredView(b, 'captures').cartes.map((x) => x.id), [1]);
  assert.equal(T.accounts(b).tout, 2);
  assert.equal(T.accounts(b).to_review, 2);
  // a remark on one content answers the whole panel
  assert.deepEqual(T.filteredView(blocks({ remarks: human }), 'to_review').cartes.map((x) => x.id), [4]);
  // a change in one content brings the whole panel back as new
  assert.deepEqual(T.onlyNew(b, [3]).map((x) => x.id), [1, 2, 3]);
  // a content reread replaces the one its panel shows
  const reread = T.replaceBlock(b, { ...b[2], caption: 'nouvelle' });
  assert.equal(reread[0].contents[1].caption, 'nouvelle');
  // a content moves inside its panel, a panel after a whole panel
  assert.deepEqual(T.targetsList(b, 3, false).map((x) => x.after), [1, 2]);
  assert.deepEqual(T.targetsList(b, 4, false).map((x) => [x.after, x.actuelle]), [[0, false], [1, true]]);
  // side by side: a whole panel counts for one
  const side = T.withPanels([texte(1, 'A', { beside: false }), content(2), texte(4, 'B', { beside: true })]);
  assert.deepEqual(T.laidOutRows([side[0], side[2]], side).map((r) => r.map((x) => x.id)), [[1, 4]]);
  // without the block that opens its panel, a content shows on its own
  assert.deepEqual(T.filteredView(T.withPanels([content(2)]), 'tout').cartes.map((x) => x.id), [2]);
});

// a panel without choices: the server gives it no status
const sansChoix = (id, extra = {}) => texte(id, `Pour information ${id}`, { status: null, choices: [], ...extra });

test('a panel without choices: shown, but neither to_review, nor counted, nor signed', () => {
  const blocs = [sansChoix(1), texte(2, 'A', { status: 'kept' }), texte(3, 'B'), sansChoix(4, { remarks: [{ id: 10, body: 'vu', author: { agent_type: 'human' } }] })];
  assert.deepEqual(blocs.map(T.asksDecision), [false, true, true, false]);
  assert.deepEqual(blocs.filter(T.isCard).map((b) => b.id), [1, 2, 3, 4]);
  assert.deepEqual(T.filteredView(blocs, 'tout').cartes.map((b) => b.id), [1, 2, 3, 4]);
  assert.deepEqual(T.filteredView(blocs, 'to_review').cartes.map((b) => b.id), [3]);
  const b = T.summary(blocs);
  assert.equal(T.summaryLabel(b), '1 / 2');
  assert.equal(b.par.commente, 0);
  assert.equal(b.parts.find((p) => p.statut === 'kept').pct, 50);
  assert.equal(T.blockSign(blocs[0]), null);
  assert.equal(T.blockSign(blocs[3]), null);
  assert.deepEqual(T.doneForm({ nature: 'decide' }, [blocs[0], blocs[1]]), { forme: 'grand', reste: 0 });
  // nothing to decide at all: the end of the pile does not speak of decisions
  assert.deepEqual(T.stackBottom([sansChoix(1)], new Set([1])), { titre: 'Fin de la pile.', sousTitre: '', plusTard: [] });
});

test('panel choices: its own only; no decision shortcut without choices', () => {
  const avec = { choices: [{ key: 'oui', label: 'Oui', resume: false }, { key: 'non', label: 'Non', resume: true }] };
  assert.deepEqual(T.blockChoices(avec).map((c) => [c.cle, c.libelle, c.reprise]), [['oui', 'Oui', false], ['non', 'Non', true]]);
  assert.deepEqual(T.blockChoices(sansChoix(1)), []);
  assert.deepEqual(T.blockChoices(null), []);
  for (const k of ['1', 'r', 'e']) assert.equal(T.keyStroke(k, []), null);
  assert.deepEqual(T.keyStroke('c', []), { remarque: true });
});

const humain = (id, block) => ({ id, block, body: 'vu', author: { agent_type: 'human', handle: 'emma@odea' }, created_at: '2026-10-10T00:00:00Z' });
const agent = (id) => ({ id, body: 'note', by: { agent_type: 'claude', handle: 'a@host' }, at: '2026-10-10T00:00:00Z' });

test('a block commented by a human counts as handled and leaves to_review', () => {
  const blocs = [
    texte(1, 'Un', { remarks: [humain(10)] }),
    texte(2, 'Deux'),
    texte(3, 'Trois', { status: 'kept', remarks: [humain(11)] }),
    texte(4, 'Quatre', { remarks: [agent(12)] }),
  ];
  const b = T.summary(blocs);
  assert.equal(b.total, 4);
  assert.equal(b.tranches, 1); // the retained one alone; the commented one has its counter
  assert.equal(b.par.commente, 1); // the agent does not comment for the human
  assert.equal(T.accountLabel('commente', b.par.commente), '1 commenté');
  assert.equal(T.accountLabel('commente', 3), '3 commentés');
  assert.equal(b.par.to_review, 2); // "Deux" and the agent's remark
  // the commented one stays handled for "J'ai fini" — only the label changes
  assert.deepEqual(T.doneForm({ id: 1 }, [blocs[0], blocs[2]]), { forme: 'grand', reste: 0 });
  assert.equal(T.summary(blocs).parts.find((p) => p.statut === 'commente').pct, 25);
  assert.deepEqual(T.filteredView(blocs, 'to_review').cartes.map((x) => x.id), [2, 4]);
  assert.equal(T.blockSign(blocs[0]).libelle, 'Commenté');
  assert.equal(T.blockSign(blocs[1]), null);
  assert.equal(T.blockSign(blocs[2]).libelle, 'Garder'); // the set status stays
  assert.equal(T.blockSign(blocs[3]), null);
  assert.equal(T.stackBottom(blocs, new Set([1, 2])).plusTard.map((x) => x.id).join(','), '2');
});

test('input is global, or attached to the chosen block', () => {
  assert.equal(T.remarkPath(140, 6, null), '/api/v3/ui/threads/140/decks/6/remarks');
  assert.equal(T.remarkPath(140, 6, 85), '/api/v3/ui/threads/140/blocks/85/remarks');
  assert.equal(T.remarkListPath(152, 5), '/api/v3/threads/152/decks/5/remarks');
  assert.equal(T.chipLabel(85), 'sur le bloc #85');
  assert.equal(T.onBlockLabel(84, 'Le fil'), 'sur le bloc #84 · Le fil');
  assert.equal(T.onBlockLabel(84, '  '), 'sur le bloc #84');
  const poste = { id: 3, block_id: 85, body: 'ici', by: { agent_type: 'human' }, at: 't' };
  assert.deepEqual(T.remarkList(poste), { id: 3, block: 85, body: 'ici', author: { agent_type: 'human' }, created_at: 't' });
  assert.equal(T.remarkList({ id: 4, block: null, body: 'glob', author: { handle: 'emma@odea' }, created_at: 'u' }).block, null);
});
