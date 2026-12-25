
import { stepTidy } from './network-circuit-tidy.js';
import { melt } from './network-birth.js';
import { HALO_K, REDUCED, colorsHuman } from './network-palette.js';
import { LABEL_K, dressBands } from './network-bands.js';
import { applySieve } from './network-filter-apply.js';
import { backgroundJob, sessionSceneState, sessionSceneWorks } from './network-session-state.js';
import { createSceneLoop, fogDensity } from './network-pure.js';
import { current } from '../shell/state.js';
import { drawCityThreads } from './network-city-threads.js';
import { dressHead, readZoom, wearsHead } from './network-city-heads.js';
import { HEAD_PX, headScale } from './network-labels-pure.js';
import { resolveCircuitNames } from './network-circuit-names.js';
import { stepCircuitCamera } from './network-circuit-camera.js';
import { drawColumnLots } from './network-city-batches.js';
import { drawElectrons } from './network-electrons.js';
import { extrasScale } from './network-viz.js';
import { followIslands } from './network-follow.js';
import { graph } from './network-graph.js';
import { forestNewHolds } from './network-bundle.js';
import { labelSet, resolveTags, resolveTagsG5, viewTag } from './network-tags.js';
import { presenceHaloOpacity } from '../participants/human-presence-pure.js';
import { shownOf } from './network-sieve.js';
import { rendered } from './network-renders.js';
import { setColumn } from './network-g5.js';
import { updateEnvelopes } from './network-envelopes.js';

/** @typedef {import('./network-style-3d.js').Lib3d} Lib3d */
/** @typedef {import('./network-tags.js').PendingTag} PendingTag */
/** @typedef {import('./network-birth.js').VizEntry} VizEntry */
/**
 * @typedef {VizEntry & Record<string, any> & { extras?: Array<{ obj: any, k?: number }> }} LoopViz
 */
/**
 * @typedef {Omit<import('./network-facts.js').SceneGraph, 'aviz' | 'hviz' | 'tviz'> & {
 *   boucle: ReturnType<typeof import('./network-scene-state-pure.js').createSceneLoop> | null,
 *   aviz: Map<string, LoopViz>,
 *   hviz: Map<string, LoopViz>,
 *   tviz: Map<string, LoopViz>,
 * }} LoopGraph
 */

/** LoopGraph. @type {LoopGraph} */
const sg = /** @type {LoopGraph} */ (/** @type {unknown} */ (graph));

/**
 * @param {number} t
 * @param {number} dt
 * @param {Lib3d} cam
 * @param {Lib3d} camDir
 * @param {Lib3d} pv
 * @param {string | null} hover
 * @param {PendingTag[]} pending
 * @param {number} hPx
 * @param {number} wL
 * @param {number} tanH
 */
function stepAgents(t, dt, cam, camDir, pv, hover, pending, hPx, wL, tanH) {
  for (const v of sg.aviz.values()) {
    if (v.veiled && shownOf(v.n.id) <= 0 && !rendered().forest) {
      rest(v.grp, 'veiled');
      labelSet(v.n.id, pv, cam, camDir, 0, hPx, wL, false, 1, pending);
      continue;
    }
    pv.set(v.n.x, v.n.y, v.n.z);
    const dN = Math.max(1, pv.distanceTo(cam.position));
    const pxPerUnit = hPx / (dN * tanH);
    const R = rendered();
    // Clamp screen radius >=5 px (and <=24 px in city) so nodes stay legible at any zoom.
    const kS = headScale(v.base * pxPerUnit, R.city && !R.forest ? HEAD_PX.max : Infinity);
    v.sph.scale.setScalar(v.base * kS);
    const headPx = v.base * kS * pxPerUnit;
    if (R.forest) {
      // Update stem matrix only when moved or resized so pointer hit-testing stays aligned.
      rest(v.grp, `${v.n.x.toFixed(1)},${v.n.y.toFixed(1)},${v.n.z.toFixed(1)},${Math.round(Math.log(kS) * 20)}`);
    } else {
      rest(v.grp, null);
      v.halo.scale.setScalar(v.base * kS * HALO_K);
      extrasScale(v, v.base * kS);
      if (wearsHead(v, headPx, dt)) dressBands(v, v.base * kS, headPx);
    }
    v.travaille = v.n.__lit = sessionSceneWorks(v.n, Date.now());
    v.jobDeFond = backgroundJob(v.n.sess) !== null;
    R.peindreSession(v, sessionSceneState(v.n), t);
    setColumn(v);
    if (R.forest) {
      v.grp.visible = false;
      labelSet(v.n.id, pv, cam, camDir, headPx * LABEL_K, hPx, wL, viewTag(v.n.id, hover), dN, pending);
      continue;
    }
    const anime = R.anime;
    if (anime && !REDUCED) anime(v, 'agent', t, dt);
    melt(v, t);
    dressHead(v);
    labelSet(v.n.id, pv, cam, camDir, headPx * LABEL_K, hPx, wL, viewTag(v.n.id, hover), dN, pending);
  }
}

const HUMAN_LARGER = 3.2;

/**
 * @param {number} t
 * @param {number} dt
 * @param {Lib3d} cam
 * @param {Lib3d} camDir
 * @param {Lib3d} pv
 * @param {string | null} hover
 * @param {PendingTag[]} pending
 * @param {number} hPx
 * @param {number} wL
 * @param {number} tanH
 */
function stepHumans(t, dt, cam, camDir, pv, hover, pending, hPx, wL, tanH) {
  for (const v of sg.hviz.values()) {
    pv.set(v.n.x, v.n.y, v.n.z);
    const dN = Math.max(1, pv.distanceTo(cam.position));
    const pxPerUnit = hPx / (dN * tanH);
    const main = rendered().city && !rendered().forest && !v.n.invite && !v.n.teammate;
    const kS = Math.max(main ? HUMAN_LARGER : 1, 5 / (v.base * pxPerUnit));
    v.sph.scale.setScalar(v.base * kS);
    v.ring.scale.setScalar(v.base * kS);
    v.halo.scale.setScalar(v.base * kS * HALO_K);
    extrasScale(v, v.base * kS);
    rendered().peindreHumain(v, t);
    if (v.n.teammate && v.halo) {
      // Presence is attached dynamically by network-update-nodes.js outside SceneNode typing.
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
    // Human labels stay permanently prioritized so orientation anchors are never culled.
    labelSet(v.n.id, pv, cam, camDir, v.base * kS * pxPerUnit, hPx, wL, true, dN, pending, true);
  }
}

/**
 * @param {number} t
 * @param {number} dt
 * @param {Lib3d} cam
 * @param {Lib3d} camDir
 * @param {Lib3d} pv
 * @param {string | null} hover
 * @param {PendingTag[]} pending
 * @param {number} hPx
 * @param {number} wL
 * @param {number} tanH
 */
function stepThreads(t, dt, cam, camDir, pv, hover, pending, hPx, wL, tanH) {
  for (const v of sg.tviz.values()) {
    pv.set(v.n.x, v.n.y, v.n.z);
    const dN = Math.max(1, pv.distanceTo(cam.position));
    const pxPerUnit = hPx / (dN * tanH);
    const kS = Math.max(1, 5 / (v.base * pxPerUnit));
    v.faces.scale.setScalar(v.base * kS);
    v.edges.scale.setScalar(v.base * kS);
    extrasScale(v, v.base * kS);
    const anime = rendered().anime;
    if (anime && !REDUCED) anime(v, 'fil', t, dt);
    melt(v, t);
    if (v.clos && v.edges.material.dashSize !== undefined) {
      // Scale dash pattern inversely with object scale since lineDistance is in object space.
      const s = v.base * kS;
      if (v.tirets === undefined || Math.abs(s - v.tirets) / v.tirets > 0.02) {
        v.tirets = s;
        v.edges.material.dashSize = 2.4 / s;
        v.edges.material.gapSize = 1.6 / s;
      }
    }
    labelSet(v.n.id, pv, cam, camDir, v.base * kS * pxPerUnit, hPx, wL, viewTag(v.n.id, hover), dN, pending);
  }
}

/**
 * Skip matrix updates for hidden nodes because three.js traverses all scene objects per frame.
 * @param {any} grp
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

export function startSceneLoop() {
  sg.boucle = createSceneLoop({
    planifier: requestAnimationFrame,
    cancel: typeof cancelAnimationFrame === 'function' ? cancelAnimationFrame : undefined,
    horlogeMs: () => performance.now(),
    doitTourner: () => current === 'reseau' && !document.hidden && !!sg.G && !forestNewHolds(),
    pas(t, dt) {
    const cam = sg.G.camera();
    // Reduce fog density on zoom-out so overview framing stays clear.
    const fog = sg.G.scene().fog;
    if (fog && fog.base) fog.density = fogDensity(fog.base, cam.position.distanceTo(sg.G.controls().target));
    const tanH = Math.tan((cam.fov * Math.PI / 180) / 2);
    const host = sg.host;
    const hPx = (host ? host.clientHeight : 800) / 2;
    const wL = host ? host.clientWidth : 1200;
    const camDir = cam.getWorldDirection(new sg.V.THREE.Vector3());
    const pv = new sg.V.THREE.Vector3();
    const hover = sg.hoverNode ? sg.hoverNode.id : null;
    /** @type {PendingTag[]} */
    const pending = [];
    applySieve(t);
    stepCircuitCamera(dt);
    stepTidy();
    readZoom();

    stepAgents(t, dt, cam, camDir, pv, hover, pending, hPx, wL, tanH);

    drawColumnLots();

    stepHumans(t, dt, cam, camDir, pv, hover, pending, hPx, wL, tanH);

    for (const v of sg.tviz.values()) rest(v.grp, rendered().forest ? 'hidden' : null);
    stepThreads(t, dt, cam, camDir, pv, hover, pending, hPx, wL, tanH);

    // Resolve label collisions globally only after all labels have been projected.
    updateEnvelopes(cam, camDir, hPx, wL);
    if (rendered().circuit) resolveCircuitNames(pending, wL, hPx * 2, hover, followIslands(cam, hPx, wL).obstacles);
    else if (rendered().g5) resolveTagsG5(pending, wL, hPx * 2, hover, followIslands(cam, hPx, wL));
    else resolveTags(pending, wL, hPx * 2, hover);

    drawElectrons();
    drawCityThreads();
    },
  });
  sg.boucle.reveiller();
}
