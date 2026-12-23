/*
 * Odea v2 — the user's interface, network-forest-marks.js:
 * what ties each tree of the forest to its ground and tells who works: the lights at the top
 * of the stems at work, the glow at the foot of the stems that have no branch, and one ring per
 * project at the height of the instant shown, and the scale of hours left of the projects. None
 * catches the pointer.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { releaseLater } from './network-release.js';
import { paletteScene } from './network-palette.js';
import { forestPoints, hourMarks, leftReach } from './network-forest-lots-pure.js';
import { fmtHM } from '../core/core.js';

/** The two triangles of a square lying on the ground, by their corners. */
const SQUARE = [[-1, -1], [-1, 1], [1, 1], [-1, -1], [1, 1], [1, -1]];
const RING_SIDES = 96;
/** The rings say « now » above each project without reading as ground of their own. */
const RING_OPACITY = { dark: 0.24, light: 0.36 };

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

/** A halo, clear in its middle: it goes around the top of a stem without hiding it. */
function haloTexture(/** @type {any} */ g, /** @type {any} */ V) {
  if (!g.geo.halo) {
    const canvas = document.createElement('canvas');
    canvas.width = canvas.height = 64;
    const ink = /** @type {CanvasRenderingContext2D} */ (canvas.getContext('2d'));
    const fade = ink.createRadialGradient(32, 32, 0, 32, 32, 32);
    fade.addColorStop(0, 'rgba(255,255,255,0.3)');
    fade.addColorStop(0.45, 'rgba(255,255,255,0.8)');
    fade.addColorStop(0.65, 'rgba(255,255,255,0.35)');
    fade.addColorStop(1, 'rgba(255,255,255,0)');
    ink.fillStyle = fade;
    ink.fillRect(0, 0, 64, 64);
    g.geo.halo = new V.THREE.CanvasTexture(canvas);
  }
  return g.geo.halo;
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
  const size = 78 / Math.tan((g.G.camera().fov || 40) * Math.PI / 360);
  return new V.THREE.Points(bufferOf(V, lights.flatMap((l) => [l.x, l.y, l.z]), lights.flatMap((l) => [l.color.r, l.color.g, l.color.b])),
    new V.THREE.PointsMaterial({ size, map: haloTexture(g, V), vertexColors: true, transparent: true, depthWrite: false }));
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
    new V.THREE.LineBasicMaterial({ vertexColors: true, transparent: true,
      opacity: paletteScene().clair ? RING_OPACITY.light : RING_OPACITY.dark, depthWrite: false }));
}

/** Which way is right on the ground, seen from the camera. */
function rightOf(/** @type {any} */ cam) {
  const x = cam.matrixWorld.elements[0], z = cam.matrixWorld.elements[2], long = Math.hypot(x, z) || 1;
  return { x: x / long, z: z / long };
}

/** The points the framing of the forest holds, seen from the camera (`forestPoints`). */
export function framePoints(/** @type {any} */ g, /** @type {any} */ cam, /** @type {number} */ height) {
  return forestPoints(g.g5?.iles || [], rightOf(cam), height);
}

/** The texts already written, by what they show: a step of the bar changes one of them. */
const written = new Map();

/** Frees the texts of the hour scale, once the forest is left. */
export function forgetTexts() {
  for (const map of written.values()) map.dispose();
  written.clear();
}

/** The texture of a text. */
function write(/** @type {any} */ V, /** @type {string} */ text, /** @type {string} */ color, /** @type {boolean} */ strong) {
  const canvas = document.createElement('canvas');
  canvas.width = 192; canvas.height = 48;
  const ink = /** @type {CanvasRenderingContext2D} */ (canvas.getContext('2d'));
  ink.font = `${strong ? '700 38px' : '500 32px'} ${getComputedStyle(document.body).fontFamily}`;
  ink.textAlign = 'right';
  ink.textBaseline = 'middle';
  ink.fillStyle = color;
  ink.fillText(text, 184, 24);
  return new V.THREE.CanvasTexture(canvas);
}

/** A line of text that always faces the camera, its right end at its place. */
function textOf(/** @type {any} */ V, /** @type {string} */ text, /** @type {string} */ token, /** @type {boolean} */ strong) {
  const color = getComputedStyle(document.documentElement).getPropertyValue(token).trim();
  const key = `${text}|${color}|${strong}`;
  let map = written.get(key);
  if (!map) {
    if (written.size > 200) forgetTexts();
    written.set(key, map = write(V, text, color, strong));
  }
  const sprite = new V.THREE.Sprite(new V.THREE.SpriteMaterial({ map, transparent: true, depthWrite: false }));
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
  const color = getComputedStyle(document.documentElement).getPropertyValue('--muted').trim();
  for (const hour of hourMarks(full, at, span)) {
    lines.push(0, hour.y, 0, 12, hour.y, 0);
    const mark = textOf(V, fmtHM.format(new Date(hour.at)), '--muted', false);
    mark.position.set(-14, hour.y, 0);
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
  const right = rightOf(g.G.camera()), far = leftReach(g.g5?.iles || [], right) + 90;
  group.position.set(-right.x * far, 0, -right.z * far);
  group.rotation.y = Math.atan2(-right.z, right.x);
}

/** Takes an object out of the scene and frees what it holds. */
export function free(/** @type {any} */ scene, /** @type {any} */ object) {
  scene.remove(object);
  for (const part of object.children?.length ? object.children : [object]) {
    part.geometry?.dispose();
    releaseLater(part.material);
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
