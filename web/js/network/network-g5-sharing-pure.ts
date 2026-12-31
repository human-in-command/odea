import { angularDiff, circularMeanAngle, g5PointAngle, g5ThreadAngle } from './network-g5-angles-pure.ts';
import { makeRoomForBite } from './network-g5-glide-pure.ts';
import { G5, cmp, columnHead } from './network-g5-measures-pure.ts';
import type { Glide, Island, IslandPlace, PlacedThread, Rim, Session } from './network-g5-measures-pure.ts';
import type { Ground } from './network-circuit-places-pure.ts';
import { apart } from './network-places-pure.ts';
import { freeBite, heldAngles, heldBite, heldBy, rimOf } from './network-g5-rim-pure.ts';
import type { Bite } from './network-g5-rim-pure.ts';
import { layoutB2Perimeter, lentByTeam, lentPlaces, lentPlan, normKey } from './network-g5-perimeter-pure.ts';
import type { B2, Quarter, Satellite } from './network-g5-perimeter-pure.ts';
import type { Model } from './network-g5-window-pure.ts';

export type Measures = typeof G5;
export type PlacedSession = Session & { x?: number; z?: number };
type At = { x: number; z: number };
export interface DisplayIsland { island: Island; x: number; z: number; R: number; ghost: boolean; aside?: boolean; home?: At; goal?: At & { R: number }; u?: At; lent?: PlacedSession[] }
export type Settled = Map<string, { home: At; lent: NonNullable<Ground['lent']> }>;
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

const LENT_ROUNDS = 400, LENT_PASSES = 8, ASIDE_SLACK = 8;

type Arrival = { islands: Map<string, IslandPlace> | undefined; grows: number };
type Straddler = { target: DisplayIsland; goal: At & { R: number }; list: PlacedSession[]; counts: [number, number]; q: Quarter; held: Ground['lent'] };

function straddlers(m: Model, displayByRepo: Map<string, DisplayIsland>, quarterById: Map<number | null, Quarter>, end: Arrival): Straddler[] {
  return [...m.lentShares.keys()].sort().flatMap((repo) => {
    const target = displayByRepo.get(repo), teams = m.lentTeams.get(repo) as Array<number | null>, q = quarterById.get(teams[0]);
    if (!target || target.ghost || !q) return [];
    const list = (m.lentSessions as PlacedSession[]).filter((s) => s.repo === repo), held = m.r.seats?.get(repo)?.lent;
    return [{ target, goal: end.islands?.get(repo) ?? target.island, list, counts: [target.island.m.length, teams.length],
      q: { ...q, rIn: q.rIn + end.grows }, held: heldBy(held, q) ? held : undefined }];
  });
}

function firstBites(there: Straddler[], gap: number) {
  const { q } = there[0];
  const off = new Map(there.map((s) => [s, angularDiff(Math.atan2(s.target.z, s.target.x), q.aMid)]));
  const sorted = [...there].sort((a, b) => (off.get(a) as number) - (off.get(b) as number) || cmp(a.target.island.repo, b.target.island.repo));
  const halves = sorted.map(({ goal, counts }) => {
    const { R, center } = lentPlan(goal, q, ...counts);
    return Math.asin(Math.min(1, (R + gap / 2) / Math.hypot(center.x, center.z)));
  });
  let at = q.aMid - halves.reduce((sum, h) => sum + h, 0);
  return sorted.map((s, i): [Straddler, Bite] => {
    at += 2 * halves[i];
    return [s, lentPlan(s.goal, { rIn: q.rIn, aMid: at - halves[i] }, ...s.counts)];
  });
}

function bitesOf(m: Model, all: Straddler[]): Array<[Straddler, Bite]> {
  const gap = m.r.islandGap;
  if (!all.some((s) => s.held)) return apartBites([...new Set(all.map((s) => s.q.id))].flatMap((id) => firstBites(all.filter((s) => s.q.id === id), gap)), gap);
  const bites: Array<[Straddler, Bite]> = [];
  const taken = () => bites.map(([other, bite]) => ({ ...bite.center, R: other.goal.R }));
  const stays = (s: Straddler) => s.held && heldBite(s.goal, s.held, m.lentShares.get(s.target.island.repo) as number, s.q.rIn, taken());
  const loose = all.filter((s) => {
    const bite = stays(s);
    if (bite) bites.push([s, bite]);
    return !bite;
  });
  for (const s of loose) {
    const wanted = s.held ? Math.atan2(s.goal.z, s.goal.x) : s.q.aMid;
    bites.push([s, freeBite(s.goal, s.q.rIn, wanted, s.counts, taken(), gap)]);
  }
  return bites;
}

function apartBites(bites: Array<[Straddler, Bite]>, gap: number) {
  const discs = bites.map(([s, bite]) => ({ repo: s.target.island.repo, ...bite.center, R: s.goal.R }));
  apart(discs, gap, LENT_ROUNDS);
  return bites.map(([s, bite], i): [Straddler, Bite] => {
    const dx = discs[i].x - bite.center.x, dz = discs[i].z - bite.center.z;
    const moved = (p: At) => ({ x: dx + p.x, z: dz + p.z });
    return [s, { home: moved(bite.home), center: { x: discs[i].x, z: discs[i].z }, lent: moved(bite.lent), u: bite.u }];
  });
}

// Straddling island bites into its single lent team's quarter and pushes neighbors aside.
function g5BiteLentIslands(
  m: Model,
  displayIslands: DisplayIsland[],
  quarterById: Map<number | null, Quarter>,
  posS: PosMap,
  end: Arrival,
) {
  const { r } = m, displayByRepo = new Map(displayIslands.map((d) => [d.island.repo, d]));
  const bites = bitesOf(m, straddlers(m, displayByRepo, quarterById, end));
  const biting = new Set(bites.map(([s]) => s.target));
  const settled: Settled = new Map();
  for (const [{ target, goal, list, q }, { home, center, lent, u, ring }] of bites) {
    Object.assign(target, { x: center.x, z: center.z, home, goal, u, lent: list });
    settled.set(target.island.repo, { home, lent: { team: q.id, turn: q.aMid, ring: ring ?? q.rIn, u } });
    for (const n of target.island.m) g5PlaceColumn(posS, r, n, home.x + n.lx, home.z + n.lz);
    const step = Math.min(18, (goal.R * 1.2) / Math.max(1, list.length));
    list.forEach((n, k) => {
      const off = (k - (list.length - 1) / 2) * step;
      g5PlaceColumn(posS, r, n, lent.x - u.z * off, lent.z + u.x * off);
    });
  }
  const others = displayIslands.filter((d) => !d.ghost && !biting.has(d));
  const crowded = others.some((d) => {
    const gap = r.islandGap - (d.aside ? ASIDE_SLACK : 0);
    return bites.some(([{ target }]) => Math.hypot(target.x - d.x, target.z - d.z) < target.R + d.R + gap);
  });
  for (let pass = 0; crowded && pass < LENT_PASSES; pass++) {
    for (const [{ target }] of bites) {
      for (const d of makeRoomForBite(target, others, r.islandGap)) {
        for (const n of d.island.m) g5PlaceColumn(posS, r, n, d.x + n.lx, d.z + n.lz);
      }
    }
  }
  return settled;
}

const mix = (from: number, to: number, k: number) => from + (to - from) * k;

// Only the pushes and the discs blend here: the island glides already, and its towers stay where they stood.
function g5GlideShown(glide: Glide, glided: number, displayIslands: DisplayIsland[], r: Measures, posS: PosMap) {
  for (const d of displayIslands) {
    const was = glide.from.shown?.get(d.island.repo), from = glide.from.islands.get(d.island.repo);
    if (!was || !from) continue;
    const { island } = d, home = d.home ?? { x: d.x, z: d.z }, goal = d.goal ?? island, wasHome = was.home ?? was;
    const at = { x: island.x + mix(wasHome.x - from.x, home.x - goal.x, glided), z: island.z + mix(wasHome.z - from.z, home.z - goal.z, glided) };
    const dx = at.x - home.x, dz = at.z - home.z, grown = d.goal ? island.R - d.goal.R : 0;
    for (const n of island.m) g5PlaceColumn(posS, r, n, (n.x ?? 0) + dx, (n.z ?? 0) + dz);
    for (const n of d.lent || []) g5PlaceColumn(posS, r, n, (n.x ?? 0) + dx + (d.u as At).x * grown, (n.z ?? 0) + dz + (d.u as At).z * grown);
    d.x = at.x + mix(was.x - wasHome.x, d.x - home.x, glided);
    d.z = at.z + mix(was.z - wasHome.z, d.z - home.z, glided);
    if (d.home) d.home = at;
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
  seats: Map<string, Ground>,
  circleOf: (O: Island[]) => number,
  glide: Glide | null | undefined,
  glided: number,
) {
  const { r, b2Active, extSessions, lentSessions } = m;
  const entry = m.entry;
  const displayIslands: DisplayIsland[] = O.map((island) => {
    const aside = b2Active ? seats.get(island.repo)?.aside : undefined;
    return { island, x: island.x + (aside?.x || 0), z: island.z + (aside?.z || 0), R: island.R, ghost: !!island.ghost, aside: !!aside };
  });
  for (const d of displayIslands) if (d.aside) for (const n of d.island.m) g5PlaceColumn(posS, r, n, d.x + n.lx, d.z + n.lz);

  let b2: B2 | null = null, rim: Rim | null = null, settled: Settled = new Map();
  const circleEnd = glide ? glide.to.circle : circleOf(O);
  const myCircleR = glide && Number.isFinite(glide.from.circle) && typeof glide.from.circle === 'number'
    ? glide.from.circle + (circleEnd - glide.from.circle) * glided : circleEnd;
  const satByName: Map<string, Satellite> = new Map();
  const satById: Map<string, Satellite> = new Map();
  const quarterById: Map<number | null, Quarter> = new Map();
  if (b2Active) {
    const faced = heldAngles(g5PerimeterTargets(m, islandByRepo), r.rim, entry.sharing);

    b2 = layoutB2Perimeter(myCircleR, entry.sharing, extSessions, { ...faced, r });
    rim = rimOf(b2, entry.sharing, faced);
    for (const q of b2.quarters) quarterById.set(q.id, q);
    for (const sat of b2.satellites) {
      satByName.set(normKey(sat.name), sat);
      satById.set(sat.id, sat);
      if (sat.handle) satByName.set(normKey(sat.handle), sat);
    }

    const unmatchedExt = g5PlaceOnSatellites(extSessions, satByName, r, posS);
    g5PlaceLentSessions(lentSessions, quarterById, r, posS, unmatchedExt);
    settled = g5BiteLentIslands(m, displayIslands, quarterById, posS, { islands: glide?.to.islands, grows: circleEnd - myCircleR });
    if (glide) g5GlideShown(glide, glided, displayIslands, r, posS);
    g5PlaceUnmatched(unmatchedExt, b2, r, posS);
  }
  return { b2, satByName, satById, quarterById, myCircleR, displayIslands, rim, settled };
}
