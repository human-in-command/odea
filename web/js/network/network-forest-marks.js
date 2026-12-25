
import { releaseLater } from './network-release.js';
import { paletteScene } from './network-palette.js';
import { forestPoints, groveLights, hourMarks, leftReach } from './network-forest-lots-pure.js';
import { fmtHM } from '../core/core.js';

const SQUARE = [[-1, -1], [-1, 1], [1, 1], [-1, -1], [1, 1], [1, -1]];
const GROVE_SPREAD = 1.15;
const SCALE_GAP = 280;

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

// Clear center leaves stem top visible inside the halo.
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

function bufferOf(/** @type {any} */ V, /** @type {number[]} */ positions, /** @type {number[]} */ colors, size = 3) {
  const buffer = new V.THREE.BufferGeometry();
  buffer.setAttribute('position', new V.THREE.BufferAttribute(new Float32Array(positions), 3));
  buffer.setAttribute('color', new V.THREE.BufferAttribute(new Float32Array(colors), size));
  return buffer;
}

function lightsOf(/** @type {any} */ g, /** @type {any} */ V, /** @type {any[]} */ lights) {
  if (!lights.length) return null;
  // Compensate for perspective-invariant PointsMaterial size using camera FOV.
  const size = 78 / Math.tan((g.G.camera().fov || 40) * Math.PI / 360);
  return new V.THREE.Points(bufferOf(V, lights.flatMap((l) => [l.x, l.y, l.z]), lights.flatMap((l) => [l.color.r, l.color.g, l.color.b])),
    new V.THREE.PointsMaterial({ size, map: haloTexture(g, V), vertexColors: true, transparent: true, depthWrite: false }));
}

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

function groveOf(/** @type {any} */ g, /** @type {any} */ V, /** @type {Set<string>} */ alive) {
  return feetOf(g, V, groveLights(g.g5?.islands || [], alive).map((l) => ({ x: l.x, z: l.z, size: l.r * GROVE_SPREAD,
    strength: l.strength, color: new V.THREE.Color(g.repoTints?.get(l.repo) || paletteScene().gris) })));
}

function rightOf(/** @type {any} */ cam) {
  const x = cam.matrixWorld.elements[0], z = cam.matrixWorld.elements[2], long = Math.hypot(x, z) || 1;
  return { x: x / long, z: z / long };
}

export function framePoints(/** @type {any} */ g, /** @type {any} */ cam, /** @type {number} */ height) {
  return forestPoints(g.g5?.islands || [], rightOf(cam), height);
}

const written = new Map();

export function forgetTexts() {
  for (const map of written.values()) map.dispose();
  written.clear();
}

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

export function turnScale(/** @type {any} */ g) {
  const group = g.columnLots?.get('scale')?.objects[0];
  if (!group) return;
  const right = rightOf(g.G.camera()), far = leftReach(g.g5?.islands || [], right) + SCALE_GAP;
  group.position.set(-right.x * far, 0, -right.z * far);
  group.rotation.y = Math.atan2(-right.z, right.x);
}

export function free(/** @type {any} */ scene, /** @type {any} */ object) {
  scene.remove(object);
  for (const part of object.children?.length ? object.children : [object]) {
    part.geometry?.dispose();
    releaseLater(part.material);
  }
}

/**
 * @param {any} g @param {any} V @param {any} scene
 * @param {{lights: any[], feet: any[], alive: Set<string>, full: number, at: number, span: number}|null} grown
 */
export function drawForestMarks(g, V, scene, grown) {
  const made = {
    lights: grown && lightsOf(g, V, grown.lights),
    feet: grown && feetOf(g, V, grown.feet),
    groves: grown && groveOf(g, V, grown.alive),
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
