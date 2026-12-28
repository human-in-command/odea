
export type RenderingFlags = { city?: boolean; g5?: boolean };

export function threadsLegendKey(rendering: RenderingFlags): string | null {
  return rendering.g5 && !rendering.city ? 'net.lg_g5' : null;
}

export function columnLegendKey(rendering: RenderingFlags): string | null {
  if (rendering.city) return null;
  return rendering.g5 ? 'net.lg_col_ctx' : 'net.lg_size_msgs';
}
