import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  columnLit,
  filterDiscussion,
  filterSignature,
  hasKeptParticipant,
  isColumnKept,
  keptColumnRoots,
  keptPick,
  matchingSessionCodes,
} from '../../../web/js/network/network-forest-filter-pure.js';

test('matchingSessionCodes returns null when no filter is active or during replay', () => {
  const kinds = [['a', ['working']], ['b', ['hibernated']]];
  assert.equal(matchingSessionCodes(new Set(), false, kinds), null);
  assert.equal(matchingSessionCodes(new Set(['working']), true, kinds), null);
  assert.deepEqual(matchingSessionCodes(new Set(['working']), false, kinds), new Set(['a']));
  assert.deepEqual(matchingSessionCodes(new Set(['scheduled']), false, kinds), new Set());
});

test('keptColumnRoots maps matching sessions to their lineage root and preserves null', () => {
  const columns = [
    { chain: [{ code: 'root-a' }, { code: 'succ-a' }] },
    { chain: [{ code: 'root-b' }] },
  ];
  assert.equal(keptColumnRoots(columns, null), null);
  assert.deepEqual(keptColumnRoots(columns, new Set(['succ-a'])), new Set(['root-a']));
  assert.deepEqual(keptColumnRoots(columns, new Set()), new Set());
});

test('filterSignature distinguishes no filter from an empty or populated filter set', () => {
  assert.equal(filterSignature(null), '');
  assert.equal(filterSignature(new Set()), '1:');
  assert.equal(filterSignature(new Set(['b', 'a'])), '1:a,b');
});

test('isColumnKept and columnLit combine filter visibility and selection focus', () => {
  assert.equal(isColumnKept('a', null), true);
  assert.equal(isColumnKept('a', new Set(['b'])), false);
  assert.equal(isColumnKept('b', new Set(['b'])), true);

  assert.equal(columnLit('a', 0.5, null, true), 0.5);
  assert.equal(columnLit('a', 0, new Set(['a']), false), 1);
  assert.equal(columnLit('b', 0, new Set(['a']), false), 0);
  assert.equal(columnLit('a', 0, new Set(['a']), true), 0);
  assert.equal(columnLit('a', 1, new Set(['a']), true), 1);
  assert.equal(columnLit('b', 1, new Set(['a']), true), 0);
});

test('filterDiscussion hides births, humans, curves and webs whose participants are all dimmed', () => {
  const raw = {
    births: [
      { launcher: 'a', child: 'b' },
      { launcher: 'c', child: 'd' },
    ],
    humans: [
      { root: 'a' },
      { root: 'c' },
    ],
    threads: [
      {
        thread: 1,
        curves: [{ people: ['a', 'c'] }, { people: ['c', 'd'] }],
        webs: [{ people: ['c', 'd'] }],
      },
      {
        thread: 2,
        curves: [{ people: ['c'] }],
        webs: [{ people: ['c'] }],
      },
    ],
  };

  assert.equal(filterDiscussion(raw, null), raw);
  const kept = new Set(['a']);
  const filtered = filterDiscussion(raw, kept);
  assert.deepEqual(filtered.births, [{ launcher: 'a', child: 'b' }]);
  assert.deepEqual(filtered.humans, [{ root: 'a' }]);
  assert.deepEqual(filtered.threads, [
    { thread: 1, curves: [{ people: ['a', 'c'] }], webs: [] },
  ]);
  assert.equal(hasKeptParticipant(['c', 'd'], kept), false);
  assert.equal(hasKeptParticipant(['c', 'a'], kept), true);
});

test('keptPick clears selections that are dimmed out by the active filter', () => {
  const threads = [
    { thread: 10, webs: [{ people: ['a', 'b'] }] },
    { thread: 20, webs: [{ people: ['c'] }] },
  ];
  const kept = new Set(['a']);
  assert.equal(keptPick(null, kept, threads), null);
  assert.equal(keptPick('c', null, threads), 'c');
  assert.equal(keptPick('a', kept, threads), 'a');
  assert.equal(keptPick('c', kept, threads), null);
  assert.equal(keptPick('thread:10', kept, threads), 'thread:10');
  assert.equal(keptPick('thread:20', kept, threads), null);
});
