// @ts-check

import { fadeAt } from './network-circuit-tidy-pure.js';
import { CIRCUIT_HUMAN, CIRCUIT_VIA, chamferRing, circuitRibbonOf, circuitShownTracks, circuitTrackWidth, dedupeTrackWays, trackHeat, trackLift, trackOpacity } from './network-circuit-tracks-pure.js';
import { CIRCUIT_CROSS, CIRCUIT_GOLD_HOT, CIRCUIT_GOLD_LIGHT, CIRCUIT_GOLD_LIT, CIRCUIT_SILVER_EDGE, EDITORIAL_DARK_SLOTS } from './network-palette-pure.js';
import { SLOT_COLORS } from '../core/tints-pure.js';
import { lightSessionColor } from './network-view-colors-pure.js';
import { repoG5 } from './network-g5-facts.js';
import { THREAD_LIFT, groundRing } from './network-city-threads-pure.js';
import { pieceOf } from './network-city-tracks-pure.js';
import { theHuman } from './network-city-rings.js';
import { editorialGoldMat, editorialMetalConfig, editorialSilverMat } from './network-metal.js';
import { paletteScene } from './network-palette.js';
import { shownOf } from './network-sieve.js';

const RING = CIRCUIT_VIA, PAD_RING = { out: 5.8, in: 3.0, hole: 5.5 };
const FOOT = { in: CIRCUIT_HUMAN * 1.63, out: CIRCUIT_HUMAN * 1.8 }, HUB_PAD = { out: 12.5, in: 6.2 };
const MASK_LIFT = THREAD_LIFT + 0.73, VIA_HEIGHT = 0.34, FOOT_HEIGHT = 0.40;
const OPEN = 1e5, BACK = { track: 0.07, ring: 0.15, hole: 0.3 };

export const reveal = { value: OPEN }, glided = { value: 0 };

const TRACK_VERTEX = `uniform float uK; attribute vec2 aMove; attribute float aAcross;
  varying vec2 vG; varying float vAcross;
  void main(){ vec3 p=position+vec3(aMove.x,0.0,aMove.y)*uK; vG=p.xz; vAcross=aAcross;
    gl_Position=projectionMatrix*viewMatrix*vec4(p,1.0); }`;

const TRACK_FRAGMENT = `uniform float uR, uA, uShine; uniform vec3 uC, uEdge;
  varying vec2 vG; varying float vAcross;
  void main(){ float d=uR-length(vG); if(d<0.0) discard;
    vec3 trace=uC;
    if(uShine>0.001){
      float holeRim=smoothstep(0.65,1.0,clamp(abs(vAcross),0.0,1.0));
      trace=mix(uEdge,mix(uEdge,uC,0.55),1.0-holeRim*0.50);
    }
    gl_FragColor=vec4(mix(vec3(1.0),trace,smoothstep(0.0,70.0,d)),uA*smoothstep(0.0,14.0,d));
    #include <colorspace_fragment>
  }`;

/** @param {any} V @param {number[]} points @param {any} color @param {number} opacity @param {number} order
 * @param {number[]} [moved] @param {{across?: number[], edge?: any, shine?: number}} [opts] */
function flatUnlit(V, points, color, opacity, order, moved, opts) {
  const geometry = new V.THREE.BufferGeometry();
  geometry.setAttribute('position', new V.THREE.Float32BufferAttribute(points, 3));
  const verts = points.length / 3;
  geometry.setAttribute('aAcross', new V.THREE.Float32BufferAttribute(opts?.across || new Float32Array(verts), 1));
  const move = moved && moved.length === points.length ? moved.flatMap((v, i) => (i % 3 === 1 ? [] : [v - points[i]])) : new Array(verts * 2).fill(0);
  geometry.setAttribute('aMove', new V.THREE.Float32BufferAttribute(move, 2));
  const material = new V.THREE.ShaderMaterial({
    transparent: true, depthWrite: false, side: V.THREE.DoubleSide, forceSinglePass: true,
    uniforms: {
      uR: reveal, uK: glided, uC: { value: color },
      uEdge: { value: opts?.edge || color }, uShine: { value: opts?.shine || 0 },
      uA: { get value() { return material.opacity; } },
    },
    vertexShader: TRACK_VERTEX,
    fragmentShader: TRACK_FRAGMENT,
  });
  const mesh = new V.THREE.Mesh(geometry, material);
  material.opacity = opacity;
  mesh.raycast = () => {};
  mesh.frustumCulled = false;
  mesh.renderOrder = order;
  return mesh;
}

/** @param {any} V @param {{points: number[], normals: number[], moved?: number[], color: any, kind: 'gold'|'silver'|'project', opacity: number, order: number, light: boolean}} cfg */
function pbrMesh(V, cfg) {
  const { points, normals, moved, color, kind, opacity, order, light } = cfg;
  const geometry = new V.THREE.BufferGeometry();
  geometry.setAttribute('position', new V.THREE.Float32BufferAttribute(points, 3));
  const verts = points.length / 3;
  const norm = normals.length === points.length ? normals : new Array(verts).flatMap(() => [0, 1, 0]);
  geometry.setAttribute('normal', new V.THREE.Float32BufferAttribute(norm, 3));
  const move = moved && moved.length === points.length ? moved.flatMap((v, i) => (i % 3 === 1 ? [] : [v - points[i]])) : new Array(verts * 2).fill(0);
  geometry.setAttribute('aMove', new V.THREE.Float32BufferAttribute(move, 2));
  const baseOpts = { color, opacity, depthWrite: false, side: V.THREE.DoubleSide };
  const metalOpts = kind === 'project' ? baseOpts : {
    ...baseOpts,
    roughness: kind === 'gold' ? 0.14 : 0.15,
    envMapIntensity: light ? 1.45 : 1.75,
    emissive: color.clone().multiplyScalar(light ? 0.08 : 0.09),
  };
  const material = kind === 'gold' ? editorialGoldMat(V, metalOpts)
    : kind === 'silver' ? editorialSilverMat(V, metalOpts)
      : new V.THREE.MeshStandardMaterial({
        ...baseOpts,
        metalness: 0.84,
        roughness: 0.28,
        envMapIntensity: editorialMetalConfig().envIntensity,
        emissive: new V.THREE.Color('#' + color.getHexString()).multiplyScalar(light ? 0.10 : 0.16),
        emissiveIntensity: 1,
        transparent: true,
      });
  material.customProgramCacheKey = () => 'circuit-pbr-track';
  material.onBeforeCompile = (/** @type {any} */ shader) => {
    shader.uniforms.uR = reveal;
    shader.uniforms.uK = glided;
    shader.vertexShader = 'uniform float uK;\nattribute vec2 aMove;\nvarying vec2 vG;\n' +
      shader.vertexShader.replace('#include <begin_vertex>', '#include <begin_vertex>\ntransformed.xz += aMove * uK;\nvG = transformed.xz;');
    shader.fragmentShader = 'uniform float uR;\nvarying vec2 vG;\n' +
      shader.fragmentShader.replace('#include <dithering_fragment>',
        '#include <dithering_fragment>\nfloat dReveal = uR - length(vG);\nif (dReveal < 0.0) discard;\ngl_FragColor.rgb = mix(vec3(1.0), gl_FragColor.rgb, smoothstep(0.0, 70.0, dReveal));\ngl_FragColor.a *= smoothstep(0.0, 14.0, dReveal);');
  };
  const mesh = new V.THREE.Mesh(geometry, material);
  material.opacity = opacity;
  mesh.raycast = () => {};
  mesh.frustumCulled = false;
  mesh.renderOrder = order;
  return mesh;
}

/** @param {any} V @param {{x: number, z: number, R: number}} island @param {any} color @param {boolean} light */
export const circuitGround = (V, island, color, light) => [
  flatUnlit(V, groundRing(island, island.R, 0.2, 0, 96), new V.THREE.Color(color), light ? 0.055 : 0.1, -2),
  flatUnlit(V, groundRing(island, island.R, 0.4, (island.R - 1.6) / island.R, 160), new V.THREE.Color(color), light ? 0.75 : 0.6, -1),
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

/** @param {any} V @param {boolean} light @param {boolean} mine @param {boolean} cross @param {number} way @param {number} heat @param {any} base */
function trackLook(V, light, mine, cross, way, heat, base) {
  const color = base;
  if (!light && way >= 0) color.lerp(new V.THREE.Color(mine ? CIRCUIT_GOLD_LIT : '#ffffff'), trackLift(way, heat));
  const kind = /** @type {'gold'|'silver'|'project'} */ (mine ? 'gold' : cross ? 'silver' : 'project');
  return { color, edge: color, kind, shine: 1, light };
}

/** @param {(look: any, a: number, o: number, p: string, pts: number[], nrm: number[], acr: number[], mov: number[]) => void} add
 * @param {any} glide @param {{from: any, to: any, look: any, holeLook: any, opacity: number, holeOpacity: number, ringOrder: number, holeOrder: number, phase: string, spec: {out: number, in: number, hole: number}, lift: number, height: number, pieces: number}} cfg */
function addPiercedRing(add, glide, cfg) {
  const { from, to, look, holeLook, opacity, holeOpacity, ringOrder, holeOrder, phase, spec, lift, height, pieces } = cfg;
  const mask = groundRing(from, spec.hole, lift, 0, pieces), mv = mask.length / 3;
  const maskAcr = Array.from({ length: mv }, (_, i) => [1, 0, 1, 1, 0, 0][i % 6]);
  const maskMov = glide && to ? groundRing(to, spec.hole, lift, 0, pieces) : [];
  add(holeLook, holeOpacity, holeOrder, phase, mask, [], maskAcr, maskMov);
  const collar = chamferRing(from, spec.out, spec.in, lift, height, pieces);
  const collarMov = glide && to ? chamferRing(to, spec.out, spec.in, lift, height, pieces).points : [];
  add(look, opacity, ringOrder, phase, collar.points, collar.normals, [], collarMov);
}

/** @param {any} g @param {any} V @param {{forward: (id: string) => number, said: (id: string) => number}} read @returns {any[]} */
export function circuitTracks(g, V, { forward, said }) {
  const P = paletteScene(), light = P.clair, me = theHuman(), tint = projectTints(g, V);
  const readCss = (/** @type {string} */ name) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  const paper = new V.THREE.Color(P.fond || readCss('--view-ground')), ringed = g.circuitRinged = new Set(), glide = g.circuitGlide;
  /** @type {Map<string, {color: any, edge: any, kind: 'gold'|'silver'|'project', shine: number, light: boolean, opacity: number, order: number, phase: string, points: number[], normals: number[], across: number[], moved: number[]}>} */ const out = new Map();
  const add = (/** @type {any} */ look, /** @type {number} */ opacity, /** @type {number} */ order, /** @type {string} */ phase, /** @type {number[]} */ points, /** @type {number[]} */ normals, /** @type {number[]} */ across, /** @type {number[]} */ moved) => {
    const key = `${look.color.getHexString()}|${look.kind}|${opacity}|${order}|${phase}|${look.shine}`;
    const lot = out.get(key) || { ...look, opacity, order, phase, points: [], normals: [], across: [], moved: [] };
    out.set(key, lot);
    for (const v of points) lot.points.push(v);
    for (const v of normals) lot.normals.push(v);
    for (const v of across) lot.across.push(v);
    if (glide) for (const v of moved) lot.moved.push(v);
  };
  const cfgMetal = editorialMetalConfig();
  const gold = () => new V.THREE.Color(P.editorial ? cfgMetal.goldColor : readCss('--view-human') || CIRCUIT_GOLD_LIGHT.base);
  const trackGold = () => (light ? gold() : new V.THREE.Color(P.editorial ? cfgMetal.goldColor : CIRCUIT_GOLD_HOT));
  const trackSilver = () => new V.THREE.Color(P.editorial ? cfgMetal.silverColor : light ? CIRCUIT_CROSS.light : CIRCUIT_CROSS.dark);
  const holeEdge = new V.THREE.Color('#' + paper.getHexString()).lerp(new V.THREE.Color(light ? CIRCUIT_SILVER_EDGE.light : CIRCUIT_SILVER_EDGE.dark), light ? 0.08 : 0.24);
  const holeLook = { color: paper, edge: holeEdge, kind: 'project', shine: 0.005, light };
  const laidOut = glide ? glide.parts : [...g.cityBoard || []].map(([id, laid]) => ({ id, from: laid, phase: 'kept' }));
  /** @type {Array<{way: any[], width: number, priority: number, look: any, opacity: number, phase: string}>} */ const staticTracks = [];
  /** @type {Map<string, {from: any, to: any, look: any, opacity: number, holeOpacity: number, priority: number, phase: string}>} */ const towerPads = new Map();
  const notePad = (/** @type {string} */ endId, /** @type {any} */ fromPt, /** @type {any} */ toPt, /** @type {any} */ look, /** @type {number} */ opacity, /** @type {number} */ holeOpacity, /** @type {number} */ priority, /** @type {string} */ phase) => {
    if (!fromPt || !endId || endId === me?.id || !g.nodes.get(endId)?.sess) return;
    const key = `${endId}|${phase}`, prev = towerPads.get(key);
    if (!prev || priority > prev.priority) towerPads.set(key, { from: fromPt, to: toPt || fromPt, look, opacity, holeOpacity, priority, phase });
  };
  for (const { id, from: laid, to, phase, hubFrom, hubTo } of laidOut) {
    const n = g.nodes.get(id);
    if (!n) continue;
    const mine = !!g.cityGoldIds?.has(id), way = forward(id), repos = g.netRepos.get(id) || new Set();
    const heat = trackHeat(said(id)), cross = !mine && repos.size > 1;
    const base = mine ? trackGold() : cross ? trackSilver() : tint([...repos][0]);
    const look = trackLook(V, light, mine, cross, way, heat, base);
    const rest = trackOpacity(heat, mine, light) * (n.__absent ? 0.3 : 1);
    const solidRest = mine || cross ? 0.98 : Math.max(0.86, rest);
    const opacity = way < 0 ? BACK.track : way > 0 ? 1 : n.__absent ? Math.round(rest * 100) / 100 : Math.round(solidRest * 100) / 100;
    const width = circuitTrackWidth((g.netEnds.get(id)?.size || 0) + (mine ? 1 : 0));
    const ends = [...(g.netEnds.get(id) || [])], prio = opacity * 100 + (mine ? 10 : 0) + width * 0.1;
    const shown = circuitShownTracks(laid.tracks, ends, (e) => shownOf(e) > 0.5);
    if (!laid.pad && ends.some((e) => shownOf(e) <= 0.5)) continue;
    const hub = glide ? hubFrom : g.cityHubs.get(id);
    for (const { track: t, trunk } of shown) {
      const endTo = glide ? to.tracks.find((/** @type {any} */ o) => o.end === t.end) : null;
      const otherId = !laid.pad ? ends.find((e) => e !== t.end) || '' : '';
      notePad(t.end, t.points[0], endTo?.points[0], look, way < 0 ? BACK.ring : 1, 1, prio, phase);
      if (otherId) notePad(otherId, t.points.at(-1), endTo?.points.at(-1), look, way < 0 ? BACK.ring : 1, 1, prio, phase);
      if (glide) {
        const pts = trunk || t.points, nxt = trunk ? endTo?.drawn : endTo?.points;
        const rb = circuitRibbonOf(pts, width, THREAD_LIFT);
        const nxtPts = nxt ? circuitRibbonOf(nxt, width, THREAD_LIFT).points : [];
        add(look, opacity, 1, phase, rb.points, rb.normals, [], nxtPts);
      } else if (trunk) {
        staticTracks.push({ way: trunk, width, priority: prio, look, opacity, phase });
      } else if (laid.pad) {
        staticTracks.push({ way: t.points, width, priority: prio, look, opacity, phase });
      } else {
        const at = laid.spot ?? 0.5;
        const p1 = pieceOf(t.points, 0, at), p2 = pieceOf(t.points, at, 1);
        if (p1.length >= 2) staticTracks.push({ way: p1, width, priority: prio, look, opacity, phase });
        if (p2.length >= 2) staticTracks.push({ way: p2, width, priority: prio, look, opacity, phase });
      }
    }
    if (!hub || !shown.length) continue;
    ringed.add(id);
    (g.ringColors ||= new Map()).set(id, look.color);
    addPiercedRing(add, glide, { from: hub, to: hubTo, look, holeLook, opacity: way < 0 ? BACK.ring : 1,
      holeOpacity: way < 0 ? BACK.hole : 1, ringOrder: 3, holeOrder: 2, phase, spec: RING, lift: MASK_LIFT, height: VIA_HEIGHT, pieces: 48 });
  }
  if (!glide && staticTracks.length) {
    const deduped = dedupeTrackWays(staticTracks);
    const allClaimed = deduped.length ? deduped[0].claimed : [];
    const hubs = [...(g.cityHubs?.values() || []), ...[...towerPads.values()].map((p) => p.from)];
    for (const { item, ways } of deduped) {
      for (const w of ways) {
        const { points, normals } = circuitRibbonOf(w, item.width, THREAD_LIFT, allClaimed, hubs);
        if (points.length) add(item.look, item.opacity, 1, item.phase, points, normals, [], []);
      }
    }
  }
  for (const pad of towerPads.values()) {
    addPiercedRing(add, glide, { ...pad, holeLook, ringOrder: 1.3, holeOrder: 1.2, spec: PAD_RING, lift: MASK_LIFT, height: VIA_HEIGHT, pieces: 48 });
  }
  if (me && shownOf(me.id) > 0.5) {
    const footLook = trackLook(V, light, true, false, 1, 1, trackGold());
    const mask = groundRing({ x: 0, z: 0 }, FOOT.in + 0.5, MASK_LIFT, 0, 72);
    add(holeLook, 1, 1.4, 'kept', mask, [], Array.from({ length: mask.length / 3 }, (_, i) => [1, 0, 1, 1, 0, 0][i % 6]), mask);
    for (const [spec, pieces] of /** @type {Array<[{out: number, in: number}, number]>} */ ([[FOOT, 72], [HUB_PAD, 48]])) {
      const collar = chamferRing({ x: 0, z: 0 }, spec.out, spec.in, MASK_LIFT, FOOT_HEIGHT, pieces);
      add(footLook, 1, 1.6, 'kept', collar.points, collar.normals, [], collar.points);
    }
  }
  if (glide) glide.faded = [];
  const meshes = [...out.values()].sort((a, b) => a.order - b.order || a.opacity - b.opacity).map((d, i) => {
    const order = d.order + i * 0.001;
    const mesh = d.shine < 0.1
      ? flatUnlit(V, d.points, d.color, d.opacity, order, glide ? d.moved : undefined, { across: d.across, edge: d.edge, shine: d.shine })
      : pbrMesh(V, { points: d.points, normals: d.normals, moved: glide ? d.moved : undefined, color: d.color, kind: d.kind, opacity: d.opacity, order, light: d.light });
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
