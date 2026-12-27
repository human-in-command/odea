// @ts-check

import { TIMING, driftOf, glideAt, glideClock, glidePlan, islandSessionsForTidy, lookingClose, noteSharing, pending, repoSharingMap, sharingOf, stepClock, tidyDue } from './network-circuit-tidy-pure.js';
import { stepFade } from './network-circuit-tracks.js';
import { askRings } from './network-city-rings.js';
import { tracksWorker } from './network-city-worker.js';
import { cityPick } from './network-city-pick.js';
import { askBoard, showBoard } from './network-city-threads.js';
import { graph } from './network-graph.js';
import { updateIslands } from './network-islands.js';
import { REDUCED } from './network-palette.js';
import { rendered } from './network-renders.js';
import { replayCut } from './network-timeline.js';

/** @typedef {import('./network-g5-measures-pure.js').EntrySession & {repo: string}} Member */
/** @typedef {{id: string, repo: string, name: string, from: {x: number, z: number}, to: {x: number, z: number}, shift: {x: number, z: number}, x: number, z: number}} Item */

const STILL = { x: 0, z: 0 }, GROUND_MOVED = 1;

/** @returns {any} */
function stateOf() {
  const g = /** @type {any} */ (graph);
  if (g.tidy) return g.tidy;
  /** @type {any} */ const t = g.tidy = { pending: pending(), sessions: [], nets: [], members: '', asked: 0, count: 0, worker: null, glide: null, stamp: 0, down: new Set(), at: null, repoSigs: new Map(), dirtyRepos: new Set(), askedRepos: [], askedBoard: null, aimSig: '', drifted: [] };
  document.addEventListener('visibilitychange', () => { if (!document.hidden && t.glide?.k > 0) t.glide.returned = true; });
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
 * @param {import('./network-g5-measures-pure.js').Sharing|null} [sharing]
 */
export function noteTidy(sessions, nets, sharing = null) {
  const t = stateOf();
  const island = islandSessionsForTidy(sessions, sharing);
  t.sessions = island; t.nets = nets;
  if (!island.length) return;
  const nextSigs = repoSharingMap(island, nets);
  const hadSig = t.pending.sig !== null;
  if (hadSig) for (const [repo, sig] of nextSigs) if (t.repoSigs.get(repo) !== sig) t.dirtyRepos.add(repo);
  t.repoSigs = nextSigs;
  if (!noteSharing(t.pending, sharingOf(island, nets), performance.now())) return;
  if (t.asked && t.members !== membersOf(island)) giveUp(t);
  if (t.glide && t.glide.clock.speed === 0) abandon(t);
}

/** @param {Map<string, import('./network-city-places-pure.js').Ground>} grounds of the layout just made */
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

/** @param {{repo: string, x: number, z: number}[]} islands of the layout just made */
export function noteGround(islands) {
  const glide = /** @type {any} */ (graph).tidy?.glide;
  if (!glide) return;
  glide.halt ||= islands.some((i) => {
    const was = glide.ground.get(i.repo);
    return !!was && Math.hypot(i.x - was.x, i.z - was.z) > GROUND_MOVED;
  });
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
  t.askedBoard = null;
  t.aimSig = '';
  t.drifted = [];
}

function applyGroundUpdates(/** @type {any} */ g, /** @type {Map<string, number>|undefined} */ sizes, /** @type {Map<string, Set<string>>|undefined} */ present, /** @type {Map<string, {x: number, z: number, R: number}>|undefined} */ centers) {
  if (!sizes) return;
  for (const [repo, newSize] of sizes) {
    const ground = g.seats?.circuit?.get(repo);
    if (!ground) continue;
    ground.size = newSize;
    const center = centers?.get(repo);
    if (center) {
      ground.at = { x: center.x, z: center.z };
      const was = g.g5Memory?.islands.get(repo);
      if (was) Object.assign(was, center);
    }
    const keepSet = present?.get(repo);
    if (keepSet) for (const name of [...ground.seats.keys()]) if (!keepSet.has(name)) ground.seats.delete(name);
  }
}

function commitGlide(/** @type {any} */ t) {
  const g = /** @type {any} */ (graph), { items, sizes, present, centers } = t.glide;
  for (const i of /** @type {Item[]} */ (items)) keep(g, i, i.to);
  applyGroundUpdates(g, sizes, present, centers);
}

function abandon(/** @type {any} */ t) {
  const g = /** @type {any} */ (graph), { k, now: board, boardSig, repos } = t.glide;
  if (k >= 0.5) {
    place(t, 1);
    commitGlide(t);
    endGlide(t, boardSig);
    showBoard(board);
    return;
  }
  place(t, 0);
  for (const repo of repos || []) t.dirtyRepos.add(repo);
  endGlide(t);
}

function keep(/** @type {any} */ g, /** @type {Item} */ i, /** @type {{x: number, z: number}} */ at) {
  const seat = g.seats?.circuit?.get(i.repo)?.seats.get(i.name);
  if (seat) Object.assign(seat, at);
  const was = g.g5Memory?.sessions.get(i.id);
  if (was) { was.lx = at.x; was.lz = at.z; }
}

function boardSignature(/** @type {{towers: any[], nets: any[], how: any}|null} */ board, /** @type {any[]|undefined} */ towers) {
  if (!board || !towers) return '';
  return JSON.stringify([towers.map((tw) => [tw.id, Math.round(tw.x), Math.round(tw.z), tw.r]), board.nets, board.how]);
}

function ask(/** @type {any} */ t) {
  const g = /** @type {any} */ (graph), seats = g.seats?.circuit, board = g.cityAsk;
  if (!seats || !board) return;
  t.pending.since = null;
  if (!t.worker) {
    t.worker = tracksWorker(() => {}, () => { t.worker = null; t.asked = 0; }, (answer) => tidied(t, answer));
  }
  if (!t.worker) return;
  const allRepos = [...new Set(/** @type {Member[]} */ (t.sessions).map((s) => s.repo))];
  const wanted = new Set([...t.dirtyRepos, ...t.drifted]);
  const repos = wanted.size ? allRepos.filter((repo) => wanted.has(repo)) : allRepos;
  const projects = repos.flatMap((repo) => (seats.get(repo)
    ? [{ repo, members: t.sessions.filter((/** @type {Member} */ s) => s.repo === repo), kept: seats.get(repo) }] : []));
  t.dirtyRepos.clear();
  t.askedRepos = repos;
  t.askedBoard = board;
  t.asked = ++t.count;
  t.members = membersOf(t.sessions);
  t.worker.postMessage({ tidy: t.asked, projects, ...board, nets: t.nets, tracks: board.nets, kept: g.cityBoard || new Map() });
}

function tidied(/** @type {any} */ t, /** @type {any} */ answer) {
  const g = /** @type {any} */ (graph);
  if (answer.tidy !== t.asked) return;
  t.asked = 0;
  const seats = g.seats?.circuit;
  if (!shown()) {
    t.pending.since = t.pending.last = performance.now();
    for (const repo of t.askedRepos || []) t.dirtyRepos.add(repo);
    return;
  }
  if (!seats || t.members !== membersOf(t.sessions)) {
    for (const repo of t.askedRepos || []) t.dirtyRepos.add(repo);
    return;
  }
  if (!answer.moves.length) {
    if (answer.sizes?.size) { applyGroundUpdates(g, answer.sizes, answer.present, answer.centers); g.cityStamp++; }
    return;
  }
  /** @type {Item[]} */ const items = answer.moves.flatMap((/** @type {any} */ m) => {
    const n = g.nodes.get(m.id);
    return n && Number.isFinite(n.x) ? [{ shift: STILL, ...m, x: n.x, z: n.z }] : [];
  });
  const moves = new Map(items.map((i) => [i.id, { x: i.to.x - i.from.x + i.shift.x, z: i.to.z - i.from.z + i.shift.z }]));
  const plan = glidePlan(g.cityBoard || new Map(), answer.board, (id) => moves.get(id) || STILL);
  const ground = new Map((g.g5?.islands || []).map((/** @type {any} */ i) => [i.repo, { x: i.x, z: i.z }]));
  const boardSig = boardSignature(t.askedBoard, answer.towers);
  const grounds = new Map((g.g5?.islands || []).flatMap((/** @type {any} */ i) => {
    const to = answer.centers?.get(i.repo);
    return to ? [[i.repo, { from: { x: i.x, z: i.z, R: i.R }, to }]] : [];
  }));
  t.glide = { clock: glideClock(), items, sizes: answer.sizes, present: answer.present, centers: answer.centers, grounds, repos: t.askedRepos, now: answer.board, boardSig, k: 0, returned: false, ground, halt: false };
  g.tidyGlide = true;
  g.circuitGlide = { parts: plan, k: 0 };
  g.cityDraft = g.cityRouter = null;
  g.cityStamp++;
}

const shown = () => !!rendered().circuit && replayCut() === null;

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
    n.x = n.fx = i.x + (i.to.x - i.from.x + i.shift.x) * k;
    n.z = n.fz = i.z + (i.to.z - i.from.z + i.shift.z) * k;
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

export function stepTidy() {
  const g = /** @type {any} */ (graph), t = stateOf(), now = performance.now();
  const dt = t.stamp ? now - t.stamp : 0;
  t.stamp = now;
  const here = shown();
  if (here && !t.glide && !t.asked && tidyDue(t.pending, now)) ask(t);
  const glide = t.glide;
  if (!glide) return;
  if (!here) {
    for (const repo of glide.repos || []) t.dirtyRepos.add(repo);
    t.pending.since = t.pending.last = now;
    endGlide(t);
    return;
  }
  const held = glide.halt || looked(t);
  let k = stepClock(glide.clock, dt, held);
  if (REDUCED) k = glide.clock.clear >= TIMING.RESUME && !held ? 1 : glide.k;
  if (glide.returned && !held) k = 1;
  glide.returned = false;
  place(t, k);
  if (glide.halt && glide.clock.speed === 0) {
    abandon(t);
    t.pending.since ??= now;
    t.pending.last = now;
    return;
  }
  if (k < 1) return;
  const arrived = moved(g, g.cityArgs?.[0] || []), plots = g.cityArgs?.[1];
  const { now: board, boardSig } = glide;
  commitGlide(t);
  endGlide(t, boardSig);
  showBoard(board);
  if (g.cityArgs) askBoard(arrived, plots);
}
