
import { $, h } from '../core/core.js';
import { DA } from './network-style.js';
import { G5 } from './network-g5-pure.js';
import { G5_CAMERA } from './network-g5-facts.js';
import { forgetPalette, paletteScene } from './network-palette.js';
import { activateNode, cityHover, screenTarget } from './network-pointer.js';
import { adjustGleam, applyRendered, setScene, threeOf } from './network-render-switch.js';
import { backgroundTexture, forgetGleam } from './network-textures.js';
import { buildGeometries } from './network-geometries.js';
import { ensureToolbar, showRenderedInMenu } from './network-toolbar.js';
import { createSwipe, nextHostResize, rebuildState } from './network-pure.js';
import { disposeEditorialPbr, forgetMetalConfig } from './network-metal.js';
import { finishG5 } from './network-g5.js';
import { frameView } from './network-frame.js';
import { graph as sharedGraph } from './network-graph.js';
import { hideTip, placeTip } from './network-tips.js';
import { installForces } from './network-force-fields.js';
import { drawAgain, onRetry, recovery } from './network-recovery.js';
import { reportWebglContext } from './network-open-telemetry.js';
import { releaseArrival, verifyNew } from './network-arrival.js';
import { renderedName } from './network-renders.js';
import { startSceneLoop } from './network-loop.js';
import { updateCaption } from './network-caption.js';
import { nextTap, pressTap, releaseIsTap } from './network-tap-pure.js';
import { chooseRepoColor, plateUnder } from './network-repo-colors.js';

/** @typedef {import('./network-style-3d.js').Lib3d} Lib3d */
/**
 * @typedef {{ position: {x: number, y: number, z: number}, target: {x: number, y: number, z: number}, userMoved: boolean }} KeptView
 */
/**
 * @typedef {{
 *   ok: boolean | null,
 *   G: Lib3d,
 *   V: Lib3d,
 *   geo: { socle?: Lib3d } | null,
 *   bloom?: Lib3d,
 *   output?: Lib3d,
 *   framed?: boolean,
 *   cadrageProvisoire?: boolean,
 *   glissement?: ReturnType<typeof createSwipe>,
 *   dragging?: boolean,
 *   userMoved?: boolean,
 *   interacting?: boolean,
 *   epingles: Set<string>,
 *   mobiles: Set<string>,
 *   legendDepotsSig?: string | null,
 *   icones?: Map<string, Lib3d>,
 *   anneauH?: Map<string, Lib3d>,
 *   geoCol?: Lib3d,
 *   depots?: Map<string, { grp: Lib3d, rings: Lib3d[], el?: HTMLElement | null }>,
 *   ilesSig?: string | null,
 *   dernieresSessions?: Array<import('../../../tests/front/types/api.generated.js').UiOverviewSession>,
 *   hostSize?: { w: number, h: number } | null,
 *   sceneEls?: Element[],
 *   keptView?: KeptView | null,
 *   boucle?: { arreter: () => void } | null,
 *   nodes: Map<string, Lib3d>,
 *   links: Map<string, Lib3d>,
 *   aviz: Map<string, unknown>,
 *   hviz: Map<string, unknown>,
 *   tviz: Map<string, unknown>,
 *   sig?: unknown,
 *   decision?: unknown,
 *   redim?: boolean,
 *   fondT?: ReturnType<typeof setTimeout>,
 *   fitT?: ReturnType<typeof setTimeout>,
 *   host?: HTMLElement | null,
 * }} InitGraph
 */

/** @type {InitGraph} */
const graph = /** @type {InitGraph} */ (/** @type {unknown} */ (sharedGraph));

/**
 * A canvas left behind by a rebuild still reports its own forced loss: only the live one counts.
 *
 * @param {Lib3d} G
 * @param {HTMLCanvasElement} canvas
 */
function watchContext(G, canvas) {
  const live = () => graph.G === G;
  canvas.addEventListener('webglcontextlost', (ev) => {
    if (!live()) return;
    ev.preventDefault();
    reportWebglContext('webgl_context_lost');
    recovery.send('lose');
  });
  canvas.addEventListener('webglcontextrestored', () => {
    if (!live()) return;
    reportWebglContext('webgl_context_restored');
    setTimeout(() => {
      if (!live()) return;
      recovery.send('restore');
      rebuildScene();
    }, 0);
  });
}

/**
 * @param {Lib3d} V
 * @param {HTMLElement} host
 */
function createGraph(V, host) {
  const G = V.ForceGraph3D({ controlType: 'orbit' })(host)
    .showNavInfo(false)
    // Suppress library HTML tooltip; custom tooltip renders role safely.
    .nodeLabel(() => '')
    .linkLabel(() => '')
    .backgroundColor(paletteScene().fond);
  const size = () => [host.clientWidth || 800, host.clientHeight || 500];
  const [w0, h0] = size();
  G.width(w0).height(h0);
  const canvas = G.renderer?.()?.domElement;
  if (canvas) watchContext(G, canvas);
  const compose = G.postProcessingComposer();
  // MSAA on offscreen targets prevents 1 px solid lines from breaking into dashes.
  compose.renderTarget1.samples = compose.renderTarget2.samples = 4;
  graph.bloom = new V.UnrealBloomPass(new V.THREE.Vector2(w0, h0), 0.35, 0.4, 0.6);
  compose.addPass(graph.bloom);
  const output = new V.OutputPass();
  compose.addPass(output);
  graph.output = output;
  {
    adjustGleam(setScene(G, V));
  }
  return { G, w0, h0 };
}

/**
 * @param {Lib3d} G
 */
function bindSceneCallbacks(G) {
  G.nodeThreeObject(threeOf)
    .nodeThreeObjectExtend(false)
    .linkVisibility(false)
    .linkCurvature(0)
    // Frame after simulation settles and restore unbounded cooldownTicks (0 stops filing early).
    .onEngineStop(() => {
      G.cooldownTicks(Infinity);
      if (finishG5()) return;
      if (!graph.framed) frameView();
      else if (graph.cadrageProvisoire) frameView(false, 400);
      graph.cadrageProvisoire = false;
      releaseArrival(); verifyNew();
    });
}

function installSwipeEnd() {
  const swipingEnd = () => setTimeout(() => graph.glissement?.fin(), 0);
  window.addEventListener('pointerup', swipingEnd, true);
  window.addEventListener('pointercancel', swipingEnd, true);
  window.addEventListener('blur', swipingEnd);
}

/**
 * @param {Lib3d} G
 * @param {() => void} replay
 */
function installSwipeGuards(G, replay) {
  // Force dragging=false via pointerup/blur/timeout fallback so missed drag-ends never stall rebuilds.
  graph.glissement = createSwipe({
    garde: 10000,
    minuterie: { setTimeout: (f, ms) => setTimeout(f, ms), clearTimeout: (t) => clearTimeout(t) },
    surFin: () => {
      graph.dragging = false;
      setTimeout(replay, 0);
    },
  });
  G.onNodeDrag(() => { graph.userMoved = true; graph.dragging = true; graph.glissement?.debut(); });
  // Re-pin dragged node since ForceGraph releases fixity on drag end.
  G.onNodeDragEnd((/** @type {{ id: string, x?: number, y?: number, z?: number, fx?: number, fy?: number, fz?: number } | null | undefined} */ n) => {
    if (n && n.x !== undefined) { n.fx = n.x; n.fy = n.y; n.fz = n.z; }
    if (n) { graph.epingles.delete(n.id); graph.mobiles.delete(n.id); }
    graph.glissement?.fin();
  });
}

/**
 * @param {Lib3d} G
 */
function placeCamera(G) {
  G.camera().fov = G5_CAMERA.fov; G.camera().updateProjectionMatrix();
  const el = G5_CAMERA.elevation * Math.PI / 180;
  G.cameraPosition({ x: 0, y: Math.sin(el) * 1600, z: Math.cos(el) * 1600 }, { x: 0, y: 60, z: 0 }, 0);
}

/**
 * @param {Lib3d} G
 */
function setupControls(G) {
  const controls = G.controls();
  controls.autoRotate = false;
  // Clamp polar angle so camera never flips overhead or dips below ground.
  controls.minPolarAngle = G5_CAMERA.polarMin;
  controls.maxPolarAngle = G5_CAMERA.polarMax;
  controls.enableDamping = true; controls.dampingFactor = 0.12;
  graph.interacting = false;
  controls.addEventListener('start', () => {
    graph.interacting = true;
    graph.userMoved = true;
  });
  controls.addEventListener('end', () => {
    graph.interacting = false;
    verifyNew();
  });
}

export function forgetDrawn() {
  forgetPalette();
  forgetMetalConfig();
  forgetGleam();
  graph.legendDepotsSig = null;
  if (graph.icones) { for (const t of graph.icones.values()) t.dispose(); graph.icones.clear(); }
  if (graph.anneauH) { for (const g of graph.anneauH.values()) g.dispose(); graph.anneauH.clear(); }
  delete graph.geoCol;
  if (graph.depots && graph.G) {
    const sc = graph.G.scene();
    for (const v of graph.depots.values()) {
      sc.remove(v.grp);
      v.rings.forEach((r) => { if (r.geometry) r.geometry.dispose(); if (r.material) r.material.dispose(); });
      if (v.el) v.el.remove();
    }
    graph.depots.clear();
  }
  graph.ilesSig = null;
}

function disposeScene() {
  const G = graph.G;
  if (!G) return;
  const at = G.camera().position, to = G.controls().target;
  graph.keptView = graph.framed
    ? { position: { x: at.x, y: at.y, z: at.z }, target: { x: to.x, y: to.y, z: to.z }, userMoved: !!graph.userMoved }
    : null;
  graph.boucle?.arreter();
  graph.boucle = null;
  clearTimeout(graph.fondT);
  clearTimeout(graph.fitT);
  G.pauseAnimation();
  disposeEditorialPbr(G);
  forgetDrawn();
  const renderer = G.renderer?.();
  G._destructor?.();
  renderer?.dispose?.();
  renderer?.forceContextLoss?.();
  for (const el of graph.sceneEls || []) el.remove();
  graph.G = null;
  graph.hostSize = null;
  for (const n of graph.nodes.values()) delete n.__threeObj;
  for (const l of graph.links.values()) delete l.__lineObj;
  graph.aviz.clear(); graph.hviz.clear(); graph.tviz.clear();
  graph.sig = undefined;
  graph.decision = rebuildState();
}

function rebuildScene() {
  disposeScene();
  graph.redim = true;
  drawAgain();
}

function installThemeFollow() {
  addEventListener('odea:theme', () => {
    forgetDrawn();
    if (graph.geo && graph.geo.socle && graph.V) {
      graph.geo.socle.dispose();
      const socle = /** @type {{ socle: number }} */ (DA).socle;
      graph.geo.socle = new graph.V.THREE.PlaneGeometry(G5.columnRadius * 2 * socle, G5.columnRadius * 2 * socle).rotateX(-Math.PI / 2);
    }
    if (graph.G) {
      graph.G.backgroundColor(paletteScene().fond)
        .linkVisibility(false)
        .linkCurvature(0);
    }
    applyRendered(renderedName());
    updateCaption(graph.dernieresSessions || []);
  });
}

/**
 * @param {HTMLElement} host
 * @param {number} w0
 * @param {number} h0
 */
function installResizeFollow(host, w0, h0) {
  // ResizeObserver tracks panel box changes without window.resize (toggle hidden, sidebar growth).
  const adjust = () => {
    const step = nextHostResize(graph.hostSize, host.clientWidth, host.clientHeight, { w: w0, h: h0 });
    if (!step.apply || !step.size || !graph.G) return;
    graph.hostSize = step.size;
    graph.G.width(step.size.w).height(step.size.h);
    if (!step.reframe) return;
    clearTimeout(graph.fondT);
    graph.fondT = setTimeout(() => { if (graph.G) graph.G.scene().background = backgroundTexture(graph.V); }, 200);
    clearTimeout(graph.fitT);
    graph.fitT = setTimeout(() => frameView(false, 150), 250);
  };
  new ResizeObserver(adjust).observe(host);
  window.addEventListener('resize', adjust);
}

function installTipFollow() {
  const wrap = $('#graph-wrap');
  const tip = $('#gtip');
  wrap.addEventListener('pointermove', (/** @type {PointerEvent} */ ev) => {
    if (ev.pointerType === 'mouse' && !ev.buttons) cityHover(ev.clientX, ev.clientY);
    if (tip.hidden) return;
    placeTip(ev.clientX, ev.clientY);
  });
  // Keep tap-opened tooltip visible on touch lift; only mouse leave hides it.
  wrap.addEventListener('pointerleave', (/** @type {PointerEvent} */ ev) => {
    if (ev.pointerType !== 'mouse') return;
    cityHover(null, null);
    hideTip();
  });
}

/**
 * Custom tap/double-tap avoids native dblclick limits on touch, overlays, and mouse tremor.
 * @param {HTMLElement} host
 */
function installTapGestures(host) {
  /** @type {{ down: ReturnType<typeof pressTap>, target: ReturnType<typeof screenTarget>, plate: ReturnType<typeof plateUnder>, last: ReturnType<typeof nextTap>['last'], active: Set<number> }} */
  const tape = { down: null, target: null, plate: null, last: null, active: new Set() };
  const forget = (/** @type {PointerEvent} */ ev) => tape.active.delete(ev.pointerId);
  window.addEventListener('pointerup', forget, true);
  window.addEventListener('pointercancel', forget, true);
  host.addEventListener('pointerdown', (/** @type {PointerEvent} */ ev) => {
    tape.active.add(ev.pointerId);
    tape.down = pressTap(tape.active.size, ev);
    tape.plate = tape.down ? plateUnder(ev.clientX, ev.clientY) : null;
    tape.target = tape.down && !tape.plate ? screenTarget(ev.clientX, ev.clientY, ev.pointerType !== 'mouse') : null;
  }, true);
  const release = (/** @type {PointerEvent} */ ev) => {
    const isTap = releaseIsTap(tape.down, ev);
    tape.down = null;
    if (!isTap) return;
    if (tape.plate) { if (ev.type === 'pointerup') chooseRepoColor(tape.plate, ev.clientX, ev.clientY); return; }
    onTape(tape.target, ev);
  };
  host.addEventListener('pointerup', release, true);
  host.addEventListener('pointercancel', release, true);
  // Measure double-tap delay from event timestamps so slow frames do not split a double-click.
  const onTape = (/** @type {ReturnType<typeof screenTarget>} */ n, /** @type {PointerEvent} */ ev) => {
    const next = nextTap(tape.last, n, ev);
    tape.last = next.last;
    activateNode(n, next.double, ev);
  };
}

let followInstalled = false;

/**
 * @param {HTMLElement} host
 * @param {number} w0
 * @param {number} h0
 */
function installFollowers(host, w0, h0) {
  if (followInstalled) return;
  followInstalled = true;
  installSwipeEnd();
  installThemeFollow();
  window.addEventListener('beforeunload', () => disposeEditorialPbr(graph.G));
  installResizeFollow(host, w0, h0);
  installTipFollow();
  installTapGestures(host);
}

/**
 * @param {Lib3d} G
 */
function restoreView(G) {
  const kept = graph.keptView;
  if (!kept) return;
  graph.userMoved = kept.userMoved;
  G.cameraPosition(kept.position, kept.target, 0);
  graph.keptView = null;
}

function refuse() {
  graph.ok = false;
  onRetry('refused', drawAgain);
  recovery.send('refuse');
}

/**
 * @param {() => void} replay
 */
export function initGraph(replay) {
  const V = /** @type {Window & { AgoraVendor3D?: Lib3d }} */ (window).AgoraVendor3D;
  if (!V) { refuse(); return; }
  graph.V = V;
  buildGeometries(V);
  const host = $('#scene');
  graph.host = host;
  const before = new Set(host.children);
  const added = () => [...host.children].filter((el) => !before.has(el));
  let made;
  try {
    made = createGraph(V, host);
  } catch (e) {
    for (const el of added()) el.remove();
    refuse();
    return;
  }
  const { G, w0, h0 } = made;
  graph.sceneEls = added();
  bindSceneCallbacks(G);
  installForces(G);
  graph.userMoved = false;
  installSwipeGuards(G, replay);
  placeCamera(G);
  G.enableNodeDrag(false);
  // Screen-space hover in cityHover avoids 20 Hz raycasting across thousands of objects.
  G.enablePointerInteraction(false);
  graph.G = G;
  onRetry('stuck', rebuildScene);

  setupControls(G);
  restoreView(G);
  ensureToolbar((/** @type {string} */ name) => applyRendered(name, replay));
  installFollowers(host, w0, h0);
  startSceneLoop();
}
