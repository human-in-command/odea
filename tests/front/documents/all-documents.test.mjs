
import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const js = (f) => fileURLToPath(new URL(`../../../web/js/documents/${f}`, import.meta.url));
const D = await import(js('all-documents-pure.ts'));
const P = await import(js('documents-pure.ts'));

const MAINTENANT = new Date('2026-10-10T10:00:00Z');

const item = (sur) => ({
  id: 7, thread_id: 140, thread_subject: 'Refonte UX UI Odea',
  title: 'Proposition unique', nature: 'decide',
  activity_at: '2026-10-10T07:04:00Z', seen_at: null,
  news: { added: 0, modified: 0, remarks: 0, replies: 0 },
  ...sur,
});

test('label: shared function from documents-pure.ts (tested by whats-new-label.test.mjs)', () => {
  assert.equal(D.whatsNewLabel, P.whatsNewLabel);
  assert.equal(D.whatsNewLabel({ added: 3, modified: 0, remarks: 0, replies: 2 }),
    '3 panneaux ajoutés, 2 réponses');
});

test('modified sign: whenever any counter is present, not otherwise', () => {
  assert.equal(D.modified({ added: 0, modified: 0, remarks: 1, replies: 0 }), true);
  assert.equal(D.modified({ added: 0, modified: 0, remarks: 0, replies: 0 }), false);
  assert.equal(D.modified(null), false);
  assert.equal(D.modified({ autre: 4 }), false);
});

test('to read / to decide sign', () => {
  assert.equal(D.isReading('read'), true);
  assert.equal(D.isReading('decide'), false);
});

test('chips and path: view=, full list in pages of 200', () => {
  assert.deepEqual(D.VIEWS.map((v) => v.cle), ['pour_moi', 'a_trancher', 'notes', 'ranges', 'archives']);
  assert.equal(D.viewPath('notes'), '/api/v3/ui/documents?view=notes&limit=200');
  assert.equal(D.viewPath('ranges', { after: 'o200' }), '/api/v3/ui/documents?view=filed&limit=200&after=o200');
  assert.equal(D.viewPath('nimporte'), '/api/v3/ui/documents?view=for_me&limit=200');
  assert.equal(D.viewCount({ for_me: 13, notes: 0 }, 'pour_moi'), '13');
  assert.equal(D.viewCount({ notes: 0 }, 'notes'), '0');
  assert.equal(D.viewCount(null, 'notes'), '');
});

test('open a document: /threads/<id>/doc/t<id>, null if id is not an integer', () => {
  assert.equal(D.documentPath(item()), '/threads/140/doc/t7');
  assert.equal(D.documentPath({ id: '12', thread_id: '3' }), '/threads/3/doc/t12');
  for (const ko of [null, {}, { id: 0, thread_id: 1 }, { id: -1, thread_id: 1 },
    { id: '1;drop', thread_id: 2 }, { id: 4, thread_id: '../' }]) {
    assert.equal(D.documentPath(ko), null);
  }
});

test('activity date: same day as time, otherwise day and time, Paris', () => {
  assert.equal(D.whenAt('2026-10-10T07:04:00Z', MAINTENANT), '09:04');
  assert.equal(D.whenAt('2026-10-09T16:30:00Z', MAINTENANT), '09/10 18:30');
  assert.equal(D.whenAt('2026-10-10T07:04:00.123456Z', MAINTENANT), '09:04');
  assert.equal(D.whenAt('', MAINTENANT), '—');
  assert.equal(D.whenAt('pas-une-date', MAINTENANT), '—');
});

test('line: title, thread, signs, label, path, in received order', () => {
  const l = D.line(item({ news: { added: 3, modified: 0, remarks: 0, replies: 2 } }), MAINTENANT);
  assert.equal(l.titre, 'Proposition unique');
  assert.equal(l.fil, 'Refonte UX UI Odea');
  assert.equal(l.signe, 'à trancher');
  assert.equal(l.classe, 'trancher');
  assert.equal(l.lecture, false);
  assert.equal(l.modifie, true);
  assert.equal(l.nouveautes, '3 panneaux ajoutés, 2 réponses');
  assert.equal(l.quand, '09:04');
  assert.equal(l.chemin, '/threads/140/doc/t7');
  const calme = D.line(item({ nature: 'read', news: { added: 0, modified: 0, remarks: 0, replies: 0 } }), MAINTENANT);
  assert.equal(calme.signe, 'à lire');
  assert.equal(calme.modifie, false);
  assert.equal(calme.nouveautes, '');
});

test('empty state: one sentence per chip, another once a filter is set', () => {
  assert.equal(D.emptyLabel('pour_moi'), 'Rien ne t’attend : tout est rangé.');
  assert.equal(D.emptyLabel('notes'), 'Aucune note des agents.');
  assert.equal(D.emptyLabel('ranges', true), 'Rien pour ces filtres.');
  assert.equal(D.emptyLabel({}), 'Aucun document.');
});

test('next page: cursor only when more remain', () => {
  assert.equal(D.nextCursor({ has_more: true, next_cursor: 'o50' }), 'o50');
  assert.equal(D.nextCursor({ has_more: false, next_cursor: 'o50' }), null);
  assert.equal(D.nextCursor({ has_more: true, next_cursor: '' }), null);
  assert.equal(D.nextCursor(null), null);
});

const readerFor = (x) => ({
  state: x.state === 'filed' ? 'filed' : x.nature === 'decide' ? 'to_answer' : 'to_read',
  remaining: x.to_review ?? 0, unread: x.state === 'new', answered: false,
});
const doc = (sur) => {
  const x = item({
    nature: 'read', blocks: 1, audience: 'human', state: 'new', comment: null,
    author: 'web-portal-claude', author_role: 'Conducteur', thread_state: 'open',
    created_at: '2026-10-09T08:00:00Z', archived_at: null, ...sur,
  });
  return { reader: readerFor(x), ...x };
};

test('view state: known values only', () => {
  // no grouping chosen: the state carries "" and groupOf gives "For me" its turn grouping (#1677)
  const repos = { vue: 'pour_moi', periode: '', query: '', filters: {}, groupe: '' };
  assert.deepEqual(D.viewState(null), repos);
  assert.deepEqual(D.viewState({ vue: 'x', periode: 'z', groupe: 'w', query: 3, filters: 'x' }), repos);
  const e = D.viewState({ vue: 'notes', query: 'a', filters: { author: ['b'] }, periode: '7j', groupe: 'auteur' });
  assert.deepEqual(D.unfiltered(e), { ...e, periode: '', query: '', filters: {} });
  assert.equal(D.activeFilter(D.unfiltered(e)), false);
  for (const un of [{ periode: 'jour' }, { query: 'a' }, { filters: { author: ['b'] } }]) assert.equal(D.activeFilter(un), true);
});

test('filters: author, thread, project, search, period (Paris), combined', () => {
  const xs = [
    doc({ id: 1, thread_id: 98, activity_at: '2026-10-10T07:00:00Z', context_projects: ['agora', 'visum'] }),
    doc({ id: 2, thread_id: 98, blocks: 6, author: 'agora-claude', activity_at: '2026-10-05T07:00:00Z' }),
    doc({ id: 3, thread_id: 637, nature: 'decide', author: null, title: 'Écran réseau', activity_at: '2026-09-01T07:00:00Z' }),
  ];
  const ids = (e) => D.filterBy(xs, e, MAINTENANT).map((i) => i.id);
  assert.deepEqual(ids({}), [1, 2, 3]);
  assert.deepEqual(ids({ filters: { author: ['agora-claude'] } }), [2]);
  assert.deepEqual(ids({ filters: { thread: [98] } }), [1, 2]);
  assert.deepEqual(ids({ filters: { thread: [98, 637] } }), [1, 2, 3]);
  assert.deepEqual(ids({ filters: { project: ['visum'] } }), [1]);
  assert.deepEqual(ids({ query: 'RESEAU' }), [3]);
  assert.deepEqual(ids({ query: 'agora-claude' }), [2]);
  assert.deepEqual(ids({ periode: 'jour' }), [1]);
  assert.deepEqual(ids({ periode: '7j' }), [1, 2]);
  assert.deepEqual(ids({ periode: '30j', filters: { thread: [98], author: ['agora-claude'] } }), [2]);
  // midnight in Paris: 22:30 UTC on the 9th is already the 10th
  assert.equal(D.inPeriod('2026-10-09T22:30:00Z', 'jour', MAINTENANT), true);
  assert.equal(D.inPeriod('2026-10-09T21:30:00Z', 'jour', MAINTENANT), false);
  assert.equal(D.inPeriod(null, '7j', MAINTENANT), false);
  assert.equal(D.inPeriod(null, '', MAINTENANT), true);
});

test('groupUp: by thread (received order, thread state), by date (dividers), by author', () => {
  const xs = [
    doc({ id: 1, thread_id: 98, thread_subject: 'SM', activity_at: '2026-10-10T07:00:00Z' }),
    doc({ id: 2, thread_id: 784, thread_subject: 'Ménage', thread_state: 'closed', author: 'agora-claude',
      activity_at: '2026-10-09T07:00:00Z' }),
    doc({ id: 3, thread_id: 98, thread_subject: 'SM', activity_at: '2026-10-02T07:00:00Z' }),
  ];
  const f = D.groupUp(xs, 'fil', MAINTENANT);
  assert.deepEqual(f.map((g) => [g.titre, g.sous, g.filId, g.items.map((i) => i.id)]),
    [['SM', '#98 · ouvert', 98, [1, 3]], ['Ménage', '#784 · fermé', 784, [2]]]);
  const d = D.groupUp(xs, 'date', MAINTENANT);
  assert.deepEqual(d.map((g) => g.titre), ['Aujourd’hui', 'Hier', 'Vendredi 02/10']);
  const a = D.groupUp(xs, 'auteur', MAINTENANT);
  assert.deepEqual(a.map((g) => [g.titre, g.items.length]), [['agora-claude', 1], ['web-portal-claude', 2]]);
  assert.equal(D.fileAllLabel(3), 'Tout ranger (3)');
  assert.equal(D.fileAllLabel(1), '');
  assert.equal(D.fileAllLabel(0), '');
});

test('line sign: new, open, modified, note, to decide, filed, archived', () => {
  const s = (sur) => D.lineSign(doc(sur)).label;
  assert.equal(s({}), 'nouveau');
  assert.equal(s({ state: 'open' }), 'ouvert');
  assert.equal(s({ state: 'modified', news: { added: 1, modified: 0, remarks: 0, replies: 0 } }), 'modifié');
  assert.equal(s({ audience: 'agents' }), 'note');
  assert.equal(s({ nature: 'decide', to_review: 3 }), 'à trancher · 3');
  assert.equal(s({ state: 'filed', comment: 'read' }), 'lu');
  assert.equal(s({ state: 'filed', comment: 'unopened' }), 'rangé sans ouvrir');
  assert.equal(s({ state: 'filed', comment: 'automatic' }), 'rangé d’office');
  assert.equal(s({ state: 'filed', comment: 'decided', nature: 'decide', to_review: 0 }), 'tranché');
  assert.equal(s({ archived_at: '2026-10-09T00:00:00Z' }), 'archivé');
  // older server, without state: the former sign
  assert.equal(s({ state: undefined, seen_at: null }), 'à lire');
});

test('readRoleBadge: shown on active read-only human documents, omitted elsewhere', () => {
  for (const state of ['new', 'open', 'modified']) {
    const l = D.line(doc({ state, nature: 'read' }), MAINTENANT);
    assert.deepEqual(l.roleBadge && { label: l.roleBadge.label, cls: l.roleBadge.cls }, { label: 'à lire', cls: 'lire' });
  }
  assert.equal(D.line(doc({ state: 'filed', comment: 'read', nature: 'read' }), MAINTENANT).roleBadge, null);
  assert.equal(D.line(doc({ nature: 'decide', to_review: 2 }), MAINTENANT).roleBadge, null);
  assert.equal(D.line(doc({ audience: 'agents', nature: 'read' }), MAINTENANT).roleBadge, null);
  assert.equal(D.line(doc({ archived_at: '2026-10-09T00:00:00Z', nature: 'read' }), MAINTENANT).roleBadge, null);
  assert.equal(D.line(doc({ doc_state: 'draft', nature: 'read' }), MAINTENANT).roleBadge, null);
  assert.deepEqual(D.line(doc({ doc_state: 'draft', nature: 'read', round: 2 }), MAINTENANT).roleBadge, { label: 'à lire', cls: 'lire' });
});

test('line: badge for new for-you only, author, fileable, meta by group', () => {
  const l = D.line(doc({ news: { added: 0, modified: 2, remarks: 0, replies: 0 } }), MAINTENANT);
  assert.equal(l.nouveau, true);
  assert.equal(l.auteur, 'web-portal-claude');
  assert.equal(l.role, 'Conducteur');
  assert.equal(l.rangeable, true);
  assert.equal(l.cree, '09/10 10:00');
  assert.equal(D.line(doc({ audience: 'agents' }), MAINTENANT).nouveau, false);
  assert.equal(D.line(doc({ state: 'open' }), MAINTENANT).nouveau, false);
  assert.equal(D.line(doc({ state: 'filed', comment: 'read' }), MAINTENANT).rangeable, false);
  assert.deepEqual(D.lineMeta(l, 'fil'), ['web-portal-claude', '09:04']);
  assert.deepEqual(D.lineMeta(l, 'auteur'), ['Refonte UX UI Odea', '09:04']);
  assert.deepEqual(D.lineMeta(l, 'date'), ['web-portal-claude', 'Refonte UX UI Odea', '09:04']);
  assert.equal(D.lineHelp(l),
    'Proposition unique — document jamais ouvert · par web-portal-claude (Conducteur) · déposé 09/10 10:00, actif 09:04');
});

test('batch bar: actions by chip and checked items', () => {
  const cles = (vue, xs) => D.batchActions(vue, xs).map((g) => g.cle);
  assert.deepEqual(cles('pour_moi', []), []);
  assert.deepEqual(cles('pour_moi', [doc()]), ['ranger', 'nouveau', 'note', 'pin', 'archiver']);
  assert.deepEqual(cles('notes', [doc({ audience: 'agents' })]), ['ranger', 'nouveau', 'pour_moi', 'pin', 'archiver']);
  assert.deepEqual(cles('a_trancher', [doc({ nature: 'decide' })]), ['ranger', 'nouveau', 'pin', 'archiver']);
  assert.deepEqual(cles('ranges', [doc({ state: 'filed', comment: 'read' })]), ['deranger', 'nouveau', 'note', 'pin', 'archiver']);
  assert.deepEqual(cles('archives', [doc({ archived_at: 'x' })]), ['restaurer']);
  assert.deepEqual(cles('pour_moi', [doc({ thread_state: 'closed' })]), ['ranger', 'nouveau', 'note', 'archiver']);
  assert.deepEqual(cles('pour_moi', [doc({ pinned_at: '2026-10-10T08:00:00Z' })]), ['ranger', 'nouveau', 'note', 'unpin', 'archiver']);
  assert.equal(D.batchActions('pour_moi', [doc()]).find((g) => g.cle === 'archiver').danger, true);
});

test('actions: batch request for file, unfile, new; one per document otherwise', () => {
  const a = doc({ id: 5, thread_id: 98 });
  const b = doc({ id: 6, thread_id: 98, state: 'filed', comment: 'read' });
  const n = doc({ id: 7, thread_id: 637, nature: 'decide' });
  assert.deepEqual(D.actionTargets('ranger', [a, b]).map((i) => i.id), [5]);
  assert.deepEqual(D.actionTargets('deranger', [a, b]).map((i) => i.id), [6]);
  assert.deepEqual(D.actionTargets('note', [a, n]).map((i) => i.id), [5]);
  assert.deepEqual(D.actionRequests('ranger', [a, b]), [{ chemin: '/api/v3/ui/documents/file', corps: { ids: [5, 6] } }]);
  assert.deepEqual(D.actionRequests('nouveau', [a]), [{ chemin: '/api/v3/ui/documents/new', corps: { ids: [5] } }]);
  assert.deepEqual(D.actionRequests('note', [a]),
    [{ chemin: '/api/v3/ui/threads/98/decks/5/audience', corps: { audience: 'agents' } }]);
  assert.deepEqual(D.actionRequests('pour_moi', [a]),
    [{ chemin: '/api/v3/ui/threads/98/decks/5/audience', corps: { audience: 'human' } }]);
  assert.deepEqual(D.actionRequests('archiver', [a, n]).map((r) => r.chemin),
    ['/api/v3/ui/threads/98/decks/5/archive', '/api/v3/ui/threads/637/decks/7/archive']);
  assert.deepEqual(D.actionRequests('ranger', []), []);
  assert.equal(D.doneItemLabel('ranger', 6), '6 rangés');
  assert.equal(D.doneItemLabel('ranger', 1), '1 rangé');
  assert.equal(D.doneItemLabel('nouveau', 2), '2 remis nouveaux');
  assert.equal(D.cancellation('ranger'), 'deranger');
  assert.equal(D.cancellation('note'), null);
  assert.match(D.archiveQuestion(3), /^Archiver 3 documents pour tous \?/);
  assert.equal(D.checkedLabel(1), '1 coché');
});

test('selection and keyboard: Shift+click range, bounded j/k, keys outside inputs', () => {
  const ids = [4, 8, 15, 16, 23];
  assert.deepEqual(D.range(ids, 8, 16), [8, 15, 16]);
  assert.deepEqual(D.range(ids, 23, 15), [15, 16, 23]);
  assert.deepEqual(D.range(ids, 99, 15), [15]);
  assert.equal(D.moveItem(ids, null, 1), 4);
  assert.equal(D.moveItem(ids, null, -1), 23);
  assert.equal(D.moveItem(ids, 4, -1), 4);
  assert.equal(D.moveItem(ids, 16, 1), 23);
  assert.equal(D.moveItem(ids, 23, 1), 23);
  assert.equal(D.moveItem([], 1, 1), null);
  assert.equal(D.nextAfter(ids, 8, [8, 15]), 16);
  assert.equal(D.nextAfter(ids, 23, [23]), 16);
  assert.equal(D.nextAfter(ids, 8, []), 8);
  assert.equal(D.nextAfter([4], 4, [4]), null);
  const k = (key, target = { tagName: 'BODY' }, sur = {}) => D.shortcut({ key, target, ...sur });
  assert.equal(k('j'), 'bas');
  assert.equal(k('k'), 'haut');
  assert.equal(k('x'), 'cocher');
  assert.equal(k('e'), 'ranger');
  assert.equal(k('Enter'), 'ouvrir');
  assert.equal(k('Escape'), 'vider');
  assert.equal(k('q'), null);
  assert.equal(k('j', { tagName: 'INPUT', type: 'text' }), null);
  assert.equal(k('x', { tagName: 'INPUT', type: 'checkbox' }), 'cocher');
  assert.equal(k('j', { tagName: 'SELECT' }), null);
  assert.equal(k('e', undefined, { ctrlKey: true }), null);
});

test('phone: clear swipe left files, not while scrolling', () => {
  assert.equal(D.swiped(-90, 10), true);
  assert.equal(D.swiped(-60, 0), false);
  assert.equal(D.swiped(-90, 60), false);
  assert.equal(D.swiped(90, 0), false);
});

test('tab badge: new items for you, nothing otherwise', () => {
  assert.equal(D.BADGE_PATH, '/api/v3/ui/documents?view=for_me&limit=1');
  assert.equal(D.badge({ counts: { new: 9, for_me: 13 } }), 9);
  assert.equal(D.badge({ counts: { new: 0 } }), 0);
  assert.equal(D.badge({}), 0);
  assert.equal(D.badge(null), 0);
});

test('in-place update: signature changes with what the line shows', () => {
  const l = D.line(doc(), MAINTENANT);
  const s = D.lineSignature(l, 'fil', false, false);
  assert.equal(D.lineSignature(D.line(doc(), MAINTENANT), 'fil', false, false), s);
  assert.notEqual(D.lineSignature(l, 'fil', true, false), s);
  assert.notEqual(D.lineSignature(l, 'date', false, false), s);
  assert.notEqual(D.lineSignature(D.line(doc({ state: 'open' }), MAINTENANT), 'fil', false, false), s);
  assert.notEqual(D.lineSignature(D.line(doc({ pinned_at: '2026-10-10T08:00:00Z' }), MAINTENANT), 'fil', false, false), s);
  assert.notEqual(D.lineSignature(D.line(doc({ thread_state: 'closed' }), MAINTENANT), 'fil', false, false), s);
});

test('pinning: pinnable excludes closed threads and archived docs; batch targets and requests use pinPath', () => {
  const openUnpinned = doc({ id: 5, thread_id: 98, thread_state: 'open', pinned_at: null });
  const openPinned = doc({ id: 6, thread_id: 98, thread_state: 'open', pinned_at: '2026-10-10T08:00:00Z' });
  const closedThread = doc({ id: 7, thread_id: 99, thread_state: 'closed', pinned_at: null });
  const archivedDoc = doc({ id: 8, thread_id: 98, thread_state: 'open', archived_at: '2026-10-10T09:00:00Z' });

  assert.equal(D.pinnable(openUnpinned), true);
  assert.equal(D.pinnable(openPinned), true);
  assert.equal(D.pinnable(closedThread), false);
  assert.equal(D.pinnable(archivedDoc), false);

  assert.equal(D.line(openPinned, MAINTENANT).pinned, true);
  assert.equal(D.line(openPinned, MAINTENANT).pinnable, true);
  assert.equal(D.line(closedThread, MAINTENANT).pinnable, false);

  const mixed = [openUnpinned, openPinned, closedThread, archivedDoc];
  assert.deepEqual(D.actionTargets('pin', mixed).map((i) => i.id), [5]);
  assert.deepEqual(D.actionTargets('unpin', mixed).map((i) => i.id), [6]);
  assert.deepEqual(D.actionRequests('pin', [openUnpinned]),
    [{ chemin: '/api/v3/ui/threads/98/decks/5/pin', corps: undefined }]);
  assert.deepEqual(D.actionRequests('unpin', [openPinned]),
    [{ chemin: '/api/v3/ui/threads/98/decks/6/unpin', corps: undefined }]);
  assert.equal(D.doneItemLabel('pin', 1), '1 épinglé');
  assert.equal(D.doneItemLabel('pin', 2), '2 épinglés');
  assert.equal(D.doneItemLabel('unpin', 1), '1 désépinglé');
});
