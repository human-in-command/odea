// @ts-check
/*
 * Odea v2 — network-g5-layout-pure.js: the G5 layout itself: `layoutG5`, the orchestration that places the islands, the columns, the threads and the guests from the normalized window. It reads every other G5 module; nothing reads it back: layer 5.
 *
 * Pure logic: neither DOM nor network.
 */

import { circularMeanAngle, g5PointAngle, g5ThreadAngle, resolveCompassSlots } from './network-g5-angles-pure.js';
import { GLIDE, applyGlide, makeRoomForBite, membership, placesOf, planGlide, shrinkIsland, tightenRing } from './network-g5-glide-pure.js';
import { arrange, arrangeIsland, arrangeSessionsOrganic, g5CircleOf, g5SessionPositions, insertOrganicIsland, refineIslands, seenRank, separateIslandCollisions, setGuests, setOwnThreads } from './network-g5-islands-pure.js';
import { packAround } from './network-g5-around-pure.js';
import { G5, cmp, columnHead, extentOf, floorHeights, islandHeight, islandOrder, threadFloor } from './network-g5-measures-pure.js';
import { layoutB2Perimeter, lentByTeam, lentPlaces, lentPlan, normKey } from './network-g5-perimeter-pure.js';
import { g5Perimeter } from './network-g5-sharing-pure.js';
import { g5Model } from './network-g5-window-pure.js';

/**
 * The G5 layout.
 *  input: { sessions: [{ id, repo, travaille, pct, isMine?, ownerName? }], fils: [{ id, msgs,
 *  membres: [session id], humain: bool, shared?: bool, teamId?: number }], humains: [{ id,
 *  invite?, teammate?, peerName? }], sharing?: { teams, standalonePeers, organization } }
 *  returns: { sessions: Map(id -> {x, y, z, h}), fils: Map(id -> {x, y, z, r}), humains:
 *  Map(id -> {x, y, z}), iles: [{repo, x, z, R, n, travail}], regle: {x, z, hmax, socle},
 *  etage, etages: {humain, depot, entre}, b2?: { myCircleR, rIn, rOut, orgR, satR, quarters,
 *  satellites, organization } }
 *  (`etage`: the bottom floor)
 *  With a `memoire` and a clock (`settings.now`, in ms) what changes glides (see `GLIDE`): the
 *  result then says `gliding` (lay out again soon) and `tightens` (sessions just left, the
 *  scene closes up), and an emptied island is listed with `n: 0` and its `fade`.
 */
/**
 * Organic mode: the islands of the previous run stay anchored. A known island keeps its place
 * and radius, an emptied one fades where it was, new ones are inserted where the threads pull
 * them, and what changes glides from where things were to where they now go.
 */
function g5AnchoredLayout(m, circleOf) {
  const { r, mem, byRepository, sharing, threads, lentShares, now } = m;
  const humains = m.entry.humains || [];
  let O, glide = null, glided = 1, tightens = false;   // tightens: sessions just left
  const knownIslands = [], newIslands = [];
  for (const [repo, m2] of byRepository) {
    const islandMemory = mem.iles.get(repo);
    const island = { repo, m: m2, x: islandMemory ? islandMemory.x : 0, z: islandMemory ? islandMemory.z : 0,
      R: islandMemory ? islandMemory.R : r.rayonMin, pas: islandMemory ? islandMemory.pas : 0,
      travail: m2.filter((n) => n.travaille).length };
    if (islandMemory) knownIslands.push(island);
    else {
      m2.sort((a, b) => (b.r - a.r) || cmp(a.id, b.id));
      arrange(island, r);
      newIslands.push(island);
    }
  }
  if (now !== null) {
    // an emptied island fades where it was
    for (const [repo, islandMemory] of mem.iles) {
      if (byRepository.has(repo)) continue;
      knownIslands.push({ repo, m: [], x: islandMemory.x, z: islandMemory.z, R: islandMemory.R,
        pas: islandMemory.pas, travail: 0, ghost: true, fade: islandMemory.fade ?? 1 });
    }
  }
  // who lost a session: a handoff, whose heir takes the place, loses none
  const lost = new Set();
  let changed = newIslands.length > 0;
  for (const island of knownIslands) {
    const was = mem.iles.get(island.repo).ids;
    if (was === membership(island)) continue;
    changed = true;
    const here = new Set(island.m.map((n) => n.id));
    const heirs = island.m.filter((n) => !mem.sessions.has(n.id)
      && (n.relais || []).some((code) => (mem.parCode && mem.parCode.get(code) || {}).repo === island.repo)).length;
    if (was.split(' ').filter((id) => id && !here.has(id)).length > heirs) lost.add(island.repo);
  }
  glide = now !== null ? mem.glide || null : null;
  if (r.tighten && now !== null) changed = true;   // a layer changed: the crown may close up
  if (glide && changed) {
    // someone arrives or leaves meanwhile: a new glide, from where things are
    for (const repo of glide.lost || []) lost.add(repo);
    glide = null;
  }
  const closing = now !== null && (lost.size > 0 || !!r.tighten);
  const placed = [...knownIslands];
  newIslands.sort((a, b) => b.m.length - a.m.length || cmp(a.repo, b.repo));
  for (const island of newIslands) {
    insertOrganicIsland(island, placed, sharing, r, lentShares);
    placed.push(island);
  }
  O = placed;
  const standing = O.filter((island) => !island.ghost);
  const islandOf = new Map(O.map((island) => [island.repo, island]));
  for (const island of knownIslands) {
    if (glide || island.ghost) continue;
    const islandMemory = mem.iles.get(island.repo);
    arrangeSessionsOrganic(island, islandMemory, mem, threads, islandOf, r);
    // with a clock, a disc only shrinks by losing a session
    if (now !== null) island.R = Math.max(island.R, islandMemory.R);
  }
  if (glide) {
    for (const island of knownIslands) {
      for (const n of island.m) { const p = mem.sessions.get(n.id); n.lx = p.lx; n.lz = p.lz; }
    }
  }
  for (const island of newIslands) {
    const fs = threads.filter((f) => f.ps.some((p) => p.repo === island.repo));
    arrangeIsland(island, fs, (f) => {
      const a = f.ps.filter((p) => p.repo !== island.repo && islandOf.has(p.repo)).map((p) => seenRank(island, islandOf.get(p.repo).x));
      if (f.humain) a.push(seenRank(island, 0));
      return a;
    });
  }
  if (newIslands.some((island) => island.m.length >= 2)) {
    refineIslands(standing, threads, humains.filter((x) => !x.invite && !x.teammate), r, new Set(newIslands));
  }
  if (!glide) {
    if (now !== null) for (const island of standing) if (lost.has(island.repo)) shrinkIsland(island, r);
    separateIslandCollisions(standing, r);
    if (closing) {
      for (const island of standing) island.H = islandHeight(island, r);
      tightenRing(standing, r, lentShares);
    }
    tightens = closing;
    if (now !== null && changed) {
      for (const island of O) if (island.ghost) island.fade = 0;
      const to = { ...placesOf(O), circle: circleOf(O) };
      glide = planGlide({ islands: mem.iles, sessions: mem.sessions, circle: mem.circle, shown: mem.shown }, to, now,
        lentShares.size > 0);   // what a straddling island pushes aside is only known once shown
      if (glide) glide.lost = lost;
    }
  }
  if (glide) {
    glided = applyGlide(O, glide, now, r.glideMs ?? GLIDE.ms);
    if (glided >= 1) { O = standing; glide = null; }
  } else if (now !== null) O = standing;
  return { O, glide, glided, tightens };
}

/**
 * Cold mode: no memory yet (or an empty one). The islands are arranged from scratch — the
 * working sessions first — packed in a crown around the human, each one turning its threads
 * towards the human and the islands drawn on their side.
 */
function g5ColdLayout(m) {
  const { r, byRepository, sharing, threads, lentShares } = m;
  const humains = m.entry.humains || [];
  const owners = humains.filter((x) => !x.invite && !x.teammate);
  const islands = [];
  for (const [repo, ms] of byRepository) {
    // the order that breaks arrangement ties: working, then largest context, then id
    ms.sort((a, b) => (b.travaille - a.travaille) || (b.r - a.r) || cmp(a.id, b.id));
    const island = { repo, m: ms, x: 0, z: 0, R: r.rayonMin, travail: ms.filter((n) => n.travaille).length };
    arrange(island, r);
    islands.push(island);
  }
  const O = islandOrder(islands, sharing);
  // the crown around the human (the disc, its islands in an order); it does not depend on which session takes which place:
  // once islands are placed, each arranges itself, its threads towards the human and other
  // islands drawn on their side
  packAround(O, threads, owners, r, lentShares, sharing, r.around ?? 'best');
  const islandOf = new Map(O.map((island) => [island.repo, island]));
  for (const island of O) {
    const fs = threads.filter((f) => f.ps.some((p) => p.repo === island.repo));
    arrangeIsland(island, fs, (f) => {
      const a = f.ps.filter((p) => p.repo !== island.repo).map((p) => seenRank(island, islandOf.get(p.repo).x));
      if (f.humain) a.push(seenRank(island, 0)   /* the humans, side by side around x = 0 */);
      return a;
    });
  }
  refineIslands(O, threads, owners, r);   // without the guests
  return O;
}

/**
 * The thread floor: each thread's radius from its message count, its place at the barycenter
 * of its sessions — perched on the bridge ring when it is shared — then three hundred rounds
 * of pairwise separation, and the floor it lands on. A thread proper to one island stays above
 * that island: the separation never pushes it past the island's edge.
 */
function g5ThreadPlacement(m, b2, satByName, quarterById, displayIslands) {
  const { r, threads, ownOnes } = m;
  // the thread floor
  const nmax = Math.max(1, ...threads.map((f) => f.msgs));
  for (const f of threads) f.r = 3.2 + 7 * Math.sqrt(f.msgs / nmax);
  for (const fs of ownOnes.values()) setOwnThreads(fs, r);
  const floors = floorHeights(r);
  for (const f of threads) {
    if (b2 && f.shared) {
      // Shared thread diamond perched between my circle and the teammate's satellite circle.
      const sats = [];
      const seenSat = new Set();
      for (const p of f.extPs) {
        const sat = satByName.get(normKey(p.ownerName));
        if (sat && !seenSat.has(sat)) { seenSat.add(sat); sats.push(sat); }
      }
      if (!sats.length && f.teamId != null) {
        for (const sat of b2.satellites) {
          if (sat.teamId === f.teamId) sats.push(sat);
        }
      }
      let ang = 0;
      if (sats.length) {
        const sx = sats.reduce((acc, s) => acc + s.x, 0) / sats.length;
        const sz = sats.reduce((acc, s) => acc + s.z, 0) / sats.length;
        ang = Math.atan2(sz, sx);
      } else if (f.teamId != null && quarterById.has(f.teamId)) {
        ang = quarterById.get(f.teamId).aMid;
      }
      const bridgeR = b2.myCircleR + 12;
      f.x = Math.cos(ang) * bridgeR;
      f.z = Math.sin(ang) * bridgeR;
      continue;
    }
    if (new Set(f.mine.map((p) => p.repo)).size === 1) continue;   // proper: already placed
    if (f.mine.length) {
      f.x = f.mine.reduce((a, p) => a + p.x, 0) / f.mine.length;
      f.z = f.mine.reduce((a, p) => a + p.z, 0) / f.mine.length;
    } else {
      // a thread without session (the human alone): near them
      f.x = 0; f.z = 24;
    }
  }
  const above = new Map(displayIslands.filter((d) => !d.ghost).map((d) => [d.island.repo, d]));
  const staying = threads.filter((f) => !(b2 && f.shared) && f.mine.length && new Set(f.mine.map((p) => p.repo)).size === 1
    && above.has(f.mine[0].repo));
  for (let k = 0; k < 300; k++) {
    for (let i = 0; i < threads.length; i++) for (let j = i + 1; j < threads.length; j++) {
      const a = threads[i], b = threads[j];
      let dx = b.x - a.x, dz = b.z - a.z, d = Math.hypot(dx, dz);
      if (d < 1e-6) {
        // Spread coincident threads tangentially if perched on the B2 bridge ring, else in x.
        if (b2 && a.shared && b.shared) {
          const ang = Math.atan2(a.z, a.x);
          dx = -Math.sin(ang) * 0.01; dz = Math.cos(ang) * 0.01; d = 0.01;
        } else {
          dx = 0.01; dz = 0; d = 0.01;
        }
      }
      const min = a.r + b.r + r.ecartFils;
      if (d < min) { const q = (min - d) / 2 / d; a.x -= dx * q; a.z -= dz * q; b.x += dx * q; b.z += dz * q; }
    }
    for (const f of staying) {
      const home = above.get(f.mine[0].repo), ox = f.x - home.x, oz = f.z - home.z, od = Math.hypot(ox, oz);
      if (od > home.R) { f.x = home.x + ox / od * home.R; f.z = home.z + oz / od * home.R; }
    }
  }
  const posFrom = new Map(threads.map((f) => [f.id, {
    x: f.x,
    y: b2 && f.shared ? floors.entre : floors[threadFloor(f.humain, new Set(f.mine.map((p) => p.repo)).size)],
    z: f.z,
    r: f.r,
  }]));
  return { posFrom, floors };
}

/**
 * The humans and the guests of the window: the human at the center of the crown (several:
 * side by side), each teammate at the center of their satellite circle, and the guests on a
 * ring — outside the organization ring when there is one, at the edge of the islands
 * otherwise, in the direction of their threads. The human center is independent of the
 * thread floor (it only writes `posH`, which the floor never reads), so it runs here with
 * the guests, after the threads.
 */
function g5Guests(m, b2, satByName, satById, myCircleR, posFrom, islandByRepo) {
  const { r, threads } = m;
  const entry = m.entry;
  // the human, at the center of the crown, under the thread floor (several: side by side)
  const hums = entry.humains || [];
  const posH = new Map();
  // gateway guests, at the same level (placed lower, once threads are placed: on a ring, in
  // the direction of their threads).
  const truthy = hums.filter((x) => !x.invite && !x.teammate);
  const guests = hums.filter((x) => x.invite && !x.teammate);
  const peers = hums.filter((x) => x.teammate);
  truthy.forEach((x, i) => posH.set(x.id, { x: (i - (truthy.length - 1) / 2) * 40, y: r.hautHumain, z: 0 }));
  if (b2) {
    // Each teammate / cross-team peer sits at the center of their own satellite circle,
    // at the same elevation as the main human node (even without agents or machines).
    for (const p of peers) {
      const sat = satById.get(p.id) || satByName.get(normKey(p.peerName)) || satByName.get(normKey(p.id.replace(/^h:/, '')));
      if (sat) posH.set(p.id, { x: sat.x, y: r.hautHumain, z: sat.z });
    }
  }

  if (b2 && (b2.quarters.length || b2.satellites.length)) {
    // External guests sit strictly OUTSIDE the outer organization dotted ring, oriented at
    // the circular barycenter of the repos/threads they participate in, with clean minimum
    // angular separation so multiple guests on the same repo never overlap.
    const guestR = b2.orgR + r.margeInvites;
    const guestMinSep = Math.max(0.26, 2 * Math.asin(Math.min(0.5, 64 / guestR)));
    const threadById = new Map(threads.map((f) => [f.id, f]));
    const guestSlots = guests.map((g) => {
      const angs = [];
      for (const tid of g.fils || []) {
        const f = threadById.get(tid);
        const la = g5ThreadAngle(f, islandByRepo);
        if (Number.isFinite(la)) {
          angs.push(la);
          continue;
        }
        const p = posFrom.get(tid);
        if (p && Math.hypot(p.x, p.z) > 1e-3) {
          angs.push(Math.atan2(p.z, p.x));
        }
      }
      return {
        id: g.id,
        span: 0,
        target: circularMeanAngle(angs),
      };
    });
    const resolvedGuests = resolveCompassSlots(guestSlots, guestMinSep, 0.58);
    for (const rg of resolvedGuests) {
      posH.set(rg.id, { x: Math.cos(rg.center) * guestR, y: r.hautHumain, z: Math.sin(rg.center) * guestR });
    }
  } else {
    // No team ring shown: guests sit at the edge of the islands, where the team quarters would
    // begin, in the direction of their threads. No further: the camera frames them, and the
    // view must stay readable from afar.
    // The direction comes from the sessions, not from the threads: those shift with their
    // size, so with each message. Sorted: the order of the read does not move anyone.
    const guestR = myCircleR + r.margeInvites;
    const guestMinSep = Math.max(0.26, 2 * Math.asin(Math.min(0.5, 64 / guestR)));
    const threadById = new Map(threads.map((f) => [f.id, f]));
    const guestSlots = [...guests].sort((a, b) => cmp(a.id, b.id)).map((g) => {
      const angs = [];
      for (const tid of g.fils || []) {
        const f = threadById.get(tid);
        if (!f) continue;
        // a thread without session is in front of the human
        const a = f.ps.length ? g5ThreadAngle(f, islandByRepo) : Math.PI / 2;
        if (Number.isFinite(a)) angs.push(a);
      }
      return { id: g.id, span: 0, target: circularMeanAngle(angs) };
    });
    for (const rg of resolveCompassSlots(guestSlots, guestMinSep, 0.58)) {
      posH.set(rg.id, { x: Math.cos(rg.center) * guestR, y: r.hautHumain, z: Math.sin(rg.center) * guestR });
    }
    // Without sharing, teammates gravitate near their threads.
    if (!b2) setGuests(peers, posFrom, posH, truthy.length, r);
  }
  return posH;
}

/**
 * The memoire the next run anchors to: where each island stood, where each session sat, the
 * glide in flight, the circle drawn, and the last place of each code (five hundred at most).
 */
function g5Memory(m, O, glide, myCircleR, displayIslands) {
  const { r, mem, sessions } = m;
  const byCode = new Map(mem && mem.parCode ? mem.parCode : []);
  for (const n of sessions) {
    if (n.code) byCode.set(n.code, { repo: n.repo, lx: n.lx, lz: n.lz });
  }
  while (byCode.size > 500) byCode.delete(byCode.keys().next().value);
  const memory = {
    format: r.format || 16 / 9,
    iles: new Map(O.map((island) => [island.repo, { x: island.x, z: island.z, R: island.R, pas: island.pas,
      ids: membership(island), fade: island.fade ?? 1 }])),
    glide, circle: myCircleR, shown: new Map(displayIslands.map((d) => [d.island.repo, { x: d.x, z: d.z }])),
    sessions: new Map(sessions.map((n) => [n.id, { repo: n.repo, lx: n.lx, lz: n.lz }])),
    parCode: byCode,
  };
  return memory;
}

export function layoutG5Once(entry, settings = G5) {
  const m = g5Model(entry, settings);
  const { r, mem, sessions, threads, lentShares } = m;
  let O, glide = null, glided = 1, tightens = false;   // tightens: sessions just left
  if (mem && mem.iles.size > 0) {
    ({ O, glide, glided, tightens } = g5AnchoredLayout(m, (islands) => g5CircleOf(islands, lentShares, r)));
  } else {
    O = g5ColdLayout(m);
  }
  const posS = g5SessionPositions(O, r);
  const islandByRepo = new Map(O.map((island) => [island.repo, island]));

  const { b2, satByName, satById, quarterById, myCircleR, displayIslands } =
    g5Perimeter(m, O, posS, islandByRepo, (islands) => g5CircleOf(islands, lentShares, r), glide, glided);

  const { posFrom, floors } = g5ThreadPlacement(m, b2, satByName, quarterById, displayIslands);
  const posH = g5Guests(m, b2, satByName, satById, myCircleR, posFrom, islandByRepo);

  // the ruler, left of the first rank
  const xs = O.map((island) => island.x - island.R), zs = sessions.map((n) => n.z);
  const rule = {
    x: (b2 ? -b2.orgR - 24 : (xs.length ? Math.min(...xs) : 0) - 14),
    z: zs.length ? (Math.min(...zs) + Math.max(...zs)) / 2 : 0,
    hmax: r.hauteurMax, socle: r.socle,
  };
  const memory = g5Memory(m, O, glide, myCircleR, displayIslands);
  return {
    sessions: posS, fils: posFrom, humains: posH, regle: rule, etage: r.etage, etages: floors, memoire: memory,
    iles: displayIslands.map(({ island, x, z }) => ({ repo: island.repo, x, z, R: island.R, n: island.m.length, travail: island.travail,
      membres: island.m.map((n) => n.id), ...(island.ghost ? { fade: island.fade } : {}) })),
    gliding: !!glide, tightens,
    ...(b2 ? { b2 } : {}),
  };
}
