import test, { afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const A = await import(fileURLToPath(new URL('../../../web/js/documents/all-documents-pure.ts', import.meta.url)));
const I18N = await import(fileURLToPath(new URL('../../../web/js/i18n/i18n-pure.ts', import.meta.url)));

const NOW = new Date('2026-12-30T12:00:00Z');

const firstDraft = {
  id: 101,
  thread_id: 10,
  thread_subject: 'Design review',
  title: 'Architecture proposal',
  nature: 'decide',
  audience: 'human',
  deck_state: 'draft',
  state: 'open',
  round: 1,
  turn: 'none',
  author: 'Architect',
  thread_state: 'open',
  activity_at: '2026-12-30T11:55:00Z',
  created_at: '2026-12-30T11:00:00Z',
  reader: { state: 'in_preparation', remaining: 0, unread: false, answered: false },
  preparation: { version: 1, written_panels: 3, total_panels: 5, agents: 2 },
};

const deliveredDoc = {
  id: 102,
  thread_id: 10,
  thread_subject: 'Design review',
  title: 'API plan',
  nature: 'decide',
  audience: 'human',
  deck_state: 'ready',
  state: 'new',
  round: 1,
  turn: 'human',
  author: 'Planner',
  thread_state: 'open',
  activity_at: '2026-12-30T11:40:00Z',
  created_at: '2026-12-30T11:30:00Z',
  decisions: 2,
  reader: { state: 'to_answer', remaining: 2, unread: true, answered: false },
};

const nextVersionDoc = {
  ...deliveredDoc,
  id: 103,
  title: 'Migration guide',
  deck_state: 'draft',
  round: 2,
  state: 'open',
  reader: { state: 'answered', remaining: 0, unread: false, answered: true },
  preparation: { version: 2, written_panels: 1, total_panels: 3, agents: 2 },
};

const agentNote = {
  id: 104,
  thread_id: 10,
  thread_subject: 'Design review',
  title: 'Internal note',
  nature: 'read',
  audience: 'agents',
  deck_state: 'ready',
  state: 'open',
  round: 1,
  activity_at: '2026-12-30T11:50:00Z',
  reader: { state: 'to_read', remaining: 0, unread: false, answered: false },
};

afterEach(() => I18N.setAppLanguage('fr'));

test('filterBy keeps server in_preparation drafts while excluding agent notes and raw legacy drafts', () => {
  const legacyDraft = { ...firstDraft, id: 105, reader: undefined, preparation: undefined };
  const shown = A.filterBy([firstDraft, deliveredDoc, agentNote, legacyDraft], { vue: 'pour_moi' }, NOW);
  assert.deepEqual(shown.map((x) => x.id), [101, 102]);
});

test('groupUp in tour mode places In preparation after waiting groups', () => {
  I18N.setAppLanguage('en');
  const groups = A.groupUp([firstDraft, deliveredDoc], 'tour', NOW);
  assert.deepEqual(groups.map((g) => g.cle), ['thuman', 'tpreparation']);
  assert.equal(groups[1].titre, 'In preparation');
  assert.deepEqual(groups[1].items.map((i) => i.id), [101]);
});

test('in_preparation line has no unread/alert badge, is not fileable, and shows agents and written progress', () => {
  I18N.setAppLanguage('en');
  const l = A.line(firstDraft, NOW);
  assert.equal(l.inPreparation, true);
  assert.equal(l.nouveau, false);
  assert.equal(l.signe, '');
  assert.equal(l.draft, false);
  assert.equal(l.rangeable, false);
  assert.equal(l.pinnable, false);
  assert.equal(l.agentsLabel, '2 agents');
  assert.equal(l.progress.label, '3 of 5 panels written');
  assert.equal(l.progress.pct, 60);
  assert.equal(l.nextVersionBadge, null);
});

test('delivered document with next version in preparation exposes Version N in preparation badge', () => {
  I18N.setAppLanguage('en');
  const l = A.line(nextVersionDoc, NOW);
  assert.equal(l.inPreparation, false);
  assert.deepEqual(l.nextVersionBadge, { label: 'Version 2 in preparation', cls: 'prep-next' });
});

test('a draft stays out of "For you" on the thread card and out of "Next"', async () => {
  const T = await import(new URL('../../../web/js/documents/documents-thread-pure.ts', import.meta.url));
  const draft = { id: 2, thread_id: 1, pinned_at: '2026-12-30T10:00:00Z', reader: { state: 'in_preparation' } };
  const waiting = { id: 3, thread_id: 1, reader: { state: 'to_answer', remaining: 1 } };
  const card = T.classifyCard([draft, waiting]);
  assert.deepEqual(card.preparing.map((l) => l.id), [2]);
  assert.deepEqual(card.pourToi.map((l) => l.id), [3]);
  assert.deepEqual(card.epingles, []);
  const current = { id: 1, thread_id: 1 };
  assert.equal(T.nextInList([current, draft, waiting], [current, draft, waiting], '1:1'), waiting);
  assert.equal(T.nextInList([current, draft], [current, draft], '1:1'), null);
});
