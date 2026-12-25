import { CIRCUIT_EL_MAX, CIRCUIT_EL_MIN, framedOn, heldControls, orbitOf, pinchZoom, seenFrom, slidBy, turned, wheelZoom, zoomPlayed, zoomedAbout } from './network-circuit-camera-pure.js';
import { rayToTower } from './network-circuit-size-pure.js';
import { G5_CAMERA } from './network-g5-facts.js';
import { G5, columnHead } from './network-g5-measures-pure.js';
import { graph } from './network-graph.js';
import { REDUCED } from './network-palette.js';
import { activateNode } from './network-pointer.js';
import { rendered } from './network-renders.js';
import { verifyNew } from './network-arrival.js';
import { current } from '../shell/state.js';

const DRAG_PX = 5, SAME_PX = 3, FLIGHT_MS = 700, SHEET_MOST = 0.6, HUMAN_HIGH = 40;

/** @param {any} g */
function halt(g) {
  const { x, y, z } = g.G.camera().position, t = g.G.controls().target;
  g.G.cameraPosition({ x, y, z }, { x: t.x, y: t.y, z: t.z }, 0);
}

/** @param {any} g @param {any} n the node just chosen */
function flyTo(g, n) {
  const lift = columnHead(0).ts * 0.42;
  const stands = (/** @type {any} */ m) => ({ x: m.x, z: m.z, h: Math.max(0, m.y - lift) });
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

/** @param {any} g */
function pointedAt(g, /** @type {number} */ x, /** @type {number} */ y) {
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

/** @param {any} g @param {any} at @param {any} target */
function place(g, at, target) {
  const cam = g.G.camera();
  cam.position.set(at.x, at.y, at.z);
  g.G.controls().target.set(target.x, target.y, target.z);
  cam.lookAt(target.x, target.y, target.z);
  cam.updateMatrixWorld();
}

/** @param {any} g */
function install(g) {
  const state = g.circuitCamera = { left: 0, pivot: null, x: 0, y: 0, chosen: g.circuitChoice?.id ?? null };
  const host = g.host, fingers = new Map();
  let start = { x: 0, y: 0 }, dragged = false, spread = 0;
  const zoom = (/** @type {number} */ x, /** @type {number} */ y, /** @type {(left: number) => number} */ add) => {
    if (!state.left || Math.hypot(x - state.x, y - state.y) > SAME_PX) Object.assign(state, { pivot: pointedAt(g, x, y), x, y });
    state.left = add(state.left);
    g.userMoved = true;
  };
  const apart = () => {
    const [a, b] = [...fingers.values()];
    return { d: Math.hypot(a.x - b.x, a.y - b.y), x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 };
  };
  host.addEventListener('wheel', (/** @type {WheelEvent} */ ev) => {
    if (!rendered().circuit) return;
    ev.preventDefault();
    halt(g);
    zoom(ev.clientX, ev.clientY, (left) => wheelZoom(left, ev));
  }, { capture: true, passive: false });
  host.addEventListener('contextmenu', (/** @type {Event} */ ev) => { if (rendered().circuit) ev.preventDefault(); });
  host.addEventListener('pointerdown', (/** @type {PointerEvent} */ ev) => {
    if (!rendered().circuit) return;
    state.left = 0;
    halt(g);
    if (!fingers.size) { start = { x: ev.clientX, y: ev.clientY }; dragged = false; }
    fingers.set(ev.pointerId, { x: ev.clientX, y: ev.clientY });
    if (fingers.size === 2) { spread = apart().d; dragged = true; }
  }, true);
  host.addEventListener('pointermove', (/** @type {PointerEvent} */ ev) => {
    const last = fingers.get(ev.pointerId);
    if (!last || !rendered().circuit) return;
    const dx = ev.clientX - last.x, dy = ev.clientY - last.y;
    if (!dragged && Math.hypot(ev.clientX - start.x, ev.clientY - start.y) < DRAG_PX) return;
    if (!dragged) host.setPointerCapture(ev.pointerId);
    dragged = true;
    fingers.set(ev.pointerId, { x: ev.clientX, y: ev.clientY });
    g.interacting = g.userMoved = true;
    const cam = g.G.camera(), target = g.G.controls().target;
    const slide = (/** @type {number} */ x, /** @type {number} */ y) => {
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
  const lift = (/** @type {PointerEvent} */ ev) => {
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

/** @param {number} dt ms */
export function stepCircuitCamera(dt) {
  const g = /** @type {any} */ (graph), controls = g.G.controls();
  const on = !!rendered().circuit;
  if (controls.enableRotate === on) {
    heldControls(controls, on);
    controls.minPolarAngle = on ? (90 - CIRCUIT_EL_MAX) * Math.PI / 180 : G5_CAMERA.polarMin;
    controls.maxPolarAngle = on ? (90 - CIRCUIT_EL_MIN) * Math.PI / 180 : G5_CAMERA.polarMax;
  }
  if (!on) return;
  const state = g.circuitCamera || install(g), chosen = g.circuitChoice?.id ?? null;
  if (chosen !== state.chosen) {
    state.chosen = chosen;
    if (chosen) { state.left = 0; flyTo(g, g.circuitChoice); }
  }
  if (!state.left) return;
  const log = zoomPlayed(state.left, dt, REDUCED);
  const next = zoomedAbout(g.G.camera().position, controls.target, state.pivot, log);
  state.left = next.held ? 0 : state.left - log;
  place(g, next.cam, next.target);
}
