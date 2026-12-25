// @ts-check

import { fadeAt } from './network-circuit-tidy-pure.js';
import { CIRCUIT_HUMAN, circuitTrackWidth, trackLift, trackHeat, trackOpacity, circuitShownTracks } from './network-circuit-tracks-pure.js';
import { CIRCUIT_CROSS, CIRCUIT_GOLD_HOT, CIRCUIT_GOLD_LIT, EDITORIAL_DARK_SLOTS } from './network-palette-pure.js';
import { SLOT_COLORS } from '../core/tints-pure.js';
import { lightSessionColor } from './network-view-colors-pure.js';
import { repoG5 } from './network-g5-facts.js';
import { THREAD_LIFT, groundRing } from './network-city-threads-pure.js';
import { ribbonOf, pieceOf, lengthOf } from './network-city-tracks-pure.js';
import { theHuman } from './network-city-rings.js';
import { paletteScene } from './network-palette.js';
import { shownOf } from './network-sieve.js';

const RING = { out: 10.5, in: 6.6, hole: 7 }, FOOT = { in: CIRCUIT_HUMAN * 1.63, out: CIRCUIT_HUMAN * 1.8 };
const OPEN = 1e5, BACK = { track: 0.07, ring: 0.15, hole: 0.3 };

export const reveal = { value: OPEN }, glided = { value: 0 };

/** @param {any} V @param {number[]} points @param {any} color @param {number} opacity @param {number} order @param {number[]} [moved] the same points at the end of a glide */
function flat(V, points, color, opacity, order, moved) {
  const geometry = new V.THREE.BufferGeometry();
  geometry.setAttribute('position', new V.THREE.Float32BufferAttribute(points, 3));
  if (moved) geometry.setAttribute('aMove', new V.THREE.Float32BufferAttribute(moved.flatMap((v, i) => (i % 3 === 1 ? [] : [v - points[i]])), 2));
  const material = new V.THREE.ShaderMaterial({
    transparent: true, depthWrite: false, side: V.THREE.DoubleSide, forceSinglePass: true,
    uniforms: { uR: reveal, uK: glided, uC: { value: color }, uA: { get value() { return material.opacity; } } },
    vertexShader: 'uniform float uK; attribute vec2 aMove; varying vec2 vG; void main(){ vec3 p=position+vec3(aMove.x,0.0,aMove.y)*uK; vG=p.xz; gl_Position=projectionMatrix*viewMatrix*vec4(p,1.0); }',
    fragmentShader: `uniform float uR,uA; uniform vec3 uC; varying vec2 vG; void main(){ float d=uR-length(vG); if(d<0.0) discard;
      gl_FragColor=vec4(mix(vec3(1.0),uC,smoothstep(0.0,70.0,d)),uA*smoothstep(0.0,14.0,d));
      #include <colorspace_fragment>
    }`,
  });
  const mesh = new V.THREE.Mesh(geometry, material);
  material.opacity = opacity;
  mesh.raycast = () => {};
  mesh.frustumCulled = false;
  mesh.renderOrder = order;
  return mesh;
}

/** @param {any} V @param {{x: number, z: number, R: number}} island @param {any} color @param {boolean} light */
export const circuitGround = (V, island, color, light) => [
  flat(V, groundRing(island, island.R, 0.2, 0, 96), new V.THREE.Color(color), light ? 0.055 : 0.1, -2),
  flat(V, groundRing(island, island.R, 0.4, (island.R - 1.6) / island.R, 160), new V.THREE.Color(color), light ? 0.75 : 0.6, -1),
];

/** @param {any} g @param {any} V @returns {(repo: string) => any} the color the towers of a project have */
function projectTints(g, V) {
  const P = paletteScene(), slots = !P.clair ? null : P.editorial ? EDITORIAL_DARK_SLOTS : SLOT_COLORS;
  const sessions = new Map(slots ? [...g.aviz.values()].map((v) => [repoG5(v.n), v.n.sess]) : []);
  return (repo) => {
    const sess = sessions.get(repo);
    return new V.THREE.Color((slots && sess && lightSessionColor(sess, slots)) || g.repoTints?.get(repo) || P.gris);
  };
}

/** @param {any} g @param {any} V @param {{forward: (id: string) => number, said: (id: string) => number}} read @returns {any[]} */
export function circuitTracks(g, V, { forward, said }) {
  const light = paletteScene().clair, me = theHuman(), tint = projectTints(g, V);
  const token = (/** @type {string} */ name) => new V.THREE.Color(getComputedStyle(document.documentElement).getPropertyValue(name).trim());
  const paper = token('--view-ground'), ringed = g.circuitRinged = new Set(), glide = g.circuitGlide;
  /** @type {Map<string, {color: any, opacity: number, order: number, phase: string, points: number[], moved: number[]}>} */ const out = new Map();
  const add = (/** @type {any} */ color, /** @type {number} */ opacity, /** @type {number} */ order, /** @type {string} */ phase, /** @type {number[]} */ points, /** @type {number[]} */ moved) => {
    const key = `${color.getHexString()}|${opacity}|${order}|${phase}`, lot = out.get(key) || { color, opacity, order, phase, points: [], moved: [] };
    out.set(key, lot);
    for (const v of points) lot.points.push(v);
    if (glide) for (const v of moved) lot.moved.push(v);
  };
  const gold = () => token('--view-human');
  const trackGold = () => (light ? gold() : new V.THREE.Color(CIRCUIT_GOLD_HOT));
  const laidOut = glide ? glide.parts : [...g.cityBoard || []].map(([id, laid]) => ({ id, from: laid, phase: 'kept' }));
  for (const { id, from: laid, to, phase, hubFrom, hubTo } of laidOut) {
    const n = g.nodes.get(id);
    if (!n) continue;
    const mine = !!g.cityGoldIds?.has(id), way = forward(id), repos = g.netRepos.get(id) || new Set();
    const heat = trackHeat(said(id));
    const color = mine ? trackGold() : repos.size > 1 ? new V.THREE.Color(light ? CIRCUIT_CROSS.light : CIRCUIT_CROSS.dark) : tint([...repos][0]);
    if (!light && way >= 0) color.lerp(new V.THREE.Color(mine ? CIRCUIT_GOLD_LIT : '#ffffff'), trackLift(way, heat));
    const rest = trackOpacity(heat, mine, light) * (n.__absent ? 0.3 : 1);
    const opacity = way < 0 ? BACK.track : way > 0 ? 1 : Math.round(rest * 100) / 100;
    const width = circuitTrackWidth((g.netEnds.get(id)?.size || 0) + (mine ? 1 : 0));
    const shown = circuitShownTracks(laid.tracks, g.netEnds.get(id) || [], (e) => shownOf(e) > 0.5);
    if (!laid.pad && [...(g.netEnds.get(id) || [])].some((e) => shownOf(e) <= 0.5)) continue;
    const hub = glide ? hubFrom : g.cityHubs.get(id);
    for (const { track: t, trunk } of shown) {
      const end = glide && to.tracks.find((/** @type {any} */ o) => o.end === t.end);
      const way = (/** @type {any[]} */ points, /** @type {any[]|undefined} */ later) => add(color, opacity, 1, phase,
        ribbonOf(points, width, THREAD_LIFT), later ? ribbonOf(later, width, THREAD_LIFT) : []);
      if (trunk) { way(trunk, end?.drawn); continue; }
      if (glide) { way(t.points, end.points); continue; }
      const gap = RING.in / Math.max(RING.out * 2, lengthOf(t.points)), at = laid.pad ? 1 : laid.spot ?? 0.5;
      way(pieceOf(t.points, 0, at - gap), undefined);
      if (!laid.pad) way(pieceOf(t.points, at + gap, 1), undefined);
    }
    if (!hub || !shown.length) continue;
    ringed.add(id);
    (g.ringColors ||= new Map()).set(id, color);
    const ring = (/** @type {any} */ c, /** @type {number} */ a, /** @type {number} */ order, /** @type {number} */ radius, /** @type {number} */ lift, /** @type {number} */ hollow) => add(c, a, order, phase,
      groundRing(hub, radius, lift, hollow, 28), glide ? groundRing(hubTo, radius, lift, hollow, 28) : []);
    ring(paper, way < 0 ? BACK.hole : 1, 2, RING.hole, THREAD_LIFT + 0.1, 0);
    ring(color, way < 0 ? BACK.ring : 1, 3, RING.out, THREAD_LIFT + 0.2, RING.in / RING.out);
  }
  if (me && shownOf(me.id) > 0.5) {
    const foot = groundRing({ x: 0, z: 0 }, FOOT.out, THREAD_LIFT, FOOT.in / FOOT.out, 72);
    add(gold(), 1, 1, 'kept', foot, foot);
  }
  if (glide) glide.faded = [];
  const meshes = [...out.values()].sort((a, b) => a.order - b.order || a.opacity - b.opacity).map((d, i) => {
    const mesh = flat(V, d.points, d.color, d.opacity, d.order + i * 0.001, glide ? d.moved : undefined);
    if (glide && d.phase !== 'kept') glide.faded.push({ material: mesh.material, base: d.opacity, phase: d.phase });
    return mesh;
  });
  if (glide) stepFade(glide, glide.k);
  return meshes;
}

/** @param {any} glide @param {number} k how far it is, 0 to 1 */
export function stepFade(glide, k) {
  const share = fadeAt(k);
  glided.value = k;
  for (const { material, base, phase } of glide.faded || []) material.opacity = base * (phase === 'old' ? 1 - share : share);
}
