
import { dither, keepsGrain } from './network-grain-pure.ts';
import { DA, drawBurst, drawCrystal, drawDisk, drawFut, drawHead, drawRing, drawRingHuman, drawSky } from './network-style.ts';
import { graph } from './network-graph.ts';
import { LIGHT } from './network-pure.ts';
import { iconShape, iconSign } from './network-icons.ts';
import { paletteScene } from './network-palette.ts';

interface TexObj {
  colorSpace: unknown;
  anisotropy: number;
  dispose(): void;
}
interface TexturesGraph {
  host?: HTMLElement | null;
  fond?: TexObj;
  icones?: Map<string, TexObj>;
  anneauH?: Map<string, GeoClone>;
  geo: { ring: { clone(): GeoClone } };
  V: {
    THREE: {
      CanvasTexture: new (c: HTMLCanvasElement) => TexObj;
      SRGBColorSpace: unknown;
      Color: new (c?: string) => { r: number; g: number; b: number; copy(c: unknown): { lerp(c: unknown, t: number): { r: number; g: number; b: number } } };
      BufferAttribute: new (arr: Float32Array, size: number) => unknown;
    };
  };
}
interface GeoClone {
  attributes: { position: { count: number; getX(i: number): number; getY(i: number): number } };
  setAttribute(name: string, attr: unknown): void;
  dispose(): void;
}

const view = graph as unknown as TexturesGraph;

type IconPainter = (g: CanvasRenderingContext2D, m: number) => void;
type StripPainter = (g: CanvasRenderingContext2D, W: number, H: number) => void;

function sheet(W: number, H: number, options?: CanvasRenderingContext2DSettings): [HTMLCanvasElement, CanvasRenderingContext2D] {
  const c = document.createElement('canvas');
  c.width = W; c.height = H;
  return [c, c.getContext('2d', options) as CanvasRenderingContext2D];
}

let keptGrain: { version: number; height: number; canvas: HTMLCanvasElement } | null = null;

function grainedGround(P: ReturnType<typeof paletteScene>, W: number, H: number): HTMLCanvasElement {
  if (keptGrain && keepsGrain(keptGrain, P.version, H)) return keptGrain.canvas;
  const [c, g] = sheet(W, H, { willReadFrequently: true });
  g.fillStyle = P.fond; g.fillRect(0, 0, W, H);
  const task = (cx: number, cy: number, rx: number, ry: number, col: string) => {
    g.save(); g.translate(cx * W, cy * H); g.scale(rx * W, ry * H);
    const d = g.createRadialGradient(0, 0, 0, 0, 0, 1);
    d.addColorStop(0, col); d.addColorStop(1, 'rgba(0,0,0,0)');
    g.fillStyle = d; g.beginPath(); g.arc(0, 0, 1, 0, Math.PI * 2); g.fill(); g.restore();
  };
  task(0.18, 0.05, 0.62, 0.62, P.aurore[0]);
  task(0.90, 0.18, 0.50, 0.55, P.aurore[1]);
  task(0.50, 1.10, 0.75, 0.62, P.aurore[2]);
  const img = g.getImageData(0, 0, W, H);
  dither(img.data, Math.random() * 0x7fffffff);
  g.putImageData(img, 0, 0);
  keptGrain = { version: P.version, height: H, canvas: c };
  return c;
}

export function backgroundTexture(V: TexturesGraph['V']) {
  const P = paletteScene();
  const host = view.host;
  const W = 1600;
  const H = Math.max(160, Math.round(W * ((host && host.clientHeight) || 500) / ((host && host.clientWidth) || 800)));
  const [c, g] = sheet(W, H);
  // Nearest neighbour: smoothing would average the grain away.
  g.imageSmoothingEnabled = false;
  g.drawImage(grainedGround(P, W, H), 0, 0, W, H);
  if (!P.clair) drawSky(g, W, H, P.electron.tete);
  const t = new V.THREE.CanvasTexture(c);
  t.colorSpace = V.THREE.SRGBColorSpace;
  if (view.fond) view.fond.dispose();
  view.fond = t;
  return t;
}

export function gradientRing(V: TexturesGraph['V'], Hc?: { de: string; a: string }) {
  const P = paletteScene();
  Hc = Hc || P.humain;
  const key = `${P.version}|${Hc === P.invite ? 'i' : Hc === P.inviteClos ? 'c' : 'h'}`;
  if (!view.anneauH) view.anneauH = new Map();
  if (view.anneauH.has(key)) return view.anneauH.get(key);
  const geo = view.geo.ring.clone();
  const pos = geo.attributes.position;
  const a = new V.THREE.Color(Hc.de), b = new V.THREE.Color(Hc.a);
  const col = new Float32Array(pos.count * 3);
  const c = new V.THREE.Color();
  for (let i = 0; i < pos.count; i++) {
    const t = 0.5 + 0.5 * Math.cos(Math.atan2(pos.getY(i), pos.getX(i)));
    c.copy(a).lerp(b, t);
    col[i * 3] = c.r; col[i * 3 + 1] = c.g; col[i * 3 + 2] = c.b;
  }
  geo.setAttribute('color', new V.THREE.BufferAttribute(col, 3));
  for (const [k, g] of view.anneauH) if (!k.startsWith(`${P.version}|`)) { g.dispose(); view.anneauH.delete(k); }
  view.anneauH.set(key, geo);
  return geo;
}

const ICON_PX = 128;

// Render at DA.px for ICON_PX units so shapes stay crisp when zoomed in.
function iconCanvas(): [HTMLCanvasElement, CanvasRenderingContext2D] {
  const px = DA.px;
  const c = document.createElement('canvas');
  c.width = c.height = px;
  const g = c.getContext('2d') as CanvasRenderingContext2D;
  g.scale(px / ICON_PX, px / ICON_PX);
  return [c, g];
}

function texture(c: HTMLCanvasElement): TexObj {
  const t = new view.V.THREE.CanvasTexture(c);
  t.colorSpace = view.V.THREE.SRGBColorSpace;
  t.anisotropy = 8;
  return t;
}

export function icon(key: string, drawing: IconPainter): TexObj {
  if (!view.icones) view.icones = new Map();
  if (view.icones.has(key)) return view.icones.get(key) as TexObj;
  const [c, g] = iconCanvas();
  drawing(g, ICON_PX / 2);
  const t = texture(c);
  view.icones.set(key, t);
  return t;
}

export function iconTexture(tool: string): TexObj {
  if (!view.icones) view.icones = new Map();
  if (view.icones.has(tool)) return view.icones.get(tool) as TexObj;
  const [c, g] = iconCanvas();
  const m = ICON_PX / 2;
  g.fillStyle = '#ffffff';
  g.beginPath();
  iconShape(g, tool, m);
  g.closePath();
  g.fill();
  g.globalCompositeOperation = 'destination-out';
  g.strokeStyle = '#000'; g.fillStyle = '#000'; g.lineCap = 'round'; g.lineJoin = 'round';
  iconSign(g, tool, m);
  const t = texture(c);
  view.icones.set(tool, t);
  return t;
}

export function diskTexture() {
  return icon('disque', (g, m) => drawDisk(g, m));
}

export function textureIcosa() {
  return icon('icosa', (g, m) => drawHead(g, m));
}

export function burstTexture(tool: string) {
  return icon(`eclat:${tool}`, (g, m) => drawBurst(g, tool, m));
}

export function textureFut() { return stripTexture('fut', 4, 256, drawFut); }

export function stripTexture(key: string, W: number, H: number, drawing: StripPainter): TexObj {
  if (!view.icones) view.icones = new Map();
  if (view.icones.has(key)) return view.icones.get(key) as TexObj;
  const c = document.createElement('canvas');
  c.width = W; c.height = H;
  drawing(c.getContext('2d') as CanvasRenderingContext2D, W, H);
  const t = texture(c);
  view.icones.set(key, t);
  return t;
}

export function crystalTexture() {
  return icon('cristal', (g, m) => drawCrystal(g, m));
}

export function humanRingTexture() {
  return icon('humain-anneau', (g, m) => drawRingHuman(g, m));
}

export function ringTexture(arc?: boolean | string) {
  const key = arc === 'points' ? 'anneau-points' : arc ? 'anneau-arc' : 'anneau';
  return icon(key, (g, m) => drawRing(g, m, arc));
}

let gleam: TexObj | null = null;
export function forgetGleam() {
  if (gleam) gleam.dispose();
  gleam = null;
}

export function gleamTexture(): TexObj {
  if (gleam) return gleam;
  const c = document.createElement('canvas');
  c.width = c.height = 128;
  const g = c.getContext('2d') as CanvasRenderingContext2D;
  const d = g.createRadialGradient(64, 64, 0, 64, 64, 64);
  d.addColorStop(0, 'rgba(255,255,255,1)');
  d.addColorStop(LIGHT.haloCoeur, 'rgba(255,255,255,0.45)');
  d.addColorStop(1, 'rgba(255,255,255,0)');
  g.fillStyle = d; g.fillRect(0, 0, 128, 128);
  gleam = new view.V.THREE.CanvasTexture(c);
  return gleam;
}
