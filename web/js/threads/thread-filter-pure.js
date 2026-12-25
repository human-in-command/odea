// @ts-check

/**
 * @template [P=Record<string, unknown>]
 * @typedef {object} FilterThread
 * @property {string|null} [subject]
 * @property {string|null} [goal]
 * @property {P[]|null} [participants]
 */

/**
 * @param {unknown} text
 * @returns {string}
 */
export function normalizeQuery(text) {
  return String(text == null ? '' : text)
    .normalize('NFD').replace(/[̀-ͯ]/g, '')
    .toLowerCase().replace(/\s+/g, ' ').trim();
}

/**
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
