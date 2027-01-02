
export interface RebuildState {
  sig: unknown;
  nodesSig: unknown;
  pendingPeriod: boolean;
}

export function rebuildState(): RebuildState {
  return { sig: undefined, nodesSig: undefined, pendingPeriod: false };
}

export function rebuildFingerprint({
  sig,
  nodesSig,
  nodesOnly,
}: {
  sig: readonly string[];
  nodesSig: string;
  nodesOnly: boolean;
}): string {
  return nodesOnly ? nodesSig : [...sig].sort().join('|');
}

export function countAddedNodes(
  knownIds: ReadonlySet<string> | null | undefined,
  nodeIds: readonly string[],
): number {
  if (!knownIds) return nodeIds.length;
  let added = 0;
  for (const id of nodeIds) {
    if (!knownIds.has(id)) added += 1;
  }
  return added;
}

export function decide(state: RebuildState, { signature: fingerprint, nodesSig, glissement: swipe, framed, periodChanged }: { signature: unknown, nodesSig: unknown, glissement: boolean, framed: boolean, periodChanged: boolean }) {
  const period = !!(state.pendingPeriod || periodChanged);
  if (fingerprint !== state.sig && !swipe) {
    return {
      state: { sig: fingerprint, nodesSig, pendingPeriod: false },
      reconstruire: true,
      recadrer: !!framed && (period || nodesSig !== state.nodesSig),
      period: period,
    };
  }
  return {
    state: { sig: state.sig, nodesSig: state.nodesSig,
            pendingPeriod: swipe && fingerprint !== state.sig ? period : false },
    reconstruire: false,
    recadrer: false,
    period: false,
  };
}

export function createSwipe({ garde: guard, minuterie: timer, surFin: onEnd }: { garde: number, minuterie: { clearTimeout: (t: number | null) => void, setTimeout: (fn: () => void, ms: number) => number }, surFin?: () => void }) {
  let isActive = false;
    let t: number|null = null;
  const end = () => {
    if (!isActive) return;
    isActive = false;
    timer.clearTimeout(t);
    t = null;
    if (onEnd) onEnd();
  };
  return {
    active: () => isActive,
    debut() {
      isActive = true;
      timer.clearTimeout(t);
      t = timer.setTimeout(end, guard);
    },
    fin: end,
  };
}

export function createSceneLoop({ planifier: schedule, cancel, horlogeMs: clockMs, doitTourner: mustRun, pas }: { planifier: (fn: (t: number) => void) => number, cancel?: (id: number) => void, horlogeMs: () => number, doitTourner: () => boolean, pas: (t: number, dt: number) => void }) {
  let id = 0;
  let lastT = 0;
    function tick(t: number) {
    id = 0;
    if (!mustRun()) return;
    const dt = Math.min(100, Math.max(0, t - lastT));
    lastT = t;
    pas(t, dt);
    if (mustRun() && id === 0) id = schedule(tick) || 1;
  }
  return {
    get active() { return id !== 0; },
    reveiller() {
      if (id !== 0 || !mustRun()) return false;
      lastT = clockMs();
      id = schedule(tick) || 1;
      return true;
    },
    arreter() {
      if (id === 0) return;
      if (cancel) cancel(id);
      id = 0;
    },
  };
}
