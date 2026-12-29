import { CIRCUIT_EL_MAX, CIRCUIT_EL_MIN, framedOn, heldControls, orbitOf, pinchZoom, seenFrom, slidBy, turned, wheelZoom, zoomPlayed, zoomedAbout } from './network-circuit-camera-pure.ts';
import { rayToTower } from './network-circuit-size-pure.ts';
import { G5_CAMERA } from './network-g5-facts.ts';
import { G5, columnHead } from './network-g5-measures-pure.ts';
import { graph } from './network-graph.ts';
import { REDUCED } from './network-palette.ts';
import { activateNode } from './network-pointer.ts';
import { rendered } from './network-renders.ts';
import { verifyNew } from './network-arrival.ts';
import { current } from '../shell/state.ts';

const DRAG_PX = 5, SAME_PX = 3, FLIGHT_MS = 700, SHEET_MOST = 0.6, HUMAN_HIGH = 40;

interface Vec3 {
  x: number;
  y: number;
  z: number;
  set(x: number, y: number, z: number): Vec3;
  unproject(cam: Cam): Vec3;
  sub(v: Vec3): Vec3;
  normalize(): Vec3;
  multiplyScalar(s: number): Vec3;
  add(v: Vec3): Vec3;
  distanceTo(v: Vec3): number;
}
interface Cam {
  position: Vec3;
  fov: number;
  lookAt(x: number, y: number, z: number): void;
  updateMatrixWorld(): void;
}
interface CameraState {
  left: number;
  pivot: { x: number; y: number; z: number } | null;
  x: number;
  y: number;
  chosen: string | null;
}
interface CircuitNode {
  id: string;
  x: number;
  y: number;
  z: number;
  sess?: unknown;
  __width?: number;
}
interface CircuitCamGraph {
  G: {
    camera(): Cam;
    controls(): { target: Vec3; enableRotate: boolean; minPolarAngle: number; maxPolarAngle: number };
    cameraPosition(cam: { x: number; y: number; z: number }, target: { x: number; y: number; z: number }, ms: number): void;
  };
  V: { THREE: { Vector3: new (x: number, y: number, z: number) => Vec3 } };
  host: HTMLElement;
  aviz: Map<string, { n: CircuitNode }>;
  netEnds?: Map<string, Set<string>>;
  cityGoldIds?: Set<string>;
  userMoved?: boolean;
  interacting?: boolean;
  circuitCamera?: CameraState;
  circuitChoice?: CircuitNode | null;
}

function halt(g: CircuitCamGraph) {
  const { x, y, z } = g.G.camera().position, t = g.G.controls().target;
  g.G.cameraPosition({ x, y, z }, { x: t.x, y: t.y, z: t.z }, 0);
}

// n: the node just chosen.
function flyTo(g: CircuitCamGraph, n: CircuitNode) {
  const lift = columnHead(0).ts * 0.42;
  const stands = (m: CircuitNode) => ({ x: m.x, z: m.z, h: Math.max(0, m.y - lift) });
  const points = n.sess ? [stands(n)] : [...(g.netEnds?.get(n.id) || [])].flatMap((id) => { const v = g.aviz.get(id); return v ? [stands(v.n)] : []; });
  if (g.cityGoldIds?.has(n.id)) points.push({ x: 0, z: 0, h: HUMAN_HIGH });
  if (!points.length) return;
  const host = g.host.getBoundingClientRect(), sheet = document.querySelector('.ov-side');
  const rect = sheet?.getBoundingClientRect();
  const covered = rect && rect.width && rect.width < host.width * SHEET_MOST ? Math.max(0, host.right - rect.left) : 0;
  const cam = g.G.camera(), now = orbitOf(cam.position, g.G.controls().target);
  const frame = framedOn(points, { d: now.d, el: now.el, fov: cam.fov, session: !!n.sess, aspect: (host.width - covered) / host.height });
  const to = seenFrom(frame, now.az, { covered, height: host.height, fov: cam.fov });
  g.userMoved = true;
  g.G.cameraPosition(to.cam, to.target, REDUCED ? 0 : FLIGHT_MS);
}

function pointedAt(g: CircuitCamGraph, x: number, y: number) {
  const rect = g.host.getBoundingClientRect(), cam = g.G.camera();
  const aim = new g.V.THREE.Vector3((x - rect.left) / rect.width * 2 - 1, 1 - (y - rect.top) / rect.height * 2, 0.5)
    .unproject(cam).sub(cam.position).normalize();
  const lift = columnHead(0).ts * 0.42;
  let near = Infinity;
  for (const { n } of g.aviz.values()) {
    const met = rayToTower(cam.position, aim, { x: n.x, z: n.z, r: G5.columnRadius * (n.__width || 0), h: n.y - lift });
    if (met !== null && met < near) near = met;
  }
  if (near === Infinity) {
    const ground = -cam.position.y / aim.y;
    near = aim.y < -0.02 && ground < 9000 ? ground : cam.position.distanceTo(g.G.controls().target);
  }
  return aim.multiplyScalar(near).add(cam.position);
}

function place(g: CircuitCamGraph, at: { x: number; y: number; z: number }, target: { x: number; y: number; z: number }) {
  const cam = g.G.camera();
  cam.position.set(at.x, at.y, at.z);
  g.G.controls().target.set(target.x, target.y, target.z);
  cam.lookAt(target.x, target.y, target.z);
  cam.updateMatrixWorld();
}

function install(g: CircuitCamGraph) {
  const state: CameraState = g.circuitCamera = { left: 0, pivot: null, x: 0, y: 0, chosen: g.circuitChoice?.id ?? null };
  const host = g.host, fingers = new Map<number, { x: number; y: number }>();
  let start = { x: 0, y: 0 }, dragged = false, spread = 0;
  const zoom = (x: number, y: number, add: (left: number) => number) => {
    if (!state.left || Math.hypot(x - state.x, y - state.y) > SAME_PX) Object.assign(state, { pivot: pointedAt(g, x, y), x, y });
    state.left = add(state.left);
    g.userMoved = true;
  };
  const apart = () => {
    const [a, b] = [...fingers.values()];
    return { d: Math.hypot(a.x - b.x, a.y - b.y), x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 };
  };
  host.addEventListener('wheel', (ev: WheelEvent) => {
    if (!rendered().circuit) return;
    ev.preventDefault();
    halt(g);
    zoom(ev.clientX, ev.clientY, (left) => wheelZoom(left, ev));
  }, { capture: true, passive: false });
  host.addEventListener('contextmenu', (ev: Event) => { if (rendered().circuit) ev.preventDefault(); });
  host.addEventListener('pointerdown', (ev: PointerEvent) => {
    if (!rendered().circuit) return;
    state.left = 0;
    halt(g);
    if (!fingers.size) { start = { x: ev.clientX, y: ev.clientY }; dragged = false; }
    fingers.set(ev.pointerId, { x: ev.clientX, y: ev.clientY });
    if (fingers.size === 2) { spread = apart().d; dragged = true; }
  }, true);
  host.addEventListener('pointermove', (ev: PointerEvent) => {
    const last = fingers.get(ev.pointerId);
    if (!last || !rendered().circuit) return;
    const dx = ev.clientX - last.x, dy = ev.clientY - last.y;
    if (!dragged && Math.hypot(ev.clientX - start.x, ev.clientY - start.y) < DRAG_PX) return;
    if (!dragged) host.setPointerCapture(ev.pointerId);
    dragged = true;
    fingers.set(ev.pointerId, { x: ev.clientX, y: ev.clientY });
    g.interacting = g.userMoved = true;
    const cam = g.G.camera(), target = g.G.controls().target;
    const slide = (x: number, y: number) => {
      const by = slidBy(cam.position, target, { dx: x, dy: y, fov: cam.fov, height: host.clientHeight });
      place(g, { x: cam.position.x + by.x, y: cam.position.y, z: cam.position.z + by.z }, { x: target.x + by.x, y: target.y, z: target.z + by.z });
    };
    if (fingers.size > 1) {
      const now = apart();
      slide(dx / fingers.size, dy / fingers.size);
      if (now.d && spread) zoom(now.x, now.y, (left) => pinchZoom(left, -Math.log(now.d / spread)));
      spread = now.d;
      return;
    }
    if (ev.shiftKey || ev.buttons & 2) slide(dx, dy);
    else place(g, turned(cam.position, target, dx, dy), target);
  }, true);
  const lift = (ev: PointerEvent) => {
    if (!fingers.delete(ev.pointerId) || fingers.size || !g.interacting) return;
    g.interacting = false;
    verifyNew();
  };
  addEventListener('pointerup', lift, true);
  addEventListener('pointercancel', lift, true);
  document.addEventListener('keydown', (ev) => {
    if (ev.key === 'Escape' && !ev.defaultPrevented && current === 'reseau' && rendered().circuit && g.circuitChoice) activateNode(null, false, null);
  });
  return state;
}

// dt in ms.
export function stepCircuitCamera(dt: number) {
  const g = graph as unknown as CircuitCamGraph, controls = g.G.controls();
  const on = !!rendered().circuit;
  if (controls.enableRotate === on) {
    heldControls(controls as unknown as Parameters<typeof heldControls>[0], on);
    controls.minPolarAngle = on ? (90 - CIRCUIT_EL_MAX) * Math.PI / 180 : G5_CAMERA.polarMin;
    controls.maxPolarAngle = on ? (90 - CIRCUIT_EL_MIN) * Math.PI / 180 : G5_CAMERA.polarMax;
  }
  if (!on) return;
  const state = g.circuitCamera || install(g), chosen = g.circuitChoice?.id ?? null;
  if (chosen !== state.chosen) {
    state.chosen = chosen;
    if (chosen) { state.left = 0; flyTo(g, g.circuitChoice!); }
  }
  if (!state.left) return;
  const log = zoomPlayed(state.left, dt, REDUCED);
  const next = zoomedAbout(g.G.camera().position, controls.target, state.pivot!, log);
  state.left = next.held ? 0 : state.left - log;
  place(g, next.cam, next.target);
}
