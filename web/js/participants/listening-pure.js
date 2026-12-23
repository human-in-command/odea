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
