// @ts-check

// @ts-check

/**
 * @typedef {object} AnchorMessage
 * @property {number} id
 * @property {number} thread_id
 */

/**
 * @typedef {object} AnchorPage
 * @property {AnchorMessage[] | null} [items]
 * @property {boolean} [has_more]
 */

/**
 * @typedef {{verdict: 'trouve', message: AnchorMessage}|{verdict: 'fin'}|{verdict: 'plus', cursor: number}} AnchorStep
 */

/**
 * @typedef {object} SameThreadAnchor
 * @property {boolean} inDom
 * @property {number} anchor
 * @property {number} oldestLoadedId
 * @property {boolean} hasMore
 */

// Guard: 10 pages max (matches core.js all()) to avoid chaining requests on huge threads.
export const PAGES_MAX = 10;

/** @param {string|null|undefined} hash @returns {number|null} */
export function anchorFromHash(hash) {
  const m = /^#m(\d+)$/.exec(String(hash || ''));
  return m ? Number(m[1]) : null;
}

/** @param {AnchorPage|null|undefined} page @param {number} anchor @param {number} readOnes @returns {AnchorStep} */
export function anchorStep(page, anchor, readOnes) {
  const items = (page && page.items) || [];
  const message = items.find((x) => x.id === anchor);
  if (message) return { verdict: 'trouve', message };
  if (!items.length || readOnes >= PAGES_MAX) return { verdict: 'fin' };
  const old = items.reduce((a, b) => (a.id < b.id ? a : b));
  // anchor >= old.id is already covered by this page (missing/deleted id) or above the newest message.
  if (anchor >= old.id || !page || !page.has_more) return { verdict: 'fin' };
  return { verdict: 'plus', cursor: old.id };
}

/** @param {SameThreadAnchor} input @returns {string} */
export function sameThreadAnchorAction({ inDom, anchor, oldestLoadedId, hasMore }) {
  if (inDom) return 'scroll';
  if (hasMore && oldestLoadedId > 0 && anchor < oldestLoadedId) return 'load_earlier';
  return 'missing';
}

/** @param {string|null|undefined} currentPath @param {string|null|undefined} targetPath @returns {boolean} */
export function shouldRenavigateSamePath(currentPath, targetPath) {
  if (currentPath !== targetPath || typeof targetPath !== 'string') return false;
  const hashIdx = targetPath.indexOf('#');
  return hashIdx >= 0 && anchorFromHash(targetPath.slice(hashIdx)) !== null;
}

/** @param {string|null|undefined} currentPath @param {string|null|undefined} targetPath @returns {boolean} */
export function isSameThreadPath(currentPath, targetPath) {
  if (typeof targetPath !== 'string' || currentPath !== targetPath) return false;
  return /^\/threads\/\d+$/.test(targetPath);
}

/** @param {Iterable<AnchorMessage>|null|undefined} messages @param {number} threadId @returns {number} */
export function oldestThreadMessageId(messages, threadId) {
  let min = 0;
  for (const m of messages || []) {
    if (!m || m.thread_id !== threadId) continue;
    const id = Number(m.id);
    if (id > 0 && (min === 0 || id < min)) min = id;
  }
  return min;
}
