// @ts-check
// A listening list is read for one thread only: applying it to another would misread missing sessions as ended.

/**
 * @template T
 * @typedef {{ threadId: number, agents: T }} ThreadListening
 */

/**
 * @template T
 * @param {ThreadListening<T> | null} list
 * @param {number | null} shownId
 * @returns {T | null}
 */
export function listeningFor(list, shownId) {
  return list && list.threadId === shownId ? list.agents : null;
}

/**
 * Drops late replies arriving after the screen moved to another thread.
 * @template T
 * @param {ThreadListening<T> | null} previous
 * @param {number} askedId
 * @param {number | null} shownId
 * @param {T} agents
 * @returns {ThreadListening<T> | null}
 */
export function keepListening(previous, askedId, shownId, agents) {
  return askedId === shownId ? { threadId: askedId, agents } : previous;
}

/**
 * Key by sessionId, or handle when absent (handles hold '@', so they never collide).
 * @param {string} handle
 * @param {number | null} sessionId
 * @returns {string}
 */
export function participantKey(handle, sessionId) {
  return sessionId != null ? String(sessionId) : handle;
}

/**
 * Participant joined after the request and is absent from the reply: unknown, not ended.
 * @param {ReadonlySet<string>} asked keys of the participants on the card at the request
 * @param {string} key
 * @param {boolean} listed the list holds its session
 * @returns {boolean}
 */
export function joinedSinceRead(asked, key, listed) {
  return !listed && !asked.has(key);
}
