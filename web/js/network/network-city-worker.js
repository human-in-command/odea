
import { tidyProjects } from './network-city-plan-pure.js';
import { trackRouter } from './network-city-tracks-pure.js';

/**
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

// Skip draft postMessage below 30 fresh nets (routed faster than a frame).
const DRAFT = 30;

export function answerTidy(/** @type {any} */ data) {
  const at = /** @type {import('./network-city-tracks-pure.js').Tower[]} */ (data.towers);
  const { moves, towers, sizes, present, centers } = tidyProjects(data.projects, data.nets, at);
  const router = moves.length ? trackRouter(towers, data.plots, data.tracks, data.kept, data.how) : null;
  router?.lay();
  return { tidy: data.tidy, moves, ...(sizes.size && { sizes, present, centers }), board: router?.board, ...(moves.length && { towers }) };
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
