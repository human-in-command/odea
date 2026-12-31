// @ts-check

const STRETCH_KEPT = 1.25;

export function dither(rgba: Uint8ClampedArray, seed: number): void {
  let state = seed | 0 || 1, bits = 0, left = 0;
  for (let i = 0; i < rgba.length; i += 4) {
    if (!left) {
      state ^= state << 13; state ^= state >>> 17; state ^= state << 5;
      bits = state; left = 16;
    }
    const draw = bits & 3;
    bits >>>= 2; left -= 1;
    if (draw === 1 || draw === 2) continue;
    const step = draw ? 1 : -1;
    rgba[i] += step; rgba[i + 1] += step; rgba[i + 2] += step;
  }
}

export function keepsGrain(kept: { version: number; height: number } | null, version: number, height: number): boolean {
  return !!kept && kept.version === version && Math.max(height / kept.height, kept.height / height) <= STRETCH_KEPT;
}
