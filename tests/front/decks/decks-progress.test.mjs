import test, { afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const P = await import(fileURLToPath(new URL('../../../web/js/decks/decks-progress-pure.ts', import.meta.url)));
const R = await import(fileURLToPath(new URL('../../../web/js/decks/decks-review-pure.ts', import.meta.url)));
const F = await import(fileURLToPath(new URL('../../../web/js/core/formats-pure.ts', import.meta.url)));
const I18N = await import(fileURLToPath(new URL('../../../web/js/i18n/i18n-pure.ts', import.meta.url)));

afterEach(() => I18N.setAppLanguage('fr'));

test('isInPreparation relies strictly on server reader state', () => {
  assert.equal(P.isInPreparation({ reader: { state: 'in_preparation' } }), true);
  assert.equal(P.isInPreparation({ reader: { state: 'to_answer' } }), false);
  assert.equal(P.isInPreparation({ reader: { state: 'to_read' } }), false);
  assert.equal(P.isInPreparation({ deck_state: 'draft', round: 1 }), false);
  assert.equal(P.isInPreparation(null), false);
});

test('visitOnOpen skips recording a visit on a first draft in preparation', () => {
  assert.equal(R.visitOnOpen({ reader: { state: 'in_preparation' } }), false);
  assert.equal(R.visitOnOpen({ reader: { state: 'to_answer' } }), true);
  assert.equal(R.visitOnOpen({ reader: { state: 'answered' }, preparation: { version: 2, written_panels: 1, total_panels: 3, agents: 2 } }), true);
  assert.equal(R.visitOnOpen(null), false);
});

test('preparationOf and nextVersionLabel distinguish first draft from next version', () => {
  I18N.setAppLanguage('en');
  const firstDraft = {
    reader: { state: 'in_preparation' },
    preparation: { version: 1, written_panels: 3, total_panels: 5, agents: 2 },
  };
  assert.deepEqual(P.preparationOf(firstDraft), { version: 1, written_panels: 3, total_panels: 5, agents: 2 });
  assert.equal(P.nextVersionPreparation(firstDraft), null);
  assert.equal(P.nextVersionLabel(firstDraft), '');
  assert.equal(P.preparationPanelsLabel(P.preparationOf(firstDraft)), '3 of 5 panels written');
  assert.equal(P.preparationAgentsLabel(P.preparationOf(firstDraft)), '2 agents');
  assert.equal(P.preparationProgressPct(P.preparationOf(firstDraft)), 60);

  const nextVer = {
    reader: { state: 'answered' },
    preparation: { version: 2, written_panels: 1, total_panels: 4, agents: 1 },
  };
  assert.deepEqual(P.nextVersionPreparation(nextVer), { version: 2, written_panels: 1, total_panels: 4, agents: 1 });
  assert.equal(P.nextVersionLabel(nextVer), 'Version 2 in preparation');
  assert.equal(P.preparationAgentsLabel(P.preparationOf(nextVer)), '1 agent');

  I18N.setAppLanguage('fr');
  assert.equal(P.nextVersionLabel(nextVer), 'Version 2 en préparation');
  assert.equal(P.preparationPanelsLabel(P.preparationOf(firstDraft)), '3 sur 5 panneaux écrits');
});

test('panelProgressView formats written, to_write, and writing with elapsed time', () => {
  I18N.setAppLanguage('en');
  const nowMs = Date.parse('2026-12-30T14:40:00Z');
  const toWrite = P.panelProgressView({ id: 1, progress: 'to_write' }, nowMs);
  assert.equal(toWrite.state, 'to_write');
  assert.equal(toWrite.label, 'to write');

  const writing = P.panelProgressView({
    id: 2,
    progress: 'writing',
    writer: { display_name: 'Architect' },
    writing_since: '2026-12-30T14:32:00Z',
  }, nowMs);
  assert.equal(writing.state, 'writing');
  assert.equal(writing.writer, 'Architect');
  assert.equal(writing.elapsed, '8 min');
  assert.equal(writing.label, 'being written by Architect for 8 min');

  const written = P.panelProgressView({
    id: 3,
    progress: 'written',
    author: { display_name: 'Planner' },
  }, nowMs);
  assert.equal(written.state, 'written');
  assert.equal(written.label, 'Planner');

  assert.equal(P.panelElapsedLabel('2026-12-30T13:20:00Z', nowMs), '1h 20m');
  assert.equal(P.panelElapsedLabel('2026-12-30T14:39:45Z', nowMs), '< 1 min');
});

test('draftPanels excludes sections, sub-panels, and archived blocks', () => {
  const blocks = [
    { id: 1, type: 'section', progress: 'written' },
    { id: 2, type: 'text', progress: 'written' },
    { id: 3, type: 'attachment', panel: 2, progress: 'written' },
    { id: 4, type: 'text', progress: 'writing' },
    { id: 5, type: 'text', progress: 'to_write' },
    { id: 6, type: 'text', archived: true, progress: 'to_write' },
  ];
  const panels = P.draftPanels(blocks);
  assert.deepEqual(panels.map((p) => [p.block.id, p.state]), [
    [2, 'written'],
    [4, 'writing'],
    [5, 'to_write'],
  ]);
});

test('panelChangedLabel reads server changed_at in the time zone of the installation', () => {
  F.setInstanceTimeZone('Europe/Paris');
  I18N.setAppLanguage('en');
  assert.match(P.panelChangedLabel({ id: 1, changed_at: '2026-12-30T14:32:00Z' }, 'en'), /^Changed at .*(15:32|3:32)/);
  assert.equal(P.panelChangedLabel({ id: 1, changed_at: null }), '');
  I18N.setAppLanguage('fr');
  assert.equal(P.panelChangedLabel({ id: 1, changed_at: '2026-12-30T14:32:00Z' }, 'fr'), 'Modifié à 15:32');
  F.setInstanceTimeZone(null);
});

test('the signature of a panel being written advances with the minutes', () => {
  I18N.setAppLanguage('en');
  const block = { id: 1, progress: 'writing', writing_since: '2026-12-30T14:32:00Z' };
  const at = (clock) => P.panelProgressSignature(block, Date.parse(`2026-12-30T${clock}Z`));
  assert.equal(at('14:40:00'), at('14:40:30'));
  assert.notEqual(at('14:40:00'), at('14:41:00'));
});

test('without preparation the screens get no count and no bar', () => {
  I18N.setAppLanguage('en');
  const blocks = [{ id: 1, type: 'text', progress: 'written' }];
  assert.deepEqual(P.preparationHead({}, blocks), { label: '', bar: [] });
  const head = P.preparationHead({ preparation: { version: 1, written_panels: 1, total_panels: 2, agents: 1 } }, blocks);
  assert.equal(head.label, '1 of 2 panels written');
  assert.equal(head.bar.length, 1);
});
