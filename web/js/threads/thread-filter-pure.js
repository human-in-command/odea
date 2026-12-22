// @ts-check
/*
 * Odea v2 — the user's interface, thread-filter-pure.js:
 * the filter field above the thread list. Which of the loaded threads a typed text keeps:
 * the subject, the goal and the participants (name and address), without case or accents,
 * every word of the text must appear somewhere in those fields.
 *
 * Pure logic, no DOM, no import: the participant's strings come in from the list
 * (thread-list.js). Unit tests in tests/front/threads/thread-filter.test.mjs.
 */

/**
 * @template [P=Record<string, unknown>]
 * @typedef {object} FilterThread
 * @property {string|null} [subject]
 * @property {string|null} [goal]
 * @property {P[]|null} [participants]
 */

/**
 * The text as compared: no case, no accents, single spaces, no edge spaces. A missing value
 * is the empty text.
 * @param {unknown} text
 * @returns {string}
 */
export function normalizeQuery(text) {
  return String(text == null ? '' : text)
    .normalize('NFD').replace(/[̀-ͯ]/g, '')
    .toLowerCase().replace(/\s+/g, ' ').trim();
}

/**
 * The fields of a thread a search reads, as one normalized text. `nameOf` gives the strings
 * of one participant (its name, its address): the list owns how a participant is named.
 * @template P
 * @param {FilterThread<P>} thread
 * @param {(p: P) => string[]} nameOf
 * @returns {string}
 */
function threadFields(thread, nameOf) {
  const pieces = [thread.subject, thread.goal];
  for (const p of thread.participants || []) pieces.push(...nameOf(p));
  return normalizeQuery(pieces.filter((piece) => piece != null).join(' '));
}

/**
 * The threads a typed text keeps, in the order received. An empty text (or one with only
 * spaces) keeps every thread: the list is then unchanged.
 * @template P
 * @template {FilterThread<P>} T
 * @param {T[]} threads
 * @param {unknown} text
 * @param {(p: P) => string[]} nameOf
 * @returns {T[]}
 */
export function filterThreads(threads, text, nameOf) {
  const words = normalizeQuery(text).split(' ').filter(Boolean);
  if (!words.length) return threads;
  return threads.filter((thread) => {
    const fields = threadFields(thread, nameOf);
    return words.every((word) => fields.includes(word));
  });
}
