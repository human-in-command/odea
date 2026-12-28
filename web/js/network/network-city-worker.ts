import { tidyProjects } from './network-city-plan-pure.ts';
import type { Citizen, Ground } from './network-city-places-pure.ts';
import { trackRouter } from './network-city-tracks-pure.ts';
import type { Board, Net, Plot, Tower } from './network-city-tracks-pure.ts';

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
    const router = trackRouter(data.towers, data.plots, data.nets, data.kept, data.how);
    if (router.fresh >= DRAFT && !router.lay(() => router.drafted)) scope.postMessage({ asked: data.asked, board: router.board, draft: true });
    router.lay();
    scope.postMessage({ asked: data.asked, board: router.board, draft: false });
  });
}
