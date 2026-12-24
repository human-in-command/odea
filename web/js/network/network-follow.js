/*
 * Odea v2 — the user's interface, network-follow.js:
 * what the islands of the Network islands layout do at each frame: the foot of the ruler for
 * this camera, each plate on the edge of its island facing the camera, titles and names laid
 * without overlap. Owner of where the name of each team stood last; else reads `graph`.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { $ } from '../core/core.js';
import { PLATE_MIN_PX } from './network-g5-facts.js';
import { currentZone } from './network-zone.js';
import { sceneGraph } from './network-facts.js';
import { rendered } from './network-renders.js';
import { TEAM_SPOTS, boxesMeet, citySlot, platesLift, shiftInside } from './network-labels-pure.js';
import { towerBoxes } from './network-city-pick.js';

const PHONE_VIEW_PX = 600, PHONE_PLATE = 0.6;

/** A screen rectangle: left `g`, right `d`, top `h2`, bottom `b`. @typedef {{ g: number, d: number, h2: number, b: number }} Rect */
/** An island's ellipse on screen, for the labels. @typedef {{ repo: string, cx: number, cy: number, rx: number, ry: number }} Ellipse */
/**
 * A plate to place: `o` is the island's record (its three.js group and plate, owned by
 * network-islands.js), `h` its height on screen, `rect` its frame.
 * @typedef {{ o: any, h: number, rect: Rect }} Plate
 */

/**
 * The foot of the G5 ruler for this camera: left of the crown as seen from here, at mid
 * depth (the view turns, the ruler stays left); `dx`, `dz`: the screen right, on the ground.
 * @param {any} cam the three.js camera (a library object: only `matrixWorld` is read here)
 */
export function ruleFooter(cam) {
  // `new` binds to the constructor path, as the original `new graph.V.THREE.Vector3()` did
  const right = new (sceneGraph().V.THREE.Vector3)().setFromMatrixColumn(cam.matrixWorld, 0); right.y = 0;
  if (right.lengthSq() < 1e-9) right.set(1, 0, 0);
  right.normalize();
  let m = 0;
  for (const island of (sceneGraph().g5 && sceneGraph().g5.islands) || []) m = Math.max(m, island.R - (island.x * right.x + island.z * right.z));
  const b2 = sceneGraph().g5 && sceneGraph().g5.b2;
  if (b2) {
    m = Math.max(m, b2.orgR + 24);
    // left of the name of a quarter that runs that way
    for (const q of b2.quarters) {
      if (Math.cos(q.aMid) * right.x + Math.sin(q.aMid) * right.z < -0.6) m = Math.max(m, b2.rOut + (b2.orgR + 150) / 530 * (q.name || '').length * 14);
    }
  }
  {
    // left of the guests too: at the edge of the islands, their label would run into it
    for (const n of sceneGraph().nodes.values()) if (n.invite && n.__g5) m = Math.max(m, 70 - (n.__g5.x * right.x + n.__g5.z * right.z));
  }
  return { x: -right.x * (m + 14), z: -right.z * (m + 14), dx: right.x, dz: right.z };
}

/** Where each team's name stood at the last image, by quarter: it stays there while it can. @type {Map<unknown, number>} */
const teamSpots = new Map();

/**
 * The names of the teams, readable from afar, each along the outer arc of its quarter. They follow
 * the rule of the other names: on a free place, off the towers and the plates, or not at all.
 * @param {{ obstacles: Rect[] }} out what is taken; the names placed are added
 * @param {(v: any) => { x: number, y: number, z: number }} screen projects a point, in place
 * @param {any} screenTop the top of the screen, in the scene
 * @param {number} rightEdge where the panel on the right starts, in px
 * @param {{ haut: number, bas: number }} zone what the bars take
 * @param {number} hPx half the height of the view
 * @param {Rect[]} towers
 */
function placeTeams(out, screen, screenTop, rightEdge, zone, hPx, towers) {
  const V = sceneGraph().V, p = new V.THREE.Vector3();
  for (const b of sceneGraph().b2Badges || []) {
    if (!b.sprite.visible) continue;
    const q = b.sprite.userData.quarter, far = q.rOut + 14;
    const spots = TEAM_SPOTS.map((share) => {
      const a = q.aStart + (q.aEnd - q.aStart) * share, x = Math.cos(a) * far, z = Math.sin(a) * far;
      const at = screen(p.set(x, 2, z)), top = screen(p.set(x, 2, z).addScaledVector(screenTop, b.h));
      const h0 = Math.abs(at.y - top.y), k = h0 > 0 && h0 < PLATE_MIN_PX ? PLATE_MIN_PX / h0 : 1;
      const hp = h0 * k, wp = hp * b.w / b.h, side = 0.5 - 0.5 * Math.cos(a);
      // a name that leaves the frame a little is pushed back inside, whole
      const { dx } = shiftInside({ g: at.x - wp * side, d: at.x + wp * (1 - side), h2: 0, b: 0 }, 4, rightEdge - 4, 0, 0);
      const center = side - dx / wp;
      return { x, z, k, center, ahead: at.z <= 1 && Math.abs(dx) < wp,
        rect: { g: at.x - wp * center, d: at.x + wp * (1 - center), h2: at.y - hp / 2, b: at.y + hp / 2 } };
    });
    const i = citySlot(spots.length, teamSpots.get(q.id), [(/** @type {number} */ n) => {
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

/**
 * At each frame: each plate on the edge of its island facing the camera (a sprite: always
 * facing, never in profile or upside down); returns the screen ellipses of islands and the
 * frames of plates and ruler, for labels.
 * @param {any} cam the three.js camera (a library object)
 * @param {number} hPx the height of the view, in pixels
 * @param {number} wL the width of the view
 * @returns {{ ellipses: Ellipse[], obstacles: Rect[] }}
 */
export function followIslands(cam, hPx, wL) {
  /** @type {{ ellipses: Ellipse[], obstacles: Rect[] }} */
  const out = { ellipses: [], obstacles: [] };
  if (!sceneGraph().iles || !sceneGraph().iles.length) return out;
  const V = sceneGraph().V, p = new V.THREE.Vector3(), q = new V.THREE.Vector3();
  /** @param {any} v a three.js vector (a library object), projected in place */
  const screen = (v) => { v.project(cam); return { x: ((v.x + 1) / 2) * wL, y: ((1 - v.y) / 2) * hPx * 2, z: v.z }; };
  const right = new V.THREE.Vector3().setFromMatrixColumn(cam.matrixWorld, 0); right.y = 0; right.normalize();
  const screenTop = new V.THREE.Vector3().setFromMatrixColumn(cam.matrixWorld, 1).normalize();
  const before = cam.getWorldDirection(new V.THREE.Vector3()); before.y = 0;
  if (before.lengthSq() < 1e-6) before.set(0, 0, -1);
  before.normalize();
  /** @type {Plate[]} */
  const plates = [];
  for (const o of sceneGraph().iles) {
    if (!o.il || !o.grp.visible) continue;
    o.onScreen = null;
    const { il: island } = o;
    // the plate, on the island edge closest to the camera
    let dx = cam.position.x - island.x, dz = cam.position.z - island.z;
    const dl = Math.hypot(dx, dz) || 1; dx /= dl; dz /= dl;
    o.plaque.position.set(island.x + dx * island.R, 0.5, island.z + dz * island.R);
    const c = screen(p.set(island.x, 0, island.z));
    if (c.z > 1) continue;   // behind the camera
    const a = screen(q.set(island.x + right.x * island.R, 0, island.z + right.z * island.R));
    const b = screen(q.set(island.x + before.x * island.R, 0, island.z + before.z * island.R));
    out.ellipses.push({ repo: island.repo, cx: c.x, cy: c.y, rx: Math.hypot(a.x - c.x, a.y - c.y), ry: Math.abs(b.y - c.y) });
    // the plate frame; far away, it grows to stay readable
    const pb = screen(p.copy(o.plaque.position));
    const ph = screen(q.copy(o.plaque.position).addScaledVector(screenTop, o.h));   // a sprite stands in the screen plane
    const least = wL < PHONE_VIEW_PX ? PLATE_MIN_PX * PHONE_PLATE : PLATE_MIN_PX;
    const h0 = Math.abs(pb.y - ph.y), k = h0 > 0 && h0 < least ? least / h0 : 1;
    o.plaque.scale.set(o.w * k, o.h * k, 1);
    const hp = h0 * k, wp = hp * o.w / o.h;
    plates.push({ o, h: hp, rect: { g: pb.x - wp / 2, d: pb.x + wp / 2, h2: pb.y - hp, b: pb.y } });
  }
  // in the city, the plates of small neighboring projects never lie on each other
  const lifts = platesLift(plates.map((x) => x.rect));
  plates.forEach(({ o, h, rect }, i) => {
    const lift = lifts[i] || 0;
    o.plaque.center.set(0.5, h > 0 ? -lift / h : 0);
    o.onScreen = { g: rect.g, d: rect.d, h2: rect.h2 - lift, b: rect.b - lift };
    out.obstacles.push(o.onScreen);
  });
  // the tab of the sharing panel lies over the scene: no name goes under it
  const frame = sceneGraph().host?.getBoundingClientRect();
  const dock = document.querySelector('#view-reseau .ov-sharing-dock');
  let rightEdge = wL;
  if (frame && dock && !dock.closest('[hidden]')) {
    const r = dock.getBoundingClientRect();
    if (r.width > 0 && r.height > 0) {
      out.obstacles.push({ g: r.left - frame.left, d: r.right - frame.left, h2: r.top - frame.top, b: r.bottom - frame.top });
      rightEdge = r.left - frame.left;
    }
  }
  placeTeams(out, screen, screenTop, rightEdge, currentZone(wL, hPx * 2), hPx, rendered().forest ? [] : towerBoxes(wL, hPx * 2));
  // Position B2 organization title at the back/top of the outer org dotted ring.
  const b2 = sceneGraph().g5 && sceneGraph().g5.b2;
  const orgEl = sceneGraph().b2OrgEl;
  if (b2 && orgEl) {
    const topPos = p.set(before.x * b2.orgR, 2, before.z * b2.orgR);
    const c = screen(topPos);
    const el = orgEl;
    const w = el.offsetWidth || 120, hh = el.offsetHeight || 18;
    const z = currentZone(wL, hPx * 2);
    const x2 = Math.min(Math.max(c.x, w / 2 + 12), wL - w / 2 - 12);
    const y2 = Math.min(Math.max(c.y - 8, z.haut + hh + 6), hPx * 2 - z.bas - 6);
    el.classList.toggle('off', c.z > 1);
    el.style.transform = `translate(${Math.round(x2)}px, ${Math.round(y2)}px) translate(-50%, -100%)`;
    if (c.z <= 1) out.obstacles.push({ g: x2 - w / 2, d: x2 + w / 2, h2: y2 - hh, b: y2 });
  }
  const R = sceneGraph().regleG5;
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
      el.classList.toggle('off', c.z > 1);
      el.style.transform = `translate(${Math.round(x)}px, ${Math.round(y)}px)`;
      out.obstacles.push({ g: x, d: x + w, h2: y, b: y + hh });
    }
  }
  return out;
}
