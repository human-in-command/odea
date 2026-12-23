// Pure unit tests: the gap between the nodes of the Network scene (network-gap-pure.js).
// Covers the fix of #2130: a pair whose two nodes are both placed by the layout (`fx` set)
// is skipped, and the other pairs move exactly as before.
//
// COMMAND (from the repository root):
//   node --test tests/front/network/network-gap-pure.test.mjs

import assert from 'node:assert/strict';
import { test } from 'node:test';

const G = await import(new URL('../../../web/js/network/network-gap-pure.js', import.meta.url).href);
const { GAP, pushApart } = G;

const rayon = () => 10;

function noeud(x, y, z, extra = {}) {
  return { x, y, z, vx: 0, vy: 0, vz: 0, ...extra };
}

// The loop as it was in network-force-fields.js before #2130 (no skip): the reference.
function ancienEcart(ns, radiusOf) {
  for (let i = 0; i < ns.length; i++) {
    const a = ns[i]; if (!Number.isFinite(a.x)) continue;
    for (let j = i + 1; j < ns.length; j++) {
      const b = ns[j]; if (!Number.isFinite(b.x)) continue;
      let dx = b.x - a.x, dy = b.y - a.y, dz = b.z - a.z;
      const d = Math.hypot(dx, dy, dz) || 0.01;
      const mini = radiusOf(a) + radiusOf(b) + 40;
      if (d >= mini) continue;
      const k = ((mini - d) / d) * 0.25;
      dx *= k; dy *= k; dz *= k;
      a.vx -= dx; a.vy -= dy; a.vz -= dz; b.vx += dx; b.vy += dy; b.vz += dz;
    }
  }
}

test('the gap constant is the 40 the force has always used', () => {
  assert.equal(GAP, 40);
});

test('two free nodes closer than their radii plus the gap are pushed apart', () => {
  const a = noeud(0, 0, 0), b = noeud(5, 0, 0);
  pushApart([a, b], rayon);
  assert.ok(a.vx < 0, 'a moves away from b');
  assert.ok(b.vx > 0, 'b moves away from a');
  assert.equal(a.vx, -b.vx, 'the push is split evenly');
});

test('a pair farther than its radii plus the gap is left alone', () => {
  const a = noeud(0, 0, 0), b = noeud(10 + 10 + GAP + 1, 0, 0);
  pushApart([a, b], rayon);
  assert.equal(a.vx, 0);
  assert.equal(b.vx, 0);
});

test('a pair with both nodes pinned by the layout is skipped (#2130)', () => {
  const a = noeud(0, 0, 0, { fx: 0 }), b = noeud(3, 0, 0, { fx: 3 });
  let appels = 0;
  pushApart([a, b], (n) => { appels += 1; return rayon(n); });
  assert.equal(a.vx, 0, 'no velocity written on a pinned node');
  assert.equal(b.vx, 0, 'no velocity written on a pinned node');
  assert.equal(appels, 0, 'the radius is not even read for such a pair');
});

test('a pair with one free node is still pushed, the pinned node taking no effect', () => {
  const pose = noeud(0, 0, 0, { fx: 0 }), libre = noeud(4, 0, 0);
  pushApart([pose, libre], rayon);
  assert.ok(libre.vx > 0, 'the free node is pushed away from the pinned one');
});

test('a node not placed yet (no finite x) is skipped', () => {
  const a = noeud(0, 0, 0), b = noeud(NaN, 0, 0);
  pushApart([a, b], rayon);
  assert.equal(a.vx, 0);
  assert.equal(b.vx, 0);
});

test('the velocities of the free nodes are those of the former loop, on a mixed scene', () => {
  // seeded scene: a third of the nodes pinned, the others free, in a dense cluster
  let graine = 7;
  const hasard = () => { graine = (graine * 16807) % 2147483647; return graine / 2147483647; };
  const base = [];
  for (let i = 0; i < 60; i++) {
    const pose = i % 3 === 0;
    const p = { x: hasard() * 60, y: hasard() * 60, z: hasard() * 60 };
    base.push(noeud(p.x, p.y, p.z, pose ? { fx: p.x, fy: p.y, fz: p.z } : {}));
  }
  const avant = base.map((n) => ({ ...n })), apres = base.map((n) => ({ ...n }));
  // a rayon that differs by node, so the radii matter
  const rayonDe = (n) => 4 + (Math.abs(n.x) % 9);
  ancienEcart(avant, rayonDe);
  pushApart(apres, rayonDe);
  for (let i = 0; i < avant.length; i++) {
    if (avant[i].fx != null) continue; // the velocity of a pinned node is dropped by the simulation
    assert.equal(apres[i].vx, avant[i].vx, `vx of free node ${i}`);
    assert.equal(apres[i].vy, avant[i].vy, `vy of free node ${i}`);
    assert.equal(apres[i].vz, avant[i].vz, `vz of free node ${i}`);
  }
});
