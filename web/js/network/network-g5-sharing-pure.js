// @ts-check
/*
 * Odea v2 — network-g5-sharing-pure.js: the perimeter placement of a sharing: the angles the quarters face, the sessions of others on their satellite circle, the lent agents in their quarter, the bite of a straddling island and its glide. It reads the measures, the angles, the glide and the perimeter: layer 5, read by `layoutG5`.
 *
 * Pure logic: neither DOM nor network.
 */

import { circularMeanAngle, g5PointAngle, g5ThreadAngle } from './network-g5-angles-pure.js';
import { makeRoomForBite } from './network-g5-glide-pure.js';
import { G5, cmp, columnHead } from './network-g5-measures-pure.js';
import { layoutB2Perimeter, lentByTeam, lentPlaces, lentPlan, normKey } from './network-g5-perimeter-pure.js';

/**
 * @typedef {typeof G5} Measures
 * @typedef {import('./network-g5-measures-pure.js').Island} Island
 * @typedef {import('./network-g5-measures-pure.js').Session} Session
 * @typedef {import('./network-g5-measures-pure.js').SeatedSession} SeatedSession
 * @typedef {import('./network-g5-measures-pure.js').PlacedThread} PlacedThread
 * @typedef {import('./network-g5-measures-pure.js').Glide} Glide
 * @typedef {import('./network-g5-window-pure.js').Model} Model
 * @typedef {import('./network-g5-perimeter-pure.js').B2} B2
 * @typedef {import('./network-g5-perimeter-pure.js').Quarter} Quarter
 * @typedef {import('./network-g5-perimeter-pure.js').Satellite} Satellite
 * A session the perimeter places: the placement itself writes where it stands.
 * @typedef {Session & {x?: number, z?: number}} PlacedSession
 * A display copy of an island: what a bite or a push aside moves, so the memory stays anchored
 * across refreshes.
 * @typedef {{island: Island, x: number, z: number, R: number, ghost: boolean}} DisplayIsland
 * @typedef {Map<string, {x: number, y: number, z: number, h: number}>} PosMap
 */

/**
 * The circular barycenter of each team's and each peer's shared threads (and lent agents): where their quarter faces.
 * @param {Model} m
 * @param {Map<string, Island>} islandByRepo
 */
function g5PerimeterTargets(m, islandByRepo) {
  const { lentTeams, lentShares, lentSessions, entry } = m;
  // seated and placed already: `g5SessionPositions` ran before, and it writes `x`, `z`
  const threads = /** @type {PlacedThread[]} */ (m.threads);
  // Compute circular barycenter target angles for each peer and team from shared threads.
  /** @type {Map<string, string[]>} */
  const teammatePeersByThread = new Map();
  for (const h of entry.humans || []) {
    if (!h || !h.teammate || !Array.isArray(h.threads)) continue;
    const pk = normKey(h.peerName || (h.id ? String(h.id).replace(/^h:/, '') : ''));
    if (!pk) continue;
    for (const tid of h.threads) {
      if (!teammatePeersByThread.has(tid)) teammatePeersByThread.set(tid, []);
      /** @type {string[]} */ (teammatePeersByThread.get(tid)).push(pk);
    }
  }
  /** @type {Map<string, number>} */
  const peerToTeamId = new Map();
  for (const team of (entry.sharing && entry.sharing.teams) || []) {
    if (!team) continue;
    for (const p of team.peers || []) {
      if (p && p.name) peerToTeamId.set(normKey(p.name), team.id);
      if (p && p.handle) peerToTeamId.set(normKey(p.handle), team.id);
    }
  }
  /** @type {Map<string, Array<number|null>>} */
  const peerRawAngles = new Map();
  /** @type {Map<number|null, Array<number|null>>} */
  const teamRawAngles = new Map();
  /** @template K @param {Map<K, Array<number|null>>} map @param {K} key @param {number|null} ang */
  const pushMapAngle = (map, key, ang) => {
    if (!map.has(key)) map.set(key, []);
    /** @type {Array<number|null>} */ (map.get(key)).push(ang);
  };
  for (const f of threads) {
    const ang = g5ThreadAngle(f, islandByRepo);
    if (!Number.isFinite(ang)) continue;
    const threadPeers = new Set();
    for (const p of f.extPs || []) {
      const pk = normKey(p && p.ownerName);
      if (pk) threadPeers.add(pk);
    }
    for (const pk of teammatePeersByThread.get(f.id) || []) {
      threadPeers.add(pk);
    }
    for (const pk of threadPeers) pushMapAngle(peerRawAngles, pk, ang);

    /** @type {Set<number>} */
    const threadTeams = new Set();
    if (f.teamId != null) threadTeams.add(f.teamId);
    for (const pk of threadPeers) {
      const tid = peerToTeamId.get(pk);
      if (tid !== undefined) threadTeams.add(tid);
    }
    for (const tid of threadTeams) pushMapAngle(teamRawAngles, tid, ang);
  }
  // a repository with an agent lent to a team pulls that team's quarter towards its island,
  // with as many votes as the team's shared threads together (the two sources weigh the same)
  /** @type {Map<number|null, Map<string, number>>} */
  const lentVotes = new Map();
  for (const ls of lentSessions) {
    const il = islandByRepo.get(ls.repo);
    const ang = il ? g5PointAngle({ x: il.x, z: il.z, repo: ls.repo }, islandByRepo) : null;
    if (typeof ang !== 'number' || !Number.isFinite(ang)) continue;
    if (!lentVotes.has(ls.lentTeam)) lentVotes.set(ls.lentTeam, new Map());
    /** @type {Map<string, number>} */ (lentVotes.get(ls.lentTeam)).set(ls.repo, ang);
  }
  for (const [tid, byRepo] of lentVotes) {
    const base = (teamRawAngles.get(tid) || []).length || byRepo.size;
    for (const ang of byRepo.values()) {
      for (let i = 0; i < Math.max(1, Math.round(base / byRepo.size)); i++) pushMapAngle(teamRawAngles, tid, ang);
    }
  }
  /** @type {Map<string, number>} */
  const peerAngles = new Map();
  for (const [pk, list] of peerRawAngles) {
    const mean = circularMeanAngle(list);
    if (typeof mean === 'number' && Number.isFinite(mean)) peerAngles.set(pk, mean);
  }
  /** @type {Map<number|null, number>} */
  const teamAngles = new Map();
  // the quarter of a team faces the island that straddles it
  for (const [repo] of lentShares) {
    const il = islandByRepo.get(repo);
    const ang = il ? g5PointAngle({ x: il.x, z: il.z, repo }, islandByRepo) : null;
    const team = lentTeams.get(repo);
    if (team && typeof ang === 'number' && Number.isFinite(ang)) teamRawAngles.set(team[0], [ang]);
  }
  for (const [tid, list] of teamRawAngles) {
    const mean = circularMeanAngle(list);
    if (typeof mean === 'number' && Number.isFinite(mean)) teamAngles.set(tid, mean);
  }
  return { teamAngles, peerAngles };
}

/**
 * Places the sessions of others on their owner's satellite circle; returns those with no satellite.
 *
 * @param {PlacedSession[]} extSessions
 * @param {Map<string, Satellite>} satByName
 * @param {Measures} r
 * @param {PosMap} posS
 * @returns {PlacedSession[]}
 */
function g5PlaceOnSatellites(extSessions, satByName, r, posS) {
  // Place external sessions (is_mine === false) on their owner's satellite circle.
  /** @type {Map<Satellite, PlacedSession[]>} */
  const extBySat = new Map();
  /** @type {PlacedSession[]} */
  const unmatchedExt = [];
  for (const s of extSessions) {
    const sat = satByName.get(normKey(s.ownerName));
    if (sat) {
      if (!extBySat.has(sat)) extBySat.set(sat, []);
      /** @type {PlacedSession[]} */ (extBySat.get(sat)).push(s);
    } else {
      unmatchedExt.push(s);
    }
  }
  for (const [sat, list] of extBySat) {
    list.sort((a, b) => cmp(a.id, b.id));
    const k = list.length;
    const agentR = sat.r * 0.52;
    list.forEach((s, j) => {
      let a;
      if (k === 1) a = sat.angle + Math.PI * 0.72;
      else if (k === 2) a = sat.angle + (j === 0 ? -Math.PI * 0.5 : Math.PI * 0.5);
      else a = sat.angle + Math.PI + (j / k) * Math.PI * 2;
      s.x = sat.x + Math.cos(a) * agentR;
      s.z = sat.z + Math.sin(a) * agentR;
      const effPct = s.pct != null && Number.isFinite(s.pct) ? s.pct : 38 + (j % 3) * 4;
      const t = columnHead(effPct, r);
      posS.set(s.id, { x: s.x, y: t.y, z: s.z, h: t.h });
    });
  }
  return unmatchedExt;
}

/**
 * Places the lent agents inside their team quarter; those whose quarter is missing join `unmatchedExt`.
 *
 * @param {PlacedSession[]} lentSessions
 * @param {Map<number|null, Quarter>} quarterById
 * @param {Measures} r
 * @param {PosMap} posS
 * @param {PlacedSession[]} unmatchedExt
 */
function g5PlaceLentSessions(lentSessions, quarterById, r, posS, unmatchedExt) {
  for (const [teamId, list] of lentByTeam(lentSessions)) {
    const q = quarterById.get(teamId);
    if (!q) { unmatchedExt.push(...list); continue; }
    for (const pos of lentPlaces(q, list.length)) {
      const s = list[pos.i];
      s.x = pos.x; s.z = pos.z;
      const effPct = s.pct != null && Number.isFinite(s.pct) ? s.pct : 40 + (pos.i % 3) * 4;
      const t = columnHead(effPct, r);
      posS.set(s.id, { x: s.x, y: t.y, z: s.z, h: t.h });
    }
  }
}

/**
 * Moves one agent's column to (x, z) and records its head.
 *
 * @param {PosMap} posS
 * @param {Measures} r
 * @param {PlacedSession} n
 * @param {number} x
 * @param {number} z
 */
function g5PlaceColumn(posS, r, n, x, z) {
  n.x = x; n.z = z;
  const t = columnHead(n.pct, r);
  posS.set(n.id, { x, y: t.y, z, h: t.h });
}

/**
 * The bite of an island lending agents to ONE team, and the neighbors it pushes aside; returns the lent agents by repository.
 *
 * @param {PlacedSession[]} lentSessions
 * @param {DisplayIsland[]} displayIslands
 * @param {Map<string, DisplayIsland>} displayByRepo
 * @param {Map<number|null, Quarter>} quarterById
 * @param {Measures} r
 * @param {PosMap} posS
 * @returns {Map<string, PlacedSession[]>}
 */
function g5BiteLentIslands(lentSessions, displayIslands, displayByRepo, quarterById, r, posS) {
  // the island of a repository whose agents are lent to ONE team moves its center towards that
  // quarter (same radius), by the share of lent agents; its home agents gather on the side at
  // home, the lent ones in the quarter; the neighbors it would cover move aside
  /** @type {Map<string, PlacedSession[]>} */
  const lentByRepo = new Map();
  for (const s of lentSessions) {
    if (s.x === undefined) continue;
    if (!lentByRepo.has(s.repo)) lentByRepo.set(s.repo, []);
    /** @type {PlacedSession[]} */ (lentByRepo.get(s.repo)).push(s);
  }
  for (const [repo, list] of lentByRepo) {
    const target = displayByRepo.get(repo);
    const island = target && target.island;
    const teamIds = new Set(list.map((s) => s.lentTeam));
    const q = teamIds.size === 1 ? quarterById.get([...teamIds][0]) : null;
    if (!island || island.ghost || !q || !island.m.length) continue;
    const plan = lentPlan(island, q, island.m.length, list.length);
    target.x = plan.center.x; target.z = plan.center.z;
    for (const n of island.m) g5PlaceColumn(posS, r, n, plan.home.x + n.lx * plan.home.scale, plan.home.z + n.lz * plan.home.scale);
    const step = Math.min(18, (plan.R * 1.2) / Math.max(1, list.length));
    list.forEach((n, i) => {
      const off = (i - (list.length - 1) / 2) * step;
      g5PlaceColumn(posS, r, n, plan.lent.x + plan.t.x * off, plan.lent.z + plan.t.z * off);
    });
    const others = displayIslands.filter((d) => d !== target && !d.ghost);
    for (const d of makeRoomForBite(target, others, r.islandGap)) {
      for (const n of d.island.m) g5PlaceColumn(posS, r, n, d.x + n.lx, d.z + n.lz);
    }
  }
  return lentByRepo;
}

/**
 * What a straddling island pushes aside glides too.
 *
 * @param {Glide|null|undefined} glide
 * @param {number} glided
 * @param {DisplayIsland[]} displayIslands
 * @param {Map<string, PlacedSession[]>} lentByRepo
 * @param {Measures} r
 * @param {PosMap} posS
 */
function g5GlideShown(glide, glided, displayIslands, lentByRepo, r, posS) {
  // what a straddling island pushes aside glides too
  if (glide && glide.from.shown) {
    for (const d of displayIslands) {
      const was = glide.from.shown.get(d.island.repo);
      if (!was) continue;
      const dx = (was.x - d.x) * (1 - glided), dz = (was.z - d.z) * (1 - glided);
      d.x += dx; d.z += dz;
      // placed already (`g5SessionPositions`, the bite): `x` and `z` are always set here
      for (const n of [...d.island.m, ...(lentByRepo.get(d.island.repo) || [])]) {
        g5PlaceColumn(posS, r, n, (n.x ?? 0) + dx, (n.z ?? 0) + dz);
      }
    }
  }
}

/**
 * Places the sessions with no satellite and no quarter side by side under the perimeter.
 *
 * @param {PlacedSession[]} unmatchedExt
 * @param {B2} b2
 * @param {Measures} r
 * @param {PosMap} posS
 */
function g5PlaceUnmatched(unmatchedExt, b2, r, posS) {
  unmatchedExt.forEach((s, i) => {
    const a = Math.PI / 2 + (i - (unmatchedExt.length - 1) / 2) * 0.25;
    const orbit = b2.rIn + b2.satR;
    s.x = Math.cos(a) * orbit;
    s.z = Math.sin(a) * orbit;
    const effPct = s.pct != null && Number.isFinite(s.pct) ? s.pct : 40 + (i % 3) * 4;
    const t = columnHead(effPct, r);
    posS.set(s.id, { x: s.x, y: t.y, z: s.z, h: t.h });
  });
}

/**
 * The perimeter drawn when a sharing exists: the radius of my circle, the display copies of the
 * islands (a lent agent's bite and a pushed neighbor move only those, so the memory stays
 * anchored across refreshes), the team quarters, the satellite circles and the outer ring —
 * and on them the lent agents, the sessions of others, and what a straddling island pushes
 * aside, glide included.
 *
 * @param {Model} m
 * @param {Island[]} O
 * @param {PosMap} posS
 * @param {Map<string, Island>} islandByRepo
 * @param {(O: Island[]) => number} circleOf
 * @param {Glide|null|undefined} glide
 * @param {number} glided
 */
export function g5Perimeter(m, O, posS, islandByRepo, circleOf, glide, glided) {
  const { r, b2Active, extSessions, lentSessions } = m;
  const entry = m.entry;
  // Display positions derived from the stored base positions of O: lent-agent bites and neighbor
  // displacements mutate only these display copies so `memory.islands` stays anchored across refreshes.
  /** @type {DisplayIsland[]} */
  const displayIslands = O.map((island) => ({ island, x: island.x, z: island.z, R: island.R, ghost: !!island.ghost }));
  const displayByRepo = new Map(displayIslands.map((d) => [d.island.repo, d]));

  // Compute B2 perimeter (team quarters, satellite circles, outer org ring) when sharing is active.
  /** @type {B2|null} */
  let b2 = null;
  const circleEnd = glide ? glide.to.circle : circleOf(O);
  const myCircleR = glide && Number.isFinite(glide.from.circle) && typeof glide.from.circle === 'number'
    ? glide.from.circle + (circleEnd - glide.from.circle) * glided : circleEnd;
  /** @type {Map<string, Satellite>} */
  const satByName = new Map();
  /** @type {Map<string, Satellite>} */
  const satById = new Map();
  /** @type {Map<number|null, Quarter>} */
  const quarterById = new Map();
  if (b2Active) {
    const { teamAngles, peerAngles } = g5PerimeterTargets(m, islandByRepo);

    b2 = layoutB2Perimeter(myCircleR, entry.sharing, extSessions, { teamAngles, peerAngles, r });
    for (const q of b2.quarters) quarterById.set(q.id, q);
    for (const sat of b2.satellites) {
      satByName.set(normKey(sat.name), sat);
      satById.set(sat.id, sat);
      if (sat.handle) satByName.set(normKey(sat.handle), sat);
    }

    const unmatchedExt = g5PlaceOnSatellites(extSessions, satByName, r, posS);
    g5PlaceLentSessions(lentSessions, quarterById, r, posS, unmatchedExt);
    const lentByRepo = g5BiteLentIslands(lentSessions, displayIslands, displayByRepo, quarterById, r, posS);
    if (glide && glide.from.shown) g5GlideShown(glide, glided, displayIslands, lentByRepo, r, posS);
    g5PlaceUnmatched(unmatchedExt, b2, r, posS);
  }
  return { b2, satByName, satById, quarterById, myCircleR, displayIslands };
}
