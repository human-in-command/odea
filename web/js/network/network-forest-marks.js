/*
 * Odea v2 — the user's interface, network-forest-marks.js:
 * what ties each tree of the forest to its ground and tells who works: the lights at the top
 * of the stems at work, the glow at the foot of the stems that have no branch, and one ring per
 * project at the height of the instant shown, and the scale of hours left of the projects. None
 * catches the pointer.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { paletteScene } from './network-palette.js';
import { FOREST_SCALE_ROOM } from './network-forest-pure.js';
import { fmtHM } from '../core/core.js';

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

/** Which way is right on the ground, seen from the camera. */
function rightOf(/** @type {any} */ cam) {
  const x = cam.matrixWorld.elements[0], z = cam.matrixWorld.elements[2], long = Math.hypot(x, z) || 1;
  return { x: x / long, z: z / long };
}

/** How far the projects reach left of the middle, seen from the camera. */
function leftReach(/** @type {any} */ g, /** @type {{x: number, z: number}} */ right) {
  let far = 0;
  for (const island of g.g5?.iles || []) far = Math.max(far, island.R - (island.x * right.x + island.z * right.z));
  return far;
}

/**
 * The points the framing of the forest holds: the ground of each project and its ring, and the
 * room of the hour scale. The guests and the teams around are left out.
 *
 * @param {any} g @param {any} cam @param {number} height
 * @returns {{x: number, y: number, z: number}[]}
 */
export function forestPoints(g, cam, height) {
  const out = [], right = rightOf(cam), far = leftReach(g, right) + FOREST_SCALE_ROOM;
  for (const y of [0, height]) {
    for (const island of g.g5?.iles || []) {
      for (let k = 0; k < 24; k++) {
        const a = k / 24 * Math.PI * 2;
        out.push({ x: island.x + Math.cos(a) * island.R, y, z: island.z + Math.sin(a) * island.R });
      }
    }
    out.push({ x: -right.x * far, y, z: -right.z * far });
  }
  return out;
}

/** A line of text that always faces the camera, its right end at its place. */
function textOf(/** @type {any} */ V, /** @type {string} */ text, /** @type {string} */ token, /** @type {boolean} */ strong) {
  const canvas = document.createElement('canvas');
  canvas.width = 192; canvas.height = 48;
  const ink = /** @type {CanvasRenderingContext2D} */ (canvas.getContext('2d'));
  ink.font = `${strong ? '700 38px' : '500 32px'} ${getComputedStyle(document.body).fontFamily}`;
  ink.textAlign = 'right';
  ink.textBaseline = 'middle';
  ink.fillStyle = getComputedStyle(document.documentElement).getPropertyValue(token).trim();
  ink.fillText(text, 184, 24);
  const sprite = new V.THREE.Sprite(new V.THREE.SpriteMaterial({ map: new V.THREE.CanvasTexture(canvas),
    transparent: true, depthWrite: false }));
  sprite.center.set(1, 0.5);
  sprite.scale.set(192, 48, 1);
  sprite.raycast = () => {};
  return sprite;
}

/**
 * The scale of hours: a line as high as the forest, a mark per round hour and the instant shown
 * at the top. Built around its own origin, its marks toward +x; `turnScale` places it.
 */
function scaleOf(/** @type {any} */ V, /** @type {{full: number, at: number, span: number}} */ shown) {
  const { full, at, span } = shown, group = new V.THREE.Group(), lines = [0, 0, 0, 0, full, 0];
  const hour = new Date(at - span);
  hour.setMinutes(0, 0, 0);
  const color = getComputedStyle(document.documentElement).getPropertyValue('--muted').trim();
  for (let t = hour.getTime() + 36e5; t < at - 12e5; t += 36e5) {
    const y = full * (1 - (at - t) / span);
    if (y < 0) continue;
    lines.push(0, y, 0, 12, y, 0);
    const mark = textOf(V, fmtHM.format(new Date(t)), '--muted', false);
    mark.position.set(-14, y, 0);
    group.add(mark);
  }
  const top = textOf(V, fmtHM.format(new Date(at)), '--text', true);
  top.position.set(-14, full, 0);
  const geometry = new V.THREE.BufferGeometry();
  geometry.setAttribute('position', new V.THREE.BufferAttribute(new Float32Array(lines), 3));
  const mast = new V.THREE.LineSegments(geometry, new V.THREE.LineBasicMaterial({ color, transparent: true, opacity: 0.8 }));
  mast.raycast = () => {};
  group.add(top, mast);
  return group;
}

/** Each frame: keeps the scale of hours left of the projects, whichever way the view turned. */
export function turnScale(/** @type {any} */ g) {
  const group = g.columnLots?.get('scale')?.objects[0];
  if (!group) return;
  const right = rightOf(g.G.camera()), far = leftReach(g, right) + 90;
  group.position.set(-right.x * far, 0, -right.z * far);
  group.rotation.y = Math.atan2(-right.z, right.x);
}

/** Frees what an object of the scene holds. */
function free(/** @type {any} */ scene, /** @type {any} */ object) {
  scene.remove(object);
  for (const part of object.children?.length ? object.children : [object]) {
    part.geometry?.dispose();
    if (part.isSprite) part.material.map.dispose();   // the glow of the others is shared
    part.material.dispose();
  }
}

/**
 * Redraws the marks, or takes them away. They are kept with the lots of the columns
 * (`graph.columnLots`), which discard them when the rendering leaves the city.
 *
 * @param {any} g @param {any} V @param {any} scene
 * @param {{lights: any[], feet: any[], full: number, at: number, span: number}|null} grown what the stems gave; null: none
 */
export function drawForestMarks(g, V, scene, grown) {
  const made = {
    lights: grown && lightsOf(g, V, grown.lights),
    feet: grown && feetOf(g, V, grown.feet),
    rings: grown && ringsOf(g, V, grown.full),
    scale: grown && scaleOf(V, grown),
  };
  for (const [kind, object] of Object.entries(made)) {
    for (const old of g.columnLots.get(kind)?.objects || []) free(scene, old);
    g.columnLots.delete(kind);
    if (!object) continue;
    object.raycast = () => {};
    scene.add(object);
    g.columnLots.set(kind, { objects: [object] });
  }
}
