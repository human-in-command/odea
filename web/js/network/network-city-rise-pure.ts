import { CITY_CONTEXT_CAP, CITY_HEIGHT } from './network-city-places-pure.ts';

export const CITY_FLOOR = CITY_HEIGHT * 20_000 / CITY_CONTEXT_CAP;
export const CITY_PAUSE = 4;
const JOINS = 24, FALLS = 8;
const SLOWEST = 2, FASTEST = 10, TENFOLD = 4, LITTLE = 500;
const EASE = 3;
const SLICES = 3, SLICE_MIN = 5;

export function outputRate(series: number[] | null | undefined) {
  return (series || []).slice(-SLICES).reduce((sum, n) => sum + n, 0) / (SLICES * SLICE_MIN);
}

// Logarithmic ramp so 10x token rate stays smooth without flicker.
export function climbSpeed(rate: number) {
  return Math.min(FASTEST, SLOWEST + TENFOLD * Math.log10(1 + Math.max(0, rate) / LITTLE));
}

export interface Rise { h: number; speed: number; run: number; at: number }

export function rise(
  had: Rise | undefined,
  { read, rate, now, start = 0, still }: { read: number; rate: number; now: number; start?: number; still?: boolean },
): Rise {
  const wanted = climbSpeed(rate);
  if (!had) return { h: read, speed: wanted, run: start, at: now };
  const dt = Math.max(0, now - had.at);
  const h = still ? read : read > had.h ? Math.min(read, had.h + JOINS * dt) : Math.max(read, had.h - FALLS * dt);
  const speed = had.speed + (wanted - had.speed) * Math.min(1, dt / EASE);
  // Accumulate phase incrementally so speed or floor changes never jump the light.
  const run = (had.run + Math.min(dt, 1) * speed / (Math.ceil(h / CITY_FLOOR) + CITY_PAUSE)) % 1;
  return { h, speed, run, at: now };
}

export function risesForView(
  had: Map<string, Rise> | undefined,
  { round, wasRound, switched = false, snap = false, gliding = false }: {
    round: boolean;
    wasRound: boolean | undefined;
    switched?: boolean;
    snap?: boolean;
    gliding?: boolean;
  },
) {
  const reset = !!switched || wasRound !== round;
  return { rises: reset ? undefined : had, snap: reset ? true : snap && gliding };
}

// Fades out over the final quarter of prompt cache lifetime.
const FADES = 0.25;

export function cacheWarmth(
  last: string | null | undefined,
  lifetimeMin: number | null | undefined,
  nowMs: number,
) {
  const at = Date.parse(last || '');
  if (!lifetimeMin) return 1;
  if (Number.isNaN(at)) return 0;
  const left = 1 - Math.max(0, nowMs - at) / (lifetimeMin * 60_000);
  return Math.max(0, Math.min(1, left / FADES));
}
