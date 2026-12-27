
import { bundle3d, noWebglMessage, webglOk, whenBundle3d } from './network-bundle.js';
import { leaveNetworkOpen, markNetworkOpenStep } from './network-open-telemetry.js';
import { current } from '../shell/state.js';
import { replayCut } from './network-timeline.js';
import { redress } from './network-viz.js';
import { frameView } from './network-frame.js';
import { getSceneCtx, graph } from './network-graph.js';
import { highlight } from './network-pointer.js';
import { sessKey } from './network-facts.js';
import { initGraph } from './network-init.js';
import { applyRendered } from './network-render-switch.js';
import { ensureToolbar } from './network-toolbar.js';
import { showPartition } from './network-partition.js';
import { rendered } from './network-renders.js';
import { resumeElectrons } from './network-electrons.js';
import { sessionTag } from './network-tags.js';
import { forgetLayout, liftSessions, setG5 } from './network-g5.js';
import { g5ActivitySig } from './network-panel-diff-pure.js';
import { sessionWorks } from './network-session-state.js';
import { markThen } from './network-city-places-pure.js';
import { barRests, canStep, stepValues } from './network-step-pure.js';
import { replaySlice } from './network-pure.js';
import { replayPlaying, temperature } from './network-timeline.js';
import { threadLiveliness } from './network-view-state.js';
import { noteContext, readOverview, collectTeammates, scaleAndTags } from './network-update-read.js';
import { syncLabels } from './network-update-labels.js';
import { newBuild, buildSessions, buildThreads, buildHumans, buildMuteHumans } from './network-update-nodes.js';
import { applyReplayVolumes, forgetDeparted, restartEngine } from './network-update-engine.js';

/** @typedef {import('./network-view-state.js').NetworkOverview} NetworkOverview */
/**
 * @type {import('./network-update-read.js').RebuildGraph}
 */
const g = /** @type {import('./network-update-read.js').RebuildGraph} */ (/** @type {unknown} */ (graph));

let lastG5ActivitySig = '';

function currentG5ActivitySig() {
  if (!g.G) return '';
  const view = rendered().circuit ? 'circuit' : 'city';
  const cut = replayCut();
  /** @type {Array<[number | string, boolean]>} */
  const entries = [];
  if (cut === null) {
    for (const n of g.G.graphData().nodes || []) {
      if (n && n.sess) entries.push([n.sess.session_id ?? n.id, sessionWorks(n.sess)]);
    }
  }
  return g5ActivitySig({ cut, view, entries });
}

addEventListener('odea:activite', () => {
  if (g.updating) return;
  if (g.G && rendered().g5 && current === 'reseau') {
    const nextSig = currentG5ActivitySig();
    if (nextSig !== lastG5ActivitySig) {
      lastG5ActivitySig = nextSig;
      setG5();
    }
  }
  if (!g.labels || !g.sessionsEtiquetees) return;
  for (const s of g.sessionsEtiquetees) {
    const el = g.labels.get(sessKey(s));
    if (el) sessionTag(el, s);
  }
});

export { noteOverviewMode } from './network-update-read.js';

/**
 * @param {NetworkOverview} rawOv
 */
export function updateGraph(rawOv) {
  ensureToolbar((/** @type {string} */ name) => applyRendered(name, replayDeferred));
  if (rendered().partition) { leaveNetworkOpen(); showPartition(rawOv.window); return; }
  // Delay scene init cleanly while lazy 3D bundle loads; panels remain usable.
  if (g.ok === null) {
    if (!webglOk() || bundle3d === 'echec') g.ok = false;
    else if (bundle3d !== 'pret') {
      whenBundle3d(() => {
        // `AgoraVendor3D` is populated asynchronously by the 3D bundle at load time.
        if (g.ok === null) g.ok = !!(/** @type {Window & { AgoraVendor3D?: unknown }} */ (window)).AgoraVendor3D;
        if (!g.ok) { leaveNetworkOpen(); noWebglMessage(); return; }
        if (current === 'reseau') getSceneCtx().renderNetwork();
      });
      return;
    } else g.ok = true;
  }
  if (!g.ok) { leaveNetworkOpen(); noWebglMessage(); return; }
  markNetworkOpenStep('library_ready');
  if (!g.G) { initGraph(replayDeferred); if (!g.G) return; }
  markNetworkOpenStep('scene_created');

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
  buildSessions(R, B);
  buildThreads(R, B);
  buildHumans(R, B, M, telling);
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
    setG5();
  }
  redress(); // Redress in place instead of G.refresh() to avoid frame-wide opacity flicker.
  if (contextChanged && !g.dragging && g.nodes.size) frameView(true, 400);
  else if (rendered().g5 && !g.framed && !g.dragging && g.nodes.size) {
    clearTimeout(g.fitT);
    frameView(false, 0);
    g.cadrageProvisoire = true;
  }
  if (fadeAgain) highlight(g.hlNode);
  resumeElectrons();
  g.stepFrom = replayCut() === null ? null : rawOv;
}

/**
 * @param {NetworkOverview} rawOv
 * @returns {boolean}
 */
function steppable(rawOv) {
  return !!g.G && !g.differe && !rendered().partition && canStep({ built: g.stepFrom, ov: rawOv, cut: replayCut(),
    city: !!rendered().city, dragging: !!g.dragging });
}

/**
 * @param {NetworkOverview} rawOv
 * @param {() => void} [after]
 * @returns {boolean}
 */
export function stepReplay(rawOv, after = () => {}) {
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

let told = { of: /** @type {NetworkOverview|null} */ (null), tags: /** @type {Map<HTMLElement, boolean>} */ (new Map()) };

/**
 * @param {NetworkOverview} rawOv
 * @returns {boolean}
 */
function settleReplay(rawOv) {
  if (!steppable(rawOv)) return false;
  const cut = replayCut();
  const w = rawOv.window, slice = replaySlice(w, cut, Date.now());
  if (!slice) return false;
  const { nodes, links } = g.G.graphData(), sessions = g.sessionsEtiquetees || [];
  stepValues({ sessions, threads: g.sceneThreads || [] }, slice.finMs, Date.now(), {
    thread: (t) => temperature(t, w), live: (t) => threadLiveliness(t, w) });
  const fadeAgain = applyReplayVolumes({ cut }, { nodes, links });
  const playing = replayPlaying();
  if (!playing || told.of !== rawOv) told = { of: playing ? rawOv : null, tags: new Map() };
  for (const s of sessions) {
    const el = g.labels?.get(sessKey(s)), works = !!(/** @type {import('./network-facts.js').SceneSession} */ (s)).__then?.works;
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
