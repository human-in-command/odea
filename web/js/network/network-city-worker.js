/*
 * Odea v2 — the user's interface, network-city-worker.js:
 * lays the tracks of the city off the main thread. The page imports it to start the worker, the
 * worker runs this same file: a board asked, a board answered.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { trackRouter } from './network-city-tracks-pure.js';

/**
 * Starts the worker, or gives null where a module cannot run as one.
 * @param {(asked: string, board: import('./network-city-tracks-pure.js').Board) => void} laid
 * @param {() => void} failed
 */
export function tracksWorker(laid, failed) {
  if (typeof Worker === 'undefined') return null;
  try {
    const worker = new Worker(import.meta.url, { type: 'module' });
    worker.addEventListener('message', ({ data }) => laid(data.asked, data.board));
    worker.addEventListener('error', failed);
    return worker;
  } catch { return null; }
}

const scope = /** @type {any} */ (globalThis);
if (scope.WorkerGlobalScope && scope instanceof scope.WorkerGlobalScope) {
  scope.addEventListener('message', (/** @type {MessageEvent} */ { data }) => {
    const router = trackRouter(data.towers, data.plots, data.nets, data.kept);
    router.lay();
    scope.postMessage({ asked: data.asked, board: router.board });
  });
}
