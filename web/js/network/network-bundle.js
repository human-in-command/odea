
import { current } from '../shell/state.ts';
import { graph as sharedGraph } from './network-graph.ts';
import { rendered } from './network-renders.js';
import { beginNetworkOpen, leaveNetworkOpen } from './network-open-telemetry.js';
import { drawAgain, onRetry, recovery } from './network-recovery.js';

/**
 * @typedef {{ ok?: boolean|null, G: import('./network-style-3d.js').Lib3d, away?: {read: boolean}|null,
 *   boucle: ReturnType<typeof import('./network-scene-state-pure.ts').createSceneLoop> | null }} BundleGraph
 */

/** @type {BundleGraph} */
const graph = /** @type {BundleGraph} */ (/** @type {unknown} */ (sharedGraph));

// Lazy-loaded (~1.6 MB, 1w cache) on first 3D tab open; same-origin <script> satisfies CSP script-src 'self'.
export let bundle3d = 'absent'; // absent -> chargement -> pret | echec
/** @type {Set<() => void>} */
const bundle3dWaits = new Set();
/** @type {HTMLScriptElement | null} */
let script = null;
let requests = 0;

export const sceneHidden = () => window.matchMedia('(max-width: 899px)').matches && !rendered().circuit && !rendered().partition;

function requestBundle3d() {
  bundle3d = 'chargement';
  const s = document.createElement('script');
  script = s;
  // A new try needs its own URL: the browser attaches the same one to the request still hanging.
  s.src = requests++ ? `/static/vendor/agora-3d.js?again=${requests}` : '/static/vendor/agora-3d.js';
  /** @param {boolean} ok */
  const end = (ok) => {
    if (script !== s) return;
    if (!ok) {
      bundle3d = 'echec';
      s.remove();
      leaveNetworkOpen();
      recovery.send('fail');
      return;
    }
    bundle3d = 'pret';
    recovery.send('ready');
    const waits = [...bundle3dWaits];
    bundle3dWaits.clear();
    for (const cb of waits) cb();
  };
  s.onload = () => end(!!(/** @type {Window & { AgoraVendor3D?: unknown }} */ (window)).AgoraVendor3D);
  s.onerror = () => end(false);
  document.head.appendChild(s);
}

function reloadBundle3d() {
  if (script) script.remove();
  requestBundle3d();
}

export function loadBundle3d() {
  if (bundle3d === 'pret' || bundle3d === 'chargement') return;
  // On narrow viewports in City mode the activity monitor replaces 3D; defer load until desktop width.
  if (sceneHidden() || rendered().partition) return;
  onRetry('late', reloadBundle3d);
  onRetry('failed', reloadBundle3d);
  recovery.send('load');
  requestBundle3d();
}

/**
 * @param {() => void} cb
 */
export function whenBundle3d(cb) {
  if (bundle3d === 'pret') { cb(); return; }
  bundle3dWaits.add(cb);
  if (bundle3d === 'absent') loadBundle3d();
}

export function restScene() {
  if (graph.G) graph.away = { read: false };
  if (graph.boucle) graph.boucle.arreter();
  if (graph.G) graph.G.pauseAnimation();
}

export function noteRead() {
  if (graph.away && !document.hidden && !rendered().partition) graph.away.read = true;
}

export function resumeScene() {
  if (rendered().partition) { pauseScene(); return; }
  if (current !== 'reseau' || document.hidden) {
    restScene();
    return;
  }
  if (!sceneHidden()) beginNetworkOpen();
  if (graph.ok === false) {
    recovery.send('retry');
    drawAgain();
  }
  if (graph.G) graph.G.resumeAnimation();
  if (graph.boucle) graph.boucle.reveiller();
}

export function pauseScene() {
  if (current !== 'reseau' || rendered().partition) leaveNetworkOpen();
  restScene();
}

document.addEventListener('visibilitychange', () => {
  if (document.hidden) {
    pauseScene();
  } else if (current === 'reseau') {
    resumeScene();
  }
});

export function webglOk() {
  try {
    const c = document.createElement('canvas');
    const gl = c.getContext('webgl2') || c.getContext('webgl');
    /** @type {WebGLRenderingContext | null} */ (gl)?.getExtension?.('WEBGL_lose_context')?.loseContext();
    return !!(window.WebGLRenderingContext && gl);
  } catch (e) { return false; }
}
