import { filterCounts, scheduledThreads, seatedCodes } from './network-filter-pure.js';
import { filterKinds } from './network-filter.js';
import { sceneGraph } from './network-facts.js';

/**
 * @param {boolean} replaying
 * @returns {{ kinds: Map<import('./network-facts.js').SceneNode, string[]>, counts: ReturnType<typeof filterCounts> }}
 */
export function sieveCounts(replaying) {
  const seated = seatedCodes(scheduledThreads(sceneGraph().sceneThreads));
  /** @type {Map<import('./network-facts.js').SceneNode, string[]>} */
  const kinds = new Map();
  for (const n of sceneGraph().nodes.values()) if (n.sess) kinds.set(n, filterKinds(n.sess, seated));
  const counts = filterCounts([...kinds.values()]);
  if (replaying) counts.working = [...kinds.keys()].filter((n) => n.sess?.__then?.works).length;
  return { kinds, counts };
}
