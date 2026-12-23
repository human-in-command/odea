// @ts-check
/*
 * Which thread a listening list belongs to. The list is read for one thread only, so
 * it says nothing about another: shown there, its missing sessions would read as ended.
 *
 * Native ES module, no build tool; zero DOM.
 */

/**
 * @template T
 * @typedef {{ threadId: number, agents: T }} ThreadListening
 */

/**
 * The agents of the list, only when it was read for the thread on screen.
 * @template T
 * @param {ThreadListening<T> | null} list
 * @param {number | null} shownId
 * @returns {T | null}
 */
export function listeningFor(list, shownId) {
  return list && list.threadId === shownId ? list.agents : null;
}

/**
 * The list to keep after a read: a reply that arrives once the screen has moved to
 * another thread is dropped.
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
 * The key of a participant of the card: its session, or its handle when it takes part
 * without naming one. A handle holds an `@`, so the two never collide.
 * @param {string} handle
 * @param {number | null} sessionId
 * @returns {string}
 */
export function participantKey(handle, sessionId) {
  return sessionId != null ? String(sessionId) : handle;
}

/**
 * Whether a participant joined the card after the list was asked for, and the list does
 * not hold it: the list says nothing of it, which is not the same as ended.
 * @param {ReadonlySet<string>} asked keys of the participants on the card at the request
 * @param {string} key
 * @param {boolean} listed the list holds its session
 * @returns {boolean}
 */
export function joinedSinceRead(asked, key, listed) {
  return !listed && !asked.has(key);
}
