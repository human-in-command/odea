/*
 * Odea v2 — the user's interface, network-city-threads.js:
 * the threads of the city in the scene: rings and lines on the ground, messages as lit pieces
 * of those lines. Owner of those objects (`graph.cityLines`, `graph.cityMessages`) and of the
 * threads shown (`graph.cityShown`).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { releaseLater } from './network-release.js';
import { CITY_WIDTHS } from './network-city-places-pure.js';
import { CITY_CLOSE_PX } from './network-labels-pure.js';
import { G5 } from './network-g5-measures-pure.js';
import { humanThread } from './network-forces.js';
import { MESSAGE_LIFT, THREAD_LIFT, crossingThreads, groundLine, groundRing, fittedRadius,
  leastWidth, messageSpan, threadShown } from './network-city-threads-pure.js';
import { graph } from './network-graph.js';
import { linkMaterial, linkWidth, livelinessOf } from './network-links.js';
import { linkShown, shownOf } from './network-sieve.js';
import { livelinessState } from './network-pure.js';
import { colorsHuman, colorsThread, paletteScene } from './network-palette.js';
import { rendered } from './network-renders.js';
import { repoG5 } from './network-g5-facts.js';

/** The radius of the ring of a thread, in scene units, and its least radius on screen. */
const RING = 7, RING_PX = 4;
/**
 * The ring under a human; how long the foot of a column stays lit, and how near a message lights
 * it: a message slows down as it lands, so only its very end counts.
 */
const HUMAN_RING = 11, ARRIVAL_MS = 900, ARRIVING = 0.01;

/** @param {any} scene @param {any[]|null|undefined} meshes */
function discard(scene, meshes) {
  for (const m of meshes || []) {
    scene.remove(m);
    m.geometry.dispose();
    releaseLater(m.material);
  }
}

/**
 * A mesh of flat triangles that neither hides nor catches the pointer.
 *
 * @param {any} V @param {number[]} points @param {any} color @param {number} opacity
 * @param {number} order
 */
function flat(V, points, color, opacity, order) {
  const geometry = new V.THREE.BufferGeometry();
  geometry.setAttribute('position', new V.THREE.Float32BufferAttribute(points, 3));
  const mesh = new V.THREE.Mesh(geometry, new V.THREE.MeshBasicMaterial({ color, opacity,
    transparent: true, depthWrite: false, side: V.THREE.DoubleSide }));
  mesh.raycast = () => {};
  mesh.renderOrder = order;
  return mesh;
}

/**
 * Which threads show now: see `threadShown`.
 *
 * @param {any} g @param {any} cam @param {number} hPx @param {number} tanH @param {any} pv
 */
function shownThreads(g, cam, hPx, tanH, pv) {
  const lines = /** @type {any[]} */ ([...g.links.values()]);
  const crossing = crossingThreads(lines.map((l) => ({ thread: l.target.id,
    repo: l.source.sess ? repoG5(l.source.sess) : null })));
  const shown = new Set();
  // a ring goes with the columns it joins when the filter hides them all
  const joined = new Set(lines.map((l) => l.target.id));
  const reached = new Set(lines.filter((l) => linkShown(l) > 0).map((l) => l.target.id));
  const written = new Set(lines.filter((l) => l.source.humain && !l.membre).map((l) => l.target.id));
  for (const v of g.tviz.values()) {
    if (joined.has(v.n.id) && !reached.has(v.n.id)) continue;
    pv.set(v.n.x, v.n.y, v.n.z);
    const px = RING * hPx / (Math.max(1, pv.distanceTo(cam.position)) * tanH);
    if (threadShown({ human: written.has(v.n.id), active: livelinessState(livelinessOf(v.n.fil)) === 'actif',
      crossing: crossing.has(v.n.id), close: px >= CITY_CLOSE_PX,
      picked: !!(g.nbrs && g.nbrs.has(v.n.id)), passing: !!(g.passing && g.passing.has(v.n.id)) })) {
      shown.add(v.n.id);
    }
  }
  return shown;
}

/**
 * The lines and rings to draw, gathered by color and opacity so each lot is drawn at once.
 *
 * @param {any} g @param {any} cam @param {number} hPx @param {number} tanH @param {any} pv
 */
function lots(g, cam, hPx, tanH, pv) {
  const out = new Map();
  const add = (/** @type {string} */ color, /** @type {number} */ opacity, /** @type {number[]} */ points) => {
    const key = `${color}|${opacity.toFixed(3)}`;
    if (!out.has(key)) out.set(key, { color, opacity, points: [] });
    out.get(key).points.push(...points);
  };
  // one least width for the whole view
  const thin = leastWidth(cam.position.distanceTo(g.G.controls().target) * tanH / hPx);
  for (const l of g.links.values()) {
    const a = l.source, b = l.target;
    if (!g.cityShown.has(b.id) || !Number.isFinite(a.x) || !Number.isFinite(b.x) || linkShown(l) <= 0) continue;
    linkMaterial(l);   // leaves in `l.__mat` what a line wears now: hover, replay, filter
    // on a light ground a faint gold reads grey
    const gold = paletteScene().clair && humanThread(l) && !g.hlNode && !l.__absent;
    add(l.__mat.col, gold ? Math.max(l.__mat.op, 0.85) : l.__mat.op, groundLine(a, b, Math.max(1, linkWidth(l), l.membre ? thin * 0.8 : thin), THREAD_LIFT, !!l.membre));
  }
  // a human stands above the ground: a gold ring marks where their threads start from
  for (const v of g.hviz.values()) {
    if (Number.isFinite(v.n.x) && shownOf(v.n.id) > 0) add(colorsHuman(v.n).a, v.dim ? 0.15 : 0.95, groundRing(v.n, HUMAN_RING, THREAD_LIFT));
  }
  for (const [id, until] of g.arrivals || []) {
    const n = g.nodes.get(id), left = until - performance.now();
    if (!n || left <= 0) { g.arrivals.delete(id); continue; }
    const radius = G5.rayonColonne * CITY_WIDTHS[n.__rank || 0] * 2.2;
    // by quarters, so that a fading ring is not redrawn at each frame
    add(paletteScene().electron.tete, Math.ceil(left / ARRIVAL_MS * 4) / 4, groundRing(n, radius, MESSAGE_LIFT, 0.84));
  }
  const rings = [...g.tviz.values()].filter((v) => g.cityShown.has(v.n.id)).map((v) => v.n);
  for (const v of g.tviz.values()) {
    if (!g.cityShown.has(v.n.id) || !Number.isFinite(v.n.x)) continue;
    pv.set(v.n.x, v.n.y, v.n.z);
    const least = RING_PX * Math.max(1, pv.distanceTo(cam.position)) * tanH / hPx;
    const color = colorsThread(livelinessState(livelinessOf(v.n.fil))).aretes;
    add(color, v.dim ? 0.15 : 0.95, groundRing(v.n, fittedRadius(v.n, rings, Math.max(RING, least), RING / 2), THREAD_LIFT));
  }
  return [...out.values()];
}

/**
 * Draws the threads of the city on the ground, each frame; in another rendering, takes away
 * what the city had drawn.
 *
 * @param {any} cam @param {number} hPx @param {number} tanH
 */
export function drawCityThreads(cam, hPx, tanH) {
  const g = /** @type {any} */ (graph), V = g.V, scene = g.G && g.G.scene();
  if (!scene) return;
  if (!rendered().city || rendered().forest) {
    if (!g.cityShown) return;
    if (g.cityLines) discard(scene, g.cityLines);
    if (g.cityMessages) discard(scene, g.cityMessages);
    g.cityLines = g.cityMessages = g.cityShown = null;
    g.cityLinesSig = '';
    for (const v of g.tviz.values()) v.edges.visible = true;
    return;
  }
  const pv = new V.THREE.Vector3();
  g.cityShown = shownThreads(g, cam, hPx, tanH, pv);
  for (const v of g.tviz.values()) v.edges.visible = false;   // the ring stands for the diamond
  const draw = lots(g, cam, hPx, tanH, pv);
  const sig = [paletteScene().version, ...draw.map((d) => [d.color, d.opacity, d.points.length,
    Math.round(d.points.reduce((/** @type {number} */ sum, /** @type {number} */ p, /** @type {number} */ i) => sum + p * ((i % 7) + 1), 0))].join(':'))].join('|');
  if (sig === g.cityLinesSig) return;
  g.cityLinesSig = sig;
  discard(scene, g.cityLines);
  g.cityLines = draw.map((/** @type {any} */ d) => flat(V, d.points, d.color, d.opacity, 1));
  for (const m of g.cityLines) scene.add(m);
}

/**
 * The messages on their way, as lit pieces of their lines; their threads show meanwhile.
 *
 * @param {{lien: string, sens: string, p: number, trainee: number[], invite?: boolean}[]} active
 */
export function drawCityMessages(active) {
  const g = /** @type {any} */ (graph), V = g.V, scene = g.G.scene();
  discard(scene, g.cityMessages);
  g.cityMessages = [];
  g.passing = new Set();
  const P = paletteScene();
  for (const x of active) {
    const l = g.links.get(x.lien);
    const a = l && l.source, b = l && l.target;
    if (!a || !b || !Number.isFinite(a.x) || !Number.isFinite(b.x) || linkShown(l) < 1) continue;
    g.passing.add(b.id);
    // a delivery ends at the participant: the foot of their column lights up
    if (x.sens === 'livraison' && x.p < ARRIVING) {
      if (!g.arrivals) g.arrivals = new Map();
      g.arrivals.set(a.id, performance.now() + ARRIVAL_MS);
    }
    const [from, to] = messageSpan(x.p, x.trainee.length ? x.trainee[x.trainee.length - 1] : x.p);
    const at = (/** @type {number} */ q) => ({ x: a.x + (b.x - a.x) * q, z: a.z + (b.z - a.z) * q });
    const points = groundLine(at(from), at(to), 2 + 1.5 * linkWidth(l), MESSAGE_LIFT);
    if (!points.length) continue;
    const E = x.invite ? P.invite.electron : P.electron;
    const mesh = flat(V, points, E.tete, 0.95, 2);
    g.cityMessages.push(mesh);
    scene.add(mesh);
  }
}
