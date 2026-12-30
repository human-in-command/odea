import test, { afterEach } from 'node:test';
import assert from 'node:assert/strict';

import { adoptReadReader, answeredAt, answerIsSent, leftEmptyNote, readerGesture } from '../../../web/js/decks/decks-answer-pure.ts';
import { stackBottom } from '../../../web/js/decks/decks-review-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

const reader = (state, unsent, remaining = 0) => ({ state, unsent, remaining, unread: false });
const synced = (value) => ({ reader: value, gestures: 0, gestureMark: 0, mustReread: false });
const panel = (id, recommended = null, more = {}) => ({
  id, type: 'text', content: 'A', status: 'to_review', recommended,
  choices: [{ key: 'kept', label: 'Keep' }, { key: 'discarded', label: 'Drop' }], ...more,
});

const tick = () => new Promise((ok) => setTimeout(ok, 0));

function held() {
  let answer;
  const reply = new Promise((ok) => { answer = ok; });
  return { request: () => reply, answer };
}

afterEach(() => setAppLanguage('fr'));

test('two gestures answered in the wrong order end on a new read, once both are done', async () => {
  const sync = synced(reader('to_answer', true, 2));
  let reads = 0;
  const read = () => { reads += 1; };
  const first = held(), second = held();
  const a = readerGesture(sync, read, first.request);
  const b = readerGesture(sync, read, second.request);
  second.answer({ reader: reader('to_answer', true, 0) });
  await b;
  assert.equal(reads, 0, 'the first one is still out');
  first.answer({ reader: reader('to_answer', true, 1) });
  await a;
  await tick();
  assert.equal(reads, 1);
});

test('a single gesture keeps its reader; a reply without one, or a new state, is read again', async () => {
  const sync = synced(reader('to_answer', true, 2));
  let reads = 0;
  const run = async (reply) => { await readerGesture(sync, () => { reads += 1; }, async () => reply); await tick(); };
  await run({ reader: reader('to_answer', true, 1) });
  assert.deepEqual([reads, sync.reader.remaining], [0, 1]);
  await run({});
  assert.deepEqual([reads, sync.reader.remaining], [1, 1]);
  await run({ reader: reader('answered', false) });
  assert.equal(reads, 2);
  await assert.rejects(readerGesture(sync, () => { reads += 1; }, async () => { throw new Error('refused'); }));
  await tick();
  assert.deepEqual([reads, sync.gestures, sync.reader.state], [2, 0, 'answered']);
});

test('a read that started before a gesture never replaces what the gesture returned', async () => {
  const sync = synced(reader('to_answer', true, 2));
  const mark = sync.gestureMark;
  await readerGesture(sync, () => {}, async () => ({ reader: reader('to_answer', true, 1) }));
  adoptReadReader(sync, mark, reader('to_answer', true, 2));
  assert.equal(sync.reader.remaining, 1);

  const slow = held();
  const gesture = readerGesture(sync, () => {}, slow.request);
  adoptReadReader(sync, sync.gestureMark, reader('to_answer', true, 2));
  assert.equal(sync.reader.remaining, 1, 'a gesture is out');
  slow.answer({ reader: reader('to_answer', true, 0) });
  await gesture;
  adoptReadReader(sync, sync.gestureMark, reader('filed', false));
  assert.equal(sync.reader.state, 'filed');
});

test('the line under the button says what becomes of the choices left empty', () => {
  setAppLanguage('en');
  const remarked = panel(3, null, { remarks: [{ id: 9, body: 'x', author: { agent_type: 'human' } }] });
  assert.equal(leftEmptyNote([panel(1, 1), panel(2, 2)]), '2 choices left empty: the agent will follow its recommendations');
  assert.equal(leftEmptyNote([panel(1), remarked]), '2 choices left empty: the agent will ask you again');
  assert.equal(leftEmptyNote([panel(1, 1), panel(2), remarked]),
    '3 choices left empty: the agent will follow its recommendations, and ask you again for the other 2');
  assert.equal(leftEmptyNote([panel(1, 1), panel(2)]),
    '2 choices left empty: the agent will follow its recommendations, and ask you again for the other one');
  assert.equal(leftEmptyNote([panel(1, 1)]), '1 choice left empty: the agent will follow its recommendation');
  assert.equal(leftEmptyNote([remarked]), '1 choice left empty: the agent will ask you again');
  assert.equal(leftEmptyNote([panel(1, 1, { status: 'kept' }), panel(2, 1, { archived: true })]), '');
  setAppLanguage('fr');
  assert.equal(leftEmptyNote([panel(1, 1)]), '1 choix vide : l’agent suivra sa recommandation');
  assert.equal(leftEmptyNote([panel(1, 1), panel(2), remarked]),
    '3 choix vides : l’agent suivra ses recommandations, et vous redemandera pour les 2 autres');
  setAppLanguage('en');
});

test('"Sent" follows the server, and the reply of the send where choices are made elsewhere', () => {
  const doc = { id: 5 };
  const sent = (value, more = {}) => answerIsSent({ doc, reader: value, threadState: 'open', ...more });
  assert.equal(sent(null), false);
  assert.equal(sent(reader('to_answer', true)), false);
  assert.equal(sent(reader('answered', false)), true);
  assert.equal(sent(reader('answered', true)), false);
  assert.equal(sent(reader('to_answer', false)), false, 'an earlier version held on screen');
  const attached = { id: 5, is_origin: false, origin_thread_id: 7, access_mode: 'read' };
  assert.equal(sent(reader('to_answer', false), { doc: attached }), false);
  assert.equal(sent(reader('to_answer', false), { doc: attached, sendReply: {} }), true);
});

test('nothing to send is not "Sent": closed or archived, only an answered deck says it', () => {
  const doc = { id: 5 };
  const archived = { id: 5, archived_at: '2026-01-01T10:00:00Z' };
  const sent = (state, threadState, on = doc) => answerIsSent({ doc: on, reader: reader(state, false), threadState });
  assert.equal(sent('to_read', 'open', archived), false, 'archived, never answered');
  assert.equal(sent('to_read', 'closed'), false, 'closed by hand, never answered');
  assert.equal(sent('filed', 'closed'), false, 'filed with its closed thread');
  assert.equal(sent('filed', 'open', archived), false);
  assert.equal(sent('filed', null), false, 'thread not read yet');
  assert.equal(sent('filed', 'open'), true, 'answered then filed');
  assert.equal(sent('answered', 'closed'), true);
  assert.equal(sent('answered', 'open', archived), true);
});

test('the banner is dated from the version on screen', () => {
  const rounds = [{ n: 1, reviewed_at: '2026-01-01T10:00:00Z' }, { n: 2, reviewed_at: null }];
  assert.equal(answeredAt({ round: 1, rounds }), '2026-01-01T10:00:00Z');
  assert.equal(answeredAt({ round: 2, rounds }), null);
  assert.equal(answeredAt({ round: 1 }), null);
});

test('the end of the stack says all decided only when nothing remains', () => {
  setAppLanguage('en');
  const blocks = [panel(1, null, { status: 'kept' })];
  assert.equal(stackBottom(blocks, new Set(), undefined, 0).title, 'Everything is decided.');
  assert.equal(stackBottom(blocks, new Set(), undefined, 1).title, stackBottom([], new Set()).title);
});
