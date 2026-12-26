// @ts-check

import { fadeAt } from './network-circuit-tidy-pure.js';
import { CIRCUIT_HUMAN, CIRCUIT_VIA, circuitRibbonOf, circuitShownTracks, circuitTrackWidth, dedupeTrackWays, ringAcrossProfile, ringPerpProfile, trackHeat, trackLift, trackOpacity } from './network-circuit-tracks-pure.js';
import { CIRCUIT_CROSS, CIRCUIT_GOLD_EDGE_DARK, CIRCUIT_GOLD_HOT, CIRCUIT_GOLD_LIGHT, CIRCUIT_GOLD_LIT, CIRCUIT_GOLD_SPEC, CIRCUIT_PROJECT_EDGE, CIRCUIT_SILVER_EDGE, CIRCUIT_SILVER_LIT, CIRCUIT_SILVER_SPEC, EDITORIAL_DARK_SLOTS } from './network-palette-pure.js';
import { SLOT_COLORS } from '../core/tints-pure.js';
import { lightSessionColor } from './network-view-colors-pure.js';
import { repoG5 } from './network-g5-facts.js';
import { THREAD_LIFT, groundRing } from './network-city-threads-pure.js';
import { ribbonOf, pieceOf } from './network-city-tracks-pure.js';
import { theHuman } from './network-city-rings.js';
import { paletteScene } from './network-palette.js';
import { shownOf } from './network-sieve.js';

const RING = CIRCUIT_VIA, PAD_RING = { out: 5.8, in: 3.0, hole: 5.5 };
const FOOT = { in: CIRCUIT_HUMAN * 1.63, out: CIRCUIT_HUMAN * 1.8 }, HUB_PAD = { out: 12.5, in: 6.2 };
const OPEN = 1e5, BACK = { track: 0.07, ring: 0.15, hole: 0.3 };

export const reveal = { value: OPEN }, glided = { value: 0 };

const TRACK_VERTEX = `uniform float uK; attribute vec2 aMove, aPerp; attribute float aAcross;
  varying vec2 vG, vPerp; varying float vAcross; varying vec3 vView, vCam;
  void main(){ vec3 p=position+vec3(aMove.x,0.0,aMove.y)*uK; vG=p.xz; vPerp=aPerp; vAcross=aAcross;
    vView=cameraPosition-p; vCam=cameraPosition;
    gl_Position=projectionMatrix*viewMatrix*vec4(p,1.0); }`;

const TRACK_FRAGMENT = `uniform float uR, uA, uShine, uLight; uniform vec3 uC, uHi, uEdge, uSpec;
  varying vec2 vG, vPerp; varying float vAcross; varying vec3 vView, vCam;
  float spotGlint(vec3 R, vec3 pW, vec3 sPos, float pwr){
    vec3 L=normalize(sPos-pW);
    return pow(max(dot(R,L),0.0),pwr);
  }
  void main(){ float d=uR-length(vG); if(d<0.0) discard;
    vec3 trace=uC; float alpha=uA;
    if(uShine>0.01){
      float e=clamp(abs(vAcross),0.0,1.0), hasPerp=step(1e-4,dot(vPerp,vPerp));
      vec2 pDir=hasPerp>0.5?normalize(vPerp):vec2(0.0,1.0);
      float flatTop=smoothstep(0.0,0.74,e)*0.04, bevel=smoothstep(0.76,0.97,e)*0.86;
      float tilt=(vAcross>=0.0?1.0:-1.0)*(flatTop+bevel)*hasPerp;
      vec3 N=normalize(vec3(pDir.x*tilt,1.0,pDir.y*tilt));
      vec3 V=normalize(vView), R=reflect(-V,N), pW=vec3(vG.x,1.3,vG.y);
      float NdotV=max(dot(N,V),0.05), fresnel=pow(1.0-NdotV,2.2);
      vec3 sCam=vec3(-vCam.x*0.45,max(140.0,vCam.y*0.16),-vCam.z*0.45);
      float gCam=spotGlint(R,pW,sCam,14.0), gA=spotGlint(R,pW,vec3(-420.0,165.0,-260.0),18.0);
      float gB=spotGlint(R,pW,vec3(460.0,155.0,-190.0),18.0), gC=spotGlint(R,pW,vec3(80.0,190.0,420.0),16.0);
      float hot=clamp(gCam*0.95+gA*1.15+gB*1.15+gC*0.85,0.0,1.4);
      float broad=clamp(spotGlint(R,pW,sCam,4.0)*0.48+spotGlint(R,pW,vec3(-420.0,165.0,-260.0),4.5)*0.58+spotGlint(R,pW,vec3(460.0,155.0,-190.0),4.5)*0.58+spotGlint(R,pW,vec3(80.0,190.0,420.0),4.5)*0.42,0.0,1.0);
      float studioSide=smoothstep(-0.35,0.75,R.z*0.65-R.x*0.48);
      float bevelZone=smoothstep(0.74,0.88,e)*(1.0-smoothstep(0.93,1.0,e));
      float rim=smoothstep(0.88,1.0,e);
      vec3 valley=mix(uEdge,uC*(uLight>0.5?0.90:0.86),0.24+0.44*studioSide+0.22*fresnel);
      vec3 rich=mix(valley,uC*(uLight>0.5?1.04:1.08),clamp(broad*0.82+fresnel*0.26,0.0,1.0));
      vec3 col=mix(rich,uHi,clamp((pow(broad,1.25)*0.54+hot*0.58+bevelZone*0.50*(studioSide+hot))*uShine,0.0,0.92));
      float specCore=clamp((pow(hot,1.55)*0.90+bevelZone*hot*0.44)*uShine,0.0,1.0);
      col=mix(col,uSpec,specCore);
      trace=mix(col,uEdge*(uLight>0.5?0.74:0.62),rim*0.78*uShine);
      if(uShine>0.5&&uA>0.25){
        float fadeIn=clamp(uA/0.35,0.0,1.0);
        float solid=mix(uShine>0.9?0.97:0.88,1.0,clamp(specCore+broad*0.40,0.0,1.0));
        alpha=max(uA,mix(uA,solid,1.0-rim*0.45)*fadeIn);
      }
    }else if(uShine>0.001){
      float holeRim=smoothstep(0.65,1.0,clamp(abs(vAcross),0.0,1.0));
      trace=mix(uEdge,mix(uEdge,uC,0.55),1.0-holeRim*0.50);
    }
    gl_FragColor=vec4(mix(vec3(1.0),trace,smoothstep(0.0,70.0,d)),alpha*smoothstep(0.0,14.0,d));
    #include <colorspace_fragment>
  }`;

/** @param {any} V @param {number[]} points @param {any} color @param {number} opacity @param {number} order
 * @param {number[]} [moved] @param {{across?: number[], perp?: number[], hi?: any, edge?: any, spec?: any, shine?: number, light?: boolean}} [metal] */
function flat(V, points, color, opacity, order, moved, metal) {
  const geometry = new V.THREE.BufferGeometry();
  geometry.setAttribute('position', new V.THREE.Float32BufferAttribute(points, 3));
  const verts = points.length / 3;
  geometry.setAttribute('aAcross', new V.THREE.Float32BufferAttribute(metal?.across || new Float32Array(verts), 1));
  geometry.setAttribute('aPerp', new V.THREE.Float32BufferAttribute(metal?.perp || new Float32Array(verts * 2), 2));
  if (moved) geometry.setAttribute('aMove', new V.THREE.Float32BufferAttribute(moved.flatMap((v, i) => (i % 3 === 1 ? [] : [v - points[i]])), 2));
  const material = new V.THREE.ShaderMaterial({
    transparent: true, depthWrite: false, side: V.THREE.DoubleSide, forceSinglePass: true,
    uniforms: {
      uR: reveal, uK: glided, uC: { value: color },
      uHi: { value: metal?.hi || color }, uEdge: { value: metal?.edge || color },
      uSpec: { value: metal?.spec || metal?.hi || color },
      uShine: { value: metal?.shine || 0 }, uLight: { value: metal?.light ? 1 : 0 },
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

/** @param {any} V @param {boolean} light @param {boolean} mine @param {boolean} cross @param {number} way @param {number} heat @param {any} base */
function trackLook(V, light, mine, cross, way, heat, base) {
  const color = base;
  if (!light && way >= 0) color.lerp(new V.THREE.Color(mine ? CIRCUIT_GOLD_LIT : '#ffffff'), trackLift(way, heat));
  const hi = mine ? new V.THREE.Color(CIRCUIT_GOLD_LIT)
    : cross ? new V.THREE.Color(light ? CIRCUIT_SILVER_LIT.light : CIRCUIT_SILVER_LIT.dark)
      : new V.THREE.Color('#' + color.getHexString()).lerp(new V.THREE.Color('#ffffff'), light ? 0.42 : 0.56);
  const spec = mine ? new V.THREE.Color(light ? CIRCUIT_GOLD_SPEC.light : CIRCUIT_GOLD_SPEC.dark)
    : cross ? new V.THREE.Color(light ? CIRCUIT_SILVER_SPEC.light : CIRCUIT_SILVER_SPEC.dark)
      : new V.THREE.Color('#' + color.getHexString()).lerp(new V.THREE.Color('#ffffff'), light ? 0.56 : 0.72);
  const edge = mine ? new V.THREE.Color(light ? CIRCUIT_GOLD_LIGHT.edge : CIRCUIT_GOLD_EDGE_DARK)
    : cross ? new V.THREE.Color(light ? CIRCUIT_SILVER_EDGE.light : CIRCUIT_SILVER_EDGE.dark)
      : new V.THREE.Color('#' + color.getHexString()).lerp(new V.THREE.Color(light ? CIRCUIT_PROJECT_EDGE.light : CIRCUIT_PROJECT_EDGE.dark), 0.48);
  const shine = mine || cross ? (way < 0 ? 0.42 : 1.0) : (way < 0 ? 0.25 : 0.68);
  return { color, hi, edge, spec, shine, light };
}

/** @param {(look: any, a: number, o: number, p: string, pts: number[], acr: number[], prp: number[], mov: number[]) => void} add
 * @param {any} glide @param {{from: any, to: any, look: any, holeLook: any, opacity: number, holeOpacity: number, ringOrder: number, holeOrder: number, phase: string, spec: {out: number, in: number, hole: number}, lift: number, pieces: number}} cfg */
function addPiercedRing(add, glide, cfg) {
  const { from, to, look, holeLook, opacity, holeOpacity, ringOrder, holeOrder, phase, spec, lift, pieces } = cfg;
  const emit = (/** @type {any} */ lk, /** @type {number} */ a, /** @type {number} */ order, /** @type {number} */ radius, /** @type {number} */ y, /** @type {number} */ hollow) => {
    const pts = groundRing(from, radius, y, hollow, pieces), verts = pts.length / 3;
    const prof = hollow > 0 ? ringAcrossProfile(verts) : Array.from({ length: verts }, (_, i) => [1, 0, 1, 1, 0, 0][i % 6]);
    const perp = hollow > 0 ? ringPerpProfile(pieces) : new Array(verts * 2).fill(0);
    add(lk, a, order, phase, pts, prof, perp, glide && to ? groundRing(to, radius, y, hollow, pieces) : []);
  };
  emit(holeLook, holeOpacity, holeOrder, spec.hole, lift, 0);
  emit(look, opacity, ringOrder, spec.out, lift + 0.08, spec.in / spec.out);
}

/** @param {any} g @param {any} V @param {{forward: (id: string) => number, said: (id: string) => number}} read @returns {any[]} */
export function circuitTracks(g, V, { forward, said }) {
  const P = paletteScene(), light = P.clair, me = theHuman(), tint = projectTints(g, V);
  const readCss = (/** @type {string} */ name) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  const paper = new V.THREE.Color(P.fond || readCss('--view-ground')), ringed = g.circuitRinged = new Set(), glide = g.circuitGlide;
  /** @type {Map<string, {color: any, hi: any, edge: any, spec: any, shine: number, light: boolean, opacity: number, order: number, phase: string, points: number[], across: number[], perp: number[], moved: number[]}>} */ const out = new Map();
  const add = (/** @type {any} */ look, /** @type {number} */ opacity, /** @type {number} */ order, /** @type {string} */ phase, /** @type {number[]} */ points, /** @type {number[]} */ across, /** @type {number[]} */ perp, /** @type {number[]} */ moved) => {
    const key = `${look.color.getHexString()}|${look.hi.getHexString()}|${opacity}|${order}|${phase}|${look.shine}`;
    const lot = out.get(key) || { ...look, opacity, order, phase, points: [], across: [], perp: [], moved: [] };
    out.set(key, lot);
    for (const v of points) lot.points.push(v);
    for (const v of across) lot.across.push(v);
    for (const v of perp) lot.perp.push(v);
    if (glide) for (const v of moved) lot.moved.push(v);
  };
  const gold = () => new V.THREE.Color(readCss('--view-human') || CIRCUIT_GOLD_LIGHT.base);
  const trackGold = () => (light ? gold() : new V.THREE.Color(CIRCUIT_GOLD_HOT));
  const holeEdge = new V.THREE.Color('#' + paper.getHexString()).lerp(new V.THREE.Color(light ? CIRCUIT_SILVER_EDGE.light : CIRCUIT_SILVER_EDGE.dark), light ? 0.08 : 0.24);
  const holeLook = { color: paper, hi: paper, edge: holeEdge, shine: 0.005, light };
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
    const base = mine ? trackGold() : cross ? new V.THREE.Color(light ? CIRCUIT_CROSS.light : CIRCUIT_CROSS.dark) : tint([...repos][0]);
    const look = trackLook(V, light, mine, cross, way, heat, base);
    const rest = trackOpacity(heat, mine, light) * (n.__absent ? 0.3 : 1);
    const opacity = way < 0 ? BACK.track : way > 0 ? 1 : Math.round(rest * 100) / 100;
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
        const rb = ribbonOf(pts, width, THREAD_LIFT), prof = circuitRibbonOf(pts, width, THREAD_LIFT);
        const verts = rb.length / 3;
        const across = prof.across.length === verts ? prof.across : new Array(verts).fill(0);
        const perp = prof.perp.length === verts * 2 ? prof.perp : new Array(verts * 2).fill(0);
        add(look, opacity, 1, phase, rb, across, perp, nxt ? ribbonOf(nxt, width, THREAD_LIFT) : []);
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
      holeOpacity: way < 0 ? BACK.hole : 1, ringOrder: 3, holeOrder: 2, phase, spec: RING, lift: THREAD_LIFT + 0.1, pieces: 48 });
  }
  if (!glide && staticTracks.length) {
    const deduped = dedupeTrackWays(staticTracks);
    const allClaimed = deduped.length ? deduped[0].claimed : [];
    const hubs = [...(g.cityHubs?.values() || []), ...[...towerPads.values()].map((p) => p.from)];
    for (const { item, ways } of deduped) {
      for (const w of ways) {
        const { points, across, perp } = circuitRibbonOf(w, item.width, THREAD_LIFT, allClaimed, hubs);
        if (points.length) add(item.look, item.opacity, 1, item.phase, points, across, perp, []);
      }
    }
  }
  for (const pad of towerPads.values()) {
    addPiercedRing(add, glide, { ...pad, holeLook, ringOrder: 1.3, holeOrder: 1.2, spec: PAD_RING, lift: THREAD_LIFT + 0.05, pieces: 48 });
  }
  if (me && shownOf(me.id) > 0.5) {
    const footLook = trackLook(V, light, true, false, 1, 1, trackGold());
    const mask = groundRing({ x: 0, z: 0 }, FOOT.in + 0.5, THREAD_LIFT + 0.08, 0, 72);
    add(holeLook, 1, 1.4, 'kept', mask, new Array(mask.length / 3).fill(0), new Array((mask.length / 3) * 2).fill(0), mask);
    for (const [spec, pieces] of /** @type {Array<[{out: number, in: number}, number]>} */ ([[FOOT, 72], [HUB_PAD, 48]])) {
      const ring = groundRing({ x: 0, z: 0 }, spec.out, THREAD_LIFT + 0.15, spec.in / spec.out, pieces);
      add(footLook, 1, 1.6, 'kept', ring, ringAcrossProfile(ring.length / 3), ringPerpProfile(pieces), ring);
    }
  }
  if (glide) glide.faded = [];
  const meshes = [...out.values()].sort((a, b) => a.order - b.order || a.opacity - b.opacity).map((d, i) => {
    const mesh = flat(V, d.points, d.color, d.opacity, d.order + i * 0.001, glide ? d.moved : undefined,
      { across: d.across, perp: d.perp, hi: d.hi, edge: d.edge, spec: d.spec, shine: d.shine, light: d.light });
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
