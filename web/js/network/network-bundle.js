
import { $, h } from '../core/core.js';
import { current } from '../shell/state.js';
import { graph as sharedGraph } from './network-graph.js';
import { rendered } from './network-renders.js';
import { tp } from '../i18n/i18n-pure.js';
import { sceneRests } from './network-forest-rest-pure.js';

/**
 * @typedef {{ G: import('./network-style-3d.js').Lib3d, boucle: ReturnType<typeof import('./network-scene-state-pure.js').createSceneLoop> | null }} BundleGraph
 */

/** @type {BundleGraph} */
const graph = /** @type {BundleGraph} */ (/** @type {unknown} */ (sharedGraph));

// Lazy-loaded (~1.6 MB, 1w cache) on first 3D tab open; same-origin <script> satisfies CSP script-src 'self'.
export let bundle3d = 'absent'; // absent -> chargement -> pret | echec
/** @type {Array<() => void>} */
const bundle3dWaits = [];

export const sceneHidden = () => window.matchMedia('(max-width: 899px)').matches && !rendered().circuit && !rendered().forest && !rendered().partition;

export function loadBundle3d() {
  if (bundle3d !== 'absent') return;
  // On narrow viewports in City mode the activity monitor replaces 3D; defer load until desktop width.
  if (sceneHidden() || rendered().partition) return;
  bundle3d = 'chargement';
  const s = document.createElement('script');
  s.src = '/static/vendor/agora-3d.js';
  /** @param {boolean} ok */
  const end = (ok) => {
    bundle3d = ok ? 'pret' : 'echec';
    const waits = bundle3dWaits.splice(0);
    for (const cb of waits) cb();
  };
  s.onload = () => end(true);
  s.onerror = () => end(false);
  document.head.appendChild(s);
}

// Coalesce concurrent callers into a single script load.
/**
 * @param {() => void} cb
 */
export function whenBundle3d(cb) {
  if (bundle3d === 'pret') { cb(); return; }
  bundle3dWaits.push(cb);
  loadBundle3d();
}

/** @typedef {{ wanted: () => boolean, sync: (on: boolean) => void }} ForestNewHook */
/** @type {ForestNewHook} */
let forestNew = { wanted: () => false, sync: () => {} };

/** @param {ForestNewHook} hook */
export function bindForestNew(hook) { forestNew = hook; }

export function forestNewHolds() { return forestNew.wanted(); }

export function restScene() {
  if (graph.boucle) graph.boucle.arreter();
  if (graph.G) graph.G.pauseAnimation();
}

export function resumeScene() {
  if (rendered().partition) { pauseScene(); return; }
  const onForest = forestNew.wanted();
  if (sceneRests({ onNetwork: current === 'reseau', hidden: document.hidden, forestNew: onForest })) {
    restScene();
    forestNew.sync(onForest);
    return;
  }
  forestNew.sync(false);
  if (graph.G) graph.G.resumeAnimation();
  if (graph.boucle) graph.boucle.reveiller();
}

export function pauseScene() {
  restScene();
  forestNew.sync(false);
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
    return !!(window.WebGLRenderingContext && (c.getContext('webgl2') || c.getContext('webgl')));
  } catch (e) { return false; }
}

export function noWebglMessage() {
  const w = $('#graph-wrap');
  if ($('.no-webgl', w)) return;
  w.appendChild(h('div', { class: 'no-webgl' },
    h('b', { text: tp('net.webgl_title') }),
    tp('net.webgl_missing'),
    tp('net.webgl_fallback')));
}
