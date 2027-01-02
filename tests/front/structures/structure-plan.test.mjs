import { test } from 'node:test';
import assert from 'node:assert/strict';
import { addSeat, addThread, join, parsePlanJson, removableSeat, removeSeat, removeThread } from '../../../web/js/structures/structure-plan-pure.ts';
import { editThread } from '../../../web/js/structures/structure-thread-edit-pure.ts';

const names = { seat: 'New seat', thread: 'New thread' };
const top = addSeat({ seats: [] }, names);
const plan = addSeat(addSeat(top.plan, names).plan, names, 'seat-2').plan;
const parties = (thread) => thread.participants.map((one) => one.seat || one.party);

test('a new seat goes under the one named, with the thread that links them', () => {
  assert.deepEqual(plan.seats.map((seat) => seat.above), [undefined, 'seat-1', 'seat-2']);
  assert.deepEqual(plan.threads.map(parties), [['owner', 'seat-1'], ['seat-1', 'seat-2'], ['seat-2', 'seat-3']]);
});

test('removing a seat moves those under it up and keeps them linked', () => {
  const left = removeSeat(plan, 'seat-2', 'New thread');
  assert.deepEqual(left.seats.map((seat) => [seat.key, seat.above]), [['seat-1', undefined], ['seat-3', 'seat-1']]);
  assert.deepEqual(left.threads.map(parties), [['owner', 'seat-1'], ['seat-1', 'seat-3']]);
});

test('the top seat stays while two seats are under it', () => {
  const two = addSeat(plan, names, 'seat-1').plan;
  assert.equal(removableSeat(two, 'seat-1'), false);
  assert.equal(removeSeat(two, 'seat-1', 'x'), two);
});

test('a thread made temporary ends, and made standing again never does', () => {
  const temporary = editThread(plan, 'thread-3', { field: 'temporary', value: true });
  assert.equal(temporary.templates[0].end.kind, 'freely');
  const opened = editThread(temporary, 'thread-3', { field: 'opener', seat: 'seat-2', value: true });
  assert.deepEqual(opened.seats[1].opens_threads, { total: 'unlimited', templates: [{ template: 'thread-3' }] });
  const standing = editThread(opened, 'thread-3', { field: 'temporary', value: false });
  assert.equal(standing.templates.length, 0);
  assert.equal(standing.threads.at(-1).end.kind, 'never');
  assert.deepEqual(standing.seats[1].opens_threads.templates, []);
});

test('who leaves a thread is no longer woken or awaited in it', () => {
  let next = editThread(plan, 'thread-2', { field: 'wakeup_add', value: { every: '2h', seats: ['seat-2'], text: 'Look.' } });
  next = editThread(next, 'thread-2', { field: 'leaves', party: { party: 'seat', seat: 'seat-2' } });
  assert.deepEqual(next.threads[1].wakeups, []);
  assert.deepEqual(parties(next.threads[1]), ['seat-1']);
});

test('threads are added, joined once and removed', () => {
  const added = addThread(plan, 'Side', [{ party: 'seat', seat: 'seat-1' }, { party: 'seat', seat: 'seat-3' }]);
  const joined = join(join(added.plan, added.key, { party: 'seat', seat: 'seat-2' }), added.key, { party: 'seat', seat: 'seat-2' });
  assert.deepEqual(parties(joined.threads.at(-1)), ['seat-1', 'seat-3', 'seat-2']);
  assert.equal(removeThread(joined, added.key).threads.length, 3);
});

test('removing a seat leaves no seat opening a temporary thread that went with it', () => {
  const seats = [
    { key: 'lead', name: 'Lead', opens_threads: { total: 1, templates: [{ template: 'duo' }] } },
    { key: 'dev', name: 'Dev', above: 'lead' },
  ];
  const party = (seat) => ({ party: 'seat', seat, entry: 'present', woken_by_all: false });
  const plan = { seats, templates: [{ key: 'duo', name: 'Duo', participants: [party('lead'), party('dev')], end: { kind: 'freely' } }] };
  const next = removeSeat(plan, 'dev', 'New');
  assert.deepEqual(next.templates, []);
  assert.deepEqual(next.seats[0].opens_threads.templates, []);
});

test('parsePlanJson validates JSON object with non-empty seats array', () => {
  assert.deepEqual(parsePlanJson('   '), { error: 'empty' });
  assert.deepEqual(parsePlanJson('{bad'), { error: 'invalid_json' });
  assert.deepEqual(parsePlanJson('[]'), { error: 'invalid_plan' });
  assert.deepEqual(parsePlanJson('{"seats":[]}'), { error: 'invalid_plan' });
  const valid = parsePlanJson('{"seats":[{"key":"lead","name":"Lead"}]}');
  assert.equal(valid.error, undefined);
  assert.equal(valid.plan.seats[0].key, 'lead');
});
