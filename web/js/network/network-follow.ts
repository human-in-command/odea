
import { $ } from '../core/core.ts';
import { PLATE_MIN_PX, repoG5 } from './network-g5-facts.ts';
import { currentZone } from './network-zone.ts';
import { sceneGraph } from './network-facts.ts';
import { rendered } from './network-renders.ts';
import { viewZoomedIn } from './network-city-heads.ts';
import { circuitPlateScale, circuitProjectPolicy } from './network-circuit-names-pure.ts';
import { TEAM_SPOTS, boxesMeet, citySlot, platesLift, shiftInside } from './network-labels-pure.ts';
import { towerBoxes } from './network-city-pick.ts';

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
  regleG5?: { x: number; z: number; grp: { position: { set(x: number, y: number, z: number): void }; rotation: { y: number } }; els: Array<HTMLElement & { __y: number }> } | null;
}

export function ruleFooter(cam: FollowCam) {
  // Parenthesized constructor preserves `new` binding on the Vector3 path.
  const right = new ((sceneGraph() as unknown as FollowGraph).V.THREE.Vector3)().setFromMatrixColumn(cam.matrixWorld, 0); right.y = 0;
  if (right.lengthSq() < 1e-9) right.set(1, 0, 0);
  right.normalize();
  let m = 0;
  for (const island of ((sceneGraph() as unknown as FollowGraph).g5 && (sceneGraph() as unknown as FollowGraph).g5!.islands) || []) m = Math.max(m, island.R - (island.x * right.x + island.z * right.z));
  const b2 = (sceneGraph() as unknown as FollowGraph).g5 && (sceneGraph() as unknown as FollowGraph).g5!.b2;
  if (b2) {
    m = Math.max(m, b2.orgR + 24);
    // Clear quarter names and guest labels near island edges.
    for (const q of b2.quarters) {
      if (Math.cos(q.aMid) * right.x + Math.sin(q.aMid) * right.z < -0.6) m = Math.max(m, b2.rOut + (b2.orgR + 150) / 530 * (q.name || '').length * 14);
    }
  }
  {
    for (const n of (sceneGraph() as unknown as FollowGraph).nodes.values()) if (n.invite && n.__g5) m = Math.max(m, 70 - (n.__g5.x * right.x + n.__g5.z * right.z));
  }
  return { x: -right.x * (m + 14), z: -right.z * (m + 14), dx: right.x, dz: right.z };
}

// Last team slot.
const teamSpots = new Map<unknown, number>();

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
    const i = citySlot(spots.length, teamSpots.get(q.id)!, [(n: number) => {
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
  const isCircuit = !!rendered().circuit;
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
  const frame = (sceneGraph() as unknown as FollowGraph).host?.getBoundingClientRect();
  const dock = document.querySelector('#view-reseau .ov-sharing-dock');
  let rightEdge = wL;
  if (frame && dock && !dock.closest('[hidden]')) {
    const r = dock.getBoundingClientRect();
    if (r.width > 0 && r.height > 0) {
      out.obstacles.push({ g: r.left - frame.left, d: r.right - frame.left, h2: r.top - frame.top, b: r.bottom - frame.top });
      rightEdge = r.left - frame.left;
    }
  }
  placeTeams(out, screen, screenTop, rightEdge, currentZone(wL, hPx * 2), hPx, towerBoxes(wL, hPx * 2));
  const domWrites: Array<{ el: HTMLElement; off: boolean; transform: string }> = [];
  // Position B2 organization title at the back/top of the outer org dotted ring.
  const b2 = (sceneGraph() as unknown as FollowGraph).g5 && (sceneGraph() as unknown as FollowGraph).g5!.b2;
  const orgEl = (sceneGraph() as unknown as FollowGraph).b2OrgEl;
  if (b2 && orgEl) {
    const topPos = p.set(before.x * b2.orgR, 2, before.z * b2.orgR);
    const c = screen(topPos);
    const el = orgEl;
    const w = el.offsetWidth || 120, hh = el.offsetHeight || 18;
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
  const R = (sceneGraph() as unknown as FollowGraph).regleG5;
  if (R) {
    const footer = ruleFooter(cam);
    R.x = footer.x; R.z = footer.z;
    R.grp.position.set(R.x, 0, R.z);
    R.grp.rotation.y = Math.atan2(-footer.dz, footer.dx);
    for (const el of R.els) {
      const c = screen(p.set(R.x, el.__y, R.z));
      const w = el.offsetWidth || 30, hh = el.offsetHeight || 14;
      const title = el.classList.contains('titre');
      const x = title ? c.x - w / 2 : c.x - w - 10, y = title ? c.y - hh - 4 : c.y - hh / 2;
      domWrites.push({
        el,
        off: c.z > 1,
        transform: `translate(${Math.round(x)}px, ${Math.round(y)}px)`,
      });
      out.obstacles.push({ g: x, d: x + w, h2: y, b: y + hh });
    }
  }
  for (const w of domWrites) {
    if (w.el.classList.contains('off') !== w.off) w.el.classList.toggle('off', w.off);
    if (w.el.style.transform !== w.transform) w.el.style.transform = w.transform;
  }
  return out;
}
