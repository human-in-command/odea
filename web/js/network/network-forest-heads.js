// @ts-check

import { icosaSign } from './network-icons.js';
import { signRadius } from './network-forest-look-pure.js';

const SIZE = 128;
const RESTING_OPACITY = 0.55;

/** @type {Map<string, any>} */
const textures = new Map();

/**
 * @param {any} THREE
 * @param {string} tool the tool of the session, whose sign it draws
 * @param {string} ring the colour of the project, round the disc
 * @param {string} fill the colour of the disc
 * @param {string} sign the colour of the sign
 * @returns {any} the texture of a head, made once per look
 */
function headTexture(THREE, tool, ring, fill, sign) {
  const key = [tool, ring, fill, sign].join('|');
  const known = textures.get(key);
  if (known) return known;
  const canvas = document.createElement('canvas');
  canvas.width = canvas.height = SIZE;
  const g = /** @type {CanvasRenderingContext2D} */ (canvas.getContext('2d'));
  g.beginPath();
  g.arc(SIZE / 2, SIZE / 2, SIZE / 2 - 6, 0, Math.PI * 2);
  g.fillStyle = fill;
  g.fill();
  g.lineWidth = 10;
  g.strokeStyle = ring;
  g.stroke();
  g.fillStyle = sign;
  g.strokeStyle = sign;
  icosaSign(g, tool, SIZE / 2);
  const texture = new THREE.CanvasTexture(canvas);
  textures.set(key, texture);
  return texture;
}

/**
 * @param {any} THREE
 * @param {any} group
 * @param {{ items: { x: number, z: number, tool: string, ring: string, working: boolean }[], y: number,
 *   fill: string, sign: string }} input
 */
export function drawHeads(THREE, group, input) {
  while (group.children.length) {
    const child = group.children[0];
    child.material?.dispose();
    group.remove(child);
  }
  for (const item of input.items) {
    const material = new THREE.SpriteMaterial({
      map: headTexture(THREE, item.tool, item.ring, input.fill, input.sign),
      transparent: true,
      depthWrite: false,
      depthTest: false,
      opacity: item.working ? 1 : RESTING_OPACITY,
    });
    const sprite = new THREE.Sprite(material);
    sprite.position.set(item.x, input.y + 2, item.z);
    sprite.userData.working = item.working;
    group.add(sprite);
  }
}

/**
 * @param {any} THREE
 * @param {any} group
 * @param {any} camera the camera of the scene
 * @param {number} height the height of the canvas, in pixels
 */
export function sizeHeads(THREE, group, camera, height) {
  const tan = Math.tan((camera.fov * Math.PI) / 360);
  for (const sprite of group.children) {
    const distance = Math.max(1, camera.position.distanceTo(sprite.position));
    const pxPerUnit = height / (2 * tan * distance);
    const size = (2 * signRadius(!!sprite.userData.working, pxPerUnit)) / pxPerUnit;
    sprite.scale.set(size, size, 1);
  }
}

/**
 * @param {any} group
 */
export function clearHeads(group) {
  while (group.children.length) {
    group.children[0].material?.dispose();
    group.remove(group.children[0]);
  }
}
