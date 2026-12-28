import { fastBeatViewIds } from '../shell/screens-pure.js';

export interface PollEntry {
  name: string;
  fn: () => void;
  intervalMs?: number;
  sse: string;
  sseFactor?: number;
  sseIntervalMs?: number;
  respectHidden: boolean;
  respectResuming: boolean;
  when: (() => boolean) | null;
  timer: unknown;
  activeMs: number | null;
}

export interface PollRegisterOptions {
  intervalMs?: number;
  sse?: string;
  sseFactor?: number;
  sseIntervalMs?: number;
  respectHidden?: boolean;
  respectResuming?: boolean;
  when?: () => boolean;
}

export interface PollDeps {
  setInterval?: (fn: () => void, ms: number) => unknown;
  clearInterval?: (id: unknown) => void;
  defaultSseFactor?: number;
  isHidden?: () => boolean;
  isResuming?: () => boolean;
}

export interface PollSnapshot {
  name: string;
  intervalMs?: number;
  activeMs: number | null;
  sse: string;
  paused: boolean;
}

export interface PollRegistry {
  register: (name: string, fn: () => void, opts?: PollRegisterOptions) => (() => void);
  unregister: (name: string) => boolean;
  setSseConnected: (connected: boolean) => boolean;
  isSseConnected: () => boolean;
  list: () => PollSnapshot[];
  clearAll: () => void;
}

export const DEFAULT_SSE_FACTOR = 6;

// Views whose state arrives via no SSE event (e.g. a returning machine) keep the base cadence.
const FAST_BEAT_VIEWS = fastBeatViewIds();

export function viewNeedsFastBeat(view: string): boolean {
  return FAST_BEAT_VIEWS.includes(view);
}

export function effectiveInterval(entry: PollEntry | null | undefined, sseConnected: boolean, defaultFactor = DEFAULT_SSE_FACTOR): number | null {
  const base = entry?.intervalMs ?? 0;
  if (!entry || !(base > 0)) return null;
  if (!sseConnected) return base;
  const mode = entry.sse || 'slow';
  if (mode === 'pause') return null;
  if (mode === 'keep') return base;
  const sseMs = entry.sseIntervalMs ?? 0;
  if (sseMs > 0) return sseMs;
  const sseFactor = entry.sseFactor ?? 0;
  const factor = sseFactor > 0 ? sseFactor : defaultFactor;
  return Math.round(base * factor);
}

function newPollEntry(name: string, fn: () => void, opts: PollRegisterOptions): PollEntry {
  return {
    name,
    fn,
    intervalMs: opts.intervalMs,
    sse: opts.sse || 'slow',
    sseFactor: opts.sseFactor,
    sseIntervalMs: opts.sseIntervalMs,
    respectHidden: opts.respectHidden !== false,
    respectResuming: !!opts.respectResuming,
    when: typeof opts.when === 'function' ? opts.when : null,
    timer: null,
    activeMs: null,
  };
}

export function createPollRegistry(deps: PollDeps = {}): PollRegistry {
  const setTimer = deps.setInterval || ((fn: () => void, ms: number) => setInterval(fn, ms));
  const clearTimer = deps.clearInterval || ((id: unknown) => clearInterval(id as number));
  const configuredFactor = deps.defaultSseFactor ?? 0;
  const defaultFactor = configuredFactor > 0 ? configuredFactor : DEFAULT_SSE_FACTOR;
  const isHidden = deps.isHidden || (() => false);
  const isResuming = deps.isResuming || (() => false);

  const entries = new Map<string, PollEntry>();
  let sseConnected = false;

  function stopTimer(entry: PollEntry) {
    if (entry.timer !== null) {
      clearTimer(entry.timer);
      entry.timer = null;
    }
    entry.activeMs = null;
  }

  function startTimer(entry: PollEntry) {
    stopTimer(entry);
    const ms = effectiveInterval(entry, sseConnected, defaultFactor);
    if (ms === null) return;
    entry.activeMs = ms;
    entry.timer = setTimer(() => {
      if (entry.respectHidden && isHidden()) return;
      if (entry.respectResuming && isResuming()) return;
      if (entry.when && !entry.when()) return;
      entry.fn();
    }, ms);
  }

  function register(name: string, fn: () => void, opts: PollRegisterOptions = {}): () => void {
    if (!name || typeof fn !== 'function') {
      throw new TypeError('register(name, fn, opts) requires a name and a callback');
    }
    const prev = entries.get(name);
    if (prev) stopTimer(prev);
    const entry = newPollEntry(name, fn, opts);
    entries.set(name, entry);
    startTimer(entry);
    return () => {
      if (entries.get(name) === entry) unregister(name);
    };
  }

  function unregister(name: string): boolean {
    const entry = entries.get(name);
    if (!entry) return false;
    stopTimer(entry);
    entries.delete(name);
    return true;
  }

  function setSseConnected(connected: boolean): boolean {
    const next = !!connected;
    if (next === sseConnected) return sseConnected;
    sseConnected = next;
    for (const entry of entries.values()) {
      const targetMs = effectiveInterval(entry, sseConnected, defaultFactor);
      if (targetMs !== entry.activeMs) startTimer(entry);
    }
    return sseConnected;
  }

  function isSseConnected(): boolean {
    return sseConnected;
  }

  function list(): PollSnapshot[] {
    return Array.from(entries.values()).map((e) => ({
      name: e.name,
      intervalMs: e.intervalMs,
      activeMs: e.activeMs,
      sse: e.sse,
      paused: e.timer === null,
    }));
  }

  function clearAll() {
    for (const entry of entries.values()) stopTimer(entry);
    entries.clear();
  }

  return { register, unregister, setSseConnected, isSseConnected, list, clearAll };
}
