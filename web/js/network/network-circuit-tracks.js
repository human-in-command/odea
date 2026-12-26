// @ts-check

import { fadeAt } from './network-circuit-tidy-pure.js';
import { CIRCUIT_HUMAN, circuitRibbonOf, circuitShownTracks, circuitTrackWidth, dedupeTrackWays, ringAcrossProfile, ringPerpProfile, trackHeat, trackLift, trackOpacity } from './network-circuit-tracks-pure.js';
import { CIRCUIT_CROSS, CIRCUIT_GOLD_EDGE_DARK, CIRCUIT_GOLD_HOT, CIRCUIT_GOLD_LIGHT, CIRCUIT_GOLD_LIT, CIRCUIT_PROJECT_EDGE, CIRCUIT_SILVER_EDGE, CIRCUIT_SILVER_LIT, EDITORIAL_DARK_SLOTS } from './network-palette-pure.js';
import { SLOT_COLORS } from '../core/tints-pure.js';
import { lightSessionColor } from './network-view-colors-pure.js';
import { repoG5 } from './network-g5-facts.js';
import { THREAD_LIFT, groundRing } from './network-city-threads-pure.js';
import { ribbonOf, pieceOf, lengthOf } from './network-city-tracks-pure.js';
import { theHuman } from './network-city-rings.js';
import { paletteScene } from './network-palette.js';
import { shownOf } from './network-sieve.js';

const RING = { out: 7.4, in: 5.0, hole: 5.3 }, FOOT = { in: CIRCUIT_HUMAN * 1.63, out: CIRCUIT_HUMAN * 1.8 };
const OPEN = 1e5, BACK = { track: 0.07, ring: 0.15, hole: 0.3 };

export const reveal = { value: OPEN }, glided = { value: 0 };

const TRACK_VERTEX = `uniform float uK; attribute vec2 aMove, aPerp; attribute float aAcross;
  varying vec2 vG, vPerp; varying float vAcross; varying vec3 vView;
  void main(){ vec3 p=position+vec3(aMove.x,0.0,aMove.y)*uK; vG=p.xz; vPerp=aPerp; vAcross=aAcross; vView=cameraPosition-p;
    gl_Position=projectionMatrix*viewMatrix*vec4(p,1.0); }`;

const TRACK_FRAGMENT = `uniform float uR, uA, uShine, uLight; uniform vec3 uC, uHi, uEdge;
  varying vec2 vG, vPerp; varying float vAcross; varying vec3 vView;
  void main(){ float d=uR-length(vG); if(d<0.0) discard;
    vec3 trace=uC;
    if(uShine>0.01){
      float e=clamp(abs(vAcross),0.0,1.0), hasPerp=step(1e-4,dot(vPerp,vPerp));
      vec2 pDir=hasPerp>0.5?normalize(vPerp):vec2(0.0,1.0), tDir=vec2(-pDir.y,pDir.x);
      float tilt=(vAcross>=0.0?1.0:-1.0)*(smoothstep(0.0,0.52,e)*0.24+smoothstep(0.46,0.96,e)*0.72)*hasPerp;
      float along=dot(vG,tDir), brush=(sin(along*0.55+vAcross*14.0)*0.045+sin(along*1.45-vAcross*27.0)*0.025)*hasPerp;
      vec3 N=normalize(vec3(pDir.x*tilt+tDir.x*brush,1.0,pDir.y*tilt+tDir.y*brush)), V=normalize(vView);
      float NdotV=max(dot(N,V),0.04);
      vec3 L1=normalize(vec3(-0.56,0.72,0.41)), L2=normalize(vec3(0.66,0.46,-0.59));
      vec3 H1=normalize(L1+V), H2=normalize(L2+V), R=reflect(-V,N);
      float diff1=max(dot(N,L1),0.0), diff2=max(dot(N,L2),0.0);
      float NdotH1=max(dot(N,H1),0.0), NdotH2=max(dot(N,H2),0.0);
      float satin=pow(NdotH1,4.5)*0.78+pow(NdotH2,4.0)*0.52;
      float glint=pow(NdotH1,22.0)*0.95+pow(NdotH2,18.0)*0.70;
      float fresnel=pow(1.0-NdotV,2.6);
      float envBand=smoothstep(0.18,0.85,R.y)*(0.55+0.45*sin(R.x*3.4+R.z*2.6));
      float groove=smoothstep(0.62,1.0,e), shade=clamp(0.28+0.62*diff1+0.34*diff2,0.0,1.15);
      vec3 body=mix(uEdge,uC,clamp(shade*(1.0-0.58*groove),0.0,1.0));
      vec3 col=mix(body,uHi,clamp((satin*0.62+envBand*(0.28+0.42*fresnel))*uShine,0.0,0.92));
      col=mix(col,mix(uHi,vec3(1.0),0.58),clamp((glint+pow(NdotH1,10.0)*0.22*(1.0-groove))*uShine,0.0,1.0));
      trace=mix(col,uEdge*(uLight>0.5?0.82:0.72),groove*(0.45+0.25*(1.0-diff1))*uShine);
    }
    gl_FragColor=vec4(mix(vec3(1.0),trace,smoothstep(0.0,70.0,d)),uA*smoothstep(0.0,14.0,d));
    #include <colorspace_fragment>
  }`;

/** @param {any} V @param {number[]} points @param {any} color @param {number} opacity @param {number} order
 * @param {number[]} [moved] @param {{across?: number[], perp?: number[], hi?: any, edge?: any, shine?: number, light?: boolean}} [metal] */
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
      : new V.THREE.Color('#' + color.getHexString()).lerp(new V.THREE.Color('#ffffff'), light ? 0.46 : 0.65);
  const edge = mine ? new V.THREE.Color(light ? CIRCUIT_GOLD_LIGHT.edge : CIRCUIT_GOLD_EDGE_DARK)
    : cross ? new V.THREE.Color(light ? CIRCUIT_SILVER_EDGE.light : CIRCUIT_SILVER_EDGE.dark)
      : new V.THREE.Color('#' + color.getHexString()).lerp(new V.THREE.Color(light ? CIRCUIT_PROJECT_EDGE.light : CIRCUIT_PROJECT_EDGE.dark), 0.44);
  const shine = mine || cross ? (way < 0 ? 0.45 : 1.0) : (way < 0 ? 0.28 : 0.62);
  return { color, hi, edge, shine, light };
}

/** @param {any} g @param {any} V @param {{forward: (id: string) => number, said: (id: string) => number}} read @returns {any[]} */
export function circuitTracks(g, V, { forward, said }) {
  const P = paletteScene(), light = P.clair, me = theHuman(), tint = projectTints(g, V);
  const readCss = (/** @type {string} */ name) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  const paper = new V.THREE.Color(P.fond || readCss('--view-ground')), ringed = g.circuitRinged = new Set(), glide = g.circuitGlide;
  /** @type {Map<string, {color: any, hi: any, edge: any, shine: number, light: boolean, opacity: number, order: number, phase: string, points: number[], across: number[], perp: number[], moved: number[]}>} */ const out = new Map();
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
  const laidOut = glide ? glide.parts : [...g.cityBoard || []].map(([id, laid]) => ({ id, from: laid, phase: 'kept' }));
  /** @type {Array<{way: any[], width: number, priority: number, look: any, opacity: number, phase: string}>} */ const staticTracks = [];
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
    const shown = circuitShownTracks(laid.tracks, g.netEnds.get(id) || [], (e) => shownOf(e) > 0.5);
    if (!laid.pad && [...(g.netEnds.get(id) || [])].some((e) => shownOf(e) <= 0.5)) continue;
    const hub = glide ? hubFrom : g.cityHubs.get(id);
    for (const { track: t, trunk } of shown) {
      if (glide) {
        const end = to.tracks.find((/** @type {any} */ o) => o.end === t.end);
        const pts = trunk || t.points, nxt = trunk ? end?.drawn : end.points;
        const rb = ribbonOf(pts, width, THREAD_LIFT), prof = circuitRibbonOf(pts, width, THREAD_LIFT);
        const verts = rb.length / 3;
        const across = prof.across.length === verts ? prof.across : new Array(verts).fill(0);
        const perp = prof.perp.length === verts * 2 ? prof.perp : new Array(verts * 2).fill(0);
        add(look, opacity, 1, phase, rb, across, perp, nxt ? ribbonOf(nxt, width, THREAD_LIFT) : []);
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
      const pts = groundRing(hub, radius, lift, hollow, 28), verts = pts.length / 3;
      const prof = hollow > 0 ? ringAcrossProfile(verts) : new Array(verts).fill(0);
      const perp = hollow > 0 ? ringPerpProfile(28) : new Array(verts * 2).fill(0);
      add(lk, a, order, phase, pts, prof, perp, glide ? groundRing(hubTo, radius, lift, hollow, 28) : []);
    };
    ring({ color: paper, hi: paper, edge: paper, shine: 0, light }, way < 0 ? BACK.hole : 1, 2, RING.hole, THREAD_LIFT + 0.1, 0);
    ring(look, way < 0 ? BACK.ring : 1, 3, RING.out, THREAD_LIFT + 0.2, RING.in / RING.out);
  }
  if (!glide && staticTracks.length) {
    const deduped = dedupeTrackWays(staticTracks);
    const allClaimed = deduped.length ? deduped[0].claimed : [];
    for (const { item, ways } of deduped) {
      for (const w of ways) {
        const { points, across, perp } = circuitRibbonOf(w, item.width, THREAD_LIFT, allClaimed);
        if (points.length) add(item.look, item.opacity, 1, item.phase, points, across, perp, []);
      }
    }
  }
  if (me && shownOf(me.id) > 0.5) {
    const foot = groundRing({ x: 0, z: 0 }, FOOT.out, THREAD_LIFT, FOOT.in / FOOT.out, 72);
    const footLook = trackLook(V, light, true, false, 1, 1, trackGold());
    add(footLook, 1, 1, 'kept', foot, ringAcrossProfile(foot.length / 3), ringPerpProfile(72), foot);
  }
  if (glide) glide.faded = [];
  const meshes = [...out.values()].sort((a, b) => a.order - b.order || a.opacity - b.opacity).map((d, i) => {
    const mesh = flat(V, d.points, d.color, d.opacity, d.order + i * 0.001, glide ? d.moved : undefined,
      { across: d.across, perp: d.perp, hi: d.hi, edge: d.edge, shine: d.shine, light: d.light });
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
