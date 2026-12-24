// @ts-check

import { talkingThreads } from './network-forest-messages-pure.js';

/**
 * @param {any} THREE
 * @param {any} group
 * @param {{ messages: any[], nowMs: number, places: Map<string, { x: number, z: number }>, heightOf: (t: number) => number,
 *   color: string }} input
 */
export function drawArches(THREE, group, input) {
  while (group.children.length) {
    const child = group.children[0];
    child.geometry?.dispose();
    child.material?.dispose();
    group.remove(child);
  }
  if (!input.color) return;
  const talking = talkingThreads(input.messages, input.nowMs);
  for (const thread of talking) {
    const seen = input.messages.filter((m) => m.thread === thread);
    const codes = new Set(seen.flatMap((m) => [m.code, ...(m.readers || [])]).filter(Boolean));
    const points = [...codes].map((c) => input.places.get(c)).filter((p) => p !== undefined);
    if (points.length < 2) continue;
    const a = points[0], b = points[points.length - 1];
    const top = input.heightOf(input.nowMs) + Math.hypot(a.x - b.x, a.z - b.z) * 0.3;
    const curve = new THREE.QuadraticBezierCurve3(
      new THREE.Vector3(a.x, input.heightOf(input.nowMs), a.z),
      new THREE.Vector3((a.x + b.x) / 2, top, (a.z + b.z) / 2),
      new THREE.Vector3(b.x, input.heightOf(input.nowMs), b.z),
    );
    const geometry = new THREE.BufferGeometry().setFromPoints(curve.getPoints(24));
    group.add(new THREE.Line(geometry, new THREE.LineBasicMaterial({ color: input.color, transparent: true, opacity: 0.85 })));
  }
}
