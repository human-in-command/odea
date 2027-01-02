
import { bundle3d, clearReturnVeil, revealReturnVeil, webglOk, whenBundle3d } from './network-bundle.ts';
import { drawAgain, onRetry, recovery } from './network-recovery.ts';
import { leaveNetworkOpen, markNetworkOpenStep } from './network-open-telemetry.ts';
import { withRedrawCause } from './network-redraw-telemetry.ts';
import { current } from '../shell/state.ts';
import { replayCut } from './network-timeline.ts';
import { redress } from './network-viz.ts';
import { frameView } from './network-frame.ts';
import { getSceneCtx, graph } from './network-graph.ts';
import { highlight } from './network-pointer.ts';
import { sessKey } from './network-facts.ts';
import { initGraph } from './network-init.ts';
import { createSceneSplit } from './network-scene-split-pure.ts';
import { applyRendered } from './network-render-switch.ts';
import { ensureToolbar } from './network-toolbar.ts';
import { showPartition } from './network-partition.ts';
import { rendered } from './network-renders.ts';
import { resumeElectrons } from './network-electrons.ts';
import { threadTag } from './network-names.ts';
import { sessionTag } from './network-tags.ts';
import { forgetLayout, liftSessions, setG5 } from './network-g5.ts';
import { onPlanSettled, planSearchPending } from './network-circuit-plan.ts';
import { hostHiddenDuringSearch, markFramingDue, takeFramingDue } from './network-g5-defer-pure.ts';
import { g5ActivitySig } from './network-panel-diff-pure.ts';
import { sessionWorks } from './network-session-state.ts';
import { markThen } from './network-circuit-places-pure.ts';
import { barRests, canStep, stepValues } from './network-step-pure.ts';
import { replaySlice } from './network-pure.ts';
import { replayPlaying, temperature } from './network-timeline.ts';
import { threadLiveliness } from './network-view-state.ts';
import { noteContext, readOverview, collectTeammates, scaleAndTags } from './network-update-read.ts';
import { syncLabels } from './network-update-labels.ts';
import { newBuild, buildSessions, buildThreads, buildHumans, buildMuteHumans } from './network-update-nodes.ts';
import { applyReplayVolumes, forgetDeparted, restartEngine } from './network-update-engine.ts';
import type { NetworkOverview } from './network-view-state.ts';
import type { RebuildGraph } from './network-update-read.ts';
import type { SceneSession } from './network-facts.ts';

const g = graph as unknown as RebuildGraph;

let lastG5ActivitySig = '';

onPlanSettled(() => {
  if (current !== 'reseau' || rendered().partition || replayCut() !== null) return;
  withRedrawCause('live_overview', () => setG5());
  if (!planSearchPending() || g.g5) revealReturnVeil();
  const due = takeFramingDue(g.deferFrame, !!g.userMoved);
  g.deferFrame = undefined;
  if (due) {
    g.cadrageProvisoire = false;
    withRedrawCause('filter_or_period', () => frameView(true, 400));
  } else if (!g.framed && !g.dragging && g.nodes.size) {
    clearTimeout(g.fitT);
    frameView(false, 0);
    g.cadrageProvisoire = true;
  }
});

function currentG5ActivitySig() {
  if (!g.G) return '';
  const cut = replayCut();
  const entries: Array<[number | string, boolean]> = [];
  if (cut === null) {
    for (const n of g.G.graphData().nodes || []) {
      if (n && n.sess) entries.push([n.sess.session_id ?? n.id, sessionWorks(n.sess)]);
    }
  }
  return g5ActivitySig({ cut, entries });
}

addEventListener('odea:activite', () => {
  if (g.updating) return;
  if (g.G && rendered().g5 && current === 'reseau') {
    const nextSig = currentG5ActivitySig();
    if (nextSig !== lastG5ActivitySig) {
      lastG5ActivitySig = nextSig;
      withRedrawCause('activity_change', () => setG5());
    }
  }
  if (!g.labels || !g.sessionsEtiquetees) return;
  for (const s of g.sessionsEtiquetees) {
    const el = g.labels.get(sessKey(s));
    if (el) sessionTag(el, s);
  }
});

addEventListener('odea:network-structures', () => {
  if (!g.labels) return;
  for (const s of g.sessionsEtiquetees || []) {
    const el = g.labels.get(sessKey(s));
    if (el) sessionTag(el, s);
  }
  for (const t of g.sceneThreads || []) {
    const el = g.labels.get('t:' + t.id);
    if (el) threadTag(el, t);
  }
});

function renderAgain() {
  if (current === 'reseau') getSceneCtx().renderNetwork();
}

export { noteOverviewMode } from './network-update-read.ts';

type Scene = NonNullable<RebuildGraph['G']>;

const sceneSplit = createSceneSplit<Scene, NetworkOverview>(() => {
  const s = (globalThis as { scheduler?: { yield?: () => Promise<void> } }).scheduler;
  return s?.yield ? s.yield() : null;
});

function layOutNextTask(rawOv: NetworkOverview): boolean {
  const scene = g.G!, host = graph.host;
  if (!sceneSplit.split(scene, rawOv, drawPrepared)) return false;
  if (host) host.style.visibility = 'hidden';
  g.stepFrom = null;
  graph.boucle?.arreter();
  scene.pauseAnimation();
  return true;
}

function drawPrepared(scene: Scene, rawOv: NetworkOverview) {
  if (!hostHiddenDuringSearch(planSearchPending(), !!graph.g5)) {
    if (graph.host) graph.host.style.visibility = '';
    if (graph.labelLayer) graph.labelLayer.style.visibility = '';
  }
  if (g.G !== scene || current !== 'reseau') return;
  if (!document.hidden) { scene.resumeAnimation(); graph.boucle?.reveiller(); }
  updateGraph(rawOv);
}

export function updateGraph(rawOv: NetworkOverview) {
  if (sceneSplit.holds(g.G, rawOv)) return;
  ensureToolbar((name: string) => applyRendered(name, replayDeferred));
  if (rendered().partition) { leaveNetworkOpen(); clearReturnVeil('blocked'); showPartition(rawOv.window); return; }
  // Delay scene init cleanly while lazy 3D bundle loads; panels remain usable.
  if (g.ok === null) {
    if (!webglOk()) g.ok = false;
    else if (bundle3d !== 'pret') { clearReturnVeil('blocked'); whenBundle3d(renderAgain); return; }
    else g.ok = true;
  }
  if (!g.ok) {
    leaveNetworkOpen();
    clearReturnVeil('blocked');
    onRetry('refused', drawAgain);
    recovery.send('refuse');
    return;
  }
  markNetworkOpenStep('library_ready');
  const fresh = !g.G;
  if (fresh) { initGraph(replayDeferred); if (!g.G) { clearReturnVeil('blocked'); return; } }
  markNetworkOpenStep('scene_created');
  if (fresh && layOutNextTask(rawOv)) return;

  const C = noteContext(rawOv);
  const { contextChanged, applyReset } = C;
  const R = readOverview(rawOv);
  const M = collectTeammates(R);
  const telling = [...R.humans, ...R.guests, ...M.teammates];
  scaleAndTags(R, telling);
  syncLabels(R, M);

  R.cut = replayCut();
  R.isReplay = R.cut !== null;
  R.b2Model = M.b2Model;
  const B = newBuild();
  buildSessions(R as unknown as Parameters<typeof buildSessions>[0], B);
  buildThreads(R as unknown as Parameters<typeof buildThreads>[0], B);
  buildHumans(R as unknown as Parameters<typeof buildHumans>[0], B, M, telling);
  buildMuteHumans(R, B);
  const fadeAgain = applyReplayVolumes(R, B);
  forgetDeparted(B);
  const d = restartEngine(R, B, C);
  if (applyReset) {
    forgetLayout();
    g.ilesSig = null;
    g.ilesStyle = null;
    clearTimeout(g.decayT);
  }
  if (rendered().g5) {
    lastG5ActivitySig = currentG5ActivitySig();
    if (applyReset || contextChanged) withRedrawCause('filter_or_period', () => setG5());
    else setG5();
  }
  if (applyReset && planSearchPending()) g.deferReset = true;
  redress(); // Redress in place instead of G.refresh() to avoid frame-wide opacity flicker.
  const layoutReady = !!g.g5 || !planSearchPending();
  if (contextChanged && !g.dragging && g.nodes.size && layoutReady) {
    if (planSearchPending()) g.deferFrame = markFramingDue(!!g.userMoved);
    else {
      g.deferFrame = undefined;
      withRedrawCause('filter_or_period', () => frameView(true, 400));
    }
  } else if (rendered().g5 && !g.framed && !g.dragging && g.nodes.size && layoutReady) {
    clearTimeout(g.fitT);
    frameView(false, 0);
    g.cadrageProvisoire = true;
  }
  if (fadeAgain) highlight(g.hlNode);
  resumeElectrons();
  g.stepFrom = replayCut() === null ? null : rawOv;
  if (!planSearchPending() || g.g5) revealReturnVeil();
}

function steppable(rawOv: NetworkOverview): boolean {
  return !!g.G && !g.differe && !rendered().partition && canStep({ built: g.stepFrom, ov: rawOv, cut: replayCut(),
    dragging: !!g.dragging });
}

export function stepReplay(rawOv: NetworkOverview, after = () => {}): boolean {
  if (!steppable(rawOv)) return false;
  const slice = replaySlice(rawOv.window, replayCut(), Date.now());
  if (!slice) return false;
  const turn = g.stepTurn = (g.stepTurn || 0) + 1;
  const settle = () => { if (settleReplay(rawOv)) after(); };
  // Animated replay settles immediately because steps arrive back-to-back.
  if (replayPlaying()) { settle(); return true; }
  markThen(g.sessionsEtiquetees || [], slice.finMs, Date.now());
  liftSessions();
  const from = performance.now();
  let images = 0;
  const wait = () => {
    if (g.stepTurn !== turn || replayCut() === null) return;
    if (barRests(++images, performance.now() - from)) settle();
    else requestAnimationFrame(wait);
  };
  requestAnimationFrame(wait);
  return true;
}

let told: { of: NetworkOverview | null; tags: Map<HTMLElement, boolean> } = { of: null, tags: new Map() };

function settleReplay(rawOv: NetworkOverview): boolean {
  if (!steppable(rawOv)) return false;
  const cut = replayCut();
  const w = rawOv.window, slice = replaySlice(w, cut, Date.now());
  if (!slice) return false;
  const { nodes } = g.G.graphData(), links = Array.from(g.links.values()), sessions = g.sessionsEtiquetees || [];
  stepValues({ sessions, threads: g.sceneThreads || [] }, slice.finMs, Date.now(), {
    thread: (t) => temperature(t, w), live: (t) => threadLiveliness(t, w) });
  const fadeAgain = applyReplayVolumes({ cut }, { nodes, links });
  const playing = replayPlaying();
  if (!playing || told.of !== rawOv) told = { of: playing ? rawOv : null, tags: new Map() };
  for (const s of sessions) {
    const el = g.labels?.get(sessKey(s)), works = !!(s as SceneSession).__then?.works;
    if (!el || told.tags.get(el) === works) continue;
    sessionTag(el, s);
    if (playing) told.tags.set(el, works);
  }
  lastG5ActivitySig = currentG5ActivitySig();
  setG5();
  redress();
  if (fadeAgain) highlight(g.hlNode);
  resumeElectrons();
  return true;
}

function replayDeferred() {
  const ov = g.rawOv || g.dernierOv;
  if (!g.differe || g.dragging || !ov || !g.G) return;
  if (current !== 'reseau') return;
  updateGraph(ov);
}
