
import { current } from '../shell/state.ts';
import { graph as sharedGraph } from './network-graph.ts';
import { rendered } from './network-renders.ts';
import { beginNetworkOpen, leaveNetworkOpen } from './network-open-telemetry.ts';
import { enterNetworkRedraw, leaveNetworkRedraw } from './network-redraw-telemetry.ts';
import { drawAgain, onRetry, recovery } from './network-recovery.ts';
import { createReturnVeil } from './network-hidden-pure.ts';
import type { ReturnVeilState } from './network-hidden-pure.ts';
import type { createSceneLoop } from './network-scene-state-pure.ts';

export interface BundleGraph {
  ok?: boolean | null;
  G: { pauseAnimation(): void; resumeAnimation(): void } | null;
  away?: { read: boolean } | null;
  boucle: ReturnType<typeof createSceneLoop> | null;
}

const graph = sharedGraph as unknown as BundleGraph;

// Lazy-loaded (~1.6 MB, 1w cache) on first 3D tab open; same-origin <script> satisfies CSP script-src 'self'.
export let bundle3d = 'absent'; // absent -> chargement -> pret | echec
const bundle3dWaits: Set<() => void> = new Set();
let script: HTMLScriptElement | null = null;
let requests = 0;

export const sceneHidden = () => window.matchMedia('(max-width: 899px)').matches && !rendered().circuit && !rendered().partition;

let revealFrame = 0;
let revealSeq = 0;

function cancelRevealFrame() {
  if (revealFrame && typeof cancelAnimationFrame === 'function') cancelAnimationFrame(revealFrame);
  revealFrame = 0;
}

function paintReturnVeil(state: ReturnVeilState) {
  revealSeq += 1;
  cancelRevealFrame();
  const wrap = document.getElementById('graph-wrap');
  if (wrap) wrap.classList.toggle('return-veiled', state === 'veiled');
}

const returnVeil = createReturnVeil({
  setTimeout: (fn, ms) => setTimeout(fn, ms),
  clearTimeout: (id) => clearTimeout(id as number),
  onChange: paintReturnVeil,
});

function isReturnVeilBlocked(): boolean {
  const wrap = document.getElementById('graph-wrap');
  return !!rendered().partition
    || sceneHidden()
    || graph.ok === false
    || !!(wrap && wrap.querySelector('.scene-notice'));
}

export function clearReturnVeil(reason: 'no_refresh' | 'failed' | 'blocked' | 'updated' = 'blocked') {
  returnVeil.send(reason);
}

export function revealReturnVeil() {
  if (returnVeil.state() !== 'veiled') {
    returnVeil.send('updated');
    return;
  }
  if (revealFrame) return;
  if (typeof requestAnimationFrame !== 'function') {
    returnVeil.send('updated');
    return;
  }
  const seq = revealSeq;
  revealFrame = requestAnimationFrame(() => {
    revealFrame = 0;
    if (seq === revealSeq) returnVeil.send('updated');
  });
}

function requestBundle3d() {
  bundle3d = 'chargement';
  const s = document.createElement('script');
  script = s;
  // A new try needs its own URL: the browser attaches the same one to the request still hanging.
  s.src = requests++ ? `/static/vendor/agora-3d.js?again=${requests}` : '/static/vendor/agora-3d.js';
  const end = (ok: boolean) => {
    if (script !== s) return;
    if (!ok) {
      bundle3d = 'echec';
      s.remove();
      leaveNetworkOpen();
      recovery.send('fail');
      clearReturnVeil('blocked');
      return;
    }
    bundle3d = 'pret';
    recovery.send('ready');
    const waits = [...bundle3dWaits];
    bundle3dWaits.clear();
    for (const cb of waits) cb();
  };
  s.onload = () => end(!!(window as Window & { AgoraVendor3D?: unknown }).AgoraVendor3D);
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

export function whenBundle3d(cb: () => void) {
  if (bundle3d === 'pret') { cb(); return; }
  bundle3dWaits.add(cb);
  if (bundle3d === 'absent') loadBundle3d();
}

export function restScene() {
  returnVeil.send('leave', { hasScene: !!graph.G, blocked: isReturnVeilBlocked() });
  if (graph.G) graph.away = { read: false };
  if (graph.boucle) graph.boucle.arreter();
  if (graph.G) graph.G.pauseAnimation();
}

export function noteRead() {
  if (graph.away && !document.hidden && !rendered().partition) graph.away.read = true;
}

export function resumeScene() {
  if (current === 'reseau' && !document.hidden) enterNetworkRedraw();
  if (rendered().partition) { pauseScene(); return; }
  if (current !== 'reseau' || document.hidden) {
    restScene();
    return;
  }
  returnVeil.send('return', { hasScene: !!graph.G, blocked: isReturnVeilBlocked() });
  if (!sceneHidden()) beginNetworkOpen();
  if (graph.ok === false) {
    recovery.send('retry');
    drawAgain();
  }
  if (graph.G) graph.G.resumeAnimation();
  if (graph.boucle) graph.boucle.reveiller();
}

export function pauseScene() {
  if (current !== 'reseau') leaveNetworkRedraw();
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
    (gl as WebGLRenderingContext | null)?.getExtension?.('WEBGL_lose_context')?.loseContext();
    return !!(window.WebGLRenderingContext && gl);
  } catch (e) { return false; }
}
