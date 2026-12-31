import { releaseLater } from './network-release.ts';
import { askRings, clearRings, drawRings, goldWay, hungAt, theHuman } from './network-circuit-rings.ts';
import { circuitTracks, reveal } from './network-circuit-tracks.ts';
import { CIRCUIT_HUMAN, CIRCUIT_ROUTING, circuitTrackWidth } from './network-circuit-tracks-pure.ts';
import { CIRCUIT_HELD, dropOf, heldOf } from './network-circuit-drop-pure.ts';
import type { Strip } from './network-circuit-drop-pure.ts';
import { MESSAGE_LIFT, THREAD_LIFT, thereAt } from './network-circuit-threads-pure.ts';
import { boardSignature, hourMessages, trackRouter, waysOf } from './network-circuit-routing-pure.ts';
import type { At, Board, Net, Plot, Tower } from './network-circuit-routing-pure.ts';
import { tracksWorker } from './network-circuit-worker.ts';
import { graph } from './network-graph.ts';
import { linkShown, shownOf } from './network-sieve.ts';
import { paletteScene } from './network-palette.ts';
import { filteredWindow } from './network-view-state.ts';
import { replayCut } from './network-timeline.ts';

const DROP_LEAST = 3;
const NAMED = 8;
// 7 ms frame budget while routing, 45 ms before first board.
const SLICE_MS = 7, FIRST_MS = 45;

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
  circuitStamp?: number;
  circuitBoard?: Board | null;
  circuitHubs?: Map<string, At> | null;
  circuitWays?: Map<string, At[]> | null;
  circuitHung?: Array<{ id: string; ends: string[]; wrote: Map<string, number> }>;
  circuitAsk?: { towers: Tower[]; plots: Plot[]; nets: Net[]; how: Record<string, unknown> };
  tidyGlide?: boolean;
  circuitBoardAsked?: string;
  circuitRouter?: ReturnType<typeof trackRouter> | null;
  circuitWaiting?: { asked: string; towers: Tower[]; plots: Plot[]; nets: Net[]; how: Record<string, unknown> } | null;
  circuitLaying?: boolean;
  circuitWorker?: ReturnType<typeof tracksWorker> | null;
  circuitDraft?: string | null;
  circuitGoldIds?: Set<string> | null;
  circuitRings?: Map<string, import('./network-circuit-rings-pure.ts').Ring>;
  circuitShown?: Set<string>;
  circuitLinesSig?: string;
  circuitLines?: MeshLike[] | null;
  circuitTalking?: Set<string>;
  circuitMessages?: MeshLike[] | null;
  circuitCarried?: Set<string>;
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
  const me = theHuman();
  if (me) towers = [...towers, { id: me.id, repo: '', x: 0, z: 0, r: CIRCUIT_HUMAN }];
  const how = me ? { ...CIRCUIT_ROUTING, human: me.id } : {};
  const { nets, hung } = threadNets();
  g.circuitHung = hung.map((n) => ({ ...n, wrote: writers(g, n.id) }));
  askRings(g.circuitHung, towers);
  g.circuitAsk = { towers, plots, nets, how };
  if (g.tidyGlide) return;
  const sig = boardSignature(towers, plots, nets, how);
  if (sig === g.circuitBoardAsked) return;
  g.circuitBoardAsked = sig;
  g.circuitRouter = null;
  const known = boards.get(sig); // reuse cached board for identical layout signature
  if (known) { takeBoard(g, known); return; }
  if (!towers.length) {
    if (g.circuitBoard) { g.circuitBoard = g.circuitHubs = g.circuitWays = null; g.circuitStamp = (g.circuitStamp || 0) + 1; }
    return;
  }
  g.circuitWaiting = { asked: sig, towers, plots, nets, how };
  if (laborer(g)) sendWaiting(g);
  else g.circuitRouter = trackRouter(towers, plots, nets, g.circuitBoard || new Map(), how);
}

const boards: Map<string, Board> = new Map();
const BOARDS = 48;
function remember(asked: string, board: Board) {
  boards.delete(asked);
  boards.set(asked, board);
  if (boards.size > BOARDS) boards.delete(boards.keys().next().value as string);
}

function sendWaiting(g: ThreadsGraph) {
  if (g.circuitLaying || !g.circuitWaiting) return;
  const ask = g.circuitWaiting;
  g.circuitWaiting = null;
  if (ask.asked !== g.circuitBoardAsked) return;
  g.circuitLaying = true;
  g.circuitWorker!.postMessage({ ...ask, kept: g.circuitBoard || new Map() });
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
  const me = theHuman();
  g.circuitGoldIds = me ? gold : null;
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
  if (g.circuitWorker === undefined) {
    g.circuitWorker = tracksWorker((asked, board, draft) => {
      if (draft) { if (!g.tidyGlide && asked === g.circuitBoardAsked) { takeBoard(g, board); g.circuitDraft = asked; } return; }
      g.circuitLaying = false;
      remember(asked, board);
      // Late non-draft board replaces its draft on screen so the next rebuild keeps its tracks.
      if (!g.tidyGlide && (asked === g.circuitBoardAsked || asked === g.circuitDraft)) takeBoard(g, board);
      if (asked === g.circuitBoardAsked) g.circuitWaiting = null;
      sendWaiting(g);
    }, () => { g.circuitWorker = null; g.circuitLaying = false; g.circuitBoardAsked = ''; });
  }
  return g.circuitWorker;
}

function advanceBoard(g: ThreadsGraph) {
  if (!g.circuitRouter || g.tidyGlide) return;
  const until = performance.now() + (g.circuitBoard ? SLICE_MS : FIRST_MS);
  if (!g.circuitRouter.lay(() => performance.now() > until)) return;
  const { board } = g.circuitRouter;
  g.circuitRouter = null;
  remember(g.circuitBoardAsked!, board);
  takeBoard(g, board);
}

export const showBoard = (board: Board) => takeBoard(graph as unknown as ThreadsGraph, board);

function takeBoard(g: ThreadsGraph, board: Board) {
  g.circuitBoard = board;
  g.circuitDraft = null;
  g.circuitStamp = (g.circuitStamp || 0) + 1;
  g.circuitHubs = new Map();
  g.circuitWays = new Map();
  for (const [id, laid] of g.circuitBoard) {
    const { hub, ways } = waysOf(laid, laid.sig.split(' ').map((s: string) => s.slice(0, s.lastIndexOf('@'))));
    g.circuitHubs.set(id, hub);
    for (const [end, way] of ways) g.circuitWays.set(`${id}|${end}`, way);
  }
  standOnHubs(g);
}

export function standOf(id: string) {
  const g = graph as unknown as ThreadsGraph, ring = g.circuitRings?.get(id), hub = g.circuitHubs?.get(id);
  return ring ? hungAt(ring) : hub ? { x: hub.x, y: THREAD_LIFT, z: hub.z } : null;
}

function standOnHubs(g: ThreadsGraph) {
  for (const id of [...(g.circuitHubs || new Map()).keys(), ...(g.circuitRings || new Map()).keys()]) {
    const n = g.nodes.get(id), at = standOf(id);
    if (n && at) {
      n.x = n.fx = at.x; n.y = n.fy = at.y; n.z = n.fz = at.z;
      if (n.__g5) { n.__g5.x = at.x; n.__g5.y = at.y; n.__g5.z = at.z; }
      else n.__g5 = { x: at.x, y: at.y, z: at.z };
    }
  }
}

const threadOf = (g: ThreadsGraph, id: string) => g.nodes.get(id)?.fil;


function forward(g: ThreadsGraph, id: string) {
  if (!g.hlNode) return 0;
  return g.hlNode.id === id || (!g.hlNode.fil && g.nbrs?.has(id)) ? 1 : -1;
}

function goldLook(g: ThreadsGraph, id: string) {
  const thread = threadOf(g, id);
  const wrote = (thread?.humans || []).some((h) => h.messages! > 0);
  const said = hourMessages(thread, filteredWindow(), replayCut());
  return { look: (!wrote ? 'silent' : said ? 'live' : 'quiet') as 'live' | 'quiet' | 'silent', forward: forward(g, id) };
}

function talking(g: ThreadsGraph) {
  if (replayCut() !== null) return new Set<string>();
  const said = [...(g.circuitBoard || new Map()).keys()].map((id) => ({ id, n: threadOf(g, id)?.recent || 0 })).filter((t) => t.n > 0);
  const golden = [...(g.circuitGoldIds || (g.circuitRings || new Map()).keys())].filter((id) => goldLook(g, id).look !== 'silent');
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
  g.circuitShown = new Set([...(g.circuitBoard || new Map()).keys(), ...(g.circuitRings || new Map()).keys()]);
  if (!g.netEnds) readNets(g);
  drawRings(scene, (id) => goldLook(g, id));
  const hidden = [...g.aviz.keys()].filter((id) => shownOf(id) <= 0.5).join();
  const sig = [paletteScene().version, g.circuitStamp, g.hlNode?.id, replayCut(), hidden].join('|');
  if (sig === g.circuitLinesSig) return;
  g.circuitLinesSig = sig;
  readNets(g);
  g.circuitTalking = talking(g);
  discard(scene, g.circuitLines);
  // Silent tracks first so live tracks draw on top.
  g.circuitLines = circuitTracks(g as unknown as Parameters<typeof circuitTracks>[0], V as unknown as Parameters<typeof circuitTracks>[1], { forward: (id: string) => forward(g, id),
    said: (id: string) => hourMessages(threadOf(g, id), filteredWindow(), replayCut()) }) as unknown as MeshLike[];
  for (const m of g.circuitLines) scene.add(m);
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
  discard(scene, g.circuitMessages);
  g.circuitMessages = [];
  const { message, invite } = paletteScene();
  for (const { thread, invite: guest } of waiting) {
    const at = standOf(thread);
    if (!at || !g.nodes.has(thread) || shownOf(thread) <= 0.5) continue;
    const { hole, crown, heart } = heldOf(at, pulse, CIRCUIT_HELD, 48);
    const around = guest ? invite.electron.lueur : g.ringColors?.get(thread) || message.heart;
    g.circuitMessages.push(faded(V, hole, message.shade, 5), faded(V, crown, around, 5.2), faded(V, heart, message.heart, 5.5));
  }
  g.circuitCarried = new Set(); // wires carrying an active message render at full opacity
  for (const x of active) {
    const l = g.links.get(x.lien);
    if (!l || linkShown(l) < 1) continue;
    const id = l.target.id, ground = g.circuitWays?.get(`${id}|${l.source.id}`), gold = ground ? null : goldWay(l.source as unknown as Parameters<typeof goldWay>[0], id);
    const way = ground ? ground.map((p: { x: number; z: number }) => ({ x: p.x, y: MESSAGE_LIFT, z: p.z })) : gold?.way || [];
    const who = (g.netEnds?.get(id)?.size || 0) + (g.circuitGoldIds?.has(id) ? 1 : 0);
    const width = ground ? Math.max(DROP_LEAST, circuitTrackWidth(who)) : gold?.width || 0;
    if (gold) g.circuitCarried.add(`${id}|${l.source.id}`);
    const made = dropOf(way, x.p, x.sens === 'livraison' ? -1 : 1, width, !ground);
    if (made) g.circuitMessages.push(faded(V, made.shade, message.shade, 5), faded(V, made.drop, message.heart, 5.5));
  }
  for (const mesh of g.circuitMessages) scene.add(mesh);
}
