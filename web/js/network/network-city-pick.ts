import { rendered } from './network-renders.js';
import { cityWidth } from './network-city-places-pure.ts';
import { wiresOf } from './network-city-rings.ts';
import { RING } from './network-city-rings-pure.ts';
import { ROUND } from './network-city-tracks-pure.ts';
import type { Board } from './network-city-tracks-pure.ts';
import { PICK, distanceToSegment, firstHit } from './network-city-threads-pure.ts';
import { G5, columnHead } from './network-g5-measures-pure.ts';
import { rayToTower } from './network-circuit-size-pure.js';
import { graph } from './network-graph.ts';
import { towerBox } from './network-labels-pure.js';
import type { ScreenBox } from './network-labels-pure.js';
import { passes } from './network-sieve.js';
import type { SceneCamera, SceneNode, SceneVector3, SceneVendor3D } from '../../../tests/front/types/network-scene.js';

export interface Hit { kind: number; miss: number; depth?: number; node?: SceneNode; link?: unknown }
export type On = (x: number, y: number, z: number) => { x: number; y: number; unit: number; depth: number } | null;

interface PickGraph {
  V: SceneVendor3D;
  G: { camera(): SceneCamera & { position: SceneVector3; fov: number } } | null;
  host: HTMLElement;
  nodes: Map<string, SceneNode & { __lit?: boolean; __width?: number }>;
  aviz: Map<string, { n: SceneNode & { __lit?: boolean; __width?: number }; sph: { scale: { x: number } } }>;
  hviz: Map<string, { n: SceneNode; sph: { scale: { x: number } } }>;
  tviz: Map<string, { n: SceneNode; sph: { scale: { x: number } } }>;
  labels?: Map<string, HTMLElement>;
  cityShown?: Set<string>;
  cityRings?: Map<string, unknown>;
  cityBoard?: Board;
}

const REACH = 7;

// Null behind the camera; unit is px per scene unit at depth.
function projector(g: PickGraph, rect: { left: number; top: number; width: number; height: number }): On {
  const cam = g.G!.camera();
  const tanH = Math.tan((cam.fov * Math.PI / 180) / 2);
  const dir = cam.getWorldDirection(new g.V.THREE.Vector3());
  const p = new g.V.THREE.Vector3();
  return (x: number, y: number, z: number) => {
    p.set(x, y, z);
    if (p.clone().sub(cam.position).dot(dir) <= 0) return null;
    const depth = p.distanceTo(cam.position);
    const unit = (rect.height / 2) / (Math.max(1, depth) * tanH);
    p.project(cam);
    return { x: rect.left + ((p.x + 1) / 2) * rect.width, y: rect.top + ((1 - p.y) / 2) * rect.height,
      unit, depth };
  };
}

function nodeHits(
  g: PickGraph,
  on: On,
  cx: number,
  cy: number,
  margin: number,
  ray: { from: SceneVector3; aim: SceneVector3 } | null,
) {
  const hits: Hit[] = [];
  for (const n of g.nodes.values()) {
    const thread = n.fil;
    if (!Number.isFinite(n.x) || !passes(n.id) || (thread && !g.cityShown?.has(n.id))) continue;
    const v = g.aviz.get(n.id) || g.hviz.get(n.id) || g.tviz.get(n.id);
    const head = on(n.x as number, n.y as number, n.z as number);
    if (!head || !v) continue;
    if (thread) {
      const d = Math.hypot(cx - head.x, cy - head.y);
      const hung = !!g.cityRings?.has(n.id);
      if (d - (hung ? RING.wrote : ROUND) * head.unit <= margin + REACH) hits.push({ node: n, kind: hung ? PICK.hung : PICK.ring, miss: d, depth: head.depth });
      continue;
    }
    const foot = on(n.x as number, 0, n.z as number) || head;
    const half = G5.columnRadius * (n.__width || cityWidth(0)) * head.unit;
    const body = distanceToSegment(cx, cy, foot.x, foot.y, head.x, head.y) - half;
    const top = Math.hypot(cx - head.x, cy - head.y) - v.sph.scale.x * head.unit;
    const met = ray ? rayToTower(ray.from, ray.aim, { x: n.x as number, z: n.z as number, r: G5.columnRadius * (n.__width || 0), h: (n.y as number) - columnHead(0).ts * 0.42 }) : null;
    const miss = met !== null ? 0 : Math.min(ray ? Math.max(1, body) : body, top);
    if (miss <= margin) hits.push({ node: n, kind: PICK.column, miss: Math.max(0, miss), depth: met ?? head.depth });
  }
  return hits;
}

export function towerBoxes(width: number, height: number) {
  const out: (ScreenBox & { owner: string })[] = [];
  const g = graph as unknown as PickGraph;
  if (!g.G) return out;
  const on = projector(g, { left: 0, top: 0, width, height });
  for (const { n } of g.aviz.values()) {
    if (!Number.isFinite(n.x) || !passes(n.id)) continue;
    const head = on(n.x as number, n.y as number, n.z as number), foot = on(n.x as number, 0, n.z as number);
    if (!head || !foot) continue;
    const half = G5.columnRadius * (n.__width || cityWidth(0)) * foot.unit;
    out.push({ owner: n.id, ...towerBox(head, foot, half, !!n.__lit) });
  }
  for (const id of g.cityRings?.keys() || []) {
    const n = g.nodes.get(id), at = n && passes(id) && Number.isFinite(n.x) ? on(n.x as number, n.y as number, n.z as number) : null;
    if (!at) continue;
    const wide = RING.wrote * at.unit;
    // Seen from the side, a ring appears flatter than wide.
    out.push({ owner: id, g: at.x - wide, d: at.x + wide, h2: at.y - wide / 2, b: at.y + wide / 2 });
  }
  return out;
}

function nameHits(g: PickGraph, cx: number, cy: number) {
  const hits: Hit[] = [];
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

function trackHits(g: PickGraph, on: On, cx: number, cy: number, margin: number) {
  const hits: Hit[] = [];
  for (const [id, laid] of g.cityBoard || []) {
    const node = g.nodes.get(id);
    if (!node || !passes(id)) continue;
    let miss = Infinity;
    for (const { points } of laid.tracks) {
      const seen = points.map((p: { x: number; z: number }) => on(p.x, 0, p.z));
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

export function cityPick(cx: number, cy: number, finger: boolean): { node?: SceneNode; link?: unknown } | null {
  const g = graph as unknown as PickGraph;
  const rect = g.host.getBoundingClientRect();
  if (!rect.width || !rect.height) return null;
  const on = projector(g, rect), margin = finger ? 22 : 4;
  const cam = g.G!.camera();
  const ray = rendered().circuit ? { from: cam.position, aim: (new g.V.THREE.Vector3((cx - rect.left) / rect.width * 2 - 1,
    1 - (cy - rect.top) / rect.height * 2, 0.5) as SceneVector3 & { unproject(c: SceneCamera): SceneVector3 }).unproject(cam).sub(cam.position).normalize() } : null;
  return firstHit([...nodeHits(g, on, cx, cy, margin, ray), ...nameHits(g, cx, cy),
    ...trackHits(g, on, cx, cy, finger ? 14 : 5)]);
}
