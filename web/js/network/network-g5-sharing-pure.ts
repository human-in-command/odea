import { angularDiff, circularMeanAngle, g5PointAngle, g5ThreadAngle } from './network-g5-angles-pure.ts';
import { makeRoomForBite } from './network-g5-glide-pure.ts';
import { G5, cmp, columnHead } from './network-g5-measures-pure.ts';
import type { Glide, Island, PlacedThread, Session, Settings } from './network-g5-measures-pure.ts';
import { apart } from './network-places-pure.js';
import { layoutB2Perimeter, lentByTeam, lentPlaces, lentPlan, normKey } from './network-g5-perimeter-pure.ts';
import type { B2, Quarter, Satellite } from './network-g5-perimeter-pure.ts';
import type { Model } from './network-g5-window-pure.ts';

export type Measures = typeof G5;
export type PlacedSession = Session & { x?: number; z?: number };
export interface DisplayIsland { island: Island; x: number; z: number; R: number; ghost: boolean }
export type PosMap = Map<string, { x: number; y: number; z: number; h: number }>;

// Shared threads and lent agents pull team quarters with equal weight per source.
function g5PerimeterTargets(m: Model, islandByRepo: Map<string, Island>) {
  const { lentTeams, lentShares, lentSessions, entry } = m;
  const threads = m.threads as PlacedThread[];
  const teammatePeersByThread: Map<string, string[]> = new Map();
  for (const h of entry.humans || []) {
    if (!h || !h.teammate || !Array.isArray(h.threads)) continue;
    const pk = normKey(h.peerName || (h.id ? String(h.id).replace(/^h:/, '') : ''));
    if (!pk) continue;
    for (const tid of h.threads) {
      if (!teammatePeersByThread.has(tid)) teammatePeersByThread.set(tid, []);
      (teammatePeersByThread.get(tid) as string[]).push(pk);
    }
  }
  const peerToTeamId: Map<string, number> = new Map();
  for (const team of (entry.sharing && entry.sharing.teams) || []) {
    if (!team) continue;
    for (const p of team.peers || []) {
      if (p && p.name) peerToTeamId.set(normKey(p.name), team.id);
      if (p && p.handle) peerToTeamId.set(normKey(p.handle), team.id);
    }
  }
  const peerRawAngles: Map<string, Array<number | null>> = new Map();
  const teamRawAngles: Map<number | null, Array<number | null>> = new Map();
  const pushMapAngle = <K>(map: Map<K, Array<number | null>>, key: K, ang: number | null) => {
    if (!map.has(key)) map.set(key, []);
    (map.get(key) as Array<number | null>).push(ang);
  };
  for (const f of threads) {
    const ang = g5ThreadAngle(f, islandByRepo);
    if (!Number.isFinite(ang)) continue;
    const threadPeers: Set<string> = new Set();
    for (const p of f.extPs || []) {
      const pk = normKey(p && p.ownerName);
      if (pk) threadPeers.add(pk);
    }
    for (const pk of teammatePeersByThread.get(f.id) || []) {
      threadPeers.add(pk);
    }
    for (const pk of threadPeers) pushMapAngle(peerRawAngles, pk, ang);

    const threadTeams: Set<number> = new Set();
    if (f.teamId != null) threadTeams.add(f.teamId);
    for (const pk of threadPeers) {
      const tid = peerToTeamId.get(pk);
      if (tid !== undefined) threadTeams.add(tid);
    }
    for (const tid of threadTeams) pushMapAngle(teamRawAngles, tid, ang);
  }
  const lentVotes: Map<number | null, Map<string, number>> = new Map();
  for (const ls of lentSessions) {
    const il = islandByRepo.get(ls.repo);
    const ang = il ? g5PointAngle({ x: il.x, z: il.z, repo: ls.repo }, islandByRepo) : null;
    if (typeof ang !== 'number' || !Number.isFinite(ang)) continue;
    if (!lentVotes.has(ls.lentTeam)) lentVotes.set(ls.lentTeam, new Map());
    (lentVotes.get(ls.lentTeam) as Map<string, number>).set(ls.repo, ang);
  }
  for (const [tid, byRepo] of lentVotes) {
    const base = (teamRawAngles.get(tid) || []).length || byRepo.size;
    for (const ang of byRepo.values()) {
      for (let i = 0; i < Math.max(1, Math.round(base / byRepo.size)); i++) pushMapAngle(teamRawAngles, tid, ang);
    }
  }
  const peerAngles: Map<string, number> = new Map();
  for (const [pk, list] of peerRawAngles) {
    const mean = circularMeanAngle(list);
    if (typeof mean === 'number' && Number.isFinite(mean)) peerAngles.set(pk, mean);
  }
  const teamAngles: Map<number | null, number> = new Map();
  // Straddling islands override team quarter orientation to face their own island.
  const straddling: Map<number | null, number[]> = new Map();
  for (const repo of [...lentShares.keys()].sort()) {
    const il = islandByRepo.get(repo);
    const ang = il ? g5PointAngle({ x: il.x, z: il.z, repo }, islandByRepo) : null;
    const team = lentTeams.get(repo);
    if (!team || typeof ang !== 'number' || !Number.isFinite(ang)) continue;
    const list = straddling.get(team[0]);
    if (list) list.push(ang); else straddling.set(team[0], [ang]);
  }
  for (const [tid, list] of straddling) teamRawAngles.set(tid, list);
  for (const [tid, list] of teamRawAngles) {
    const mean = circularMeanAngle(list);
    if (typeof mean === 'number' && Number.isFinite(mean)) teamAngles.set(tid, mean);
  }
  return { teamAngles, peerAngles };
}

function g5PlaceOnSatellites(
  extSessions: PlacedSession[],
  satByName: Map<string, Satellite>,
  r: Measures,
  posS: PosMap,
): PlacedSession[] {
  const extBySat: Map<Satellite, PlacedSession[]> = new Map();
  const unmatchedExt: PlacedSession[] = [];
  for (const s of extSessions) {
    const sat = satByName.get(normKey(s.ownerName));
    if (sat) {
      if (!extBySat.has(sat)) extBySat.set(sat, []);
      (extBySat.get(sat) as PlacedSession[]).push(s);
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

function g5PlaceLentSessions(
  lentSessions: PlacedSession[],
  quarterById: Map<number | null, Quarter>,
  r: Measures,
  posS: PosMap,
  unmatchedExt: PlacedSession[],
) {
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

function g5PlaceColumn(posS: PosMap, r: Measures, n: PlacedSession, x: number, z: number) {
  n.x = x; n.z = z;
  const t = columnHead(n.pct, r);
  posS.set(n.id, { x, y: t.y, z, h: t.h });
}

const LENT_ROUNDS = 400, LENT_PASSES = 8;

function lentBites(
  lentByRepo: Map<string, PlacedSession[]>,
  displayByRepo: Map<string, DisplayIsland>,
  quarterById: Map<number | null, Quarter>,
  r: Settings,
) {
  const byQuarter: Map<Quarter, { target: DisplayIsland; list: PlacedSession[]; off: number }[]> = new Map();
  for (const [repo, list] of [...lentByRepo].sort((a, b) => cmp(a[0], b[0]))) {
    const target = displayByRepo.get(repo);
    const teamIds = new Set(list.map((s) => s.lentTeam));
    const q = teamIds.size === 1 ? quarterById.get([...teamIds][0]) : null;
    if (!target || target.ghost || !q || !target.island.m.length) continue;
    const off = angularDiff(Math.atan2(target.z, target.x), q.aMid);
    const there = byQuarter.get(q);
    if (there) there.push({ target, list, off }); else byQuarter.set(q, [{ target, list, off }]);
  }
  return [...byQuarter].flatMap(([q, there]) => {
    there.sort((a, b) => a.off - b.off || cmp(a.target.island.repo, b.target.island.repo));
    const plans = there.map(({ target, list }) => lentPlan(target.island, q, target.island.m.length, list.length));
    const halves = plans.map((p) => Math.asin(Math.min(1, (p.R + r.islandGap / 2) / Math.hypot(p.center.x, p.center.z))));
    let at = q.aMid - (r.circuit ? halves.reduce((sum, h) => sum + h, 0) : 0);
    return there.map(({ target, list }, i) => {
      if (!r.circuit) return { target, list, plan: plans[i] };
      at += 2 * halves[i];
      return { target, list, plan: lentPlan(target.island, { rIn: q.rIn, aMid: at - halves[i] }, target.island.m.length, list.length) };
    });
  });
}

// Straddling island bites into its single lent team's quarter and pushes neighbors aside.
function g5BiteLentIslands(
  lentSessions: PlacedSession[],
  displayIslands: DisplayIsland[],
  displayByRepo: Map<string, DisplayIsland>,
  quarterById: Map<number | null, Quarter>,
  r: Settings,
  posS: PosMap,
): Map<string, PlacedSession[]> {
  const lentByRepo: Map<string, PlacedSession[]> = new Map();
  for (const s of lentSessions) {
    if (s.x === undefined) continue;
    if (!lentByRepo.has(s.repo)) lentByRepo.set(s.repo, []);
    (lentByRepo.get(s.repo) as PlacedSession[]).push(s);
  }
  const bites = lentBites(lentByRepo, displayByRepo, quarterById, r);
  const biting = new Set(bites.map((b) => b.target));
  for (const { target, plan } of bites) { target.x = plan.center.x; target.z = plan.center.z; }
  if (r.circuit) apart(bites.map((b) => b.target) as unknown as Parameters<typeof apart>[0], r.islandGap, LENT_ROUNDS);
  for (const { target, list, plan } of bites) {
    const island = target.island, scale = r.circuit ? 1 : plan.home.scale;
    const dx = target.x - plan.center.x, dz = target.z - plan.center.z;
    for (const n of island.m) g5PlaceColumn(posS, r, n, dx + plan.home.x + n.lx * scale, dz + plan.home.z + n.lz * scale);
    const step = Math.min(18, (plan.R * 1.2) / Math.max(1, list.length));
    list.forEach((n, i) => {
      const off = (i - (list.length - 1) / 2) * step;
      g5PlaceColumn(posS, r, n, dx + plan.lent.x + plan.t.x * off, dz + plan.lent.z + plan.t.z * off);
    });
  }
  for (let pass = 0; pass < (r.circuit ? LENT_PASSES : 1); pass++) {
    for (const { target } of bites) {
      const others = displayIslands.filter((d) => d !== target && !d.ghost && !(r.circuit && biting.has(d)));
      for (const d of makeRoomForBite(target, others, r.islandGap)) {
        for (const n of d.island.m) g5PlaceColumn(posS, r, n, d.x + n.lx, d.z + n.lz);
      }
    }
  }
  return lentByRepo;
}

function g5GlideShown(
  glide: Glide | null | undefined,
  glided: number,
  displayIslands: DisplayIsland[],
  lentByRepo: Map<string, PlacedSession[]>,
  r: Measures,
  posS: PosMap,
) {
  if (glide && glide.from.shown) {
    for (const d of displayIslands) {
      const was = glide.from.shown.get(d.island.repo);
      if (!was) continue;
      const dx = (was.x - d.x) * (1 - glided), dz = (was.z - d.z) * (1 - glided);
      d.x += dx; d.z += dz;
      for (const n of [...d.island.m, ...(lentByRepo.get(d.island.repo) || [])]) {
        g5PlaceColumn(posS, r, n, (n.x ?? 0) + dx, (n.z ?? 0) + dz);
      }
    }
  }
}

function g5PlaceUnmatched(unmatchedExt: PlacedSession[], b2: B2, r: Measures, posS: PosMap) {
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

// Mutates display island copies only so memory.islands stays anchored across refreshes.
export function g5Perimeter(
  m: Model,
  O: Island[],
  posS: PosMap,
  islandByRepo: Map<string, Island>,
  circleOf: (O: Island[]) => number,
  glide: Glide | null | undefined,
  glided: number,
) {
  const { r, b2Active, extSessions, lentSessions } = m;
  const entry = m.entry;
  const displayIslands: DisplayIsland[] = O.map((island) => ({ island, x: island.x, z: island.z, R: island.R, ghost: !!island.ghost }));
  const displayByRepo = new Map(displayIslands.map((d) => [d.island.repo, d]));

  let b2: B2 | null = null;
  const circleEnd = glide ? glide.to.circle : circleOf(O);
  const myCircleR = glide && Number.isFinite(glide.from.circle) && typeof glide.from.circle === 'number'
    ? glide.from.circle + (circleEnd - glide.from.circle) * glided : circleEnd;
  const satByName: Map<string, Satellite> = new Map();
  const satById: Map<string, Satellite> = new Map();
  const quarterById: Map<number | null, Quarter> = new Map();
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
