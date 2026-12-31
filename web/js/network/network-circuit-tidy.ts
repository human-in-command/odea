import { TIMING, askedClock, fadeAt, fadeClock, glideAt, glideClock, glidePlan, groundAt, islandSessionsForTidy, itemAt, lookingClose, noteSharing, pending, reaimGlide, repoSharingMap, sharingOf, stepClock, tidyDue } from './network-circuit-tidy-pure.ts';
import type { GlideItem, GroundWay } from './network-circuit-tidy-pure.ts';
import type { Ground } from './network-circuit-places-pure.ts';
import type { EntrySession, Rim, Sharing } from './network-g5-measures-pure.ts';
import { stepFade } from './network-circuit-tracks.ts';
import { tracksWorker } from './network-circuit-worker.ts';
import { circuitPick } from './network-circuit-pick.ts';
import { showBoard } from './network-circuit-threads.ts';
import { theHuman } from './network-circuit-human.ts';
import { mendProjects, reorderMoves } from './network-circuit-project-tidy-pure.ts';
import type { TidyMove } from './network-circuit-project-tidy-pure.ts';
import { boardSignature } from './network-circuit-routing-pure.ts';
import type { Net } from './network-circuit-routing-pure.ts';
import { travelsOf } from './network-g5-glide-pure.ts';
import { graph } from './network-graph.ts';
import { updateIslands } from './network-islands.ts';
import { REDUCED } from './network-palette.ts';
import { replayCut } from './network-timeline.ts';
import { recordNetworkRedraw, redrawNowMs } from './network-redraw-telemetry.ts';

type Member = EntrySession & { repo: string };
type Ahead = (seats: Map<string, Ground>, rim?: Rim | null) => {
  sessions: Map<string, { x: number; z: number }>;
  islands: { repo: string; x: number; z: number; R: number; members?: string[] }[];
};

interface TidyGlide {
  clock: ReturnType<typeof glideClock>;
  items: GlideItem[];
  moves: TidyMove[];
  stands: Reordered['stands'];
  rim: Reordered['rim'];
  grounds: Map<string, GroundWay>;
  repos: string[];
  now: unknown;
  boardSig: string;
  k: number;
  tk: number;
  still: boolean;
  asked: boolean;
  drawn?: unknown;
}
interface Reordered {
  moves: TidyMove[];
  stands?: Map<string, Omit<Ground, 'seats'>>;
  rim?: Rim | null;
}
type TidyAnswer = Reordered & { tidy: number };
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
  lead: ((ms?: number) => void) | null;
  stale: boolean;
  ahead?: Ahead;
}
interface TidyGraph {
  tidy?: TidyState;
  host?: HTMLElement | null;
  circuitStamp: number;
  tidyEnded?: number;
  tidyGlide?: boolean | null;
  circuitGlide?: { parts: unknown; k: number } | null;
  circuitBoardAsked?: string;
  seats?: Map<string, Ground>;
  rim?: Rim | null;
  nodes: Map<string, { x: number; y: number; z: number; fx?: number; fz?: number; sess?: { repo?: string } | null; __g5?: { x: number; z: number } }>;
  aviz: Map<string, { grp: { position: { set(x: number, y: number, z: number): void } } }>;
  g5?: { islands: Array<{ repo: string; x: number; z: number; R: number }> } & Record<string, unknown>;
  circuitAsk?: { towers: Array<{ id: string; x: number; z: number }>; nets: unknown; how: unknown };
  circuitBoard?: Map<string, unknown>;
  circuitDraft?: unknown;
  circuitRouter?: unknown;
  away?: unknown;
  hoverNode?: { sess?: unknown };
  circuitChoice?: { sess?: unknown };
  sheetSession?: number | null;
  circuitNear?: boolean;
  framedDistance: number;
  G: { camera(): { position: { distanceTo(t: unknown): number } }; controls(): { target: unknown } };
  g5Memory?: unknown;
  reorder?: boolean;
}

const STILL = { x: 0, z: 0 }, LEAST_MOVE = 0.05;

const distance = (a: { x: number; z: number }, b: { x: number; z: number }) => Math.hypot(a.x - b.x, a.z - b.z);

function stateOf(): TidyState {
  const g = graph as unknown as TidyGraph;
  if (g.tidy) return g.tidy;
  const t: TidyState = g.tidy = { pending: pending(), sessions: [], nets: [], members: '', asked: 0, count: 0, worker: null, glide: null, stamp: 0, down: new Set(), at: null, repoSigs: new Map(), dirtyRepos: new Set(), askedRepos: [], way: null, lead: null, stale: false };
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
  if (t.glide) g.circuitStamp++;
  if (t.glide) g.tidyEnded = performance.now();
  t.glide = g.tidyGlide = g.circuitGlide = null;
  g.circuitBoardAsked = boardSig;
}

function giveUp(t: TidyState) {
  if (t.lead) (graph as unknown as TidyGraph).reorder = true;
  t.lead = null;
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
  g.reorder = false;
}

function cancel(t: TidyState) {
  if (!t.asked && !t.glide) return;
  for (const repo of t.glide?.repos || t.askedRepos) t.dirtyRepos.add(repo);
  giveUp(t);
  endGlide(t);
  (graph as unknown as TidyGraph).reorder = false;
  t.pending.since = t.pending.last = performance.now();
}

export function cancelTidy() {
  cancel(stateOf());
}

function commit(t: TidyState, seats: Map<string, Ground>, { moves, stands }: Reordered) {
  for (const m of moves) {
    const seat = seats.get(m.repo)?.seats.get(m.name);
    if (seat) Object.assign(seat, m.to);
  }
  for (const [repo, stand] of stands || []) {
    const ground = seats.get(repo);
    if (!ground) continue;
    Object.assign(ground, stand);
    const here = new Set(t.sessions.filter((s) => s.repo === repo).map((s) => s.chain || s.id));
    for (const name of [...ground.seats.keys()]) if (!here.has(name)) ground.seats.delete(name);
  }
}

function arrival(t: TidyState, answer: Reordered) {
  const g = graph as unknown as TidyGraph;
  const seats = new Map([...g.seats!].map(([repo, ground]) => [repo,
    { ...ground, seats: new Map([...ground.seats].map(([name, at]) => [name, { ...at }])) }]));
  commit(t, seats, answer);
  return t.ahead!(seats, answer.rim);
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

function mendRequest(t: TidyState, seats: Map<string, Ground>) {
  return { repos: [...t.dirtyRepos], sessions: t.sessions, seats, nets: t.nets as Net[], human: theHuman()?.id ?? null };
}

export function settleTidy(seats: Map<string, Ground>): boolean {
  const t = stateOf();
  if (t.pending.since === null) return false;
  const moves = mendProjects(mendRequest(t, seats));
  commit(t, seats, { moves });
  t.pending.since = null;
  t.dirtyRepos.clear();
  return moves.length > 0;
}

function ensureWorker(t: TidyState) {
  t.worker ??= tracksWorker((asked, board, draft) => { if (!draft) routed(t, asked, board); },
    () => failed(t), (answer) => tidied(t, answer as TidyAnswer));
  return t.worker;
}

function failed(t: TidyState) {
  t.worker = null;
  t.asked = 0;
  if (t.lead && t.way) relay(t, t.way.answer);
}

function relay(t: TidyState, answer: Reordered) {
  const g = graph as unknown as TidyGraph;
  commit(t, g.seats!, answer);
  g.rim = answer.rim;
  t.stale = true;
  led(t);
}

function begin(t: TidyState) {
  t.pending.since = null;
  t.askedRepos = [...t.dirtyRepos];
  t.dirtyRepos.clear();
  t.asked = ++t.count;
  t.members = membersOf(t.sessions);
  t.way = null;
}

function ask(t: TidyState) {
  const g = graph as unknown as TidyGraph, seats = g.seats;
  if (!seats || !g.circuitAsk) return;
  t.pending.since = null;
  const worker = ensureWorker(t);
  if (!worker) return;
  const request = mendRequest(t, seats);
  begin(t);
  worker.postMessage({ tidy: t.asked, ...request });
}

function led(t: TidyState, ms?: number) {
  const lead = t.lead;
  t.lead = null;
  lead?.(ms);
}

export function reorder(end: { seats: Map<string, Ground>; rim?: Rim | null }, lead: (ms?: number) => void) {
  const g = graph as unknown as TidyGraph, t = stateOf();
  giveUp(t);
  endGlide(t);
  g.reorder = false;
  t.dirtyRepos.clear();
  t.lead = lead;
  const answer = { ...reorderMoves(end.seats), rim: end.rim };
  if (g.circuitAsk && ensureWorker(t)) {
    begin(t);
    tidied(t, { tidy: t.asked, ...answer });
    return;
  }
  relay(t, answer);
}

function outdated(t: TidyState) {
  const g = graph as unknown as TidyGraph, hidden = !shown();
  if (!hidden && g.seats && t.members === membersOf(t.sessions)) return false;
  if (hidden) t.pending.since = t.pending.last = performance.now();
  for (const repo of t.askedRepos || []) t.dirtyRepos.add(repo);
  t.asked = 0;
  t.lead = null;
  return true;
}

function tidied(t: TidyState, answer: TidyAnswer) {
  const g = graph as unknown as TidyGraph;
  if (answer.tidy !== t.asked || outdated(t)) return;
  const end = arrival(t, answer), { towers, nets, how } = g.circuitAsk!;
  const there = towers.map((tw) => {
    const at = end.sessions.get(tw.id);
    return at ? { ...tw, x: at.x, z: at.z } : tw;
  });
  t.way = { answer, end, boardSig: boardSignature(there as unknown as Parameters<typeof boardSignature>[0], end.islands, nets as unknown as Parameters<typeof boardSignature>[2], how as unknown as Parameters<typeof boardSignature>[3]) };
  const kept = t.lead ? new Map() : g.circuitBoard || new Map();
  t.worker!.postMessage({ asked: t.way.boardSig, towers: there, plots: end.islands, nets, how, kept, untangle: true });
}

function routed(t: TidyState, asked: string, board: unknown) {
  const g = graph as unknown as TidyGraph;
  if (!t.asked || asked !== t.way?.boardSig || outdated(t)) return;
  const t0 = redrawNowMs();
  t.asked = 0;
  const { answer, end, boardSig } = t.way, requested = !!t.lead;
  const { items, grounds } = waysTo(end);
  const moves = new Map(items.map((i) => [i.id, { x: i.to.x - i.from.x, z: i.to.z - i.from.z }]));
  const plan = glidePlan((g.circuitBoard || new Map()) as unknown as Parameters<typeof glidePlan>[0], board as unknown as Parameters<typeof glidePlan>[1], (id) => moves.get(id) || STILL);
  const { moved, maxTravel } = travelsOf(items.map((i) => distance(i.from, i.to)));
  const still = !moved && [...grounds.values()].every(({ from, to }) => distance(from, to) + Math.abs(from.R - to.R) <= LEAST_MOVE);
  if (still && plan.every((part) => part.phase === 'kept')) { led(t); return; }
  const clock = requested ? askedClock() : still ? fadeClock() : glideClock();
  t.glide = { clock, items, moves: answer.moves, stands: answer.stands, rim: answer.rim, grounds, repos: t.askedRepos, now: board, boardSig, k: 0, tk: 0, still, asked: requested };
  g.tidyGlide = true;
  g.circuitGlide = { parts: plan, k: 0 };
  g.circuitDraft = g.circuitRouter = null;
  g.circuitStamp++;
  led(t, REDUCED ? 0 : TIMING.ASKED);
  recordNetworkRedraw({
    step: 'tidy_start',
    cause: 'tidy_timer',
    view: 'circuit',
    moved,
    maxTravel,
    nodes: g.nodes.size,
    durationMs: redrawNowMs() - t0,
  });
}

const shown = () => replayCut() === null && !(graph as unknown as TidyGraph).away;

function looked(t: TidyState) {
  const g = graph as unknown as TidyGraph;
  if (g.hoverNode?.sess || g.circuitChoice?.sess || g.sheetSession != null || t.down.size) return true;
  if (g.circuitNear && lookingClose(g.framedDistance, g.G.camera().position.distanceTo(g.G.controls().target))) return true;
  return !!t.glide && !!t.at && !!circuitPick(t.at.x, t.at.y, false)?.node?.sess;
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
  Object.assign(g, { circuitBoard: board, circuitHubs: hubs, circuitWays: ways });
  stepFade(g.circuitGlide! as unknown as Parameters<typeof stepFade>[0], tk);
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

export function holdTidy() {
  const g = graph as unknown as TidyGraph, t = stateOf(), glide = t.glide;
  if (!glide) return;
  let k = glide.k;
  if (t.ahead && g.seats) {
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
    if (reaimedItems > 0 || groundsChanged) glide.still = false;
    if (reaimedItems > 0 || groundsChanged || next.k !== prevK) {
      recordNetworkRedraw({
        step: 'tidy_reaim',
        view: 'circuit',
        moved: reaimedItems,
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
  if (t.stale) {
    t.stale = false;
    replace();
    return;
  }
  if (!t.glide && !t.asked && tidyDue(t.pending, now)) ask(t);
  const glide = t.glide;
  if (!glide) return;
  const held = !glide.asked && looked(t);
  let k = stepClock(glide.clock, dt, held);
  if (REDUCED) k = glide.clock.clear >= TIMING.RESUME && !held ? 1 : glide.k;
  place(t, k);
  if (k < 1 && !(glide.still && fadeAt(k) >= 1)) return;
  const { now: board, boardSig } = glide;
  commit(t, g.seats!, glide);
  if (glide.stands) g.rim = glide.rim;
  endGlide(t, boardSig);
  showBoard(boardSig, board as Parameters<typeof showBoard>[1]);
  g.g5Memory = null;
  replace();
}
