import { mendProjects } from './network-circuit-project-tidy-pure.ts';
import type { MendRequest } from './network-circuit-project-tidy-pure.ts';
import { trackRouter } from './network-circuit-routing-pure.ts';
import type { Board, Net, Plot, Tower } from './network-circuit-routing-pure.ts';
import { g5Model } from './network-g5-window-pure.ts';
import { circuitPlanKey, searchCircuitPlan } from './network-g5-layout-pure.ts';
import type { CircuitPlan } from './network-g5-layout-pure.ts';
import type { Entry } from './network-g5-measures-pure.ts';

export interface PlanAnswer {
  plan: string;
  laid: CircuitPlan['laid'];
  centers: CircuitPlan['centers'];
}

export function tracksWorker(
  laid: (asked: string, board: Board, draft: boolean) => void,
  failed: () => void,
  tidied?: (answer: object) => void,
) {
  if (typeof Worker === 'undefined') return null;
  try {
    const worker = new Worker(import.meta.url, { type: 'module' });
    worker.addEventListener('message', ({ data }) => (data.tidy ? tidied?.(data) : laid(data.asked, data.board, data.draft)));
    worker.addEventListener('error', failed);
    return worker;
  } catch { return null; }
}

// #2566: own instance, so terminating a stale search never disturbs track routing or tidying.
export function planWorker(laid: (answer: PlanAnswer) => void, failed: () => void) {
  if (typeof Worker === 'undefined') return null;
  try {
    const worker = new Worker(import.meta.url, { type: 'module' });
    worker.addEventListener('message', ({ data }) => { if (data && typeof data.plan === 'string') laid(data as PlanAnswer); });
    worker.addEventListener('error', failed);
    return worker;
  } catch { return null; }
}

// Skip draft postMessage below 30 fresh nets (routed faster than a frame).
const DRAFT = 30;

export const answerTidy = ({ tidy, ...asked }: MendRequest & { tidy?: unknown }) => ({ tidy, moves: mendProjects(asked) });

interface WorkerScope {
  WorkerGlobalScope?: new () => WorkerScope;
  addEventListener: (type: 'message', listener: (ev: MessageEvent) => void) => void;
  postMessage: (msg: unknown) => void;
}
interface WorkerMessage {
  tidy?: unknown;
  plan?: string;
  entry?: Entry;
  nets: Net[];
  towers: Tower[];
  plots: Plot[];
  kept?: Board;
  how?: Parameters<typeof trackRouter>[4];
  untangle?: boolean;
  asked?: string;
}

const scope = globalThis as unknown as WorkerScope;
if (scope.WorkerGlobalScope && scope instanceof scope.WorkerGlobalScope) {
  scope.addEventListener('message', ({ data }: MessageEvent<WorkerMessage>) => {
    if (data.tidy) {
      scope.postMessage(answerTidy(data as unknown as Parameters<typeof answerTidy>[0]));
      return;
    }
    if (data.plan) {
      const m = g5Model(data.entry as Entry, { nets: data.nets, replay: false });
      const made = searchCircuitPlan(m);
      scope.postMessage({ plan: circuitPlanKey(m), laid: made.laid, centers: made.centers });
      return;
    }
    const router = trackRouter(data.towers, data.plots, data.nets, data.kept, { ...data.how, untangle: data.untangle });
    if (router.fresh >= DRAFT && !router.lay(() => router.drafted)) scope.postMessage({ asked: data.asked, board: router.board, draft: true });
    router.lay();
    scope.postMessage({ asked: data.asked, board: router.board, draft: false });
  });
}
