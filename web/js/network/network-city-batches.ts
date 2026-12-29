import { CITY_HEIGHT } from './network-city-places-pure.ts';
import { CIRCUIT_LEVELS, circuitTowers, moveCircuitTowers } from './network-circuit-towers.ts';
import { lightSessionColor } from './network-view-colors-pure.ts';
import { CIRCUIT_GOLD_HOT } from './network-palette-pure.ts';
import { DARK_SCENE_BACKGROUNDS, SLOT_COLORS_LIGHT, rankedShade } from '../core/tints-pure.ts';
import { pastWarmth } from './network-city-past.ts';
import { liveCircuit } from './network-circuit-life.ts';
import { cacheWarmth, outputRate, rise, risesForView } from './network-city-rise-pure.ts';
import type { Rise } from './network-city-rise-pure.ts';
import { cacheLifetimeMinutes } from './network-signs-pure.ts';
import { births, clearLineage, drawLine, drawSparks } from './network-city-lineage.ts';
import { isHibernatedSession } from '../sessions/warm-hibernate-pure.ts';
import { readCurves } from './network-curves.ts';
import { repoG5 } from './network-g5-facts.ts';
import { NO_REPOSITORY } from './network-g5-measures-pure.ts';
import { glows, towers } from './network-city-towers.ts';
import type { Tower as TowerItem } from './network-city-towers.ts';
import { REDUCED, colorsHuman, paletteScene } from './network-palette.ts';
import { G5 } from './network-g5-measures-pure.ts';
import { releaseLater } from './network-release.ts';
import { graph } from './network-graph.ts';
import { rendered } from './network-renders.ts';
import { replaySlice } from './network-pure.ts';
import { replayCut } from './network-timeline.ts';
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
  n: SceneNode & {
    __lit?: boolean;
    __rank?: number;
    __g5?: { x: number; y: number; z: number };
  };
  colonne?: MeshLike;
  aretes?: MeshLike;
}
interface ShaftCopy {
  x: number; y: number; z: number; w: number; h: number;
  color: SceneColor; opacity: number; wasLotted: boolean;
}
interface Lot {
  sig: string;
  objects: Array<SceneObject3D & {
    children?: SceneObject3D[];
    geometry: {
      dispose(): void;
      attributes: {
        iSize: { array: Float32Array; needsUpdate: boolean };
        iRun: { array: Float32Array; needsUpdate: boolean };
      };
    };
  }>;
}
interface BatchesGraph {
  V: SceneVendor3D;
  G: { scene(): { add(o: unknown): void; remove(o: unknown): void } } | null;
  aviz: Map<string, VizLike>;
  hviz: Map<string, VizLike>;
  columnLots?: Map<string, Lot>;
  towerRises?: Map<string, Rise>;
  roundTowers?: boolean;
  towerSnap?: boolean;
  courbes?: Map<number, number[]>;
  repoTints?: Map<string, string>;
  circuitLife?: unknown;
}

function copyOf(v: VizLike, mesh: MeshLike): ShaftCopy | null {
  const m = mesh.material, wasLotted = !!m.userData.lotted;
  m.visible = false; // hidden from direct draw; rendered via batched lot
  m.userData.lotted = true;
  if (!mesh.visible || v.veiled || !v.grp.visible || !Number.isFinite(v.n.x)) return null;
  return { x: v.n.x as number, y: (v.n.y || 0) + mesh.position.y, z: v.n.z as number, w: mesh.scale.x, h: mesh.scale.y,
    color: m.color, opacity: m.opacity, wasLotted };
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

const TOWERS: ('solid' | 'fading' | 'outline' | 'glow')[] = ['solid', 'fading', 'outline', 'glow'], WIDER = 1.1;
const CIRCUIT_TOWERS = CIRCUIT_LEVELS.flatMap((level: string) => [`circuit-${level}`, `circuit-${level}-glass`]);
const SUN = 75;

function clearTowers(g: BatchesGraph, scene: { remove(o: unknown): void }) {
  for (const kind of [...TOWERS, ...CIRCUIT_TOWERS]) {
    if (g.columnLots!.has(kind)) discard(scene, g.columnLots!.get(kind)!);
    g.columnLots!.delete(kind);
  }
}

function raise(objects: Lot['objects'], items: Array<{ h: number; run?: number; warm?: boolean }>, moves: boolean) {
  for (const o of objects) {
    const size = o.geometry.attributes.iSize, run = o.geometry.attributes.iRun;
    items.forEach((s, i) => {
      const r = s.warm ? -2 : moves ? s.run! : -1;
      if (run.array[i] !== r) { run.array[i] = r; run.needsUpdate = true; }
      if (Math.abs(size.array[i * 2 + 1] - s.h) < 0.02) return;
      size.array[i * 2 + 1] = s.h;
      size.needsUpdate = true;
    });
  }
}

export function towerColor(
  V: SceneVendor3D,
  sess: Parameters<typeof lightSessionColor>[0] | null | undefined,
  themed: unknown,
  round: boolean,
  light: boolean,
): SceneColor {
  const color = !round || !sess ? null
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
  const paper = P.fond || getComputedStyle(document.documentElement).getPropertyValue('--view-ground').trim();
  for (const kind of CIRCUIT_TOWERS) {
    const items = towers.filter((s) => kind === `circuit-${s.level}${s.glass ? '-glass' : ''}`);
    const sig = P.version + items.map((s) => `${s.r.toFixed(1)},${(s.color as unknown as { getHex(): number }).getHex()}`).join('|');
    const had = g.columnLots!.get(kind);
    let objects = had?.objects;
    if (had?.sig !== sig) {
      if (had) discard(scene, had);
      objects = (items.length ? [circuitTowers(V.THREE as unknown as Parameters<typeof circuitTowers>[0], items, { glass: items[0].glass, light: P.clair, paper })] : []) as unknown as Lot['objects'];
      for (const o of objects!) scene.add(o);
      g.columnLots!.set(kind, { sig, objects });
    }
    for (const o of objects!) moveCircuitTowers(o as unknown as Parameters<typeof moveCircuitTowers>[0], items);
  }
}

interface TowerDrawItem extends TowerItem {
  color: SceneColor & { r: number; g: number; b: number; getHex(): number; lerp(c: SceneColor, a: number): SceneColor };
  run?: number;
  warm?: boolean;
}
interface GlowDrawItem {
  x: number; y: number; z: number; size: number; flat: boolean;
  color: SceneColor & { r: number; g: number; b: number; getHex(): number };
  opacity: number;
}

function drawTowers(
  g: BatchesGraph,
  V: SceneVendor3D,
  scene: { add(o: unknown): void; remove(o: unknown): void },
  columns: Array<{ v: VizLike; shaft: ShaftCopy | null; edge: ShaftCopy | null }>,
) {
  const P = paletteScene(), light = P.clair, rest = new V.THREE.Color(P.repos);
  const round = !!rendered().circuit;
  const visible = columns.filter((c) => c.shaft);
  const switched = visible.length > 0 && visible.every((c) => !c.shaft!.wasLotted);
  const view = risesForView(g.towerRises, { round, wasRound: g.roundTowers, switched, snap: !!g.towerSnap, gliding: true });
  g.towerRises = view.rises;
  g.towerSnap = view.snap;
  if (g.roundTowers !== round) { clearTowers(g, scene); g.roundTowers = round; }
  const circuit: Parameters<typeof circuitTowers>[1] = [];
  const solid: TowerDrawItem[] = [];
  const fading: TowerDrawItem[] = [];
  const outline: TowerDrawItem[] = [];
  const glow: GlowDrawItem[] = [];
  const now = performance.now() / 1000, still = REDUCED || replayCut() !== null;
  const rises: Map<string, Rise> = new Map();
  readCurves(); // tokens of the last hour, throttled to once per minute
  const slice = replayCut() === null ? null : replaySlice(filteredWindow(), replayCut(), Date.now()) as { finMs: number } | null;
  const then = slice ? Math.min(slice.finMs, Date.now()) : null;
  const stand = columns.filter((c) => c.shaft && c.v.n.sess).map((c) => ({ id: c.v.n.id, sess: c.v.n.sess!, x: c.shaft!.x, z: c.shaft!.z }));
  const unborn = births(g as unknown as Parameters<typeof births>[0], stand, now);
  const heads: Map<string, { sess: NonNullable<SceneNode['sess']>; x: number; z: number; h: number }> = new Map();
  const colorOf = (v: VizLike, shaft: ShaftCopy) =>
    towerColor(V, repoG5(v.n) === NO_REPOSITORY ? null : v.n.sess, g.repoTints?.get(repoG5(v.n)) || shaft.color, round, light);
  if (round) {
    const lived = liveCircuit(g as unknown as Parameters<typeof liveCircuit>[0], columns as unknown as Parameters<typeof liveCircuit>[1], { then, still: REDUCED || replayCut() !== null, light, V, unborn, colorOf } as unknown as Parameters<typeof liveCircuit>[2]) as unknown as {
      towers: typeof circuit;
      glows: GlowDrawItem[];
    };
    circuit.push(...lived.towers);
    glow.push(...lived.glows);
    for (const { v, shaft } of columns) {
      if (shaft && v.n.sess) heads.set(v.n.id, { sess: v.n.sess, x: shaft.x, z: shaft.z, h: v.n.y as number });
    }
  } else g.circuitLife = undefined;
  let anyGliding = false;
  for (const { v, shaft, edge } of round ? [] : columns) {
    if (!shaft || !edge) continue;
    if (v.n.__g5 && Math.abs((v.n.y || 0) - v.n.__g5.y) > 0.05) anyGliding = true;
    const lit = v.n.__lit && !v.dim && shaft.opacity > 0.8, lead = (v.n.__rank || 0) > 0;
    const s = v.n.sess, asleep = !!s && replayCut() === null && (isHibernatedSession(s) || s.state === 'hibernated');
    // Newborn sessions wait underground until their birth spark lands.
    const had = g.towerRises?.get(v.n.id), waits = unborn.has(v.n.id);
    const up = rise(had, { read: waits ? 0 : shaft.h, rate: outputRate(g.courbes?.get(s?.session_id!)),
      now, start: Math.abs(shaft.x * 0.013 + shaft.z * 0.029) % 1, still: still || !!g.towerSnap });
    rises.set(v.n.id, up);
    if (s) heads.set(v.n.id, { sess: s, x: shaft.x, z: shaft.z, h: up.h });
    const at = { x: shaft.x, z: shaft.z, r: G5.columnRadius * shaft.w * WIDER, h: up.h, run: up.run };
    if (lit) {
      solid.push({ ...at, color: shaft.color as TowerDrawItem['color'], fill: 1, edge: 0.9, lift: 1 });
      glow.push({ x: at.x, y: 1.5, z: at.z, size: at.r * 2 + 37, flat: true, color: shaft.color as GlowDrawItem['color'], opacity: 0.6 });
      glow.push({ x: at.x, y: Math.round(at.h / 3) * 3 + 2, z: at.z, size: at.r * 1.4 + 24, flat: false, color: shaft.color as GlowDrawItem['color'], opacity: light ? 0.3 : 0.42 });
      continue;
    }
    // Warm-cache tower stays solid/fading with still lights and no ground glow.
    const warm = !s || asleep || v.dim ? 0 : then !== null ? pastWarmth(s, then)
      : cacheWarmth((s.metrics as { measured_for?: string | null; measured_at?: string | null } | undefined)?.measured_for || s.metrics?.measured_at, cacheLifetimeMinutes(s as unknown as Parameters<typeof cacheLifetimeMinutes>[0]), Date.now());
    // Warm towers keep project tint; cold towers blend toward resting grey.
    const own = (warm > 0 ? new V.THREE.Color((g.repoTints?.get(repoG5(v.n)) || shaft.color) as string | number | undefined) : shaft.color) as TowerDrawItem['color'];
    if (warm >= 1) solid.push({ ...at, color: own, fill: 1, edge: 0.7, lift: 0.3, warm: true });
    else if (warm > 0) fading.push({ ...at, color: own, fill: 0.07 + 0.93 * warm, edge: 0.6, lift: 0.3 * warm, warm: true });
    else {
      // Cold towers render as glass; hibernated ones sit low.
      const share = v.dim ? 0.3 : 1;
      outline.push({ ...at, color: new V.THREE.Color((g.repoTints?.get(repoG5(v.n)) || shaft.color) as string | number | undefined).lerp(rest, 0.28) as TowerDrawItem['color'], lift: 0,
        fill: (asleep ? 0.08 : 0.07) * share, edge: (lead ? 0.55 : asleep ? 0.35 : 0.4) * share });
    }
  }
  for (const v of g.hviz.values()) {
    if (v.n.invite || v.n.teammate || !Number.isFinite(v.n.x)) continue;
    if (round) {
      glow.push({ x: v.n.x as number, y: 1.1, z: v.n.z as number, size: SUN, flat: true, color: new V.THREE.Color(CIRCUIT_GOLD_HOT) as GlowDrawItem['color'], opacity: (v.dim ? 0.15 : 0.75) * (light ? 0.6 : 0.9) });
    } else {
      glow.push({ x: v.n.x as number, y: v.n.y as number, z: v.n.z as number, size: SUN, flat: false, color: new V.THREE.Color(colorsHuman(v.n as unknown as Parameters<typeof colorsHuman>[0]).de) as GlowDrawItem['color'], opacity: (v.dim ? 0.15 : 0.9) * (light ? 0.6 : 1) });
    }
  }
  g.towerRises = rises;
  g.towerSnap = risesForView(rises, { round, wasRound: round, snap: !!g.towerSnap, gliding: anyGliding }).snap;
  if (round) drawCircuit(g, V, scene, circuit);
  drawLine(V, scene, round ? new Map() : heads);
  drawSparks(V, scene, now);
  const make = {
    solid: () => towers(V.THREE as unknown as Parameters<typeof towers>[0], solid as unknown as Parameters<typeof towers>[1], true, light),
    fading: () => towers(V.THREE as unknown as Parameters<typeof towers>[0], fading as unknown as Parameters<typeof towers>[1], false, light, true),
    outline: () => towers(V.THREE as unknown as Parameters<typeof towers>[0], outline as unknown as Parameters<typeof towers>[1], false, light),
    glow: () => glows(V.THREE as unknown as Parameters<typeof glows>[0], glow, P.additif),
  };
  const lots = { solid, fading, outline, glow };
  for (const kind of TOWERS) {
    const sig = P.version + lots[kind].map((s) => [s.x, (s as GlowDrawItem).y || 0, s.z, (s as TowerDrawItem).r || (s as GlowDrawItem).size].map((q) => q.toFixed(1)).join() + s.color.getHex() + ((s as TowerDrawItem).fill ?? (s as GlowDrawItem).opacity).toFixed(2)).join('|');
    const had = g.columnLots!.get(kind);
    let objects = had?.objects;
    if (had?.sig !== sig) {
      if (had) discard(scene, had);
      objects = (lots[kind].length ? [make[kind]()] : []) as unknown as Lot['objects'];
      for (const o of objects) scene.add(o);
      g.columnLots!.set(kind, { sig, objects });
    }
    // Update tower heights and climb animation in place between lot rebuilds.
    if (kind !== 'glow') raise(objects!, lots[kind] as TowerDrawItem[], !REDUCED);
  }
}

export function drawColumnLots() {
  const g = graph as unknown as BatchesGraph, V = g.V, scene = g.G && g.G.scene();
  if (!scene) return;
  if (!g.columnLots) g.columnLots = new Map();
  const columns: Array<{ v: VizLike; shaft: ShaftCopy | null; edge: ShaftCopy | null }> = [];
  for (const v of g.aviz.values()) {
    if (!v.colonne) continue;
    columns.push({ v, shaft: copyOf(v, v.colonne), edge: copyOf(v, v.aretes!) });
  }
  drawTowers(g, V, scene, columns);
}
