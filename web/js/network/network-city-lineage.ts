import { SPARK_S, inTheAir, launchersOf, lineOf, newborn } from './network-city-lineage-pure.ts';
import type { Born } from './network-city-lineage-pure.ts';
import { glows } from './network-city-towers.ts';
import { graph } from './network-graph.ts';
import { REDUCED, paletteScene } from './network-palette.js';
import { releaseLater } from './network-release.js';
import { replayCut } from './network-timeline.js';
import type { SceneVendor3D } from '../../../tests/front/types/network-scene.js';

const OVER = 30, SPARK = 16;

interface DisposableObj {
  geometry: { dispose(): void };
  material: { dispose(): void };
}
interface SceneLike {
  add(o: unknown): void;
  remove(o: unknown): void;
}
interface Spark {
  id: string;
  from: { x: number; z: number };
  to: { x: number; z: number };
  at: number;
}
interface LineageGraph {
  towersSeen?: Set<string>;
  sparks?: Spark[];
  sparkObjects?: DisposableObj[];
  hlNode?: { id: string; sess?: unknown } | null;
  lineageSig?: string;
  lineage?: DisposableObj[];
}

function drop(scene: SceneLike, objects: DisposableObj[]) {
  for (const o of objects) {
    scene.remove(o);
    o.geometry.dispose();
    releaseLater(o.material);
  }
}

export function births(
  g: LineageGraph,
  towers: { id: string; sess: Born; x: number; z: number }[],
  now: number,
): Set<string> {
  const known = g.towersSeen;
  g.towersSeen = new Set([...(known || []), ...towers.map((t) => t.id)]);
  g.sparks = (g.sparks || []).filter((p) => now - p.at < SPARK_S);
  if (known && !REDUCED && replayCut() === null) {
    const launchers = launchersOf(new Map(towers.map((t) => [t.id, t.sess])));
    const at = new Map(towers.map((t) => [t.id, t]));
    for (const t of towers) {
      const from = at.get(launchers.get(t.id) || '');
      if (!known.has(t.id) && from && newborn(t.sess, Date.now())) g.sparks.push({ id: t.id, from, to: t, at: now });
    }
  }
  return new Set(g.sparks.map((p) => p.id));
}

export function drawSparks(V: SceneVendor3D, scene: SceneLike, now: number) {
  const g = graph as unknown as LineageGraph, P = paletteScene();
  drop(scene, g.sparkObjects || []);
  g.sparkObjects = [];
  if (!g.sparks?.length) return;
  const color = new V.THREE.Color(P.clair ? P.gris : '#ffffff') as unknown as { r: number; g: number; b: number };
  const items = g.sparks.map((p) => {
    const t = Math.min(1, (now - p.at) / SPARK_S);
    return { x: p.from.x + (p.to.x - p.from.x) * t, y: 6, z: p.from.z + (p.to.z - p.from.z) * t,
      size: SPARK, flat: false, color, opacity: 0.95 };
  });
  g.sparkObjects = [glows(V.THREE as unknown as Parameters<typeof glows>[0], items, P.additif) as unknown as DisposableObj];
  scene.add(g.sparkObjects[0]);
}

export function drawLine(
  V: SceneVendor3D,
  scene: SceneLike,
  towers: Map<string, { sess: Born; x: number; z: number; h: number }>,
) {
  const g = graph as unknown as LineageGraph, P = paletteScene(), picked = g.hlNode?.sess ? g.hlNode.id : null;
  const links = picked && towers.has(picked)
    ? lineOf(picked, launchersOf(new Map([...towers].map(([id, t]) => [id, t.sess])))) : [];
  const head = (id: string) => {
    const t = towers.get(id) || { x: 0, h: 0, z: 0 };
    return { x: t.x, y: t.h, z: t.z };
  };
  const sig = `${P.version}|${links.map(([a, b]) => [a, b, Math.round(head(a).y), Math.round(head(b).y)].join()).join(';')}`;
  if (sig === g.lineageSig) return;
  g.lineageSig = sig;
  drop(scene, g.lineage || []);
  g.lineage = links.map(([a, b]) => {
    const points = inTheAir(head(a), head(b), Math.max(head(a).y, head(b).y) + OVER).map((p) => new V.THREE.Vector3(p.x, p.y, p.z));
    const line = new (V.THREE as unknown as {
      Line: new (g: unknown, m: unknown) => DisposableObj & { renderOrder: number; raycast: () => void };
    }).Line(new (V.THREE as unknown as { BufferGeometry: new () => { setFromPoints(pts: unknown[]): unknown } }).BufferGeometry().setFromPoints(points),
      new (V.THREE as unknown as { LineBasicMaterial: new (opts: unknown) => unknown }).LineBasicMaterial({ color: P.clair ? P.gris : '#ffffff', transparent: true, opacity: 0.85, depthTest: false }));
    line.renderOrder = 5;
    line.raycast = () => {};
    scene.add(line);
    return line;
  });
}

export function clearLineage(scene: SceneLike) {
  const g = graph as unknown as LineageGraph;
  drop(scene, [...(g.sparkObjects || []), ...(g.lineage || [])]);
  g.sparkObjects = []; g.sparks = []; g.lineage = []; g.lineageSig = '';
}
