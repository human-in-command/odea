/*
 * Odea v2 — the user's interface, network-city-lineage.js:
 * the spark of a birth and the line of the session under the pointer. Owner of those objects
 * (`graph.lineage`, `graph.sparks`).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { SPARK_S, inTheAir, launchersOf, lineOf, newborn } from './network-city-lineage-pure.js';
import { glows } from './network-city-towers.js';
import { graph } from './network-graph.js';
import { REDUCED, paletteScene } from './network-palette.js';
import { releaseLater } from './network-release.js';
import { replayCut } from './network-timeline.js';

/** How far the line under the pointer rises above the higher of two heads, and the size of a spark. */
const OVER = 30, SPARK = 16;

function drop(/** @type {any} */ scene, /** @type {any[]} */ objects) {
  for (const o of objects) {
    scene.remove(o);
    o.geometry.dispose();
    releaseLater(o.material);
  }
}

/**
 * Sends a spark towards each session born since the last frame, and returns those whose tower
 * must still wait in the ground.
 *
 * @param {any} g @param {{id: string, sess: any, x: number, z: number}[]} towers @param {number} now in s
 * @returns {Set<string>} ids
 */
export function births(g, towers, now) {
  const known = g.towersSeen;
  g.towersSeen = new Set([...(known || []), ...towers.map((t) => t.id)]);
  g.sparks = (g.sparks || []).filter((/** @type {any} */ p) => now - p.at < SPARK_S);
  if (known && !REDUCED && replayCut() === null) {
    const launchers = launchersOf(new Map(towers.map((t) => [t.id, t.sess])));
    const at = new Map(towers.map((t) => [t.id, t]));
    for (const t of towers) {
      const from = at.get(launchers.get(t.id) || '');
      if (!known.has(t.id) && from && newborn(t.sess, Date.now())) g.sparks.push({ id: t.id, from, to: t, at: now });
    }
  }
  return new Set(g.sparks.map((/** @type {any} */ p) => p.id));
}

/** Each frame: the sparks on their way, along the ground. */
export function drawSparks(/** @type {any} */ V, /** @type {any} */ scene, /** @type {number} */ now) {
  const g = /** @type {any} */ (graph), P = paletteScene();
  drop(scene, g.sparkObjects || []);
  g.sparkObjects = [];
  if (!g.sparks?.length) return;
  const color = new V.THREE.Color(P.clair ? P.gris : '#ffffff');
  const items = g.sparks.map((/** @type {any} */ p) => {
    const t = Math.min(1, (now - p.at) / SPARK_S);
    return { x: p.from.x + (p.to.x - p.from.x) * t, y: 6, z: p.from.z + (p.to.z - p.from.z) * t,
      size: SPARK, flat: false, color, opacity: 0.95 };
  });
  g.sparkObjects = [glows(V.THREE, items, P.additif)];
  scene.add(g.sparkObjects[0]);
}

/**
 * Draws the line of the session under the pointer above the towers, redone when it changes;
 * nothing at rest.
 *
 * @param {any} V @param {any} scene
 * @param {Map<string, {sess: any, x: number, z: number, h: number}>} towers by id
 */
export function drawLine(V, scene, towers) {
  const g = /** @type {any} */ (graph), P = paletteScene(), picked = g.hlNode?.sess ? g.hlNode.id : null;
  const links = picked && towers.has(picked)
    ? lineOf(picked, launchersOf(new Map([...towers].map(([id, t]) => [id, t.sess])))) : [];
  const head = (/** @type {string} */ id) => {
    const t = towers.get(id) || { x: 0, h: 0, z: 0 };
    return { x: t.x, y: t.h, z: t.z };
  };
  const sig = `${P.version}|${links.map(([a, b]) => [a, b, Math.round(head(a).y), Math.round(head(b).y)].join()).join(';')}`;
  if (sig === g.lineageSig) return;
  g.lineageSig = sig;
  drop(scene, g.lineage || []);
  g.lineage = links.map((/** @type {[string, string]} */ [a, b]) => {
    const points = inTheAir(head(a), head(b), Math.max(head(a).y, head(b).y) + OVER).map((/** @type {{x: number, y: number, z: number}} */ p) => new V.THREE.Vector3(p.x, p.y, p.z));
    const line = new V.THREE.Line(new V.THREE.BufferGeometry().setFromPoints(points),
      new V.THREE.LineBasicMaterial({ color: P.clair ? P.gris : '#ffffff', transparent: true, opacity: 0.85, depthTest: false }));
    line.renderOrder = 5;
    line.raycast = () => {};
    scene.add(line);
    return line;
  });
}

/** Takes the sparks and the line away: another rendering takes the scene. */
export function clearLineage(/** @type {any} */ scene) {
  const g = /** @type {any} */ (graph);
  drop(scene, [...(g.sparkObjects || []), ...(g.lineage || [])]);
  g.sparkObjects = []; g.sparks = []; g.lineage = []; g.lineageSig = '';
}
