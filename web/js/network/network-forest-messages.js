// @ts-check

import { clamp } from './network-forest-camera-pure.js';
import { goldKind, participantsAt, threadLeaves, threadNode, talkingThreads } from './network-forest-messages-pure.js';
import { messageOpacity, nodeOpacity } from './network-forest-look-pure.js';

const ARCH_TALK = 0.85;
const ARCH_REST = 0.35;
const FOCUS_DIM = 0.25;
const DOSE_FLOOR = 0.5;

/**
 * @typedef {import('./network-forest-messages-pure.js').Message} Message
 * @typedef {{ x: number, y: number, z: number }} Spot
 */

/**
 * @param {any} group
 */
function clearGroup(group) {
  while (group.children.length) {
    const child = group.children[0];
    child.geometry?.dispose();
    child.material?.dispose();
    group.remove(child);
  }
}

/**
 * @param {any} THREE
 * @param {any} ground the colour of the ground
 * @param {string} color a colour, `#rrggbb`
 * @param {number} k the opacity of the colour over the ground
 * @returns {any} the colour as it shows on the ground
 */
function over(THREE, ground, color, k) {
  return ground.clone().lerp(new THREE.Color(color), clamp(k, 0, 1));
}

/**
 * @param {any} THREE
 * @param {any} group
 * @param {number[]} positions
 * @param {number[]} colors
 * @param {'lines' | 'dots'} kind
 */
function addBatch(THREE, group, positions, colors, kind) {
  if (!positions.length) return;
  const geometry = new THREE.BufferGeometry();
  geometry.setAttribute('position', new THREE.BufferAttribute(new Float32Array(positions), 3));
  geometry.setAttribute('color', new THREE.BufferAttribute(new Float32Array(colors), 3));
  if (kind === 'lines') {
    group.add(new THREE.LineSegments(geometry, new THREE.LineBasicMaterial({ vertexColors: true, depthWrite: false })));
  } else {
    group.add(new THREE.Points(geometry, new THREE.PointsMaterial({ vertexColors: true, size: 5, sizeAttenuation: false, depthWrite: false })));
  }
}

/**
 * @param {any} THREE
 * @param {any} group
 * @param {{ messages: Message[], nowMs: number, places: Map<string, { x: number, z: number }>,
 *   spanOf: (code: string) => { startMs: number, endMs: number } | undefined, heightOf: (t: number) => number,
 *   ground: string, discussion: string, human: string, dose: number, focus: string | null }} input
 * @returns {{ anchors: Map<string, Spot>, people: Map<string, { x: number, z: number }[]> }} the tops, and the people
 */
export function drawMessages(THREE, group, input) {
  clearGroup(group);
  const { nowMs, focus } = input;
  const ground = new THREE.Color(input.ground);
  const dose = DOSE_FLOOR + (1 - DOSE_FLOOR) * clamp(input.dose, 0, 1);
  const talking = new Set([...talkingThreads(input.messages, nowMs)].map(String));
  /** @type {Map<string, Spot>} */
  const anchors = new Map();
  /** @type {Map<string, { x: number, z: number }[]>} */
  const people = new Map();
  /** @type {Map<string, { at: number, pts: { x: number, z: number }[], node: { x: number, z: number } }>} */
  const last = new Map();
  /** @type {number[]} */
  const lines = [], dots = [];
  /** @type {any[]} */
  const lineColors = [], dotColors = [];
  for (const m of input.messages) {
    if (m.at > nowMs) continue;
    const key = String(m.thread);
    const focused = focus === null || focus === key ? 1 : FOCUS_DIM;
    const codes = [...new Set([m.code, ...(m.readers || [])].filter((c) => !!c))];
    const placed = participantsAt(/** @type {string[]} */ (codes), input.spanOf, m.at).filter((c) => input.places.has(c));
    if (!placed.length) continue;
    const pts = placed.map((c) => /** @type {{ x: number, z: number }} */ (input.places.get(c)));
    const node = threadNode(pts, key);
    if (!node) continue;
    const age = (nowMs - m.at) / 60000, y = input.heightOf(m.at), gold = goldKind(m, nowMs);
    const color = gold ? input.human : input.discussion;
    placed.forEach((c, i) => {
      const p = pts[i];
      const op = gold === 'present' ? 1 : messageOpacity(age, c === m.code);
      const tint = over(THREE, ground, color, op * focused * dose);
      lines.push(p.x, y, p.z, node.x, y, node.z);
      lineColors.push(tint.r, tint.g, tint.b, tint.r, tint.g, tint.b);
    });
    const dot = over(THREE, ground, input.discussion, nodeOpacity(age) * focused * dose);
    dots.push(node.x, y, node.z);
    dotColors.push(dot.r, dot.g, dot.b);
    people.set(key, [...(people.get(key) || []), ...pts]);
    const seen = last.get(key);
    if (!seen || m.at >= seen.at) last.set(key, { at: m.at, pts, node });
  }
  const top = input.heightOf(nowMs);
  for (const [key, e] of last) {
    if (threadLeaves(e.at, nowMs)) continue;
    const focused = focus === null || focus === key ? 1 : FOCUS_DIM;
    const apex = e.pts.length > 1
      ? top + Math.hypot(e.pts[0].x - e.pts[e.pts.length - 1].x, e.pts[0].z - e.pts[e.pts.length - 1].z) * 0.3
      : top + 40;
    anchors.set(key, { x: e.node.x, y: apex, z: e.node.z });
    const dot = over(THREE, ground, input.discussion, (talking.has(key) ? 1 : 0.6) * focused * dose);
    dots.push(e.node.x, apex, e.node.z);
    dotColors.push(dot.r, dot.g, dot.b);
    if (e.pts.length < 2) continue;
    const a = e.pts[0], b = e.pts[e.pts.length - 1];
    const curve = new THREE.QuadraticBezierCurve3(
      new THREE.Vector3(a.x, top, a.z),
      new THREE.Vector3((a.x + b.x) / 2, apex, (a.z + b.z) / 2),
      new THREE.Vector3(b.x, top, b.z),
    );
    const arch = over(THREE, ground, input.discussion, (talking.has(key) ? ARCH_TALK : ARCH_REST) * focused * dose);
    const geometry = new THREE.BufferGeometry().setFromPoints(curve.getPoints(24));
    group.add(new THREE.Line(geometry, new THREE.LineBasicMaterial({ color: arch, depthWrite: false })));
  }
  addBatch(THREE, group, lines, lineColors, 'lines');
  addBatch(THREE, group, dots, dotColors, 'dots');
  return { anchors, people };
}
