/*
 * Odea v2 — the user's interface, network-bundle.js:
 * the 3D bundle of the Network view, loaded lazily at the first opening of the tab (the vendor
 * is about 1.6 MB), the WebGL check and its fallback message, pausing and resuming the scene.
 * Owner of the bundle state (`absent` -> `chargement` -> `pret` | `echec`) and of the waiters.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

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

// The 3D bundle, lazy: "For You" is the home, 3D a secondary tab; the vendor (~1.6 MB, one
// week of server cache) only arrives at the first opening of the view. Injection of a
// same-origin <script>: the CSP script-src 'self' accepts it.
export let bundle3d = 'absent';            // absent -> chargement -> pret | echec
/** @type {Array<() => void>} */
const bundle3dWaits = [];

export const sceneHidden = () => window.matchMedia('(max-width: 899px)').matches && !rendered().circuit && !rendered().forest;

export function loadBundle3d() {
  if (bundle3d !== 'absent') return;
  // on phones, in the former City, the activity monitor replaces the scene; the bundle only arrives if the
  // screen switches to desktop format.
  if (sceneHidden()) return;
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

/**
 * `cb` as soon as the bundle is there (right away if already); the request leaves as needed:
 * several waits make a single load.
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
