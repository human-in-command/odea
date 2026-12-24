/*
 * Odea v2 — the user's interface, network-city-pick.js:
 * what lies under the pointer in the city, computed on screen from the same places the drawing
 * reads: name, column, ring, line, in that order.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { rendered } from './network-renders.js';
import { CITY_WIDTHS, cityWidth } from './network-city-places-pure.js';
import { wiresOf } from './network-city-rings.js';
import { RING } from './network-city-rings-pure.js';
import { ROUND } from './network-city-tracks-pure.js';
import { PICK, distanceToSegment, firstHit } from './network-city-threads-pure.js';
import { G5, columnHead } from './network-g5-measures-pure.js';
import { rayToTower } from './network-circuit-size-pure.js';
import { graph } from './network-graph.js';
import { towerBox } from './network-labels-pure.js';
import { passes } from './network-sieve.js';

/**
 * @typedef {{kind: number, miss: number, depth?: number, node?: any, link?: any}} Hit
 * @typedef {(x: number, y: number, z: number) => {x: number, y: number, unit: number, depth: number}|null} On
 */

/** How far around a round a click still takes it, in px on top of the margin. */
const REACH = 7;

/** A place of the scene on screen, with the px one unit takes there; null behind the camera. */
function projector(/** @type {any} */ g, /** @type {DOMRect} */ rect) {
  const cam = g.G.camera();
  const tanH = Math.tan((cam.fov * Math.PI / 180) / 2);
  const dir = cam.getWorldDirection(new g.V.THREE.Vector3());
  const p = new g.V.THREE.Vector3();
  return (/** @type {number} */ x, /** @type {number} */ y, /** @type {number} */ z) => {
    p.set(x, y, z);
    if (p.clone().sub(cam.position).dot(dir) <= 0) return null;
    const depth = p.distanceTo(cam.position);
    const unit = (rect.height / 2) / (Math.max(1, depth) * tanH);
    p.project(cam);
    return { x: rect.left + ((p.x + 1) / 2) * rect.width, y: rect.top + ((1 - p.y) / 2) * rect.height,
      unit, depth };
  };
}

/**
 * The columns and rings under the pointer.
 *
 * @param {any} g @param {On} on @param {number} cx @param {number} cy @param {number} margin
 * @param {{from: any, aim: any}|null} ray the pointer's, when the towers are met in space (Circuit)
 */
function nodeHits(g, on, cx, cy, margin, ray) {
  /** @type {Hit[]} */ const hits = [];
  for (const n of g.nodes.values()) {
    const thread = n.fil;
    if (!Number.isFinite(n.x) || !passes(n.id) || (thread && !g.cityShown?.has(n.id))) continue;
    const v = g.aviz.get(n.id) || g.hviz.get(n.id) || g.tviz.get(n.id);
    const head = on(n.x, n.y, n.z);
    if (!head || !v) continue;
    if (thread) {
      // a round is easy to reach; between two, the closest center
      const d = Math.hypot(cx - head.x, cy - head.y);
      const hung = !!g.cityRings?.has(n.id);
      if (d - (hung ? RING.wrote : ROUND) * head.unit <= margin + REACH) hits.push({ node: n, kind: hung ? PICK.hung : PICK.ring, miss: d, depth: head.depth });
      continue;
    }
    const foot = on(n.x, 0, n.z) || head;
    const half = G5.columnRadius * (rendered().forest ? CITY_WIDTHS[n.__rank || 0] : n.__width || cityWidth(0)) * head.unit;
    const body = distanceToSegment(cx, cy, foot.x, foot.y, head.x, head.y) - half;
    const top = Math.hypot(cx - head.x, cy - head.y) - v.sph.scale.x * head.unit;
    const met = ray ? rayToTower(ray.from, ray.aim, { x: n.x, z: n.z, r: G5.columnRadius * (n.__width || 0), h: n.y - columnHead(0).ts * 0.42 }) : null;
    const miss = met !== null ? 0 : Math.min(ray ? Math.max(1, body) : body, top);
    if (miss <= margin) hits.push({ node: n, kind: PICK.column, miss: Math.max(0, miss), depth: met ?? head.depth });
  }
  return hits;
}

/**
 * What each tower (`towerBox`) and each golden ring keeps free of the names of others on
 * screen, with the node it belongs to.
 * @param {number} width @param {number} height of the view, in px
 */
export function towerBoxes(width, height) {
  /** @type {(import('./network-labels-pure.js').ScreenBox & {owner: string})[]} */ const out = [];
  const g = /** @type {any} */ (graph);
  if (!g.G) return out;
  const on = projector(g, /** @type {any} */ ({ left: 0, top: 0, width, height }));
  for (const { n } of g.aviz.values()) {
    if (!Number.isFinite(n.x) || !passes(n.id)) continue;
    const head = on(n.x, n.y, n.z), foot = on(n.x, 0, n.z);
    if (!head || !foot) continue;
    const half = G5.columnRadius * (n.__width || cityWidth(0)) * foot.unit;
    out.push({ owner: n.id, ...towerBox(head, foot, half, !!n.__lit) });
  }
  for (const id of g.cityRings?.keys() || []) {
    const n = g.nodes.get(id), at = n && passes(id) && Number.isFinite(n.x) ? on(n.x, n.y, n.z) : null;
    if (!at) continue;
    const wide = RING.wrote * at.unit;
    // seen from the side, a ring is flatter than wide
    out.push({ owner: id, g: at.x - wide, d: at.x + wide, h2: at.y - wide / 2, b: at.y + wide / 2 });
  }
  return out;
}

/**
 * The names under the pointer.
 *
 * @param {any} g @param {number} cx @param {number} cy
 */
function nameHits(g, cx, cy) {
  /** @type {Hit[]} */ const hits = [];
  for (const [key, el] of g.labels || []) {
    if (el.classList.contains('off') || el.style.opacity === '0') continue;
    const r = el.getBoundingClientRect();
    const n = g.nodes.get(key);
    if (n && cx >= r.left - 2 && cx <= r.right + 2 && cy >= r.top - 2 && cy <= r.bottom + 2) {
      hits.push({ node: n, kind: PICK.name, miss: Math.hypot(cx - (r.left + r.right) / 2, cy - (r.top + r.bottom) / 2) });
    }
  }
  return hits;
}

/**
 * The threads whose track or wires lie under the pointer.
 *
 * @param {any} g @param {On} on @param {number} cx @param {number} cy @param {number} margin
 */
function trackHits(g, on, cx, cy, margin) {
  /** @type {Hit[]} */ const hits = [];
  for (const [id, laid] of g.cityBoard || []) {
    const node = g.nodes.get(id);
    if (!node || !passes(id)) continue;
    let miss = Infinity;
    for (const { points } of laid.tracks) {
      const seen = points.map((/** @type {{x: number, z: number}} */ p) => on(p.x, 0, p.z));
      for (let i = 1; i < seen.length; i++) {
        const a = seen[i - 1], b = seen[i];
        if (a && b) miss = Math.min(miss, distanceToSegment(cx, cy, a.x, a.y, b.x, b.y));
      }
    }
    if (miss <= margin) hits.push({ node, kind: PICK.line, miss });
  }
  for (const id of g.cityRings?.keys() || []) {
    const node = g.nodes.get(id);
    if (!node || !passes(id)) continue;
    let miss = Infinity;
    for (const wire of wiresOf(id)) {
      const seen = wire.map((p) => on(p.x, p.y, p.z));
      for (let i = 1; i < seen.length; i++) {
        const a = seen[i - 1], b = seen[i];
        if (a && b) miss = Math.min(miss, distanceToSegment(cx, cy, a.x, a.y, b.x, b.y));
      }
    }
    if (miss <= margin) hits.push({ node, kind: PICK.line, miss });
  }
  return hits;
}

/**
 * The target under the pointer: `{ node }` or `{ link }`, or null on empty ground.
 *
 * @param {number} cx @param {number} cy @param {boolean} finger
 * @returns {{ node?: any, link?: any } | null}
 */
export function cityPick(cx, cy, finger) {
  const g = /** @type {any} */ (graph);
  const rect = g.host.getBoundingClientRect();
  if (!rect.width || !rect.height) return null;
  const on = projector(g, rect), margin = finger ? 22 : 4;
  const cam = g.G.camera();
  const ray = rendered().circuit ? { from: cam.position, aim: new g.V.THREE.Vector3((cx - rect.left) / rect.width * 2 - 1,
    1 - (cy - rect.top) / rect.height * 2, 0.5).unproject(cam).sub(cam.position).normalize() } : null;
  return firstHit([...nodeHits(g, on, cx, cy, margin, ray), ...nameHits(g, cx, cy),
    ...trackHits(g, on, cx, cy, finger ? 14 : 5)]);
}
