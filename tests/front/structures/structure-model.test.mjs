import { test } from 'node:test';
import assert from 'node:assert/strict';
import { tp } from '../../../web/js/i18n/i18n-pure.ts';
import {
  closing, duration, levelRange, litNodes, occupancy, seatFacts, woken, wokenParts,
} from '../../../web/js/structures/structure-model-pure.ts';
import { EXAMPLE } from './structure-example.mjs';
import { placeSheet } from '../../../web/js/structures/structure-placement-pure.ts';

const { editSeat } = await import('../../../web/js/structures/structure-edit-pure.ts');
const level = (name) => tp(`structures.level_${name}`);
const { plan } = EXAMPLE.structure;
const seat = (key) => plan.seats.find((entry) => entry.key === key);

test('a level range says its bounds', () => {
  assert.deepEqual(levelRange({ highest: 'standard' }), { from: 0, to: 1, text: `≤ ${level('standard')}` });
  assert.deepEqual(levelRange({ lowest: 'advanced', highest: 'expert' }), { from: 2, to: 3, text: `${level('advanced')} → ${level('expert')}` });
  assert.equal(levelRange({ lowest: 'max', highest: 'max' }).text, level('max'));
});

test('a seat shows who holds it when a crew does, and its limit otherwise', () => {
  assert.equal(occupancy(seat('intake'), EXAMPLE.holders), '2/4');
  assert.equal(occupancy(seat('intake')), '4');
  assert.equal(occupancy({ ...seat('intake'), held_by: 'unlimited' }, {}), '0/∞');
  assert.equal(duration('1d2h15m'), `1 ${tp('structures.unit_d')} 2 ${tp('structures.unit_h')} 15 ${tp('structures.unit_m')}`);
});

test('the facts of a seat leave out a total that has no limit', () => {
  assert.deepEqual(seatFacts(seat('intake')).map((fact) => fact.id), ['threads', 'questions', 'answer', 'end']);
  assert.deepEqual(seatFacts(seat('tech')).map((fact) => fact.short), ['5', '3', tp('structures.no'), duration('2h'), tp('structures.end_delivered_short')]);
  assert.equal(seatFacts({ ...seat('quality'), opens_threads: { total: 0 } })[0].full, tp('structures.opens_none'));
  assert.equal(seatFacts(seat('quality'))[0].full, tp('structures.opens_free'));
});

test('a thread names who a message wakes and whose answer closes it', () => {
  const incident = plan.templates[0];
  assert.deepEqual(woken(incident, plan), { short: 'Technical +1', full: tp('structures.wakes', { names: 'Technical, Quality' }) });
  assert.deepEqual(wokenParts(incident, plan), { first: 'Technical', more: '+1', short: 'Technical +1', full: tp('structures.wakes', { names: 'Technical, Quality' }) });
  assert.equal(closing(incident, plan), tp('structures.closes_after', { names: 'Quality' }));
  assert.equal(closing(plan.threads[0], plan), '');
  assert.equal(woken(plan.threads.find((thread) => thread.key === 'review'), plan).short, 'Front desk');
});

test('a chosen seat lights its threads and who is in them, a chosen thread its participants', () => {
  assert.equal(litNodes(plan, null), null);
  const billing = litNodes(plan, 'seat:billing');
  assert.deepEqual([...billing].sort(), ['seat:billing', 'seat:lead', 'seat:tech', 'thread:goodwill', 'thread:money']);
  assert.deepEqual([...litNodes(plan, 'thread:help')].sort(), ['seat:tech', 'seat:writing', 'thread:help']);
});

test('the example is a plan the sheet places whole', () => {
  assert.equal(placeSheet(plan).length, 1 + plan.seats.length + plan.threads.length + plan.templates.length);
});

test('a seat with no setting for threads opens them without limit', () => {
  const { opens_threads, ...free } = seat('tech');
  assert.equal(seatFacts(free)[0].short, tp('structures.unlimited'));
  const edited = editSeat({ seats: [free] }, 'tech', { field: 'temporary', template: 'incident', value: true });
  assert.equal(edited.seats[0].opens_threads.total, 'unlimited');
});
