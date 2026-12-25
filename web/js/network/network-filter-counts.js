import { filterCounts, scheduledThreads, seatedCodes } from './network-filter-pure.js';
import { filterKinds } from './network-filter.js';
import { sceneGraph } from './network-facts.js';
import { rendered } from './network-renders.js';
import { isHibernatedSession } from '../sessions/warm-hibernate-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewSession} UiSession */

// the forest keeps ended sessions as stems: the bar counts the living only
export const goneFromBar = (/** @type {UiSession} */ s, /** @type {boolean} */ replaying) =>
  !!rendered().forest && !replaying && s.state === 'ended' && !isHibernatedSession(s);

/**
 * @param {boolean} replaying
 * @returns {{ kinds: Map<import('./network-facts.js').SceneNode, string[]>, counts: ReturnType<typeof filterCounts> }}
 */
export function sieveCounts(replaying) {
  const seated = seatedCodes(scheduledThreads(sceneGraph().sceneThreads));
  /** @type {Map<import('./network-facts.js').SceneNode, string[]>} */
  const kinds = new Map();
  for (const n of sceneGraph().nodes.values()) if (n.sess && !goneFromBar(n.sess, replaying)) kinds.set(n, filterKinds(n.sess, seated));
  const counts = filterCounts([...kinds.values()]);
  if (replaying) counts.working = [...kinds.keys()].filter((n) => n.sess?.__then?.works).length;
  return { kinds, counts };
}
