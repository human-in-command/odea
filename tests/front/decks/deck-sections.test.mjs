// Pure unit tests: the sections of a document (a `section` block: title, description,
// no status), the human who adds some and who moves a block or a section with its
// blocks; without a v65 server (neither `section` nor `choix`), today's display and
// actions.
//
// COMMAND (from the repository root):
//   node --test tests/front/decks/deck-sections.test.mjs

import { deckScreenSource } from './decks-screen-source.mjs';
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { fileURLToPath } from 'node:url';

const T = await import(fileURLToPath(new URL('../../../web/js/decks/decks-pure.js', import.meta.url)));

const texte = (id, content, extra = {}) => ({ id, type: 'text', content, status: 'to_review', version: 1, archived: false,
  remarks: [], section: null, ...extra });
const section = (id, titre, description = '', extra = {}) => ({ id, type: 'section', content: description ? `${titre}\n${description}` : titre,
  heading: titre, description, status: null, version: 1, archived: false, remarks: [], section: id, ...extra });
// 1 (outside a section) · S10 [2, 3] · S20 archived (cuts nothing) [4] · S30 [5]
const BLOCS = [texte(1, 'Avant tout'), section(10, 'Contexte', 'Ce qu’on sait'), texte(2, 'Un'), texte(3, 'Deux'),
  section(20, 'Ancienne', '', { archived: true }), texte(4, 'Trois'), section(30, 'Décision'), texte(5, 'Quatre')];

test('a section is a header, named by its title and described by its description', () => {
  const s = section(10, 'Le **contexte**', 'Ce qu’on sait déjà');
  assert.equal(T.isSection(s), true);
  assert.equal(T.isHeader(s), true);
  assert.equal(T.headerTitle(s), 'Le contexte');
  assert.equal(T.headerBody(s), 'Ce qu’on sait déjà');
  assert.equal(T.isCard(s), false);
  assert.equal(T.isLiveSection(section(1, 'x', '', { archived: true })), false);
  // a section is not decided: neither to see nor counted
  const c = T.accounts([s, texte(2, 'Un')]);
  assert.equal(c.to_review, 1);
});

test('groups: a live section splits, an archived one stays in the previous group', () => {
  const g = T.sections(BLOCS);
  assert.deepEqual(g.map((s) => s.entete && s.entete.id), [null, 10, 30]);
  assert.deepEqual(g.map((s) => s.blocs.map((b) => b.id)), [[1], [2, 3, 20, 4], [5]]);
  assert.equal(g[1].titre, 'Contexte');
  // a document to read: its live sections only; a Markdown heading stays text
  const lire = [texte(1, '## Un titre\nCourt', { heading_only: true }), section(10, 'Contexte'), texte(2, 'Un')];
  assert.deepEqual(T.sections(lire, T.isLiveSection).map((s) => s.entete && s.entete.id), [null, 10]);
  assert.deepEqual(T.sections(lire).map((s) => s.entete && s.entete.id), [1, 10]);
});

test('pre-v65 server: nothing to file, Markdown headings form groups as before', () => {
  const ancien = [{ id: 1, type: 'text', content: '## Titre\nCourt', heading_only: true, status: null, version: 1 },
    { id: 2, type: 'text', content: 'Corps', status: 'to_review', version: 1 }];
  assert.equal(T.fileable({ blocks: ancien }), false);
  assert.equal(T.fileable(null), false);
  assert.equal(T.fileable({ choices: [], blocks: ancien }), true);
  // `section` on the blocks, without `choix`: the filing routes are not there yet
  assert.equal(T.fileable({ blocks: [texte(1, 'x')] }), false);
  assert.deepEqual(T.sections(ancien).map((s) => s.entete && s.entete.id), [1]);
});

test('adding a section: content (title, then description) and its bounds', () => {
  assert.deepEqual(T.sectionContent('  Le   titre ', ' Une description\r\nsur deux lignes '), { content: 'Le titre\nUne description\nsur deux lignes' });
  assert.deepEqual(T.sectionContent('Seul', '   '), { content: 'Seul' });
  assert.match(T.sectionContent('  ', 'x').erreur, /titre/);
  assert.match(T.sectionContent('x'.repeat(T.SECTION_TITLE_MAX + 1), '').erreur, /200 au plus/);
  assert.equal(T.sectionContent('x'.repeat(T.SECTION_TITLE_MAX), '').content.length, T.SECTION_TITLE_MAX);
  assert.match(T.sectionContent('x', 'y'.repeat(T.SECTION_DESCRIPTION_MAX + 1)).erreur, /description/);
});

test('section placement: before the chosen block (skipping archived), at head, or at end', () => {
  assert.equal(T.afterForSection(BLOCS, 2), 10);
  assert.equal(T.afterForSection(BLOCS, 4), 3); // the archived section 20 does not count
  assert.equal(T.afterForSection(BLOCS, 1), 0);
  assert.equal(T.afterForSection(BLOCS, null), 5);
  assert.equal(T.afterForSection(BLOCS, 99), 5);
  assert.equal(T.afterForSection([], null), 0);
});

test('blocks of a section: up to the next live section, including archived ones', () => {
  assert.deepEqual(T.sectionBlocks(BLOCS, 10).map((b) => b.id), [2, 3, 20, 4]);
  assert.deepEqual(T.sectionBlocks(BLOCS, 30).map((b) => b.id), [5]);
  assert.deepEqual(T.sectionBlocks(BLOCS, 2), []);
  assert.deepEqual(T.sectionBlocks(BLOCS, 20), []);
});

test('where to move: a block after any live block, a section with its blocks after another', () => {
  const d = T.targetsList(BLOCS, 3, false);
  assert.deepEqual(d.map((x) => x.after), [0, 1, 10, 2, 4, 30, 5]);
  assert.deepEqual(d.filter((x) => x.actuelle).map((x) => x.after), [2]);
  assert.match(d.find((x) => x.after === 10).libelle, /la section « #10 »/);
  const s = T.targetsList(BLOCS, 30, true, T.headerTitle);
  assert.deepEqual(s.map((x) => x.after), [0, 10]);
  assert.deepEqual(s.filter((x) => x.actuelle).map((x) => x.after), [10]);
  assert.equal(s[1].libelle, 'Après la section « Contexte » et ses blocs');
  assert.deepEqual(T.targetsList(BLOCS, 10, true).filter((x) => x.actuelle).map((x) => x.after), [0]);
  assert.deepEqual(T.targetsList(BLOCS, 1, false).filter((x) => x.actuelle).map((x) => x.after), [0]);
});

test('drop in the contents: a block after target, a section onto a section with its blocks', () => {
  assert.deepEqual(T.depositMove({ id: 3, section: false }, { id: 5, section: false }), { after: 5 });
  assert.deepEqual(T.depositMove({ id: 3, section: false }, { id: 30, section: true }), { after: 30 });
  assert.deepEqual(T.depositMove({ id: 10, section: true }, { id: 30, section: true }), { after: 30, with_blocks: true });
  assert.equal(T.depositMove({ id: 10, section: true }, { id: 5, section: false }), null);
  assert.equal(T.depositMove({ id: 3, section: false }, { id: 3, section: false }), null);
  assert.equal(T.depositMove(null, { id: 3 }), null);
});

test('filing API calls: /api/v3/ui paths, bodies, plain refusals', () => {
  assert.equal(T.movePath(140, 7), '/api/v3/ui/threads/140/blocks/7/move');
  assert.equal(T.sectionsPath(140, 138), '/api/v3/ui/threads/140/decks/138/sections');
  assert.deepEqual(T.moveBody({ version: 4 }, 0, false), { version: 4, after: 0 });
  assert.deepEqual(T.moveBody({ version: 4 }, 30, true), { version: 4, after: 30, with_blocks: true });
  assert.match(T.filingRefusal({ status: 409, body: { error: 'stale_version' } }), /relu/);
  assert.match(T.filingRefusal({ status: 404, body: {} }), /ne sait pas encore ranger/);
  assert.match(T.filingRefusal({ status: 404, body: { error: 'not_found', why: 'Aucune route ne repond' } }), /ne sait pas encore ranger/);
  assert.match(T.filingRefusal({ status: 404, body: { error: 'bloc_inconnu', why: 'Pas de bloc 9' } }), /Pas de bloc 9/);
  assert.match(T.filingRefusal({ status: 0 }), /ne répond pas/);
  assert.equal(T.filingRefusal({ status: 422, body: { error: 'invalid_field', why: 'apres : pas une section' } }), 'apres : pas une section');
});

test('section blocks support reading passage selection and highlights without decision verdicts', () => {
  const screenSrc = deckScreenSource()   // the screen and the factories cut out of it;
  const marginSrc = fs.readFileSync(new URL('../../../web/js/decks/decks-margin.js', import.meta.url), 'utf8');
  // sectionBody adds .doc-body in reading mode so textSelection and paintPassages work on existing sections
  assert.match(screenSrc, /trv-section-d\$\{reading\(\) \? ' doc-body' : ''\}/);
  // textSelection must not reject isSection(b)
  const selFn = screenSrc.slice(screenSrc.indexOf('function textSelection()'), screenSrc.indexOf('function hideFlow()'));
  assert.doesNotMatch(selFn, /isSection\(b\)/);
  assert.match(selFn, /trv-sect-tx/);
  // paintPassages must inspect section .doc-body too
  assert.match(marginSrc, /:scope > \.trv-section-c > \.trv-sect-tx > \.doc-body/);
  // the viewer offers the choices of the shown block's panel: none for a section
  assert.match(screenSrc, /choix: \(id\) => blockChoices\(block\(panelOf\(id\)\)\)/);
});
