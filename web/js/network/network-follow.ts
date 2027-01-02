
import { $ } from '../core/core.ts';
import { PLATE_MIN_PX, repoG5 } from './network-g5-facts.ts';
import { currentZone } from './network-zone.ts';
import { sceneGraph } from './network-facts.ts';
import { rendered } from './network-renders.ts';
import { viewZoomedIn } from './network-circuit-heads.ts';
import { circuitPlateScale, circuitProjectPolicy } from './network-circuit-names-pure.ts';
import { TEAM_SPOTS, boxesMeet, circuitSlot, platesLift, shiftInside } from './network-labels-pure.ts';
import { towerBoxes } from './network-circuit-pick.ts';

const PHONE_VIEW_PX = 600, PHONE_PLATE = 0.6;

export type Rect = { g: number; d: number; h2: number; b: number };
export type Ellipse = { repo: string; cx: number; cy: number; rx: number; ry: number };

interface FollowVec3 {
  x: number;
  y: number;
  z: number;
  set(x: number, y: number, z: number): FollowVec3;
  copy(v: unknown): FollowVec3;
  setFromMatrixColumn(m: unknown, idx: number): FollowVec3;
  lengthSq(): number;
  normalize(): FollowVec3;
  addScaledVector(v: FollowVec3, s: number): FollowVec3;
  project(cam: FollowCam): FollowVec3;
}
interface FollowCam {
  matrixWorld: unknown;
  position: { x: number; y: number; z: number };
  getWorldDirection(v: FollowVec3): FollowVec3;
}
interface FollowSprite {
  visible: boolean;
  renderOrder?: number;
  userData: { quarter: { id: unknown; aStart: number; aEnd: number; rOut: number } };
  position: { set(x: number, y: number, z: number): void };
  scale: { set(x: number, y: number, z: number): void };
  center: { x: number; set(x: number, y: number): void };
  material: { visible: boolean; opacity: number };
}
interface FollowIsland {
  il?: { repo: string; x: number; z: number; R: number; fade?: number; working?: number; n?: number; members?: string[] } | null;
  grp: { visible: boolean };
  plaque: FollowSprite;
  w: number;
  h: number;
  opacities?: Array<[unknown, number]>;
  sieveFade?: number;
  onScreen?: Rect | null;
}
interface FollowG5 {
  islands?: Array<{ R: number; x: number; z: number }>;
  b2?: { orgR: number; rOut: number; quarters: Array<{ aMid: number; name?: string }> };
}
interface FollowGraph {
  V: { THREE: { Vector3: new () => FollowVec3 } };
  g5?: FollowG5;
  nodes: Map<string, { invite?: boolean; __g5?: { x: number; z: number }; sess?: { recent?: number; work_half_hours?: number[] } | null }>;
  b2Badges?: Array<{ sprite: FollowSprite; w: number; h: number }>;
  iles: FollowIsland[];
  visibleProjects?: number;
  hoverRepo?: string | null;
  hoverNode?: Parameters<typeof repoG5>[0] | null;
  hlNode?: Parameters<typeof repoG5>[0] | null;
  lastEllipses?: Ellipse[];
  host?: HTMLElement | null;
  b2OrgEl?: HTMLElement | null;
}

const teamSpots = new Map<unknown, number>();

interface CachedRect { left: number; right: number; top: number; bottom: number; width: number; height: number }
type SizedOrgEl = HTMLElement & { __orgSize?: { text: string; gen: number; w: number; h: number } };

let rectDirty = true;
let orgResizeGen = 0;
let resizeWired = false;
let rectObserver: ResizeObserver | null = null;
let observedHost: HTMLElement | null = null;
let observedDock: Element | null = null;
let cachedDockKey = '';
let cachedHostRect: CachedRect | null = null;
let cachedDockRect: CachedRect | null = null;

function markRectsDirty() {
  rectDirty = true;
  orgResizeGen += 1;
}

function ensureRectWatch(host: HTMLElement | null, dock: Element | null) {
  if (!resizeWired && typeof window !== 'undefined' && typeof window.addEventListener === 'function') {
    resizeWired = true;
    window.addEventListener('resize', markRectsDirty);
  }
  if (observedHost === host && observedDock === dock) return;
  rectDirty = true;
  observedHost = host;
  observedDock = dock;
  if (rectObserver) {
    rectObserver.disconnect();
    rectObserver = null;
  }
  if (typeof ResizeObserver === 'function' && (host || dock)) {
    rectObserver = new ResizeObserver(markRectsDirty);
    if (host) rectObserver.observe(host);
    if (dock) rectObserver.observe(dock);
  }
}

function dockObstacle(host: HTMLElement | null | undefined, wL: number, hPx: number): { rect: Rect; rightEdge: number } | null {
  const dock = document.querySelector('#view-reseau .ov-sharing-dock');
  ensureRectWatch(host || null, dock || null);
  const el = dock as HTMLElement | null;
  if (!host || !el || el.hidden || el.closest('[hidden]')) return null;
  const key = `${el.hidden}|${el.dataset?.open ?? ''}|${el.dataset?.renderSig ?? ''}|${wL}|${hPx}`;
  if (rectDirty || cachedDockKey !== key || !cachedHostRect || !cachedDockRect) {
    cachedHostRect = host.getBoundingClientRect();
    cachedDockRect = el.getBoundingClientRect();
    cachedDockKey = key;
    rectDirty = false;
  }
  if (cachedDockRect.width > 0 && cachedDockRect.height > 0) {
    const g = cachedDockRect.left - cachedHostRect.left;
    return {
      rect: { g, d: cachedDockRect.right - cachedHostRect.left, h2: cachedDockRect.top - cachedHostRect.top, b: cachedDockRect.bottom - cachedHostRect.top },
      rightEdge: g,
    };
  }
  return null;
}

function orgSizeOf(el: SizedOrgEl): { w: number; h: number } {
  const text = el.textContent || '';
  if (el.__orgSize && el.__orgSize.text === text && el.__orgSize.gen === orgResizeGen) return el.__orgSize;
  const rawW = el.offsetWidth, rawH = el.offsetHeight;
  const size = { text, gen: orgResizeGen, w: rawW || 120, h: rawH || 18 };
  if (rawW > 0 && rawH > 0) el.__orgSize = size;
  return size;
}

function placeTeams(
  out: { obstacles: Rect[] },
  screen: (v: FollowVec3) => { x: number; y: number; z: number },
  screenTop: FollowVec3,
  rightEdge: number,
  zone: { haut: number; bas: number },
  hPx: number,
  towers: Rect[],
) {
  const V = (sceneGraph() as unknown as FollowGraph).V, p = new V.THREE.Vector3();
  for (const b of (sceneGraph() as unknown as FollowGraph).b2Badges || []) {
    if (!b.sprite.visible) continue;
    const q = b.sprite.userData.quarter, far = q.rOut + 14;
    const spots = TEAM_SPOTS.map((share) => {
      const a = q.aStart + (q.aEnd - q.aStart) * share, x = Math.cos(a) * far, z = Math.sin(a) * far;
      const at = screen(p.set(x, 2, z)), top = screen(p.set(x, 2, z).addScaledVector(screenTop, b.h));
      const h0 = Math.abs(at.y - top.y), k = h0 > 0 && h0 < PLATE_MIN_PX ? PLATE_MIN_PX / h0 : 1;
      const hp = h0 * k, wp = hp * b.w / b.h, side = 0.5 - 0.5 * Math.cos(a);
      // Nudge edge-clipping labels back inside the viewport.
      const { dx } = shiftInside({ g: at.x - wp * side, d: at.x + wp * (1 - side), h2: 0, b: 0 }, 4, rightEdge - 4, 0, 0);
      const center = side - dx / wp;
      return { x, z, k, center, ahead: at.z <= 1 && Math.abs(dx) < wp,
        rect: { g: at.x - wp * center, d: at.x + wp * (1 - center), h2: at.y - hp / 2, b: at.y + hp / 2 } };
    });
    const i = circuitSlot(spots.length, teamSpots.get(q.id)!, [(n: number) => {
      const { ahead, rect } = spots[n];
      return ahead && rect.h2 >= zone.haut + 4 && rect.b <= hPx * 2 - zone.bas - 4
        && !out.obstacles.some((o) => boxesMeet(rect, o)) && !towers.some((o) => boxesMeet(rect, o));
    }]);
    teamSpots.set(q.id, i);
    b.sprite.material.visible = i >= 0;
    if (i < 0) continue;
    const { x, z, k, center, rect } = spots[i];
    b.sprite.position.set(x, 2, z);
    b.sprite.scale.set(b.w * k, b.h * k, 1);
    b.sprite.center.x = center;
    out.obstacles.push(rect);
  }
}

function placePlates(
  cam: FollowCam,
  screen: (v: FollowVec3) => { x: number; y: number; z: number },
  right: FollowVec3,
  before: FollowVec3,
  screenTop: FollowVec3,
  wL: number,
  out: { ellipses: Ellipse[]; obstacles: Rect[] },
) {
  const V = (sceneGraph() as unknown as FollowGraph).V, p = new V.THREE.Vector3(), q = new V.THREE.Vector3();
  const plates: Array<{ o: FollowIsland; h: number; compact: boolean; rect: Rect }> = [];
  const projectCount = (sceneGraph() as unknown as FollowGraph).iles.filter((o) => o.il && o.grp.visible).length;
  (sceneGraph() as unknown as FollowGraph).visibleProjects = projectCount;
  const isCircuit = !rendered().partition;
  const zoomed = viewZoomedIn();
  const hoverRepo = (sceneGraph() as unknown as FollowGraph).hoverRepo || null;
  const hoverNodeRepo = (sceneGraph() as unknown as FollowGraph).hoverNode ? repoG5((sceneGraph() as unknown as FollowGraph).hoverNode!) : null;
  const chosenRepo = (sceneGraph() as unknown as FollowGraph).hlNode ? repoG5((sceneGraph() as unknown as FollowGraph).hlNode!) : null;
  for (const o of (sceneGraph() as unknown as FollowGraph).iles) {
    if (!o.il || !o.grp.visible) continue;
    o.onScreen = null;
    const { il: island } = o;
    let dx = cam.position.x - island.x, dz = cam.position.z - island.z;
    const dl = Math.hypot(dx, dz) || 1; dx /= dl; dz /= dl;
    o.plaque.position.set(island.x + dx * island.R, 0.5, island.z + dz * island.R);
    const c = screen(p.set(island.x, 0, island.z));
    if (c.z > 1) continue;
    const a = screen(q.set(island.x + right.x * island.R, 0, island.z + right.z * island.R));
    const b = screen(q.set(island.x + before.x * island.R, 0, island.z + before.z * island.R));
    out.ellipses.push({ repo: island.repo, cx: c.x, cy: c.y, rx: Math.hypot(a.x - c.x, a.y - c.y), ry: Math.abs(b.y - c.y) });
    const pb = screen(p.copy(o.plaque.position));
    const ph = screen(q.copy(o.plaque.position).addScaledVector(screenTop, o.h));
    const least = wL < PHONE_VIEW_PX ? PLATE_MIN_PX * PHONE_PLATE : PLATE_MIN_PX;
    const hasRecent = (island.members || []).some((id) => {
      const s = (sceneGraph() as unknown as FollowGraph).nodes.get(id)?.sess;
      return !!s && ((s.recent || 0) > 0 || (s.work_half_hours?.slice(-2).some((w) => w > 0) ?? false));
    });
    const hovered = island.repo === hoverRepo || island.repo === hoverNodeRepo || island.repo === chosenRepo;
    const policy = circuitProjectPolicy({
      circuit: isCircuit,
      projectCount,
      zoomed,
      hovered,
      working: island.working || 0,
      n: island.n ?? island.members?.length ?? 0,
      recent: hasRecent,
    });
    const h0 = Math.abs(pb.y - ph.y), k = circuitPlateScale(h0, least, policy.compact);
    o.plaque.scale.set(o.w * k, o.h * k, 1);
    o.plaque.renderOrder = hovered ? 12 : policy.compact ? 9 : 10;
    if (o.plaque.material) {
      const plaqueBase = (o.opacities || []).find(([m]) => m === o.plaque.material)?.[1] ?? 1;
      o.plaque.material.opacity = plaqueBase * (island.fade ?? 1) * (o.sieveFade ?? 1) * policy.opacityScale;
    }
    const hp = h0 * k, wp = hp * o.w / o.h;
    plates.push({ o, h: hp, compact: policy.compact, rect: { g: pb.x - wp / 2, d: pb.x + wp / 2, h2: pb.y - hp, b: pb.y } });
  }
  (sceneGraph() as unknown as FollowGraph).lastEllipses = out.ellipses;
  const lifts = platesLift(plates.map((x) => x.rect), 8, plates.map((x) => x.compact));
  plates.forEach(({ o, h, rect }, i) => {
    const lift = lifts[i] || 0;
    o.plaque.center.set(0.5, lift && h > 0 ? -lift / h : 0);
    o.onScreen = { g: rect.g, d: rect.d, h2: rect.h2 - lift, b: rect.b - lift };
    out.obstacles.push(o.onScreen);
  });
}

export function followIslands(cam: FollowCam, hPx: number, wL: number): { ellipses: Ellipse[]; obstacles: Rect[] } {
  const out: { ellipses: Ellipse[]; obstacles: Rect[] } = { ellipses: [], obstacles: [] };
  if (!(sceneGraph() as unknown as FollowGraph).iles || !(sceneGraph() as unknown as FollowGraph).iles.length) return out;
  const V = (sceneGraph() as unknown as FollowGraph).V, p = new V.THREE.Vector3();
  const screen = (v: FollowVec3) => { v.project(cam); return { x: ((v.x + 1) / 2) * wL, y: ((1 - v.y) / 2) * hPx * 2, z: v.z }; };
  const right = new V.THREE.Vector3().setFromMatrixColumn(cam.matrixWorld, 0); right.y = 0; right.normalize();
  const screenTop = new V.THREE.Vector3().setFromMatrixColumn(cam.matrixWorld, 1).normalize();
  const before = cam.getWorldDirection(new V.THREE.Vector3()); before.y = 0;
  if (before.lengthSq() < 1e-6) before.set(0, 0, -1);
  before.normalize();
  placePlates(cam, screen, right, before, screenTop, wL, out);
  // Reserve sharing dock area so labels do not slide underneath.
  const reserved = dockObstacle((sceneGraph() as unknown as FollowGraph).host, wL, hPx);
  let rightEdge = wL;
  if (reserved) {
    out.obstacles.push(reserved.rect);
    rightEdge = reserved.rightEdge;
  }
  placeTeams(out, screen, screenTop, rightEdge, currentZone(wL, hPx * 2), hPx, towerBoxes(wL, hPx * 2));
  const domWrites: Array<{ el: HTMLElement; off: boolean; transform: string }> = [];
  // Position B2 organization title at the back/top of the outer org dotted ring.
  const b2 = (sceneGraph() as unknown as FollowGraph).g5 && (sceneGraph() as unknown as FollowGraph).g5!.b2;
  const orgEl = (sceneGraph() as unknown as FollowGraph).b2OrgEl;
  if (b2 && orgEl) {
    const topPos = p.set(before.x * b2.orgR, 2, before.z * b2.orgR);
    const c = screen(topPos);
    const el = orgEl as SizedOrgEl;
    const { w, h: hh } = orgSizeOf(el);
    const z = currentZone(wL, hPx * 2);
    const x2 = Math.min(Math.max(c.x, w / 2 + 12), wL - w / 2 - 12);
    const y2 = Math.min(Math.max(c.y - 8, z.haut + hh + 6), hPx * 2 - z.bas - 6);
    domWrites.push({
      el,
      off: c.z > 1,
      transform: `translate(${Math.round(x2)}px, ${Math.round(y2)}px) translate(-50%, -100%)`,
    });
    if (c.z <= 1) out.obstacles.push({ g: x2 - w / 2, d: x2 + w / 2, h2: y2 - hh, b: y2 });
  }
  for (const w of domWrites) {
    if (w.el.classList.contains('off') !== w.off) w.el.classList.toggle('off', w.off);
    if (w.el.style.transform !== w.transform) w.el.style.transform = w.transform;
  }
  return out;
}
