// @ts-check
/*
 * Odea v2 — network-legend-pure.js: which legend texts the Network scene shows for the
 * rendering in use: the thread line (the city lays its threads on the ground, the Plain
 * rendering keeps its text) and the column line. DOM-free: the caller passes the flags of
 * the rendering (`city`, `g5`, `forest`) and sets the texts (network-toolbar.js).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

/**
 * @typedef {{ city?: boolean, g5?: boolean, forest?: boolean }} RenderingFlags
 */

/**
 * The text key of the thread line of the legend, or null when the rendering shows no thread
 * line: without the g5 layout, and in the forest, which draws no thread yet.
 * @param {RenderingFlags} rendering the flags of the rendering in use
 * @returns {string | null}
 */
export function threadsLegendKey(rendering) {
  if (!rendering.g5 || rendering.forest) return null;
  return rendering.city ? 'net.lg_g5_city' : 'net.lg_g5';
}

/**
 * The text key of the column line of the legend: what a column says in this rendering.
 * @param {RenderingFlags} rendering the flags of the rendering in use
 * @returns {string}
 */
export function columnLegendKey(rendering) {
  if (rendering.forest) return 'net.lg_col_forest';
  if (rendering.city) return 'net.lg_col_work';
  return rendering.g5 ? 'net.lg_col_ctx' : 'net.lg_size_msgs';
}
