
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  NO_HISTORY, mergePage, recordSettledQuestion, settledBy, settledByThread, threadNote, answerWords, friezeRows, emphasis,
  arrowTarget, dayMark, projectColor, openingKey, waitingKey, nextKey, waitingProjects, filterRows, REQUESTS, requestCount, splitQuestion, distance,
  systemCardRows, entryRowKey, entryHeader, entrySettledBy, entryTitle, entryOutcomeText, entryPastRow, historyRefTexts, selectedPastPayload, waitingSignatureOf,
} from '../../../web/js/for-you/for-you-frieze-pure.ts';

const permissionRows = (list, name, title) => systemCardRows(list.map((p) => ({ choices: [], key: `sys-permission-${p.id}`, kind: 'permission',
  urgent: true, at: p.since || '', project: p.repo || '', who: name(p), title: title(p), colorSlot: null, colorHex: null })));

const item = (id, more = {}) => ({ request_id: id, thread_id: 1, thread_subject: 'S', content: `**Question ${id}?**`,
  created_at: '2026-01-01T00:00:00Z', options: ['Yes', 'No'], waiting: false, ...more });
const page = (items, next = null, previous = null) => ({ items, next_cursor: next, previous_cursor: previous });
const head = (g) => g;

test('pages merge newest first and keep the cursors of the side not read', () => {
  let h = mergePage(NO_HISTORY, page([item(9), item(8)], '8'), 'first');
  h = mergePage(h, page([item(7)], '7', '7'), 'older');
  assert.deepEqual([h.items.map((i) => i.request_id), h.next, h.previous], [[9, 8, 7], '7', null]);
  h = mergePage(h, page([item(10), item(9, { answer_text: 'x' })], '9'), 'first');
  assert.equal(h.next, '7', 'a refresh keeps how far the reading went');
  assert.equal(h.items.length, 4);
  assert.equal(h.items[1].answer_text, 'x');
});

test('who settled a question', () => {
  assert.equal(settledBy(item(1, { answered_at: 't', answered_by_name: 'Alex' })), 'you');
  assert.equal(settledBy(item(1, { answered_at: 't', auto: { status: 'sent' } })), 'auto');
  assert.equal(settledBy(item(1, { answered_at: 't', answered_by_name: 'Alex', auto: { status: 'held' } })), 'you');
  assert.equal(settledBy(item(1, { withdrawn_at: 't', withdrawn_by: 'author' })), 'withdrawn');
  assert.equal(settledBy(item(1, { withdrawn_at: 't', withdrawn_by: 'reader' })), 'closed_by_you');
  assert.equal(settledBy(item(1, { withdrawn_at: 't' })), 'closed', 'an older question tells no closer');
  assert.equal(settledBy(item(1)), 'closed');
  assert.equal(answerWords(item(1, { answer_options: [1], answer_text: 'later' })), 'No · later');
});

test('a closed thread: its own line, or none when the question was settled by a closer', () => {
  const at = '2026-01-02T00:00:00Z';
  const byReader = item(1, { withdrawn_at: 't', withdrawn_by: 'reader', thread_closed_at: at });
  assert.deepEqual([settledBy(byReader), settledByThread(byReader), threadNote(byReader)],
    ['closed_by_you', false, { key: 'frise.thread_closed' }]);
  const byAuthor = item(2, { withdrawn_at: 't', withdrawn_by: 'author', thread_closed_at: at });
  assert.deepEqual([settledBy(byAuthor), threadNote(byAuthor)], ['withdrawn', { key: 'frise.thread_closed_no_answer' }]);
  const byThread = item(3, { thread_closed_at: at });
  assert.deepEqual([settledByThread(byThread), threadNote(byThread)], [true, null]);
  const answered = item(4, { answered_at: 't', answered_by_name: 'Alex', thread_closed_at: at });
  assert.deepEqual([settledByThread(answered), threadNote(answered)], [false, { key: 'frise.thread_closed' }]);
  const auto = item(6, { answered_at: null, auto: { status: 'sent', option: 0, sent_at: 't' }, thread_closed_at: at });
  assert.deepEqual([settledBy(auto), settledByThread(auto), threadNote(auto)], ['auto', false, { key: 'frise.thread_closed' }]);
  assert.equal(threadNote(item(5, { withdrawn_at: 't', withdrawn_by: 'author' })), null);
});

test('the newest at the top: waiting, set aside, then settled; an answered question waits for the read to move', () => {
  const history = { items: [item(5, { waiting: true }), item(4, { waiting: true }), item(3, { waiting: true }), item(2), item(1)], next: null, previous: null };
  const rows = friezeRows(history, { waiting: [item(5), item(3)], done: new Set(), system: [] }, head);
  assert.deepEqual(rows.map((r) => r.key), ['h-waiting', 'q5', 'q3', 'h-aside', 'q4', 'h-past', 'q2', 'q1']);
  const sent = friezeRows(history, { waiting: [item(5)], done: new Set([5]), system: [] }, head);
  assert.ok(!sent.some((r) => r.key === 'q5'), 'no optimistic move to the settled group');
});

test('emphasis falls with the distance', () => {
  assert.deepEqual([distance(3, 3), distance(1, 3), distance(30, 3), distance(3, -1)], [0, 2, 6, 0]);
  assert.deepEqual([0, 1, 3, 9].map((i) => emphasis(i, 0)), [0, 1, 2, 3]);
});

test('a day is named only where it changes, and never today', () => {
  const now = new Date(2026, 0, 3, 15);
  const at = (/** @type {number} */ d) => new Date(2026, 0, d, 10).toISOString();
  assert.equal(dayMark(at(3), '', now), null);
  assert.equal(dayMark(at(2), '', now), 'yesterday');
  assert.equal(dayMark(at(2), at(2), now), null);
  assert.equal(dayMark(at(1), at(2), now), 'date');
});

test('what stops an agent comes before the questions', () => {
  const system = (/** @type {string} */ key, /** @type {boolean} */ urgent) => ({ key, kind: 'system', rid: null, title: key, author: '1', subject: '', at: '', urgent });
  const rows = friezeRows({ items: [] }, {
    waiting: [{ request_id: 1, subject: 'q', created_at: '2026-01-01T10:00:00Z' }],
    later: [], done: new Set(), system: [system('sys-compactions', false), ...permissionRows([{ id: 4 }], String, String)],
  }, (g) => g);
  assert.deepEqual(rows.map((r) => r.kind === 'head' ? r.key : r.rid ?? r.key), ['h-waiting', 'sys-permission-4', 1, 'h-requests', 'sys-compactions']);
});

test('the arrows step over headings', () => {
  const rows = /** @type {any[]} */ ([{ kind: 'head' }, { kind: 'past' }, { kind: 'head' }, { kind: 'waiting' }]);
  assert.equal(arrowTarget(rows, 1, 1), 3);
  assert.equal(arrowTarget(rows, 1, -1), 1);
});

test('a question without a title is headed by its first sentence, never said twice', () => {
  const long = `Should the relay start on its own ${'when the pool is low '.repeat(10)}today? It costs one seat.`;
  const { title, body } = splitQuestion(long);
  assert.equal(title?.endsWith('today?'), true);
  assert.equal(body, 'It costs one seat.');
  assert.deepEqual(splitQuestion('- one\n- two'), { title: null, body: '- one\n- two' });
});

test('what expires with an agent waiting comes before the approvals', () => {
  const system = (/** @type {string} */ key) => ({ key, kind: 'system', rid: null, title: key, author: '1', subject: '', at: '', urgent: true });
  const rows = friezeRows({ items: [] }, {
    waiting: [], later: [], done: new Set(),
    system: [system('sys-unapproved_repositories'), system('sys-disconnection-1'), ...permissionRows([{ id: 4 }], String, String)],
  }, (g) => g);
  assert.deepEqual(rows.slice(1).map((r) => r.key), ['sys-permission-4', 'sys-disconnection-1', 'sys-unapproved_repositories']);
});

test('a question without a title fills its row with what follows', () => {
  const content = 'You are right, I had cut too much.\nThe **three** buttons are back.';
  const rows = friezeRows({ items: [] }, {
    waiting: [{ request_id: 1, content, created_at: '2026-01-01T00:00:00Z' }], done: new Set(), system: [],
  }, (g) => g);
  assert.equal(rows[1].title, 'You are right, I had cut too much. The three buttons are back.');
});

const row = (key, kind, project = '') => ({ key, kind, rid: kind === 'head' || kind === 'system' ? null : Number(key.slice(1)), project, color: null });

test('a project keeps its color, and none is gold', () => {
  assert.equal(projectColor(1, null), '#b88dfe');
  assert.equal(projectColor(1, '#336699'), '#336699');
  assert.equal(projectColor(1, '#ffa500'), '#b88dfe');
  assert.equal(projectColor(undefined, undefined), null);
});

test('on arrival, a reminded card opens before older questions, after a permission', () => {
  const rows = [row('q4', 'waiting'), { ...row('q9', 'waiting'), back: true }];
  assert.equal(openingKey(rows), 'q9');
  assert.equal(openingKey([{ key: 'sys-permission-4', kind: 'permission', rid: null }, ...rows]), 'sys-permission-4');
});

test('on arrival: a waiting permission, else the oldest waiting question, never a past or deferred row', () => {
  const rows = [row('h-waiting', 'head'), row('q9', 'waiting'), row('q4', 'waiting'), row('h-past', 'head'), row('q2', 'past')];
  assert.equal(openingKey(rows), 'q4');
  assert.equal(openingKey([{ key: 'sys-permission-4', kind: 'permission', rid: null }, ...rows]), 'sys-permission-4');
  assert.equal(openingKey([{ key: 'sys-1', kind: 'system', rid: null }, row('h-past', 'head'), row('q2', 'past')]), 'sys-1');
  assert.equal(openingKey([row('h-past', 'head'), row('q2', 'past')]), null);
  assert.equal(openingKey([row('h-aside', 'head'), row('q3', 'reminded')]), null);
  assert.equal(openingKey([]), null);
});

test('on arrival, a request from Odea opens after a permission and before any question', () => {
  const request = { key: 'sys-invite-1', kind: 'system', card: true, asks: true, rid: null };
  const notice = { key: 'sys-login-1', kind: 'system', card: true, asks: false, rid: null };
  const rows = [notice, request, { ...row('q9', 'waiting'), back: true }, row('q4', 'waiting')];
  assert.equal(openingKey(rows), 'sys-invite-1');
  assert.equal(openingKey([...rows, { key: 'sys-permission-4', kind: 'permission', rid: null }]), 'sys-permission-4');
  assert.equal(openingKey([notice, row('q4', 'waiting')]), 'q4');
});

test('recordSettledQuestion moves an answered question into settled history before the next fetch', () => {
  const waitingQ = item(5, { waiting: true, content: 'Ship now?', options: ['Yes', 'No'] });
  const h0 = { items: [waitingQ, item(2)], entries: [], next: null, previous: null };
  const h1 = recordSettledQuestion(h0, waitingQ, {
    answer_options: [0],
    answer_text: 'after CI',
    answered_at: '2026-01-02T12:00:00Z',
    answered_by_name: 'Louis',
  });
  const rows = friezeRows(h1, { waiting: [], later: [], done: new Set([5]), system: [] }, head);
  assert.deepEqual(rows.map((r) => r.key), ['h-past', 'q5', 'q2']);
  assert.equal(rows[1].by, 'you');
  assert.equal(rows[1].answer, 'Yes · after CI');
  const h2 = mergePage(h1, page([item(5, { answered_at: '2026-01-02T12:00:00Z', answered_by_name: 'Louis', answer_options: [0], answer_text: 'after CI' }), item(2)]), 'first');
  assert.deepEqual(h2.items.map((i) => i.request_id), [5, 2]);
});

test('next goes up to the most recent, then back to the oldest', () => {
  const rows = [row('q9', 'waiting'), row('q7', 'waiting'), row('q4', 'waiting'), row('q2', 'past')];
  assert.equal(nextKey(rows, 'q4'), 'q7');
  assert.equal(nextKey(rows, 'q9'), 'q4');
  assert.equal(nextKey(rows, 'q2'), 'q4');
  assert.equal(nextKey([row('q4', 'waiting')], 'q4'), null);
});

test('the filter shows the projects that wait, and keeps what stops an agent', () => {
  const rows = [row('sys-permissions', 'system'), row('h-waiting', 'head'), row('q9', 'waiting', 'one'),
    row('q7', 'waiting', 'two'), row('q4', 'waiting', 'two'), row('h-past', 'head'), row('q2', 'past', 'three')];
  assert.deepEqual(waitingProjects(rows).map((p) => [p.name, p.count]), [['two', 2], ['one', 1]]);
  assert.deepEqual(filterRows(rows, 'one').map((r) => r.key), ['sys-permissions', 'h-waiting', 'q9']);
  assert.equal(filterRows(rows, null), rows);
  assert.deepEqual(filterRows([...rows, { key: 'doc-1', kind: 'system' }], REQUESTS).map((r) => r.key), ['sys-permissions']);
  assert.equal(requestCount([{ key: 'sys-permissions', kind: 'system', author: '2' }, { key: 'sys-join_requests', kind: 'system', author: '3' }, { key: 'doc-1', kind: 'system', author: 'S' }]), 5);
  assert.deepEqual(filterRows([
    { key: 'd1', kind: 'waiting', rid: -1, deck: true },
    { key: 'd2', kind: 'waiting', rid: -2, deck: true, project: 'one', projects: ['one'] },
    { key: 'd3', kind: 'waiting', rid: -3, deck: true, project: 'two', projects: ['two', 'one'] },
    { key: 'doc1', kind: 'system', rid: null, deck: true, project: 'two', projects: ['two'] },
  ], 'one').map((r) => r.key), ['d2', 'd3']);
});

test('coming back keeps a waiting question open and forgets a settled one', () => {
  const rows = [{ key: 'q2', kind: 'waiting', rid: 2 }, { key: 'q1', kind: 'auto', rid: 1 }, { key: 'sys-permissions', kind: 'system' }];
  assert.equal(waitingKey(rows, 'q2'), 'q2');
  assert.equal(waitingKey(rows, 'sys-permissions'), 'sys-permissions');
  assert.equal(waitingKey(rows, 'q1'), null);
  assert.equal(waitingKey(rows, 'q9'), null);
});

test('one row per permission, named by its session and repository', () => {
  const rows = permissionRows([{ id: 4, since: 's', repo: 'r' }, { id: 'activity-2' }], () => 'Analyst', () => 'Allow?');
  assert.deepEqual(rows.map((r) => [r.key, r.kind, r.subject, r.author, r.title, r.urgent]), [
    ['sys-permission-4', 'permission', 'Analyst', 'r', 'Allow?', true], ['sys-permission-activity-2', 'permission', 'Analyst', '', 'Allow?', true]]);
});

test('permissions take their turn in "Next": above the newest question, then the oldest again', () => {
  const perm = (/** @type {string} */ key) => ({ key, kind: 'permission', rid: null });
  const rows = /** @type {any[]} */ ([perm('sys-permission-1'), perm('sys-permission-2'), row('q9', 'waiting'), row('q4', 'waiting')]);
  assert.equal(nextKey(rows, 'q9'), 'sys-permission-2');
  assert.equal(nextKey(rows, 'sys-permission-2'), 'sys-permission-1');
  assert.equal(nextKey(rows, 'sys-permission-1'), 'q4');
});

test('each permission counts among the requests and stays under every project', () => {
  const rows = /** @type {any[]} */ ([{ key: 'sys-permission-1', kind: 'permission', author: 'repo' },
    { key: 'sys-join_requests', kind: 'system', author: '3' }, row('q9', 'waiting', 'one'), row('q4', 'waiting', 'two')]);
  assert.equal(requestCount(rows), 4);
  assert.deepEqual(filterRows(rows, 'two').map((r) => r.key), ['sys-permission-1', 'sys-join_requests', 'q4']);
  assert.deepEqual(filterRows(rows, REQUESTS).map((r) => r.key), ['sys-permission-1', 'sys-join_requests']);
});

const histEntry = (kind, id, more = {}) => ({
  kind,
  id,
  outcome: 'approved',
  title: `${kind}-${id}`,
  decided_by_me: true,
  created_at: '2026-01-01T00:00:00Z',
  decided_at: '2026-01-02T00:00:00Z',
  all_spaces: false,
  spaces: null,
  ...more,
});

test('mergePage preserves non-question entries across question pagination and refreshes them on first page', () => {
  const e1 = histEntry('permission', 1, { decided_at: '2026-01-02T10:00:00Z', tool: 'Bash' });
  const e2 = histEntry('deck', 2, { outcome: 'answered', decided_at: '2026-01-02T12:00:00Z', title: 'Design' });
  let h = mergePage(NO_HISTORY, { ...page([item(9)], '9'), entries: [e1, e2] }, 'first');
  assert.deepEqual(h.entries.map((e) => `${e.kind}:${e.id}`), ['deck:2', 'permission:1']);
  h = mergePage(h, { ...page([item(8)], '8', '8'), entries: [] }, 'older');
  assert.deepEqual(h.entries.map((e) => `${e.kind}:${e.id}`), ['deck:2', 'permission:1']);
  const e3 = histEntry('enrollment', 3, { decided_at: '2026-01-02T15:00:00Z', machine_name: 'workstation' });
  h = mergePage(h, { ...page([item(9)], '9'), entries: [e1, e3] }, 'first');
  assert.deepEqual(h.entries.map((e) => `${e.kind}:${e.id}`), ['enrollment:3', 'permission:1']);
});

test('entryPastRow maps every non-question history kind and merges chronologically with settled questions', () => {
  const tr = (key, vals = {}) => `${key}:${JSON.stringify(vals)}`;
  const perm = histEntry('permission', 10, {
    tool: 'Bash', machine_name: 'desk', actor_session_role: 'Builder', actor_repo: 'odea',
    decided_at: '2026-01-02T11:00:00Z', color_slot: 1,
  });
  const permRow = entryPastRow(perm, tr);
  assert.equal(permRow.key, 'e-permission-10');
  assert.equal(permRow.kind, 'past');
  assert.equal(permRow.rid, null);
  assert.equal(permRow.subject, 'Builder');
  assert.equal(permRow.author, 'desk');
  assert.equal(permRow.by, 'you');
  assert.equal(entrySettledBy(histEntry('permission', 11, { outcome: 'expired' })), 'closed');
  assert.equal(entrySettledBy(histEntry('permission', 12, { outcome: 'answered_elsewhere' })), 'other');
  assert.equal(entrySettledBy(histEntry('launch_consent', 13, { outcome: 'withdrawn' })), 'withdrawn');
  assert.equal(entrySettledBy(histEntry('join_request', 16, { decided_by_me: false, decided_by: 'Teammate' })), 'other');
  assert.equal(entrySettledBy(histEntry('deck', 17, { outcome: 'answered', decided_by_me: undefined, decided_by: '' })), 'other');
  assert.equal(entryTitle(histEntry('gateway_proposal', 14, { title: 'gw-1' }), tr), 'frise.hist_gateway_title:{"name":"gw-1"}');
  assert.ok(entryOutcomeText(histEntry('deck', 15, { outcome: 'answered', deck_blocks_total: 4, deck_blocks_decided: 3 }), tr)
    .includes('frise.hist_deck_blocks:{"decided":3,"total":4}'));

  const history = {
    items: [item(20, { answered_at: '2026-01-02T12:00:00Z', answered_by_name: 'Sam' }), item(19, { answered_at: '2026-01-02T09:00:00Z' })],
    entries: [
      histEntry('deck', 5, { outcome: 'answered', title: 'Live deck', decided_at: '2026-01-02T14:00:00Z' }),
      histEntry('enrollment', 6, { outcome: 'approved', machine_name: 'box', decided_at: '2026-01-02T13:00:00Z' }),
      perm,
    ],
    next: null,
    previous: null,
  };
  const rows = friezeRows(history, {
    waiting: [{ request_id: -5, created_at: '2026-01-02T14:00:00Z', thread_id: 1, thread_subject: 'T', deck: { id: 5, title: 'Live deck', thread_id: 1, thread_subject: 'T' } }],
    later: [],
    done: new Set(),
    system: [...permissionRows([{ id: 99 }], () => 'S', () => 'P')],
  }, head);
  const pastKeys = rows.slice(rows.findIndex((r) => r.key === 'h-past') + 1).map((r) => r.key);
  assert.deepEqual(pastKeys, ['e-enrollment-6', 'q20', 'e-permission-10', 'q19'],
    'live waiting deck #5 is excluded from past while settled entries and questions interleave by timestamp');
});

test('historyRefTexts, selectedPastPayload, and waitingSignatureOf cover entries and system cards', () => {
  const entry = histEntry('join_request', 31, { summary: 'see #12', detail: 'note [[thread:14|ref]]' });
  assert.deepEqual(historyRefTexts({ items: [item(1)], entries: [entry] }), ['**Question 1?**', 'see #12', 'note [[thread:14|ref]]']);

  const history = { items: [item(5, { waiting: true }), item(2)], entries: [entry], next: null, previous: null };
  assert.equal(selectedPastPayload(entryPastRow(entry), history, []), entry);
  assert.equal(selectedPastPayload({ key: 'q2', kind: 'past', rid: 2 }, history, []).request_id, 2);
  assert.equal(selectedPastPayload({ key: 'q5', kind: 'reminded', rid: 5 }, history, []), history.items[0]);
  assert.equal(selectedPastPayload({ key: 'q5', kind: 'reminded', rid: 5 }, history, [{ request_id: 5 }]), null);

  const baseSig = waitingSignatureOf([item(1)], [], [{ key: 'sys-permission-1', kind: 'permission', author: '1', title: 'Bash' }], new Set());
  const permSettledSig = waitingSignatureOf([item(1)], [], [], new Set());
  const docChangedSig = waitingSignatureOf([item(1)], [], [{ key: 'sys-permission-1', kind: 'permission', author: '1', title: 'Bash' }, { key: 'doc-9', kind: 'system', author: 'T', title: 'Deck' }], new Set());
  assert.notEqual(permSettledSig, baseSig, 'settling a permission changes waitingSignatureOf');
  assert.notEqual(docChangedSig, baseSig, 'adding/settling a plain deck or system card changes waitingSignatureOf');
});

test('entryHeader returns [primary, secondary] across all 8 history kinds including app enrollments', () => {
  const tr = (k) => k;
  assert.deepEqual(entryHeader(histEntry('deck', 1, { thread_subject: 'Design', actor_session_role: 'Arch' }), tr), ['Design', 'Arch']);
  assert.deepEqual(entryHeader(histEntry('permission', 2, { actor_session_role: 'Dev', machine_name: 'desk' }), tr), ['Dev', 'desk']);
  assert.deepEqual(entryHeader(histEntry('launch_consent', 3, { machine_name: 'desk', actor_handle: 'pilote@desk' }), tr),
    ['desk', 'frise.hist_kind_launch_consent']);
  assert.deepEqual(entryHeader(histEntry('join_request', 4, { thread_subject: 'Ops', actor_session_role: 'Reviewer' }), tr),
    ['Ops', 'Reviewer']);
  assert.deepEqual(entryHeader(histEntry('enrollment', 5, { sub_state: 'machine', machine_name: 'laptop', title: 'laptop' }), tr),
    ['laptop', 'frise.hist_kind_enrollment']);
  assert.deepEqual(entryHeader(histEntry('enrollment', 6, { sub_state: 'application', machine_name: '', title: 'Odea Mobile' }), tr),
    ['Odea Mobile', 'frise.hist_kind_enrollment']);
  assert.deepEqual(entryHeader(histEntry('agent_invite', 7, { thread_subject: 'Core', detail: 'Platform' }), tr),
    ['Core', 'Platform']);
  assert.deepEqual(entryHeader(histEntry('gateway_proposal', 8, { thread_subject: 'Partner', actor_handle: 'lead@desk' }), tr),
    ['Partner', 'lead@desk']);
  assert.deepEqual(entryHeader(histEntry('project_alert', 9, { title: 'Boreal', actor_handle: 'agent@desk' }), tr),
    ['Boreal', 'agent@desk']);
});

test('decks carry context_projects and color into waitingProjects, strict filterRows, and split read vs requests groups', () => {
  const rows = friezeRows({ items: [] }, {
    waiting: [
      {
        request_id: -11,
        thread_id: 7,
        thread_subject: 'Jarvis thread',
        created_at: '2026-01-01T10:00:00Z',
        deck: { id: 11, title: 'Deck A', author: 'dev', context_projects: ['Jarvis.', 'Tools'], color_slot: 1, color_hex: '#336699' },
      },
      {
        request_id: -12,
        thread_id: 8,
        thread_subject: 'Odea thread',
        created_at: '2026-01-01T09:00:00Z',
        deck: { id: 12, title: 'Deck B', author: 'dev', context_projects: ['Odea'], color_slot: 2 },
      },
    ],
    later: [],
    done: new Set(),
    system: [
      { key: 'sys-join_requests', kind: 'system', rid: null, title: 'Join', author: '3', subject: '', at: '', urgent: false },
      { key: 'doc-99', kind: 'system', rid: null, title: 'Plain deck', author: 'T', subject: '', at: '', deck: true, project: 'Jarvis.', projects: ['Jarvis.'], color: '#336699' },
    ],
  }, head);
  assert.deepEqual(rows.map((r) => r.key), ['h-waiting', 'd11', 'd12', 'h-requests', 'sys-join_requests', 'h-read', 'doc-99']);
  assert.deepEqual(waitingProjects(rows).map((p) => p.name), ['Jarvis.', 'Odea', 'Tools']);
  assert.equal(rows.find((r) => r.key === 'd11')?.color, '#336699');
  assert.deepEqual(filterRows(rows, 'Odea').map((r) => r.key), ['h-waiting', 'd12', 'h-requests', 'sys-join_requests']);
  assert.deepEqual(filterRows(rows, 'Jarvis.').map((r) => r.key), ['h-waiting', 'd11', 'h-requests', 'sys-join_requests', 'h-read', 'doc-99']);
});

test('friezeRows enriches pending and past rows with body excerpts, option previews, and deck block counts', () => {
  const rows = friezeRows({
    items: [item(2, {
      content: '**Settled title?**\nSummary body line for settled peek.',
      withdrawn_at: '2026-01-02T10:00:00Z', withdrawn_by: 'author',
    })],
    entries: [histEntry('deck', 9, {
      title: 'Design doc', summary: 'Executive summary of panels.', deck_blocks_total: 5, deck_blocks_decided: 5,
    })],
    next: null, previous: null,
  }, {
    waiting: [{
      ...item(5, {
        content: '**Ship carousel?**\nBody details for lateral peek.',
        options: ['Ship now — full width', 'Wait — keep testing', 'Cancel'],
        waiting: true,
      }),
    }],
    later: [], done: new Set(), system: [],
  }, head);
  const w = rows.find((r) => r.key === 'q5');
  assert.equal(w.excerpt, 'Body details for lateral peek.');
  assert.deepEqual(w.optionsPreview, ['A · Ship now', 'B · Wait']);
  assert.equal(w.optionCount, 3);
  const p = rows.find((r) => r.key === 'q2');
  assert.equal(p.excerpt, 'Summary body line for settled peek.');
  assert.equal(p.by, 'withdrawn');
  const d = rows.find((r) => r.key === 'e-deck-9');
  assert.equal(d.excerpt, 'Executive summary of panels.');
  assert.equal(d.deckBlocks, 5);
});

test('every card of a project is counted in its chip and filtered with it', () => {
  const card = (key, project, kind = 'system') => ({ key, kind, card: true, rid: null, project });
  const rows = [card('sys-handoff-1', 'ledger'), card('sys-invite-2', 'ledger'), card('sys-join-3', 'shop'), card('sys-login-4', '')];
  assert.deepEqual(waitingProjects(rows).map((p) => [p.name, p.count]), [['ledger', 2], ['shop', 1]]);
  assert.deepEqual(filterRows(rows, 'shop').map((r) => r.key), ['sys-join-3', 'sys-login-4']);
});

test('friezeRows puts server-reminded rows in the set-aside group, as kind reminded, and no local pile (#2820)', () => {
  const rows = friezeRows({
    items: [item(9, { waiting: true, content: '**Reminded?**' })],
    entries: [], next: null, previous: null,
  }, {
    waiting: [item(5, { waiting: true, content: '**Waiting?**' })],
    done: new Set(), system: [],
  }, head);
  const waiting = rows.find((r) => r.key === 'q5');
  const reminded = rows.find((r) => r.key === 'q9');
  assert.equal(waiting?.kind, 'waiting');
  assert.equal(reminded?.kind, 'reminded');
  assert.equal('asideOrigin' in (reminded || {}), false);
  assert.deepEqual(rows.map((r) => r.key).filter((k) => k.startsWith('h-')), ['h-waiting', 'h-aside']);
});

test('a settled key request reads in history with what became of it', () => {
  const entry = (sub_state, more = {}) => ({ kind: 'subscription_request', id: 3, sub_state, outcome: 'approved', title: 'Alice API',
    summary: '', detail: 'anthropic', machine_name: 'box', created_at: '2026-01-01T00:00:00Z', decided_at: '2026-01-01T00:00:00Z', ...more });
  const translate = (key, values) => (values?.machine ? `${key}:${values.machine}` : key);
  const failed = entryPastRow(entry('failed', { outcome: 'failed', summary: 'insecure_address' }), translate);
  assert.equal(failed.excerpt, 'abonnements.key_found_insecure_address');
  assert.equal(failed.by, 'other');
  assert.equal(entryPastRow(entry('approved'), translate).excerpt, 'ke.on_its_way:box');
  assert.equal(entryPastRow(entry('done'), translate).excerpt, 'ke.delivered:box');
  assert.equal(entryPastRow(entry('refused', { outcome: 'denied' }), translate).excerpt, '');
  const setting = { setting: 'prompt_cache_ttl', value_before: 'default', value: '1h', machine_name: '' };
  assert.equal(entryPastRow(entry('done', setting), translate).excerpt, 'sr.change_prompt_cache_ttl');
  assert.equal(entryPastRow(entry('done', setting), translate).title, 'frise.hist_setting_title');
  assert.equal(entryPastRow(entry('failed', setting), translate).excerpt, 'sr.change_prompt_cache_ttl. sr.outdated');
});
