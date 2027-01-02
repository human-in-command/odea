import { CIRCUIT_LEVELS, circuitTowers, glows, moveCircuitTowers, moveGlows } from './network-circuit-towers.ts';
import type { GlowMesh } from './network-circuit-towers.ts';
import { lightSessionColor } from './network-view-colors-pure.ts';
import { CIRCUIT_GOLD_HOT, towerPaper } from './network-palette-pure.ts';
import { DARK_SCENE_BACKGROUNDS, SLOT_COLORS_LIGHT, rankedShade } from '../core/tints-pure.ts';
import { liveCircuit } from './network-circuit-life.ts';
import { repoG5 } from './network-g5-facts.ts';
import { NO_REPOSITORY } from './network-g5-measures-pure.ts';
import { REDUCED, paletteScene } from './network-palette.ts';
import { releaseLater } from './network-release.ts';
import { graph } from './network-graph.ts';
import { replaySlice } from './network-pure.ts';
import { replayCut } from './network-timeline.ts';
import { readCurves } from './network-curves.ts';
import { filteredWindow } from './network-view-state.ts';
import type { SceneColor, SceneNode, SceneObject3D, SceneVendor3D } from '../../../tests/front/types/network-scene.ts';

interface MeshLike {
  visible: boolean;
  position: { y: number };
  scale: { x: number; y: number };
  material: {
    visible: boolean;
    userData: Record<string, unknown>;
    color: SceneColor;
    opacity: number;
  };
}
interface VizLike {
  veiled?: boolean;
  dim?: boolean;
  grp: { visible: boolean };
  n: SceneNode;
  colonne?: MeshLike;
  aretes?: MeshLike;
}
interface ShaftCopy {
  x: number; y: number; z: number; w: number; h: number;
  color: SceneColor; opacity: number;
}
interface Lot {
  sig: string;
  objects: Array<SceneObject3D & {
    children?: SceneObject3D[];
    geometry: { dispose(): void };
  }>;
}
interface BatchesGraph {
  V: SceneVendor3D;
  G: { scene(): { add(o: unknown): void; remove(o: unknown): void } } | null;
  aviz: Map<string, VizLike>;
  hviz: Map<string, VizLike>;
  columnLots?: Map<string, Lot>;
  columnLotsOwner?: unknown;
  repoTints?: Map<string, string>;
  circuitLife?: unknown;
}
interface GlowDrawItem {
  x: number; y: number; z: number; size: number; flat: boolean;
  color: SceneColor & { r: number; g: number; b: number; getHex(): number };
  opacity: number;
}

function copyOf(v: VizLike, mesh: MeshLike): ShaftCopy | null {
  const m = mesh.material;
  m.visible = false; // hidden from direct draw; rendered via batched lot
  m.userData.lotted = true;
  if (!mesh.visible || v.veiled || !v.grp.visible || !Number.isFinite(v.n.x)) return null;
  return { x: v.n.x as number, y: (v.n.y || 0) + mesh.position.y, z: v.n.z as number, w: mesh.scale.x, h: mesh.scale.y,
    color: m.color, opacity: m.opacity };
}

function discard(scene: { remove(o: unknown): void }, lot: Lot) {
  for (const o of lot.objects) {
    scene.remove(o);
    for (const part of o.children?.length ? o.children : [o]) {
      part.geometry?.dispose();
      releaseLater(part.material!);
    }
  }
}

const CIRCUIT_TOWERS = CIRCUIT_LEVELS.flatMap((level: string) => [`circuit-${level}`, `circuit-${level}-glass`]);
const SUN = 75;

export function towerColor(
  V: SceneVendor3D,
  sess: Parameters<typeof lightSessionColor>[0] | null | undefined,
  themed: unknown,
  light: boolean,
): SceneColor {
  const color = !sess ? null
    : light ? lightSessionColor(sess, SLOT_COLORS_LIGHT) : rankedShade(typeof themed === 'string' ? themed : null, (sess as { shade?: number }).shade, DARK_SCENE_BACKGROUNDS);
  return new V.THREE.Color(color || themed as string | number | undefined);
}

function drawCircuit(
  g: BatchesGraph,
  V: SceneVendor3D,
  scene: { add(o: unknown): void; remove(o: unknown): void },
  towers: Parameters<typeof circuitTowers>[1],
) {
  const P = paletteScene();
  const paper = towerPaper(P.fond || getComputedStyle(document.documentElement).getPropertyValue('--view-ground').trim(), P.clair, P.editorial);
  for (const kind of CIRCUIT_TOWERS) {
    const items = towers.filter((s) => kind === `circuit-${s.level}${s.glass ? '-glass' : ''}`);
    const sig = P.version + items.map((s) => `${s.r.toFixed(1)},${(s.color as unknown as { getHex(): number }).getHex()}`).join('|');
    const had = g.columnLots!.get(kind);
    let objects = had?.objects;
    if (had?.sig !== sig) {
      if (had) discard(scene, had);
      objects = (items.length ? [circuitTowers(V.THREE as unknown as Parameters<typeof circuitTowers>[0], items, { glass: items[0].glass, light: P.clair, paper, skin: P.finish })] : []) as unknown as Lot['objects'];
      for (const o of objects!) scene.add(o);
      g.columnLots!.set(kind, { sig, objects });
    }
    for (const o of objects!) moveCircuitTowers(o as unknown as Parameters<typeof moveCircuitTowers>[0], items);
  }
}

function drawTowers(
  g: BatchesGraph,
  V: SceneVendor3D,
  scene: { add(o: unknown): void; remove(o: unknown): void },
  columns: Array<{ v: VizLike; shaft: ShaftCopy | null }>,
) {
  const P = paletteScene(), light = P.clair;
  const circuit: Parameters<typeof circuitTowers>[1] = [];
  const glow: GlowDrawItem[] = [];
  const still = REDUCED || replayCut() !== null;
  readCurves(); // tokens of the last hour, throttled to once per minute
  const slice = replayCut() === null ? null : replaySlice(filteredWindow(), replayCut(), Date.now()) as { finMs: number } | null;
  const then = slice ? Math.min(slice.finMs, Date.now()) : null;
  const colorOf = (v: VizLike, shaft: ShaftCopy) =>
    towerColor(V, repoG5(v.n) === NO_REPOSITORY ? null : v.n.sess, g.repoTints?.get(repoG5(v.n)) || shaft.color, light);
  const lived = liveCircuit(g as unknown as Parameters<typeof liveCircuit>[0], columns as unknown as Parameters<typeof liveCircuit>[1],
    { then, still, light, V, colorOf } as unknown as Parameters<typeof liveCircuit>[2]) as unknown as { towers: typeof circuit; glows: GlowDrawItem[] };
  circuit.push(...lived.towers);
  glow.push(...lived.glows);
  for (const v of g.hviz.values()) {
    if (v.n.invite || v.n.teammate || !Number.isFinite(v.n.x)) continue;
    glow.push({ x: v.n.x as number, y: 1.1, z: v.n.z as number, size: SUN, flat: true, color: new V.THREE.Color(CIRCUIT_GOLD_HOT) as GlowDrawItem['color'], opacity: (v.dim ? 0.15 : 0.75) * (light ? 0.6 : 0.9) });
  }
  drawCircuit(g, V, scene, circuit);
  const sig = `${P.version}|${P.additif ? 1 : 0}`;
  const had = g.columnLots!.get('glow');
  if (had?.sig === sig) {
    if (!glow.length && !had.objects.length) return;
    const existing = had.objects[0] as unknown as GlowMesh | undefined;
    if (existing && moveGlows(existing, glow)) return;
  }
  const prevCap = had?.objects[0]
    ? ((had.objects[0] as unknown as GlowMesh).geometry?.attributes?.iPlace?.array?.length ?? 0) / 4
    : 0;
  if (had) discard(scene, had);
  const cap = Math.max(glow.length, prevCap ? prevCap * 2 : 32);
  const objects = (glow.length ? [glows(V.THREE as unknown as Parameters<typeof glows>[0], glow, P.additif, cap)] : []) as unknown as Lot['objects'];
  for (const o of objects) scene.add(o);
  g.columnLots!.set('glow', { sig, objects });
}

export function drawColumnLots() {
  const g = graph as unknown as BatchesGraph, V = g.V, scene = g.G && g.G.scene();
  if (!scene) return;
  if (!g.columnLots || (g.columnLotsOwner && g.columnLotsOwner !== g.G)) g.columnLots = new Map();
  g.columnLotsOwner = g.G;
  const columns: Array<{ v: VizLike; shaft: ShaftCopy | null }> = [];
  for (const v of g.aviz.values()) {
    if (!v.colonne) continue;
    columns.push({ v, shaft: copyOf(v, v.colonne) });
    copyOf(v, v.aretes!);
  }
  drawTowers(g, V, scene, columns);
}
