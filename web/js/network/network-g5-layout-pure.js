// @ts-check

import { placeGrounds, planCity } from './network-city-plan-pure.js';
import { estimateProjectRadius, externalAnchorsOf, holdSeats, layoutProjectRadial } from './network-circuit-layout-pure.js';
import { placeCircuitMacro } from './network-circuit-macro-pure.js';
import { CIRCUIT_HUMAN } from './network-circuit-tracks-pure.js';
import { seatCity } from './network-city-places-pure.js';
import { circularMeanAngle, g5PointAngle, g5ThreadAngle, resolveCompassSlots } from './network-g5-angles-pure.js';
import { GLIDE, applyGlide, membership, placesOf, planGlide } from './network-g5-glide-pure.js';
import { g5CircleOf, g5SessionPositions, setGuests } from './network-g5-islands-pure.js';
import { G5, cmp, extentOf, floorHeights, straddle, threadFloor } from './network-g5-measures-pure.js';
import { normKey, lentTeamOf } from './network-g5-perimeter-pure.js';
import { g5Perimeter } from './network-g5-sharing-pure.js';
import { g5Model } from './network-g5-window-pure.js';
import { apart, placeProjects, seatProject } from './network-places-pure.js';

/**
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
  const kept = r.seats?.get(repo);
  return /** @type {ReturnType<typeof seatIn>} */ (r.plan ? planCity(members, r, kept) : r.city ? seatCity(members, r, kept) : seatProject(members, r));
}

/** @param {Model} m @returns {{repoOf: Map<string, string>, humans: Set<string>, nets: {id: string, ends: string[]}[]}} */
function circuitTies(m) {
  const humans = (m.entry.humans || []).filter((h) => !h.invite && !h.teammate).map((h) => h.id);
  return { repoOf: new Map(m.sessions.map((n) => [n.id, n.repo])), humans: new Set(humans), nets: m.r.nets || [] };
}

/** @param {ReturnType<typeof circuitTies>} ties */
function projectTies({ repoOf, humans, nets }) {
  /** @type {Map<string, {a: string, b: string, w: number}>} */ const edges = new Map();
  /** @type {Map<string, number>} */ const close = new Map();
  for (const net of nets) {
    const repos = [...new Set(net.ends.flatMap((e) => repoOf.get(e) ?? []))].sort();
    for (const [i, a] of repos.entries()) {
      if (net.ends.some((e) => humans.has(e))) close.set(a, (close.get(a) || 0) + 1);
      for (const b of repos.slice(i + 1)) {
        const edge = edges.get(`${a} ${b}`) || { a, b, w: 0 };
        edge.w++;
        edges.set(`${a} ${b}`, edge);
      }
    }
  }
  return { edges: [...edges.values()], close };
}

/**
 * @param {Model} m
 * @param {Map<string, number>} radii @param {ReturnType<typeof projectTies>} ties
 */
function circuitCenters(m, radii, { edges, close }) {
  const { r, lentShares } = m, projects = [...radii].map(([repo, R]) => ({ repo, R: R * lentGrowth(m, repo) }));
  const placed = placeByTeam(m, projects, { edges, close });
  const crown = extentOf(projects.filter((p) => !lentShares.has(p.repo))
    .map((p) => ({ .../** @type {{x: number, z: number}} */ (placed.get(p.repo)), R: p.R })));
  return new Map(projects.map(({ repo, R }) => {
    const at = /** @type {{x: number, z: number}} */ (placed.get(repo)), share = lentShares.get(repo);
    if (share === undefined) return [repo, { x: at.x, z: at.z }];
    const far = Math.max(0, straddle(crown, R, share, r)), angle = Math.atan2(at.z, at.x);
    return [repo, { x: Math.cos(angle) * far, z: Math.sin(angle) * far }];
  }));
}

/** @param {Model} m @param {{repo: string, R: number}[]} projects @param {ReturnType<typeof projectTies>} ties */
function placeByTeam(m, projects, { edges, close }) {
  /** @type {Map<number|null, string>} */ const leads = new Map();
  /** @type {Map<string, string>} */ const leadOf = new Map();
  /** @type {Map<string, number>} */ const radii = new Map();
  /** @type {Map<string, number>} */ const weights = new Map();
  for (const { repo, R } of [...projects].sort((a, b) => cmp(a.repo, b.repo))) {
    const team = m.lentShares.has(repo) ? /** @type {Array<number|null>} */ (m.lentTeams.get(repo))[0] : undefined;
    const lead = team === undefined ? repo : leads.get(team) ?? repo;
    if (team !== undefined) leads.set(team, lead);
    leadOf.set(repo, lead);
    radii.set(lead, (radii.get(lead) ?? 0) + R);
    weights.set(lead, (weights.get(lead) ?? 0) + (close.get(repo) ?? 0));
  }
  const tied = edges.map((e) => ({ ...e, a: leadOf.get(e.a) ?? e.a, b: leadOf.get(e.b) ?? e.b }));
  const placed = placeCircuitMacro([...radii].map(([repo, R]) => ({ repo, R })), tied, weights, { air: PLAN_AIR });
  return new Map([...leadOf].map(([repo, lead]) => [repo, /** @type {{x: number, z: number}} */ (placed.get(lead))]));
}

/** @param {Model} m @param {string} repo */
const lentGrowth = (m, repo) => 1 / (1 - (m.lentShares.get(repo) ?? 0));

/** @param {Model} m @param {Map<string, {x: number, z: number}>} centers @param {ReturnType<typeof circuitTies>} ties */
function circuitLayouts(m, centers, { repoOf, humans, nets }) {
  return new Map([...m.byRepository].map(([repo, members]) => {
    const center = /** @type {{x: number, z: number}} */ (centers.get(repo));
    const own = new Set(members.map((n) => n.id));
    const anchors = externalAnchorsOf(center, own, nets, (end) => (humans.has(end) ? { x: 0, z: 0 } : centers.get(repoOf.get(end) || '')));
    const search = !recorded(m, repo);
    return [repo, layoutProjectRadial(members, nets, anchors, { portal: { x: -center.x, z: -center.z }, search })];
  }));
}

/** @param {Model} m @param {string} repo whether a replay reads this project off its record */
const recorded = (m, repo) => !!(m.r.replay && m.r.seats?.get(repo)?.seats.size);

/** @param {Model} m */
function circuitPlan(m) {
  const ties = circuitTies(m);
  const key = JSON.stringify([m.sessions.map((n) => [n.id, n.repo, n.chain, n.code, n.handoffCodes, n.launcher]),
    ties.nets.map((n) => [n.id, n.ends]), [...ties.humans], [...m.lentShares], [...m.byRepository.keys()].filter((repo) => recorded(m, repo))]);
  const known = plans.get(key);
  if (known) return known;
  const between = projectTies(ties);
  const sizes = new Map([...m.byRepository].map(([repo, members]) => [repo,
    recorded(m, repo) ? /** @type {Ground} */ (m.r.seats?.get(repo)).size / lentGrowth(m, repo) : estimateProjectRadius(members, ties.nets)]));
  const laid = circuitLayouts(m, circuitCenters(m, sizes, between), ties);
  // #2717: the grounds are placed from the radii laid out, so no two discs overlap.
  const radii = new Map([...laid].map(([repo, l]) => [repo, l.R || /** @type {number} */ (sizes.get(repo))]));
  const made = { laid, centers: circuitCenters(m, radii, between) };
  if (plans.size >= PLANS_KEPT) plans.delete(/** @type {string} */ (plans.keys().next().value));
  plans.set(key, made);
  return made;
}

// #2717: the layout is pure, so the same structure is not searched twice.
/** @type {Map<string, {laid: ReturnType<typeof circuitLayouts>, centers: ReturnType<typeof circuitCenters>}>} */
const plans = new Map();

/**
 * @param {Settings} r @param {string} repo @param {Session[]} members
 * @param {ReturnType<typeof circuitLayouts> extends Map<string, infer L> ? L : never} laid @param {{x: number, z: number}} center
 * @param {boolean} lent @param {number} growth
 */
function circuitGround(r, repo, members, laid, center, lent, growth) {
  const kept = r.seats?.get(repo), at = (!lent && kept?.at) || center;
  const radius = (/** @type {string} */ id) => /** @type {number} */ (laid.radii.get(id));
  const held = kept?.seats.size ? holdSeats(members, kept.seats, laid.seats, radius, !!r.replay) : null;
  /** @type {Ground['seats']} */ const seats = new Map();
  const put = (/** @type {string} */ name, /** @type {{x: number, z: number}} */ p) => seats.set(name, { x: p.x, z: p.z, team: name, tree: name });
  for (const [name, p] of held?.others || []) put(name, p);
  /** @type {Map<string, {x: number, z: number}>} */ const aim = new Map();
  const off = held?.center || { x: 0, z: 0 };
  const seated = members.map((n) => {
    const name = n.chain || n.id, target = /** @type {{x: number, z: number}} */ (laid.seats.get(n.id));
    const spot = held?.spots.get(n.id) || target;
    put(name, spot);
    aim.set(name, target);
    // #2717: the glide memory reads the places off the sessions of the model.
    return Object.assign(n, { lx: spot.x - off.x, lz: spot.z - off.z, x: 0, z: 0, rank: (held || laid).ranks.get(n.id), head: (held || laid).headId === n.id });
  });
  const R = (held ? held.R : laid.R) * growth;
  /** @type {Island} */
  const island = { repo, m: seated, R, x: at.x + off.x, z: at.z + off.z, working: seated.filter((n) => n.working).length };
  return { island, off, ground: /** @type {Ground} */ ({ size: R, seats, at: { x: at.x, z: at.z },
    ...(!r.replay && { aim: { x: center.x, z: center.z, R: laid.R * growth, seats: aim } }) }) };
}

/** @param {Model} m */
function circuitTargets(m) {
  const { r, byRepository, lentShares } = m, { laid, centers } = circuitPlan(m);
  /** @type {Map<string, Ground>} */ const seats = new Map(r.seats);
  /** @type {Map<string, {x: number, z: number}>} */ const offs = new Map();
  const O = [...byRepository].sort((a, b) => cmp(a[0], b[0])).map(([repo, members]) => {
    const made = circuitGround(r, repo, members, /** @type {Parameters<typeof circuitGround>[3]} */ (laid.get(repo)),
      /** @type {{x: number, z: number}} */ (centers.get(repo)), lentShares.has(repo), lentGrowth(m, repo));
    seats.set(repo, made.ground);
    offs.set(repo, made.off);
    return made.island;
  });
  holdSpots(O, seats, lentShares, offs);
  return { O, seats };
}

/**
 * Unseen sessions still take seats so every view assigns identical repository placements.
 * @param {Model} m @param {EntrySession[]} unseen
 */
function g5Targets(m, unseen) {
  const { r, byRepository, lentShares } = m;
  if (r.circuit && r.plan) return circuitTargets(m);
  /** @type {Island[]} */
  const O = [];
  /** @type {Map<string, Ground>} */
  const seats = new Map(r.seats);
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
  // City plan places every ground itself except those lent to a team.
  if (!r.plan || lentShares.size) placeProjects(O, r.city ? { ...r, islandGap: r.plan ? PLAN_AIR : CITY_AIR } : r, lentShares);
  if (r.city) {
    if (r.plan) placeGrounds(O.filter((i) => !lentShares.has(i.repo)), PLAN_AIR, groundsHeld(seats));
    else frontRow(O, sizes, lentShares);
    holdSpots(O, seats, lentShares);
  }
  return { O: O.filter((i) => i.m.length), seats };
}

// Keep grounds anchored while the page is open; push apart only if clearance is lost.
function holdSpots(/** @type {Island[]} */ O, /** @type {Map<string, Ground>} */ seats,
  /** @type {Map<string, number>} */ lentShares, /** @type {Map<string, {x: number, z: number}>} */ offs = new Map()) {
  const home = O.filter((i) => !lentShares.has(i.repo));
  let held = false;
  for (const i of home) {
    const at = seats.get(i.repo)?.at;
    if (at) { i.x = at.x + (offs.get(i.repo)?.x || 0); i.z = at.z + (offs.get(i.repo)?.z || 0); held = true; }
  }
  if (held) apart(/** @type {{repo: string, R: number, x: number, z: number}[]} */ (home), HELD_AIR, HELD_ROUNDS);
  for (const i of home) {
    const ground = seats.get(i.repo);
    if (ground) seats.set(i.repo, { ...ground, at: { x: i.x - (offs.get(i.repo)?.x || 0), z: i.z - (offs.get(i.repo)?.z || 0) } });
  }
}

function groundsHeld(/** @type {Map<string, Ground>} */ seats) {
  return new Map([...seats].flatMap(([repo, g]) => (g.at ? [/** @type {const} */ ([repo, g.at])] : [])));
}

// Small projects line up in front of large grounds so their names stay separate.
function frontRow(/** @type {Island[]} */ O, /** @type {Map<string, number>} */ sizes,
  /** @type {Map<string, number>} */ lentShares) {
  const home = O.filter((i) => !lentShares.has(i.repo)), size = (/** @type {Island} */ i) => sizes.get(i.repo) || 0;
  const small = home.filter((i) => size(i) <= ROW_MOST), large = home.filter((i) => size(i) > ROW_MOST);
  if (!small.length || !large.length) return;
  const z = Math.max(...large.map((i) => i.z + i.R)) + ROW_AHEAD;
  small.forEach((i, k) => { i.x = (k - (small.length - 1) / 2) * ROW_STEP; i.z = z; });
}

// Inter-ground clearance prevents trees and towers from overlapping neighboring grounds.
const CITY_AIR = 260;
const PLAN_AIR = 56;
const HELD_AIR = 40, HELD_ROUNDS = 400;
const PLANS_KEPT = 4;
const ROW_MOST = 3, ROW_AHEAD = 180, ROW_STEP = 330;

const sameRecords = (/** @type {Map<string, object>} */ a, /** @type {Map<string, object>} */ b) =>
  a.size === b.size && [...b].every(([k, v]) => {
    const w = a.get(k);
    return !!w && Object.keys(v).every((key) => /** @type {Record<string, unknown>} */ (w)[key]
      === /** @type {Record<string, unknown>} */ (v)[key]);
  });

/**
 * Emptied islands fade out in place; memory only seeds animation start, never final layout.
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
      to, now, false);
    const seats = O.reduce((a, i) => a + i.m.length, 0);
    const before = [...mem.islands.values()].reduce((a, i) => a + (i.ids ? i.ids.split(' ').length : 0), 0);
    tightens = !!glide && (before > seats || !!r.tighten);
  }
  if (!glide) return { O, glide: null, glided: 1, tightens };
  const glided = applyGlide(all, glide, now, r.glideMs ?? GLIDE.ms);
  return glided >= 1 ? { O, glide: null, glided, tightens } : { O: all, glide, glided, tightens };
}

/**
 * Shared threads perch on the bridge ring; co-located threads fan out side by side.
 * @param {Model} m @param {Perimeter['b2']} b2 @param {Perimeter['satByName']} satByName
 * @param {Perimeter['quarterById']} quarterById
 */
function g5ThreadPlacement(m, b2, satByName, quarterById) {
  const { r } = m;
  const threads = /** @type {PlacedThread[]} */ (m.threads);
  const nmax = Math.max(1, ...threads.map((f) => f.msgs));
  for (const f of threads) f.r = 3.2 + 7 * Math.sqrt(f.msgs / nmax);
  const floors = floorHeights(r);
  /** @type {Map<string, {ux: number, uz: number, fs: PlacedThread[]}>} */
  const spots = new Map();
  for (const f of threads) {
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
      f.x = 0; f.z = 24;
    }
    const key = `${f.x.toFixed(3)}|${f.z.toFixed(3)}`;
    if (!spots.has(key)) spots.set(key, { ux, uz, fs: [] });
    /** @type {{fs: PlacedThread[]}} */ (spots.get(key)).fs.push(f);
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
 * @param {PlacedThread[]} fs @param {number} ux @param {number} uz @param {Measures} r
 */
function lineUp(fs, ux, uz, r) {
  if (fs.length < 2) return;
  let at = 0;
  const along = fs.map((f, i) => { at += i ? fs[i - 1].r + f.r + r.threadGap : 0; return at; });
  fs.forEach((f, i) => { f.x += ux * (along[i] - at / 2); f.z += uz * (along[i] - at / 2); });
}

/**
 * Runs after thread placement; teammates sit on satellite centers and guests on an outer ring.
 * @param {Model} m @param {Perimeter['b2']} b2 @param {Perimeter['satByName']} satByName
 * @param {Perimeter['satById']} satById @param {number} myCircleR @param {ThreadPlaces} posFrom
 * @param {Map<string, Island>} islandByRepo
 */
function g5Guests(m, b2, satByName, satById, myCircleR, posFrom, islandByRepo) {
  const { r } = m;
  const humanY = r.circuit ? CIRCUIT_HUMAN : r.humanHeight;
  const threads = /** @type {PlacedThread[]} */ (m.threads);
  const entry = m.entry;
  const hums = entry.humans || [];
  const posH = new Map();
  const truthy = hums.filter((x) => !x.invite && !x.teammate);
  const guests = hums.filter((x) => x.invite && !x.teammate);
  const peers = hums.filter((x) => x.teammate);
  truthy.forEach((x, i) => posH.set(x.id, { x: (i - (truthy.length - 1) / 2) * 40, y: humanY, z: 0 }));
  if (b2) {
    for (const p of peers) {
      const sat = satById.get(p.id) || satByName.get(normKey(p.peerName)) || satByName.get(normKey(p.id.replace(/^h:/, '')));
      if (sat) posH.set(p.id, { x: sat.x, y: humanY, z: sat.z });
    }
  }

  if (b2 && (b2.quarters.length || b2.satellites.length)) {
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
      posH.set(rg.id, { x: Math.cos(rg.center) * guestR, y: humanY, z: Math.sin(rg.center) * guestR });
    }
  } else {
    // Derive angles from sessions rather than threads (which shift per message) and sort for stability.
    const guestR = myCircleR + r.guestMargin;
    const guestMinSep = Math.max(0.26, 2 * Math.asin(Math.min(0.5, 64 / guestR)));
    const threadById = new Map(threads.map((f) => [f.id, f]));
    const guestSlots = [...guests].sort((a, b) => cmp(a.id, b.id)).map((g) => {
      /** @type {Array<number|null>} */
      const angs = [];
      for (const tid of g.threads || []) {
        const f = threadById.get(tid);
        if (!f) continue;
        const a = f.ps.length ? g5ThreadAngle(f, islandByRepo) : Math.PI / 2;
        if (Number.isFinite(a)) angs.push(a);
      }
      return { id: g.id, span: 0, target: circularMeanAngle(angs) };
    });
    for (const rg of resolveCompassSlots(guestSlots, guestMinSep, 0.58)) {
      posH.set(rg.id, { x: Math.cos(rg.center) * guestR, y: humanY, z: Math.sin(rg.center) * guestR });
    }
    if (!b2) setGuests(peers, posFrom, posH, truthy.length, { ...r, humanHeight: humanY });
  }
  return posH;
}

/**
 * @param {Model} m @param {Island[]} O @param {Glide|null} glide @param {number} myCircleR
 * @param {Perimeter['displayIslands']} displayIslands
 */
function g5Memory(m, O, glide, myCircleR, displayIslands) {
  return {
    islands: new Map(O.map((island) => [island.repo, { x: island.x, z: island.z, R: island.R,
      ids: membership(island), fade: island.fade ?? 1 }])),
    glide, circle: myCircleR, shown: new Map(displayIslands.map((d) => [d.island.repo, { x: d.x, z: d.z }])),
    sessions: new Map(/** @type {SeatedSession[]} */ (m.sessions).map((n) => [n.id, { repo: n.repo, lx: n.lx, lz: n.lz }])),
  };
}

/** @param {import('./network-g5-measures-pure.js').Entry} entry @param {Partial<Settings>} [settings] */
export function layoutG5(entry, settings = G5) {
  const m = g5Model(entry, settings);
  const { r, threads, lentShares } = m;
  const sessions = /** @type {SeatedSession[]} */ (m.sessions);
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
