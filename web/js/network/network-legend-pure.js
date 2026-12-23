// @ts-check
/*
 * Odea v2 — network-legend-pure.js: which legend texts the Network scene shows for the
 * rendering in use: the thread line and the column line. The city has none: it is read as it is
 * seen, and its panel keeps only what one sets there. DOM-free: the caller passes the flags of
 * the rendering (`city`, `g5`, `forest`) and sets the texts (network-toolbar.js).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

/**
 * @typedef {{ city?: boolean, g5?: boolean, forest?: boolean }} RenderingFlags
 */

/**
 * The text key of the thread line of the legend, or null when the rendering shows no thread
 * line: without the g5 layout, in the city, and in the forest, which draws no thread yet.
 * @param {RenderingFlags} rendering the flags of the rendering in use
 * @returns {string | null}
 */
export function threadsLegendKey(rendering) {
  return rendering.g5 && !rendering.city && !rendering.forest ? 'net.lg_g5' : null;
}

/**
 * The text key of the column line of the legend: what a column says in this rendering, or
 * null in the city, whose panel explains nothing.
 * @param {RenderingFlags} rendering the flags of the rendering in use
 * @returns {string | null}
 */
export function columnLegendKey(rendering) {
  // the city and the forest are read without a key
  if (rendering.city) return null;
  return rendering.g5 ? 'net.lg_col_ctx' : 'net.lg_size_msgs';
}
