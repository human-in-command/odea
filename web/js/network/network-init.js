/*
 * Odea v2 — the user's interface, network-init.js:
 * the start of the Network scene once the 3D bundle is there: the force graph, its composer
 * and bloom, camera and controls, theme and resize follow-up, the pointer handlers (tooltip,
 * tap, double tap). Called once; owner of `graph.G`, `graph.V`, `graph.host`.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { $, h } from '../core/core.js';
import { DA } from './network-style.js';
import { G5 } from './network-g5-pure.js';
import { G5_CAMERA } from './network-g5-facts.js';
import { LINK_OP, forgetPalette, paletteScene } from './network-palette.js';
import { activateNode, cityHover, onLinkClick, onLinkHover, onNodeHover, screenTarget } from './network-pointer.js';
import { adjustGleam, applyRendered, setScene, threeOf } from './network-render-switch.js';
import { backgroundTexture } from './network-textures.js';
import { buildGeometries } from './network-geometries.js';
import { buildToolbar } from './network-toolbar.js';
import { createSwipe, nextHostResize } from './network-pure.js';
import { discardGlow, linkColor, linkMaterial, linkWidth, libraryDraws } from './network-links.js';
import { disposeEditorialPbr, forgetMetalConfig } from './network-metal.js';
import { finishG5 } from './network-g5.js';
import { frameView } from './network-frame.js';
import { graph } from './network-graph.js';
import { hideTip, placeTip } from './network-tips.js';
import { installForces } from './network-force-fields.js';
import { noWebglMessage } from './network-bundle.js';
import { releaseArrival, verifyNew } from './network-arrival.js';
import { rendered, renderedName } from './network-renders.js';
import { startSceneLoop } from './network-loop.js';
import { updateCaption } from './network-caption.js';
import { nextTap, pressTap, releaseIsTap } from './network-tap-pure.js';

/**
 * The force graph with its composer and bloom; returns it with the size of the host at start.
 * @param {any} V
 * @param {any} host
 */
function createGraph(V, host) {
  const G = V.ForceGraph3D({ controlType: rendered().g5 ? 'orbit' : 'trackball' })(host)
    .showNavInfo(false)
    .nodeLabel(() => '')   // homemade tooltip (the HTML of the role would not pass)
    .linkLabel(() => '')
    .backgroundColor(paletteScene().fond);
  // The background (ink or pearl, and its aurora) is set by the rendering (`setScene` ->
  // `backgroundTexture`), under the glow.
  const size = () => [host.clientWidth || 800, host.clientHeight || 500];
  const [w0, h0] = size();
  G.width(w0).height(h0);
  const compose = G.postProcessingComposer();
  // the composer draws off screen, without the smoothing of the canvas: a full line about one
  // pixel wide would break into dashes, and dashes mean a member who never wrote
  compose.renderTarget1.samples = compose.renderTarget2.samples = 4;
  // Strength, radius and threshold set again by the theme (`--scene-lueur`, cut on pearl) at
  // each `setScene`.
  graph.bloom = new V.UnrealBloomPass(new V.THREE.Vector2(w0, h0), 0.35, 0.4, 0.6);
  compose.addPass(graph.bloom);
  compose.addPass(new V.OutputPass());
  {
    adjustGleam(setScene(G, V));
  }
  return { G, w0, h0 };
}

/**
 * The library callbacks of the scene: objects, links, hover, framing as soon as the engine stops.
 * @param {any} G
 */
function bindSceneCallbacks(G) {
  G.nodeThreeObject(threeOf)
    .nodeThreeObjectExtend(false)
    .linkColor(linkColor)
    .linkWidth(linkWidth)
    .linkMaterial(linkMaterial)
    .linkOpacity(LINK_OP.vif)
    // performance: curved vaults are drawn statically by `updateGlows` (zero 60 FPS rebuild in
    // three-forcegraph).
    .linkVisibility(libraryDraws)
    .linkCurvature(0)
    // no more library particles (they only go from source to target, one ball of about 1 s
    // per message); electrons are drawn by the scene, both ways (`networkActivity`).
    // the city picks on screen by its own order (`cityHover`)
    .onNodeHover((n) => { if (!rendered().city) onNodeHover(n); })
    .onLinkHover((l) => { if (!rendered().city) onLinkHover(l); })
    .onLinkClick(onLinkClick)
    // frame as soon as the simulation really stops (rather than at a fixed deadline, taken
    // before the cooldown ends): the opening framing then covered positions still moving,
    // and a node could drift out of frame afterwards. The safety net (below, 3200 ms) stays
    // in case the simulation never stops. A filing stops the simulation with
    // `cooldownTicks(0)`; on stop, the engine gets its unlimited step count back. The net
    // falls before the cooldown ends (3.2 s against 4 s): its framing is only provisional,
    // the stop redoes it on the spread graph (never a camera taken in hand).
    .onEngineStop(() => {
      G.cooldownTicks(Infinity);
      if (finishG5()) return;   // exact places first, framing at the next stop
      if (!graph.framed) frameView();
      else if (graph.cadrageProvisoire) frameView(false, 400);
      graph.cadrageProvisoire = false;
      releaseArrival(); verifyNew();
    });
}

/**
 * The end of a gesture, whichever way it comes: the deferred rebuild replays right away.
 * @param {any} G
 * @param {() => void} replay
 */
function installSwipeGuards(G, replay) {
  // `graph.dragging` must go back to false for sure: a missed gesture end left it true, the
  // scene no longer rebuilt (a new repository only appeared on reload). Library gesture end,
  // window pointerup/pointercancel/blur, or guard delay (renewed at each movement): the
  // first to come. The deferred rebuild is replayed right away, after the gesture completes.
  graph.glissement = createSwipe({
    garde: 10000,
    minuterie: { setTimeout: (f, ms) => setTimeout(f, ms), clearTimeout: (t) => clearTimeout(t) },
    surFin: () => {
      graph.dragging = false;
      setTimeout(replay, 0);
    },
  });
  const swipingEnd = () => setTimeout(() => graph.glissement.fin(), 0);
  window.addEventListener('pointerup', swipingEnd, true);
  window.addEventListener('pointercancel', swipingEnd, true);
  window.addEventListener('blur', swipingEnd);
  G.onNodeDrag(() => { graph.userMoved = true; graph.dragging = true; graph.glissement.debut(); });
  // The placed node stays where put: the library releases fixity at gesture end, it is set
  // again, until the next period change, the only moment the scene reorganizes on purpose.
  G.onNodeDragEnd((n) => {
    if (n && n.x !== undefined) { n.fx = n.x; n.fy = n.y; n.fz = n.z; }
    if (n) { graph.epingles.delete(n.id); graph.mobiles.delete(n.id); } // placed by hand, it stays so
    graph.glissement.fin();
  });
}

/**
 * The opening camera: "almost flat", or the higher and longer G5 view.
 * @param {any} G
 */
function placeCamera(G) {
  // "Almost flat" view: frontal, slightly tilted (~16 degrees).
  // In G5: frontal, higher (28 degrees), long focal length: columns compare as on a model,
  // relief stays readable.
  if (rendered().g5) {
    G.camera().fov = G5_CAMERA.fov; G.camera().updateProjectionMatrix();
    const el = G5_CAMERA.elevation * Math.PI / 180;
    G.cameraPosition({ x: 0, y: Math.sin(el) * 1600, z: Math.cos(el) * 1600 }, { x: 0, y: 60, z: 0 }, 0);
  } else G.cameraPosition({ x: 0, y: 140, z: 480 }, { x: 0, y: 0, z: 0 }, 0);
}

/**
 * The orbit controls: angles clamped, damping in G5, the user's camera takes precedence.
 * @param {any} G
 */
function setupControls(G) {
  const controls = G.controls();
  controls.autoRotate = false;
  // Clamped angles: one passes neither above the graph nor below: the view stays readable,
  // one does not get lost. G5: turn freely around, from nearly vertical to ground level,
  // never below.
  controls.minPolarAngle = rendered().g5 ? G5_CAMERA.polaireMin : 0.95;
  controls.maxPolarAngle = rendered().g5 ? G5_CAMERA.polaireMax : 2.19;
  if (rendered().g5) { controls.enableDamping = true; controls.dampingFactor = 0.12; }   // the orbit is damped
  graph.interacting = false;
  controls.addEventListener('start', () => {
    graph.interacting = true;
    graph.userMoved = true; // the user's camera takes precedence
  });
  controls.addEventListener('end', () => {
    graph.interacting = false;
    verifyNew(); // the user may have caught up the out-of-frame node
  });
}

/** The scene follows theme, palette and 3D style live (`odea:theme`). */
function installThemeFollow() {
  // the scene follows theme, palette and 3D style live (`odea:theme`): the palette is
  // reread from tokens, texture, geometry and aura caches are emptied, the rendering redoes
  // background, glow, objects, islands and lines.
  addEventListener('odea:theme', () => {
    forgetPalette();
    forgetMetalConfig();
    graph.legendDepotsSig = null;
    if (graph.icones) { for (const t of graph.icones.values()) t.dispose(); graph.icones.clear(); }
    if (graph.anneauH) { for (const g of graph.anneauH.values()) g.dispose(); graph.anneauH.clear(); }
    delete graph.geoCol;
    if (graph.geo && graph.geo.socle && graph.V) {
      graph.geo.socle.dispose();
      graph.geo.socle = new graph.V.THREE.PlaneGeometry(G5.rayonColonne * 2 * /** @type {any} */ (DA).socle, G5.rayonColonne * 2 * /** @type {any} */ (DA).socle).rotateX(-Math.PI / 2);
    }
    if (graph.auras) { for (const o of graph.auras.values()) discardGlow(o); graph.auras.clear(); }
    if (graph.linkMats) { for (const m of graph.linkMats.values()) m.dispose(); graph.linkMats.clear(); }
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
    if (graph.G) {
      graph.G.backgroundColor(paletteScene().fond)
        .linkVisibility(libraryDraws)
        .linkCurvature(0);
    }
    applyRendered(renderedName());
    updateCaption(graph.dernieresSessions || []);
  });
}

/**
 * The size follows the zone of the host, not the window.
 * @param {any} G
 * @param {HTMLElement} host
 * @param {number} w0
 * @param {number} h0
 */
function installResizeFollow(G, host, w0, h0) {
  // Size follows the ZONE, not the window. `window.resize` says nothing when the zone
  // changes alone: view hidden (display:none, size 0, measure skipped) then redisplayed
  // after a window resize; right column growing once its lists are rendered; scrollbar
  // appearing. The canvas then kept its previous size (or the 800 x 500 fallback of init):
  // wrong ratio, graph spread out of frame, fixed by a reload. A ResizeObserver on the host
  // rereads the size at each real change; hidden (0 x 0), it writes nothing and waits for
  // the zone to return.
  const adjust = () => {
    const step = nextHostResize(graph.tailleHote, host.clientWidth, host.clientHeight, { w: w0, h: h0 });
    if (!step.apply || !step.size) return;
    graph.tailleHote = step.size;
    G.width(step.size.w).height(step.size.h);
    if (!step.reframe) return; // the init size: nothing to redo
    // the screen background follows the panel proportion
    clearTimeout(graph.fondT);
    graph.fondT = setTimeout(() => { if (graph.G) graph.G.scene().background = backgroundTexture(graph.V); }, 200);
    // The window changes size: reframe too (response to a gesture, not an automatism), fast
    // and only if the user has not taken over.
    clearTimeout(graph.fitT);
    graph.fitT = setTimeout(() => frameView(false, 150), 250);
  };
  new ResizeObserver(adjust).observe(host);
  window.addEventListener('resize', adjust);
}

/** The tooltip follows the pointer, within the graph frame. */
function installTipFollow() {
  const wrap = $('#graph-wrap');
  const tip = $('#gtip');
  wrap.addEventListener('pointermove', (ev) => {
    if (rendered().city && ev.pointerType === 'mouse' && !ev.buttons) cityHover(ev.clientX, ev.clientY);
    if (tip.hidden) return;
    placeTip(ev.clientX, ev.clientY);
  });
  // With a finger, the pointer "leaves" at each lift: the tooltip shown by the tap would
  // stay invisible. Only the mouse removes it.
  wrap.addEventListener('pointerleave', (ev) => {
    if (ev.pointerType !== 'mouse') return;
    if (rendered().city) cityHover(null, null);
    hideTip();
  });
}

/**
 * Click, double click and double tap, homemade on pointer events (mouse, finger, stylus); the
 * decisions are the pure ones of `network-tap-pure.js`.
 * @param {HTMLElement} host
 */
function installTapGestures(host) {
  // click, double click and double tap, homemade on pointer events (mouse, finger, stylus).
  // Measured: the native `dblclick` only targeted the wire structure of a ball (its halo,
  // which the library hovers, was not there: tooltip visible, double click without effect),
  // never fell on the label (click-transparent layer) and does not exist with a finger; the
  // library click is lost at the slightest mouse tremor (one pixel = a drag). Here: a short,
  // still gesture is a tap; the target is chosen on screen (`screenTarget`: the ball under the
  // pointer, its label, else the closest within a margin), and two taps on the same target
  // within 500 ms (the system default delay) make a double. Capture phase: camera controls
  // deprive us of no event.
  // The target is that of the press: the scene may move before the release.
  const tape = { bas: null, target: null, derniere: null, actifs: new Set() };
  // Pressed pointers, forgotten on lift wherever it happens (a mouse released outside the
  // frame leaves no phantom second finger).
  const forget = (ev) => tape.actifs.delete(ev.pointerId);
  window.addEventListener('pointerup', forget, true);
  window.addEventListener('pointercancel', forget, true);
  host.addEventListener('pointerdown', (ev) => {
    tape.actifs.add(ev.pointerId);
    tape.bas = pressTap(tape.actifs.size, ev);
    tape.target = tape.bas && screenTarget(ev.clientX, ev.clientY, ev.pointerType !== 'mouse');
  }, true);
  const release = (ev) => {
    const isTap = releaseIsTap(tape.bas, ev);
    tape.bas = null;
    if (!isTap) return;   // a drag, not a tap
    onTape(tape.target, ev);
  };
  host.addEventListener('pointerup', release, true);
  host.addEventListener('pointercancel', release, true);
  // Durations are read from event timestamps (their arrival), not processing time: a slow
  // scene frame does not turn a double click into two clicks.
  const onTape = (n, ev) => {
    const next = nextTap(tape.derniere, n, ev);
    tape.derniere = next.last;
    activateNode(n, next.double, ev);
  };
}

/** Start the scene; `replay` redoes a rebuild deferred during a gesture, once it ends. */
export function initGraph(replay) {
  const V = /** @type {any} */ (window).AgoraVendor3D;
  if (!V) { graph.ok = false; noWebglMessage(); return; }
  graph.V = V;
  buildGeometries(V);
  const host = $('#scene');
  graph.host = host; // for on-screen size (nodes, labels)
  // in G5, an orbit: the view turns around the human's axis without ever rolling or going
  // under the ground (polar bounds further down); the former control ball rolled the scene
  // at the slightest slanted gesture
  const { G, w0, h0 } = createGraph(V, host);
  bindSceneCallbacks(G);
  installForces(G);
  // The camera never moves on its own: one framing at opening (as soon as forces are set),
  // then nothing automatic. The user has the Reframe button (below); Arrange, Rotation and
  // free 3D are removed.
  graph.userMoved = false;
  installSwipeGuards(G, replay);
  placeCamera(G);
  // places are computed; a node is not moved by hand.
  G.enableNodeDrag(!rendered().g5);
  graph.G = G;
  if (rendered().simple) G.renderer().setPixelRatio(1);

  setupControls(G);
  buildToolbar((/** @type {string} */ name) => applyRendered(name, replay));
  installThemeFollow();
  window.addEventListener('beforeunload', () => disposeEditorialPbr(graph.G));
  installResizeFollow(G, host, w0, h0);
  startSceneLoop();
  installTipFollow();
  installTapGestures(host);
}
