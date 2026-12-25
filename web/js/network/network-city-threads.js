/*
 * Odea v2 — the user's interface, network-city-threads.js:
 * the threads of the city in the scene: each open thread two sessions share is laid on the ground
 * like a track of a circuit board (`trackRouter`), as wide as those who take part, as bright as what was
 * said there in the last hour; its messages run along it. Owner of those objects (`graph.cityLines`,
 * `graph.cityMessages`), of the board (`graph.cityBoard`) and of where threads stand
 * (`graph.cityHubs`).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { releaseLater } from './network-release.js';
import { askRings, clearRings, drawRings, goldWay, hungAt, theHuman } from './network-city-rings.js';
import { circuitTracks, reveal } from './network-circuit-tracks.js';
import { CIRCUIT_HUMAN, CIRCUIT_ROUTING, circuitTrackWidth } from './network-circuit-tracks-pure.js';
import { groundTint } from './network-city-towers.js';
import { dropOf, heldOf } from './network-city-drop-pure.js';
import { MESSAGE_LIFT, THREAD_LIFT, groundRing, thereAt } from './network-city-threads-pure.js';
import { ROUND, hourMessages, pieceOf, lengthOf, ribbonOf, trackRouter, trackWidth, waysOf } from './network-city-tracks-pure.js';
import { tracksWorker } from './network-city-worker.js';
import { graph } from './network-graph.js';
import { linkShown, shownOf } from './network-sieve.js';
import { paletteScene } from './network-palette.js';
import { rendered } from './network-renders.js';
import { filteredWindow } from './network-view-state.js';
import { replayCut } from './network-timeline.js';

/** The least width of a message on its way: on a silent track it is a little wider than it. */
const DROP_LEAST = 3;
/** How many threads are named from afar, at most: those that spoke in the last minutes. */
const NAMED = 8;
/** The time a frame gives to laying tracks, in ms: while others show, and before the first. */
const SLICE_MS = 7, FIRST_MS = 45;
/**
 * How present a track is: for one message in the last hour, for `full` or more, silent, under the
 * pointer, set back while another is hovered; `round`: the least of a round, which is clicked.
 */
const OPACITY = { spoken: 0.5, most: 0.95, silent: 0.26, round: 0.5, picked: 1, back: 0.07 }, FULL = 16;

/** @param {any} scene @param {any[]|null|undefined} meshes */
function discard(scene, meshes) {
  for (const m of meshes || []) {
    scene.remove(m);
    m.geometry.dispose();
    releaseLater(m.material);
  }
}

/**
 * A mesh of flat triangles that neither hides nor catches the pointer. In one pass: a flat shape
 * shows one face, and the library redoes the program of a material it draws in two.
 *
 * @param {any} V @param {number[]} points @param {any} color @param {number} opacity
 * @param {number} order
 */
function flat(V, points, color, opacity, order) {
  const geometry = new V.THREE.BufferGeometry();
  geometry.setAttribute('position', new V.THREE.Float32BufferAttribute(points, 3));
  const mesh = new V.THREE.Mesh(geometry, new V.THREE.MeshBasicMaterial({ color, opacity,
    transparent: true, depthWrite: false, side: V.THREE.DoubleSide, forceSinglePass: true }));
  mesh.raycast = () => {};
  mesh.renderOrder = order;
  return mesh;
}

/**
 * What the board must join: asked again when a session or a project moves, or when a thread
 * gains or loses someone; the tracks whose ends stay keep their bed.
 *
 * @param {import('./network-city-tracks-pure.js').Tower[]} towers
 * @param {import('./network-city-tracks-pure.js').Plot[]} plots
 */
export function askBoard(towers, plots) {
  const g = /** @type {any} */ (graph);
  g.cityStamp = (g.cityStamp || 0) + 1;
  g.cityArgs = [towers, plots];
  const round = !!rendered().circuit, me = round ? theHuman() : null;
  if (me) towers = [...towers, { id: me.id, repo: '', x: 0, z: 0, r: CIRCUIT_HUMAN }];
  const how = me ? { ...CIRCUIT_ROUTING, human: me.id } : {};
  if (g.cityBoardRound !== round) { g.cityBoardRound = round; g.cityBoard = g.cityHubs = g.cityWays = null; }
  const { nets, hung } = threadNets();
  g.cityHung = hung.map((n) => ({ ...n, wrote: writers(g, n.id) }));
  askRings(g.cityHung, towers);
  g.cityAsk = { towers, plots, nets, how };
  if (g.tidyGlide) return;
  const sig = JSON.stringify([towers.map((t) => [t.id, Math.round(t.x), Math.round(t.z), t.r]), nets, how]);
  if (sig === g.cityBoardAsked) return;
  g.cityBoardAsked = sig;
  g.cityRouter = null;
  const known = boards.get(sig);   // an instant seen before is found again at once
  if (known) { takeBoard(g, known); return; }
  if (!towers.length) return;
  g.cityWaiting = { asked: sig, towers, plots, nets, how };
  if (laborer(g)) sendWaiting(g);
  else g.cityRouter = trackRouter(towers, plots, nets, g.cityBoard || new Map(), how);
}

/** The boards of the last instants asked, the oldest first. @type {Map<string, any>} */
const boards = new Map();
const BOARDS = 48;
function remember(/** @type {string} */ asked, /** @type {any} */ board) {
  boards.delete(asked);
  boards.set(asked, board);
  if (boards.size > BOARDS) boards.delete(/** @type {string} */ (boards.keys().next().value));
}

/** One board at a time in the worker: of those asked meanwhile, only the last is laid. */
function sendWaiting(/** @type {any} */ g) {
  if (g.cityLaying || !g.cityWaiting) return;
  const ask = g.cityWaiting;
  g.cityWaiting = null;
  if (ask.asked !== g.cityBoardAsked) return;
  g.cityLaying = true;
  g.cityWorker.postMessage({ ...ask, kept: g.cityBoard || new Map() });
}

/** Who takes part in each thread: those that lie on the ground, and those of the human, which hang over the towers. */
export function threadNets() {
  const g = /** @type {any} */ (graph);
  /** @type {Map<string, string[]>} */ const ends = new Map();
  /** @type {Set<string>} */ const gold = new Set();
  const cut = replayCut();
  for (const { source, target } of g.links.values()) {
    if (!thereAt(threadOf(g, target.id), cut)) continue;   // a replay shows the threads of the instant
    if (source.sess) ends.set(target.id, [...(ends.get(target.id) || []), source.id]);
    else if (source.humain && !source.invite && !source.teammate) gold.add(target.id);
  }
  const all = [...ends].map(([id, who]) => ({ id, ends: who }));
  const me = rendered().circuit ? theHuman() : null;
  g.cityGoldIds = me ? gold : null;
  if (me) return { nets: all.map((n) => (gold.has(n.id) ? { ...n, ends: [...n.ends, me.id] } : n)), hung: [] };
  return { nets: all.filter((n) => !gold.has(n.id)), hung: all.filter((n) => gold.has(n.id)) };
}

/** How many messages each session on the scene wrote in a thread. */
function writers(/** @type {any} */ g, /** @type {string} */ id) {
  /** @type {Map<string, number>} */ const wrote = new Map();
  for (const s of threadOf(g, id)?.sessions || []) {
    const node = g.byCode?.get(s.code)?.node.id;
    if (node) wrote.set(node, (wrote.get(node) || 0) + (s.messages || 0));
  }
  return wrote;
}

/** The worker that lays the tracks, or null where there is none: they are then laid between two frames. */
function laborer(/** @type {any} */ g) {
  if (g.cityWorker === undefined) {
    g.cityWorker = tracksWorker((asked, board, draft) => {
      if (draft) { if (!g.tidyGlide && asked === g.cityBoardAsked) { takeBoard(g, board); g.cityDraft = asked; } return; }
      g.cityLaying = false;
      remember(asked, board);
      // a draft on screen gives way to its board, even late: the next one keeps its tracks from it
      if (!g.tidyGlide && (asked === g.cityBoardAsked || asked === g.cityDraft)) takeBoard(g, board);
      if (asked === g.cityBoardAsked) g.cityWaiting = null;   // asked again meanwhile
      sendWaiting(g);
    }, () => { g.cityWorker = null; g.cityLaying = false; g.cityBoardAsked = ''; });
  }
  return g.cityWorker;
}

/** Lays a few more tracks; once all are laid the new board takes the place of the last. */
function advanceBoard(/** @type {any} */ g) {
  if (!g.cityRouter || g.tidyGlide) return;
  const until = performance.now() + (g.cityBoard ? SLICE_MS : FIRST_MS);
  if (!g.cityRouter.lay(() => performance.now() > until)) return;
  const { board } = g.cityRouter;
  g.cityRouter = null;
  remember(g.cityBoardAsked, board);
  takeBoard(g, board);
}

export const showBoard = (/** @type {import('./network-city-tracks-pure.js').Board} */ board) => takeBoard(graph, board);

/** The new board takes the place of the last. */
function takeBoard(/** @type {any} */ g, /** @type {import('./network-city-tracks-pure.js').Board} */ board) {
  g.cityBoard = board;
  g.cityDraft = null;
  g.cityStamp++;
  g.cityHubs = new Map();
  g.cityWays = new Map();
  for (const [id, laid] of g.cityBoard) {
    const { hub, ways } = waysOf(laid, laid.sig.split(' ').map((/** @type {string} */ s) => s.slice(0, s.lastIndexOf('@'))));
    g.cityHubs.set(id, hub);
    for (const [end, way] of ways) g.cityWays.set(`${id}|${end}`, way);
  }
  standOnHubs(g);
}

/** A thread stands on its pad, on its round along the track, or on its ring over the towers. */
export function standOf(/** @type {string} */ id) {
  const g = /** @type {any} */ (graph), ring = g.cityRings?.get(id), hub = g.cityHubs?.get(id);
  return ring ? hungAt(ring) : hub ? { x: hub.x, y: THREAD_LIFT, z: hub.z } : null;
}

function standOnHubs(/** @type {any} */ g) {
  for (const id of [...(g.cityHubs || new Map()).keys(), ...(g.cityRings || new Map()).keys()]) {
    const n = g.nodes.get(id), at = standOf(id);
    if (n && at) { n.x = n.fx = at.x; n.y = n.fy = at.y; n.z = n.fz = at.z; }
  }
}

/** What the overview says of a thread. */
const threadOf = (/** @type {any} */ g, /** @type {string} */ id) => g.nodes.get(id)?.fil;

/** By steps of a tenth, so that few lots are drawn. */
const brightness = (/** @type {number} */ said) => Math.round((OPACITY.spoken + (OPACITY.most - OPACITY.spoken) * Math.min(1, Math.sqrt((said - 1) / (FULL - 1)))) * 10) / 10;

/** Whether the pointer sets a thread forward: 1, or back: -1; 0 when nothing is hovered. */
function forward(/** @type {any} */ g, /** @type {string} */ id) {
  if (!g.hlNode) return 0;
  return g.hlNode.id === id || (!g.hlNode.fil && g.nbrs?.has(id)) ? 1 : -1;
}

/**
 * The tracks and pads to draw, gathered by color and opacity so each lot is drawn at once.
 *
 * @param {any} g @param {any} V
 */
function lots(g, V) {
  /** @type {Map<string, {color: any, opacity: number, points: number[]}>} */ const out = new Map();
  const P = paletteScene(), w = filteredWindow(), cut = replayCut();
  const add = (/** @type {any} */ color, /** @type {number} */ opacity, /** @type {number[]} */ points) => {
    const key = `${color.getHexString()}|${opacity}`, lot = out.get(key) || { color, opacity, points: [] };
    out.set(key, lot);
    for (const v of points) lot.points.push(v);
  };
  for (const [id, laid] of g.cityBoard || []) {
    const n = g.nodes.get(id);
    if (!n) continue;
    const said = hourMessages(n.fil, w, cut), way = forward(g, id);
    const opacity = way < 0 ? OPACITY.back : way > 0 ? OPACITY.picked : (said ? brightness(said) : OPACITY.silent) * (n.__absent ? 0.3 : 1);
    const repos = g.netRepos.get(id) || new Set();
    const color = repos.size > 1 ? new V.THREE.Color(P.fil.actif) : groundTint(V, [...repos][0], said >= FULL || way > 0);
    const width = trackWidth(g.netEnds.get(id)?.size || 0);
    const shown = laid.tracks.filter((/** @type {any} */ t) => shownOf(t.end) > 0.5);
    if (!laid.pad && [...(g.netEnds.get(id) || [])].some((e) => shownOf(e) <= 0.5)) continue;
    // the tracks stop at the round, which stays hollow
    for (const t of shown) {
      const cut = ROUND * 0.8 / Math.max(ROUND * 2, lengthOf(t.points)), at = laid.pad ? 1 : laid.spot ?? 0.5;
      add(color, opacity, ribbonOf(pieceOf(t.points, 0, at - cut), width, THREAD_LIFT));
      if (!laid.pad) add(color, opacity, ribbonOf(pieceOf(t.points, at + cut, 1), width, THREAD_LIFT));
    }
    const hub = g.cityHubs.get(id);
    (g.ringColors ||= new Map()).set(id, color);
    if (hub && shown.length) add(color, Math.max(opacity, way < 0 ? 0 : OPACITY.round), groundRing(hub, ROUND, THREAD_LIFT, 0.55, 24));
  }
  return [...out.values()];
}

/** How a thread of the human shows: live, quiet, or silent when they wrote nothing there. */
function goldLook(/** @type {any} */ g, /** @type {string} */ id) {
  const thread = threadOf(g, id);
  const wrote = (thread?.humans || []).some((/** @type {any} */ h) => h.messages > 0);
  const said = hourMessages(thread, filteredWindow(), replayCut());
  return { look: /** @type {'live'|'quiet'|'silent'} */ (!wrote ? 'silent' : said ? 'live' : 'quiet'), forward: forward(g, id) };
}

/** The threads named from afar: those the human wrote in, and those that spoke most in the last minutes. None in a replay. */
function talking(/** @type {any} */ g) {
  if (replayCut() !== null) return new Set();
  const said = [...(g.cityBoard || new Map()).keys()].map((id) => ({ id, n: threadOf(g, id)?.recent || 0 })).filter((t) => t.n > 0);
  const golden = [...(g.cityGoldIds || (g.cityRings || new Map()).keys())].filter((id) => goldLook(g, id).look !== 'silent');
  return new Set([...golden, ...said.sort((a, b) => b.n - a.n || (a.id < b.id ? -1 : 1)).slice(0, NAMED).map((t) => t.id)]);
}

/** Who shares each thread, and the projects they stand in. */
function readNets(/** @type {any} */ g) {
  g.netEnds = new Map(); g.netRepos = new Map();
  for (const l of g.links.values()) {
    if (!l.source.sess) continue;
    const id = l.target.id;
    if (!g.netEnds.has(id)) { g.netEnds.set(id, new Set()); g.netRepos.set(id, new Set()); }
    g.netEnds.get(id).add(l.source.id);
    g.netRepos.get(id).add(l.source.sess.repo || '');
  }
}

/**
 * Draws the threads of the city, each frame; in another rendering, takes away what the city had
 * drawn.
 */
export function drawCityThreads() {
  const g = /** @type {any} */ (graph), V = g.V, scene = g.G && g.G.scene();
  if (!scene) return;
  if (rendered().forest) {
    if (!g.cityShown) return;
    discard(scene, g.cityLines);
    discard(scene, g.cityMessages);
    // the board goes with its rounds: back in the city, it is found again among the boards kept
    g.cityLines = g.cityMessages = g.cityShown = g.cityHubs = g.cityWays = g.cityBoard = g.cityRouter = g.cityDraft = null;
    g.cityLinesSig = g.cityBoardAsked = '';
    clearRings(scene);
    for (const v of g.tviz.values()) v.edges.visible = true;
    return;
  }
  advanceBoard(g);
  standOnHubs(g);
  reveal.value = g.circuitLife?.reach ?? 1e5;
  for (const v of g.tviz.values()) v.edges.visible = false;   // the round stands for the diamond
  g.cityShown = new Set([...(g.cityBoard || new Map()).keys(), ...(g.cityRings || new Map()).keys()]);
  if (!g.netEnds) readNets(g);
  drawRings(scene, (id) => goldLook(g, id));
  const hidden = [...g.aviz.keys()].filter((id) => shownOf(id) <= 0.5).join();
  const sig = [paletteScene().version, g.cityStamp, g.hlNode?.id, replayCut(), hidden].join('|');
  if (sig === g.cityLinesSig) return;
  g.cityLinesSig = sig;
  readNets(g);
  g.cityTalking = talking(g);
  discard(scene, g.cityLines);
  // the silent first: what is alive lies over it
  g.cityLines = rendered().circuit ? circuitTracks(g, V, { forward: (id) => forward(g, id),
    said: (id) => hourMessages(threadOf(g, id), filteredWindow(), replayCut()) })
    : lots(g, V).sort((a, b) => a.opacity - b.opacity).map((d, i) => flat(V, d.points, d.color, d.opacity, 1 + i * 0.001));
  for (const m of g.cityLines) scene.add(m);
}

/** A strip of the scene whose opacity changes along it. */
function faded(/** @type {any} */ V, /** @type {import('./network-city-drop-pure.js').Strip} */ s, /** @type {string} */ color, /** @type {number} */ order) {
  const mesh = flat(V, s.points, 0xffffff, 1, order), c = new V.THREE.Color(color);
  mesh.geometry.setAttribute('color', new V.THREE.Float32BufferAttribute(s.alphas.flatMap((a) => [c.r, c.g, c.b, a]), 4));
  mesh.material.vertexColors = true;
  mesh.frustumCulled = false;
  return mesh;
}

/**
 * The messages on their way: a drop of light along the track, the arch or the wire, which darkens
 * around it. One without a way is not drawn.
 *
 * @param {{lien: string, sens: string, p: number}[]} active
 * @param {{thread: string, invite: boolean}[]} [waiting] @param {number} [pulse] */
export function drawCityMessages(active, waiting = [], pulse = 1) {
  const g = /** @type {any} */ (graph), V = g.V, scene = g.G.scene();
  discard(scene, g.cityMessages);
  g.cityMessages = [];
  if (rendered().forest) return;
  const { message, invite } = paletteScene();
  for (const { thread, invite: guest } of waiting) {
    const at = standOf(thread);
    if (!at || !g.nodes.has(thread) || shownOf(thread) <= 0.5) continue;
    const { hole, crown, heart } = heldOf(at, pulse);
    const around = guest ? invite.electron.lueur : g.ringColors?.get(thread) || message.heart;
    g.cityMessages.push(faded(V, hole, message.shade, 5), faded(V, crown, around, 5.2), faded(V, heart, message.heart, 5.5));
  }
  g.cityCarried = new Set();   // the wires a message runs along show in full
  for (const x of active) {
    const l = g.links.get(x.lien);
    if (!l || linkShown(l) < 1) continue;
    const id = l.target.id, ground = g.cityWays?.get(`${id}|${l.source.id}`), gold = ground ? null : goldWay(l.source, id);
    const way = ground ? ground.map((/** @type {{x: number, z: number}} */ p) => ({ x: p.x, y: MESSAGE_LIFT, z: p.z })) : gold?.way || [];
    const who = (g.netEnds?.get(id)?.size || 0) + (g.cityGoldIds?.has(id) ? 1 : 0);
    const width = ground ? Math.max(DROP_LEAST, rendered().circuit ? circuitTrackWidth(who) : trackWidth(who)) : gold?.width || 0;
    if (gold) g.cityCarried.add(`${id}|${l.source.id}`);
    const made = dropOf(way, x.p, x.sens === 'livraison' ? -1 : 1, width, !ground);
    if (made) g.cityMessages.push(faded(V, made.shade, message.shade, 5), faded(V, made.drop, message.heart, 5.5));
  }
  for (const mesh of g.cityMessages) scene.add(mesh);
}
