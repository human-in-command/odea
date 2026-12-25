/*
 * Odea v2 — the user's interface, network-city-worker.js:
 * lays the tracks of the city off the main thread. The page imports it to start the worker, the
 * worker runs this same file: a board asked, a board answered, and before it, when much of it is new,
 * a draft of the same board: every track laid, those that cross not yet laid again.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { tidyProjects } from './network-city-plan-pure.js';
import { trackRouter } from './network-city-tracks-pure.js';

/**
 * Starts the worker, or gives null where a module cannot run as one.
 * @param {(asked: string, board: import('./network-city-tracks-pure.js').Board, draft: boolean) => void} laid
 * @param {() => void} failed
 * @param {(answer: object) => void} [tidied]
 */
export function tracksWorker(laid, failed, tidied) {
  if (typeof Worker === 'undefined') return null;
  try {
    const worker = new Worker(import.meta.url, { type: 'module' });
    worker.addEventListener('message', ({ data }) => (data.tidy ? tidied?.(data) : laid(data.asked, data.board, data.draft)));
    worker.addEventListener('error', failed);
    return worker;
  } catch { return null; }
}

/** From how many new nets a draft is worth showing: fewer are laid in the blink of an eye. */
const DRAFT = 30;

export function answerTidy(/** @type {any} */ data) {
  const at = /** @type {import('./network-city-tracks-pure.js').Tower[]} */ (data.towers);
  const { moves, towers } = tidyProjects(data.projects, data.nets, at);
  const router = moves.length ? trackRouter(towers, data.plots, data.tracks, data.kept, data.how) : null;
  router?.lay();
  return { tidy: data.tidy, moves, board: router?.board };
}

const scope = /** @type {any} */ (globalThis);
if (scope.WorkerGlobalScope && scope instanceof scope.WorkerGlobalScope) {
  scope.addEventListener('message', (/** @type {MessageEvent} */ { data }) => {
    if (data.tidy) {
      scope.postMessage(answerTidy(data));
      return;
    }
    const router = trackRouter(data.towers, data.plots, data.nets, data.kept, data.how);
    if (router.fresh >= DRAFT && !router.lay(() => router.drafted)) scope.postMessage({ asked: data.asked, board: router.board, draft: true });
    router.lay();
    scope.postMessage({ asked: data.asked, board: router.board, draft: false });
  });
}
