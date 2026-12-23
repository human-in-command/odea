/*
 * Odea v2 — the user's interface, network-forest-marks.js:
 * what ties each tree of the forest to its ground and tells who works: the lights at the top
 * of the stems at work, the glow at the foot of the stems that have no branch, and one ring per
 * project at the height of the instant shown. Each kind is drawn at once; none catches the
 * pointer.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { paletteScene } from './network-palette.js';

/** The two triangles of a square lying on the ground, by their corners. */
const SQUARE = [[-1, -1], [-1, 1], [1, 1], [-1, -1], [1, 1], [1, -1]];
const RING_SIDES = 96;

/** A soft round light, drawn once and kept. */
function glowTexture(/** @type {any} */ g, /** @type {any} */ V) {
  if (!g.geo.glow) {
    const canvas = document.createElement('canvas');
    canvas.width = canvas.height = 64;
    const ink = /** @type {CanvasRenderingContext2D} */ (canvas.getContext('2d'));
    const fade = ink.createRadialGradient(32, 32, 0, 32, 32, 32);
    fade.addColorStop(0, 'rgba(255,255,255,1)');
    fade.addColorStop(0.3, 'rgba(255,255,255,0.7)');
    fade.addColorStop(1, 'rgba(255,255,255,0)');
    ink.fillStyle = fade;
    ink.fillRect(0, 0, 64, 64);
    g.geo.glow = new V.THREE.CanvasTexture(canvas);
  }
  return g.geo.glow;
}

/** A buffer of positions and colors, `size` numbers per color. */
function bufferOf(/** @type {any} */ V, /** @type {number[]} */ positions, /** @type {number[]} */ colors, size = 3) {
  const buffer = new V.THREE.BufferGeometry();
  buffer.setAttribute('position', new V.THREE.BufferAttribute(new Float32Array(positions), 3));
  buffer.setAttribute('color', new V.THREE.BufferAttribute(new Float32Array(colors), size));
  return buffer;
}

/** The lights on the stems of those at work. */
function lightsOf(/** @type {any} */ g, /** @type {any} */ V, /** @type {any[]} */ lights) {
  if (!lights.length) return null;
  // the size of a point ignores the angle of the camera: it is given back here
  const size = 100 / Math.tan((g.G.camera().fov || 40) * Math.PI / 360);
  return new V.THREE.Points(bufferOf(V, lights.flatMap((l) => [l.x, l.y, l.z]), lights.flatMap((l) => [l.color.r, l.color.g, l.color.b])),
    new V.THREE.PointsMaterial({ size, map: glowTexture(g, V), vertexColors: true, transparent: true, depthWrite: false }));
}

/** The glows where trees are planted, lying on the ground. */
function feetOf(/** @type {any} */ g, /** @type {any} */ V, /** @type {any[]} */ feet) {
  if (!feet.length) return null;
  /** @type {number[]} */ const positions = [], colors = [], coords = [];
  for (const f of feet) {
    for (const [a, b] of SQUARE) {
      positions.push(f.x + a * f.size, 2, f.z + b * f.size);
      coords.push((a + 1) / 2, (b + 1) / 2);
      colors.push(f.color.r, f.color.g, f.color.b, f.strength);
    }
  }
  const buffer = bufferOf(V, positions, colors, 4);
  buffer.setAttribute('uv', new V.THREE.BufferAttribute(new Float32Array(coords), 2));
  return new V.THREE.Mesh(buffer, new V.THREE.MeshBasicMaterial({ map: glowTexture(g, V), vertexColors: true,
    transparent: true, depthWrite: false, side: V.THREE.DoubleSide }));
}

/** A ring per project at the height `y`, around its ground. */
function ringsOf(/** @type {any} */ g, /** @type {any} */ V, /** @type {number} */ y) {
  /** @type {number[]} */ const positions = [], colors = [];
  for (const island of g.g5?.iles || []) {
    const color = new V.THREE.Color(g.repoTints?.get(island.repo) || paletteScene().gris);
    for (let k = 0; k < RING_SIDES; k++) {
      for (const at of [k, k + 1]) {
        const a = at / RING_SIDES * Math.PI * 2;
        positions.push(island.x + Math.cos(a) * island.R, y, island.z + Math.sin(a) * island.R);
        colors.push(color.r, color.g, color.b);
      }
    }
  }
  if (!positions.length) return null;
  return new V.THREE.LineSegments(bufferOf(V, positions, colors),
    new V.THREE.LineBasicMaterial({ vertexColors: true, transparent: true, opacity: 0.55, depthWrite: false }));
}

/**
 * Redraws the marks, or takes them away. They are kept with the lots of the columns
 * (`graph.columnLots`), which discard them when the rendering leaves the city.
 *
 * @param {any} g @param {any} V @param {any} scene
 * @param {{lights: any[], feet: any[], full: number}|null} grown what the stems gave; null: none
 */
export function drawForestMarks(g, V, scene, grown) {
  const made = {
    lights: grown && lightsOf(g, V, grown.lights),
    feet: grown && feetOf(g, V, grown.feet),
    rings: grown && ringsOf(g, V, grown.full),
  };
  for (const [kind, object] of Object.entries(made)) {
    for (const old of g.columnLots.get(kind)?.objects || []) {
      scene.remove(old);
      old.geometry.dispose();
      old.material.dispose();
    }
    g.columnLots.delete(kind);
    if (!object) continue;
    object.raycast = () => {};
    scene.add(object);
    g.columnLots.set(kind, { objects: [object] });
  }
}
