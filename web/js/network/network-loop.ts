import { stepTidy } from './network-circuit-tidy.ts';
import { melt } from './network-birth.ts';
import { HALO_K, REDUCED, colorsHuman } from './network-palette.ts';
import { LABEL_K, dressBands } from './network-bands.ts';
import { applySieve } from './network-filter-apply.ts';
import { backgroundJob, sessionSceneState, sessionSceneWorks } from './network-session-state.ts';
import { createSceneLoop, fogDensity } from './network-pure.ts';
import { current } from '../shell/state.ts';
import { drawCircuitThreads } from './network-circuit-threads.ts';
import { dressHead, readZoom, wearsHead } from './network-circuit-heads.ts';
import { HEAD_PX, headScale } from './network-labels-pure.ts';
import { resolveCircuitNames } from './network-circuit-names.ts';
import { stepCircuitCamera } from './network-circuit-camera.ts';
import { drawColumnLots } from './network-circuit-batches.ts';
import { drawCircuitCrews, placeCircuitCrewLabels } from './network-circuit-crews.ts';
import { drawElectrons } from './network-electrons.ts';
import { extrasScale } from './network-viz.ts';
import { followIslands } from './network-follow.ts';
import { graph } from './network-graph.ts';
import { highlight } from './network-pointer.ts';
import { labelSet, resolveTags, viewTag } from './network-tags.ts';
import { presenceHaloOpacity } from '../participants/human-presence-pure.ts';
import { shownOf } from './network-sieve.ts';
import { rendered } from './network-renders.ts';
import { setColumn, setG5 } from './network-g5.ts';
import { markNetworkOpenStep } from './network-open-telemetry.ts';
import { withRedrawCause } from './network-redraw-telemetry.ts';
import { updateEnvelopes } from './network-envelopes.ts';
import type { PendingTag } from './network-tags.ts';
import type { VizEntry } from './network-birth.ts';
import type {
  NetworkGraph, SceneCamera, SceneObject3D, SceneVector3,
} from '../../../tests/front/types/network-scene.ts';

const sg: NetworkGraph = graph;

function stepAgents(
  t: number,
  dt: number,
  cam: SceneCamera,
  camDir: SceneVector3,
  pv: SceneVector3,
  hover: string | null,
  pending: PendingTag[],
  hPx: number,
  wL: number,
  tanH: number,
): void {
  for (const v of sg.aviz.values()) {
    if (v.veiled && shownOf(v.n.id) <= 0) {
      rest(v.grp, 'veiled');
      labelSet(v.n.id, pv, cam, camDir, 0, hPx, wL, false, 1, pending);
      continue;
    }
    pv.set(v.n.x as number, v.n.y as number, v.n.z as number);
    const dN = Math.max(1, pv.distanceTo(cam.position));
    const pxPerUnit = hPx / (dN * tanH);
    const R = rendered();
    // Clamp screen radius >=5 px (and <=24 px on the Circuit) so nodes stay legible at any zoom.
    const kS = headScale(v.base * pxPerUnit, HEAD_PX.max);
    v.sph.scale.setScalar(v.base * kS);
    const headPx = v.base * kS * pxPerUnit;
    rest(v.grp, null);
    v.halo.scale.setScalar(v.base * kS * HALO_K);
    extrasScale(v, v.base * kS);
    if (wearsHead(v, headPx, dt)) dressBands(v as unknown as Parameters<typeof dressBands>[0], v.base * kS, headPx);
    v.travaille = v.n.__lit = sessionSceneWorks(v.n, Date.now());
    v.jobDeFond = backgroundJob(v.n.sess) !== null;
    R.peindreSession(v, sessionSceneState(v.n), t);
    setColumn(v);
    const anime = R.anime;
    if (anime && !REDUCED) anime(v, 'agent', t, dt);
    melt(v as unknown as VizEntry, t);
    dressHead(v);
    labelSet(v.n.id, pv, cam, camDir, headPx * LABEL_K, hPx, wL, viewTag(v.n.id, hover), dN, pending);
  }
}

const HUMAN_LARGER = 3.2;

function stepHumans(
  t: number,
  dt: number,
  cam: SceneCamera,
  camDir: SceneVector3,
  pv: SceneVector3,
  hover: string | null,
  pending: PendingTag[],
  hPx: number,
  wL: number,
  tanH: number,
): void {
  for (const v of sg.hviz.values()) {
    pv.set(v.n.x as number, v.n.y as number, v.n.z as number);
    const dN = Math.max(1, pv.distanceTo(cam.position));
    const pxPerUnit = hPx / (dN * tanH);
    const main = !v.n.invite && !v.n.teammate;
    const kS = Math.max(main ? HUMAN_LARGER : 1, 5 / (v.base * pxPerUnit));
    v.sph.scale.setScalar(v.base * kS);
    v.ring.scale.setScalar(v.base * kS);
    v.halo.scale.setScalar(v.base * kS * HALO_K);
    extrasScale(v, v.base * kS);
    rendered().peindreHumain(v, t);
    if (v.n.teammate && v.halo) {
      // Presence is attached dynamically by network-update-nodes.ts outside SceneNode typing.
      const presence = v.n.presence;
      const ho = presenceHaloOpacity(presence as Parameters<typeof presenceHaloOpacity>[0], t);
      if (ho > 0 && !v.dim) {
        v.halo.visible = true;
        if (v.halo.material) { v.halo.material.opacity = ho; v.halo.material.color.set(colorsHuman(v.n as unknown as Parameters<typeof colorsHuman>[0]).de); }
      }
    }
    const anime = rendered().anime;
    if (anime && !REDUCED) anime(v, 'humain', t, dt);
    melt(v as unknown as VizEntry, t);
    // Human labels stay permanently prioritized so orientation anchors are never culled.
    labelSet(v.n.id, pv, cam, camDir, v.base * kS * pxPerUnit, hPx, wL, true, dN, pending, true);
  }
}

function stepThreads(
  t: number,
  dt: number,
  cam: SceneCamera,
  camDir: SceneVector3,
  pv: SceneVector3,
  hover: string | null,
  pending: PendingTag[],
  hPx: number,
  wL: number,
  tanH: number,
): void {
  for (const v of sg.tviz.values()) {
    pv.set(v.n.x as number, v.n.y as number, v.n.z as number);
    const dN = Math.max(1, pv.distanceTo(cam.position));
    const pxPerUnit = hPx / (dN * tanH);
    const kS = Math.max(1, 5 / (v.base * pxPerUnit));
    v.faces.scale.setScalar(v.base * kS);
    v.edges.scale.setScalar(v.base * kS);
    extrasScale(v, v.base * kS);
    const anime = rendered().anime;
    if (anime && !REDUCED) anime(v, 'fil', t, dt);
    melt(v as unknown as VizEntry, t);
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

// Skip matrix updates for hidden nodes because three.js traverses all scene objects per frame.
function rest(grp: SceneObject3D | null | undefined, key: string | null): void {
  if (!grp) return;
  if (key === null) {
    if (grp.__rest !== undefined) { delete grp.updateMatrixWorld; delete grp.__rest; }
    return;
  }
  if (grp.__rest === undefined) {
    const usual = grp.updateMatrixWorld;
    grp.updateMatrixWorld = function (force?: boolean) {
      if (grp.__rest === grp.__done) return;
      grp.__done = grp.__rest;
      usual!.call(grp, force || true);
    };
    grp.__done = null;
  }
  grp.__rest = key;
}

export function startSceneLoop(): void {
  sg.boucle = createSceneLoop({
    planifier: requestAnimationFrame,
    cancel: typeof cancelAnimationFrame === 'function' ? cancelAnimationFrame : undefined,
    horlogeMs: () => performance.now(),
    doitTourner: () => current === 'reseau' && !document.hidden && !!sg.G,
    pas(t, dt) {
    const cam = sg.G!.camera();
    // Reduce fog density on zoom-out so overview framing stays clear.
    const fog = sg.G!.scene().fog;
    if (fog && fog.base) fog.density = fogDensity(fog.base, cam.position.distanceTo(sg.G!.controls().target));
    const tanH = Math.tan((cam.fov * Math.PI / 180) / 2);
    const host = sg.host;
    const hPx = (host ? host.clientHeight : 800) / 2;
    const wL = host ? host.clientWidth : 1200;
    const camDir = cam.getWorldDirection(new sg.V!.THREE.Vector3());
    const pv = new sg.V!.THREE.Vector3();
    const hover = sg.hoverNode ? sg.hoverNode.id : null;
    const pending: PendingTag[] = [];
    if (sg.redim && sg.aviz.size) {
      sg.redim = false;
      highlight(sg.hlNode);
    }
    applySieve(t);
    stepCircuitCamera(dt);
    withRedrawCause('tidy_timer', () => stepTidy(setG5));
    readZoom();

    stepAgents(t, dt, cam, camDir, pv, hover, pending, hPx, wL, tanH);

    drawColumnLots();
    drawCircuitCrews();

    stepHumans(t, dt, cam, camDir, pv, hover, pending, hPx, wL, tanH);

    for (const v of sg.tviz.values()) rest(v.grp, null);
    stepThreads(t, dt, cam, camDir, pv, hover, pending, hPx, wL, tanH);

    // Resolve label collisions globally only after all labels have been projected.
    updateEnvelopes(cam, camDir, hPx, wL);
    if (!rendered().partition) {
      const obstacles = followIslands(cam as unknown as Parameters<typeof followIslands>[0], hPx, wL).obstacles;
      resolveCircuitNames(pending, wL, hPx * 2, hover, obstacles);
      placeCircuitCrewLabels(cam, wL, hPx * 2, obstacles);
    } else resolveTags(pending, wL, hPx * 2, hover);

    drawElectrons();
    drawCircuitThreads();
    markNetworkOpenStep(Array.isArray(sg.circuitLines) && sg.circuitLines.length > 0 ? 'first_tracks' : 'first_image');
    },
  });
  sg.boucle.reveiller();
}
