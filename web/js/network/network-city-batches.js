/*
 * Odea v2 — the user's interface, network-city-batches.js:
 * the shafts and edges of the city's columns, or the stems of the forest, drawn in a few lots
 * instead of two objects per session. Each column keeps its own objects, which the renderings paint and fade as ever but
 * which are no longer drawn: the lots copy what they wear. Owner of those lots
 * (`graph.columnLots`).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { lotsOf, lotsSignature } from './network-city-batches-pure.js';
import { forestCopies } from './network-forest.js';
import { G5 } from './network-g5-measures-pure.js';
import { drawForestMarks, turnScale } from './network-forest-marks.js';
import { graph } from './network-graph.js';
import { rendered } from './network-renders.js';

/**
 * What a column object wears now, or null when it shows nothing.
 *
 * @param {any} v @param {any} mesh
 */
function copyOf(v, mesh) {
  const m = mesh.material;
  m.visible = false;   // drawn in its lot
  m.userData.lotted = true;
  if (!mesh.visible || v.veiled || !v.grp.visible || !Number.isFinite(v.n.x)) return null;
  return { x: v.n.x, y: (v.n.y || 0) + mesh.position.y, z: v.n.z, w: mesh.scale.x, h: mesh.scale.y,
    color: m.color, opacity: m.opacity };
}

/** @param {any} scene @param {any} lot */
function discard(scene, lot) {
  for (const o of lot.objects) {
    scene.remove(o);
    for (const part of o.children?.length ? o.children : [o]) {
      part.geometry?.dispose();
      part.material.dispose();
    }
  }
}

/** The vertices of a shared geometry, unindexed, kept with it. */
function shapeOf(/** @type {any} */ geometry) {
  if (!geometry.userData.flat) {
    const flat = geometry.index ? geometry.toNonIndexed() : geometry;
    geometry.userData.flat = { position: flat.attributes.position.array, uv: flat.attributes.uv?.array || null };
  }
  return geometry.userData.flat;
}

/**
 * Redoes the lots of one kind of column object when what they copy changed.
 *
 * @param {any} g @param {any} V @param {any} scene @param {string} kind @param {any} geometry
 * @param {import('./network-city-batches-pure.js').Copy[]} copies
 * @param {{textured: boolean, object: (buffer: any, look: any) => any}} make
 */
function draw(g, V, scene, kind, geometry, copies, make) {
  const sig = lotsSignature(copies);
  const had = g.columnLots.get(kind);
  if (had?.sig === sig) return;
  if (had) discard(scene, had);
  const shape = shapeOf(geometry);
  const objects = lotsOf(shape.position, make.textured ? shape.uv : null, copies).map((lot) => {
    const buffer = new V.THREE.BufferGeometry();
    buffer.setAttribute('position', new V.THREE.BufferAttribute(lot.position, 3));
    buffer.setAttribute('color', new V.THREE.BufferAttribute(lot.color, 3));
    if (lot.uv) buffer.setAttribute('uv', new V.THREE.BufferAttribute(lot.uv, 2));
    const object = make.object(buffer, { vertexColors: true, transparent: true, depthWrite: false,
      opacity: lot.opacity });
    object.raycast = () => {};
    scene.add(object);
    return object;
  });
  g.columnLots.set(kind, { sig, objects });
}

/**
 * Each frame, once the columns are placed and painted: draws them in lots in the city, and takes
 * the lots away in another rendering.
 */
export function drawColumnLots() {
  const g = /** @type {any} */ (graph), V = g.V, scene = g.G && g.G.scene();
  if (!scene) return;
  if (!rendered().city) {
    for (const lot of g.columnLots?.values() || []) discard(scene, lot);
    g.columnLots = null;
    return;
  }
  if (!g.columnLots) g.columnLots = new Map();
  /** @type {any[]} */ const shafts = [];
  /** @type {any[]} */ const edges = [];
  let map = null;
  const forest = !!rendered().forest;
  /** @type {any[]} */ const columns = [];
  for (const v of g.aviz.values()) {
    if (!v.colonne) continue;
    map = map || v.colonne.material.map;
    const shaft = copyOf(v, v.colonne), edge = copyOf(v, v.aretes);
    columns.push(v);
    if (shaft && !forest) shafts.push(shaft);
    if (edge && !forest) edges.push(edge);
  }
  const grown = forest ? forestCopies(columns, !g.columnLots.has('stems')) : null;
  const stems = grown ? grown.copies : forest ? null : [];
  if (grown || !forest) drawForestMarks(g, V, scene, grown);
  // closed, unlike the stems: a flat head seen from above is a disc, not a tube
  if (!g.geo.head) {
    g.geo.head = new V.THREE.CylinderGeometry(G5.rayonColonne, G5.rayonColonne, 1, 8, 1).translate(0, -0.5, 0);
  }
  const heads = grown ? grown.heads : forest ? null : [];
  if (heads) {
    draw(g, V, scene, 'heads', g.geo.head, heads, { textured: false,
      object: (/** @type {any} */ buffer, /** @type {any} */ look) => new V.THREE.Mesh(buffer, new V.THREE.MeshBasicMaterial(look)) });
  }
  if (stems) {
    // open and untextured: the column's gradient would ring every segment
    if (!g.geo.stem) {
      g.geo.stem = new V.THREE.CylinderGeometry(G5.rayonColonne, G5.rayonColonne, 1, 6, 1, true).translate(0, -0.5, 0);
    }
    draw(g, V, scene, 'stems', g.geo.stem, stems, { textured: false,
      object: (/** @type {any} */ buffer, /** @type {any} */ look) => new V.THREE.Mesh(buffer, new V.THREE.MeshBasicMaterial(look)) });
  }
  if (forest) turnScale(g);
  draw(g, V, scene, 'shafts', g.geo.colonne, shafts, { textured: true,
    object: (/** @type {any} */ buffer, /** @type {any} */ look) => new V.THREE.Mesh(buffer, new V.THREE.MeshBasicMaterial({ ...look, map })) });
  draw(g, V, scene, 'edges', g.geo.colonneAretes, edges, { textured: false,
    object: (/** @type {any} */ buffer, /** @type {any} */ look) => new V.THREE.LineSegments(buffer, new V.THREE.LineBasicMaterial(look)) });
}
