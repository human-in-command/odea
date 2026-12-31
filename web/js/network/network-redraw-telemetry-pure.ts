export const NETWORK_REDRAW_COALESCE_MS = 250;
export const NETWORK_REDRAW_MIN_INTERVAL_MS = 1000;
export const NETWORK_REDRAW_MAX_PER_WINDOW = 12;
export const NETWORK_REDRAW_WINDOW_MS = 10000;

export const NETWORK_REDRAW_STEPS = ([
  'graph_rebuild',
  'layout_recompute',
  'tidy_start',
  'tidy_reaim',
  'camera_reframe',
  'scene_reinit',
] as const);

export const NETWORK_REDRAW_CAUSES = ([
  'live_overview',
  'activity_change',
  'tidy_timer',
  'tab_return',
  'filter_or_period',
  'webgl_recovery',
] as const);

export const NETWORK_REDRAW_VIEWS = ([
  'circuit',
  'partition',
] as const);

export type NetworkRedrawStep = (typeof NETWORK_REDRAW_STEPS)[number];
export type NetworkRedrawCause = (typeof NETWORK_REDRAW_CAUSES)[number];
export type NetworkRedrawView = (typeof NETWORK_REDRAW_VIEWS)[number];

export interface NetworkRedrawSample {
  step: NetworkRedrawStep | string;
  cause: NetworkRedrawCause | string;
  view: NetworkRedrawView | string;
  moved?: number;
  placed?: number;
  maxTravel?: number;
  nodes?: number;
  durationMs?: number;
}

export interface NetworkRedrawEvent {
  kind: 'network_redraw';
  step: NetworkRedrawStep;
  cause: NetworkRedrawCause;
  view: NetworkRedrawView;
  moved: number;
  nodes: number;
  durationMs: number;
  detail: string;
}

const VALID_STEPS: ReadonlySet<string> = new Set(NETWORK_REDRAW_STEPS);
const VALID_CAUSES: ReadonlySet<string> = new Set(NETWORK_REDRAW_CAUSES);
const VALID_VIEWS: ReadonlySet<string> = new Set(NETWORK_REDRAW_VIEWS);

export function isNetworkRedrawStep(value: string): value is NetworkRedrawStep {
  return VALID_STEPS.has(value);
}

export function isNetworkRedrawCause(value: string): value is NetworkRedrawCause {
  return VALID_CAUSES.has(value);
}

export function isNetworkRedrawView(value: string): value is NetworkRedrawView {
  return VALID_VIEWS.has(value);
}

function nonNegativeInt(value: unknown): number {
  const n = Number(value);
  if (!Number.isFinite(n) || n <= 0) return 0;
  return Math.floor(n);
}

function nonNegativeTenths(value: unknown): number {
  const n = Number(value);
  if (!Number.isFinite(n) || n <= 0) return 0;
  return Math.round(n * 10) / 10;
}

export function formatRedrawDetail({
  cause,
  moved,
  placed,
  maxTravel,
  nodes,
  view,
}: {
  cause: NetworkRedrawCause;
  moved: number;
  placed?: number;
  maxTravel?: number;
  nodes: number;
  view: NetworkRedrawView;
}): string {
  const added = placed === undefined ? '' : ` placed=${nonNegativeInt(placed)}`;
  const travel = maxTravel === undefined ? '' : ` max_travel=${nonNegativeTenths(maxTravel)}`;
  return `cause=${cause} moved=${nonNegativeInt(moved)}${added}${travel} nodes=${nonNegativeInt(nodes)} view=${view}`;
}

interface PendingRedraw {
  step: NetworkRedrawStep;
  cause: NetworkRedrawCause;
  view: NetworkRedrawView;
  moved: number;
  placed?: number;
  maxTravel?: number;
  nodes: number;
  durationMs: number;
  timer: unknown;
}

interface NormalizedRedraw {
  step: NetworkRedrawStep;
  cause: NetworkRedrawCause;
  view: NetworkRedrawView;
  moved: number;
  placed?: number;
  maxTravel?: number;
  nodes: number;
  durationMs: number;
}

function normalizeRedrawSample(sample: NetworkRedrawSample): NormalizedRedraw | null {
  if (
    !isNetworkRedrawStep(sample.step) ||
    !isNetworkRedrawCause(sample.cause) ||
    !isNetworkRedrawView(sample.view)
  ) {
    return null;
  }
  return {
    step: sample.step,
    cause: sample.cause,
    view: sample.view,
    moved: nonNegativeInt(sample.moved),
    ...(sample.placed !== undefined && { placed: nonNegativeInt(sample.placed) }),
    ...(sample.maxTravel !== undefined && { maxTravel: nonNegativeTenths(sample.maxTravel) }),
    nodes: nonNegativeInt(sample.nodes),
    durationMs: nonNegativeTenths(sample.durationMs),
  };
}

function buildRedrawEvent(item: NormalizedRedraw): NetworkRedrawEvent {
  return {
    kind: 'network_redraw',
    step: item.step,
    cause: item.cause,
    view: item.view,
    moved: item.moved,
    nodes: item.nodes,
    durationMs: item.durationMs,
    detail: formatRedrawDetail(item),
  };
}

function mergePendingRedraw(existing: PendingRedraw, next: NormalizedRedraw): void {
  existing.cause = next.cause;
  existing.view = next.view;
  existing.moved = Math.max(existing.moved, next.moved);
  if (next.placed !== undefined) existing.placed = Math.max(existing.placed ?? 0, next.placed);
  if (next.maxTravel !== undefined) existing.maxTravel = Math.max(existing.maxTravel ?? 0, next.maxTravel);
  existing.nodes = next.nodes;
  existing.durationMs = Math.max(existing.durationMs, next.durationMs);
}

function pruneWindow(timestamps: number[], now: number, windowMs: number): void {
  while (timestamps.length > 0 && now - timestamps[0] >= windowMs) {
    timestamps.shift();
  }
}

export function createNetworkRedrawTracker({
  setTimeout,
  clearTimeout,
  nowMs,
  onEvent,
  coalesceMs = NETWORK_REDRAW_COALESCE_MS,
  minIntervalMs = NETWORK_REDRAW_MIN_INTERVAL_MS,
  maxPerWindow = NETWORK_REDRAW_MAX_PER_WINDOW,
  windowMs = NETWORK_REDRAW_WINDOW_MS,
}: {
  setTimeout: (fn: () => void, ms: number) => unknown;
  clearTimeout: (id: unknown) => void;
  nowMs: () => number;
  onEvent?: (ev: NetworkRedrawEvent) => void;
  coalesceMs?: number;
  minIntervalMs?: number;
  maxPerWindow?: number;
  windowMs?: number;
}) {
  let active = false;
  let hidden = false;
  const lastEmittedAt = new Map<NetworkRedrawStep, number>();
  const pending = new Map<NetworkRedrawStep, PendingRedraw>();
  const emittedTimestamps: number[] = [];

  function cancelPending() {
    for (const entry of pending.values()) {
      if (entry.timer !== null) clearTimeout(entry.timer);
    }
    pending.clear();
  }

  function hasWindowBudget(now: number): boolean {
    if (maxPerWindow <= 0 || windowMs <= 0) return true;
    pruneWindow(emittedTimestamps, now, windowMs);
    return emittedTimestamps.length < maxPerWindow;
  }

  function emit(item: NormalizedRedraw): NetworkRedrawEvent | null {
    const now = nowMs();
    if (!hasWindowBudget(now)) return null;
    if (maxPerWindow > 0 && windowMs > 0) emittedTimestamps.push(now);
    lastEmittedAt.set(item.step, now);
    const ev = buildRedrawEvent(item);
    if (onEvent) onEvent(ev);
    return ev;
  }

  function enter({ hidden: isHidden = false }: { hidden?: boolean } = {}) {
    active = true;
    hidden = !!isHidden;
    if (hidden) cancelPending();
  }

  function setHidden(isHidden: boolean) {
    const nextHidden = !!isHidden;
    if (nextHidden === hidden) return;
    hidden = nextHidden;
    if (hidden) cancelPending();
  }

  function leave() {
    active = false;
    cancelPending();
    lastEmittedAt.clear();
  }

  function record(sample: NetworkRedrawSample): NetworkRedrawEvent | null {
    if (!active || hidden) return null;
    const item = normalizeRedrawSample(sample);
    if (!item) return null;
    const now = nowMs();
    if (!hasWindowBudget(now)) return null;
    const last = lastEmittedAt.get(item.step);
    const existing = pending.get(item.step);
    if (!existing && (last === undefined || minIntervalMs <= 0 || now - last >= minIntervalMs)) {
      return emit(item);
    }
    if (existing) {
      mergePendingRedraw(existing, item);
      return null;
    }
    const waitMs = Math.max(
      coalesceMs > 0 ? coalesceMs : 0,
      last !== undefined ? Math.max(0, minIntervalMs - (now - last)) : 0,
    );
    const entry: PendingRedraw = { ...item, timer: null };
    entry.timer = setTimeout(() => {
      pending.delete(item.step);
      if (!active || hidden) return;
      emit(entry);
    }, waitMs);
    pending.set(item.step, entry);
    return null;
  }

  function state() {
    return { active, hidden, pendingCount: pending.size };
  }

  return { enter, leave, setHidden, record, state };
}
