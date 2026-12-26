
import { FRAMING, MOBILE_FRAME_PX, framingBox, framingCorrection, mobileB2NodeIncluded } from './network-pure.js';
import { duration } from '../activity/activity-pure.js';
import { envelopes } from './network-envelopes.js';
import { graph } from './network-graph.js';
import { h } from '../core/core.js';
import { radiusOf } from './network-sizes.js';
import { rendered } from './network-renders.js';
import { FOREST_ELEVATION, FOREST_HEIGHT } from './network-forest-pure.js';
import { framePoints } from './network-forest-marks.js';
import { G5_CAMERA } from './network-g5-facts.js';
import { G5 } from './network-g5-measures-pure.js';
import { ruleFooter } from './network-follow.js';
import { tp } from '../i18n/i18n-pure.js';
import { usefulZone } from './network-zone.js';
import { viewTag } from './network-tags.js';

// Low enough for city towers to stand clearly.
const CITY_ELEVATION = 29;

export const reframeTitle = () => tp('net.reframe_tip');

export function signalOutsideFrame(yes) {
  const b = graph.bCadrer;
  if (!b) return;
  b.classList.toggle('signal', !!yes);
  b.title = yes ? tp('net.reframe_new_tip')
    : reframeTitle();
}

// Skip unplaced (NaN) or behind-camera nodes to keep screen projection finite.
function screenContent(wL, earlyH) {
  const V = graph.V, cam = graph.G.camera();
  const tanH = Math.tan((cam.fov * Math.PI / 180) / 2);
  const camDir = cam.getWorldDirection(new V.THREE.Vector3());
  const p = new V.THREE.Vector3();
  const els = [];
  if (rendered().forest) {
    for (const q of framePoints(graph, cam, FOREST_HEIGHT)) {
      p.set(q.x, q.y, q.z);
      if (p.clone().sub(cam.position).dot(camDir) <= 0) continue;
      const dN = p.distanceTo(cam.position);
      p.project(cam);
      els.push({ x: ((p.x + 1) / 2) * wL, y: ((1 - p.y) / 2) * earlyH, r: 2, d: dN, etiquette: false,
        prioritaire: false, w: 0, h: 0 });
    }
    return { els, noms: [] };
  }
  // City frames on projects and human; guests/teammates/rings fill remaining space.
  const city = !!rendered().city;
  const g5 = /** @type {any} */ (graph).g5;
  const b2 = g5 && g5.b2;
  const homeIds = new Set();
  if (g5 && g5.islands) for (const il of g5.islands) for (const id of il.members || []) homeIds.add(id);
  const mobileKeep = (/** @type {any} */ n) => mobileB2NodeIncluded({ x: n.x, z: n.z, peer: !!(n.invite || n.teammate), hasSession: !!n.sess,
    mineSession: n.sess?.is_mine !== false, isThread: !!n.id?.startsWith('t:'), inHome: homeIds.has(n.id) }, b2, wL, city);
  for (const n of graph.nodes.values()) {
    if (!Number.isFinite(n.x) || !Number.isFinite(n.y) || !Number.isFinite(n.z)) continue;
    if (city && (n.invite || n.teammate)) continue;
    if (!mobileKeep(n)) continue;
    p.set(n.x, rendered().circuit && n.__g5 ? n.__g5.y : n.y, n.z);
    const dN = Math.max(1, p.distanceTo(cam.position));
    if (p.clone().sub(cam.position).dot(camDir) <= 0) continue;
    const wide = rendered().circuit && n.sess ? Math.max(radiusOf(n), G5.columnRadius * (n.__width || 0)) : radiusOf(n);
    const r = Math.max(wide * (earlyH / 2) / (dN * tanH), 5);
    p.project(cam);
    const el = graph.labels && graph.labels.get(n.id);
    els.push({ x: ((p.x + 1) / 2) * wL, y: ((1 - p.y) / 2) * earlyH, r, d: dN,
      etiquette: !!el && (!!n.humain || viewTag(n.id, null)), prioritaire: !!n.humain,
      w: (el && el.__w) || 60, h: (el && el.__h) || 16 });
  }
  if (graph.g5) {
    const pts = [];
    for (const island of graph.g5.islands) {
      for (let i = 0; i < 12; i++) { const a = i / 12 * Math.PI * 2; pts.push([island.x + Math.cos(a) * island.R, 0, island.z + Math.sin(a) * island.R]); }
    }
    if (graph.g5.b2 && !city) {
      const rOrg = graph.g5.b2.orgR;
      for (let i = 0; i < 16; i++) { const a = i / 16 * Math.PI * 2; pts.push([Math.cos(a) * rOrg, 0, Math.sin(a) * rOrg]); }
    } else if (b2 && city && wL < MOBILE_FRAME_PX) {
      const rMy = b2.myCircleR;
      for (let i = 0; i < 16; i++) { const a = i / 16 * Math.PI * 2; pts.push([Math.cos(a) * rMy, 0, Math.sin(a) * rMy]); }
    }
    const R = graph.g5.rule, footer = ruleFooter(cam);
    if (city) { /* no ruler or org ring in city */ } else if (graph.g5.b2) {
      pts.push([footer.x - footer.dx * 16, 0, footer.z - footer.dz * 16], [footer.x, R.base + R.hmax * 1.12, footer.z]);
    } else {
      pts.push([footer.x - footer.dx * 40, 0, footer.z - footer.dz * 40], [footer.x, R.base + R.hmax * 1.25, footer.z]);
    }
    for (const [x, y, z] of pts) {
      p.set(x, y, z);
      if (p.clone().sub(cam.position).dot(camDir) <= 0) continue;
      const dN = p.distanceTo(cam.position);
      p.project(cam);
      els.push({ x: ((p.x + 1) / 2) * wL, y: ((1 - p.y) / 2) * earlyH, r: 2, d: dN, etiquette: false, prioritaire: false, w: 0, h: 0 });
    }
  }
  const names = [];
  for (const x of envelopes()) {
    p.set(0, 1, 0).applyQuaternion(cam.quaternion).multiplyScalar(x.e.r).add(new V.THREE.Vector3(x.e.cx, x.e.cy, x.e.cz));
    if (p.clone().sub(cam.position).dot(camDir) <= 0) continue;
    p.project(cam);
    const v = graph.depots && graph.depots.get(x.cle);
    names.push({ x: ((p.x + 1) / 2) * wL, y: ((1 - p.y) / 2) * earlyH,
      w: (v && v.el.__w) || 60, h: (v && v.el.__h) || 14 });
  }
  return { els, noms: names };
}

// Clear cached label slots after camera arrives so reopening the view yields consistent placement.
/**
 * @param {number} after
 */
function forgetPlaces(after) {
  const g = /** @type {any} */ (graph);
  clearTimeout(g.placesT);
  g.placesT = setTimeout(() => {
    for (const el of g.labels?.values() || []) { delete el.__on; delete el.__slot; }
  }, after + 100);
}

export function frameView(force, duration) {
  if ((graph.userMoved && !force) || !graph.G || !graph.nodes.size) return;
  if (force) { graph.nouveaux.clear(); signalOutsideFrame(false); }
  const V = graph.V, G = graph.G, cam = G.camera(), ctl = G.controls();
  const wL = (graph.host && graph.host.clientWidth) || 800, earlyH = (graph.host && graph.host.clientHeight) || 500;
  if (wL > 0 && earlyH > 0 && typeof cam.updateProjectionMatrix === 'function' && Math.abs(cam.aspect - wL / earlyH) > 1e-3) {
    cam.aspect = wL / earlyH;
    cam.updateProjectionMatrix();
  }
  const tanH = Math.tan((cam.fov * Math.PI / 180) / 2), aspect = cam.aspect || (wL / earlyH);
  const forest = !!rendered().forest, city = !!rendered().city && !forest;
  const g = /** @type {any} */ (graph);
  const homeIds = new Set();
  if (g.g5 && g.g5.islands) for (const il of g.g5.islands) for (const id of il.members || []) homeIds.add(id);
  let minX = 1e9, minY = 1e9, minZ = 1e9, maxX = -1e9, maxY = -1e9, maxZ = -1e9;
  for (const n of graph.nodes.values()) {
    if (!Number.isFinite(n.x) || !Number.isFinite(n.y) || !Number.isFinite(n.z)) continue;
    if (!mobileB2NodeIncluded({ x: n.x, z: n.z, peer: !!(n.invite || n.teammate), hasSession: !!n.sess,
      mineSession: n.sess?.is_mine !== false, isThread: !!n.id?.startsWith('t:'), inHome: homeIds.has(n.id) }, g.g5 && g.g5.b2, wL, city)) continue;
    minX = Math.min(minX, n.x); maxX = Math.max(maxX, n.x);
    minY = Math.min(minY, n.y); maxY = Math.max(maxY, n.y);
    minZ = Math.min(minZ, n.z); maxZ = Math.max(maxZ, n.z);
  }
  if (minX > maxX) return;
  // Keep target on human vertical axis (0, y, 0) so camera orbits around them.
  const center = new V.THREE.Vector3(0, (minY + maxY) / 2, 0);
  const dir = cam.position.clone().sub(ctl.target).normalize();
  if (!Number.isFinite(dir.x) || !Number.isFinite(dir.y) || !Number.isFinite(dir.z)) {
    dir.set(0, 0.28, 1).normalize(); // recover from poisoned NaN direction
  }
  if (g.elevationDue || ((forest || city) && (force || !g.framed))) {
    g.elevationDue = false;
    const e = (forest ? FOREST_ELEVATION : city ? CITY_ELEVATION : G5_CAMERA.elevation) * Math.PI / 180, flat = Math.hypot(dir.x, dir.z) || 1;
    dir.set(dir.x / flat * Math.cos(e), Math.sin(e), dir.z / flat * Math.cos(e));
  }
  // Frame within open canvas left of B2 sharing dock when visible.
  const isB2 = Boolean(graph.g5 && graph.g5.b2);
  let dockW = 0;
  if (isB2) {
    const dockCard = document.querySelector('#view-reseau .ov-share-card');
    if (dockCard && !dockCard.closest('[hidden]')) {
      const rDock = dockCard.getBoundingClientRect();
      const hr = graph.host ? graph.host.getBoundingClientRect() : { right: wL };
      if (rDock.width > 0 && rDock.height > 0) dockW = Math.min(wL * 0.34, Math.max(0, hr.right - rDock.left) + 14);
    }
  }
  const effW = Math.max(320, wL - dockW);
  const targetFill = rendered().city && !forest ? FRAMING.city : isB2 ? 0.90 : FRAMING.vise;
  let dist = Math.max((maxY - minY) / 2 / tanH * 1.15, (maxX - minX) / 2 / tanH / aspect * 1.15,
                      (maxZ - minZ) * 1.5, 40);
  const right = new V.THREE.Vector3(), top = new V.THREE.Vector3();
  const departureCam = cam.position.clone(), departureTarget = ctl.target.clone();
  const margins = usefulZone(wL, earlyH);
  for (let past = 0; past < FRAMING.passes; past++) {
    cam.position.copy(center).addScaledVector(dir, dist);
    cam.lookAt(center);
    cam.updateMatrixWorld(true);
    const { els, noms: names } = screenContent(wL, earlyH);
    const box = framingBox(els, wL, earlyH, names);
    // Keep human centered horizontally unless dock or forest hour scale shifts framing.
    if (box && !dockW && !forest) { const m = Math.max(wL / 2 - box.x0, box.x1 - wL / 2); box.x0 = wL / 2 - m; box.x1 = wL / 2 + m; }
    const { echelle: scale, dx, dy } = framingCorrection(box, effW, earlyH, targetFill, margins);
    const pxByUnite = (earlyH / 2) / (dist * tanH);
    right.setFromMatrixColumn(cam.matrixWorld, 0);
    top.setFromMatrixColumn(cam.matrixWorld, 1);
    center.y -= dy / pxByUnite / Math.max(0.2, top.y);
    if (dockW || forest) center.addScaledVector(right, dx / pxByUnite);
    if (Math.abs(scale - 1) < 0.01 && ((!dockW && !forest) || Math.abs(dx) < 2) && Math.abs(dy) < 2) break;
    // Dampen scale step because labels keep fixed pixel size across zoom.
    dist *= 0.35 + 0.65 * scale;
  }
  if (!Number.isFinite(dist) || !Number.isFinite(center.x) || !Number.isFinite(center.y)
    || !Number.isFinite(center.z)) {
    cam.position.copy(departureCam); cam.lookAt(departureTarget); cam.updateMatrixWorld(true);
    return;
  }
  g.framedDistance = dist;
  forgetPlaces(duration === undefined ? 600 : duration);
  // Reset directly without tweening when camera is NaN (a tween from NaN sticks forever).
  const wild = !Number.isFinite(departureCam.x) || !Number.isFinite(departureCam.y) || !Number.isFinite(departureCam.z);
  if (wild || duration === 0) {
    ctl.target.copy(center);
    cam.position.copy(center).addScaledVector(dir, dist);
    cam.lookAt(center);
    cam.updateMatrixWorld(true);
    graph.framed = true;
    return;
  }
  // Start tween from pre-measurement camera pose.
  cam.position.copy(departureCam); cam.lookAt(departureTarget); cam.updateMatrixWorld(true);
  G.cameraPosition({ x: center.x + dir.x * dist, y: center.y + dir.y * dist, z: center.z + dir.z * dist },
                   { x: center.x, y: center.y, z: center.z }, duration === undefined ? 600 : duration);
  graph.framed = true;
}
