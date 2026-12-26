
import { lotsOf, lotsSignature } from './network-city-batches-pure.js';
import { CITY_HEIGHT } from './network-city-places-pure.js';
import { CIRCUIT_LEVELS, circuitTowers, moveCircuitTowers } from './network-circuit-towers.js';
import { lightSessionColor } from './network-view-colors-pure.js';
import { CIRCUIT_GOLD_HOT, EDITORIAL_DARK_SLOTS } from './network-palette-pure.js';
import { SLOT_COLORS } from '../core/tints-pure.js';
import { pastWarmth } from './network-city-past.js';
import { liveCircuit } from './network-circuit-life.js';
import { cacheWarmth, outputRate, rise, risesForView } from './network-city-rise-pure.js';
import { cacheLifetimeMinutes } from './network-signs-pure.js';
import { births, clearLineage, drawLine, drawSparks } from './network-city-lineage.js';
import { isHibernatedSession } from '../sessions/warm-hibernate-pure.js';
import { readCurves } from './network-curves.js';
import { closeFace } from './network-face.js';
import { closeForestNew } from './network-forest-scene.js';
import { faceFrame, faceOn, forestCopies } from './network-forest.js';
import { repoG5 } from './network-g5-facts.js';
import { NO_REPOSITORY } from './network-g5-measures-pure.js';
import { glows, towers } from './network-city-towers.js';
import { REDUCED, colorsHuman, paletteScene } from './network-palette.js';
import { G5 } from './network-g5-measures-pure.js';
import { drawForestMarks, forgetTexts, free, turnScale } from './network-forest-marks.js';
import { graph } from './network-graph.js';
import { rendered } from './network-renders.js';
import { replaySlice } from './network-pure.js';
import { replayCut } from './network-timeline.js';
import { filteredWindow } from './network-view-state.js';

/**
 * @param {any} v @param {any} mesh
 */
function copyOf(v, mesh) {
  const m = mesh.material, wasLotted = !!m.userData.lotted;
  m.visible = false; // hidden from direct draw; rendered via batched lot
  m.userData.lotted = true;
  if (!mesh.visible || v.veiled || !v.grp.visible || !Number.isFinite(v.n.x)) return null;
  return { x: v.n.x, y: (v.n.y || 0) + mesh.position.y, z: v.n.z, w: mesh.scale.x, h: mesh.scale.y,
    color: m.color, opacity: m.opacity, wasLotted };
}

/** @param {any} scene @param {any} lot */
function discard(scene, lot) {
  for (const o of lot.objects) free(scene, o);
}

function shapeOf(/** @type {any} */ geometry) {
  if (!geometry.userData.flat) {
    const flat = geometry.index ? geometry.toNonIndexed() : geometry;
    geometry.userData.flat = { position: flat.attributes.position.array, uv: flat.attributes.uv?.array || null };
  }
  return geometry.userData.flat;
}

/**
 * @param {any} g @param {any} V @param {any} scene @param {string} kind @param {any} geometry
 * @param {import('./network-city-batches-pure.js').Copy[]} copies
 * @param {{object: (buffer: any, look: any) => any}} make
 */
function draw(g, V, scene, kind, geometry, copies, make) {
  const sig = lotsSignature(copies);
  const had = g.columnLots.get(kind);
  if (had?.sig === sig) return;
  if (had) discard(scene, had);
  const shape = shapeOf(geometry);
  const objects = lotsOf(shape.position, null, copies).map((lot) => {
    const buffer = new V.THREE.BufferGeometry();
    buffer.setAttribute('position', new V.THREE.BufferAttribute(lot.position, 3));
    buffer.setAttribute('color', new V.THREE.BufferAttribute(lot.color, 3));
    if (lot.uv) buffer.setAttribute('uv', new V.THREE.BufferAttribute(lot.uv, 2));
    const object = make.object(buffer, { vertexColors: true, transparent: true, depthWrite: false,
      opacity: lot.opacity });
    object.raycast = () => {};
    scene.add(object);
    return object;
  });
  g.columnLots.set(kind, { sig, objects });
}

const TOWERS = ['solid', 'fading', 'outline', 'glow'], WIDER = 1.1;
const CIRCUIT_TOWERS = CIRCUIT_LEVELS.flatMap((level) => [`circuit-${level}`, `circuit-${level}-glass`]);
const SUN = 75;

function clearTowers(/** @type {any} */ g, /** @type {any} */ scene) {
  for (const kind of [...TOWERS, ...CIRCUIT_TOWERS]) {
    if (g.columnLots.has(kind)) discard(scene, g.columnLots.get(kind));
    g.columnLots.delete(kind);
  }
}

function raise(/** @type {any[]} */ objects, /** @type {any[]} */ items, /** @type {boolean} */ moves) {
  for (const o of objects) {
    const size = o.geometry.attributes.iSize, run = o.geometry.attributes.iRun;
    items.forEach((s, i) => {
      const r = s.warm ? -2 : moves ? s.run : -1;
      if (run.array[i] !== r) { run.array[i] = r; run.needsUpdate = true; }
      if (Math.abs(size.array[i * 2 + 1] - s.h) < 0.02) return;
      size.array[i * 2 + 1] = s.h;
      size.needsUpdate = true;
    });
  }
}

function projectColor(/** @type {any} */ V, /** @type {any} */ sess, /** @type {any} */ themed, /** @type {string[]|null} */ slots) {
  return new V.THREE.Color((slots && sess && lightSessionColor(sess, slots)) || themed);
}

function drawCircuit(/** @type {any} */ g, /** @type {any} */ V, /** @type {any} */ scene, /** @type {any[]} */ towers) {
  const P = paletteScene();
  const paper = P.fond || getComputedStyle(document.documentElement).getPropertyValue('--view-ground').trim();
  for (const kind of CIRCUIT_TOWERS) {
    const items = towers.filter((s) => kind === `circuit-${s.level}${s.glass ? '-glass' : ''}`);
    const sig = P.version + items.map((s) => `${s.r.toFixed(1)},${s.color.getHex()}`).join('|');
    const had = g.columnLots.get(kind);
    let objects = had?.objects;
    if (had?.sig !== sig) {
      if (had) discard(scene, had);
      objects = items.length ? [circuitTowers(V.THREE, items, { glass: items[0].glass, light: P.clair, paper })] : [];
      for (const o of objects) scene.add(o);
      g.columnLots.set(kind, { sig, objects });
    }
    for (const o of objects) moveCircuitTowers(o, items);
  }
}

function drawTowers(/** @type {any} */ g, /** @type {any} */ V, /** @type {any} */ scene, /** @type {any[]} */ columns) {
  const P = paletteScene(), light = P.clair, rest = new V.THREE.Color(P.repos);
  const round = !!rendered().circuit;
  const slots = !(round && light) ? null : P.editorial ? EDITORIAL_DARK_SLOTS : SLOT_COLORS;
  const visible = columns.filter((c) => c.shaft);
  const switched = !!g.wasForest || (visible.length > 0 && visible.every((c) => !c.shaft.wasLotted));
  g.wasForest = false;
  const view = risesForView(g.towerRises, { forest: false, round, wasRound: g.roundTowers, switched, snap: !!g.towerSnap, gliding: true });
  g.towerRises = view.rises;
  g.towerSnap = view.snap;
  if (g.roundTowers !== round) { clearTowers(g, scene); g.roundTowers = round; }
  /** @type {any[]} */ const circuit = [];
  /** @type {any[]} */ const solid = [];
  /** @type {any[]} */ const fading = [];
  /** @type {any[]} */ const outline = [];
  /** @type {any[]} */ const glow = [];
  const now = performance.now() / 1000, still = REDUCED || replayCut() !== null;
  /** @type {Map<string, import('./network-city-rise-pure.js').Rise>} */ const rises = new Map();
  readCurves(); // tokens of the last hour, throttled to once per minute
  const slice = /** @type {any} */ (replayCut() === null ? null : replaySlice(filteredWindow(), replayCut(), Date.now()));
  const then = slice ? Math.min(slice.finMs, Date.now()) : null;
  const stand = columns.filter((c) => c.shaft && c.v.n.sess).map((c) => ({ id: c.v.n.id, sess: c.v.n.sess, x: c.shaft.x, z: c.shaft.z }));
  const unborn = births(g, stand, now);
  /** @type {Map<string, {sess: any, x: number, z: number, h: number}>} */ const heads = new Map();
  const colorOf = (/** @type {any} */ v, /** @type {any} */ shaft) =>
    projectColor(V, repoG5(v.n) === NO_REPOSITORY ? null : v.n.sess, g.repoTints?.get(repoG5(v.n)) || shaft.color, slots);
  if (round) {
    const lived = liveCircuit(g, columns, { then, still: REDUCED || replayCut() !== null, light, V, unborn, colorOf });
    circuit.push(...lived.towers);
    glow.push(...lived.glows);
    for (const { v, shaft } of columns) {
      if (shaft && v.n.sess) heads.set(v.n.id, { sess: v.n.sess, x: shaft.x, z: shaft.z, h: v.n.y });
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
    const up = rise(had, { read: waits ? 0 : shaft.h, rate: outputRate(g.courbes?.get(s?.session_id)),
      now, start: Math.abs(shaft.x * 0.013 + shaft.z * 0.029) % 1, still: still || !!g.towerSnap });
    rises.set(v.n.id, up);
    if (s) heads.set(v.n.id, { sess: s, x: shaft.x, z: shaft.z, h: up.h });
    const at = { x: shaft.x, z: shaft.z, r: G5.columnRadius * shaft.w * WIDER, h: up.h, run: up.run };
    if (lit) {
      solid.push({ ...at, color: shaft.color, fill: 1, edge: 0.9, lift: 1 });
      glow.push({ x: at.x, y: 1.5, z: at.z, size: at.r * 2 + 37, flat: true, color: shaft.color, opacity: 0.6 });
      glow.push({ x: at.x, y: Math.round(at.h / 3) * 3 + 2, z: at.z, size: at.r * 1.4 + 24, flat: false, color: shaft.color, opacity: light ? 0.3 : 0.42 });
      continue;
    }
    // Warm-cache tower stays solid/fading with still lights and no ground glow.
    const warm = !s || asleep || v.dim ? 0 : then !== null ? pastWarmth(s, then)
      : cacheWarmth(s.metrics?.measured_for || s.metrics?.measured_at, cacheLifetimeMinutes(s.agent_type), Date.now());
    // Warm towers keep project tint; cold towers blend toward resting grey.
    const own = warm > 0 ? new V.THREE.Color(g.repoTints?.get(repoG5(v.n)) || shaft.color) : shaft.color;
    if (warm >= 1) solid.push({ ...at, color: own, fill: 1, edge: 0.7, lift: 0.3, warm: true });
    else if (warm > 0) fading.push({ ...at, color: own, fill: 0.07 + 0.93 * warm, edge: 0.6, lift: 0.3 * warm, warm: true });
    else {
      // Cold towers render as glass; hibernated ones sit low.
      const share = v.dim ? 0.3 : 1;
      outline.push({ ...at, color: new V.THREE.Color(g.repoTints?.get(repoG5(v.n)) || shaft.color).lerp(rest, 0.28), lift: 0,
        fill: (asleep ? 0.08 : 0.07) * share, edge: (lead ? 0.55 : asleep ? 0.35 : 0.4) * share });
    }
  }
  for (const v of g.hviz.values()) {
    if (v.n.invite || v.n.teammate || !Number.isFinite(v.n.x)) continue;
    if (round) {
      glow.push({ x: v.n.x, y: 1.1, z: v.n.z, size: SUN, flat: true, color: new V.THREE.Color(CIRCUIT_GOLD_HOT), opacity: (v.dim ? 0.15 : 0.75) * (light ? 0.6 : 0.9) });
    } else {
      glow.push({ x: v.n.x, y: v.n.y, z: v.n.z, size: SUN, flat: false, color: new V.THREE.Color(colorsHuman(v.n).de), opacity: (v.dim ? 0.15 : 0.9) * (light ? 0.6 : 1) });
    }
  }
  g.towerRises = rises;
  g.towerSnap = risesForView(rises, { forest: false, round, wasRound: round, snap: !!g.towerSnap, gliding: anyGliding }).snap;
  if (round) drawCircuit(g, V, scene, circuit);
  drawLine(V, scene, round ? new Map() : heads);
  drawSparks(V, scene, now);
  const make = { solid: () => towers(V.THREE, solid, true, light), fading: () => towers(V.THREE, fading, false, light, true),
    outline: () => towers(V.THREE, outline, false, light),
    glow: () => glows(V.THREE, glow, P.additif) };
  const lots = { solid, fading, outline, glow };
  for (const kind of /** @type {('solid'|'fading'|'outline'|'glow')[]} */ (TOWERS)) {
    const sig = P.version + lots[kind].map((s) => [s.x, s.y || 0, s.z, s.r || s.size].map((q) => q.toFixed(1)).join() + s.color.getHex() + (s.fill ?? s.opacity).toFixed(2)).join('|');
    const had = g.columnLots.get(kind);
    let objects = had?.objects;
    if (had?.sig !== sig) {
      if (had) discard(scene, had);
      objects = lots[kind].length ? [make[kind]()] : [];
      for (const o of objects) scene.add(o);
      g.columnLots.set(kind, { sig, objects });
    }
    // Update tower heights and climb animation in place between lot rebuilds.
    if (kind !== 'glow') raise(objects, lots[kind], !REDUCED);
  }
}

export function drawColumnLots() {
  const g = /** @type {any} */ (graph), V = g.V, scene = g.G && g.G.scene();
  if (!scene) return;
  if (!g.columnLots) g.columnLots = new Map();
  const forest = !!rendered().forest;
  if (!forest) forgetTexts();
  /** @type {any[]} */ const columns = [];
  for (const v of g.aviz.values()) {
    if (!v.colonne) continue;
    columns.push({ v, shaft: copyOf(v, v.colonne), edge: copyOf(v, v.aretes) });
  }
  // Face view covers the scene; skip forest rendering while it is open.
  const face = forest && faceOn();
  if (face) faceFrame(columns.map((c) => c.v));
  else {
    closeFace();
    closeForestNew();
  }
  const grown = forest && !face ? forestCopies(columns.map((c) => c.v), !g.columnLots.has('stems')) : null;
  const stems = grown ? grown.copies : forest && !face ? null : [];
  if (grown || !forest || face) drawForestMarks(g, V, scene, grown);
  // Closed caps unlike stems so flat heads read as discs from above.
  if (!g.geo.head) {
    g.geo.head = new V.THREE.CylinderGeometry(G5.columnRadius, G5.columnRadius, 1, 8, 1).translate(0, -0.5, 0);
  }
  const heads = grown ? grown.heads : forest && !face ? null : [];
  if (heads) {
    draw(g, V, scene, 'heads', g.geo.head, heads, {
      object: (/** @type {any} */ buffer, /** @type {any} */ look) => new V.THREE.Mesh(buffer, new V.THREE.MeshBasicMaterial(look)) });
  }
  if (stems) {
    // Open untextured cylinder; column gradient would ring every segment.
    if (!g.geo.stem) {
      g.geo.stem = new V.THREE.CylinderGeometry(G5.columnRadius, G5.columnRadius, 1, 6, 1, true).translate(0, -0.5, 0);
    }
    draw(g, V, scene, 'stems', g.geo.stem, stems, {
      object: (/** @type {any} */ buffer, /** @type {any} */ look) => new V.THREE.Mesh(buffer, new V.THREE.MeshBasicMaterial(look)) });
  }
  if (forest && !face) turnScale(g);
  if (forest) {
    const view = risesForView(g.towerRises, { forest: true, round: !!rendered().circuit, wasRound: g.roundTowers });
    g.towerRises = view.rises;
    g.towerSnap = view.snap;
    g.wasForest = true;
    clearTowers(g, scene);
    clearLineage(scene);
  } else drawTowers(g, V, scene, columns);
}
