/*
 * Odea v2 — the user's interface, network-frame.js:
 * the framing of the Network view: what the scene takes on screen, the "Reframe" button, the
 * signal that content went out of the frame, and the camera move that fits the content in the
 * useful zone.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { FRAMING, framingBox, framingCorrection } from './network-pure.js';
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

/** The angle the city is seen from, in degrees: low enough for its towers to stand. */
const CITY_ELEVATION = 29;

// what "Reframe" does, redone.
export const reframeTitle = () => tp('net.reframe_tip');

export function signalOutsideFrame(yes) {
  const b = graph.bCadrer;
  if (!b) return;
  b.classList.toggle('signal', !!yes);
  b.title = yes ? tp('net.reframe_new_tip')
    : reframeTitle();
}

/**
 * the content on screen for the camera as placed: each placed node at its drawn size (5 px
 * floor, like `breathe`) and its label if it has a permanent one, at its size measured by
 * `resolveTags` (60 x 16 if never shown). Nodes not yet placed by the simulation do
 * not count: their projection does not exist (a fresh node made framing NaN, the scene
 * disappeared); neither do those behind the camera. Repository names too (`noms`), at the
 * top of their envelope as `updateEnvelopes` places them. Does not touch the camera.
 */
function screenContent(wL, earlyH) {
  const V = graph.V, cam = graph.G.camera();
  const tanH = Math.tan((cam.fov * Math.PI / 180) / 2);
  const camDir = cam.getWorldDirection(new V.THREE.Vector3());
  const p = new V.THREE.Vector3();
  const els = [];
  if (rendered().forest) {
    // the forest is framed on its projects and hour scale, its trees standing inside them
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
  // the city is framed on its projects and the human: guests, teammates and the rings around
  // stand in what is left, so that the columns read
  const city = !!rendered().city;
  for (const n of graph.nodes.values()) {
    if (!Number.isFinite(n.x) || !Number.isFinite(n.y) || !Number.isFinite(n.z)) continue;
    if (city && (n.invite || n.teammate)) continue;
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
  // the ground island edges and the ruler count too
  if (graph.g5) {
    const pts = [];
    for (const island of graph.g5.islands) {
      for (let i = 0; i < 12; i++) { const a = i / 12 * Math.PI * 2; pts.push([island.x + Math.cos(a) * island.R, 0, island.z + Math.sin(a) * island.R]); }
    }
    if (graph.g5.b2 && !city) {
      const rOrg = graph.g5.b2.orgR;
      for (let i = 0; i < 16; i++) { const a = i / 16 * Math.PI * 2; pts.push([Math.cos(a) * rOrg, 0, Math.sin(a) * rOrg]); }
    }
    const R = graph.g5.rule, footer = ruleFooter(cam);
    if (city) { /* no ruler drawn, no organization ring counted */ } else if (graph.g5.b2) {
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

/**
 * Once the camera has arrived, the names forget where they stood while it moved: the same view
 * opened again shows the same names.
 * @param {number} after ms
 */
function forgetPlaces(after) {
  const g = /** @type {any} */ (graph);
  clearTimeout(g.placesT);
  g.placesT = setTimeout(() => {
    for (const el of g.labels?.values() || []) { delete el.__on; delete el.__slot; }
  }, after + 100);
}

/**
 * place the camera so that the real content (nodes, read labels, repository names) fills
 * `CADRAGE.vise` (88%) of the useful zone (panel minus the bars on it, `usefulZone`) in its
 * limiting dimension, centered on it (`network-pure.framingBox`, `correctionCadrage`). View
 * direction kept; a few passes, since labels have a fixed pixel size and perspective
 * enlarges near nodes. Only triggers if the user has not taken over, except by gesture
 * (`force`: the button, the islands). Framing on NaN carries the camera away forever, the
 * library tween starts from NaN and never returns: only placed nodes count.
 */
export function frameView(force, duration) {
  if ((graph.userMoved && !force) || !graph.G || !graph.nodes.size) return;
  if (force) { graph.nouveaux.clear(); signalOutsideFrame(false); }
  const V = graph.V, G = graph.G, cam = G.camera(), ctl = G.controls();
  const tanH = Math.tan((cam.fov * Math.PI / 180) / 2), aspect = cam.aspect;
  let minX = 1e9, minY = 1e9, minZ = 1e9, maxX = -1e9, maxY = -1e9, maxZ = -1e9;
  for (const n of graph.nodes.values()) {
    if (!Number.isFinite(n.x) || !Number.isFinite(n.y) || !Number.isFinite(n.z)) continue;
    minX = Math.min(minX, n.x); maxX = Math.max(maxX, n.x);
    minY = Math.min(minY, n.y); maxY = Math.max(maxY, n.y);
    minZ = Math.min(minZ, n.z); maxZ = Math.max(maxZ, n.z);
  }
  if (minX > maxX) return; // no node placed: nothing to frame
  // the target stays on the human's vertical axis, at the center of the crown: the view
  // turns around them; only its height is adjusted
  const center = new V.THREE.Vector3(0, (minY + maxY) / 2, 0);
  const dir = cam.position.clone().sub(ctl.target).normalize();
  if (!Number.isFinite(dir.x) || !Number.isFinite(dir.y) || !Number.isFinite(dir.z)) {
    dir.set(0, 0.28, 1).normalize(); // camera already poisoned: the starting view
  }
  const forest = !!rendered().forest;
  // a change of view, the Reframe button and the first framing of the forest take its angle
  const g = /** @type {any} */ (graph);
  const city = !!rendered().city && !forest;
  if (g.elevationDue || ((forest || city) && (force || !g.framed))) {
    g.elevationDue = false;
    const e = (forest ? FOREST_ELEVATION : city ? CITY_ELEVATION : G5_CAMERA.elevation) * Math.PI / 180, flat = Math.hypot(dir.x, dir.z) || 1;
    dir.set(dir.x / flat * Math.cos(e), Math.sin(e), dir.z / flat * Math.cos(e));
  }
  const wL = (graph.host && graph.host.clientWidth) || 800, earlyH = (graph.host && graph.host.clientHeight) || 500;
  // When the right-hand sharing dock is visible in B2 mode, frame snugly on the org ring
  // inside the open canvas to its left so the constellation fills ~85-90% of the canvas.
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
  // start: the world box, nodes alone; little data, the graph fills anyway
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
    // the human stays in the middle: the box, symmetric around them in width (or centered
    // in the open area left of the sharing dock when B2 is active).
    if (box && !dockW && !forest) { const m = Math.max(wL / 2 - box.x0, box.x1 - wL / 2); box.x0 = wL / 2 - m; box.x1 = wL / 2 + m; }
    const { echelle: scale, dx, dy } = framingCorrection(box, effW, earlyH, targetFill, margins);
    // recenter: the content offset, brought back to the target plane
    const pxByUnite = (earlyH / 2) / (dist * tanH);
    right.setFromMatrixColumn(cam.matrixWorld, 0);
    top.setFromMatrixColumn(cam.matrixWorld, 1);
    center.y -= dy / pxByUnite / Math.max(0.2, top.y);
    // sideways only beside the dock, and in the forest, whose hour scale is on one side only
    if (dockW || forest) center.addScaledVector(right, dx / pxByUnite);
    if (Math.abs(scale - 1) < 0.01 && ((!dockW && !forest) || Math.abs(dx) < 2) && Math.abs(dy) < 2) break;
    // damped: labels do not grow with zoom, nor does the box
    dist *= 0.35 + 0.65 * scale;
  }
  if (!Number.isFinite(dist) || !Number.isFinite(center.x) || !Number.isFinite(center.y)
    || !Number.isFinite(center.z)) { // nothing sure to aim at: the camera stays where it was
    cam.position.copy(departureCam); cam.lookAt(departureTarget); cam.updateMatrixWorld(true);
    return;
  }
  g.framedDistance = dist;
  forgetPlaces(duration === undefined ? 600 : duration);
  // A poisoned camera (NaN) does not repopulate by tween: the tween start is NaN, it would
  // stay. Reset straight, without animation.
  const wild = !Number.isFinite(departureCam.x) || !Number.isFinite(departureCam.y) || !Number.isFinite(departureCam.z);
  if (wild || duration === 0) {
    ctl.target.copy(center);
    cam.position.copy(center).addScaledVector(dir, dist);
    cam.lookAt(center);
    cam.updateMatrixWorld(true);
    graph.framed = true;
    return;
  }
  // the tween starts from where the camera was before the measure passes
  cam.position.copy(departureCam); cam.lookAt(departureTarget); cam.updateMatrixWorld(true);
  G.cameraPosition({ x: center.x + dir.x * dist, y: center.y + dir.y * dist, z: center.z + dir.z * dist },
                   { x: center.x, y: center.y, z: center.z }, duration === undefined ? 600 : duration);
  graph.framed = true; // opening is framed: nothing automatic after
}
