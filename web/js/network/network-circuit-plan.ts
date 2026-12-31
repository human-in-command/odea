import { graph } from './network-graph.ts';
import { g5Model } from './network-g5-window-pure.ts';
import { circuitPlanKey, peekCircuitPlan, provideCircuitPlan } from './network-g5-layout-pure.ts';
import { planWorker } from './network-city-worker.ts';
import { answerApplies, planDecision } from './network-circuit-plan-pure.ts';
import type { PlanSearchState, PlanStatus } from './network-circuit-plan-pure.ts';
import type { Entry, Settings } from './network-g5-measures-pure.ts';
import type { Layout } from './network-g5.ts';

// Beyond this wait the worker is considered stuck: the local search takes over.
const LIMIT_MS = 8000;

let worker: ReturnType<typeof planWorker> | null | undefined;
let asked: PlanSearchState = { key: null, at: 0 };
let settled: (() => void) | null = null;

export const planSearchPending = () => asked.key !== null;

export const onPlanSettled = (cb: () => void) => { settled = cb; };

// A new key replaces the in-flight search; an error or a timeout abandons the worker.
function restart() {
  worker?.terminate();
  worker = undefined;
  asked = { key: null, at: 0 };
}

function abandon() {
  worker?.terminate();
  worker = null;
  asked = { key: null, at: 0 };
}

function ensureWorker() {
  if (worker === undefined) {
    worker = planWorker((answer) => {
      if (!answerApplies(answer.plan, asked)) return;
      provideCircuitPlan(answer.plan, { laid: answer.laid, centers: answer.centers });
      asked = { key: null, at: 0 };
      settled?.();
    }, () => { abandon(); settled?.(); });
  }
  return worker;
}

// 'ready' when the plan is cached, 'defer' while the worker searches it, 'sync'
// when the local search must run (city, replay, no worker, stuck worker).
export function planStatus(entry: Entry, settings: Partial<Settings>, round: boolean, inReplay: boolean): PlanStatus {
  if (!round || inReplay) return 'sync';
  const key = circuitPlanKey(g5Model(entry, settings));
  if (peekCircuitPlan(key)) return 'ready';
  const up = ensureWorker();
  const decision = planDecision(key, false, up !== null, asked, Date.now(), LIMIT_MS);
  if (decision.drop) { abandon(); return decision.status; }
  if (decision.ask) {
    restart();
    const fresh = ensureWorker();
    if (!fresh) return 'sync';
    asked = { key, at: Date.now() };
    try {
      fresh.postMessage({ plan: key, entry, nets: settings.nets ?? [] });
    } catch {
      abandon();
      return 'sync';
    }
  }
  return decision.status;
}

// Read-only guard for layout closures created before a search started (tidy
// answers, glide ends): while a search holds an uncached key, they keep the
// held layout instead of searching on the main thread.
export function holdLayout(entry: Entry, settings: Partial<Settings>, round: boolean, inReplay: boolean): Layout | null {
  if (!round || inReplay || asked.key === null) return null;
  if (peekCircuitPlan(circuitPlanKey(g5Model(entry, settings)))) return null;
  return (graph as unknown as { g5?: Layout }).g5 ?? null;
}
