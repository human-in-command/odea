// @ts-check

import { fadeAt } from './network-circuit-tidy-pure.js';
import { CIRCUIT_HUMAN, circuitRibbonOf, circuitShownTracks, circuitTrackWidth, dedupeTrackWays, ringAcrossProfile, trackHeat, trackLift, trackOpacity } from './network-circuit-tracks-pure.js';
import { CIRCUIT_CROSS, CIRCUIT_GOLD_EDGE_DARK, CIRCUIT_GOLD_HOT, CIRCUIT_GOLD_LIGHT, CIRCUIT_GOLD_LIT, CIRCUIT_SILVER_EDGE, CIRCUIT_SILVER_LIT, EDITORIAL_DARK_SLOTS } from './network-palette-pure.js';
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

/** @param {any} V @param {number[]} points @param {any} color @param {number} opacity @param {number} order
 * @param {number[]} [moved] @param {{across?: number[], hi?: any, edge?: any, shine?: number}} [metal] */
function flat(V, points, color, opacity, order, moved, metal) {
  const geometry = new V.THREE.BufferGeometry();
  geometry.setAttribute('position', new V.THREE.Float32BufferAttribute(points, 3));
  const across = metal?.across || new Float32Array(points.length / 3);
  geometry.setAttribute('aAcross', new V.THREE.Float32BufferAttribute(across, 1));
  if (moved) geometry.setAttribute('aMove', new V.THREE.Float32BufferAttribute(moved.flatMap((v, i) => (i % 3 === 1 ? [] : [v - points[i]])), 2));
  const material = new V.THREE.ShaderMaterial({
    transparent: true, depthWrite: false, side: V.THREE.DoubleSide, forceSinglePass: true,
    uniforms: {
      uR: reveal, uK: glided, uC: { value: color },
      uHi: { value: metal?.hi || color }, uEdge: { value: metal?.edge || color },
      uShine: { value: metal?.shine || 0 },
      uA: { get value() { return material.opacity; } },
    },
    vertexShader: 'uniform float uK; attribute vec2 aMove; attribute float aAcross; varying vec2 vG; varying float vAcross; void main(){ vec3 p=position+vec3(aMove.x,0.0,aMove.y)*uK; vG=p.xz; vAcross=aAcross; gl_Position=projectionMatrix*viewMatrix*vec4(p,1.0); }',
    fragmentShader: `uniform float uR,uA,uShine; uniform vec3 uC,uHi,uEdge; varying vec2 vG; varying float vAcross; void main(){ float d=uR-length(vG); if(d<0.0) discard;
      float e=abs(vAcross), sheen=0.55+0.45*sin(vG.x*0.024+vG.y*0.017);
      vec3 trace=mix(uC,uHi,uShine*smoothstep(0.72,0.0,e)*sheen);
      trace=mix(trace,uEdge,uShine*smoothstep(0.68,1.0,e)*0.48);
      gl_FragColor=vec4(mix(vec3(1.0),trace,smoothstep(0.0,70.0,d)),uA*smoothstep(0.0,14.0,d));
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

/** @param {any} V @param {boolean} light @param {boolean} mine @param {boolean} cross @param {number} way @param {number} heat @param {any} paper @param {any} base */
function trackLook(V, light, mine, cross, way, heat, paper, base) {
  const color = base;
  if (!light && way >= 0) color.lerp(new V.THREE.Color(mine ? CIRCUIT_GOLD_LIT : '#ffffff'), trackLift(way, heat));
  const hi = mine ? new V.THREE.Color(CIRCUIT_GOLD_LIT)
    : cross ? new V.THREE.Color(light ? CIRCUIT_SILVER_LIT.light : CIRCUIT_SILVER_LIT.dark)
      : new V.THREE.Color('#' + color.getHexString()).lerp(new V.THREE.Color('#ffffff'), light ? 0.55 : 0.72);
  const edge = mine ? new V.THREE.Color(light ? CIRCUIT_GOLD_LIGHT.edge : CIRCUIT_GOLD_EDGE_DARK)
    : cross ? new V.THREE.Color(light ? CIRCUIT_SILVER_EDGE.light : CIRCUIT_SILVER_EDGE.dark)
      : new V.THREE.Color('#' + color.getHexString()).lerp(paper, 0.28);
  return { color, hi, edge, shine: way < 0 ? 0.25 : 0.72 };
}

/** @param {any} g @param {any} V @param {{forward: (id: string) => number, said: (id: string) => number}} read @returns {any[]} */
export function circuitTracks(g, V, { forward, said }) {
  const P = paletteScene(), light = P.clair, me = theHuman(), tint = projectTints(g, V);
  const readCss = (/** @type {string} */ name) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  const token = (/** @type {string} */ name) => new V.THREE.Color(readCss(name));
  const paper = new V.THREE.Color(P.fond || readCss('--view-ground')), ringed = g.circuitRinged = new Set(), glide = g.circuitGlide;
  /** @type {Map<string, {color: any, hi: any, edge: any, shine: number, opacity: number, order: number, phase: string, points: number[], across: number[], moved: number[]}>} */ const out = new Map();
  const add = (/** @type {any} */ look, /** @type {number} */ opacity, /** @type {number} */ order, /** @type {string} */ phase, /** @type {number[]} */ points, /** @type {number[]} */ across, /** @type {number[]} */ moved) => {
    const key = `${look.color.getHexString()}|${opacity}|${order}|${phase}|${look.shine}`;
    const lot = out.get(key) || { ...look, opacity, order, phase, points: [], across: [], moved: [] };
    out.set(key, lot);
    for (const v of points) lot.points.push(v);
    for (const v of across) lot.across.push(v);
    if (glide) for (const v of moved) lot.moved.push(v);
  };
  const gold = () => new V.THREE.Color(readCss('--view-human') || CIRCUIT_GOLD_LIGHT.base);
  const trackGold = () => (light ? gold() : new V.THREE.Color(CIRCUIT_GOLD_HOT));
  const laidOut = glide ? glide.parts : [...g.cityBoard || []].map(([id, laid]) => ({ id, from: laid, phase: 'kept' }));
  /** @type {Array<{way: any[], width: number, priority: number, look: any, opacity: number, phase: string}>} */ const staticTracks = [];
  for (const { id, from: laid, to, phase, hubFrom, hubTo } of laidOut) {
    const n = g.nodes.get(id);
    if (!n) continue;
    const mine = !!g.cityGoldIds?.has(id), way = forward(id), repos = g.netRepos.get(id) || new Set();
    const heat = trackHeat(said(id)), cross = !mine && repos.size > 1;
    const base = mine ? trackGold() : cross ? new V.THREE.Color(light ? CIRCUIT_CROSS.light : CIRCUIT_CROSS.dark) : tint([...repos][0]);
    const look = trackLook(V, light, mine, cross, way, heat, paper, base);
    const rest = trackOpacity(heat, mine, light) * (n.__absent ? 0.3 : 1);
    const opacity = way < 0 ? BACK.track : way > 0 ? 1 : Math.round(rest * 100) / 100;
    const width = circuitTrackWidth((g.netEnds.get(id)?.size || 0) + (mine ? 1 : 0));
    const shown = circuitShownTracks(laid.tracks, g.netEnds.get(id) || [], (e) => shownOf(e) > 0.5);
    if (!laid.pad && [...(g.netEnds.get(id) || [])].some((e) => shownOf(e) <= 0.5)) continue;
    const hub = glide ? hubFrom : g.cityHubs.get(id);
    for (const { track: t, trunk } of shown) {
      if (glide) {
        const end = to.tracks.find((/** @type {any} */ o) => o.end === t.end);
        const pts = trunk || t.points, nxt = trunk ? end?.drawn : end.points;
        const rb = ribbonOf(pts, width, THREAD_LIFT);
        add(look, opacity, 1, phase, rb, new Array(rb.length / 3).fill(0), nxt ? ribbonOf(nxt, width, THREAD_LIFT) : []);
      } else if (trunk) {
        staticTracks.push({ way: trunk, width, priority: opacity * 100 + (mine ? 10 : 0) + width * 0.1, look, opacity, phase });
      } else {
        const gap = RING.in / Math.max(RING.out * 2, lengthOf(t.points)), at = laid.pad ? 1 : laid.spot ?? 0.5;
        const p1 = pieceOf(t.points, 0, at - gap), prio = opacity * 100 + (mine ? 10 : 0) + width * 0.1;
        if (p1.length >= 2) staticTracks.push({ way: p1, width, priority: prio, look, opacity, phase });
        if (!laid.pad) {
          const p2 = pieceOf(t.points, at + gap, 1);
          if (p2.length >= 2) staticTracks.push({ way: p2, width, priority: prio, look, opacity, phase });
        }
      }
    }
    if (!hub || !shown.length) continue;
    ringed.add(id);
    (g.ringColors ||= new Map()).set(id, look.color);
    const ring = (/** @type {any} */ lk, /** @type {number} */ a, /** @type {number} */ order, /** @type {number} */ radius, /** @type {number} */ lift, /** @type {number} */ hollow) => {
      const pts = groundRing(hub, radius, lift, hollow, 28);
      const prof = hollow > 0 ? ringAcrossProfile(pts.length / 3) : new Array(pts.length / 3).fill(0);
      add(lk, a, order, phase, pts, prof, glide ? groundRing(hubTo, radius, lift, hollow, 28) : []);
    };
    ring({ color: paper, hi: paper, edge: paper, shine: 0 }, way < 0 ? BACK.hole : 1, 2, RING.hole, THREAD_LIFT + 0.1, 0);
    ring(look, way < 0 ? BACK.ring : 1, 3, RING.out, THREAD_LIFT + 0.2, RING.in / RING.out);
  }
  if (!glide && staticTracks.length) {
    const deduped = dedupeTrackWays(staticTracks);
    const allClaimed = deduped.length ? deduped[0].claimed : [];
    for (const { item, ways } of deduped) {
      for (const w of ways) {
        const { points, across } = circuitRibbonOf(w, item.width, THREAD_LIFT, allClaimed);
        if (points.length) add(item.look, item.opacity, 1, item.phase, points, across, []);
      }
    }
  }
  if (me && shownOf(me.id) > 0.5) {
    const foot = groundRing({ x: 0, z: 0 }, FOOT.out, THREAD_LIFT, FOOT.in / FOOT.out, 72);
    const footLook = trackLook(V, light, true, false, 1, 1, paper, trackGold());
    add(footLook, 1, 1, 'kept', foot, ringAcrossProfile(foot.length / 3), foot);
  }
  if (glide) glide.faded = [];
  const meshes = [...out.values()].sort((a, b) => a.order - b.order || a.opacity - b.opacity).map((d, i) => {
    const mesh = flat(V, d.points, d.color, d.opacity, d.order + i * 0.001, glide ? d.moved : undefined,
      { across: d.across, hi: d.hi, edge: d.edge, shine: d.shine });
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
