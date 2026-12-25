
import { groundRing } from './network-city-threads-pure.js';
import { CITY_HEIGHT } from './network-city-places-pure.js';
import { BLOCK_HEIGHT } from './network-circuit-size-pure.js';
import { rendered } from './network-renders.js';
import { RING, archOf, crossedRibbon, placeRings, riseOf } from './network-city-rings-pure.js';
import { trackWidth } from './network-city-tracks-pure.js';
import { G5 } from './network-g5-measures-pure.js';
import { graph } from './network-graph.js';
import { colorsHuman, paletteScene } from './network-palette.js';
import { releaseLater } from './network-release.js';
import { shownOf } from './network-sieve.js';

const towerTop = () => rendered().circuit ? /** @type {any} */ (graph).circuitTallest || BLOCK_HEIGHT : G5.base + CITY_HEIGHT;
export const sunHeight = () => towerTop() + 150, ringHeight = () => towerTop() + 45;
const PART = { arch: 0.6, wire: 0.34 }, DROP_LEAST = 2.6;
const LOOKS = { live: { dark: 0.95, light: 0.95 }, quiet: { dark: 0.45, light: 0.7 }, silent: { dark: 0.22, light: 0.4 } };

const AWAY = { wire: 0.4, dark: 0.16, light: 0.28 };

export const theHuman = () =>
  [.../** @type {any} */ (graph).hviz.values()].map((v) => v.n).find((n) => !n.invite && !n.teammate)
  || [...(/** @type {any} */ (graph).nodes?.values() || [])].find((n) => n.id?.startsWith('h:') && !n.invite && !n.teammate);

/** Place rings. @param {{id: string, ends: string[], wrote: Map<string, number>}[]} threads @param {any[]} towers */
export function askRings(threads, towers) {
  const g = /** @type {any} */ (graph);
  g.cityRings = placeRings(threads, towers, g.cityRings || new Map());
}

export function clearRings(/** @type {any} */ scene) {
  const g = /** @type {any} */ (graph);
  for (const mesh of g.cityGold || []) { scene.remove(mesh); mesh.geometry.dispose(); releaseLater(mesh.material); }
  g.cityGold = null; g.cityGoldSig = '';
}

const headOf = (/** @type {any} */ n) => ({ x: n.x, y: n.y, z: n.z });
export const hungAt = (/** @type {import('./network-city-rings-pure.js').Ring} */ ring) => ({ x: ring.x, y: ringHeight() + riseOf(ring), z: ring.z });

export function wiresOf(/** @type {string} */ id) {
  const g = /** @type {any} */ (graph), ring = g.cityRings?.get(id), human = theHuman();
  if (!ring || !human) return [];
  const ends = [...(g.netEnds?.get(id) || [])].map((e) => g.nodes.get(e)).filter((n) => n && Number.isFinite(n.x) && shownOf(n.id) > 0.5);
  return [archOf(human, hungAt(ring)), ...ends.map((n) => [hungAt(ring), headOf(n)])];
}

function reachOf(/** @type {any} */ g, /** @type {string} */ id, /** @type {any} */ ring) {
  const ends = [...(g.netEnds?.get(id) || [])].map((e) => g.nodes.get(e)).filter((n) => n && Number.isFinite(n.x) && shownOf(n.id) > 0.5);
  const under = ends.find((n) => n.id === ring.on), home = under?.sess.repo;
  return ends.map((n) => ({ way: [hungAt(ring), headOf(n)], main: n === under, away: !!under && n.sess.repo !== home, carries: !!g.cityCarried?.has(`${id}|${n.id}`) }));
}

function widthsOf(/** @type {string} */ id) {
  const wide = trackWidth((/** @type {any} */ (graph).netEnds?.get(id)?.size || 0) + 1) / 2;
  return { arch: wide * PART.arch, wire: wide * PART.wire };
}

export function goldWay(/** @type {any} */ source, /** @type {string} */ id) {
  const ring = /** @type {any} */ (graph).cityRings?.get(id);
  if (!ring || !Number.isFinite(source.x)) return null;
  const { arch, wire } = widthsOf(id), width = Math.max(DROP_LEAST, 2 * (source.sess ? wire : arch));
  return { way: source.sess ? [headOf(source), hungAt(ring)] : archOf(source, hungAt(ring)), width };
}

/**
 * @param {any} scene
 * @param {(id: string) => {look: keyof typeof LOOKS, forward: number}} read
 */
export function drawRings(scene, read) {
  const g = /** @type {any} */ (graph), T = g.V.THREE, human = theHuman();
  if (!human || !Number.isFinite(human.x) || shownOf(human.id) < 0.5 || !g.cityRings) { clearRings(scene); return; }
  const shown = [...g.cityRings].filter(([id]) => g.nodes.has(id) && shownOf(id) > 0.5).map(([id, ring]) => ({ id, ring, ...read(id) }));
  const near = (/** @type {number} */ v) => Math.round(v / 2);
  const sig = [paletteScene().version, g.hlNode === human, near(human.x), near(human.y), near(human.z), ...shown.flatMap(({ id, ring, look, forward }) =>
    [id, near(ring.x), near(ring.z), ring.level, look, forward, ...[...(g.netEnds?.get(id) || [])].flatMap((e) => { const n = g.nodes.get(e); return n ? [near(n.x), near(n.y), near(n.z), shownOf(e) > 0.5, !!g.cityCarried?.has(`${id}|${e}`)] : []; })])].join();
  if (sig === g.cityGoldSig) return;
  clearRings(scene);
  g.cityGoldSig = sig;
  /** @type {Map<number, number[]>} */ const lots = new Map();
  const add = (/** @type {number} */ opacity, /** @type {number[]} */ points) => {
    const lot = lots.get(opacity) || [];
    lots.set(opacity, lot);
    for (const v of points) lot.push(v);
  };
  for (const { id, ring, look, forward } of shown) {
    const L = LOOKS[look], light = paletteScene().clair, picked = forward > 0 || g.hlNode === human;
    const opacity = picked ? 1 : forward < 0 ? 0.08 : light ? L.light : L.dark;
    const { arch, wire } = widthsOf(id);
    add(opacity, [...crossedRibbon(archOf(human, hungAt(ring)), arch), ...groundRing(ring, look === 'silent' ? RING.silent : RING.wrote, hungAt(ring).y, 0.68, 32)]);
    for (const { way, main, away, carries } of reachOf(g, id, ring)) {
      const pale = away && !picked && !carries, full = carries && !picked;
      add(pale ? Math.min(opacity, light ? AWAY.light : AWAY.dark) : full ? 1 : opacity, crossedRibbon(way, main ? arch : pale ? Math.min(wire, AWAY.wire) : wire));
    }
  }
  g.cityGold = [...lots].map(([opacity, points]) => {
    const geometry = new T.BufferGeometry();
    geometry.setAttribute('position', new T.Float32BufferAttribute(points, 3));
    const mesh = new T.Mesh(geometry, new T.MeshBasicMaterial({ color: colorsHuman(human).a, opacity, transparent: true, depthWrite: false, side: T.DoubleSide, forceSinglePass: true }));
    mesh.raycast = () => {};
    mesh.frustumCulled = false;
    mesh.renderOrder = 4;
    scene.add(mesh);
    return mesh;
  });
}
