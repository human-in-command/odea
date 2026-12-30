import { TIMING, driftOf, glideAt, glideClock, glidePlan, groundAt, islandSessionsForTidy, itemAt, lookingClose, noteSharing, pending, reaimGlide, repoSharingMap, sharingOf, stepClock, tidyDue } from './network-circuit-tidy-pure.ts';
import type { GlideItem, GroundWay } from './network-circuit-tidy-pure.ts';
import type { Ground } from './network-city-places-pure.ts';
import type { EntrySession, Sharing } from './network-g5-measures-pure.ts';
import { stepFade } from './network-circuit-tracks.ts';
import { askRings } from './network-city-rings.ts';
import { tracksWorker } from './network-city-worker.ts';
import { cityPick } from './network-city-pick.ts';
import { showBoard } from './network-city-threads.ts';
import { tidyProjects } from './network-city-plan-pure.ts';
import { boardSignature } from './network-city-tracks-pure.ts';
import { graph } from './network-graph.ts';
import { updateIslands } from './network-islands.ts';
import { REDUCED } from './network-palette.ts';
import { rendered } from './network-renders.ts';
import { replayCut } from './network-timeline.ts';
import { recordNetworkRedraw, redrawNowMs } from './network-redraw-telemetry.ts';

type Member = EntrySession & { repo: string };
type Ahead = (seats: Map<string, Ground>) => {
  sessions: Map<string, { x: number; z: number }>;
  islands: { repo: string; x: number; z: number; R: number; members?: string[] }[];
};

interface TidyGlide {
  clock: ReturnType<typeof glideClock>;
  items: GlideItem[];
  moves: TidyMove[];
  sizes: Map<string, number> | undefined;
  centers: Map<string, { x: number; z: number }> | undefined;
  grounds: Map<string, GroundWay>;
  repos: string[];
  now: unknown;
  boardSig: string;
  k: number;
  tk: number;
  drawn?: unknown;
}
interface TidyMove {
  repo: string;
  name: string;
  to: { x: number; z: number };
}
interface TidyAnswer {
  tidy: number;
  moves: TidyMove[];
  sizes?: Map<string, number>;
  centers?: Map<string, { x: number; z: number }>;
}
interface TidyState {
  pending: ReturnType<typeof pending>;
  sessions: Member[];
  nets: { ends: string[] }[];
  members: string;
  asked: number;
  count: number;
  worker: ReturnType<typeof tracksWorker> | null;
  glide: TidyGlide | null;
  stamp: number;
  down: Set<number>;
  at: { x: number; y: number } | null;
  repoSigs: Map<string, string>;
  dirtyRepos: Set<string>;
  askedRepos: string[];
  way: { answer: TidyAnswer; end: ReturnType<Ahead>; boardSig: string } | null;
  aimSig: string;
  drifted: string[];
  ahead?: Ahead;
}
interface TidyGraph {
  tidy?: TidyState;
  host?: HTMLElement | null;
  cityStamp: number;
  tidyEnded?: number;
  tidyGlide?: boolean | null;
  circuitGlide?: { parts: unknown; k: number } | null;
  cityBoardAsked?: string;
  seats?: { circuit: Map<string, Ground> };
  nodes: Map<string, { x: number; y: number; z: number; fx?: number; fz?: number; sess?: { repo?: string } | null; __g5?: { x: number; z: number } }>;
  aviz: Map<string, { grp: { position: { set(x: number, y: number, z: number): void } } }>;
  g5?: { islands: Array<{ repo: string; x: number; z: number; R: number }> } & Record<string, unknown>;
  cityAsk?: { towers: Array<{ id: string; x: number; z: number }>; nets: unknown; how: unknown };
  cityBoard?: Map<string, unknown>;
  cityDraft?: unknown;
  cityRouter?: unknown;
  cityHung?: unknown[];
  away?: unknown;
  hoverNode?: { sess?: unknown };
  circuitChoice?: { sess?: unknown };
  sheetSession?: number | null;
  circuitNear?: boolean;
  framedDistance: number;
  G: { camera(): { position: { distanceTo(t: unknown): number } }; controls(): { target: unknown } };
  g5Memory?: unknown;
}

const STILL = { x: 0, z: 0 };

function stateOf(): TidyState {
  const g = graph as unknown as TidyGraph;
  if (g.tidy) return g.tidy;
  const t: TidyState = g.tidy = { pending: pending(), sessions: [], nets: [], members: '', asked: 0, count: 0, worker: null, glide: null, stamp: 0, down: new Set(), at: null, repoSigs: new Map(), dirtyRepos: new Set(), askedRepos: [], way: null, aimSig: '', drifted: [] };
  addEventListener('pointerdown', (ev) => { t.down.add(ev.pointerId); }, true);
  for (const type of ['pointerup', 'pointercancel']) addEventListener(type, (ev) => { t.down.delete((ev as PointerEvent).pointerId); }, true);
  addEventListener('pointermove', (ev) => {
    t.at = ev.pointerType === 'mouse' && g.host?.contains(ev.target as Node) ? { x: ev.clientX, y: ev.clientY } : null;
  }, true);
  document.addEventListener('pointerleave', () => { t.at = null; });
  return t;
}

const membersOf = (sessions: Member[]) => sessions.map((s) => `${s.id} ${s.repo}`).sort().join();

function endGlide(t: TidyState, boardSig = '') {
  const g = graph as unknown as TidyGraph;
  if (t.glide) g.cityStamp++;
  if (t.glide) g.tidyEnded = performance.now();
  t.glide = g.tidyGlide = g.circuitGlide = null;
  g.cityBoardAsked = boardSig;
}

function giveUp(t: TidyState) {
  if (!t.asked) return;
  t.asked = 0;
  t.worker?.terminate();
  t.worker = null;
}

export function noteTidy(sessions: Member[], nets: { ends: string[] }[], sharing: Sharing | null = null, ahead: Ahead | undefined = undefined) {
  const t = stateOf();
  if (ahead) t.ahead = ahead;
  const island = islandSessionsForTidy(sessions, sharing) as Member[];
  t.sessions = island; t.nets = nets;
  if (!island.length) return;
  const nextSigs = repoSharingMap(island, nets);
  const hadSig = t.pending.sig !== null;
  if (hadSig) for (const [repo, sig] of nextSigs) if (t.repoSigs.get(repo) !== sig) t.dirtyRepos.add(repo);
  t.repoSigs = nextSigs;
  if (!noteSharing(t.pending, sharingOf(island, nets), performance.now())) return;
  if (t.asked && t.members !== membersOf(island)) giveUp(t);
}

// grounds: of the layout just made.
export function noteAim(grounds: Map<string, Ground>) {
  const t = stateOf(), { sig, repos } = driftOf(grounds);
  t.drifted = repos;
  if (sig === t.aimSig) return;
  t.aimSig = sig;
  if (!sig) return;
  const now = performance.now();
  t.pending.since ??= now;
  t.pending.last = now;
}

export function forgetTidy() {
  const g = graph as unknown as TidyGraph, t = g.tidy;
  if (!t) return;
  giveUp(t);
  endGlide(t);
  t.pending = pending();
  t.repoSigs = new Map();
  t.dirtyRepos = new Set();
  t.askedRepos = [];
  t.way = null;
  t.aimSig = '';
  t.drifted = [];
}

function cancel(t: TidyState) {
  if (!t.asked && !t.glide) return;
  for (const repo of t.glide?.repos || t.askedRepos) t.dirtyRepos.add(repo);
  giveUp(t);
  endGlide(t);
  t.pending.since = t.pending.last = performance.now();
}

export function cancelTidy() {
  cancel(stateOf());
}

function commit(
  t: TidyState,
  seats: Map<string, Ground>,
  moves: TidyMove[],
  sizes: Map<string, number> | undefined,
  centers: Map<string, { x: number; z: number }> | undefined,
) {
  for (const m of moves) {
    const seat = seats.get(m.repo)?.seats.get(m.name);
    if (seat) Object.assign(seat, m.to);
  }
  for (const [repo, size] of sizes || []) {
    const ground = seats.get(repo);
    if (!ground) continue;
    ground.size = size;
    const center = centers?.get(repo);
    if (center) ground.at = { x: center.x, z: center.z };
    const here = new Set(t.sessions.filter((s) => s.repo === repo).map((s) => s.chain || s.id));
    for (const name of [...ground.seats.keys()]) if (!here.has(name)) ground.seats.delete(name);
  }
}

function arrival(t: TidyState, answer: Pick<TidyAnswer, 'moves' | 'sizes' | 'centers'>) {
  const g = graph as unknown as TidyGraph;
  const seats = new Map([...g.seats!.circuit].map(([repo, ground]) => [repo,
    { ...ground, seats: new Map([...ground.seats].map(([name, at]) => [name, { ...at }])) }]));
  commit(t, seats, answer.moves, answer.sizes, answer.centers);
  return t.ahead!(seats);
}

function waysTo(end: ReturnType<Ahead>) {
  const g = graph as unknown as TidyGraph;
  const items: GlideItem[] = [...end.sessions].flatMap(([id, to]) => {
    const n = g.nodes.get(id);
    return n && Number.isFinite(n.x) ? [{ id, from: { x: n.x, z: n.z }, to: { x: to.x, z: to.z } }] : [];
  });
  const grounds = new Map<string, GroundWay>((g.g5?.islands || []).flatMap((i) => {
    const to = end.islands.find((o) => o.repo === i.repo);
    return to ? [[i.repo, { from: { x: i.x, z: i.z, R: i.R }, to: { x: to.x, z: to.z, R: to.R } }]] : [];
  }));
  return { items, grounds };
}

function projectsOf(t: TidyState, seats: Map<string, Ground>) {
  const allRepos = [...new Set(t.sessions.map((s) => s.repo))];
  const wanted = new Set([...t.dirtyRepos, ...t.drifted]);
  const repos = wanted.size ? allRepos.filter((repo) => wanted.has(repo)) : allRepos;
  const projects = repos.flatMap((repo) => (seats.get(repo)
    ? [{ repo, members: t.sessions.filter((s) => s.repo === repo), kept: seats.get(repo)! }] : []));
  return { repos, projects };
}

export function settleTidy(seats: Map<string, Ground>): boolean {
  const t = stateOf();
  if (t.pending.since === null) return false;
  const { moves, sizes, centers } = tidyProjects(projectsOf(t, seats).projects, t.nets as Parameters<typeof tidyProjects>[1], []);
  commit(t, seats, moves, sizes, centers);
  t.pending.since = null;
  t.dirtyRepos.clear();
  return moves.length > 0;
}

function ask(t: TidyState) {
  const g = graph as unknown as TidyGraph, seats = g.seats?.circuit;
  if (!seats || !g.cityAsk) return;
  t.pending.since = null;
  if (!t.worker) {
    t.worker = tracksWorker((asked, board, draft) => { if (!draft) routed(t, asked, board); },
      () => { t.worker = null; t.asked = 0; }, (answer) => tidied(t, answer as TidyAnswer));
  }
  if (!t.worker) return;
  const { repos, projects } = projectsOf(t, seats);
  t.dirtyRepos.clear();
  t.askedRepos = repos;
  t.asked = ++t.count;
  t.members = membersOf(t.sessions);
  t.way = null;
  t.worker.postMessage({ tidy: t.asked, projects, nets: t.nets });
}

function outdated(t: TidyState) {
  const g = graph as unknown as TidyGraph, hidden = !shown();
  if (!hidden && g.seats?.circuit && t.members === membersOf(t.sessions)) return false;
  if (hidden) t.pending.since = t.pending.last = performance.now();
  for (const repo of t.askedRepos || []) t.dirtyRepos.add(repo);
  t.asked = 0;
  return true;
}

function tidied(t: TidyState, answer: TidyAnswer) {
  const g = graph as unknown as TidyGraph;
  if (answer.tidy !== t.asked || outdated(t)) return;
  if (!answer.moves.length) { t.asked = 0; return; }
  const end = arrival(t, answer), { towers, nets, how } = g.cityAsk!;
  const there = towers.map((tw) => {
    const at = end.sessions.get(tw.id);
    return at ? { ...tw, x: at.x, z: at.z } : tw;
  });
  t.way = { answer, end, boardSig: boardSignature(there as unknown as Parameters<typeof boardSignature>[0], end.islands, nets as unknown as Parameters<typeof boardSignature>[2], how as unknown as Parameters<typeof boardSignature>[3]) };
  t.worker!.postMessage({ asked: t.way.boardSig, towers: there, plots: end.islands, nets, how, kept: g.cityBoard || new Map() });
}

function routed(t: TidyState, asked: string, board: unknown) {
  const g = graph as unknown as TidyGraph;
  if (!t.asked || asked !== t.way?.boardSig || outdated(t)) return;
  const t0 = redrawNowMs();
  t.asked = 0;
  const { answer, end, boardSig } = t.way;
  const { items, grounds } = waysTo(end);
  const moves = new Map(items.map((i) => [i.id, { x: i.to.x - i.from.x, z: i.to.z - i.from.z }]));
  const plan = glidePlan((g.cityBoard || new Map()) as unknown as Parameters<typeof glidePlan>[0], board as unknown as Parameters<typeof glidePlan>[1], (id) => moves.get(id) || STILL);
  t.glide = { clock: glideClock(), items, moves: answer.moves, sizes: answer.sizes, centers: answer.centers, grounds, repos: t.askedRepos, now: board, boardSig, k: 0, tk: 0 };
  g.tidyGlide = true;
  g.circuitGlide = { parts: plan, k: 0 };
  g.cityDraft = g.cityRouter = null;
  g.cityStamp++;
  recordNetworkRedraw({
    step: 'tidy_start',
    cause: 'tidy_timer',
    view: 'circuit',
    moved: items.length,
    nodes: g.nodes.size,
    durationMs: redrawNowMs() - t0,
  });
}

const shown = () => !!rendered().circuit && replayCut() === null && !(graph as unknown as TidyGraph).away;

function looked(t: TidyState) {
  const g = graph as unknown as TidyGraph;
  if (g.hoverNode?.sess || g.circuitChoice?.sess || g.sheetSession != null || t.down.size) return true;
  if (g.circuitNear && lookingClose(g.framedDistance, g.G.camera().position.distanceTo(g.G.controls().target))) return true;
  return !!t.glide && !!t.at && !!cityPick(t.at.x, t.at.y, false)?.node?.sess;
}

function place(t: TidyState, k: number) {
  const g = graph as unknown as TidyGraph, glide = t.glide!;
  for (const i of glide.items) {
    const n = g.nodes.get(i.id);
    if (!n) continue;
    const at = itemAt(i, k);
    n.x = n.fx = at.x;
    n.z = n.fz = at.z;
    if (n.__g5) { n.__g5.x = n.x; n.__g5.z = n.z; }
    g.aviz.get(i.id)?.grp.position.set(n.x, n.y, n.z);
  }
  // #2717: a data refresh redraws the grounds where they stood, even under a paused glide.
  if (k === glide.k && g.g5 === glide.drawn) return;
  glide.k = k;
  const tk = Math.max(glide.tk, k);
  glide.tk = g.circuitGlide!.k = tk;
  placeGrounds(g, glide.grounds, k);
  glide.drawn = g.g5;
  const { board, hubs, ways } = glideAt(g.circuitGlide!.parts as unknown as Parameters<typeof glideAt>[0], tk);
  Object.assign(g, { cityBoard: board, cityHubs: hubs, cityWays: ways });
  stepFade(g.circuitGlide! as unknown as Parameters<typeof stepFade>[0], tk);
  if (g.cityHung?.length) askRings(g.cityHung as unknown as Parameters<typeof askRings>[0], moved(g, g.cityAsk!.towers));
}

function placeGrounds(g: TidyGraph, grounds: Map<string, GroundWay>, k: number) {
  if (!grounds.size || !g.g5) return;
  const islands = g.g5.islands.map((i) => {
    const way = grounds.get(i.repo);
    return way ? { ...i, ...groundAt(way, k) } : i;
  });
  g.g5 = { ...g.g5, gliding: true, islands };
  updateIslands();
}

const moved = (g: TidyGraph, towers: Array<{ id: string; x: number; z: number }>) => towers.map((t) => {
  const n = g.nodes.get(t.id);
  return n?.sess ? { ...t, x: n.x, z: n.z } : t;
});

export function holdTidy() {
  const g = graph as unknown as TidyGraph, t = stateOf(), glide = t.glide;
  if (!glide) return;
  let k = glide.k;
  if (t.ahead && g.seats?.circuit) {
    const t0 = redrawNowMs();
    const end = arrival(t, glide);
    const repoOf = (id: string) => g.nodes.get(id)?.sess?.repo;
    const prevItems = new Map(glide.items.map((i) => [i.id, i]));
    const prevGrounds = glide.grounds;
    const prevK = glide.k;
    const next = reaimGlide(glide.items, glide.grounds, glide.clock, glide.k, end, repoOf);
    glide.items = next.items;
    glide.grounds = next.grounds;
    k = next.k;
    let reaimedItems = 0;
    for (const item of next.items) {
      const prev = prevItems.get(item.id);
      if (!prev || prev.to.x !== item.to.x || prev.to.z !== item.to.z) reaimedItems += 1;
    }
    let groundsChanged = next.grounds.size !== prevGrounds.size;
    if (!groundsChanged) {
      for (const [repo, gw] of next.grounds) {
        const prev = prevGrounds.get(repo);
        if (!prev || prev.to.x !== gw.to.x || prev.to.z !== gw.to.z || prev.to.R !== gw.to.R) {
          groundsChanged = true;
          break;
        }
      }
    }
    if (reaimedItems > 0 || groundsChanged || next.k !== prevK) {
      recordNetworkRedraw({
        step: 'tidy_reaim',
        view: 'circuit',
        moved: reaimedItems > 0 ? reaimedItems : next.items.length,
        nodes: g.nodes.size,
        durationMs: redrawNowMs() - t0,
      });
    }
  }
  place(t, k);
}

// replace: lays the whole scene again from the seats.
export function stepTidy(replace: () => void) {
  const g = graph as unknown as TidyGraph, t = stateOf(), now = performance.now();
  const dt = t.stamp ? now - t.stamp : 0;
  t.stamp = now;
  if (!shown()) { cancel(t); return; }
  if (!t.glide && !t.asked && tidyDue(t.pending, now)) ask(t);
  const glide = t.glide;
  if (!glide) return;
  const held = looked(t);
  let k = stepClock(glide.clock, dt, held);
  if (REDUCED) k = glide.clock.clear >= TIMING.RESUME && !held ? 1 : glide.k;
  place(t, k);
  if (k < 1) return;
  const { moves, sizes, centers, now: board, boardSig } = glide;
  commit(t, g.seats!.circuit, moves, sizes, centers);
  endGlide(t, boardSig);
  showBoard(board as Parameters<typeof showBoard>[0]);
  g.g5Memory = null;
  replace();
}
