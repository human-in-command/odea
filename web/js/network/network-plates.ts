
import { graph } from './network-graph.ts';
import { paletteScene } from './network-palette.ts';
import { plateLayout } from './network-plate-layout-pure.ts';
import { lightProjectColor } from './network-view-colors-pure.ts';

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

function tracePlate(g: CanvasRenderingContext2D, shape: string, edge: number, W: number, H: number, px: number) {
  const right = W - edge, bottom = H - edge, bite = (bottom - edge) * 0.34;
  g.beginPath();
  if (shape === 'cut') {
    for (const [x, y] of [[edge + bite, edge], [right - bite, edge], [right, edge + bite], [right, bottom - bite], [right - bite, bottom], [edge + bite, bottom], [edge, bottom - bite], [edge, edge + bite]]) g.lineTo(x, y);
    g.closePath();
  } else if (shape === 'notch') {
    for (const [x, y] of [[edge, edge], [right - bite * 1.5, edge], [right, edge + bite * 1.5], [right, bottom], [edge, bottom]]) g.lineTo(x, y);
    g.closePath();
  } else {
    const corner = shape === 'pill' ? (bottom - edge) / 2 : shape === 'square' ? 0 : px * 0.3;
    g.roundRect(edge, edge, right - edge, bottom - edge, corner);
  }
}

export function plateTexture(name: unknown, col: string, deck?: number) {
  const P = paletteScene();
  const ink = pageInks();
  const background = ink('--view-project-name-bg') || P.fond;
  if (P.clair) col = lightProjectColor(col) || col;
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
  const edge = px / 14;
  tracePlate(g, P.finish.plateShape, edge, W, H, px);
  g.fillStyle = background; g.fill();
  g.lineWidth = edge * 1.6 * P.finish.plateLine; g.strokeStyle = col; g.stroke();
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
