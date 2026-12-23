/*
 * Odea v2 — the user's interface, network-city-pick.js:
 * what lies under the pointer in the city, computed on screen from the same places the drawing
 * reads: name, column, ring, line, in that order.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { CITY_WIDTHS } from './network-city-places-pure.js';
import { PICK, distanceToSegment, firstHit } from './network-city-threads-pure.js';
import { G5 } from './network-g5-measures-pure.js';
import { graph } from './network-graph.js';
import { linkShown, passes } from './network-sieve.js';

/**
 * @typedef {{kind: number, miss: number, depth?: number, node?: any, link?: any}} Hit
 * @typedef {(x: number, y: number, z: number) => {x: number, y: number, unit: number, depth: number}|null} On
 */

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
 */
function nodeHits(g, on, cx, cy, margin) {
  /** @type {Hit[]} */ const hits = [];
  for (const n of g.nodes.values()) {
    if (!Number.isFinite(n.x) || !passes(n.id) || (n.fil && !g.cityShown?.has(n.id))) continue;
    const v = g.aviz.get(n.id) || g.hviz.get(n.id) || g.tviz.get(n.id);
    const head = on(n.x, n.y, n.z);
    if (!head || !v) continue;
    if (n.fil) {
      // between two rings, the closest center
      const d = Math.hypot(cx - head.x, cy - head.y);
      if (d - 7 * head.unit <= margin) hits.push({ node: n, kind: PICK.ring, miss: d, depth: head.depth });
      continue;
    }
    const foot = on(n.x, 0, n.z) || head;
    const half = G5.rayonColonne * CITY_WIDTHS[n.__rank || 0] * head.unit;
    const miss = Math.min(distanceToSegment(cx, cy, foot.x, foot.y, head.x, head.y) - half,
      Math.hypot(cx - head.x, cy - head.y) - v.sph.scale.x * head.unit);
    if (miss <= margin) hits.push({ node: n, kind: PICK.column, miss: Math.max(0, miss), depth: head.depth });
  }
  return hits;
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
 * The thread lines under the pointer.
 *
 * @param {any} g @param {On} on @param {number} cx @param {number} cy @param {number} margin
 */
function lineHits(g, on, cx, cy, margin) {
  /** @type {Hit[]} */ const hits = [];
  for (const l of g.links.values()) {
    if (!g.cityShown?.has(l.target.id) || linkShown(l) <= 0) continue;
    const a = on(l.source.x, l.target.y, l.source.z), b = on(l.target.x, l.target.y, l.target.z);
    if (!a || !b) continue;
    const miss = distanceToSegment(cx, cy, a.x, a.y, b.x, b.y);
    if (miss <= margin) hits.push({ link: l, kind: PICK.line, miss });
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
  return firstHit([...nodeHits(g, on, cx, cy, margin), ...nameHits(g, cx, cy),
    ...lineHits(g, on, cx, cy, finger ? 14 : 5)]);
}
