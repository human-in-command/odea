/*
 * Odea v2 — the user's interface, departure-pure.js: leaving a thread with a reason.
 *
 * The reason is mandatory, 200 characters at most (`validCause`, `reasonCounter`): POST
 * /api/v3/ui/threads/{id}/leave `{raison}`; without it the server answers 422
 * `raison_requise`.
 *
 * Pure logic (neither DOM nor network): unit tests in tests/front/participants/departure-reason.test.mjs.
 */

// @ts-check

/**
 * The reason typed and checked: trimmed, its length, what remains of the 200.
 * @typedef {object} CauseCheck
 * @property {boolean} ok
 * @property {string} texte
 * @property {number} longueur
 * @property {number} reste
 */

/** The reason of a departure: 200 characters at most. */
export const CAUSE_MAX = 200;

/**
 * The reason typed: `{ok, texte, longueur, reste}`, trimmed; empty or beyond 200 characters,
 * refused.
 */
/** @param {string|null|undefined} raw @returns {CauseCheck} */
export function validCause(raw) {
  const text = String(raw || '').trim();
  const length = text.length;
  return { ok: length > 0 && length <= CAUSE_MAX, texte: text, longueur: length, reste: CAUSE_MAX - length };
}

/** The counter under the field: "12 / 200". */
/** @param {string|null|undefined} raw @returns {string} */
export function reasonCounter(raw) {
  return `${validCause(raw).longueur} / ${CAUSE_MAX}`;
}
