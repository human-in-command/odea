// @ts-check

import { TIMING, driftOf, glideAt, glideClock, glidePlan, islandSessionsForTidy, lookingClose, noteSharing, pending, repoSharingMap, sharingOf, stepClock, tidyDue } from './network-circuit-tidy-pure.js';
import { stepFade } from './network-circuit-tracks.js';
import { askRings } from './network-city-rings.ts';
import { tracksWorker } from './network-city-worker.ts';
import { cityPick } from './network-city-pick.ts';
import { showBoard } from './network-city-threads.ts';
import { tidyProjects } from './network-city-plan-pure.ts';
import { boardSignature } from './network-city-tracks-pure.ts';
import { graph } from './network-graph.ts';
import { updateIslands } from './network-islands.ts';
import { REDUCED } from './network-palette.js';
import { rendered } from './network-renders.js';
import { replayCut } from './network-timeline.js';

/** @typedef {import('./network-g5-measures-pure.ts').EntrySession & {repo: string}} Member */
/** @typedef {{id: string, x: number, z: number, dx: number, dz: number}} Item */
/** @typedef {(seats: Map<string, any>) => {sessions: Map<string, {x: number, z: number}>, islands: {repo: string, x: number, z: number, R: number}[]}} Ahead */

const STILL = { x: 0, z: 0 };

/** @returns {any} */
function stateOf() {
  const g = /** @type {any} */ (graph);
  if (g.tidy) return g.tidy;
  /** @type {any} */ const t = g.tidy = { pending: pending(), sessions: [], nets: [], members: '', asked: 0, count: 0, worker: null, glide: null, stamp: 0, down: new Set(), at: null, repoSigs: new Map(), dirtyRepos: new Set(), askedRepos: [], way: null, aimSig: '', drifted: [] };
  addEventListener('pointerdown', (ev) => { t.down.add(ev.pointerId); }, true);
  for (const type of ['pointerup', 'pointercancel']) addEventListener(type, (ev) => { t.down.delete(/** @type {PointerEvent} */ (ev).pointerId); }, true);
  addEventListener('pointermove', (ev) => {
    t.at = ev.pointerType === 'mouse' && g.host?.contains(ev.target) ? { x: ev.clientX, y: ev.clientY } : null;
  }, true);
  document.addEventListener('pointerleave', () => { t.at = null; });
  return t;
}

const membersOf = (/** @type {Member[]} */ sessions) => sessions.map((s) => `${s.id} ${s.repo}`).sort().join();

function endGlide(/** @type {any} */ t, boardSig = '') {
  const g = /** @type {any} */ (graph);
  if (t.glide) g.cityStamp++;
  if (t.glide) g.tidyEnded = performance.now();
  t.glide = g.tidyGlide = g.circuitGlide = null;
  g.cityBoardAsked = boardSig;
}

function giveUp(/** @type {any} */ t) {
  if (!t.asked) return;
  t.asked = 0;
  t.worker?.terminate();
  t.worker = null;
}

/**
 * @param {Member[]} sessions @param {{ends: string[]}[]} nets
 * @param {import('./network-g5-measures-pure.ts').Sharing|null} [sharing] @param {Ahead} [ahead] the scene as it will be laid from other seats
 */
export function noteTidy(sessions, nets, sharing = null, ahead = undefined) {
  const t = stateOf();
  if (ahead) t.ahead = ahead;
  const island = islandSessionsForTidy(sessions, sharing);
  t.sessions = island; t.nets = nets;
  if (!island.length) return;
  const nextSigs = repoSharingMap(island, nets);
  const hadSig = t.pending.sig !== null;
  if (hadSig) for (const [repo, sig] of nextSigs) if (t.repoSigs.get(repo) !== sig) t.dirtyRepos.add(repo);
  t.repoSigs = nextSigs;
  if (!noteSharing(t.pending, sharingOf(island, nets), performance.now())) return;
  if (t.asked && t.members !== membersOf(island)) giveUp(t);
}

/** @param {Map<string, import('./network-city-places-pure.ts').Ground>} grounds of the layout just made */
export function noteAim(grounds) {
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
  const g = /** @type {any} */ (graph), t = g.tidy;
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

function cancel(/** @type {any} */ t) {
  if (!t.asked && !t.glide) return;
  for (const repo of t.glide?.repos || t.askedRepos) t.dirtyRepos.add(repo);
  giveUp(t);
  endGlide(t);
  t.pending.since = t.pending.last = performance.now();
}

export function cancelTidy() {
  cancel(stateOf());
}

/**
 * @param {any} t @param {Map<string, any>} seats
 * @param {{repo: string, name: string, to: {x: number, z: number}}[]} moves
 * @param {Map<string, number>|undefined} sizes @param {Map<string, {x: number, z: number}>|undefined} centers
 */
function commit(t, seats, moves, sizes, centers) {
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
    const here = new Set(/** @type {Member[]} */ (t.sessions).filter((s) => s.repo === repo).map((s) => s.chain || s.id));
    for (const name of [...ground.seats.keys()]) if (!here.has(name)) ground.seats.delete(name);
  }
}

function arrival(/** @type {any} */ t, /** @type {any} */ answer) {
  const g = /** @type {any} */ (graph);
  const seats = new Map([...g.seats.circuit].map(([repo, ground]) => [repo,
    { ...ground, seats: new Map([...ground.seats].map(([name, at]) => [name, { ...at }])) }]));
  commit(t, seats, answer.moves, answer.sizes, answer.centers);
  return /** @type {Ahead} */ (t.ahead)(seats);
}

function waysTo(/** @type {ReturnType<Ahead>} */ end) {
  const g = /** @type {any} */ (graph);
  /** @type {Item[]} */ const items = [...end.sessions].flatMap(([id, to]) => {
    const n = g.nodes.get(id);
    return n && Number.isFinite(n.x) ? [{ id, x: n.x, z: n.z, dx: to.x - n.x, dz: to.z - n.z }] : [];
  });
  const grounds = new Map((g.g5?.islands || []).flatMap((/** @type {any} */ i) => {
    const to = end.islands.find((o) => o.repo === i.repo);
    return to ? [[i.repo, { from: { x: i.x, z: i.z, R: i.R }, to: { x: to.x, z: to.z, R: to.R } }]] : [];
  }));
  return { items, grounds };
}

function projectsOf(/** @type {any} */ t, /** @type {Map<string, any>} */ seats) {
  const allRepos = [...new Set(/** @type {Member[]} */ (t.sessions).map((s) => s.repo))];
  const wanted = new Set([...t.dirtyRepos, ...t.drifted]);
  const repos = wanted.size ? allRepos.filter((repo) => wanted.has(repo)) : allRepos;
  const projects = repos.flatMap((repo) => (seats.get(repo)
    ? [{ repo, members: t.sessions.filter((/** @type {Member} */ s) => s.repo === repo), kept: seats.get(repo) }] : []));
  return { repos, projects };
}

/** @param {Map<string, import('./network-city-places-pure.ts').Ground>} seats @returns {boolean} whether a seat changed */
export function settleTidy(seats) {
  const t = stateOf();
  if (t.pending.since === null) return false;
  const { moves, sizes, centers } = tidyProjects(projectsOf(t, seats).projects, t.nets, []);
  commit(t, seats, moves, sizes, centers);
  t.pending.since = null;
  t.dirtyRepos.clear();
  return moves.length > 0;
}

function ask(/** @type {any} */ t) {
  const g = /** @type {any} */ (graph), seats = g.seats?.circuit;
  if (!seats || !g.cityAsk) return;
  t.pending.since = null;
  if (!t.worker) {
    t.worker = tracksWorker((asked, board, draft) => { if (!draft) routed(t, asked, board); },
      () => { t.worker = null; t.asked = 0; }, (answer) => tidied(t, answer));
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

function outdated(/** @type {any} */ t) {
  const g = /** @type {any} */ (graph), hidden = !shown();
  if (!hidden && g.seats?.circuit && t.members === membersOf(t.sessions)) return false;
  if (hidden) t.pending.since = t.pending.last = performance.now();
  for (const repo of t.askedRepos || []) t.dirtyRepos.add(repo);
  t.asked = 0;
  return true;
}

function tidied(/** @type {any} */ t, /** @type {any} */ answer) {
  const g = /** @type {any} */ (graph);
  if (answer.tidy !== t.asked || outdated(t)) return;
  if (!answer.moves.length) { t.asked = 0; return; }
  const end = arrival(t, answer), { towers, nets, how } = g.cityAsk;
  const there = towers.map((/** @type {any} */ tw) => {
    const at = end.sessions.get(tw.id);
    return at ? { ...tw, x: at.x, z: at.z } : tw;
  });
  t.way = { answer, end, boardSig: boardSignature(there, end.islands, nets, how) };
  t.worker.postMessage({ asked: t.way.boardSig, towers: there, plots: end.islands, nets, how, kept: g.cityBoard || new Map() });
}

function routed(/** @type {any} */ t, /** @type {string} */ asked, /** @type {any} */ board) {
  const g = /** @type {any} */ (graph);
  if (!t.asked || asked !== t.way?.boardSig || outdated(t)) return;
  t.asked = 0;
  const { answer, end, boardSig } = t.way;
  const { items, grounds } = waysTo(end);
  const moves = new Map(items.map((i) => [i.id, { x: i.dx, z: i.dz }]));
  const plan = glidePlan(g.cityBoard || new Map(), board, (id) => moves.get(id) || STILL);
  t.glide = { clock: glideClock(), items, moves: answer.moves, sizes: answer.sizes, centers: answer.centers, grounds, repos: t.askedRepos, now: board, boardSig, k: 0 };
  g.tidyGlide = true;
  g.circuitGlide = { parts: plan, k: 0 };
  g.cityDraft = g.cityRouter = null;
  g.cityStamp++;
}

const shown = () => !!rendered().circuit && replayCut() === null && !/** @type {any} */ (graph).away;

function looked(/** @type {any} */ t) {
  const g = /** @type {any} */ (graph);
  if (g.hoverNode?.sess || g.circuitChoice?.sess || g.sheetSession != null || t.down.size) return true;
  if (g.circuitNear && lookingClose(g.framedDistance, g.G.camera().position.distanceTo(g.G.controls().target))) return true;
  return !!t.glide && !!t.at && !!cityPick(t.at.x, t.at.y, false)?.node?.sess;
}

function place(/** @type {any} */ t, /** @type {number} */ k) {
  const g = /** @type {any} */ (graph), { items } = t.glide;
  for (const i of /** @type {Item[]} */ (items)) {
    const n = g.nodes.get(i.id);
    if (!n) continue;
    n.x = n.fx = i.x + i.dx * k;
    n.z = n.fz = i.z + i.dz * k;
    if (n.__g5) { n.__g5.x = n.x; n.__g5.z = n.z; }
    g.aviz.get(i.id)?.grp.position.set(n.x, n.y, n.z);
  }
  // #2717: a data refresh redraws the grounds where they stood, even under a paused glide.
  if (k === t.glide.k && g.g5 === t.glide.drawn) return;
  t.glide.k = g.circuitGlide.k = k;
  placeGrounds(g, t.glide.grounds, k);
  t.glide.drawn = g.g5;
  const { board, hubs, ways } = glideAt(g.circuitGlide.parts, k);
  Object.assign(g, { cityBoard: board, cityHubs: hubs, cityWays: ways });
  stepFade(g.circuitGlide, k);
  if (g.cityHung?.length) askRings(g.cityHung, moved(g, g.cityAsk.towers));
}

function placeGrounds(/** @type {any} */ g, /** @type {Map<string, {from: any, to: any}>} */ grounds, /** @type {number} */ k) {
  if (!grounds.size) return;
  const mix = (/** @type {number} */ a, /** @type {number} */ b) => a + (b - a) * k;
  const islands = g.g5.islands.map((/** @type {any} */ i) => {
    const way = grounds.get(i.repo);
    return way ? { ...i, x: mix(way.from.x, way.to.x), z: mix(way.from.z, way.to.z), R: mix(way.from.R, way.to.R) } : i;
  });
  g.g5 = { ...g.g5, gliding: true, islands };
  updateIslands();
}

const moved = (/** @type {any} */ g, /** @type {any[]} */ towers) => towers.map((t) => {
  const n = g.nodes.get(t.id);
  return n?.sess ? { ...t, x: n.x, z: n.z } : t;
});

export function holdTidy() {
  const t = stateOf();
  if (t.glide) place(t, t.glide.k);
}

/** @param {() => void} replace lays the whole scene again from the seats */
export function stepTidy(replace) {
  const g = /** @type {any} */ (graph), t = stateOf(), now = performance.now();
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
  commit(t, g.seats.circuit, moves, sizes, centers);
  endGlide(t, boardSig);
  showBoard(board);
  g.g5Memory = null;
  replace();
}
