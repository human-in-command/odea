// @ts-check
/*
 * Odea v2 — network-legend-pure.js: which legend texts the Network scene shows for the
 * rendering in use: the thread line (the city lays its threads on the ground, the Plain
 * rendering keeps its text) and the column line. DOM-free: the caller passes the flags of
 * the rendering (`city`, `g5`) and sets the texts (network-toolbar.js).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

/**
 * @typedef {{ city?: boolean, g5?: boolean }} RenderingFlags
 */

/**
 * The text key of the thread line of the legend, or null when the rendering shows no thread
 * line (without the g5 layout).
 * @param {RenderingFlags} rendu the flags of the rendering in use
 * @returns {string | null}
 */
export function threadsLegendKey(rendu) {
  if (!rendu.g5) return null;
  return rendu.city ? 'net.lg_g5_city' : 'net.lg_g5';
}

/**
 * The text key of the column line of the legend: what a column says in this rendering.
 * @param {RenderingFlags} rendu the flags of the rendering in use
 * @returns {string}
 */
export function columnLegendKey(rendu) {
  if (rendu.city) return 'net.lg_col_work';
  return rendu.g5 ? 'net.lg_col_ctx' : 'net.lg_size_msgs';
}
