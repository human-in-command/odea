
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { newlyMoved } from '../../../web/js/network/network-g5-glide-pure.ts';
import { G5, GLIDE, layoutB2Perimeter, layoutG5 } from '../../../web/js/network/network-g5-pure.ts';

const T0 = 1_000_000;
const repoSessions = (repo, n) => Array.from({ length: n }, (_, i) => ({
  id: `s:${repo}#${String(i).padStart(2, '0')}`, chain: `${repo}${String(i).padStart(2, '0')}`, repo, working: false, pct: 10 + (i * 7) % 45,
}));
const AGORA = repoSessions('agora', 20);
const OTHERS = [...repoSessions('nexus', 5), ...repoSessions('cards', 1), ...repoSessions('control', 2),
  ...repoSessions('matrix', 4)];
const scene = (sessions) => ({ sessions, threads: [], humans: [{ id: 'h:ada' }] });

const lay = (sessions, memory, now, more = {}) => layoutG5(scene(sessions), { format: 16 / 9, memory, now, ...more });
const island = (d, repo) => d.islands.find((x) => x.repo === repo);
const reach = (d) => Math.max(...d.islands.filter((x) => x.n).map((x) => Math.hypot(x.x, x.z) + x.R));
const places = (d, sessions) => sessions.map((s) => { const p = d.sessions.get(s.id); return [p.x, p.z]; });
const apart = (d) => {
  for (const a of d.islands) for (const b of d.islands) {
    if (a !== b) assert.ok(Math.hypot(a.x - b.x, a.z - b.z) >= a.R + b.R + G5.islandGap - 1e-6, `${a.repo} / ${b.repo}`);
  }
};

function leave(left) {
  const full = lay([...AGORA, ...OTHERS], null, T0);
  const gone = lay(left, full.memory, T0 + 1000);
  const half = lay(left, gone.memory, T0 + 1000 + GLIDE.ms / 2);
  const end = lay(left, half.memory, T0 + 1000 + GLIDE.ms);
  return { full, gone, half, end };
}

const SURVIVORS = [AGORA[3], AGORA[11], AGORA[18]];

test('the circles are sized on what they surround', () => {
  const few = layoutB2Perimeter(200, { teams: [], standalonePeers: [], organization: { name: 'Acme' } });
  assert.equal(few.orgR, 200 + G5.organizationMargin);
  const hidden = layoutB2Perimeter(200, { teams: [], standalonePeers: [], organization: null });
  assert.equal(hidden.orgR, 200);
  const one = { teams: [{ id: 1, name: 'Core', peers: [{ handle: 'a', name: 'Ada' }] }], standalonePeers: [], organization: { name: 'Acme' } };
  const small = layoutB2Perimeter(200, one), large = layoutB2Perimeter(500, one);
  assert.equal(large.orgR - small.orgR, 300);
});

test('an island shrinks as soon as sessions leave, in one short glide', () => {
  const left = [...SURVIVORS, ...OTHERS];
  const { full, gone, half, end } = leave(left);
  assert.equal(gone.gliding, true);
  assert.equal(gone.tightens, true);
  assert.deepEqual(places(gone, left), places(full, left), 'the glide starts where things are');
  const radius = (d) => island(d, 'agora').R;
  assert.equal(radius(gone), radius(full));
  assert.ok(radius(half) < radius(gone) && radius(half) > radius(end));
  assert.equal(end.gliding, false);
  assert.equal(half.tightens, false, 'said once');
  apart(end);
  const again = lay(left, end.memory, T0 + 1e6);
  assert.equal(again.gliding, false);
  assert.deepEqual(places(again, left), places(end, left));
});

test('a move is counted once, when its destination changes, never again while it is under way', () => {
  const left = [...SURVIVORS, ...OTHERS], { full, gone, half, end } = leave(left);
  const arrived = lay([...left, { id: 's:agora#new', code: 'new', repo: 'agora', pct: 3 }], half.memory, T0 + 1060 + GLIDE.ms / 2);
  assert.notDeepEqual(places(half, left), places(gone, left), 'towers are on their way');
  assert.ok(newlyMoved(full.memory, gone.memory).moved > 0);
  assert.ok(newlyMoved(full.memory, gone.memory).maxTravel > 0);
  for (const [was, now] of [[gone, half], [half, end], [end, end], [{ memory: null }, full]]) assert.deepEqual(newlyMoved(was.memory, now.memory), { moved: 0, maxTravel: 0 });
  assert.ok(newlyMoved(half.memory, arrived.memory).moved <= left.length, 'who arrives has not moved');
});

test('the crown closes up with it', () => {
  const { full, end } = leave([...SURVIVORS, ...OTHERS]);
  assert.ok(reach(end) < reach(full), `${reach(full)} -> ${reach(end)}`);
});

test('the survivors never crowd each other', () => {
  const { end } = leave([...SURVIVORS, ...OTHERS]);
  const local = (d, s) => { const m = d.memory.sessions.get(s.id); return [m.lx, m.lz]; };
  for (let i = 0; i < SURVIVORS.length; i++) {
    for (let j = i + 1; j < SURVIVORS.length; j++) {
      const a1 = local(end, SURVIVORS[i]), b1 = local(end, SURVIVORS[j]);
      assert.ok(Math.hypot(b1[0] - a1[0], b1[1] - a1[1]) >= G5.columnRadius * 2 + 10);
    }
  }
});

test('a handoff moves nothing', () => {
  const full = lay([...AGORA, ...OTHERS], null, T0);
  const heir = { ...AGORA[5], id: 's:agora#heir' };
  const after = [...AGORA.filter((s) => s !== AGORA[5]), heir, ...OTHERS];
  const d = lay(after, full.memory, T0 + 1000);
  assert.equal(d.gliding, false);
  assert.equal(d.tightens, false);
  assert.deepEqual(d.sessions.get(heir.id), full.sessions.get(AGORA[5].id));
});

test('someone who arrives during a glide starts another from where things are', () => {
  const { half } = leave([...SURVIVORS, ...OTHERS]);
  const arrived = [...SURVIVORS, ...OTHERS, { id: 's:agora#new', code: 'new', repo: 'agora', pct: 3 }];
  const t = T0 + 1000 + GLIDE.ms / 2 + 60;
  const d = lay(arrived, half.memory, t);
  assert.deepEqual(places(d, SURVIVORS), places(half, SURVIVORS));
  assert.equal(d.gliding, true);
  const end = lay(arrived, d.memory, t + GLIDE.ms);
  assert.equal(end.gliding, false);
  assert.ok(island(end, 'agora').R < island(half, 'agora').R, 'still shrinks');
});

test('an emptied island fades where it was, then leaves the crown', () => {
  const left = [...AGORA, ...OTHERS.filter((s) => s.repo !== 'control')];
  const { full, gone, half, end } = leave(left);
  const ghost = island(gone, 'control'), was = island(full, 'control');
  assert.equal(ghost.n, 0);
  assert.deepEqual([ghost.x, ghost.z, ghost.R], [was.x, was.z, was.R]);
  const fading = island(half, 'control').fade;
  assert.ok(fading > 0 && fading < 1);
  assert.equal(island(end, 'control'), undefined);
  assert.equal(end.memory.islands.has('control'), false);
});

test('a repository that comes back meanwhile finds its island where it was', () => {
  const left = [...AGORA, ...OTHERS.filter((s) => s.repo !== 'control')];
  const { gone } = leave(left);
  const back = lay([...AGORA, ...OTHERS], gone.memory, T0 + 1500);
  assert.deepEqual([island(back, 'control').x, island(back, 'control').z], [island(gone, 'control').x, island(gone, 'control').z]);
  assert.equal(island(back, 'control').fade, undefined);
});

test('a new repository makes none of the others jump', () => {
  const full = lay([...AGORA, ...OTHERS], null, T0);
  const more = [...AGORA, ...OTHERS, ...repoSessions('forge', 1)];
  const d = lay(more, full.memory, T0 + 1000);
  assert.equal(d.tightens, false);
  for (const a of full.islands) assert.deepEqual([island(d, a.repo).x, island(d, a.repo).z], [a.x, a.z]);
  apart(lay(more, d.memory, T0 + 1000 + GLIDE.ms));
});

test('without a clock nothing glides', () => {
  const full = lay([...AGORA, ...OTHERS]);
  const d = lay([...AGORA], full.memory);
  assert.deepEqual(d.islands.map((x) => x.repo), ['agora']);
  assert.equal(d.gliding, false);
});

test('without a glide duration (reduced motion) the change is applied at once', () => {
  const left = [...SURVIVORS, ...OTHERS];
  const { full, end } = leave(left);
  const d = lay(left, full.memory, T0 + 1000, { glideMs: 0 });
  assert.equal(d.gliding, false);
  assert.equal(island(d, 'agora').R, island(end, 'agora').R);
});
