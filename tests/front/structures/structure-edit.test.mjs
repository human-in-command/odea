import { test } from 'node:test';
import assert from 'node:assert/strict';
import { editSeat, readCount, readDuration } from '../../../web/js/structures/structure-edit-pure.ts';

const plan = { seats: [
  { key: 'desk', name: 'Desk', levels: { lowest: 'standard', highest: 'advanced' }, held_by: 3, reinforce_at: 4,
    opens_threads: { total: 2, on_request_of: ['outside'] } },
  { key: 'other', name: 'Other', levels: { highest: 'basic' }, held_by: 1 },
] };
const edit = (field, value) => editSeat(plan, 'desk', { field, value }).seats[0];

test('the two levels never cross', () => {
  assert.deepEqual(edit('lowest', 'max').levels, { lowest: 'max', highest: 'max' });
  assert.deepEqual(edit('highest', 'basic').levels, { lowest: 'basic', highest: 'basic' });
  assert.deepEqual(edit('lowest', '').levels, { highest: 'advanced' });
});

test('a seat of one agent has no reinforcement', () => {
  assert.equal(edit('held_by', 1).reinforce_at, undefined);
  assert.equal(edit('held_by', 'unlimited').reinforce_at, 4);
  assert.equal('sessions_under' in edit('sessions_under', undefined), false);
});

test('a change touches one seat and keeps what it does not name', () => {
  assert.deepEqual(edit('opens', 'unlimited').opens_threads, { total: 'unlimited', on_request_of: ['outside'] });
  assert.equal(editSeat(plan, 'desk', { field: 'brief', value: 'x'.repeat(2000) }).seats[0].brief.length, 1500);
  assert.equal(editSeat(plan, 'desk', { field: 'held_by', value: 2 }).seats[1], plan.seats[1]);
  assert.equal(plan.seats[0].held_by, 3);
});

test('what is typed is read as a count or a delay, or left aside', () => {
  assert.equal(readDuration(' 15 min'), '15m');
  assert.equal(readDuration('2 j'), '2d');
  assert.equal(readDuration('0h'), null);
  assert.equal(readDuration('soon'), null);
  assert.equal(readCount('1', 2), 2);
  assert.equal(readCount('', 2), undefined);
  assert.equal(readCount('1.5', 0), undefined);
});
