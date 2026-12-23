/*
 * Odea v2 — the user's interface, network-city-streets.js:
 * the streets and bases of the city in the scene, redone when they move or the filter changes;
 * a street that leaves fades where it lay. Owner of those objects (`graph.streets`).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { releaseLater } from './network-release.js';
import { FADE_MS } from './network-birth.js';
import { graph } from './network-graph.js';
import { paletteScene } from './network-palette.js';
import { shownOf } from './network-sieve.js';

/** What is left of a street or base while something is hovered, so that its threads show. */
const HOVERED = 0.14;

/**
 * Steps streets and bases back while something is hovered, and brings them back.
 *
 * @param {boolean} hovered
 */
export function dimStreets(hovered) {
  for (const o of /** @type {any} */ (graph).streets || []) {
    o.material.opacity = o.userData.opacity * (hovered ? HOVERED : 1);
  }
}

/** @param {any} V @param {number[]} points */
function geometryOf(V, points) {
  const geometry = new V.THREE.BufferGeometry();
  geometry.setAttribute('position', new V.THREE.Float32BufferAttribute(points, 3));
  return geometry;
}

/** @param {any} scene @param {any} object */
function discard(scene, object) {
  scene.remove(object);
  object.geometry.dispose();
  releaseLater(object.material);
}

/**
 * The color of a street or base: that of its project, brighter at work, dulled at rest.
 *
 * @param {any} V @param {string} repo @param {boolean} working
 */
function tint(V, repo, working) {
  const g = /** @type {any} */ (graph), P = paletteScene();
  const color = new V.THREE.Color((g.repoTints && g.repoTints.get(repo)) || P.gris);
  // on a light ground a lighter color would fade into it
  if (working) return P.clair ? color : color.lerp(new V.THREE.Color('#ffffff'), 0.25);
  return color.lerp(new V.THREE.Color(P.gris), 0.5);
}

/**
 * A mesh of flat triangles that neither hides nor catches the pointer.
 *
 * @param {any} V @param {number[]} points @param {any} color @param {number} opacity
 */
function flat(V, points, color, opacity) {
  const mesh = new V.THREE.Mesh(geometryOf(V, points), new V.THREE.MeshBasicMaterial({ color, opacity,
    transparent: true, depthWrite: false, side: V.THREE.DoubleSide }));
  mesh.raycast = () => {};
  return mesh;
}

/**
 * A street whose session left, fading where it lay.
 *
 * @param {any} scene @param {any} mesh
 */
function fade(scene, mesh) {
  const from = performance.now(), opacity = mesh.material.opacity;
  const step = (/** @type {number} */ t) => {
    const left = 1 - (t - from) / FADE_MS;
    if (left <= 0) { discard(scene, mesh); return; }
    mesh.material.opacity = opacity * Math.min(1, left);
    requestAnimationFrame(step);
  };
  scene.add(mesh);
  requestAnimationFrame(step);
}

/**
 * One mesh for all the streets of a project in one state.
 *
 * @param {any} V @param {import('./network-city-streets-pure.js').Street[]} streets
 */
function streetMeshes(V, streets) {
  const groups = new Map();
  for (const s of streets) {
    const key = `${s.repo}|${s.working}`;
    if (!groups.has(key)) groups.set(key, { repo: s.repo, working: s.working, points: [] });
    groups.get(key).points.push(...s.triangles);
  }
  return [...groups.values()].map((s) => flat(V, s.points, tint(V, s.repo, s.working), s.working ? 0.92 : 0.26));
}

/**
 * The filled hexagons and outlines of the bases.
 *
 * @param {any} V @param {import('./network-city-streets-pure.js').Base[]} bases
 */
function baseObjects(V, bases) {
  return bases.flatMap((b) => {
    const color = tint(V, b.repo, b.filled);
    const lines = new V.THREE.LineSegments(geometryOf(V, b.lines), new V.THREE.LineBasicMaterial({ color,
      transparent: true, opacity: 0.8, depthWrite: false }));
    lines.raycast = () => {};
    return b.filled ? [flat(V, b.triangles, color, 0.45), lines] : [lines];
  });
}

/** Whether the filter still shows a session: its street and base go with its column. */
function seen(/** @type {string} */ id) { return shownOf(id) > 0.5; }

/**
 * Draws the streets and bases of the city (see `cityStreets`, `cityBases`), empty lists taking
 * them away.
 *
 * @param {import('./network-city-streets-pure.js').Street[]} streets
 * @param {(seen: (id: string) => boolean) => import('./network-city-streets-pure.js').Base[]} basesOf
 */
export function drawStreets(streets, basesOf) {
  /** @type {any} */ (graph).streetsInput = { streets, basesOf };
  redraw();
}

/**
 * Each frame: redoes the streets and bases when the filter hides or brings back a session. The
 * other renderings have none.
 */
export function sieveStreets() {
  const g = /** @type {any} */ (graph), input = g.streetsInput;
  if (!input?.streets.length) return;
  const hidden = [...g.nodes.keys()].filter((id) => !seen(id)).join(',');
  if (hidden === (g.streetsHidden || '')) return;
  redraw();
}

/** Brings the scene to what the last streets and the filter ask. */
function redraw() {
  const g = /** @type {any} */ (graph), V = g.V, scene = g.G && g.G.scene();
  if (!scene || !g.streetsInput) return;
  const { streets: all, basesOf } = g.streetsInput;
  g.streetsHidden = [...g.nodes.keys()].filter((id) => !seen(id)).join(',');
  const streets = all.filter((/** @type {any} */ s) => seen(s.id) && seen(s.from));
  const bases = basesOf(seen);
  const sig = [paletteScene().version, ...streets.map((/** @type {any} */ s) => [s.id, s.repo, s.working, g.repoTints?.get(s.repo),
    s.triangles.map(Math.round).join(',')].join(':')), ...bases.map((/** @type {any} */ b) => [b.repo, b.filled, g.repoTints?.get(b.repo),
    b.lines.map(Math.round).join(',')].join(':'))].join('|');
  if (sig === (g.streetsSig || '')) return;
  g.streetsSig = sig;
  // what the filter hides goes with its column, without the fade of a departure
  const stays = new Set(all.map((/** @type {any} */ s) => s.id));
  // leaving the city takes everything away at once
  if (streets.length) {
    for (const s of g.streetList || []) if (!stays.has(s.id)) {
      fade(scene, flat(V, s.triangles, tint(V, s.repo, s.working), s.working ? 0.92 : 0.26));
    }
  }
  g.streetList = streets;
  for (const object of g.streets || []) discard(scene, object);
  g.streets = [...streetMeshes(V, streets), ...baseObjects(V, bases)];
  for (const object of g.streets) {
    object.userData.opacity = object.material.opacity;
    scene.add(object);
  }
  dimStreets(!!g.hlNode);
}
