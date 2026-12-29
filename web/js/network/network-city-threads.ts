import { releaseLater } from './network-release.ts';
import { askRings, clearRings, drawRings, goldWay, hungAt, theHuman } from './network-city-rings.ts';
import { circuitTracks, reveal } from './network-circuit-tracks.ts';
import { CIRCUIT_HUMAN, CIRCUIT_ROUTING, circuitTrackWidth } from './network-circuit-tracks-pure.ts';
import { groundTint } from './network-city-towers.ts';
import { CIRCUIT_HELD, dropOf, heldOf } from './network-city-drop-pure.ts';
import type { Strip } from './network-city-drop-pure.ts';
import { MESSAGE_LIFT, THREAD_LIFT, groundRing, thereAt } from './network-city-threads-pure.ts';
import { ROUND, boardSignature, hourMessages, pieceOf, lengthOf, ribbonOf, trackRouter, trackWidth, waysOf } from './network-city-tracks-pure.ts';
import type { At, Board, Net, Plot, Tower } from './network-city-tracks-pure.ts';
import { tracksWorker } from './network-city-worker.ts';
import { graph } from './network-graph.ts';
import { linkShown, shownOf } from './network-sieve.ts';
import { paletteScene } from './network-palette.ts';
import { rendered } from './network-renders.ts';
import { filteredWindow } from './network-view-state.ts';
import { replayCut } from './network-timeline.ts';

const DROP_LEAST = 3;
const NAMED = 8;
// 7 ms frame budget while routing, 45 ms before first board.
const SLICE_MS = 7, FIRST_MS = 45;
const OPACITY = { spoken: 0.5, most: 0.95, silent: 0.26, round: 0.5, picked: 1, back: 0.07 }, FULL = 16;

interface MeshLike {
  geometry: { dispose(): void; setAttribute(name: string, attr: unknown): void };
  material: { vertexColors?: boolean; dispose(): void };
  raycast: () => void;
  renderOrder: number;
  frustumCulled?: boolean;
}
interface SceneLike {
  add(o: unknown): void;
  remove(o: unknown): void;
}
interface VendorLike {
  THREE: {
    Color: new (c: unknown) => { r: number; g: number; b: number; getHexString(): string };
    BufferGeometry: new () => MeshLike['geometry'];
    Float32BufferAttribute: new (arr: number[], size: number) => unknown;
    MeshBasicMaterial: new (opts: unknown) => MeshLike['material'];
    Mesh: new (g: unknown, m: unknown) => MeshLike;
    DoubleSide: unknown;
  };
}
interface ThreadNode {
  id: string;
  x: number; y: number; z: number;
  fx?: number; fy?: number; fz?: number;
  __g5?: { x: number; y: number; z: number };
  __absent?: boolean;
  fil?: {
    sessions?: Array<{ code: string; messages?: number }>;
    humans?: Array<{ messages?: number }>;
    recent?: number;
    state?: string;
    series?: number[] | null;
    recent_series?: number[] | null;
    messages_total?: number | null;
  };
  sess?: { repo?: string | null };
  humain?: unknown;
  invite?: boolean;
  teammate?: boolean;
}
interface ThreadsGraph {
  V: VendorLike;
  G: { scene(): SceneLike } | null;
  nodes: Map<string, ThreadNode>;
  links: Map<string, { source: ThreadNode; target: ThreadNode }>;
  aviz: Map<string, unknown>;
  tviz: Map<string, { edges: { visible: boolean } }>;
  byCode?: Map<string, { node: { id: string } }>;
  hlNode?: ThreadNode | null;
  nbrs?: Set<string> | null;
  circuitLife?: { reach?: number };
  cityBoardRound?: boolean;
  cityStamp?: number;
  cityBoard?: Board | null;
  cityHubs?: Map<string, At> | null;
  cityWays?: Map<string, At[]> | null;
  cityHung?: Array<{ id: string; ends: string[]; wrote: Map<string, number> }>;
  cityAsk?: { towers: Tower[]; plots: Plot[]; nets: Net[]; how: Record<string, unknown> };
  tidyGlide?: boolean;
  cityBoardAsked?: string;
  cityRouter?: ReturnType<typeof trackRouter> | null;
  cityWaiting?: { asked: string; towers: Tower[]; plots: Plot[]; nets: Net[]; how: Record<string, unknown> } | null;
  cityLaying?: boolean;
  cityWorker?: ReturnType<typeof tracksWorker> | null;
  cityDraft?: string | null;
  cityGoldIds?: Set<string> | null;
  cityRings?: Map<string, import('./network-city-rings-pure.ts').Ring>;
  cityShown?: Set<string>;
  cityLinesSig?: string;
  cityLines?: MeshLike[] | null;
  cityTalking?: Set<string>;
  cityMessages?: MeshLike[] | null;
  cityCarried?: Set<string>;
  netEnds?: Map<string, Set<string>>;
  netRepos?: Map<string, Set<string>>;
  ringColors?: Map<string, { r: number; g: number; b: number; getHexString(): string }>;
}

function discard(scene: SceneLike, meshes: MeshLike[] | null | undefined) {
  for (const m of meshes || []) {
    scene.remove(m);
    m.geometry.dispose();
    releaseLater(m.material);
  }
}

// forceSinglePass avoids dual-pass shader rebuilds on DoubleSide flat meshes.
function flat(V: VendorLike, points: number[], color: unknown, opacity: number, order: number) {
  const geometry = new V.THREE.BufferGeometry();
  geometry.setAttribute('position', new V.THREE.Float32BufferAttribute(points, 3));
  const mesh = new V.THREE.Mesh(geometry, new V.THREE.MeshBasicMaterial({ color, opacity,
    transparent: true, depthWrite: false, side: V.THREE.DoubleSide, forceSinglePass: true }));
  mesh.raycast = () => {};
  mesh.renderOrder = order;
  return mesh;
}

export function askBoard(towers: Tower[], plots: Plot[]) {
  const g = graph as unknown as ThreadsGraph;
  const round = !!rendered().circuit, me = round ? theHuman() : null;
  if (me) towers = [...towers, { id: me.id, repo: '', x: 0, z: 0, r: CIRCUIT_HUMAN }];
  const how = me ? { ...CIRCUIT_ROUTING, human: me.id } : {};
  if (g.cityBoardRound !== round) {
    g.cityBoardRound = round;
    if (g.cityBoard) g.cityStamp = (g.cityStamp || 0) + 1;
    g.cityBoard = g.cityHubs = g.cityWays = null;
  }
  const { nets, hung } = threadNets();
  g.cityHung = hung.map((n) => ({ ...n, wrote: writers(g, n.id) }));
  askRings(g.cityHung, towers);
  g.cityAsk = { towers, plots, nets, how };
  if (g.tidyGlide) return;
  const sig = boardSignature(towers, plots, nets, how);
  if (sig === g.cityBoardAsked) return;
  g.cityBoardAsked = sig;
  g.cityRouter = null;
  const known = boards.get(sig); // reuse cached board for identical layout signature
  if (known) { takeBoard(g, known); return; }
  if (!towers.length) {
    if (g.cityBoard) { g.cityBoard = g.cityHubs = g.cityWays = null; g.cityStamp = (g.cityStamp || 0) + 1; }
    return;
  }
  g.cityWaiting = { asked: sig, towers, plots, nets, how };
  if (laborer(g)) sendWaiting(g);
  else g.cityRouter = trackRouter(towers, plots, nets, g.cityBoard || new Map(), how);
}

// Cached boards, oldest first.
const boards: Map<string, Board> = new Map();
const BOARDS = 48;
function remember(asked: string, board: Board) {
  boards.delete(asked);
  boards.set(asked, board);
  if (boards.size > BOARDS) boards.delete(boards.keys().next().value as string);
}

function sendWaiting(g: ThreadsGraph) {
  if (g.cityLaying || !g.cityWaiting) return;
  const ask = g.cityWaiting;
  g.cityWaiting = null;
  if (ask.asked !== g.cityBoardAsked) return;
  g.cityLaying = true;
  g.cityWorker!.postMessage({ ...ask, kept: g.cityBoard || new Map() });
}

export function threadNets() {
  const g = graph as unknown as ThreadsGraph;
  const ends: Map<string, string[]> = new Map();
  const gold: Set<string> = new Set();
  const cut = replayCut();
  for (const { source, target } of g.links.values()) {
    if (!thereAt(threadOf(g, target.id), cut)) continue; // replay shows only threads active at the cut
    if (source.sess) ends.set(target.id, [...(ends.get(target.id) || []), source.id]);
    else if (source.humain && !source.invite && !source.teammate) gold.add(target.id);
  }
  const all = [...ends].map(([id, who]) => ({ id, ends: [...new Set(who)].sort() })).sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
  const me = rendered().circuit ? theHuman() : null;
  g.cityGoldIds = me ? gold : null;
  if (me) return { nets: all.map((n) => (gold.has(n.id) ? { ...n, ends: [...new Set([...n.ends, me.id])].sort() } : n)), hung: [] };
  return { nets: all.filter((n) => !gold.has(n.id)), hung: all.filter((n) => gold.has(n.id)) };
}

function writers(g: ThreadsGraph, id: string) {
  const wrote: Map<string, number> = new Map();
  for (const s of threadOf(g, id)?.sessions || []) {
    const node = g.byCode?.get(s.code)?.node.id;
    if (node) wrote.set(node, (wrote.get(node) || 0) + (s.messages || 0));
  }
  return wrote;
}

function laborer(g: ThreadsGraph) {
  if (g.cityWorker === undefined) {
    g.cityWorker = tracksWorker((asked, board, draft) => {
      if (draft) { if (!g.tidyGlide && asked === g.cityBoardAsked) { takeBoard(g, board); g.cityDraft = asked; } return; }
      g.cityLaying = false;
      remember(asked, board);
      // Late non-draft board replaces its draft on screen so the next rebuild keeps its tracks.
      if (!g.tidyGlide && (asked === g.cityBoardAsked || asked === g.cityDraft)) takeBoard(g, board);
      if (asked === g.cityBoardAsked) g.cityWaiting = null;
      sendWaiting(g);
    }, () => { g.cityWorker = null; g.cityLaying = false; g.cityBoardAsked = ''; });
  }
  return g.cityWorker;
}

function advanceBoard(g: ThreadsGraph) {
  if (!g.cityRouter || g.tidyGlide) return;
  const until = performance.now() + (g.cityBoard ? SLICE_MS : FIRST_MS);
  if (!g.cityRouter.lay(() => performance.now() > until)) return;
  const { board } = g.cityRouter;
  g.cityRouter = null;
  remember(g.cityBoardAsked!, board);
  takeBoard(g, board);
}

export const showBoard = (board: Board) => takeBoard(graph as unknown as ThreadsGraph, board);

function takeBoard(g: ThreadsGraph, board: Board) {
  g.cityBoard = board;
  g.cityDraft = null;
  g.cityStamp = (g.cityStamp || 0) + 1;
  g.cityHubs = new Map();
  g.cityWays = new Map();
  for (const [id, laid] of g.cityBoard) {
    const { hub, ways } = waysOf(laid, laid.sig.split(' ').map((s: string) => s.slice(0, s.lastIndexOf('@'))));
    g.cityHubs.set(id, hub);
    for (const [end, way] of ways) g.cityWays.set(`${id}|${end}`, way);
  }
  standOnHubs(g);
}

export function standOf(id: string) {
  const g = graph as unknown as ThreadsGraph, ring = g.cityRings?.get(id), hub = g.cityHubs?.get(id);
  return ring ? hungAt(ring) : hub ? { x: hub.x, y: THREAD_LIFT, z: hub.z } : null;
}

function standOnHubs(g: ThreadsGraph) {
  for (const id of [...(g.cityHubs || new Map()).keys(), ...(g.cityRings || new Map()).keys()]) {
    const n = g.nodes.get(id), at = standOf(id);
    if (n && at) {
      n.x = n.fx = at.x; n.y = n.fy = at.y; n.z = n.fz = at.z;
      if (n.__g5) { n.__g5.x = at.x; n.__g5.y = at.y; n.__g5.z = at.z; }
      else n.__g5 = { x: at.x, y: at.y, z: at.z };
    }
  }
}

const threadOf = (g: ThreadsGraph, id: string) => g.nodes.get(id)?.fil;

const brightness = (said: number) => Math.round((OPACITY.spoken + (OPACITY.most - OPACITY.spoken) * Math.min(1, Math.sqrt((said - 1) / (FULL - 1)))) * 10) / 10;

function forward(g: ThreadsGraph, id: string) {
  if (!g.hlNode) return 0;
  return g.hlNode.id === id || (!g.hlNode.fil && g.nbrs?.has(id)) ? 1 : -1;
}

function lots(g: ThreadsGraph, V: VendorLike) {
  const out: Map<string, { color: { r: number; g: number; b: number; getHexString(): string }; opacity: number; points: number[] }> = new Map();
  const P = paletteScene(), w = filteredWindow(), cut = replayCut();
  const add = (color: { r: number; g: number; b: number; getHexString(): string }, opacity: number, points: number[]) => {
    const key = `${color.getHexString()}|${opacity}`, lot = out.get(key) || { color, opacity, points: [] };
    out.set(key, lot);
    for (const v of points) lot.points.push(v);
  };
  for (const [id, laid] of g.cityBoard || []) {
    const n = g.nodes.get(id);
    if (!n) continue;
    const said = hourMessages(n.fil, w, cut), way = forward(g, id);
    const opacity = way < 0 ? OPACITY.back : way > 0 ? OPACITY.picked : (said ? brightness(said) : OPACITY.silent) * (n.__absent ? 0.3 : 1);
    const repos = g.netRepos!.get(id) || new Set();
    const color = (repos.size > 1 ? new V.THREE.Color(P.fil.actif) : groundTint(V as unknown as Parameters<typeof groundTint>[0], [...repos][0], said >= FULL || way > 0)) as { r: number; g: number; b: number; getHexString(): string };
    const width = trackWidth(g.netEnds!.get(id)?.size || 0);
    const shown = laid.tracks.filter((t) => shownOf(t.end) > 0.5);
    if (!laid.pad && [...(g.netEnds!.get(id) || [])].some((e) => shownOf(e) <= 0.5)) continue;
    // Trim tracks at the hollow central round.
    for (const t of shown) {
      const cut = ROUND * 0.8 / Math.max(ROUND * 2, lengthOf(t.points)), at = laid.pad ? 1 : laid.spot ?? 0.5;
      add(color, opacity, ribbonOf(pieceOf(t.points, 0, at - cut), width, THREAD_LIFT));
      if (!laid.pad) add(color, opacity, ribbonOf(pieceOf(t.points, at + cut, 1), width, THREAD_LIFT));
    }
    const hub = g.cityHubs!.get(id);
    (g.ringColors ||= new Map()).set(id, color);
    if (hub && shown.length) add(color, Math.max(opacity, way < 0 ? 0 : OPACITY.round), groundRing(hub, ROUND, THREAD_LIFT, 0.55, 24));
  }
  return [...out.values()];
}

function goldLook(g: ThreadsGraph, id: string) {
  const thread = threadOf(g, id);
  const wrote = (thread?.humans || []).some((h) => h.messages! > 0);
  const said = hourMessages(thread, filteredWindow(), replayCut());
  return { look: (!wrote ? 'silent' : said ? 'live' : 'quiet') as 'live' | 'quiet' | 'silent', forward: forward(g, id) };
}

function talking(g: ThreadsGraph) {
  if (replayCut() !== null) return new Set<string>();
  const said = [...(g.cityBoard || new Map()).keys()].map((id) => ({ id, n: threadOf(g, id)?.recent || 0 })).filter((t) => t.n > 0);
  const golden = [...(g.cityGoldIds || (g.cityRings || new Map()).keys())].filter((id) => goldLook(g, id).look !== 'silent');
  return new Set([...golden, ...said.sort((a, b) => b.n - a.n || (a.id < b.id ? -1 : 1)).slice(0, NAMED).map((t) => t.id)]);
}

function readNets(g: ThreadsGraph) {
  g.netEnds = new Map(); g.netRepos = new Map();
  for (const l of g.links.values()) {
    if (!l.source.sess) continue;
    const id = l.target.id;
    if (!g.netEnds.has(id)) { g.netEnds.set(id, new Set()); g.netRepos.set(id, new Set()); }
    g.netEnds.get(id)!.add(l.source.id);
    g.netRepos.get(id)!.add(l.source.sess.repo || '');
  }
}

export function drawCityThreads() {
  const g = graph as unknown as ThreadsGraph, V = g.V, scene = g.G && g.G.scene();
  if (!scene) return;
  advanceBoard(g);
  standOnHubs(g);
  reveal.value = g.circuitLife?.reach ?? 1e5;
  for (const v of g.tviz.values()) v.edges.visible = false; // round replaces diamond in city mode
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
  // Silent tracks first so live tracks draw on top.
  g.cityLines = (rendered().circuit ? circuitTracks(g as unknown as Parameters<typeof circuitTracks>[0], V as unknown as Parameters<typeof circuitTracks>[1], { forward: (id: string) => forward(g, id),
    said: (id: string) => hourMessages(threadOf(g, id), filteredWindow(), replayCut()) })
    : lots(g, V).sort((a, b) => a.opacity - b.opacity).map((d, i) => flat(V, d.points, d.color, d.opacity, 1 + i * 0.001))) as MeshLike[];
  for (const m of g.cityLines) scene.add(m);
}

function faded(V: VendorLike, s: Strip, color: unknown, order: number) {
  const mesh = flat(V, s.points, 0xffffff, 1, order), c = new V.THREE.Color(color);
  mesh.geometry.setAttribute('color', new V.THREE.Float32BufferAttribute(s.alphas.flatMap((a) => [c.r, c.g, c.b, a]), 4));
  mesh.material.vertexColors = true;
  mesh.frustumCulled = false;
  return mesh;
}

export function drawCityMessages(
  active: { lien: string; sens: string; p: number }[],
  waiting: { thread: string; invite: boolean }[] = [],
  pulse = 1,
) {
  const g = graph as unknown as ThreadsGraph, V = g.V, scene = g.G!.scene();
  discard(scene, g.cityMessages);
  g.cityMessages = [];
  const { message, invite } = paletteScene();
  for (const { thread, invite: guest } of waiting) {
    const at = standOf(thread);
    if (!at || !g.nodes.has(thread) || shownOf(thread) <= 0.5) continue;
    const { hole, crown, heart } = rendered().circuit ? heldOf(at, pulse, CIRCUIT_HELD, 48) : heldOf(at, pulse);
    const around = guest ? invite.electron.lueur : g.ringColors?.get(thread) || message.heart;
    g.cityMessages.push(faded(V, hole, message.shade, 5), faded(V, crown, around, 5.2), faded(V, heart, message.heart, 5.5));
  }
  g.cityCarried = new Set(); // wires carrying an active message render at full opacity
  for (const x of active) {
    const l = g.links.get(x.lien);
    if (!l || linkShown(l) < 1) continue;
    const id = l.target.id, ground = g.cityWays?.get(`${id}|${l.source.id}`), gold = ground ? null : goldWay(l.source as unknown as Parameters<typeof goldWay>[0], id);
    const way = ground ? ground.map((p: { x: number; z: number }) => ({ x: p.x, y: MESSAGE_LIFT, z: p.z })) : gold?.way || [];
    const who = (g.netEnds?.get(id)?.size || 0) + (g.cityGoldIds?.has(id) ? 1 : 0);
    const width = ground ? Math.max(DROP_LEAST, rendered().circuit ? circuitTrackWidth(who) : trackWidth(who)) : gold?.width || 0;
    if (gold) g.cityCarried.add(`${id}|${l.source.id}`);
    const made = dropOf(way, x.p, x.sens === 'livraison' ? -1 : 1, width, !ground);
    if (made) g.cityMessages.push(faded(V, made.shade, message.shade, 5), faded(V, made.drop, message.heart, 5.5));
  }
  for (const mesh of g.cityMessages) scene.add(mesh);
}
