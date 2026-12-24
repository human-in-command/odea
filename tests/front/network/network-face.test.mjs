import { test } from 'node:test';
import assert from 'node:assert/strict';
import { AT_LOWEST, behindPlaces, shapeOf, shownOfProject, inSight, reachOf, byCode, columnsOf, contextAt, facePlaces, lineageOf, presence, radiusOf, veilsOf, withContext, worksAt } from '../../../web/js/network/network-face-pure.js';

const H = 3600000, now = Date.parse('2026-01-02T12:00:00Z');
const iso = (ms) => new Date(ms).toISOString();
const session = (code, more = {}) => ({ code, repo: 'a', name: code, state: 'idle', started_at: iso(now - 2 * H), ...more });
const columns = columnsOf([
  session('lead', { state: 'busy' }),
  session('dev', { launcher_code: 'lead' }),
  session('dev2', { chain: 'dev', started_at: iso(now - H), handoff_codes: ['dev'] }),
  session('aid', { launcher_code: 'dev2' }),
  session('old', { state: 'ended', started_at: iso(now - 6 * H), ended_at: iso(now - 3 * H) }),
]);
const codes = byCode(columns);

test('a chain of sessions is one column, and every code of it leads there', () => {
  assert.equal(columns.length, 4);
  assert.equal(codes.get('dev2'), codes.get('dev'));
});

test('a column is five times as thick with a full context as with a light one', () => {
  assert.ok(Math.abs(radiusOf(400000) / radiusOf(1000) - 5) < 1e-9);
});

test('one at work now is lit, one ended long before the instant looked at nearly gone', () => {
  assert.equal(worksAt(codes.get('lead'), now, now), true);
  assert.equal(worksAt(codes.get('old'), now, now), false);
  assert.ok(presence(codes.get('old'), now) < 0.1);
  assert.equal(presence(codes.get('old'), now - 4 * H), 1);
});

test('the lineage is the column, those that launched it and all it launched', () => {
  assert.deepEqual([...lineageOf(columns, codes, 'dev')].sort(), ['aid', 'dev', 'lead']);
});

test('one discussion in one half hour is one link; what the human said stands apart', () => {
  const said = (id, code, more = {}) => ({ id, thread: 1, code, at: now - 60000 + id, readers: ['lead', 'dev'], ...more });
  const links = veilsOf([said(1, 'lead'), said(2, 'lead'), said(3, 'dev'), said(4, null, { human: true })], codes, new Map());
  assert.equal(links.length, 2);
  assert.deepEqual([links[0].from, links[0].to, links[0].count], ['lead', 'dev', 3]);
  assert.equal(links[1].from, null);
});

test('those long ended stand behind the shape of the others', () => {
  const at = facePlaces(columns, new Map(), new Map(), now);
  const front = ['lead', 'dev', 'aid'].map((id) => at.get(id).z);
  assert.ok(at.get('old').z < Math.min(...front));
});

test('the finer measures give the thickness, the half hours before the first of them', () => {
  const column = { context: [50000], codes: ['a', 'b'] };
  const [c] = withContext([column], new Map([['a', new Map([[2000, 120000]])], ['b', new Map([[1000, 80000], [3000, 200000]])]]));
  assert.equal(contextAt(c, 500, 3000), 50000);
  assert.equal(contextAt(c, 1500, 3000), 80000);
  assert.equal(contextAt(c, 2500, 3000), 120000);
  assert.equal(contextAt(c, 9000, 9000), 200000);
  assert.equal(contextAt(c, 3000 + H, 3000 + H), 50000);
});

test('the instant looked at stays in sight, with some past under it', () => {
  assert.equal(reachOf(now, now), 8 * H);
  assert.equal(reachOf(now - 8 * H, now), 9 * H);
  for (const at of [0, 0.3, 0.9]) {
    assert.equal(inSight(0, at), 0);
    assert.equal(inSight(1, at), 1);
    assert.equal(inSight(at, at), Math.min(at, AT_LOWEST));
  }
  assert.ok(inSight(0.95, 0.9) > AT_LOWEST);
});

test('looking further back than the period shows those that ended before it, in the shape', () => {
  const columns = [{ id: 'x', repo: 'a', born: now - 20 * H, end: now - 12 * H }];
  assert.equal(shownOfProject(columns, 'a', now).length, 0);
  assert.equal(shownOfProject(columns, 'a', now, reachOf(now - 14 * H, now)).length, 1);
});

test('no column moves as one looks further back', () => {
  const ended = (id, ago) => ({ id, repo: 'a', born: now - 22 * H, end: now - ago });
  const near = [ended('b', 3 * H), ended('c', 5 * H)], far = [ended('d', 12 * H), ...near];
  const before = behindPlaces(near), after = behindPlaces(far);
  for (const [id, place] of before) assert.deepEqual(after.get(id), place);
  const alive = { id: 'e', repo: 'a', born: now - H, end: Infinity };
  assert.deepEqual(shapeOf([...far, alive], 'a', now), [alive]);
  assert.deepEqual(shapeOf(far, 'a', now).map((c) => c.id), ['b', 'c']);
  assert.deepEqual(shapeOf([far[0]], 'a', now).map((c) => c.id), ['d']);
});
