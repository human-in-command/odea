import { releaseLater } from './network-release.ts';
import { theHuman } from './network-circuit-human.ts';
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

interface BufferAttrLike {
  array: Float32Array | unknown[];
  needsUpdate?: boolean;
  setUsage?(u: unknown): void;
}
interface MeshLike {
  geometry: {
    dispose(): void;
    setAttribute(name: string, attr: unknown): void;
    setDrawRange?(start: number, count: number): void;
  };
  material: { vertexColors?: boolean; dispose(): void };
  raycast: () => void;
  renderOrder: number;
  frustumCulled?: boolean;
  visible?: boolean;
}
interface SceneLike {
  add(o: unknown): void;
  remove(o: unknown): void;
}
interface ColorRgb { r: unknown; g: unknown; b: unknown }
interface MessageLayer {
  order: number;
  mesh: MeshLike;
  pos: Float32Array;
  col: Float32Array | unknown[];
  posAttr: BufferAttrLike;
  colAttr: BufferAttrLike;
  cap: number;
  used: number;
}
interface MessagePool {
  owner: unknown;
  scene: SceneLike;
  layers: [MessageLayer, MessageLayer, MessageLayer];
}
interface VendorLike {
  THREE: {
    Color: new (c: unknown) => { r: unknown; g: unknown; b: unknown; getHexString(): string };
    BufferGeometry: new () => MeshLike['geometry'];
    Float32BufferAttribute: new (arr: number[] | Float32Array | unknown[], size: number) => BufferAttrLike;
    DynamicDrawUsage?: unknown;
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
  hlNode?: ThreadNode | null;
  nbrs?: Set<string> | null;
  circuitLife?: { reach?: number };
  circuitStamp?: number;
  circuitBoard?: Board | null;
  circuitHubs?: Map<string, At> | null;
  circuitWays?: Map<string, At[]> | null;
  circuitAsk?: { towers: Tower[]; plots: Plot[]; nets: Net[]; how: Record<string, unknown> };
  tidyGlide?: boolean;
  circuitBoardAsked?: string;
  circuitRouter?: ReturnType<typeof trackRouter> | null;
  circuitWaiting?: { asked: string; towers: Tower[]; plots: Plot[]; nets: Net[]; how: Record<string, unknown>; untangle: boolean } | null;
  circuitLaying?: boolean;
  circuitWorker?: ReturnType<typeof tracksWorker> | null;
  circuitDraft?: string | null;
  circuitGoldIds?: Set<string> | null;
  circuitShown?: Set<string>;
  circuitLinesSig?: string;
  circuitLines?: MeshLike[] | null;
  circuitTalking?: Set<string>;
  circuitMessages?: MeshLike[] | null;
  circuitMessagePool?: MessagePool | null;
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

export function askBoard(towers: Tower[], plots: Plot[], untangle = false) {
  const g = graph as unknown as ThreadsGraph;
  const me = theHuman();
  if (me) towers = [...towers, { id: me.id, repo: '', x: 0, z: 0, r: CIRCUIT_HUMAN }];
  const how = me ? { ...CIRCUIT_ROUTING, human: me.id } : {};
  const nets = threadNets();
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
  g.circuitWaiting = { asked: sig, towers, plots, nets, how, untangle };
  if (laborer(g)) sendWaiting(g);
  else g.circuitRouter = trackRouter(towers, plots, nets, g.circuitBoard || new Map(), { ...how, untangle });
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
  if (me) return all.map((n) => (gold.has(n.id) ? { ...n, ends: [...new Set([...n.ends, me.id])].sort() } : n));
  return all.filter((n) => !gold.has(n.id));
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

export function showBoard(asked: string, board: Board) {
  remember(asked, board);
  takeBoard(graph as unknown as ThreadsGraph, board);
}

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
  const g = graph as unknown as ThreadsGraph, hub = g.circuitHubs?.get(id);
  return hub ? { x: hub.x, y: THREAD_LIFT, z: hub.z } : null;
}

function standOnHubs(g: ThreadsGraph) {
  for (const id of (g.circuitHubs || new Map()).keys()) {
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
  const golden = [...(g.circuitGoldIds || [])].filter((id) => goldLook(g, id).look !== 'silent');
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

export function drawCircuitThreads() {
  const g = graph as unknown as ThreadsGraph, V = g.V, scene = g.G && g.G.scene();
  if (!scene) return;
  advanceBoard(g);
  standOnHubs(g);
  reveal.value = g.circuitLife?.reach ?? 1e5;
  for (const v of g.tviz.values()) v.edges.visible = false; // the round replaces the diamond
  g.circuitShown = new Set((g.circuitBoard || new Map()).keys());
  if (!g.netEnds) readNets(g);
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

const MESSAGE_POOL_INIT = 256;

function bindMessageBuffers(V: VendorLike, layer: MessageLayer, cap: number, nonNumericColor: boolean) {
  layer.cap = cap;
  layer.pos = new Float32Array(cap * 3);
  layer.col = nonNumericColor ? new Array(cap * 4).fill(0) : new Float32Array(cap * 4);
  layer.posAttr = new V.THREE.Float32BufferAttribute(layer.pos, 3);
  layer.colAttr = new V.THREE.Float32BufferAttribute(layer.col, 4);
  if (V.THREE.DynamicDrawUsage !== undefined) {
    layer.posAttr.setUsage?.(V.THREE.DynamicDrawUsage);
    layer.colAttr.setUsage?.(V.THREE.DynamicDrawUsage);
  }
  layer.mesh.geometry.setAttribute('position', layer.posAttr);
  layer.mesh.geometry.setAttribute('color', layer.colAttr);
}

function makeMessageLayer(V: VendorLike, order: number): MessageLayer {
  const geometry = new V.THREE.BufferGeometry();
  const material = new V.THREE.MeshBasicMaterial({ color: 0xffffff, opacity: 1,
    transparent: true, depthWrite: false, side: V.THREE.DoubleSide, forceSinglePass: true, vertexColors: true });
  material.vertexColors = true;
  const mesh = new V.THREE.Mesh(geometry, material);
  mesh.raycast = () => {};
  mesh.renderOrder = order;
  mesh.frustumCulled = false;
  mesh.visible = false;
  const layer = { order, mesh, cap: 0, used: 0 } as MessageLayer;
  bindMessageBuffers(V, layer, MESSAGE_POOL_INIT, false);
  geometry.setDrawRange?.(0, 0);
  return layer;
}

function writeMessageLayer(
  V: VendorLike,
  layer: MessageLayer,
  entries: Array<{ strip: Strip; color: ColorRgb }>,
): boolean {
  let verts = 0, nonNumeric = false;
  for (const e of entries) {
    verts += e.strip.alphas.length;
    if (typeof e.color.r !== 'number') nonNumeric = true;
  }
  if (!verts) {
    if (layer.used) {
      layer.pos.fill(0, 0, layer.used * 3);
      layer.used = 0;
    }
    layer.mesh.visible = false;
    layer.mesh.geometry.setDrawRange?.(0, 0);
    return false;
  }
  const needArray = nonNumeric !== Array.isArray(layer.col);
  if (verts > layer.cap || needArray) {
    bindMessageBuffers(V, layer, Math.max(verts, layer.cap * 2, MESSAGE_POOL_INIT), nonNumeric);
    layer.used = 0;
  }
  let p = 0, c = 0;
  const { pos, col } = layer;
  for (const { strip: s, color } of entries) {
    const pts = s.points, al = s.alphas;
    for (let i = 0; i < pts.length; i++) pos[p++] = pts[i];
    for (let i = 0; i < al.length; i++) {
      col[c++] = color.r as number;
      col[c++] = color.g as number;
      col[c++] = color.b as number;
      col[c++] = al[i];
    }
  }
  if (verts < layer.used) pos.fill(0, verts * 3, layer.used * 3);
  layer.used = verts;
  layer.posAttr.needsUpdate = true;
  layer.colAttr.needsUpdate = true;
  layer.mesh.geometry.setDrawRange?.(0, verts);
  layer.mesh.visible = true;
  return true;
}

export function drawCircuitMessages(
  active: { lien: string; sens: string; p: number }[],
  waiting: { thread: string; invite: boolean }[] = [],
  pulse = 1,
) {
  const g = graph as unknown as ThreadsGraph, V = g.V, scene = g.G!.scene();
  if (g.circuitMessagePool && g.circuitMessagePool.owner !== g.G) {
    discard(g.circuitMessagePool.scene, g.circuitMessagePool.layers.map((l) => l.mesh));
    g.circuitMessagePool = null;
  }
  const b5: Array<{ strip: Strip; color: ColorRgb }> = [];
  const b52: Array<{ strip: Strip; color: ColorRgb }> = [];
  const b55: Array<{ strip: Strip; color: ColorRgb }> = [];
  if (waiting.length || active.length) {
    const { message, invite } = paletteScene();
    const shadeCol = new V.THREE.Color(message.shade);
    const heartCol = new V.THREE.Color(message.heart);
    const inviteCol = waiting.length ? new V.THREE.Color(invite.electron.lueur) : null;
    for (const { thread, invite: guest } of waiting) {
      const at = standOf(thread);
      if (!at || !g.nodes.has(thread) || shownOf(thread) <= 0.5) continue;
      const { hole, crown, heart } = heldOf(at, pulse, CIRCUIT_HELD, 48);
      const rawAround = guest ? inviteCol! : g.ringColors?.get(thread);
      const around = !rawAround ? heartCol
        : typeof rawAround === 'object' && 'r' in rawAround ? rawAround : new V.THREE.Color(rawAround);
      b5.push({ strip: hole, color: shadeCol });
      b52.push({ strip: crown, color: around });
      b55.push({ strip: heart, color: heartCol });
    }
    for (const x of active) {
      const l = g.links.get(x.lien);
      if (!l || linkShown(l) < 1) continue;
      const id = l.target.id, ground = g.circuitWays?.get(`${id}|${l.source.id}`);
      const way = ground ? ground.map((p: { x: number; z: number }) => ({ x: p.x, y: MESSAGE_LIFT, z: p.z })) : [];
      const who = (g.netEnds?.get(id)?.size || 0) + (g.circuitGoldIds?.has(id) ? 1 : 0);
      const width = ground ? Math.max(DROP_LEAST, circuitTrackWidth(who)) : 0;
      const made = dropOf(way, x.p, x.sens === 'livraison' ? -1 : 1, width, !ground);
      if (made) {
        b5.push({ strip: made.shade, color: shadeCol });
        b55.push({ strip: made.drop, color: heartCol });
      }
    }
  }
  if (!b5.length && !b52.length && !b55.length) {
    if (g.circuitMessagePool) {
      for (const layer of g.circuitMessagePool.layers) writeMessageLayer(V, layer, []);
    }
    g.circuitMessages = [];
    return;
  }
  if (!g.circuitMessagePool) {
    const layers: [MessageLayer, MessageLayer, MessageLayer] = [
      makeMessageLayer(V, 5),
      makeMessageLayer(V, 5.2),
      makeMessageLayer(V, 5.5),
    ];
    for (const l of layers) scene.add(l.mesh);
    g.circuitMessagePool = { owner: g.G, scene, layers };
  }
  const [l5, l52, l55] = g.circuitMessagePool.layers;
  writeMessageLayer(V, l5, b5);
  writeMessageLayer(V, l52, b52);
  writeMessageLayer(V, l55, b55);
  g.circuitMessages = g.circuitMessagePool.layers.filter((l) => l.mesh.visible).map((l) => l.mesh);
}
