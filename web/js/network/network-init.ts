import { $, h } from '../core/core.ts';
import { DA } from './network-style.ts';
import { G5 } from './network-g5-pure.ts';
import { G5_CAMERA } from './network-g5-facts.ts';
import { forgetPalette, paletteScene } from './network-palette.ts';
import { activateNode, circuitHover, screenTarget } from './network-pointer.ts';
import { adjustGleam, applyRendered, setScene, threeOf } from './network-render-switch.ts';
import { backgroundTexture, forgetGleam } from './network-textures.ts';
import { buildGeometries } from './network-geometries.ts';
import { ensureToolbar, showRenderedInMenu } from './network-toolbar.ts';
import { createSwipe, nextHostResize, rebuildState } from './network-pure.ts';
import { disposeEditorialPbr, forgetMetalConfig } from './network-metal.ts';
import { finishG5 } from './network-g5.ts';
import { planSearchPending } from './network-circuit-plan.ts';
import { frameView } from './network-frame.ts';
import { graph as sharedGraph } from './network-graph.ts';
import { hideTip, placeTip } from './network-tips.ts';
import { installForces } from './network-force-fields.ts';
import { drawAgain, onRetry, recovery } from './network-recovery.ts';
import { reportWebglContext } from './network-open-telemetry.ts';
import { recordNetworkRedraw, redrawNowMs, withRedrawCause } from './network-redraw-telemetry.ts';
import { releaseArrival, verifyNew } from './network-arrival.ts';
import { renderedName } from './network-renders.ts';
import { startSceneLoop } from './network-loop.ts';
import { updateCaption } from './network-caption.ts';
import { nextTap, pressTap, releaseIsTap } from './network-tap-pure.ts';
import { chooseRepoColor, plateUnder } from './network-repo-colors.ts';
import { clearCircuitCrews } from './network-circuit-crews.ts';
import type {
  NetworkGraph, SceneForceGraph, SceneNode, SceneObject3D, SceneVendor3D,
} from '../../../tests/front/types/network-scene.ts';

const graph: NetworkGraph = sharedGraph;

// A canvas left behind by a rebuild still reports its own forced loss: only the live one counts.
function watchContext(G: SceneForceGraph, canvas: HTMLCanvasElement): void {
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

function createGraph(V: SceneVendor3D, host: HTMLElement): { G: SceneForceGraph; w0: number; h0: number } {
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
    adjustGleam(setScene(G as unknown as Parameters<typeof setScene>[0], V as unknown as Parameters<typeof setScene>[1]));
  }
  return { G, w0, h0 };
}

function bindSceneCallbacks(G: SceneForceGraph): void {
  G.nodeThreeObject(threeOf as unknown as (node: SceneNode) => SceneObject3D)
    .nodeThreeObjectExtend(false)
    .linkVisibility(false)
    .linkCurvature(0)
    // Frame after simulation settles and restore unbounded cooldownTicks (0 stops filing early).
    .onEngineStop(() => {
      G.cooldownTicks(Infinity);
      if (finishG5()) return;
      if (!planSearchPending() || graph.g5) {
        if (!graph.framed) frameView();
        else if (graph.cadrageProvisoire) frameView(false, 400);
        graph.cadrageProvisoire = false;
      }
      releaseArrival(); verifyNew();
    });
}

function installSwipeEnd(): void {
  const swipingEnd = () => setTimeout(() => graph.glissement?.fin(), 0);
  window.addEventListener('pointerup', swipingEnd, true);
  window.addEventListener('pointercancel', swipingEnd, true);
  window.addEventListener('blur', swipingEnd);
}

function installSwipeGuards(G: SceneForceGraph, replay: () => void): void {
  // Force dragging=false via pointerup/blur/timeout fallback so missed drag-ends never stall rebuilds.
  graph.glissement = createSwipe({
    garde: 10000,
    minuterie: { setTimeout: (f, ms) => setTimeout(f, ms), clearTimeout: (t) => { if (t !== null) clearTimeout(t); } },
    surFin: () => {
      graph.dragging = false;
      setTimeout(replay, 0);
    },
  });
  G.onNodeDrag(() => { graph.userMoved = true; graph.dragging = true; graph.glissement?.debut(); });
  // Re-pin dragged node since ForceGraph releases fixity on drag end.
  G.onNodeDragEnd((n: SceneNode | null | undefined) => {
    if (n && n.x !== undefined) { n.fx = n.x; n.fy = n.y; n.fz = n.z; }
    if (n) { graph.epingles.delete(n.id); graph.mobiles.delete(n.id); }
    graph.glissement?.fin();
  });
}

function placeCamera(G: SceneForceGraph): void {
  G.camera().fov = G5_CAMERA.fov; G.camera().updateProjectionMatrix();
  const el = G5_CAMERA.elevation * Math.PI / 180;
  G.cameraPosition({ x: 0, y: Math.sin(el) * 1600, z: Math.cos(el) * 1600 }, { x: 0, y: 60, z: 0 }, 0);
}

function setupControls(G: SceneForceGraph): void {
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

export function forgetDrawn(): void {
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
  clearCircuitCrews();
}

function disposeScene(): void {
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
  disposeEditorialPbr(G as unknown as Parameters<typeof disposeEditorialPbr>[0]);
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

function rebuildScene(): void {
  const t0 = redrawNowMs();
  disposeScene();
  graph.redim = true;
  withRedrawCause('webgl_recovery', () => drawAgain());
  recordNetworkRedraw({
    step: 'scene_reinit',
    cause: 'webgl_recovery',
    moved: 0,
    nodes: graph.nodes.size,
    durationMs: redrawNowMs() - t0,
  });
}

function installThemeFollow(): void {
  addEventListener('odea:theme', () => {
    forgetDrawn();
    if (graph.geo && graph.geo.socle && graph.V) {
      graph.geo.socle.dispose();
      const socle = (DA as { socle: number }).socle;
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

function installResizeFollow(host: HTMLElement, w0: number, h0: number): void {
  // ResizeObserver tracks panel box changes without window.resize (toggle hidden, sidebar growth).
  const adjust = () => {
    const step = nextHostResize(graph.hostSize, host.clientWidth, host.clientHeight, { w: w0, h: h0 });
    if (!step.apply || !step.size || !graph.G) return;
    graph.hostSize = step.size;
    graph.G.width(step.size.w).height(step.size.h);
    if (!step.reframe) return;
    clearTimeout(graph.fondT);
    graph.fondT = setTimeout(() => { if (graph.G) graph.G.scene().background = backgroundTexture(graph.V as unknown as Parameters<typeof backgroundTexture>[0]); }, 200);
    clearTimeout(graph.fitT);
    graph.fitT = setTimeout(() => { if (!planSearchPending() || graph.g5) frameView(false, 150); }, 250);
  };
  new ResizeObserver(adjust).observe(host);
  window.addEventListener('resize', adjust);
}

function installTipFollow(): void {
  const wrap = $('#graph-wrap');
  const tip = $('#gtip');
  wrap.addEventListener('pointermove', (ev: PointerEvent) => {
    if (ev.pointerType === 'mouse' && !ev.buttons) circuitHover(ev.clientX, ev.clientY);
    if (tip.hidden) return;
    placeTip(ev.clientX, ev.clientY);
  });
  // Keep tap-opened tooltip visible on touch lift; only mouse leave hides it.
  wrap.addEventListener('pointerleave', (ev: PointerEvent) => {
    if (ev.pointerType !== 'mouse') return;
    circuitHover(null, null);
    hideTip();
  });
}

// Custom tap/double-tap avoids native dblclick limits on touch, overlays, and mouse tremor.
function installTapGestures(host: HTMLElement): void {
  const tape: {
    down: ReturnType<typeof pressTap>;
    target: ReturnType<typeof screenTarget>;
    plate: ReturnType<typeof plateUnder>;
    last: ReturnType<typeof nextTap>['last'];
    active: Set<number>;
  } = { down: null, target: null, plate: null, last: null, active: new Set() };
  const forget = (ev: PointerEvent) => tape.active.delete(ev.pointerId);
  window.addEventListener('pointerup', forget, true);
  window.addEventListener('pointercancel', forget, true);
  host.addEventListener('pointerdown', (ev: PointerEvent) => {
    tape.active.add(ev.pointerId);
    tape.down = pressTap(tape.active.size, ev);
    tape.plate = tape.down ? plateUnder(ev.clientX, ev.clientY) : null;
    tape.target = tape.down && !tape.plate ? screenTarget(ev.clientX, ev.clientY, ev.pointerType !== 'mouse') : null;
  }, true);
  const release = (ev: PointerEvent) => {
    const isTap = releaseIsTap(tape.down, ev);
    tape.down = null;
    if (!isTap) return;
    if (tape.plate) { if (ev.type === 'pointerup') chooseRepoColor(tape.plate, ev.clientX, ev.clientY); return; }
    onTape(tape.target, ev);
  };
  host.addEventListener('pointerup', release, true);
  host.addEventListener('pointercancel', release, true);
  // Measure double-tap delay from event timestamps so slow frames do not split a double-click.
  const onTape = (n: ReturnType<typeof screenTarget>, ev: PointerEvent) => {
    const next = nextTap(tape.last, n, ev);
    tape.last = next.last;
    activateNode(n, next.double, ev);
  };
}

let followInstalled = false;

function installFollowers(host: HTMLElement, w0: number, h0: number): void {
  if (followInstalled) return;
  followInstalled = true;
  installSwipeEnd();
  installThemeFollow();
  window.addEventListener('beforeunload', () => disposeEditorialPbr(graph.G as unknown as Parameters<typeof disposeEditorialPbr>[0]));
  installResizeFollow(host, w0, h0);
  installTipFollow();
  installTapGestures(host);
}

function restoreView(G: SceneForceGraph): void {
  const kept = graph.keptView;
  if (!kept) return;
  graph.userMoved = kept.userMoved;
  G.cameraPosition(kept.position, kept.target, 0);
  graph.keptView = null;
}

function refuse(): void {
  graph.ok = false;
  onRetry('refused', drawAgain);
  recovery.send('refuse');
}

export function initGraph(replay: () => void): void {
  const V = (window as Window & { AgoraVendor3D?: SceneVendor3D }).AgoraVendor3D;
  if (!V) { refuse(); return; }
  graph.V = V;
  buildGeometries(V as unknown as Parameters<typeof buildGeometries>[0]);
  const host = $('#scene');
  graph.host = host;
  const before = new Set(host.children);
  const added = () => [...host.children].filter((el) => !before.has(el));
  let made: ReturnType<typeof createGraph>;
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
  installForces(G as unknown as Parameters<typeof installForces>[0]);
  graph.userMoved = false;
  installSwipeGuards(G, replay);
  placeCamera(G);
  G.enableNodeDrag(false);
  // Screen-space hover in circuitHover avoids 20 Hz raycasting across thousands of objects.
  G.enablePointerInteraction(false);
  graph.G = G;
  onRetry('stuck', rebuildScene);

  setupControls(G);
  restoreView(G);
  ensureToolbar((name: string) => applyRendered(name, replay));
  installFollowers(host, w0, h0);
  startSceneLoop();
}
