/*
 * Odea v2 — the user's interface, network-loop.js:
 * the frame loop of the Network scene: at each frame, node minimum sizes on screen, the quick
 * filter, waves, labels projected then placed, islands following the camera, envelopes, beams
 * and electrons. Self-suspended outside the Network view or on a hidden tab (0 Hz at rest),
 * restarted by `resumeScene()`. Owner of `graph.boucle`.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { FADE_MS, melt } from './network-birth.js';
import { HALO_K, REDUCED, colorsHuman } from './network-palette.js';
import { LABEL_K, dressBands } from './network-bands.js';
import { applySieve } from './network-filter-apply.js';
import { backgroundJob, sessionSceneState, sessionSceneWorks } from './network-session-state.js';
import { createSceneLoop, fogDensity } from './network-pure.js';
import { createWaves } from './network-waves.js';
import { current } from '../shell/state.js';
import { drawCityThreads } from './network-city-threads.js';
import { dressHead, readZoom, wearsHead } from './network-city-heads.js';
import { HEAD_PX, headScale } from './network-labels-pure.js';
import { drawColumnLots } from './network-city-batches.js';
import { drawElectrons } from './network-electrons.js';
import { extrasScale, setWaves } from './network-viz.js';
import { followIslands } from './network-follow.js';
import { graph } from './network-graph.js';
import { labelSet, resolveTags, resolveTagsG5, viewTag } from './network-tags.js';
import { linkMaterial, updateGlows } from './network-links.js';
import { presenceHaloOpacity } from '../participants/human-presence-pure.js';
import { shownOf } from './network-sieve.js';
import { rendered } from './network-renders.js';
import { setColumn } from './network-g5.js';
import { updateEnvelopes } from './network-envelopes.js';

/** @typedef {import('./network-style-3d.js').Lib3d} Lib3d */
/** @typedef {import('./network-tags.js').PendingTag} PendingTag */
/** @typedef {import('./network-birth.js').VizEntry} VizEntry */
/**
 * A viz entry with the `extras` the renderings hang on it (network-viz.js): the loop
 * rescales them at each frame (`extrasScale`).
 * @typedef {VizEntry & Record<string, any> & { extras?: Array<{ obj: any, k?: number }> }} LoopViz
 */
/**
 * The scene graph as the loop reads it: `SceneGraph` (network-facts.js) with the frame-loop
 * fields, written outside this file except `boucle` (`waves`: network-waves.js, `linkMats`:
 * network-links.js), and the viz maps read at their writer's shape. Same object as `graph`,
 * no copy; the double cast follows `sceneGraph()` (network-facts.js).
 * @typedef {Omit<import('./network-facts.js').SceneGraph, 'aviz' | 'hviz' | 'tviz'> & {
 *   boucle: ReturnType<typeof import('./network-scene-state-pure.js').createSceneLoop> | null,
 *   waves?: { begin: () => void, end: (t: number) => void },
 *   linkMats?: Map<string, any> | null,
 *   aviz: Map<string, LoopViz>,
 *   hviz: Map<string, LoopViz>,
 *   tviz: Map<string, LoopViz>,
 * }} LoopGraph
 */

/** The scene graph typed for the loop (`LoopGraph`). @type {LoopGraph} */
const sg = /** @type {LoopGraph} */ (/** @type {unknown} */ (graph));

/**
 * A scene line with the marks of its fade and its dashes: `SceneLink` (network-facts.js)
 * leaves them out; their writers (network-update-nodes.js for the fade, network-update.js
 * for the dash distances) are outside this lot. All the marks are optional, so a
 * `SceneLink` is one of these.
 * @typedef {import('./network-facts.js').SceneLink & { __fondu?: number, __ne?: number, membre?: boolean }} SceneLine
 */

/**
 * The agents: minimum size on screen, bands, paint, column, labels projected.
 * @param {number} t
 * @param {number} dt
 * @param {Lib3d} cam the three.js camera (a library object)
 * @param {Lib3d} camDir the direction it looks at (a three.js vector)
 * @param {Lib3d} pv a scratch three.js vector
 * @param {string | null} hover
 * @param {PendingTag[]} pending
 * @param {number} hPx
 * @param {number} wL
 * @param {number} tanH
 */
function stepAgents(t, dt, cam, camDir, pv, hover, pending, hPx, wL, tanH) {
  for (const v of sg.aviz.values()) {
    // not born yet at the replayed instant, or filtered out: nothing to dress, its name goes
    if (v.veiled && shownOf(v.n.id) <= 0 && !rendered().forest) {
      rest(v.grp, 'veiled');
      labelSet(v.n.id, pv, cam, camDir, 0, hPx, wL, false, 1, pending);
      continue;
    }
    pv.set(v.n.x, v.n.y, v.n.z);
    const dN = Math.max(1, pv.distanceTo(cam.position));
    const pxByUnite = hPx / (dN * tanH);
    const R = rendered();
    // node >= 5 px everywhere; in the city, seen from close, it stops growing too
    const kS = headScale(v.base * pxByUnite, R.city && !R.forest ? HEAD_PX.max : Infinity);
    v.sph.scale.setScalar(v.base * kS);
    const headPx = v.base * kS * pxByUnite;   // the head, in px on screen
    if (R.forest) {
      // placed again only when the node moves or grows: the pointer finds a stem through it
      rest(v.grp, `${v.n.x.toFixed(1)},${v.n.y.toFixed(1)},${v.n.z.toFixed(1)},${Math.round(Math.log(kS) * 20)}`);
    } else {
      rest(v.grp, null);
      v.halo.scale.setScalar(v.base * kS * HALO_K);
      extrasScale(v, v.base * kS);
      // the bands carry the names, or their color from afar
      if (wearsHead(v, headPx, dt)) dressBands(v, v.base * kS, headPx);
    }
    v.travaille = v.n.__lit = sessionSceneWorks(v.n, Date.now());
    v.jobDeFond = backgroundJob(v.n.sess) !== null;
    R.peindreSession(v, sessionSceneState(v.n), t);
    setColumn(v);   // the shaft follows the head
    if (R.forest) {
      // the forest shows a stem and a name: nothing of the session's own objects is drawn
      v.grp.visible = false;
      labelSet(v.n.id, pv, cam, camDir, headPx * LABEL_K, hPx, wL, viewTag(v.n.id, hover), dN, pending);
      continue;
    }
    const anime = R.anime;
    if (anime && !REDUCED) anime(v, 'agent', t, dt);
    melt(v, t);
    dressHead(v);
    if (R.g5 && !R.city) setWaves(v, t);   // the streets hold the ground of the city
    // names always visible (role and repository, readable); on a long period, the main
    // ones only.
    labelSet(v.n.id, pv, cam, camDir, headPx * LABEL_K, hPx, wL, viewTag(v.n.id, hover), dN, pending);
  }
}

/** The human in the middle of the city stands out over the towers. */
const HUMAN_LARGER = 3.2;

/**
 * The humans: same minimum scale, ring included; their label is permanent.
 * @param {number} t
 * @param {number} dt
 * @param {Lib3d} cam the three.js camera (a library object)
 * @param {Lib3d} camDir the direction it looks at (a three.js vector)
 * @param {Lib3d} pv a scratch three.js vector
 * @param {string | null} hover
 * @param {PendingTag[]} pending
 * @param {number} hPx
 * @param {number} wL
 * @param {number} tanH
 */
function stepHumans(t, dt, cam, camDir, pv, hover, pending, hPx, wL, tanH) {
  // Humans: same minimum scale, ring included; their label "name · human" is permanent
  // (not only on hover): they are few, and it is the answer to "I do not see myself".
  for (const v of sg.hviz.values()) {
    pv.set(v.n.x, v.n.y, v.n.z);
    const dN = Math.max(1, pv.distanceTo(cam.position));
    const pxByUnite = hPx / (dN * tanH);
    const main = rendered().city && !rendered().forest && !v.n.invite && !v.n.teammate;
    const kS = Math.max(main ? HUMAN_LARGER : 1, 5 / (v.base * pxByUnite));
    v.sph.scale.setScalar(v.base * kS);
    v.ring.scale.setScalar(v.base * kS);
    v.halo.scale.setScalar(v.base * kS * HALO_K);
    extrasScale(v, v.base * kS);
    rendered().peindreHumain(v, t);
    // an online teammate wears a soft gold halo (gold = humans)
    if (v.n.teammate && v.halo) {
      // the presence lives on the human record of the node, written by network-update-nodes.js
      // (outside this lot); `SceneNode` (network-facts.js) does not list it.
      const presence = /** @type {{ presence?: Parameters<typeof presenceHaloOpacity>[0] }} */ (v.n).presence;
      const ho = presenceHaloOpacity(presence, t);
      if (ho > 0 && !v.dim) {
        v.halo.visible = true;
        if (v.halo.material) { v.halo.material.opacity = ho; v.halo.material.color.set(colorsHuman(v.n).de); }
      }
    }
    const anime = rendered().anime;
    if (anime && !REDUCED) anime(v, 'humain', t, dt);
    melt(v, t);
    // a human's label is never erased: highest priority, like the hovered node; on
    // overlap, the other label gives way.
    labelSet(v.n.id, pv, cam, camDir, v.base * kS * pxByUnite, hPx, wL, true, dN, pending, true);
  }
}

/**
 * The threads: same scale logic, discreet rotation, dashes of a closed thread.
 * @param {number} t
 * @param {number} dt
 * @param {Lib3d} cam the three.js camera (a library object)
 * @param {Lib3d} camDir the direction it looks at (a three.js vector)
 * @param {Lib3d} pv a scratch three.js vector
 * @param {string | null} hover
 * @param {PendingTag[]} pending
 * @param {number} hPx
 * @param {number} wL
 * @param {number} tanH
 */
function stepThreads(t, dt, cam, camDir, pv, hover, pending, hPx, wL, tanH) {
  // Threads: same scale logic, discreet rotation on themselves (cut in reduced motion);
  // the dashes of a closed thread replay at the diamond scale (distance traveled lives in
  // object space, world scale does not enter).
  for (const v of sg.tviz.values()) {
    pv.set(v.n.x, v.n.y, v.n.z);
    const dN = Math.max(1, pv.distanceTo(cam.position));
    const pxByUnite = hPx / (dN * tanH);
    const kS = Math.max(1, 5 / (v.base * pxByUnite));
    v.faces.scale.setScalar(v.base * kS);
    v.edges.scale.setScalar(v.base * kS);
    extrasScale(v, v.base * kS);
    const anime = rendered().anime;
    if (anime && !REDUCED) anime(v, 'fil', t, dt);
    melt(v, t);
    if (v.clos && v.edges.material.dashSize !== undefined) {
      const s = v.base * kS;
      if (v.tirets === undefined || Math.abs(s - v.tirets) / v.tirets > 0.02) {
        v.tirets = s;
        v.edges.material.dashSize = 2.4 / s;
        v.edges.material.gapSize = 1.6 / s;
      }
    }
    labelSet(v.n.id, pv, cam, camDir, v.base * kS * pxByUnite, hPx, wL, viewTag(v.n.id, hover), dN, pending);
  }
}

/**
 * The lines: hot ones beat gently, a new one fades in, dashed ones recompute their distances.
 * @param {number} t
 */
function stepLinks(t) {
  // Advanced mode: hot lines beat gently (materials shared by tier: all lines of one heat
  // beat together).
  if (rendered().anime && !REDUCED && sg.linkMats) {
    const k = 0.75 + 0.45 * (0.5 + 0.5 * Math.sin(t / 650));
    for (const m of sg.linkMats.values()) {
      if (m.userData.chaud) m.opacity = Math.min(1, m.userData.base * k);
    }
  }

  // A new line fades in (eight tiers, cached materials).
  for (const l of /** @type {Iterable<SceneLine>} */ (sg.links.values())) {
    if (l.__fondu === undefined) continue;
    if (l.__ne === undefined) l.__ne = t;
    const f = Math.min(1, Math.round(((t - l.__ne) / FADE_MS) * 8) / 8);
    if (f === l.__fondu) continue;
    l.__fondu = f >= 1 ? undefined : f;
    if (l.__lineObj) l.__lineObj.material = linkMaterial(l);
  }

  // Dashed lines: their Line geometry lives in world coordinates, the library does not
  // recompute the dash distance there.
  for (const l of /** @type {Iterable<SceneLine>} */ (sg.links.values())) {
    if (l.membre && l.__lineObj && l.__lineObj.computeLineDistances) {
      l.__lineObj.computeLineDistances();
    }
  }
}

/**
 * Lets the objects of a hidden node rest: the library goes through their matrices at every
 * image, shown or not. They are redone only when `key` changes; `null`: back to usual.
 * @param {any} grp the three.js group of a node (a library object, built by network-viz.js)
 * @param {string|null} key
 */
function rest(grp, key) {
  if (!grp) return;
  if (key === null) {
    if (grp.__rest !== undefined) { delete grp.updateMatrixWorld; delete grp.__rest; }
    return;
  }
  if (grp.__rest === undefined) {
    const usual = grp.updateMatrixWorld;
    grp.updateMatrixWorld = function (/** @type {any} */ force) {
      if (grp.__rest === grp.__done) return;
      grp.__done = grp.__rest;
      usual.call(grp, force || true);
    };
    grp.__done = null;
  }
  grp.__rest = key;
}

/** Create the loop and start it (called once, at scene start). */
export function startSceneLoop() {
  // Minimum sizes on screen. Bounds apply whatever the zoom: on little data the camera moves
  // closer, on a lot it steps back: a node stays visible (>= 5 px), even at the end of the
  // graph (seen in production: balls of a few pixels). The same loop follows the discreet
  // rotation of threads, the dash scale of closed threads and the distances of dashed lines
  // (Line rendering does not recompute them). Self-suspended loop outside the `/reseau` view
  // or hidden tab (0 Hz at rest), restarted by `resumeScene()`.
  sg.boucle = createSceneLoop({
    planifier: requestAnimationFrame,
    annuler: typeof cancelAnimationFrame === 'function' ? cancelAnimationFrame : undefined,
    horlogeMs: () => performance.now(),
    doitTourner: () => current === 'reseau' && !document.hidden && !!sg.G,
    pas(t, dt) {
    const cam = sg.G.camera();
    // the mist clears when the camera steps back: zooming out to see everything no longer
    // veils the scene.
    const fog = sg.G.scene().fog;
    if (fog && fog.base) fog.density = fogDensity(fog.base, cam.position.distanceTo(sg.G.controls().target));
    const tanH = Math.tan((cam.fov * Math.PI / 180) / 2);
    const host = sg.host;
    const hPx = (host ? host.clientHeight : 800) / 2;
    const wL = host ? host.clientWidth : 1200;
    const camDir = cam.getWorldDirection(new sg.V.THREE.Vector3());
    const pv = new sg.V.THREE.Vector3();
    const hover = sg.hoverNode ? sg.hoverNode.id : null;
    // labels are first all projected (one pass), then reframed and untangled together: a
    // single label does not know whether it overlaps another before all are placed.
    /** @type {PendingTag[]} */
    const pending = [];
    applySieve(t);
    readZoom();

    const waves = sg.waves || (sg.waves = createWaves(sg.V.THREE, sg.G.scene()));
    waves.begin();
    stepAgents(t, dt, cam, camDir, pv, hover, pending, hPx, wL, tanH);

    drawColumnLots();
    waves.end(t);

    stepHumans(t, dt, cam, camDir, pv, hover, pending, hPx, wL, tanH);

    for (const v of sg.tviz.values()) rest(v.grp, rendered().forest ? 'hidden' : null);
    stepThreads(t, dt, cam, camDir, pv, hover, pending, hPx, wL, tanH);

    // once all visible labels are projected, reframe them within the visible frame and erase
    // overlapping ones (the closest to camera wins; the hovered label stays visible).
    updateEnvelopes(cam, camDir, hPx, wL);
    updateGlows();
    if (rendered().g5) resolveTagsG5(pending, wL, hPx * 2, hover, followIslands(cam, hPx, wL));
    else resolveTags(pending, wL, hPx * 2, hover);

    stepLinks(t);

    drawElectrons();
    drawCityThreads();
    },
  });
  sg.boucle.reveiller();
}
