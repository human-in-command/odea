
import { graph } from './network-graph.ts';
import { paletteScene } from './network-palette.ts';
import { resolveEditorialMetalConfig } from './network-palette-pure.ts';

import type { SceneGraph } from './network-style-3d.ts';

interface MetalRenderer {
  toneMapping?: unknown;
  toneMappingExposure?: unknown;
}
interface MetalScene {
  environment?: unknown;
  add(o: unknown): void;
  remove(o: unknown): void;
}
export interface MetalG {
  scene?(): MetalScene;
  renderer?(): MetalRenderer;
}
interface MetalThree {
  CanvasTexture: new (c: HTMLCanvasElement) => { mapping: unknown; colorSpace: unknown; dispose(): void };
  EquirectangularReflectionMapping: unknown;
  SRGBColorSpace: unknown;
  PMREMGenerator: new (r: MetalRenderer) => {
    compileEquirectangularShader?: () => void;
    fromEquirectangular(t: unknown): { texture: unknown; dispose(): void };
    dispose(): void;
  };
  ACESFilmicToneMapping?: unknown;
  NoToneMapping?: unknown;
  Group: new () => { name: string; add(...args: unknown[]): void };
  DirectionalLight: new (c: string, i: number) => { position: { set(x: number, y: number, z: number): void } };
  HemisphereLight: new (s: string, g: string, i: number) => unknown;
  Color: new (c: unknown) => { clone(): { multiplyScalar(s: number): unknown } };
  MeshStandardMaterial: new (o: Record<string, unknown>) => unknown;
}
export interface MetalV {
  THREE: MetalThree;
}

const view = graph as unknown as SceneGraph;

let cachedMetalCfg: ReturnType<typeof resolveEditorialMetalConfig> | null = null;

export function forgetMetalConfig() { cachedMetalCfg = null; }

export function editorialMetalConfig() {
  const P = paletteScene();
  if (cachedMetalCfg && cachedMetalCfg.version === P.version) return cachedMetalCfg;
  let cs: CSSStyleDeclaration | null = null;
  try { cs = getComputedStyle(document.documentElement); } catch (e) {}
  cachedMetalCfg = resolveEditorialMetalConfig(
    (name: string) => (cs ? cs.getPropertyValue(name).trim() : ''),
    { version: P.version, clair: !!P.clair },
  );
  return cachedMetalCfg;
}

function buildEditorialEnvMap(G: MetalG, V: MetalV, isLight: boolean) {
  const W = 512, H = 256;
  const c = document.createElement('canvas');
  c.width = W; c.height = H;
  const g = c.getContext('2d') as CanvasRenderingContext2D;

  const bg = g.createLinearGradient(0, 0, 0, H);
  if (isLight) {
    bg.addColorStop(0.0, 'rgb(232,228,220)');
    bg.addColorStop(0.46, 'rgb(196,192,184)');
    bg.addColorStop(0.54, 'rgb(112,108,102)');
    bg.addColorStop(1.0, 'rgb(156,152,144)');
  } else {
    bg.addColorStop(0.0, 'rgb(14,16,24)');
    bg.addColorStop(0.46, 'rgb(24,27,36)');
    bg.addColorStop(0.54, 'rgb(12,14,20)');
    bg.addColorStop(1.0, 'rgb(8,9,13)');
  }
  g.fillStyle = bg;
  g.fillRect(0, 0, W, H);

  const softbox = (cx: number, cy: number, rx: number, ry: number, inner: string, mid: string) => {
    g.save();
    g.translate(cx * W, cy * H);
    g.scale(rx * W, ry * H);
    const rad = g.createRadialGradient(0, 0, 0, 0, 0, 1);
    rad.addColorStop(0, inner);
    rad.addColorStop(0.42, mid);
    rad.addColorStop(1, 'rgba(0,0,0,0)');
    g.fillStyle = rad;
    g.beginPath();
    g.arc(0, 0, 1, 0, Math.PI * 2);
    g.fill();
    g.restore();
  };

  if (isLight) {
    // Dark contrast ribs keep bronze gold and silver metallic bands crisp on light ground.
    softbox(0.28, 0.44, 0.16, 0.24, 'rgba(26,28,34,0.72)', 'rgba(42,44,52,0.34)');
    softbox(0.76, 0.48, 0.15, 0.22, 'rgba(28,30,36,0.68)', 'rgba(46,48,56,0.30)');
    softbox(0.18, 0.22, 0.18, 0.14, 'rgba(255,253,246,1.0)', 'rgba(255,244,218,0.62)');
    softbox(0.64, 0.24, 0.16, 0.13, 'rgba(248,252,255,0.96)', 'rgba(220,230,246,0.52)');
    softbox(0.48, 0.08, 0.42, 0.08, 'rgba(255,252,244,0.88)', 'rgba(245,240,228,0.40)');
  } else {
    softbox(0.20, 0.24, 0.19, 0.15, 'rgba(255,246,220,1.0)', 'rgba(244,208,136,0.55)');
    softbox(0.42, 0.36, 0.11, 0.06, 'rgba(255,240,204,0.85)', 'rgba(228,188,116,0.32)');
    softbox(0.72, 0.26, 0.17, 0.14, 'rgba(236,244,255,0.98)', 'rgba(176,196,228,0.45)');
    softbox(0.50, 0.09, 0.44, 0.08, 'rgba(255,250,238,0.80)', 'rgba(220,226,240,0.30)');
    softbox(0.12, 0.50, 0.22, 0.05, 'rgba(232,202,148,0.42)', 'rgba(180,152,104,0.16)');
    softbox(0.84, 0.50, 0.20, 0.05, 'rgba(196,212,236,0.38)', 'rgba(140,160,192,0.14)');
  }

  const tex = new V.THREE.CanvasTexture(c);
  tex.mapping = V.THREE.EquirectangularReflectionMapping;
  tex.colorSpace = V.THREE.SRGBColorSpace;
  const pmrem = new V.THREE.PMREMGenerator(G.renderer!());
  if (typeof pmrem.compileEquirectangularShader === 'function') pmrem.compileEquirectangularShader();
  const rt = pmrem.fromEquirectangular(tex);
  tex.dispose();
  pmrem.dispose();
  return rt;
}

export function disposeEditorialPbr(G: MetalG) {
  const pbr = view.pbr as { isLight: boolean; envRT: { texture: unknown; dispose(): void }; lights: unknown; prevToneMapping: unknown; prevExposure: unknown } | null | undefined;
  if (!pbr) return;
  const scene = G && G.scene ? G.scene() : null;
  if (scene) {
    if (scene.environment === (pbr.envRT && pbr.envRT.texture)) scene.environment = null;
    if (pbr.lights) scene.remove(pbr.lights);
  }
  if (pbr.envRT) pbr.envRT.dispose();
  try {
    const renderer = G && G.renderer ? G.renderer() : null;
    if (renderer && pbr.prevToneMapping !== undefined) {
      renderer.toneMapping = pbr.prevToneMapping;
      renderer.toneMappingExposure = pbr.prevExposure;
    }
  } catch (e) {}
  view.pbr = null;
}

export function syncEditorialPbr(G: MetalG, V: MetalV, forcePbr = false) {
  if (!G || !V || !V.THREE) return;
  const P = paletteScene();
  if (!P.editorial && !forcePbr) {
    disposeEditorialPbr(G);
    return;
  }
  const isLight = !!P.clair;
  const scene = G.scene!();
  const inks = P.finish.lights;
  const tone = Object.values(inks).join();
  const kept = view.pbr as { isLight: boolean; tone?: string } | null | undefined;
  if (kept && kept.isLight === isLight && kept.tone === tone) {
    if ((view.pbr as { envRT?: { texture: unknown } }).envRT) scene.environment = (view.pbr as { envRT: { texture: unknown } }).envRT.texture;
    return;
  }
  const prevToneMapping = view.pbr ? view.pbr.prevToneMapping : undefined;
  const prevExposure = view.pbr ? view.pbr.prevExposure : undefined;
  disposeEditorialPbr(G);

  const renderer = G.renderer!();
  const savedTone = prevToneMapping !== undefined ? prevToneMapping : renderer.toneMapping;
  const savedExp = prevExposure !== undefined ? prevExposure : renderer.toneMappingExposure;
  if (!isLight && V.THREE.ACESFilmicToneMapping !== undefined) {
    renderer.toneMapping = V.THREE.ACESFilmicToneMapping;
    renderer.toneMappingExposure = 1.08;
  } else if (V.THREE.NoToneMapping !== undefined) {
    renderer.toneMapping = V.THREE.NoToneMapping;
    renderer.toneMappingExposure = 1.0;
  }

  const envRT = buildEditorialEnvMap(G, V, isLight);
  scene.environment = envRT.texture;

  const lights = new V.THREE.Group();
  lights.name = 'editorial-pbr-lights';
  const warmKey = new V.THREE.DirectionalLight(inks.key, isLight ? 2.1 : 2.8);
  warmKey.position.set(180, 260, 220);
  const coolRim = new V.THREE.DirectionalLight(inks.rim, isLight ? 1.4 : 1.9);
  coolRim.position.set(-220, 150, -180);
  const hemi = new V.THREE.HemisphereLight(
    inks.sky,
    inks.floor,
    isLight ? 0.9 : 0.65,
  );
  lights.add(warmKey, coolRim, hemi);
  scene.add(lights);

  view.pbr = { isLight, tone, envRT, lights, prevToneMapping: savedTone, prevExposure: savedExp };
}

export function editorialGoldMat(V: MetalV, opts: { color?: unknown } & Record<string, unknown> = {}) {
  const cfg = editorialMetalConfig();
  const base = new V.THREE.Color(opts.color !== undefined ? opts.color : cfg.goldColor);
  const emissive = base.clone().multiplyScalar(cfg.light ? 0.14 : 0.18);
  return new V.THREE.MeshStandardMaterial({
    color: base,
    metalness: 0.92,
    roughness: cfg.goldRoughness,
    envMapIntensity: cfg.envIntensity,
    emissive,
    emissiveIntensity: 1,
    transparent: true,
    ...opts,
  });
}

export function editorialSilverMat(V: MetalV, opts: { color?: unknown } & Record<string, unknown> = {}) {
  const cfg = editorialMetalConfig();
  const base = new V.THREE.Color(opts.color !== undefined ? opts.color : cfg.silverColor);
  const emissive = base.clone().multiplyScalar(cfg.light ? 0.12 : 0.16);
  return new V.THREE.MeshStandardMaterial({
    color: base,
    metalness: 0.88,
    roughness: cfg.silverRoughness,
    envMapIntensity: cfg.envIntensity,
    emissive,
    emissiveIntensity: 1,
    transparent: true,
    ...opts,
  });
}
