// GH #1458: the floors of the threads, the tiers and the style of the links, the unified human
// participation, and the labels kept clear of the crossings.
// COMMAND: node --test tests/front/network/network-tiers.test.mjs
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const {
  SCOPE_HEIGHTS, HUMAN_CHAIN_TOKEN, collectiveSoftening, scopeHeight, humanParticipating, linkStyle, linkTier,
  placeLabels, specificity, threadScope,
} = await import(STATIC + 'js/network/network-tiers-pure.js');

const member = (streamIndex, role = 'stream_member', repo = 'odea') => ({ role, streamIndex, repo });

test('a human thread rides the human floor, whichever flag says the human takes part', () => {
  assert.equal(humanParticipating({ id: 1, memberIds: [], humanCount: 1 }), true);
  assert.equal(humanParticipating({ id: 1, memberIds: [], humanParticipating: true }), true);
  assert.equal(humanParticipating({ id: 1, memberIds: [], humanCount: 0 }), false);
  assert.equal(threadScope({ id: 1, memberIds: [1, 2], humanCount: 1 }, [member(0), member(0)]), 'human');
});

test('the floors: local pair, cross stream, cross repository', () => {
  const t = { id: 1, memberIds: [1, 2] };
  assert.equal(threadScope(t, [member(0), member(0)]), 'local_pair');
  assert.equal(threadScope(t, [member(0), member(1)]), 'cross_stream');
  assert.equal(threadScope(t, [member(0), member(0, 'transversal_bridge')]), 'cross_stream');
  assert.equal(threadScope(t, [member(0, 'stream_member', 'a'), member(1, 'stream_member', 'b')]), 'cross_repo');
  assert.equal(threadScope(t, [member(0), member(0), member(0), member(0)]), 'cross_stream', 'four sessions are no local pair');
});

test('the floors are stacked: local below cross below human', () => {
  assert.ok(scopeHeight('local_pair') < scopeHeight('cross_stream'));
  assert.ok(scopeHeight('cross_stream') < scopeHeight('human'));
  assert.equal(scopeHeight('cross_repo'), SCOPE_HEIGHTS.cross_stream);
});

test('the link tiers', () => {
  assert.equal(linkTier({ scope: 'human' }), 'human_chain');
  assert.equal(linkTier({ scope: 'local_pair' }), 'stream_core');
  assert.equal(linkTier({ scope: 'cross_repo' }), 'transversal');
  assert.equal(linkTier({ scope: 'human', mute: true }), 'mute_member');
});

test('specificity falls with the sessions, the lively link is thicker, the human chain takes the human token', () => {
  assert.equal(specificity(2), 1);
  assert.ok(specificity(5) < specificity(3));
  const calm = linkStyle({ tier: 'transversal', liveliness: 0.1, sessionCount: 3 });
  const lively = linkStyle({ tier: 'transversal', liveliness: 0.9, sessionCount: 3 });
  assert.ok(lively.width > calm.width && lively.aura > calm.aura && lively.opacity > calm.opacity);
  assert.equal(lively.token, null);
  assert.equal(linkStyle({ tier: 'human_chain', liveliness: 0.5, sessionCount: 2 }).token, HUMAN_CHAIN_TOKEN);
  assert.equal(HUMAN_CHAIN_TOKEN, '--scene-humain-2');
});

test('a large collective human thread is softened, a bilateral one is not, and never below the floor', () => {
  assert.equal(collectiveSoftening(2), 1);
  assert.equal(collectiveSoftening(3), 1);
  assert.ok(collectiveSoftening(6) < 1);
  assert.equal(collectiveSoftening(40), 0.55);
  const bilateral = linkStyle({ tier: 'human_chain', liveliness: 0.8, sessionCount: 2 });
  const collective = linkStyle({ tier: 'human_chain', liveliness: 0.8, sessionCount: 7 });
  assert.ok(bilateral.width > collective.width && bilateral.opacity > collective.opacity);
  const unsoftened = linkStyle({ tier: 'human_chain', liveliness: 0.8, sessionCount: 7, soften: false });
  assert.ok(unsoftened.width > collective.width);
});

test('an unreadable liveliness reads as no liveliness', () => {
  assert.deepEqual(linkStyle({ tier: 'stream_core', liveliness: NaN, sessionCount: 2 }), linkStyle({ tier: 'stream_core', liveliness: 0, sessionCount: 2 }));
});

test('a label leaves a crossing; a structural label keeps its anchor; the result is deterministic', () => {
  const lines = [{ x1: 0, y1: 10, x2: 100, y2: 10, ends: ['a', 'b'] }];
  const labels = [
    { id: 'hub', x: 40, y: 5, w: 20, h: 10, structural: true },
    { id: 'l1', x: 70, y: 5, w: 20, h: 10 },
  ];
  const placed = placeLabels(labels, lines);
  assert.deepEqual(placed.get('hub'), { x: 40, y: 5 });
  const moved = placed.get('l1');
  const crossed = (p) => p.y < 10 && p.y + 10 > 10;
  assert.ok(!crossed(moved), 'the label no longer straddles the line');
  assert.deepEqual([...placeLabels([...labels].reverse(), lines)].sort(), [...placed].sort());
});

test('a label with no crossing stays where it is', () => {
  const placed = placeLabels([{ id: 'l', x: 5, y: 50, w: 20, h: 10 }], [{ x1: 0, y1: 0, x2: 100, y2: 0, ends: [] }]);
  assert.deepEqual(placed.get('l'), { x: 5, y: 50 });
});
