import test from 'node:test';
import assert from 'node:assert/strict';
import { chamferRing, circuitRibbonOf } from '../../../web/js/network/network-circuit-tracks-pure.ts';

const cross = (p, q, r) => {
  const ux = q[0] - p[0], uy = q[1] - p[1], uz = q[2] - p[2];
  const vx = r[0] - p[0], vy = r[1] - p[1], vz = r[2] - p[2];
  return [uy * vz - uz * vy, uz * vx - ux * vz, ux * vy - uy * vx];
};

/** @param {{points: number[], normals: number[]}} mesh */
function assertFacesAgreeWithNormals({ points, normals }) {
  assert.equal(points.length % 9, 0);
  assert.equal(normals.length, points.length);
  let checked = 0;
  for (let t = 0; t < points.length; t += 9) {
    const vertex = (k) => points.slice(t + 3 * k, t + 3 * k + 3);
    const normal = (k) => normals.slice(t + 3 * k, t + 3 * k + 3);
    const face = cross(vertex(0), vertex(1), vertex(2));
    if (Math.hypot(...face) < 1e-9) continue;
    checked++;
    for (const k of [0, 1, 2]) {
      const n = normal(k);
      assert.ok(face[0] * n[0] + face[1] * n[1] + face[2] * n[2] > 0, `triangle ${t / 9} is wound against its normal ${k}`);
    }
  }
  assert.ok(checked > 0, 'mesh has non-degenerate triangles');
}

test('a straight circuit track has its faces wound with its normals', () => {
  assertFacesAgreeWithNormals(circuitRibbonOf([{ x: 0, z: 0 }, { x: 20, z: 0 }], 4, 1.3));
});

test('a turning circuit track has its faces wound with its normals', () => {
  assertFacesAgreeWithNormals(circuitRibbonOf([{ x: 0, z: 0 }, { x: 20, z: 0 }, { x: 40, z: 20 }], 4, 1.3));
});

test('a circuit track shortened at a junction has its faces wound with its normals', () => {
  const trunk = { a: { x: 20, z: -6 }, b: { x: 20, z: 6 }, width: 4 };
  const mesh = circuitRibbonOf([{ x: 0, z: 0 }, { x: 20, z: 0 }], 4, 1.3, [trunk]);
  assert.ok(mesh.points.length > 0, 'the shortened track is still drawn');
  const maxX = Math.max(...mesh.points.filter((_, i) => i % 3 === 0));
  assert.ok(maxX < 19, 'the track stops short of the junction');
  assertFacesAgreeWithNormals(mesh);
});

test('a chamfered ring has its faces wound with its normals', () => {
  assertFacesAgreeWithNormals(chamferRing({ x: 0, z: 0 }, 4.8, 2.9, 2.03, 0.34, 12));
});
