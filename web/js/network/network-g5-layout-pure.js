// @ts-check
/*
 * Odea v2 — network-g5-layout-pure.js: the G5 layout itself: `layoutG5`, the orchestration that places the islands, the columns, the threads and the guests from the normalized window. It reads every other G5 module; nothing reads it back: layer 5.
 *
 * Pure logic: neither DOM nor network.
 */

import { placeCircuitGrounds, placeGrounds, planCity } from './network-city-plan-pure.js';
import { seatCity } from './network-city-places-pure.js';
import { circularMeanAngle, g5PointAngle, g5ThreadAngle, resolveCompassSlots } from './network-g5-angles-pure.js';
import { GLIDE, applyGlide, membership, placesOf, planGlide } from './network-g5-glide-pure.js';
import { g5CircleOf, g5SessionPositions, setGuests } from './network-g5-islands-pure.js';
import { G5, cmp, floorHeights, threadFloor } from './network-g5-measures-pure.js';
import { normKey, lentTeamOf } from './network-g5-perimeter-pure.js';
import { g5Perimeter } from './network-g5-sharing-pure.js';
import { g5Model } from './network-g5-window-pure.js';
import { apart, placeProjects, seatProject } from './network-places-pure.js';

/**
 * The G5 layout.
 *  input: { sessions: [{ id, repo, working, pct, started?, chain?, isMine?, ownerName? }], threads: [{ id, msgs,
 *  members: [session id], human: bool, shared?: bool, teamId?: number }], humans: [{ id,
 *  invite?, teammate?, peerName? }], sharing?: { teams, standalonePeers, organization } }
 *  returns: { sessions: Map(id -> {x, y, z, h}), threads: Map(id -> {x, y, z, r}), humans:
 *  Map(id -> {x, y, z}), islands: [{repo, x, z, R, n, working}], rule: {x, z, hmax, base},
 *  `seats`: what `Settings.seats` takes the next time; `islands[].groves`: the teams on each ground
 *  floor, floors: {human, repository, across}, b2?: { myCircleR, rIn, rOut, orgR, satR, quarters,
 *  satellites, organization } }
 *  (`floor`: the bottom floor)
 *  Where sessions and repositories stand depends only on those present (`network-places-pure.js`).
 *  With a `memory` and a clock (`settings.now`, in ms) what changes glides (see `GLIDE`): the
 *  result then says `gliding` (lay out again soon) and `tightens` (sessions just left, the
 *  scene closes up), and an emptied island is listed with `n: 0` and its `fade`.
 */
/**
 * The sessions of a repository on their places, as the chosen view seats them.
 * @typedef {import('./network-g5-measures-pure.js').Measures} Measures
 * @typedef {import('./network-g5-measures-pure.js').Settings} Settings
 * @typedef {import('./network-g5-measures-pure.js').Session} Session
 * @typedef {import('./network-g5-measures-pure.js').EntrySession} EntrySession
 * @typedef {import('./network-g5-measures-pure.js').SeatedSession} SeatedSession
 * @typedef {import('./network-g5-measures-pure.js').Thread} Thread
 * @typedef {import('./network-g5-measures-pure.js').PlacedThread} PlacedThread
 * @typedef {import('./network-g5-measures-pure.js').Island} Island
 * @typedef {import('./network-city-places-pure.js').Ground} Ground
 * @typedef {import('./network-g5-measures-pure.js').Glide} Glide
 * @typedef {ReturnType<typeof g5Model>} Model
 * @typedef {ReturnType<typeof g5Perimeter>} Perimeter
 * @typedef {Map<string, {x: number, y: number, z: number, r?: number}>} ThreadPlaces
 * @param {Settings} r @param {string} repo @param {Session[]} members
 * @returns {{m: SeatedSession[], R: number, usual?: number, groves?: Island['groves'], kept?: Ground}}
 */
function seatIn(r, repo, members) {
  // the seating writes `lx`, `lz` on every member; `x`, `z` follow from `g5SessionPositions`
  const kept = r.seats?.get(repo);
  return /** @type {ReturnType<typeof seatIn>} */ (r.plan ? planCity(members, r, kept) : r.city ? seatCity(members, r, kept) : seatProject(members, r));
}

/**
 * Where everything goes: each repository seats its sessions, then the repositories take their places.
 * @param {Model} m @param {EntrySession[]} unseen those of the period the view does not draw: they
 *   take their seat all the same, so that every view finds the same places
 */
function g5Targets(m, unseen) {
  const { r, byRepository, lentShares } = m;
  /** @type {Island[]} */
  const O = [];
  /** @type {Map<string, Ground>} */
  const seats = new Map(r.seats);   // an absent project keeps its seats
  const repos = new Set([...byRepository.keys(), ...(r.city && !r.plan ? unseen.map((n) => String(n.repo)) : [])]);
  /** @type {Map<string, number>} */ const sizes = new Map();
  for (const repo of repos) {
    const drawn = byRepository.get(repo) || [];
    const members = r.city && !r.plan ? [...drawn, .../** @type {Session[]} */ (unseen.filter((n) => n.repo === repo))] : drawn;
    const { m: seated, R, usual, groves, kept } = seatIn(r, repo, members);
    if (kept) seats.set(repo, { ...kept, at: r.seats?.get(repo)?.at });
    sizes.set(repo, seated.length);
    const shown = new Set(drawn.map((n) => n.id));
    const here = seated.filter((n) => shown.has(n.id));
    O.push({ repo, m: here, R, ...(usual && { usual }), x: 0, z: 0, working: here.filter((n) => n.working).length, groves });
  }
  O.sort((a, b) => cmp(a.repo, b.repo));
  // the plan of the city places every ground itself, but for those lent to a team
  if (!r.plan || lentShares.size) placeProjects(O, r.city ? { ...r, islandGap: r.plan ? PLAN_AIR : CITY_AIR } : r, lentShares);
  if (r.city) {
    if (r.plan) (r.circuit ? placeCircuitGrounds : placeGrounds)(O.filter((i) => !lentShares.has(i.repo)), PLAN_AIR, groundsHeld(seats));
    else frontRow(O, sizes, lentShares);
    holdSpots(O, seats, lentShares);
  }
  // a project with nothing to draw holds its place, unseen
  return { O: O.filter((i) => i.m.length), seats };
}

/**
 * A ground once placed stays where it is while the page is open: a newcomer finds its room, and
 * a neighbor steps aside only when the air between two is eaten up. Writes on each seat record
 * where its ground stands.
 */
function holdSpots(/** @type {Island[]} */ O, /** @type {Map<string, Ground>} */ seats,
  /** @type {Map<string, number>} */ lentShares) {
  const home = O.filter((i) => !lentShares.has(i.repo));
  let held = false;
  for (const i of home) {
    const at = seats.get(i.repo)?.at;
    if (at) { i.x = at.x; i.z = at.z; held = true; }
  }
  if (held) apart(/** @type {{repo: string, R: number, x: number, z: number}[]} */ (home), HELD_AIR, HELD_ROUNDS);
  for (const i of home) {
    const ground = seats.get(i.repo);
    if (ground) seats.set(i.repo, { ...ground, at: { x: i.x, z: i.z } });
  }
}

/** Where the grounds already placed stand. */
function groundsHeld(/** @type {Map<string, Ground>} */ seats) {
  return new Map([...seats].flatMap(([repo, g]) => (g.at ? [/** @type {const} */ ([repo, g.at])] : [])));
}

/** The smallest projects stand in a row in front of the large grounds, their names apart. */
function frontRow(/** @type {Island[]} */ O, /** @type {Map<string, number>} */ sizes,
  /** @type {Map<string, number>} */ lentShares) {
  const home = O.filter((i) => !lentShares.has(i.repo)), size = (/** @type {Island} */ i) => sizes.get(i.repo) || 0;
  const small = home.filter((i) => size(i) <= ROW_MOST), large = home.filter((i) => size(i) > ROW_MOST);
  if (!small.length || !large.length) return;
  const z = Math.max(...large.map((i) => i.z + i.R)) + ROW_AHEAD;
  small.forEach((i, k) => { i.x = (k - (small.length - 1) / 2) * ROW_STEP; i.z = z; });
}

/** In the city and the forest: the air between two projects, so that the trees of one do not climb
 * into the next. */
const CITY_AIR = 260;
/** The air between two projects of the city, whose towers are lower. */
const PLAN_AIR = 45;
/** The air two grounds already placed keep at least, and the rounds that restore it. */
const HELD_AIR = 40, HELD_ROUNDS = 400;
/** The row in front: the sessions of a project that stands there at most, how far ahead of the
 * large grounds, and from one to the next. */
const ROW_MOST = 3, ROW_AHEAD = 180, ROW_STEP = 330;

const sameRecords = (/** @type {Map<string, object>} */ a, /** @type {Map<string, object>} */ b) =>
  a.size === b.size && [...b].every(([k, v]) => {
    const w = a.get(k);
    // any record: its keys are compared one by one
    return !!w && Object.keys(v).every((key) => /** @type {Record<string, unknown>} */ (w)[key]
      === /** @type {Record<string, unknown>} */ (v)[key]);
  });

/**
 * The targets, reached by a glide from where the previous run left things; an emptied island
 * fades where it was. The memory never decides a place, only where a movement starts from.
 * @param {Model} m @param {Island[]} O @param {(islands: Island[]) => number} circleOf
 */
function g5Glided(m, O, circleOf) {
  const { r, mem, lentShares, now } = m;
  if (!mem || now === null) return { O, glide: null, glided: 1, tightens: false };
  const here = new Set(O.map((island) => island.repo));
  /** @type {Island[]} */
  const ghosts = [...mem.islands].filter(([repo]) => !here.has(repo)).map(([repo, was]) => ({
    repo, m: [], x: was.x, z: was.z, R: was.R, working: 0, ghost: true, fade: was.fade ?? 1,
  }));
  const all = [...O, ...ghosts];
  const to = { ...placesOf(all.map((i) => (i.ghost ? { ...i, fade: 0 } : i))), circle: circleOf(O) };
  let glide = mem.glide, tightens = false;
  if (!glide || !sameRecords(glide.to.islands, to.islands) || !sameRecords(glide.to.sessions, to.sessions)) {
    glide = planGlide({ islands: mem.islands, sessions: mem.sessions, circle: mem.circle, shown: mem.shown },
      to, now, lentShares.size > 0);   // what a straddling island pushes aside is only known once shown
    const seats = O.reduce((a, i) => a + i.m.length, 0);
    const before = [...mem.islands.values()].reduce((a, i) => a + (i.ids ? i.ids.split(' ').length : 0), 0);
    tightens = !!glide && (before > seats || !!r.tighten);
  }
  if (!glide) return { O, glide: null, glided: 1, tightens };
  const glided = applyGlide(all, glide, now, r.glideMs ?? GLIDE.ms);
  return glided >= 1 ? { O, glide: null, glided, tightens } : { O: all, glide, glided, tightens };
}

/**
 * The thread floor: each thread's radius from its message count, its place at the barycenter
 * of its sessions — perched on the bridge ring when it is shared — and the floor it lands on.
 * Threads that fall on the same point line up side by side; nothing else pushes them apart.
 * @param {Model} m @param {Perimeter['b2']} b2 @param {Perimeter['satByName']} satByName
 * @param {Perimeter['quarterById']} quarterById
 */
function g5ThreadPlacement(m, b2, satByName, quarterById) {
  const { r } = m;
  // this pass gives each thread `r`, `x`, `z`; its sessions were placed by the islands
  const threads = /** @type {PlacedThread[]} */ (m.threads);
  const nmax = Math.max(1, ...threads.map((f) => f.msgs));
  for (const f of threads) f.r = 3.2 + 7 * Math.sqrt(f.msgs / nmax);
  const floors = floorHeights(r);
  /** @type {Map<string, {ux: number, uz: number, fs: PlacedThread[]}>} */
  const spots = new Map();
  for (const f of threads) {
    // the direction in which threads of one spot line up
    let ux = 1, uz = 0;
    if (b2 && f.shared) {
      const ang = g5BridgeAngle(f, b2, satByName, quarterById);
      f.x = Math.cos(ang) * (b2.myCircleR + 12);
      f.z = Math.sin(ang) * (b2.myCircleR + 12);
      ux = -Math.sin(ang); uz = Math.cos(ang);
    } else if (f.mine.length) {
      f.x = f.mine.reduce((a, p) => a + p.x, 0) / f.mine.length;
      f.z = f.mine.reduce((a, p) => a + p.z, 0) / f.mine.length;
    } else {
      // a thread without session (the human alone): near them
      f.x = 0; f.z = 24;
    }
    const key = `${f.x.toFixed(3)}|${f.z.toFixed(3)}`;
    if (!spots.has(key)) spots.set(key, { ux, uz, fs: [] });
    /** @type {{fs: PlacedThread[]}} */ (spots.get(key)).fs.push(f);   // set just above
  }
  for (const { ux, uz, fs } of spots.values()) lineUp(fs, ux, uz, r);
  const posFrom = new Map(threads.map((f) => [f.id, {
    x: f.x,
    y: b2 && f.shared ? floors.across : floors[threadFloor(f.human, new Set(f.mine.map((p) => p.repo)).size)],
    z: f.z,
    r: f.r,
  }]));
  return { posFrom, floors };
}

/**
 * Where a shared thread perches: between my circle and the satellite circles of those it is shared with.
 * @param {PlacedThread} f @param {NonNullable<Perimeter['b2']>} b2
 * @param {Perimeter['satByName']} satByName @param {Perimeter['quarterById']} quarterById
 */
function g5BridgeAngle(f, b2, satByName, quarterById) {
  const sats = [...new Set(f.extPs.flatMap((p) => {
    const sat = satByName.get(normKey(p.ownerName));
    return sat ? [sat] : [];
  }))];
  if (!sats.length && f.teamId != null) sats.push(...b2.satellites.filter((sat) => sat.teamId === f.teamId));
  if (sats.length) {
    return Math.atan2(sats.reduce((a, s) => a + s.z, 0) / sats.length, sats.reduce((a, s) => a + s.x, 0) / sats.length);
  }
  const q = f.teamId != null ? quarterById.get(f.teamId) : null;
  return q ? q.aMid : 0;
}

/**
 * Spreads the threads of one spot along `(ux, uz)`, `threadGap` of air between two, around the spot.
 * @param {PlacedThread[]} fs @param {number} ux @param {number} uz @param {Measures} r
 */
function lineUp(fs, ux, uz, r) {
  if (fs.length < 2) return;
  let at = 0;
  const along = fs.map((f, i) => { at += i ? fs[i - 1].r + f.r + r.threadGap : 0; return at; });
  fs.forEach((f, i) => { f.x += ux * (along[i] - at / 2); f.z += uz * (along[i] - at / 2); });
}

/**
 * The humans and the guests of the window: the human at the center of the crown (several:
 * side by side), each teammate at the center of their satellite circle, and the guests on a
 * ring — outside the organization ring when there is one, at the edge of the islands
 * otherwise, in the direction of their threads. The human center is independent of the
 * thread floor (it only writes `posH`, which the floor never reads), so it runs here with
 * the guests, after the threads.
 * @param {Model} m @param {Perimeter['b2']} b2 @param {Perimeter['satByName']} satByName
 * @param {Perimeter['satById']} satById @param {number} myCircleR @param {ThreadPlaces} posFrom
 * @param {Map<string, Island>} islandByRepo
 */
function g5Guests(m, b2, satByName, satById, myCircleR, posFrom, islandByRepo) {
  const { r } = m;
  const threads = /** @type {PlacedThread[]} */ (m.threads);   // placed by the thread floor
  const entry = m.entry;
  // the human, at the center of the crown, under the thread floor (several: side by side)
  const hums = entry.humans || [];
  const posH = new Map();
  // gateway guests, at the same level (placed lower, once threads are placed: on a ring, in
  // the direction of their threads).
  const truthy = hums.filter((x) => !x.invite && !x.teammate);
  const guests = hums.filter((x) => x.invite && !x.teammate);
  const peers = hums.filter((x) => x.teammate);
  truthy.forEach((x, i) => posH.set(x.id, { x: (i - (truthy.length - 1) / 2) * 40, y: r.humanHeight, z: 0 }));
  if (b2) {
    // Each teammate / cross-team peer sits at the center of their own satellite circle,
    // at the same elevation as the main human node (even without agents or machines).
    for (const p of peers) {
      const sat = satById.get(p.id) || satByName.get(normKey(p.peerName)) || satByName.get(normKey(p.id.replace(/^h:/, '')));
      if (sat) posH.set(p.id, { x: sat.x, y: r.humanHeight, z: sat.z });
    }
  }

  if (b2 && (b2.quarters.length || b2.satellites.length)) {
    // External guests sit strictly OUTSIDE the outer organization dotted ring, oriented at
    // the circular barycenter of the repos/threads they participate in, with clean minimum
    // angular separation so multiple guests on the same repo never overlap.
    const guestR = b2.orgR + r.guestMargin;
    const guestMinSep = Math.max(0.26, 2 * Math.asin(Math.min(0.5, 64 / guestR)));
    const threadById = new Map(threads.map((f) => [f.id, f]));
    const guestSlots = guests.map((g) => {
      /** @type {Array<number|null>} */
      const angs = [];
      for (const tid of g.threads || []) {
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
      posH.set(rg.id, { x: Math.cos(rg.center) * guestR, y: r.humanHeight, z: Math.sin(rg.center) * guestR });
    }
  } else {
    // No team ring shown: guests sit at the edge of the islands, where the team quarters would
    // begin, in the direction of their threads. No further: the camera frames them, and the
    // view must stay readable from afar.
    // The direction comes from the sessions, not from the threads: those shift with their
    // size, so with each message. Sorted: the order of the read does not move anyone.
    const guestR = myCircleR + r.guestMargin;
    const guestMinSep = Math.max(0.26, 2 * Math.asin(Math.min(0.5, 64 / guestR)));
    const threadById = new Map(threads.map((f) => [f.id, f]));
    const guestSlots = [...guests].sort((a, b) => cmp(a.id, b.id)).map((g) => {
      /** @type {Array<number|null>} */
      const angs = [];
      for (const tid of g.threads || []) {
        const f = threadById.get(tid);
        if (!f) continue;
        // a thread without session is in front of the human
        const a = f.ps.length ? g5ThreadAngle(f, islandByRepo) : Math.PI / 2;
        if (Number.isFinite(a)) angs.push(a);
      }
      return { id: g.id, span: 0, target: circularMeanAngle(angs) };
    });
    for (const rg of resolveCompassSlots(guestSlots, guestMinSep, 0.58)) {
      posH.set(rg.id, { x: Math.cos(rg.center) * guestR, y: r.humanHeight, z: Math.sin(rg.center) * guestR });
    }
    // Without sharing, teammates gravitate near their threads.
    if (!b2) setGuests(peers, posFrom, posH, truthy.length, r);
  }
  return posH;
}

/**
 * The memory the next run glides from: where each island and session stood, the glide in
 * flight and the circle drawn.
 * @param {Model} m @param {Island[]} O @param {Glide|null} glide @param {number} myCircleR
 * @param {Perimeter['displayIslands']} displayIslands
 */
function g5Memory(m, O, glide, myCircleR, displayIslands) {
  return {
    islands: new Map(O.map((island) => [island.repo, { x: island.x, z: island.z, R: island.R,
      ids: membership(island), fade: island.fade ?? 1 }])),
    glide, circle: myCircleR, shown: new Map(displayIslands.map((d) => [d.island.repo, { x: d.x, z: d.z }])),
    // seated by `g5Targets`
    sessions: new Map(/** @type {SeatedSession[]} */ (m.sessions).map((n) => [n.id, { repo: n.repo, lx: n.lx, lz: n.lz }])),
  };
}

/** @param {import('./network-g5-measures-pure.js').Entry} entry @param {Partial<Settings>} [settings] */
export function layoutG5(entry, settings = G5) {
  const m = g5Model(entry, settings);
  const { r, threads, lentShares } = m;
  const sessions = /** @type {SeatedSession[]} */ (m.sessions);   // seated and placed below, in place
  const circleOf = (/** @type {Island[]} */ islands) => g5CircleOf(islands, lentShares, r);
  const { O: targets, seats } = g5Targets(m, (entry.unseen || []).filter((s) => !entry.sharing
    || (s.isMine !== false && lentTeamOf(s, entry.sharing, true) === null)));
  const { O, glide, glided, tightens } = g5Glided(m, targets, circleOf);
  const posS = g5SessionPositions(O, r);
  const islandByRepo = new Map(O.map((island) => [island.repo, island]));

  const { b2, satByName, satById, quarterById, myCircleR, displayIslands } =
    g5Perimeter(m, O, posS, islandByRepo, circleOf, glide, glided);

  const { posFrom, floors } = g5ThreadPlacement(m, b2, satByName, quarterById);
  const posH = g5Guests(m, b2, satByName, satById, myCircleR, posFrom, islandByRepo);

  // the ruler, left of the first rank
  const xs = O.map((island) => island.x - island.R), zs = sessions.map((n) => n.z);
  const rule = {
    x: (b2 ? -b2.orgR - 24 : (xs.length ? Math.min(...xs) : 0) - 14),
    z: zs.length ? (Math.min(...zs) + Math.max(...zs)) / 2 : 0,
    hmax: r.maxHeight, base: r.base,
  };
  const memory = g5Memory(m, O, glide, myCircleR, displayIslands);
  return {
    sessions: posS, threads: posFrom, humans: posH, rule: rule, floor: r.floor, floors: floors, memory: memory,
    islands: displayIslands.map(({ island, x, z }) => ({ repo: island.repo, x, z, R: island.R, n: island.m.length, working: island.working,
      members: island.m.map((/** @type {SeatedSession} */ n) => n.id), ...(island.groves ? { groves: island.groves } : {}), ...(island.ghost ? { fade: island.fade } : {}) })),
    gliding: !!glide, tightens, ...(r.city ? { seats } : {}),
    ...(b2 ? { b2 } : {}),
  };
}
