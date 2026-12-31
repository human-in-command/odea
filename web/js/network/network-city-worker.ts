import { tidyProjects } from './network-city-plan-pure.ts';
import type { Citizen, Ground } from './network-city-places-pure.ts';
import { trackRouter } from './network-city-tracks-pure.ts';
import type { Board, Net, Plot, Tower } from './network-city-tracks-pure.ts';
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

// A dedicated worker for the Circuit plan search: same module, own instance, so
// terminating a stale search never disturbs the track routing or the tidying.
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

export function answerTidy(data: { tidy?: unknown; projects: { repo: string; members: Citizen[]; kept: Ground }[]; nets: Net[] }) {
  const { moves, sizes, centers } = tidyProjects(data.projects, data.nets, []);
  return { tidy: data.tidy, moves, ...(sizes.size && { sizes, centers }) };
}

interface WorkerScope {
  WorkerGlobalScope?: new () => WorkerScope;
  addEventListener: (type: 'message', listener: (ev: MessageEvent) => void) => void;
  postMessage: (msg: unknown) => void;
}
interface WorkerMessage {
  tidy?: unknown;
  plan?: string;
  entry?: Entry;
  projects?: { repo: string; members: Citizen[]; kept: Ground }[];
  nets: Net[];
  towers: Tower[];
  plots: Plot[];
  kept?: Board;
  how?: Parameters<typeof trackRouter>[4];
  asked?: string;
}

const scope = globalThis as unknown as WorkerScope;
if (scope.WorkerGlobalScope && scope instanceof scope.WorkerGlobalScope) {
  scope.addEventListener('message', ({ data }: MessageEvent<WorkerMessage>) => {
    if (data.tidy) {
      scope.postMessage(answerTidy(data as Parameters<typeof answerTidy>[0]));
      return;
    }
    if (data.plan) {
      // The same pure search the main thread would run, off the main thread.
      const m = g5Model(data.entry as Entry, { nets: data.nets, replay: false });
      const made = searchCircuitPlan(m);
      scope.postMessage({ plan: circuitPlanKey(m), laid: made.laid, centers: made.centers });
      return;
    }
    const router = trackRouter(data.towers, data.plots, data.nets, data.kept, data.how);
    if (router.fresh >= DRAFT && !router.lay(() => router.drafted)) scope.postMessage({ asked: data.asked, board: router.board, draft: true });
    router.lay();
    scope.postMessage({ asked: data.asked, board: router.board, draft: false });
  });
}
