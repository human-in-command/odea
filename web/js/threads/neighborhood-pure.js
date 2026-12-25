// @ts-check

/**
 * @typedef {object} HoverLink
 * @property {string|{id: string}} source
 * @property {string|{id: string}} target
 */

/** @param {string} id @returns {boolean} */
const isThread = (id) => typeof id === 'string' && id.startsWith('t:');

/**
 * @param {string} id
 * @param {HoverLink[]} links
 * @returns {{noeuds: Set<string>, liens: Set<HoverLink>}}
 */
export function hoverNeighborhood(id, links) {
  /** @param {string|{id: string}} x @returns {string} */
  const ident = (x) => /** @type {string} */ (x && typeof x === 'object' ? x.id : x);
  const nodeList = new Set([id]);
  /** @type {Set<HoverLink>} */
  const highlighted = new Set();
  const threads = new Set([id]);
  if (!isThread(id)) {
    for (const l of links) {
      if (ident(l.source) === id) threads.add(ident(l.target));
      else if (ident(l.target) === id) threads.add(ident(l.source));
    }
  }
  for (const l of links) {
    const s = ident(l.source); const t = ident(l.target);
    const must = isThread(id) ? (s === id || t === id) : (threads.has(s) || threads.has(t));
    if (!must) continue;
    highlighted.add(l);
    nodeList.add(s); nodeList.add(t);
  }
  return { noeuds: nodeList, liens: highlighted };
}
