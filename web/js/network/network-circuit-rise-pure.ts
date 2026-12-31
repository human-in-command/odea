export const CIRCUIT_PAUSE = 4;
const SLICES = 3, SLICE_MIN = 5;

export function outputRate(series: number[] | null | undefined) {
  return (series || []).slice(-SLICES).reduce((sum, n) => sum + n, 0) / (SLICES * SLICE_MIN);
}

// Logarithmic ramp so 10x token rate stays smooth without flicker.

// Fades out over the final quarter of prompt cache lifetime.
