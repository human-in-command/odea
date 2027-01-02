import { DISC_PAD, HELD_AIR, estimateProjectRadius, externalAnchorsOf, holdSeats, layoutProjectRadial, middleOf, towerRadii } from './network-circuit-layout-pure.ts';
import { placeBeside, placeCircuitMacro } from './network-circuit-macro-pure.ts';
import { CIRCUIT_HUMAN } from './network-circuit-tracks-pure.ts';
import type { Ground } from './network-circuit-places-pure.ts';
import { circuitRadius } from './network-circuit-size-pure.ts';
import { circularMeanAngle, g5PointAngle, g5ThreadAngle, resolveCompassSlots } from './network-g5-angles-pure.ts';
import { GLIDE, applyGlide, membership, placesOf, planGlide } from './network-g5-glide-pure.ts';
import { g5CircleOf, g5SessionPositions, setGuests } from './network-g5-islands-pure.ts';
import { G5, NO_REPOSITORY, cmp, extentOf, floorHeights, straddle, threadFloor } from './network-g5-measures-pure.ts';
import type { Entry, Glide, Island, Measures, PlacedThread, SeatedSession, Session, Settings } from './network-g5-measures-pure.ts';
import { lentTeamOf, normKey } from './network-g5-perimeter-pure.ts';
import { heldCircle } from './network-g5-rim-pure.ts';
import { g5Perimeter } from './network-g5-sharing-pure.ts';
import { g5Model } from './network-g5-window-pure.ts';
import type { Model } from './network-g5-window-pure.ts';
import { apart } from './network-places-pure.ts';

export type Perimeter = ReturnType<typeof g5Perimeter>;
export type ThreadPlaces = Map<string, { x: number; y: number; z: number; r?: number }>;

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
    return [repo, layoutProjectRadial(members, nets, anchors, { portal: { x: -center.x, z: -center.z } })];
  }));
}

export type CircuitPlan = { laid: ReturnType<typeof circuitLayouts>; centers: ReturnType<typeof circuitCenters> };

export function circuitPlanKey(m: Model) {
  const ties = circuitTies(m);
  return JSON.stringify([m.sessions.map((n) => [n.id, n.repo, n.chain, n.code, n.handoffCodes, n.launcher, n.number, n.formerNumbers, n.launcherNumber]),
    ties.nets.map((n) => [n.id, n.ends]), [...ties.humans], [...m.lentShares]]);
}

export function searchCircuitPlan(m: Model): CircuitPlan {
  const ties = circuitTies(m);
  const between = projectTies(ties);
  const sizes = new Map([...m.byRepository].map(([repo, members]) => [repo, estimateProjectRadius(members, ties.nets)]));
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

export const provideCircuitPlan = (key: string, made: CircuitPlan): CircuitPlan => keepPlan(key, made);

function circuitPlan(m: Model) {
  const key = circuitPlanKey(m);
  const known = plans.get(key);
  if (known) return known;
  return keepPlan(key, searchCircuitPlan(m));
}

type Seats = Ground['seats'];
type Ties = ReturnType<typeof circuitTies>;
type Disc = { repo: string; x: number; z: number; R: number };

const noted = (p: { x: number; z: number }, name: string) => ({ x: p.x, z: p.z, team: name, tree: name });

function hiddenNames(m: Model) {
  const hidden: Map<string, Set<string>> = new Map();
  for (const n of m.entry.unseen || []) {
    const repo = n.repo || NO_REPOSITORY;
    hidden.set(repo, (hidden.get(repo) || new Set()).add(n.chain || n.id));
  }
  return hidden;
}

// Live, a seat belongs to those on the screen or out of sight for now; a replay keeps every record.
function standingGrounds(m: Model): Map<string, Ground> {
  const { r, byRepository } = m, hidden = hiddenNames(m), out: Map<string, Ground> = new Map();
  for (const [repo, ground] of r.seats || []) {
    const here = new Set((byRepository.get(repo) || []).map((n) => n.chain || n.id)), away = hidden.get(repo);
    const seats: Seats = r.replay ? ground.seats : new Map([...ground.seats].filter(([name]) => here.has(name) || away?.has(name)));
    if (seats.size) out.set(repo, { ...ground, seats });
  }
  return out;
}

const standing = (m: Model, grounds: Map<string, Ground>) => [...m.byRepository.keys()].some((repo) => grounds.has(repo));

export const wantsWholePlan = (m: Model) => !standing(m, standingGrounds(m));

export function hasStandingSeat(entry: Entry, seats?: Map<string, Ground>): boolean {
  if (!seats || !seats.size) return false;
  const b2Active = Boolean(entry && entry.sharing);
  for (const s of entry.sessions || []) {
    if (b2Active && (s.isMine === false || lentTeamOf(s, entry.sharing, true) != null)) continue;
    const ground = seats.get(s.repo || NO_REPOSITORY);
    if (ground?.seats.has(s.chain || s.id)) return true;
  }
  return false;
}

function placeOf(m: Model, grounds: Map<string, Ground>) {
  const by = new Map(m.sessions.map((n) => [n.id, n]));
  return (id: string) => {
    const n = by.get(id), ground = n && grounds.get(n.repo), seat = n && ground?.seats.get(n.chain || n.id);
    return seat && ground?.at ? { x: ground.at.x + seat.x, z: ground.at.z + seat.z } : undefined;
  };
}

function anchorsAround(center: { x: number; z: number }, members: Session[], { humans, nets }: Ties, elsewhere: ReturnType<typeof placeOf>) {
  return externalAnchorsOf(center, new Set(members.map((n) => n.id)), nets, (end) => (humans.has(end) ? { x: 0, z: 0 } : elsewhere(end)));
}

function heldGround(m: Model, repo: string, members: Session[], kept: Ground, ties: Ties, grounds: Map<string, Ground>) {
  const center = kept.at || { x: 0, z: 0 }, radii = towerRadii(members, ties.nets);
  const hidden = m.r.replay ? null : hiddenNames(m).get(repo) || new Set<string>();
  const held = holdSeats(members, kept.seats, { radius: (id) => radii.get(id) as number, hidden, nets: ties.nets,
    anchors: anchorsAround(center, members, ties, placeOf(m, grounds)) });
  return { spots: held.spots, others: held.others, ranks: held.ranks, headId: held.headId, R: held.R, at: center, off: held.center };
}

type Laid = Omit<ReturnType<typeof heldGround>, 'others' | 'headId'> & { headId: string | null; others?: Map<string, { x: number; z: number }> };

const laidOf = ({ seats, ranks, headId, R }: ReturnType<typeof layoutProjectRadial>, at: { x: number; z: number }): Laid =>
  ({ spots: seats, ranks, headId, R, at, off: { x: 0, z: 0 } });

function besideOthers(m: Model, repo: string, R: number, discs: Disc[], ties: Ties) {
  const partners = ties.nets.flatMap((net) => {
    const repos = net.ends.flatMap((end) => ties.repoOf.get(end) ?? []);
    return repos.includes(repo) ? repos.filter((other) => other !== repo) : [];
  });
  if (!m.b2Active || !m.r.rim || m.lentShares.has(repo)) return placeBeside(R * lentGrowth(m, repo), discs, partners, { air: PLAN_AIR });
  const drawn = discs.map((disc) => {
    const ground = m.r.seats?.get(disc.repo), u = ground?.lent?.u, share = m.lentShares.get(disc.repo) ?? 0;
    return { ...disc, x: disc.x + (u?.x || 0) * share * disc.R + (ground?.aside?.x || 0), z: disc.z + (u?.z || 0) * share * disc.R + (ground?.aside?.z || 0) };
  });
  return placeBeside(R, drawn, partners, { air: HELD_AIR, limit: m.r.rim.circle - m.r.circleMargin });
}

function backInside(m: Model, repo: string, held: ReturnType<typeof heldGround>, { lent }: Ground) {
  if (!lent || m.lentShares.has(repo) || !m.b2Active || !m.r.rim) return held;
  const x = held.at.x + held.off.x, z = held.at.z + held.off.z, far = Math.hypot(x, z);
  const over = Math.min(far, Math.max(0, far + held.R + m.r.circleMargin - m.r.rim.circle)), k = far ? over / far : 0;
  return { ...held, at: { x: held.at.x - x * k, z: held.at.z - z * k } };
}

function newGround(m: Model, repo: string, members: Session[], discs: Disc[], ties: Ties, grounds: Map<string, Ground>): Laid {
  const guess = besideOthers(m, repo, estimateProjectRadius(members, ties.nets), discs, ties);
  const laid = layoutProjectRadial(members, ties.nets, anchorsAround(guess, members, ties, placeOf(m, grounds)),
    { portal: { x: -guess.x, z: -guess.z } });
  return laidOf(laid, besideOthers(m, repo, laid.R, discs, ties));
}

function seatedIsland(m: Model, repo: string, members: Session[], laid: Laid) {
  const seats: Seats = new Map([...laid.others || []].map(([name, p]) => [name, noted(p, name)]));
  const seated = members.map((n) => {
    const name = n.chain || n.id, spot = laid.spots.get(n.id) as { x: number; z: number };
    seats.set(name, noted(spot, name));
    // #2717: the glide memory reads the places off the sessions of the model.
    return Object.assign(n, { lx: spot.x - laid.off.x, lz: spot.z - laid.off.z, x: 0, z: 0, rank: laid.ranks.get(n.id), head: laid.headId === n.id });
  });
  const R = laid.R * lentGrowth(m, repo), was = m.r.seats?.get(repo), straddles = m.lentShares.has(repo);
  const lent = straddles ? was?.lent : undefined, aside = straddles || !m.b2Active ? undefined : was?.aside;
  const island: Island = { repo, m: seated, R, x: laid.at.x + laid.off.x, z: laid.at.z + laid.off.z, working: seated.filter((n) => n.working).length };
  return { island, off: laid.off, ground: { size: R, seats, at: laid.at, ...(lent && { lent }), ...(aside && { aside }) } as Ground };
}

function hiddenDisc(repo: string, { seats, at }: Ground): Disc {
  const small = circuitRadius(0), { x, z, R } = middleOf(seats, () => small);
  return { repo, x: (at?.x || 0) + x, z: (at?.z || 0) + z, R: R + DISC_PAD };
}

function circuitTargets(m: Model) {
  const kept = standingGrounds(m), plan = standing(m, kept) ? null : circuitPlan(m), ties = circuitTies(m);
  const seats: Map<string, Ground> = plan ? new Map() : new Map(kept);
  const away = [...seats].filter(([repo]) => !m.byRepository.has(repo)).map(([repo, ground]) => hiddenDisc(repo, ground));
  const made: ReturnType<typeof seatedIsland>[] = [], discs: Disc[] = [...away];
  const settle = (repo: string, members: Session[], laid: Laid) => {
    const one = seatedIsland(m, repo, members, laid);
    seats.set(repo, one.ground);
    made.push(one);
    discs.push(one.island);
  };
  const projects = [...m.byRepository].sort((a, b) => cmp(a[0], b[0]));
  for (const [repo, members] of projects) {
    if (plan) settle(repo, members, laidOf(plan.laid.get(repo) as ReturnType<typeof layoutProjectRadial>, plan.centers.get(repo) as { x: number; z: number }));
    else if (kept.has(repo)) settle(repo, members, backInside(m, repo, heldGround(m, repo, members, kept.get(repo) as Ground, ties, kept), kept.get(repo) as Ground));
  }
  for (const [repo, members] of plan ? [] : projects.filter(([name]) => !kept.has(name))) settle(repo, members, newGround(m, repo, members, discs, ties, kept));
  made.sort((a, b) => cmp(a.island.repo, b.island.repo));
  holdSpots(made, seats, m, away, !plan);
  return { O: made.map((one) => one.island), seats };
}

// Keep grounds anchored while the page is open; push apart only if clearance is lost.
function holdSpots(made: ReturnType<typeof seatedIsland>[], seats: Map<string, Ground>, m: Model, away: Disc[], held: boolean) {
  const home = made.filter(({ island }) => !m.lentShares.has(island.repo));
  if (held) {
    const from = new Map(away.map((disc) => [disc.repo, { x: disc.x, z: disc.z }]));
    apart([...home.map(({ island }) => island), ...away], CRAMPED_AIR, HELD_ROUNDS);
    for (const disc of away) {
      const ground = seats.get(disc.repo) as Ground, was = from.get(disc.repo) as { x: number; z: number };
      seats.set(disc.repo, { ...ground, at: { x: (ground.at?.x || 0) + disc.x - was.x, z: (ground.at?.z || 0) + disc.z - was.z } });
    }
  }
  const crown = extentOf(home.map(({ island }) => island));
  for (const { island } of made) {
    const share = m.lentShares.get(island.repo);
    if (share === undefined || held) continue;
    const far = Math.max(0, straddle(crown, island.R, share, m.r)), angle = Math.atan2(island.z, island.x);
    island.x = Math.cos(angle) * far;
    island.z = Math.sin(angle) * far;
  }
  for (const { island, off, ground } of made) seats.set(island.repo, { ...ground, at: { x: island.x - off.x, z: island.z - off.z } });
}

// Inter-ground clearance prevents trees and towers from overlapping neighboring grounds.
const PLAN_AIR = 56;
const CRAMPED_AIR = 12, HELD_ROUNDS = 400, LEAST_ASIDE = 1e-6;
const PLANS_KEPT = 4;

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
  const humanY = CIRCUIT_HUMAN;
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
    glide, circle: myCircleR, shown: new Map(displayIslands.map((d) => [d.island.repo, { x: d.x, z: d.z, ...(d.home && { home: d.home }) }])),
    sessions: new Map((m.sessions as SeatedSession[]).map((n) => [n.id, { repo: n.repo, lx: n.lx, lz: n.lz }])),
  };
}

function standOnRim(seats: Map<string, Ground>, islandByRepo: Map<string, Island>, { settled, displayIslands }: Perimeter) {
  for (const { island, x, z, ghost } of displayIslands) {
    if (ghost || settled.has(island.repo) || Math.hypot(x - island.x, z - island.z) < LEAST_ASIDE) continue;
    seats.set(island.repo, { ...seats.get(island.repo) as Ground, aside: { x: x - island.x, z: z - island.z } });
  }
  for (const [repo, { home, lent }] of settled) {
    const island = islandByRepo.get(repo) as Island, ground = seats.get(repo) as Ground, at = ground.at as { x: number; z: number };
    seats.set(repo, { ...ground, at: { x: at.x + home.x - island.x, z: at.z + home.z - island.z }, lent });
    Object.assign(island, home);
  }
}

export function layoutG5(entry: Entry, settings: Partial<Settings> = G5) {
  const m = g5Model(entry, settings);
  const { r, threads, lentShares } = m;
  const sessions = m.sessions as SeatedSession[];
  const circleOf = (islands: Island[]) => (m.b2Active && r.rim
    ? heldCircle(islands.filter((island) => !island.ghost && !lentShares.has(island.repo)), r.rim, r) : g5CircleOf(islands, lentShares, r));
  const { O: targets, seats } = circuitTargets(m);
  const { O, glide, glided, tightens } = g5Glided(m, targets, circleOf);
  const posS = g5SessionPositions(O, r);
  const islandByRepo = new Map(O.map((island) => [island.repo, island]));

  const perimeter = g5Perimeter(m, O, posS, islandByRepo, seats, circleOf, glide, glided);
  const { b2, satByName, satById, quarterById, myCircleR, displayIslands, rim } = perimeter;

  const { posFrom, floors } = g5ThreadPlacement(m, b2, satByName, quarterById);
  const posH = g5Guests(m, b2, satByName, satById, myCircleR, posFrom, islandByRepo);

  const xs = O.map((island) => island.x - island.R), zs = sessions.map((n) => n.z);
  const rule = {
    x: (b2 ? -b2.orgR - 24 : (xs.length ? Math.min(...xs) : 0) - 14),
    z: zs.length ? (Math.min(...zs) + Math.max(...zs)) / 2 : 0,
    hmax: r.maxHeight, base: r.base,
  };
  if (!glide) standOnRim(seats, islandByRepo, perimeter);
  const memory = g5Memory(m, O, glide, myCircleR, displayIslands);
  return {
    sessions: posS, threads: posFrom, humans: posH, rule: rule, floor: r.floor, floors: floors, memory: memory,
    islands: displayIslands.map(({ island, x, z }) => ({ repo: island.repo, x, z, R: island.R, n: island.m.length, working: island.working,
      members: island.m.map((n: SeatedSession) => n.id), ...(island.groves ? { groves: island.groves } : {}), ...(island.ghost ? { fade: island.fade } : {}) })),
    gliding: !!glide, tightens, seats,
    ...(b2 ? { b2, rim: glide ? r.rim : rim } : {}),
  };
}
