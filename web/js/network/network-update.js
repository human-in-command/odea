/*
 * Odea v2 — the user's interface, network-update.js:
 * the rebuild of the Network scene at each view read: which filtered period and context apply,
 * the nodes (sessions, threads, humans, guests, teammates) and links of the read, what leaves,
 * what restarts the engine, and the deferred replay after a gesture. Owner of the node and link
 * maps (`graph.nodes`, `graph.links`) and of the rebuild signatures (`graph.decision`).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { bundle3d, noWebglMessage, webglOk, whenBundle3d } from './network-bundle.js';
import { current } from '../shell/state.js';
import { replayCut } from './network-timeline.js';
import { redress } from './network-viz.js';
import { frameView } from './network-frame.js';
import { getSceneCtx, graph } from './network-graph.js';
import { highlight } from './network-pointer.js';
import { sessKey } from './network-facts.js';
import { initGraph } from './network-init.js';
import { rendered } from './network-renders.js';
import { resumeElectrons } from './network-electrons.js';
import { sessionTag } from './network-tags.js';
import { forgetLayout, liftSessions, setG5 } from './network-g5.js';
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
 * The scene graph typed for the rebuild (`RebuildGraph`, network-update-read.js): the same
 * object as `graph` (network-graph.js), no copy; the double cast follows `sceneGraph()`
 * (network-facts.js).
 * @type {import('./network-update-read.js').RebuildGraph}
 */
const g = /** @type {import('./network-update-read.js').RebuildGraph} */ (/** @type {unknown} */ (graph));

/**
 * the reread activity (every 20 s, activity.js) updates the cards without waiting for the
 * next view read.
 */
addEventListener('odea:activite', () => {
  if (g.updating) return;
  // who works comes to the front on its island, the plate counts
  if (g.G && rendered().g5 && current === 'reseau') setG5();
  if (!g.labels || !g.sessionsEtiquetees) return;
  for (const s of g.sessionsEtiquetees) {
    const el = g.labels.get(sessKey(s));
    if (el) sessionTag(el, s);
  }
});

export { noteOverviewMode } from './network-update-read.js';

/**
 * Rebuild the scene from an overview read: phases in order, each in its own module
 * (read, teammates, labels, nodes and links, engine). Waits for the 3D bundle on first call.
 * @param {NetworkOverview} rawOv
 */
export function updateGraph(rawOv) {
  // The WebGL verdict is only set once; the bundle may still be on its way (loaded at the
  // first opening of the tab). During loading, the scene waits: the panels stay, complete.
  if (g.ok === null) {
    if (!webglOk() || bundle3d === 'echec') g.ok = false;
    else if (bundle3d !== 'pret') {
      whenBundle3d(() => {
        // `AgoraVendor3D` is set by the 3D bundle itself when it loads (network-bundle.js);
        // no declaration exists for that runtime global.
        if (g.ok === null) g.ok = !!(/** @type {Window & { AgoraVendor3D?: unknown }} */ (window)).AgoraVendor3D;
        if (!g.ok) { noWebglMessage(); return; }
        if (current === 'reseau') getSceneCtx().renderNetwork();
      });
      return;
    } else g.ok = true;
  }
  if (!g.ok) { noWebglMessage(); return; }
  if (!g.G) { initGraph(replayDeferred); if (!g.G) return; }

  const C = noteContext(rawOv);
  const { contextChanged, applyReset } = C;
  const R = readOverview(rawOv);
  const M = collectTeammates(R);
  const telling = [...R.humans, ...R.guests, ...M.teammates];
  scaleAndTags(R, telling);
  syncLabels(R, M);

  // Nodes keep their object (hence place); only fields move. One ball per session of the
  // period: color by agent (server slot), size by its messages.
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
    forgetLayout();   // a new period is like a load
    g.ilesSig = null;
    g.ilesStyle = null;
    clearTimeout(g.decayT);
  }
  if (rendered().g5) setG5();   // the layout follows data (context, work, threads)
  redress(); // re-evaluates threads and sessions in place (no more G.refresh(): the scene blinked)
  if (contextChanged && !g.dragging && g.nodes.size) frameView(true, 400);
  else if (rendered().g5 && !g.framed && !g.dragging && g.nodes.size) {
    clearTimeout(g.fitT);
    frameView(false, 0);
    g.cadrageProvisoire = true;
  }
  if (fadeAgain) highlight(g.hlNode); // dims what has not spoken yet
  resumeElectrons(); // those waiting for a new line
  g.stepFrom = replayCut() === null ? null : rawOv;
}

/**
 * Whether the scene as built can take a step of the time bar (`canStep`).
 * @param {NetworkOverview} rawOv
 * @returns {boolean}
 */
function steppable(rawOv) {
  return !!g.G && !g.differe && canStep({ built: g.stepFrom, ov: rawOv, cut: replayCut(),
    city: !!rendered().city, dragging: !!g.dragging });
}

/**
 * A step of the time bar in the City and the Forest, on the scene as built: the heights at
 * once, the rest when the bar rests, then `after`. During the animated replay, all at once.
 * False when the scene must be rebuilt instead.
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
  if (replayPlaying()) { settle(); return true; }   // its steps follow each other too closely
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

/** What the names said at the last step of a playback: whether each session works. */
let told = { of: /** @type {NetworkOverview|null} */ (null), tags: /** @type {Map<HTMLElement, boolean>} */ (new Map()) };

/**
 * The bar rests: labels, threads, projects and looks take the slice shown.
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
  // from one step of a playback to the next, only who works changes on a name
  const playing = replayPlaying();
  if (!playing || told.of !== rawOv) told = { of: playing ? rawOv : null, tags: new Map() };
  for (const s of sessions) {
    const el = g.labels?.get(sessKey(s)), works = !!(/** @type {import('./network-facts.js').SceneSession} */ (s)).__then?.works;
    if (!el || told.tags.get(el) === works) continue;
    sessionTag(el, s);
    if (playing) told.tags.set(el, works);
  }
  setG5();         // the heights, and the projects when who works in them changed
  redress();       // the looks of threads and sessions
  if (fadeAgain) highlight(g.hlNode);
  resumeElectrons();
  return true;
}

/**
 * replays the last read once the drag is over, if a rebuild was waiting for it.
 */
function replayDeferred() {
  const ov = g.rawOv || g.dernierOv;
  if (!g.differe || g.dragging || !ov || !g.G) return;
  if (current !== 'reseau') return; // the next opening of the tab renders everything
  updateGraph(ov);
}
