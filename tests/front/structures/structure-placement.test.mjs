import { test } from 'node:test';
import assert from 'node:assert/strict';
import { placeSheet, sheetLayout, spotBetween, threadSize } from '../../../web/js/structures/structure-placement-pure.ts';
import { SUPPORT, crowded } from './structure-plans.mjs';

function overlapping(nodes) {
  const pairs = [];
  for (const [index, node] of nodes.entries()) {
    for (const other of nodes.slice(index + 1)) {
      if (Math.abs(node.x - other.x) < (node.width + other.width) / 2 && Math.abs(node.y - other.y) < (node.height + other.height) / 2) {
        pairs.push(`${node.id} ${other.id}`);
      }
    }
  }
  return pairs;
}

const byId = (nodes) => new Map(nodes.map((node) => [node.id, node]));

test('a plan without positions is placed without overlap at every zoom level', () => {
  for (const level of ['far', 'mid', 'near']) {
    const nodes = placeSheet(SUPPORT, undefined, level);
    assert.equal(nodes.length, 1 + SUPPORT.seats.length + SUPPORT.threads.length + SUPPORT.templates.length);
    assert.deepEqual(overlapping(nodes), []);
  }
});

test('the owner is over the top seat, and a seat is under the one above it', () => {
  const nodes = byId(placeSheet(SUPPORT));
  for (const seat of SUPPORT.seats) {
    const over = nodes.get(seat.above ? `seat:${seat.above}` : 'owner');
    assert.ok(over.y < nodes.get(`seat:${seat.key}`).y, seat.key);
  }
  const report = nodes.get('thread:report');
  assert.ok(report.y > nodes.get('owner').y && report.y < nodes.get('seat:lead').y);
});

test('the zoom level changes the size of a thread, never a position', () => {
  const far = placeSheet(SUPPORT, undefined, 'far');
  const near = placeSheet(SUPPORT, undefined, 'near');
  assert.deepEqual(sheetLayout(far), sheetLayout(near));
  assert.deepEqual([byId(far).get('thread:incident').width, byId(near).get('thread:incident').height], [184, 66]);
  assert.deepEqual([byId(far).get('seat:lead').width, byId(near).get('seat:lead').width], [270, 270]);
});

test('saved positions are kept as they are, and the rest is placed around them', () => {
  const layout = { seats: { lead: { x: 900, y: 400 }, billing: { x: 900, y: 706 } }, threads: { report: { x: 40, y: 40 } } };
  const nodes = placeSheet(SUPPORT, layout);
  const saved = sheetLayout(nodes);
  assert.deepEqual(saved.seats.lead, layout.seats.lead);
  assert.deepEqual(saved.seats.billing, layout.seats.billing);
  assert.deepEqual(saved.threads.report, layout.threads.report);
  assert.deepEqual(overlapping(nodes), []);
  assert.deepEqual(sheetLayout(placeSheet(SUPPORT, saved)), saved);
});

test('a seat added under a saved one lands below it', () => {
  const nodes = byId(placeSheet(SUPPORT, { seats: { lead: { x: 5000, y: 100 } } }));
  assert.ok(nodes.get('seat:intake').y > 100);
  assert.ok(Math.abs(nodes.get('seat:intake').x - 5000) < 600);
});

test('a seat added without a position does not land on a saved thread', () => {
  const below = { x: 0, y: 306 };
  for (const seats of [{ lead: { x: 0, y: 0 } }, {}]) {
    const plan = { seats: [{ key: 'lead' }, { key: 'added', above: 'lead' }], threads: [{ key: 'moved', participants: [], end: { kind: 'never' } }] };
    const nodes = placeSheet(plan, { seats, threads: { moved: below } });
    assert.deepEqual(sheetLayout(nodes).threads.moved, below);
    assert.deepEqual(overlapping(nodes), []);
  }
});

test('a saved position out of bounds is ignored', () => {
  const far = { x: 1e300, y: 1e300 };
  const nodes = placeSheet(SUPPORT, { seats: { lead: far, tech: { x: 0, y: -100001 } }, threads: { report: far } });
  assert.deepEqual(nodes, placeSheet(SUPPORT));
  assert.deepEqual(sheetLayout(placeSheet(SUPPORT, { seats: { lead: { x: 100000, y: -100000 } } })).seats.lead, { x: 100000, y: -100000 });
});

test('the largest structure is placed without overlap', () => {
  assert.deepEqual(overlapping(placeSheet(crowded(50, 100), undefined, 'near')), []);
});

test('an unfinished plan is still placed', () => {
  const draft = {
    seats: [{ key: 'one', above: 'two' }, { key: 'two', above: 'one' }, { key: 'lost', above: 'gone' }],
    threads: [{ key: 'empty', participants: [], end: { kind: 'never' } }],
  };
  const nodes = placeSheet(draft, { seats: { one: { x: NaN, y: 0 } } });
  assert.equal(nodes.length, 5);
  assert.deepEqual(overlapping(nodes), []);
});

test('a thread added between two seats that frame a third lands beside the row, on no block', () => {
  const nodes = placeSheet(SUPPORT);
  const row = nodes.filter((node) => node.kind === 'seat' && node.key !== 'lead').sort((left, right) => left.x - right.x)
    .filter((node, _, all) => node.y === all[0].y);
  const spot = { ...spotBetween(row[0], row[2], nodes), width: 270, height: 66 };
  assert.deepEqual(overlapping([...nodes, { ...spot, id: 'added' }]).filter((pair) => pair.endsWith('added')), []);
  assert.ok(Math.abs(spot.y - row[0].y) < 300);
});

test('threadSize adds room for goal at near zoom only', () => {
  const plain = { key: 't', participants: [], end: { kind: 'never' } };
  const withGoal = { ...plain, goal: 'Handle inbound triage' };
  assert.equal(threadSize(withGoal, 'mid').height, threadSize(plain, 'mid').height);
  assert.equal(threadSize(withGoal, 'near').height, threadSize(plain, 'near').height + 16);
});

test('owner_agents party box is wide enough at mid/near and far zoom without overlapping owner', () => {
  const plan = {
    seats: [{ key: 'lead' }],
    threads: [{ key: 't', participants: [{ party: 'owner', entry: 'present' }, { party: 'owner_agents', entry: 'present' }], end: { kind: 'never' } }],
  };
  const mid = placeSheet(plan, undefined, 'mid');
  const far = placeSheet(plan, undefined, 'far');
  assert.equal(byId(mid).get('owner_agents').width, 210);
  assert.equal(byId(far).get('owner_agents').width, 280);
  assert.deepEqual(overlapping(mid), []);
  assert.deepEqual(overlapping(far), []);
});
