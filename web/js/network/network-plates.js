/*
 * Odea v2 — the user's interface, network-plates.js:
 * the plates and ground textures of the Network islands layout: a repository plate (name,
 * working pill), the island disc textures, the team quarter plates and the fade of an island.
 * Owner of the plate caches (`graph.quarterPlates` and the plate texture map).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { $ } from '../core/core.js';
import { drawEngraving, drawFramePlate, drawGlass, drawSlice } from './network-style.js';
import { graph } from './network-graph.js';
import { paletteScene } from './network-palette.js';
import { rendered } from './network-renders.js';
import { lightProjectColor } from './network-view-colors-pure.js';

const view = /** @type {import('./network-style-3d.js').SceneGraph} */ (/** @type {unknown} */ (graph));   // see `SceneGraph`

/** @type {{version: number, ink: (token: string) => string}|null} */
let inks = null;

/** The tokens of the page, read once per palette: each reading makes the page work out its styles. */
function pageInks() {
  const { version } = paletteScene();
  if (inks?.version === version) return inks.ink;
  const cs = getComputedStyle(document.documentElement);
  /** @type {Map<string, string>} */ const read = new Map();
  inks = { version, ink: (token) => {
    let v = read.get(token);
    if (v === undefined) read.set(token, v = cs.getPropertyValue(token).trim());
    return v;
  } };
  return inks.ink;
}

/**
 * The plate of a repository: its name in capitals on a low one-line plate, edged in its
 * color; the number working as a green pill (nothing when nobody works).
 * @param {unknown} name @param {string} col @param {number} [deck]
 */
export function plateTexture(name, col, deck) {
  const P = paletteScene();
  const ink = pageInks();
  // the page tokens (background, "working" green); the scene background color as fallback
  const circuit = !!rendered().circuit;
  const background = ink(circuit ? '--view-project-name-bg' : '--bg') || P.fond;
  if (circuit && P.clair) col = lightProjectColor(col) || col;
  const alive = ink('--live') || P.vif;
  const mono = ink('--mono') || 'monospace';
  const px = 144, text = String(name).toUpperCase();   // twice thinner, same proportions
  const c = document.createElement('canvas');
  const g = /** @type {CanvasRenderingContext2D} */ (c.getContext('2d'));   // a canvas made here: its 2D context exists
  g.font = `700 ${px}px ${mono}`;
  const wn = g.measureText(text).width, pad = px * 0.32, pr = px * 0.42;
  const wp = deck ? pr * 2 + px * 0.25 : 0;
  c.width = Math.ceil(wn + pad * 2 + wp); c.height = Math.ceil(px * 1.3);
  const W = c.width, H = c.height;
  if (circuit) {
    const edge = px / 14;
    g.beginPath(); g.roundRect(edge, edge, W - 2 * edge, H - 2 * edge, px * 0.3);
    g.fillStyle = background; g.fill();
    g.lineWidth = edge * 1.6; g.strokeStyle = col; g.stroke();
  } else drawFramePlate(g, W, H, px, col, background, P.clair);
  g.font = `700 ${px}px ${mono}`; g.fillStyle = col; g.textAlign = 'left'; g.textBaseline = 'middle';
  g.fillText(text, pad, H / 2 + px * 0.04);
  if (deck) {
    const cx = pad + wn + px * 0.25 + pr, cy = H / 2;
    g.beginPath(); g.arc(cx, cy, pr, 0, Math.PI * 2);
    if (P.editorial) {
      g.fillStyle = ink('--panel-2') || background;
      g.fill();
      g.lineWidth = Math.max(4, px * 0.08);
      g.strokeStyle = ink('--line') || P.gris;
      g.stroke();
      g.font = `700 ${px * 0.62}px ${ink('--sans') || 'sans-serif'}`;
      g.fillStyle = ink('--text') || P.vif; g.textAlign = 'center';
      g.fillText(String(deck), cx, cy + px * 0.04);
    } else {
      g.fillStyle = alive; g.fill();
      g.font = `800 ${px * 0.62}px ${ink('--sans') || 'sans-serif'}`;
      g.fillStyle = background; g.textAlign = 'center';
      g.fillText(String(deck), cx, cy + px * 0.04);
    }
  }
  const t = new view.V.THREE.CanvasTexture(c);
  t.colorSpace = view.V.THREE.SRGBColorSpace; t.anisotropy = 8;
  return { t, W, H, px };
}

/**
 * performance: island textures (512 px engraving, 256 px glass, glow, slice) are identical
 * in white from one island to another (the material tints them): kept once in `graph.icones`
 * instead of allocating a 2048×2048 canvas (16 MB VRAM) per repository!
 * @param {string} what `tranche`, `lueur`, `verre`, else the engraving
 */
export function islandTexture(what) {
  if (!view.icones) view.icones = new Map();
  const key = `ile:${what}`;
  if (view.icones.has(key)) return view.icones.get(key);
  const c = document.createElement('canvas');
  const context = () => /** @type {CanvasRenderingContext2D} */ (c.getContext('2d'));   // a canvas made here: it exists
  if (what === 'tranche') { c.width = 4; c.height = 128; drawSlice(context(), 4, 128); }
  else if (what === 'lueur') {
    c.width = c.height = 128;
    const g = context(), d = g.createRadialGradient(64, 64, 0, 64, 64, 64);
    d.addColorStop(0, 'rgba(255,255,255,1)'); d.addColorStop(0.35, 'rgba(255,255,255,0.35)'); d.addColorStop(1, 'rgba(255,255,255,0)');
    g.fillStyle = d; g.fillRect(0, 0, 128, 128);
  } else {
    const S = what === 'verre' ? 256 : 512;
    c.width = c.height = S;
    (what === 'verre' ? drawGlass : drawEngraving)(context(), S);
  }
  const t = new view.V.THREE.CanvasTexture(c);
  t.colorSpace = view.V.THREE.SRGBColorSpace; t.anisotropy = 4;
  t.userData = { partage: true };
  view.icones.set(key, t);
  return t;
}

/**
 * A pale (emptied) island: every material at its share of its own opacity.
 * @param {Iterable<[{opacity: number}, number]>} opacities @param {number} [fade]
 */
export function fadeIsland(opacities, fade = 1) {
  for (const [material, opacity] of opacities) material.opacity = opacity * fade;
}

/**
 * The plate of a team quarter, kept: the circles are redrawn at each step of a glide.
 * @param {string} name @param {string} col
 */
export function quarterPlate(name, col) {
  const key = [name, col, paletteScene().version].join('|');
  if (!view.quarterPlates) view.quarterPlates = new Map();
  let kept = view.quarterPlates.get(key);
  if (!kept) {
    const plate = plateTexture(name, col, 0);
    plate.t.userData = { partage: true };
    view.quarterPlates.set(key, plate);
    kept = plate;
  }
  return kept;
}
