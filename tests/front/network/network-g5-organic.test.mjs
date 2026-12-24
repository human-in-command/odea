// organic growth and anchoring of islands and sessions (network-g5-pure.js).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { G5, layoutG5, columnHeight } from '../../../web/js/network/network-g5-pure.js';

function sceneActive() {
  const sessions = [];
  const threads = [];
  // Very active main repository ("nexus", 18 sessions) + 5 other repositories
  for (let i = 0; i < 18; i++) {
    const code = `nx${String(i).padStart(2, '0')}`;
    sessions.push({
      id: `s:nexus#${code}`,
      code,
      repo: 'nexus',
      working: i % 3 === 0,
      pct: 10 + (i * 4) % 70,
    });
  }
  const autres = [
    ['tactique', 4],
    ['agora', 2],
    ['web-portal', 3],
    ['assistant', 1],
    ['media-server', 2],
  ];
  for (const [repo, n] of autres) {
    for (let k = 0; k < n; k++) {
      const code = `${repo.slice(0, 3)}${k}`;
      sessions.push({
        id: `s:${repo}#${code}`,
        code,
        repo,
        working: k === 0,
        pct: 25 + k * 15,
      });
    }
  }
  threads.push(
    { id: 't:1', msgs: 20, members: ['s:nexus#nx00', 's:nexus#nx01', 's:nexus#nx02'], human: true },
    { id: 't:2', msgs: 12, members: ['s:nexus#nx03', 's:nexus#nx04'], human: false },
    { id: 't:3', msgs: 8, members: ['s:nexus#nx05', 's:nexus#nx06', 's:nexus#nx07'], human: false },
    { id: 't:4', msgs: 15, members: ['s:nexus#nx08', 's:tactique#tac0'], human: false },
    { id: 't:5', msgs: 30, members: ['s:agora#ago0'], human: true },
  );
  return { sessions, threads, humans: [{ id: 'h:emma' }] };
}

function ecartMaxXZ(avantMap, apresMap, ids) {
  let max = 0;
  for (const id of ids) {
    const a = avantMap.get(id), b = apresMap.get(id);
    assert.ok(a && b, `absent : ${id}`);
    max = Math.max(max, Math.hypot(a.x - b.x, a.z - b.z));
  }
  return max;
}

test('context % and "working" state changes move neither sessions nor islands', () => {
  const D = sceneActive();
  const d0 = layoutG5(D, { format: 16 / 9 });
  assert.ok(d0.memory, 'disposerG5 expose sa mémoire');

  // Sharp context increases (up to 98 %) and complete flip of working
  for (const s of D.sessions) {
    s.pct = Math.min(98, (s.pct || 10) + 45);
    s.working = !s.working;
  }
  const d1 = layoutG5(D, { format: 16 / 9, memory: d0.memory });

  const ids = D.sessions.map((s) => s.id);
  assert.equal(ecartMaxXZ(d0.sessions, d1.sessions, ids), 0, 'aucune colonne ne glisse au sol');
  for (const il0 of d0.islands) {
    const il1 = d1.islands.find((x) => x.repo === il0.repo);
    assert.equal(Math.hypot(il0.x - il1.x, il0.z - il1.z), 0, `île ${il0.repo} immobile`);
    assert.equal(il0.R, il1.R, `rayon de ${il0.repo} stable`);
  }
  // Column heights do follow the new context
  for (const s of D.sessions) {
    assert.equal(d1.sessions.get(s.id).h, columnHeight(s.pct));
  }
});

test('a new session arriving moves few of the others on their island', () => {
  const D = sceneActive();
  const d0 = layoutG5(D, { format: 16 / 9 });
  const existantes = D.sessions.map((s) => s.id);

  // New session in nexus, linked to internal thread t:2 (nx03, nx04)
  const neufId = 's:nexus#nx18';
  D.sessions.push({ id: neufId, code: 'nx18', repo: 'nexus', working: true, pct: 8 });
  D.threads.find((f) => f.id === 't:2').members.push(neufId);

  const d1 = layoutG5(D, { format: 16 / 9, memory: d0.memory });

  // The island may move to keep its air; on it, few of the existing sessions change place.
  const ile0 = d0.islands.find((x) => x.repo === 'nexus');
  const ile1 = d1.islands.find((x) => x.repo === 'nexus');
  const nexus = existantes.filter((k) => k.startsWith('s:nexus#'));
  const changed = nexus.filter((id) => {
    const p0 = d0.sessions.get(id), p1 = d1.sessions.get(id);
    return Math.hypot((p0.x - ile0.x) - (p1.x - ile1.x), (p0.z - ile0.z) - (p1.z - ile1.z)) > 1e-6;
  });
  assert.ok(changed.length < nexus.length * 0.3, `an arrival moves ${changed.length} of ${nexus.length}`);

  // The new session is indeed on the nexus island, without overlapping any other column, and close to nx03/nx04
  const pn = d1.sessions.get(neufId);
  assert.ok(Math.hypot(pn.x - ile1.x, pn.z - ile1.z) < ile1.R, 'nouvelle session dans le disque de nexus');
  for (const id of existantes.filter((k) => k.startsWith('s:nexus#'))) {
    const p = d1.sessions.get(id);
    assert.ok(Math.hypot(pn.x - p.x, pn.z - p.z) >= G5.columnRadius * 2 + 12, `pas de collision avec ${id}`);
  }
});

test('on a cross-tool handoff (handoffs), the new session inherits the exact slot of the old one', () => {
  const D = sceneActive();
  const d0 = layoutG5(D, { format: 16 / 9 });
  const anciennePos = d0.sessions.get('s:assistant#ass0');

  // ass0 (zcode) gives way to nilub (gemini), which carries handoffs: ['ass0']
  D.sessions = D.sessions.filter((s) => s.id !== 's:assistant#ass0');
  D.sessions.push({
    id: 's:assistant-gemini#nilub',
    code: 'nilub',
    handoffs: ['ass0'],
    repo: 'assistant',
    working: true,
    pct: 5,
  });

  const d1 = layoutG5(D, { format: 16 / 9, memory: d0.memory });
  const nouvellePos = d1.sessions.get('s:assistant-gemini#nilub');
  assert.ok(Math.hypot(nouvellePos.x - anciennePos.x, nouvellePos.z - anciennePos.z) < 1e-9,
    `héritage exact de la place : ${JSON.stringify(nouvellePos)} vs ${JSON.stringify(anciennePos)}`);
});

test('opening a new internal or cross-island thread uproots neither sessions nor islands', () => {
  const D = sceneActive();
  const d0 = layoutG5(D, { format: 16 / 9 });
  const ids = D.sessions.map((s) => s.id);

  // New distant internal thread + new inter-island bridge nexus <-> web-portal
  D.threads.push(
    { id: 't:neuf-interne', msgs: 3, members: ['s:nexus#nx01', 's:nexus#nx15'], human: false },
    { id: 't:neuf-pont', msgs: 4, members: ['s:nexus#nx12', 's:web-portal#web1'], human: false },
  );

  const d1 = layoutG5(D, { format: 16 / 9, memory: d0.memory });
  assert.equal(ecartMaxXZ(d0.sessions, d1.sessions, ids), 0, 'aucune session déplacée par un nouveau fil');
  for (const il0 of d0.islands) {
    const il1 = d1.islands.find((x) => x.repo === il0.repo);
    assert.equal(Math.hypot(il0.x - il1.x, il0.z - il1.z), 0, `île ${il0.repo} non déracinée`);
  }
  assert.equal(d1.threads.get('t:neuf-pont').y, d1.floors.across, 'le pont flotte à l’étage inter-dépôts');
});
