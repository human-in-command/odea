// @ts-check

/**
 * @typedef {object} MountedThreadContext
 * @property {string|null|undefined} mountedTid
 * @property {string|null|undefined} prevView
 * @property {number|string|null|undefined} prevThreadId
 * @property {number|null} nextThreadId
 */

/**
 * @param {MountedThreadContext} c
 * @returns {boolean}
 */
export function shouldReloadMountedThread(c) {
  if (c.nextThreadId === null || c.nextThreadId === undefined) return true;
  const next = String(c.nextThreadId);
  const prev = c.prevThreadId === null || c.prevThreadId === undefined ? null : String(c.prevThreadId);
  const mounted = c.mountedTid === null || c.mountedTid === undefined ? null : String(c.mountedTid);
  return !(c.prevView === 'threads' && prev === next && mounted === next);
}
