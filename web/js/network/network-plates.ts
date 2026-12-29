
import { $ } from '../core/core.ts';
import { drawEngraving, drawFramePlate, drawGlass, drawSlice } from './network-style.ts';
import { graph } from './network-graph.ts';
import { paletteScene } from './network-palette.ts';
import { rendered } from './network-renders.ts';
import { plateLayout } from './network-plate-layout-pure.ts';
import { lightProjectColor } from './network-view-colors-pure.ts';
import type { SceneGraph } from './network-style-3d.ts';

interface PlatesGraph {
  V: {
    THREE: {
      CanvasTexture: new (c: HTMLCanvasElement) => { colorSpace: unknown; anisotropy: number; userData?: Record<string, unknown> };
      SRGBColorSpace: unknown;
    };
  };
  icones?: Map<string, unknown>;
  quarterPlates?: Map<string, { t: { userData?: Record<string, unknown> }; W: number; H: number; px: number }>;
}

const view = graph as unknown as PlatesGraph;

let inks: { version: number; ink: (token: string) => string } | null = null;

// Cache computed style lookups per palette version to avoid repeated layout thrashing.
function pageInks() {
  const { version } = paletteScene();
  if (inks?.version === version) return inks.ink;
  const cs = getComputedStyle(document.documentElement);
  const read: Map<string, string> = new Map();
  inks = { version, ink: (token) => {
    let v = read.get(token);
    if (v === undefined) read.set(token, v = cs.getPropertyValue(token).trim());
    return v;
  } };
  return inks.ink;
}

export function plateTexture(name: unknown, col: string, deck?: number) {
  const P = paletteScene();
  const ink = pageInks();
  const circuit = !!rendered().circuit;
  const background = ink(circuit ? '--view-project-name-bg' : '--bg') || P.fond;
  if (circuit && P.clair) col = lightProjectColor(col) || col;
  const alive = ink('--live') || P.vif;
  const mono = ink('--mono') || 'monospace';
  const px = 144, text = String(name).toUpperCase();
  const c = document.createElement('canvas');
  const g = c.getContext('2d') as CanvasRenderingContext2D;
  g.font = `700 ${px}px ${mono}`;
  const wn = g.measureText(text).width, pad = px * 0.32, pr = px * 0.42;
  const wp = deck ? pr * 2 + px * 0.25 : 0;
  const { H, baseline, badgeY } = plateLayout(px, g.measureText(text).actualBoundingBoxAscent, g.measureText('H').actualBoundingBoxAscent);
  c.width = Math.ceil(wn + pad * 2 + wp); c.height = H;
  const W = c.width;
  if (circuit) {
    const edge = px / 14;
    g.beginPath(); g.roundRect(edge, edge, W - 2 * edge, H - 2 * edge, px * 0.3);
    g.fillStyle = background; g.fill();
    g.lineWidth = edge * 1.6; g.strokeStyle = col; g.stroke();
  } else drawFramePlate(g, W, H, px, col, background, P.clair);
  g.font = `700 ${px}px ${mono}`; g.fillStyle = col; g.textAlign = 'left'; g.textBaseline = 'middle';
  g.fillText(text, pad, baseline);
  if (deck) {
    const cx = pad + wn + px * 0.25 + pr, cy = badgeY;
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

// Share white base textures in graph.icones across islands to avoid 16 MB VRAM per repository.
export function islandTexture(what: string) {
  if (!view.icones) view.icones = new Map();
  const key = `ile:${what}`;
  if (view.icones.has(key)) return view.icones.get(key);
  const c = document.createElement('canvas');
  const context = () => c.getContext('2d') as CanvasRenderingContext2D;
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

export function fadeIsland(opacities: Iterable<[{ opacity: number }, number]>, fade = 1) {
  for (const [material, opacity] of opacities) material.opacity = opacity * fade;
}

// Cache quarter plates because perimeter circles rebuild on every glide step.
export function quarterPlate(name: string, col: string) {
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
