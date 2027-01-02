import { graph } from './network-graph.ts';
import { g5Model } from './network-g5-window-pure.ts';
import { circuitPlanKey, hasStandingSeat, peekCircuitPlan, provideCircuitPlan, wantsWholePlan } from './network-g5-layout-pure.ts';
import { planWorker } from './network-circuit-worker.ts';
import { answerApplies, cleared, nextAsked, planDecision } from './network-circuit-plan-pure.ts';
import type { PlanSearchState, PlanStatus } from './network-circuit-plan-pure.ts';
import type { Entry, Settings } from './network-g5-measures-pure.ts';
import type { Layout } from './network-g5.ts';

const LIMIT_MS = 8000;

let worker: ReturnType<typeof planWorker> | null | undefined;
let asked: PlanSearchState = cleared();
let settled: (() => void) | null = null;

export const planSearchPending = () => asked.key !== null;

export const onPlanSettled = (cb: () => void) => { settled = cb; };

function restart() {
  worker?.terminate();
  worker = undefined;
}

function abandon() {
  worker?.terminate();
  worker = null;
  asked = cleared();
}

function ensureWorker() {
  if (worker === undefined) {
    worker = planWorker((answer) => {
      if (!answerApplies(answer.plan, asked)) return;
      provideCircuitPlan(answer.plan, { laid: answer.laid, centers: answer.centers });
      asked = cleared();
      settled?.();
    }, () => { abandon(); settled?.(); });
  }
  return worker;
}

export function planStatus(entry: Entry, settings: Partial<Settings>, inReplay: boolean): PlanStatus {
  if (inReplay) return 'sync';
  if (hasStandingSeat(entry, settings.seats)) return 'ready';
  const m = g5Model(entry, settings);
  if (!wantsWholePlan(m)) return 'ready';
  const key = circuitPlanKey(m);
  if (peekCircuitPlan(key)) return 'ready';
  const up = ensureWorker();
  const decision = planDecision(key, false, up !== null, asked, Date.now(), LIMIT_MS);
  if (decision.drop === 'abandon') { abandon(); return decision.status; }
  if (decision.drop === 'restart') restart();
  if (decision.ask) {
    const fresh = ensureWorker();
    if (!fresh) { abandon(); return 'sync'; }
    asked = nextAsked(asked, key, Date.now(), decision.timedOut);
    try {
      fresh.postMessage({ plan: key, entry, nets: settings.nets ?? [] });
    } catch {
      abandon();
      return 'sync';
    }
  }
  return decision.status;
}

// #2566: closures created before a search started (tidy answers, glide ends)
// keep the held layout instead of searching on the main thread.
export function holdLayout(entry: Entry, settings: Partial<Settings>, inReplay: boolean): Layout | null {
  if (inReplay || asked.key === null) return null;
  if (hasStandingSeat(entry, settings.seats)) return null;
  const m = g5Model(entry, settings);
  if (!wantsWholePlan(m) || peekCircuitPlan(circuitPlanKey(m))) return null;
  return (graph as unknown as { g5?: Layout }).g5 ?? null;
}
