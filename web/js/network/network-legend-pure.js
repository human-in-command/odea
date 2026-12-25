// @ts-check

/**
 * @typedef {{ city?: boolean, g5?: boolean, forest?: boolean }} RenderingFlags
 */

/**
 * @param {RenderingFlags} rendering
 * @returns {string | null}
 */
export function threadsLegendKey(rendering) {
  return rendering.g5 && !rendering.city && !rendering.forest ? 'net.lg_g5' : null;
}

/**
 * @param {RenderingFlags} rendering
 * @returns {string | null}
 */
export function columnLegendKey(rendering) {
  if (rendering.city) return null;
  return rendering.g5 ? 'net.lg_col_ctx' : 'net.lg_size_msgs';
}
