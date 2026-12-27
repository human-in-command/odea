
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { G5, withSomeoneElse, layoutG5, columnHeight, columnHead } from '../../../web/js/network/network-g5-pure.js';
import { g5Model } from '../../../web/js/network/network-g5-window-pure.js';
import { CIRCUIT_HUMAN } from '../../../web/js/network/network-circuit-tracks-pure.js';

function donnees() {
  const sessions = [], threads = [];
  const repos = ['agora', 'nexus', 'lien', 'banque', 'assistant', 'trading', 'media', 'modeles', 'forge'];
  repos.forEach((r, i) => {
    for (let k = 0; k <= i % 4; k++) sessions.push({ id: `${r}-${k}`, repo: r, working: k === 0 && i % 2 === 0, pct: (i * 17 + k * 23) % 90 });
  });
  sessions.push({ id: 'seule', repo: null, pct: null });
  repos.forEach((r, i) => threads.push({ id: `t-${r}`, msgs: 3 + i, members: [`${r}-0`], human: i % 3 === 0 }));
  threads.push({ id: 't-pont', msgs: 40, members: ['agora-0', 'forge-0'], human: true });
  threads.push({ id: 't-human', msgs: 2, members: [], human: true });
  return { sessions, threads, humans: [{ id: 'h' }] };
}

test('islands never overlap, at any aspect ratio', () => {
  for (const format of [null, 1.2, 2.2, 3.5]) {
    const { islands } = layoutG5(donnees(), { format });
    for (let i = 0; i < islands.length; i++) for (let j = i + 1; j < islands.length; j++) {
      const a = islands[i], b = islands[j];
      assert.ok(Math.hypot(a.x - b.x, a.z - b.z) >= a.R + b.R - 1e-6, `${a.repo} / ${b.repo} (format ${format})`);
    }
  }
});

test('each session is on its island, its height reflects its context', () => {
  const D = donnees(), d = layoutG5(D);
  const ile = new Map(d.islands.map((il) => [il.repo, il]));
  for (const s of D.sessions) {
    const p = d.sessions.get(s.id), il = ile.get(s.repo || '(sans dépôt)');
    assert.ok(Math.hypot(p.x - il.x, p.z - il.z) < il.R, s.id);
    assert.equal(p.h, columnHeight(s.pct));
  }
  assert.ok(d.sessions.get('agora-0').h < d.sessions.get('nexus-0').h);
});

test('human at the center of the crown, at guest height', () => {
  const d = layoutG5(donnees(), { format: 16 / 9 });
  for (const f of d.threads.values()) assert.ok(Object.values(d.floors).includes(f.y));
  const h = d.humans.get('h');
  assert.deepEqual([h.x, h.z], [0, 0]);
  assert.equal(h.y, d.floors.human + G5.guestLift);
  assert.ok(d.islands.some((il) => il.z > 0) && d.islands.some((il) => il.z < 0));
  assert.ok(d.islands.some((il) => il.x > 0) && d.islands.some((il) => il.x < 0));
  for (const f of d.threads.values()) assert.ok(Number.isFinite(f.x) && Number.isFinite(f.z));
});

test('a label placed on another repository island is detected, not on its own', () => {
  const ellipses = [{ repo: 'nexus', cx: 524, cy: 418, rx: 101, ry: 44 }];
  const boite = { g: 406, d: 656, h2: 433, b: 454 };
  assert.equal(withSomeoneElse(boite, ellipses, 'demo-ops'), true);
  assert.equal(withSomeoneElse(boite, ellipses, 'nexus'), false);
  assert.equal(withSomeoneElse({ g: 0, d: 100, h2: 0, b: 20 }, ellipses, 'lien'), false);
});

test('sessionless threads placed at the same point separate by minimum distance, scene keeps its radius', () => {
  const rayon = (d) => Math.max(...d.islands.map((il) => Math.hypot(il.x, il.z) + il.R),
    ...[...d.threads.values()].map((f) => Math.hypot(f.x, f.z) + f.r));
  const r0 = rayon(layoutG5(donnees()));
  for (const n of [2, 3]) {
    const D = donnees(), ids = [];
    for (let i = 0; i < n; i++) { ids.push(`t-seul-${i}`); D.threads.push({ id: `t-seul-${i}`, msgs: 1, members: [], human: true }); }
    const d = layoutG5(D), fs = ids.map((id) => d.threads.get(id));
    for (let i = 0; i < n; i++) for (let j = i + 1; j < n; j++) {
      const a = fs[i], b = fs[j], min = a.r + b.r + G5.threadGap;
      const e = Math.hypot(a.x - b.x, a.z - b.z);
      assert.ok(e >= min - 1e-6, `${n} threads : ${e} < ${min}`);
    }
    for (let i = 0; i < n; i++) {
      const plusProche = Math.min(...fs.filter((_, j) => j !== i).map((b) => Math.hypot(fs[i].x - b.x, fs[i].z - b.z) / (fs[i].r + b.r + G5.threadGap)));
      assert.ok(plusProche < 1 + 1e-3, `${n} threads : le plus proche à ${plusProche} fois la distance minimale`);
    }
    assert.ok(Math.abs(rayon(d) - r0) < 1e-6, `${n} threads : rayon ${rayon(d)} contre ${r0}`);
  }
});

test('threads move neither sessions nor islands', () => {
  const D = donnees(), sans = layoutG5(D);
  D.threads.push({ id: 't-b1', msgs: 5, members: ['banque-0', 'banque-2'] }, { id: 't-b2', msgs: 9, members: ['banque-1', 'agora-0'] });
  const avec = layoutG5(D);
  assert.deepEqual([...avec.sessions], [...sans.sessions]);
  assert.deepEqual(avec.islands.map((il) => [il.repo, il.x, il.z, il.R]), sans.islands.map((il) => [il.repo, il.x, il.z, il.R]));
});

test('a thread gaining messages does not rearrange sessions', () => {
  const D = donnees();
  D.threads.push({ id: 't-b1', msgs: 5, members: ['banque-0', 'banque-2'] }, { id: 't-b2', msgs: 9, members: ['banque-1', 'banque-3'] });
  const un = layoutG5(D);
  D.threads.find((f) => f.id === 't-b1').msgs = 500;
  assert.deepEqual([...layoutG5(D).sessions], [...un.sessions]);
});

test('a guest orbits near their thread, one tier above', async () => {
  const { setGuests } = await import('../../../web/js/network/network-g5-pure.js');
  const posF = new Map([['t:1', { x: 100, y: 120, z: 0, r: 6 }]]);
  const posH = new Map();
  setGuests([{ id: 'h:a', invite: true, threads: ['t:1'] }, { id: 'h:b', invite: true, threads: [] }], posF, posH, 1);
  const a = posH.get('h:a');
  assert.equal(a.y, G5.humanHeight);
  assert.ok(a.x > 100 && Math.hypot(a.x - 100, a.z) < 30, `près du fil, vers l'extérieur : ${JSON.stringify(a)}`);
  assert.equal(posH.get('h:b').z, 0);
});

test('in the city, a ground once placed stays where it is as sessions arrive', () => {
  const session = (repo, k) => ({ id: `s:${repo}-${k}`, code: `${repo}-${k}`, chain: `${repo}-${k}`, repo, started: k + 1 });
  const some = (repo, n) => Array.from({ length: n }, (_, k) => session(repo, k));
  const lay = (sessions, seats) => layoutG5({ sessions, threads: [], humans: [] }, { ...G5, city: true, seats });
  const list = [...some('a', 30), ...some('b', 20), ...some('c', 8), ...some('lone', 2)];
  let now = lay(list);
  const at = (d) => new Map(d.islands.map((i) => [i.repo, [i.x, i.z]]));
  const first = at(now);
  for (let k = 30; k < 70; k++) {
    list.push(session('a', k));
    now = lay(list, now.seats);
  }
  for (const repo of ['b', 'c']) {
    const [x, z] = first.get(repo), [nx, nz] = at(now).get(repo);
    assert.ok(Math.hypot(nx - x, nz - z) < 1, `${repo} moved by ${Math.hypot(nx - x, nz - z)}`);
  }
});

test('the city, which leaves the ended sessions, seats everyone where the forest does', () => {
  const session = (repo, k, ended) => ({ id: `s:${repo}-${k}`, code: `${repo}-${k}`, chain: `${repo}-${k}`, repo, started: k + 1,
    launcher: k % 9 ? `${repo}-${k - (k % 9)}` : null, ended });
  const all = [['a', 40], ['b', 20], ['gone', 6], ['lone', 2]].flatMap(([repo, n]) =>
    Array.from({ length: n }, (_, k) => session(repo, k, repo === 'gone' || k % 3 === 1)));
  const lay = (sessions, unseen, seats) => layoutG5({ sessions, unseen, threads: [], humans: [] }, { ...G5, city: true, seats });
  const forest = lay(all, []);
  const city = lay(all.filter((s) => !s.ended), all.filter((s) => s.ended));
  const after = lay(all, [], city.seats);
  const where = (d) => new Map(d.islands.map((i) => [i.repo, [i.x, i.z, i.R]]));
  assert.ok(!where(city).has('gone'), 'a project with nothing to draw is not drawn');
  for (const [repo, at] of where(city)) assert.deepEqual(at, where(forest).get(repo), repo);
  assert.deepEqual(where(after), where(forest));
  for (const [id, p] of city.sessions) assert.deepEqual([p.x, p.z], [forest.sessions.get(id).x, forest.sessions.get(id).z], id);
  for (const [id, p] of after.sessions) assert.deepEqual([p.x, p.z], [forest.sessions.get(id).x, forest.sessions.get(id).z], id);
});

test('in Circuit mode, teammates and external guests stand on the ground at y = CIRCUIT_HUMAN', () => {
  const entry = {
    sessions: [{ id: 's:r1', repo: 'alpha', working: true, pct: 50, isMine: true }],
    threads: [{ id: 't:1', msgs: 5, members: ['s:r1'], human: true, shared: true, teamId: 10 }],
    humans: [
      { id: 'h:me', invite: false, teammate: false },
      { id: 'h:peer', invite: false, teammate: true, peerName: 'Peer', threads: ['t:1'] },
      { id: 'h:guest', invite: true, teammate: false, threads: ['t:1'] },
    ],
    sharing: {
      teams: [{ id: 10, name: 'Team', peers: [{ handle: 'peer', name: 'Peer', hasMachine: false }] }],
      standalonePeers: [],
      organization: { name: 'Org' },
    },
  };
  for (const e of [entry, { ...entry, sharing: undefined }]) {
    const d = layoutG5(e, { ...G5, city: true, plan: true, circuit: true });
    for (const id of ['h:me', 'h:peer', 'h:guest']) {
      assert.equal(d.humans.get(id).y, CIRCUIT_HUMAN, id);
    }
  }
});

test('g5Model forwards handoffCodes so layoutG5 keeps handed-off families together', () => {
  const entry = {
    sessions: [
      { id: 's:lead', code: 'lead-2', handoffCodes: ['lead-1'], chain: 'lead-2', launcher: null, started: 1, repo: 'alpha' },
      { id: 's:other', code: 'other', chain: 'other', launcher: null, started: 2, repo: 'alpha' },
      ...Array.from({ length: 6 }, (_, i) => ({
        id: `s:o${i}`, code: `o${i}`, chain: `o${i}`, launcher: 'other', started: 10 + i, repo: 'alpha',
      })),
      { id: 's:child', code: 'child', chain: 'child', launcher: 'lead-1', started: 20, repo: 'alpha' },
    ],
    threads: [],
    humans: [],
  };
  const model = g5Model(entry, { ...G5, city: true, plan: true, circuit: true });
  assert.deepEqual(model.sessions.find((s) => s.id === 's:lead').handoffCodes, ['lead-1']);
  const laid = layoutG5(entry, { ...G5, city: true, plan: true, circuit: true });
  const leadAt = laid.sessions.get('s:lead');
  const otherAt = laid.sessions.get('s:other');
  const childAt = laid.sessions.get('s:child');
  assert.ok(Math.hypot(childAt.x - leadAt.x, childAt.z - leadAt.z) < Math.hypot(childAt.x - otherAt.x, childAt.z - otherAt.z));
});
