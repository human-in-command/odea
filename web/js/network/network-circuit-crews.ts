import { h } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { graph } from './network-graph.ts';
import { paletteScene } from './network-palette.ts';
import { rendered } from './network-renders.ts';
import { replayCut } from './network-timeline.ts';
import { releaseLater } from './network-release.ts';
import { G5, columnHead } from './network-g5-measures-pure.ts';
import { BLOCK_HEIGHT } from './network-circuit-size-pure.ts';
import { placeWidth } from './network-circuit-places-pure.ts';
import { groundRing } from './network-circuit-threads-pure.ts';
import { repoG5 } from './network-g5-facts.ts';
import { currentZone } from './network-zone.ts';
import { passes } from './network-sieve.ts';
import { currentCircuitCrews } from './network-circuit-crews-data.ts';
import { resolveCircuitCrews } from './network-circuit-crews-pure.ts';
import type {
  CircuitIslandInput,
  CircuitSessionInput,
  CrewOverlayPlan,
} from './network-circuit-crews-pure.ts';
import {
  CREW_AUTHORITY_Y,
  CREW_BRACKET_Y,
  CREW_COLLAR_Y,
  CREW_LEADER_FLOAT_LIFT,
  CREW_WIREFRAME_BASE_Y,
  bracketCurvePoints,
  dashedLineTriangles,
  leaderRingGeometrySpec,
  placeCrewDomLabels,
  ribbonTriangles,
  wireframeCylinderTriangles,
} from './network-circuit-crews-geo-pure.ts';
import type { CrewDomLabelInput } from './network-circuit-crews-geo-pure.ts';
import type { Box } from './network-view-names-pure.ts';

interface CrewVec3 {
  x: number;
  y: number;
  z: number;
  set(x: number, y: number, z: number): CrewVec3;
  project(cam: unknown): CrewVec3;
}

interface CrewObj3D {
  geometry?: { dispose(): void };
  material?: { dispose(): void };
  children?: CrewObj3D[];
  position: { x: number; y: number; z: number; set(x: number, y: number, z: number): void };
  rotation: { x: number; y: number; z: number };
  renderOrder: number;
  frustumCulled: boolean;
  raycast: () => void;
  add(...args: CrewObj3D[]): void;
}

interface CrewThree {
  BufferGeometry: new () => { setAttribute(name: string, attr: unknown): void; dispose(): void };
  Float32BufferAttribute: new (arr: number[], size: number) => unknown;
  MeshBasicMaterial: new (opts: Record<string, unknown>) => { dispose(): void };
  TorusGeometry: new (r: number, tube: number, radialSegs: number, tubularSegs: number) => { dispose(): void };
  Mesh: new (g: unknown, m: unknown) => CrewObj3D;
  Group: new () => CrewObj3D;
  Color: new (c: unknown) => unknown;
  Vector3: new () => CrewVec3;
  DoubleSide: unknown;
}

interface CrewSceneNode {
  id: string;
  x?: number;
  y?: number;
  z?: number;
  __width?: number;
  sess?: { session_id?: number; repo?: string | null } | null;
}

interface CrewSceneGraph {
  V: { THREE: CrewThree } | null;
  G: { scene(): { add(o: unknown): void; remove(o: unknown): void } } | null;
  g5?: { islands?: Array<{ repo: string; x: number; z: number; R: number }> } | null;
  nodes: Map<string, CrewSceneNode>;
  aviz: Map<string, { n: CrewSceneNode; grp: { visible: boolean }; veiled?: boolean }>;
  labels?: Map<string, HTMLElement & { __on?: boolean; __size?: { w: number; h: number } }>;
  labelLayer?: HTMLElement | null;
}

interface CrewTokens {
  version: number;
  stroke: string;
  ring: string;
  line: string;
}

interface LeaderRingEntry {
  group: CrewObj3D;
  nodeId: string | null;
  baseH: number;
  fallbackX: number;
  fallbackZ: number;
}

type CrewLabelEl = HTMLElement & {
  __crewSize?: { text: string; w: number; h: number };
  __crewOn?: boolean;
};

const BRACKET_WIDTH = 2.1;
const AUTHORITY_WIDTH = 0.85;
const AUTHORITY_DASH = 2.3;
const AUTHORITY_GAP = 3.2;

let cachedTokens: CrewTokens | null = null;
let builtSig = '';
let builtGroup: CrewObj3D | null = null;
let builtLeaderRings: LeaderRingEntry[] = [];
let currentPlan: CrewOverlayPlan = { crews: [] };
const crewLabelEls = new Map<string, CrewLabelEl>();

function readCrewTokens(): CrewTokens {
  const P = paletteScene();
  if (cachedTokens && cachedTokens.version === P.version) return cachedTokens;
  const cs = getComputedStyle(document.documentElement);
  const read = (name: string) => cs.getPropertyValue(name).trim();
  const fallback = P.gris;
  const stroke = read('--view-crew-stroke') || fallback;
  const ring = read('--view-crew-ring') || stroke;
  const line = read('--view-crew-line') || stroke;
  cachedTokens = { version: P.version, stroke, ring, line };
  return cachedTokens;
}

function disposeObj(obj: CrewObj3D): void {
  if (obj.children) {
    for (const child of obj.children) disposeObj(child);
  }
  obj.geometry?.dispose();
  if (obj.material) releaseLater(obj.material);
}

function clearMeshes(): void {
  const g = graph as unknown as CrewSceneGraph;
  if (builtGroup && g.G) {
    g.G.scene().remove(builtGroup);
  }
  if (builtGroup) disposeObj(builtGroup);
  builtGroup = null;
  builtLeaderRings = [];
  builtSig = '';
}

function clearLabels(): void {
  for (const el of crewLabelEls.values()) el.remove();
  crewLabelEls.clear();
}

export function clearCircuitCrews(): void {
  clearMeshes();
  clearLabels();
  currentPlan = { crews: [] };
  cachedTokens = null;
}

function makeTriMesh(
  T: CrewThree,
  vertices: number[],
  color: string,
  opacity: number,
  order: number,
): CrewObj3D | null {
  if (!vertices.length) return null;
  const geo = new T.BufferGeometry();
  geo.setAttribute('position', new T.Float32BufferAttribute(vertices, 3));
  const mat = new T.MeshBasicMaterial({
    color: new T.Color(color),
    transparent: true,
    opacity,
    depthWrite: false,
    side: T.DoubleSide,
    forceSinglePass: true,
  });
  const mesh = new T.Mesh(geo, mat);
  mesh.raycast = () => {};
  mesh.frustumCulled = false;
  mesh.renderOrder = order;
  return mesh;
}

function buildPlanAndSig(g: CrewSceneGraph): { sig: string; plan: CrewOverlayPlan } | null {
  const snap = currentCircuitCrews();
  if (!snap.crews.length) return null;
  const rawIslands = g.g5?.islands;
  if (!rawIslands || !rawIslands.length) return null;

  const islands: CircuitIslandInput[] = rawIslands.map((il) => ({
    repo: il.repo,
    x: il.x,
    z: il.z,
    R: il.R,
  }));

  const lift = columnHead(0).ts * 0.42;
  const sessions: CircuitSessionInput[] = [];
  const sessSigParts: string[] = [];
  for (const v of g.aviz.values()) {
    const n = v.n;
    const sid = n.sess?.session_id;
    if (typeof sid !== 'number' || !Number.isFinite(n.x) || !Number.isFinite(n.z)) continue;
    const visible = Boolean(v.grp.visible && !v.veiled && passes(n.id));
    const r = G5.columnRadius * (n.__width || placeWidth(0));
    const h = Math.max(BLOCK_HEIGHT, (Number.isFinite(n.y) ? (n.y as number) : lift + BLOCK_HEIGHT) - lift);
    const repo = repoG5(n);
    sessions.push({
      nodeId: n.id,
      sessionId: sid,
      repo,
      x: n.x as number,
      z: n.z as number,
      r,
      h,
      visible,
    });
    if (visible) sessSigParts.push(`${sid}:${(n.x as number).toFixed(1)},${(n.z as number).toFixed(1)},${r.toFixed(1)}`);
  }

  const islandSig = islands.map((il) => `${il.repo}:${il.x.toFixed(1)},${il.z.toFixed(1)},${il.R.toFixed(1)}`).join('|');
  const sig = `${paletteScene().version}|${snap.version}|${islandSig}|${sessSigParts.join('|')}`;
  if (sig === builtSig) return { sig, plan: currentPlan };

  const plan = resolveCircuitCrews(snap.crews, islands, sessions, snap.projects);
  return { sig, plan };
}

function syncLeaderHeights(g: CrewSceneGraph): void {
  if (!builtLeaderRings.length) return;
  const lift = columnHead(0).ts * 0.42;
  for (const entry of builtLeaderRings) {
    const n = entry.nodeId ? g.nodes.get(entry.nodeId) : null;
    if (n && Number.isFinite(n.x) && Number.isFinite(n.z)) {
      const h = Math.max(BLOCK_HEIGHT, (Number.isFinite(n.y) ? (n.y as number) : lift + entry.baseH) - lift);
      entry.group.position.set(n.x as number, h + CREW_LEADER_FLOAT_LIFT, n.z as number);
    } else {
      entry.group.position.set(entry.fallbackX, Math.max(2, entry.baseH) + CREW_LEADER_FLOAT_LIFT, entry.fallbackZ);
    }
  }
}

export function drawCircuitCrews(): void {
  const g = graph as unknown as CrewSceneGraph;
  const scene = g.G && g.G.scene();
  const T = g.V?.THREE;
  if (!scene || !T || rendered().partition || replayCut() !== null) {
    if (builtGroup || crewLabelEls.size) clearCircuitCrews();
    return;
  }

  const built = buildPlanAndSig(g);
  if (!built || !built.plan.crews.length) {
    if (builtGroup || crewLabelEls.size) clearCircuitCrews();
    return;
  }

  if (built.sig === builtSig) {
    syncLeaderHeights(g);
    return;
  }

  clearMeshes();
  builtSig = built.sig;
  currentPlan = built.plan;

  const P = paletteScene();
  const tokens = readCrewTokens();
  const root = new T.Group();
  root.raycast = () => {};

  const bracketVerts: number[] = [];
  const collarVerts: number[] = [];
  const authorityVerts: number[] = [];
  const wireframeVerts: number[] = [];
  const leaders: LeaderRingEntry[] = [];

  for (const crew of currentPlan.crews) {
    for (const side of ['left', 'right'] as const) {
      const pts = bracketCurvePoints(crew.bounds, side);
      bracketVerts.push(...ribbonTriangles(pts, BRACKET_WIDTH, CREW_BRACKET_Y));
    }

    for (const line of crew.authorityLines) {
      authorityVerts.push(
        ...dashedLineTriangles(
          line.from,
          line.to,
          CREW_AUTHORITY_Y,
          AUTHORITY_WIDTH,
          AUTHORITY_DASH,
          AUTHORITY_GAP,
          line.fromRadius * 0.4,
          line.toRadius * 0.4,
        ),
      );
    }

    for (const empty of crew.emptySeats) {
      wireframeVerts.push(...wireframeCylinderTriangles(empty.x, empty.z, empty.r, empty.h, CREW_WIREFRAME_BASE_Y));
    }

    for (const leader of crew.leaders) {
      const spec = leaderRingGeometrySpec(leader.r, leader.h);
      collarVerts.push(
        ...groundRing({ x: leader.x, z: leader.z }, spec.collarOuter, CREW_COLLAR_Y, spec.collarInner / spec.collarOuter, 48),
      );

      const ringGrp = new T.Group();
      ringGrp.raycast = () => {};
      const torus = new T.Mesh(
        new T.TorusGeometry(spec.ringRadius, spec.tubeRadius, 12, 48),
        new T.MeshBasicMaterial({
          color: new T.Color(tokens.ring),
          transparent: true,
          opacity: 0.96,
          depthWrite: false,
        }),
      );
      torus.rotation.x = Math.PI / 2;
      torus.raycast = () => {};
      torus.frustumCulled = false;
      torus.renderOrder = 7;
      ringGrp.add(torus);

      const fillMesh = makeTriMesh(
        T,
        groundRing({ x: 0, z: 0 }, spec.fillRadius, 0, 0, 40),
        tokens.ring,
        P.clair ? 0.14 : 0.10,
        6.8,
      );
      if (fillMesh) ringGrp.add(fillMesh);

      ringGrp.position.set(leader.x, spec.floatY, leader.z);
      root.add(ringGrp);
      leaders.push({
        group: ringGrp,
        nodeId: leader.nodeId,
        baseH: leader.h,
        fallbackX: leader.x,
        fallbackZ: leader.z,
      });
    }
  }

  const bracketMesh = makeTriMesh(T, bracketVerts, tokens.stroke, P.clair ? 0.88 : 0.92, 0.6);
  const authorityMesh = makeTriMesh(T, authorityVerts, tokens.line, P.clair ? 0.72 : 0.78, 0.65);
  const collarMesh = makeTriMesh(T, collarVerts, tokens.stroke, P.clair ? 0.82 : 0.85, 0.7);
  const wireframeMesh = makeTriMesh(T, wireframeVerts, tokens.stroke, P.clair ? 0.92 : 0.94, 4);

  if (bracketMesh) root.add(bracketMesh);
  if (authorityMesh) root.add(authorityMesh);
  if (collarMesh) root.add(collarMesh);
  if (wireframeMesh) root.add(wireframeMesh);

  scene.add(root);
  builtGroup = root;
  builtLeaderRings = leaders;
  syncLeaderHeights(g);
}

function measureCrewLabel(el: CrewLabelEl, text: string): { w: number; h: number } {
  if (el.__crewSize && el.__crewSize.text === text) return el.__crewSize;
  const w = el.offsetWidth || Math.max(44, text.length * 7 + 16);
  const hPx = el.offsetHeight || 20;
  el.__crewSize = { text, w, h: hPx };
  return el.__crewSize;
}

function ensureCrewLabel(layer: HTMLElement, id: string, cls: string, text: string): CrewLabelEl {
  let el = crewLabelEls.get(id);
  if (!el) {
    el = h('span', { class: cls, text }) as CrewLabelEl;
    layer.appendChild(el);
    crewLabelEls.set(id, el);
  } else if (el.textContent !== text) {
    el.textContent = text;
    el.__crewSize = undefined;
  }
  return el;
}

function readActiveLabelBoxes(g: CrewSceneGraph): Box[] {
  const out: Box[] = [];
  if (!g.labels) return out;
  for (const el of g.labels.values()) {
    if (!el.__on || el.classList.contains('off') || el.style.opacity === '0') continue;
    const match = /translate\((-?\d+(?:\.\d+)?)px,\s*(-?\d+(?:\.\d+)?)px\)/.exec(el.style.transform || '');
    if (!match) continue;
    const cx = Number(match[1]);
    const bottomY = Number(match[2]);
    const w = el.__size?.w || el.offsetWidth || 60;
    const hPx = el.__size?.h || el.offsetHeight || 18;
    out.push({ x: cx - w / 2, y: bottomY - hPx, w, h: hPx });
  }
  return out;
}

export function placeCircuitCrewLabels(
  cam: unknown,
  width: number,
  height: number,
  plates: readonly { g: number; d: number; h2: number; b: number }[],
): void {
  const g = graph as unknown as CrewSceneGraph;
  const layer = g.labelLayer;
  const T = g.V?.THREE;
  if (!layer || !T || rendered().partition || replayCut() !== null || !currentPlan.crews.length) {
    if (crewLabelEls.size) clearLabels();
    return;
  }

  const at = new T.Vector3();
  const project = (x: number, y: number, z: number) => {
    at.set(x, y, z).project(cam);
    return {
      x: ((at.x + 1) / 2) * width,
      y: ((1 - at.y) / 2) * height,
      ahead: at.z < 1,
    };
  };

  const keptIds = new Set<string>();
  const inputs: CrewDomLabelInput[] = [];
  const elById = new Map<string, CrewLabelEl>();

  for (const crew of currentPlan.crews) {
    const badgeId = `crew:${crew.crewId}:badge`;
    const badgeText = tp('net.crew_badge', { occupied: crew.occupiedCount, total: crew.totalCount });
    const badgeEl = ensureCrewLabel(layer, badgeId, 'glabel crew-badge', badgeText);
    keptIds.add(badgeId);
    elById.set(badgeId, badgeEl);
    const badgeSize = measureCrewLabel(badgeEl, badgeText);
    const bp = project(crew.badgeAnchor.x, CREW_BRACKET_Y, crew.badgeAnchor.z);
    inputs.push({
      id: badgeId,
      kind: 'badge',
      anchorX: bp.x,
      anchorY: bp.y,
      topY: bp.y,
      bottomY: bp.y,
      w: badgeSize.w,
      h: badgeSize.h,
      ahead: bp.ahead,
    });

    for (const empty of crew.emptySeats) {
      const seatEl = ensureCrewLabel(layer, empty.id, 'glabel crew-seat-empty', empty.seatName);
      keptIds.add(empty.id);
      elById.set(empty.id, seatEl);
      const seatSize = measureCrewLabel(seatEl, empty.seatName);
      const top = project(empty.x, CREW_WIREFRAME_BASE_Y + empty.h, empty.z);
      const bottom = project(empty.x, CREW_WIREFRAME_BASE_Y, empty.z);
      inputs.push({
        id: empty.id,
        kind: 'seat',
        anchorX: (top.x + bottom.x) / 2,
        anchorY: (top.y + bottom.y) / 2,
        topY: Math.min(top.y, bottom.y),
        bottomY: Math.max(top.y, bottom.y),
        w: seatSize.w,
        h: seatSize.h,
        ahead: top.ahead && bottom.ahead,
      });
    }
  }

  for (const [id, el] of crewLabelEls) {
    if (!keptIds.has(id)) {
      el.remove();
      crewLabelEls.delete(id);
    }
  }

  const obstacles: Box[] = [
    ...plates.map((p) => ({ x: p.g, y: p.h2, w: p.d - p.g, h: p.b - p.h2 })),
    ...readActiveLabelBoxes(g),
  ];
  const zone = currentZone(width, height);
  const placed = placeCrewDomLabels(inputs, { width, height, zoneTop: zone.haut, zoneBottom: zone.bas }, obstacles);

  for (const p of placed) {
    const el = elById.get(p.id);
    if (!el) continue;
    if (el.__crewOn !== p.visible) {
      el.__crewOn = p.visible;
      el.classList.toggle('off', !p.visible);
    }
    if (p.visible) {
      const transform = `translate(${Math.round(p.x)}px, ${Math.round(p.y)}px) translate(-50%, -100%)`;
      if (el.style.transform !== transform) el.style.transform = transform;
    }
  }
}

if (typeof addEventListener === 'function') {
  addEventListener('odea:lang', () => {
    for (const el of crewLabelEls.values()) el.__crewSize = undefined;
    graph.boucle?.reveiller();
  });
}
