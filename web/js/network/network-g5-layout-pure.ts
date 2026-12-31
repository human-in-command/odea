import { placeGrounds, planCity } from './network-city-plan-pure.ts';
import { estimateProjectRadius, externalAnchorsOf, holdSeats, layoutProjectRadial } from './network-circuit-layout-pure.ts';
import { placeCircuitMacro } from './network-circuit-macro-pure.ts';
import { CIRCUIT_HUMAN } from './network-circuit-tracks-pure.ts';
import { seatCity } from './network-city-places-pure.ts';
import type { Ground } from './network-city-places-pure.ts';
import { circularMeanAngle, g5PointAngle, g5ThreadAngle, resolveCompassSlots } from './network-g5-angles-pure.ts';
import { GLIDE, applyGlide, membership, placesOf, planGlide } from './network-g5-glide-pure.ts';
import { g5CircleOf, g5SessionPositions, setGuests } from './network-g5-islands-pure.ts';
import { G5, cmp, extentOf, floorHeights, straddle, threadFloor } from './network-g5-measures-pure.ts';
import type { Entry, EntrySession, Glide, Island, Measures, PlacedThread, SeatedSession, Session, Settings } from './network-g5-measures-pure.ts';
import { normKey, lentTeamOf } from './network-g5-perimeter-pure.ts';
import { g5Perimeter } from './network-g5-sharing-pure.ts';
import { g5Model } from './network-g5-window-pure.ts';
import type { Model } from './network-g5-window-pure.ts';
import { apart, placeProjects, seatProject } from './network-places-pure.ts';

export type Perimeter = ReturnType<typeof g5Perimeter>;
export type ThreadPlaces = Map<string, { x: number; y: number; z: number; r?: number }>;

function seatIn(
  r: Settings,
  repo: string,
  members: Session[],
): { m: SeatedSession[]; R: number; usual?: number; groves?: Island['groves']; kept?: Ground } {
  const kept = r.seats?.get(repo);
  return (r.plan ? planCity(members, r, kept) : r.city ? seatCity(members, r, kept) : seatProject(members, r)) as {
    m: SeatedSession[]; R: number; usual?: number; groves?: Island['groves']; kept?: Ground;
  };
}

function circuitTies(m: Model): { repoOf: Map<string, string>; humans: Set<string>; nets: { id: string; ends: string[] }[] } {
  const humans = (m.entry.humans || []).filter((h) => !h.invite && !h.teammate).map((h) => h.id);
  return { repoOf: new Map(m.sessions.map((n) => [n.id, n.repo])), humans: new Set(humans), nets: m.r.nets || [] };
}

function projectTies({ repoOf, humans, nets }: ReturnType<typeof circuitTies>) {
  const edges: Map<string, { a: string; b: string; w: number }> = new Map();
  const close: Map<string, number> = new Map();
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

function circuitCenters(m: Model, radii: Map<string, number>, { edges, close }: ReturnType<typeof projectTies>) {
  const { r, lentShares } = m, projects = [...radii].map(([repo, R]) => ({ repo, R: R * lentGrowth(m, repo) }));
  const placed = placeByTeam(m, projects, { edges, close });
  const crown = extentOf(projects.filter((p) => !lentShares.has(p.repo))
    .map((p) => ({ ...(placed.get(p.repo) as { x: number; z: number }), R: p.R })));
  return new Map(projects.map(({ repo, R }) => {
    const at = placed.get(repo) as { x: number; z: number }, share = lentShares.get(repo);
    if (share === undefined) return [repo, { x: at.x, z: at.z }];
    const far = Math.max(0, straddle(crown, R, share, r)), angle = Math.atan2(at.z, at.x);
    return [repo, { x: Math.cos(angle) * far, z: Math.sin(angle) * far }];
  }));
}

function placeByTeam(m: Model, projects: { repo: string; R: number }[], { edges, close }: ReturnType<typeof projectTies>) {
  const leads: Map<number | null, string> = new Map();
  const leadOf: Map<string, string> = new Map();
  const radii: Map<string, number> = new Map();
  const weights: Map<string, number> = new Map();
  for (const { repo, R } of [...projects].sort((a, b) => cmp(a.repo, b.repo))) {
    const team = m.lentShares.has(repo) ? (m.lentTeams.get(repo) as Array<number | null>)[0] : undefined;
    const lead = team === undefined ? repo : leads.get(team) ?? repo;
    if (team !== undefined) leads.set(team, lead);
    leadOf.set(repo, lead);
    radii.set(lead, (radii.get(lead) ?? 0) + R);
    weights.set(lead, (weights.get(lead) ?? 0) + (close.get(repo) ?? 0));
  }
  const tied = edges.map((e) => ({ ...e, a: leadOf.get(e.a) ?? e.a, b: leadOf.get(e.b) ?? e.b }));
  const placed = placeCircuitMacro([...radii].map(([repo, R]) => ({ repo, R })), tied, weights, { air: PLAN_AIR });
  return new Map([...leadOf].map(([repo, lead]) => [repo, placed.get(lead) as { x: number; z: number }]));
}

const lentGrowth = (m: Model, repo: string) => 1 / (1 - (m.lentShares.get(repo) ?? 0));

function circuitLayouts(m: Model, centers: Map<string, { x: number; z: number }>, { repoOf, humans, nets }: ReturnType<typeof circuitTies>) {
  return new Map([...m.byRepository].map(([repo, members]) => {
    const center = centers.get(repo) as { x: number; z: number };
    const own = new Set(members.map((n) => n.id));
    const anchors = externalAnchorsOf(center, own, nets, (end) => (humans.has(end) ? { x: 0, z: 0 } : centers.get(repoOf.get(end) || '')));
    const search = !recorded(m, repo);
    return [repo, layoutProjectRadial(members, nets, anchors, { portal: { x: -center.x, z: -center.z }, search })];
  }));
}

// whether a replay reads this project off its record
const recorded = (m: Model, repo: string) => !!(m.r.replay && m.r.seats?.get(repo)?.seats.size);

export type CircuitPlan = { laid: ReturnType<typeof circuitLayouts>; centers: ReturnType<typeof circuitCenters> };

export function circuitPlanKey(m: Model) {
  const ties = circuitTies(m);
  return JSON.stringify([m.sessions.map((n) => [n.id, n.repo, n.chain, n.code, n.handoffCodes, n.launcher]),
    ties.nets.map((n) => [n.id, n.ends]), [...ties.humans], [...m.lentShares], [...m.byRepository.keys()].filter((repo) => recorded(m, repo))]);
}

// The search itself, cache-free: the worker runs it off the main thread, the main thread falls back to it.
export function searchCircuitPlan(m: Model): CircuitPlan {
  const ties = circuitTies(m);
  const between = projectTies(ties);
  const sizes = new Map([...m.byRepository].map(([repo, members]) => [repo,
    recorded(m, repo) ? (m.r.seats?.get(repo) as Ground).size / lentGrowth(m, repo) : estimateProjectRadius(members, ties.nets)]));
  const laid = circuitLayouts(m, circuitCenters(m, sizes, between), ties);
  // #2717: the grounds are placed from the radii laid out, so no two discs overlap.
  const radii = new Map([...laid].map(([repo, l]) => [repo, l.R || (sizes.get(repo) as number)]));
  return { laid, centers: circuitCenters(m, radii, between) };
}

// #2717: the layout is pure, so the same structure is not searched twice.
const plans: Map<string, CircuitPlan> = new Map();

function keepPlan(key: string, made: CircuitPlan) {
  if (plans.size >= PLANS_KEPT) plans.delete(plans.keys().next().value as string);
  plans.set(key, made);
  return made;
}

export const peekCircuitPlan = (key: string): CircuitPlan | null => plans.get(key) ?? null;

// A plan searched in the worker is cached here under its key, exactly like a local search.
export const provideCircuitPlan = (key: string, made: CircuitPlan): CircuitPlan => keepPlan(key, made);

function circuitPlan(m: Model) {
  const key = circuitPlanKey(m);
  const known = plans.get(key);
  if (known) return known;
  return keepPlan(key, searchCircuitPlan(m));
}

function circuitGround(
  r: Settings,
  repo: string,
  members: Session[],
  laid: ReturnType<typeof circuitLayouts> extends Map<string, infer L> ? L : never,
  center: { x: number; z: number },
  lent: boolean,
  growth: number,
) {
  const kept = r.seats?.get(repo), at = (!lent && kept?.at) || center;
  const radius = (id: string) => laid.radii.get(id) as number;
  const held = kept?.seats.size ? holdSeats(members, kept.seats, laid.seats, radius, !!r.replay) : null;
  const seats: Ground['seats'] = new Map();
  const put = (name: string, p: { x: number; z: number }) => seats.set(name, { x: p.x, z: p.z, team: name, tree: name });
  for (const [name, p] of held?.others || []) put(name, p);
  const aim: Map<string, { x: number; z: number }> = new Map();
  const off = held?.center || { x: 0, z: 0 };
  const seated = members.map((n) => {
    const name = n.chain || n.id, target = laid.seats.get(n.id) as { x: number; z: number };
    const spot = held?.spots.get(n.id) || target;
    put(name, spot);
    aim.set(name, target);
    // #2717: the glide memory reads the places off the sessions of the model.
    return Object.assign(n, { lx: spot.x - off.x, lz: spot.z - off.z, x: 0, z: 0, rank: (held || laid).ranks.get(n.id), head: (held || laid).headId === n.id });
  });
  const R = (held ? held.R : laid.R) * growth;
  const island: Island = { repo, m: seated, R, x: at.x + off.x, z: at.z + off.z, working: seated.filter((n) => n.working).length };
  return { island, off, ground: { size: R, seats, at: { x: at.x, z: at.z },
    ...(!r.replay && { aim: { x: center.x, z: center.z, R: laid.R * growth, seats: aim } }) } as Ground };
}

function circuitTargets(m: Model) {
  const { r, byRepository, lentShares } = m, { laid, centers } = circuitPlan(m);
  const seats: Map<string, Ground> = new Map(r.seats);
  const offs: Map<string, { x: number; z: number }> = new Map();
  const O = [...byRepository].sort((a, b) => cmp(a[0], b[0])).map(([repo, members]) => {
    const made = circuitGround(r, repo, members, laid.get(repo) as Parameters<typeof circuitGround>[3],
      centers.get(repo) as { x: number; z: number }, lentShares.has(repo), lentGrowth(m, repo));
    seats.set(repo, made.ground);
    offs.set(repo, made.off);
    return made.island;
  });
  holdSpots(O, seats, lentShares, offs);
  return { O, seats };
}

// Unseen sessions still take seats so every view assigns identical repository placements.
function g5Targets(m: Model, unseen: EntrySession[]) {
  const { r, byRepository, lentShares } = m;
  if (r.circuit && r.plan) return circuitTargets(m);
  const O: Island[] = [];
  const seats: Map<string, Ground> = new Map(r.seats);
  const repos = new Set([...byRepository.keys(), ...(r.city && !r.plan ? unseen.map((n) => String(n.repo)) : [])]);
  const sizes: Map<string, number> = new Map();
  for (const repo of repos) {
    const drawn = byRepository.get(repo) || [];
    const members = r.city && !r.plan ? [...drawn, ...(unseen.filter((n) => n.repo === repo) as Session[])] : drawn;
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
function holdSpots(
  O: Island[],
  seats: Map<string, Ground>,
  lentShares: Map<string, number>,
  offs: Map<string, { x: number; z: number }> = new Map(),
) {
  const home = O.filter((i) => !lentShares.has(i.repo));
  let held = false;
  for (const i of home) {
    const at = seats.get(i.repo)?.at;
    if (at) { i.x = at.x + (offs.get(i.repo)?.x || 0); i.z = at.z + (offs.get(i.repo)?.z || 0); held = true; }
  }
  if (held) apart(home as { repo: string; R: number; x: number; z: number }[], HELD_AIR, HELD_ROUNDS);
  for (const i of home) {
    const ground = seats.get(i.repo);
    if (ground) seats.set(i.repo, { ...ground, at: { x: i.x - (offs.get(i.repo)?.x || 0), z: i.z - (offs.get(i.repo)?.z || 0) } });
  }
}

function groundsHeld(seats: Map<string, Ground>) {
  return new Map([...seats].flatMap(([repo, g]) => (g.at ? [[repo, g.at] as const] : [])));
}

// Small projects line up in front of large grounds so their names stay separate.
function frontRow(O: Island[], sizes: Map<string, number>, lentShares: Map<string, number>) {
  const home = O.filter((i) => !lentShares.has(i.repo)), size = (i: Island) => sizes.get(i.repo) || 0;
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

const sameRecords = (a: Map<string, object>, b: Map<string, object>) =>
  a.size === b.size && [...b].every(([k, v]) => {
    const w = a.get(k);
    return !!w && Object.keys(v).every((key) => (w as Record<string, unknown>)[key]
      === (v as Record<string, unknown>)[key]);
  });

// Emptied islands fade out in place; memory only seeds animation start, never final layout.
function g5Glided(m: Model, O: Island[], circleOf: (islands: Island[]) => number) {
  const { r, mem, lentShares, now } = m;
  if (!mem || now === null) return { O, glide: null, glided: 1, tightens: false };
  const here = new Set(O.map((island) => island.repo));
  const ghosts: Island[] = [...mem.islands].filter(([repo]) => !here.has(repo)).map(([repo, was]) => ({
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

// Shared threads perch on the bridge ring; co-located threads fan out side by side.
function g5ThreadPlacement(
  m: Model,
  b2: Perimeter['b2'],
  satByName: Perimeter['satByName'],
  quarterById: Perimeter['quarterById'],
) {
  const { r } = m;
  const threads = m.threads as PlacedThread[];
  const nmax = Math.max(1, ...threads.map((f) => f.msgs));
  for (const f of threads) f.r = 3.2 + 7 * Math.sqrt(f.msgs / nmax);
  const floors = floorHeights(r);
  const spots: Map<string, { ux: number; uz: number; fs: PlacedThread[] }> = new Map();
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
    (spots.get(key) as { fs: PlacedThread[] }).fs.push(f);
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

function g5BridgeAngle(
  f: PlacedThread,
  b2: NonNullable<Perimeter['b2']>,
  satByName: Perimeter['satByName'],
  quarterById: Perimeter['quarterById'],
) {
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

function lineUp(fs: PlacedThread[], ux: number, uz: number, r: Measures) {
  if (fs.length < 2) return;
  let at = 0;
  const along = fs.map((f, i) => { at += i ? fs[i - 1].r + f.r + r.threadGap : 0; return at; });
  fs.forEach((f, i) => { f.x += ux * (along[i] - at / 2); f.z += uz * (along[i] - at / 2); });
}

// Runs after thread placement; teammates sit on satellite centers and guests on an outer ring.
function g5Guests(
  m: Model,
  b2: Perimeter['b2'],
  satByName: Perimeter['satByName'],
  satById: Perimeter['satById'],
  myCircleR: number,
  posFrom: ThreadPlaces,
  islandByRepo: Map<string, Island>,
) {
  const { r } = m;
  const humanY = r.circuit ? CIRCUIT_HUMAN : r.humanHeight;
  const threads = m.threads as PlacedThread[];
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
      const angs: Array<number | null> = [];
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
      const angs: Array<number | null> = [];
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

function g5Memory(
  m: Model,
  O: Island[],
  glide: Glide | null,
  myCircleR: number,
  displayIslands: Perimeter['displayIslands'],
) {
  return {
    islands: new Map(O.map((island) => [island.repo, { x: island.x, z: island.z, R: island.R,
      ids: membership(island), fade: island.fade ?? 1 }])),
    glide, circle: myCircleR, shown: new Map(displayIslands.map((d) => [d.island.repo, { x: d.x, z: d.z }])),
    sessions: new Map((m.sessions as SeatedSession[]).map((n) => [n.id, { repo: n.repo, lx: n.lx, lz: n.lz }])),
  };
}

export function layoutG5(entry: Entry, settings: Partial<Settings> = G5) {
  const m = g5Model(entry, settings);
  const { r, threads, lentShares } = m;
  const sessions = m.sessions as SeatedSession[];
  const circleOf = (islands: Island[]) => g5CircleOf(islands, lentShares, r);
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
      members: island.m.map((n: SeatedSession) => n.id), ...(island.groves ? { groves: island.groves } : {}), ...(island.ghost ? { fade: island.fade } : {}) })),
    gliding: !!glide, tightens, ...(r.city ? { seats } : {}),
    ...(b2 ? { b2 } : {}),
  };
}
