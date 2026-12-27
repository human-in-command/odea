// @ts-check

/**
 * @param {string} theme
 * @param {string | null | undefined} palette
 * @returns {string}
 */
export function mermaidKey(theme, palette) {
  return `${theme}-${palette || 'base'}`;
}

/**
 * @param {{metat?: string, mtheme?: string}} dataset
 * @param {string} key
 * @returns {boolean}
 */
export function mermaidStale(dataset, key) {
  return !dataset.metat || (dataset.metat === 'rendu' && dataset.mtheme !== key);
}
