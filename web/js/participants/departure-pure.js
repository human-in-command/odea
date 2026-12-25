// @ts-check

/**
 * @typedef {object} CauseCheck
 * @property {boolean} ok
 * @property {string} texte
 * @property {number} longueur
 * @property {number} reste
 */

export const CAUSE_MAX = 200;

/** @param {string|null|undefined} raw @returns {CauseCheck} */
export function validCause(raw) {
  const text = String(raw || '').trim();
  const length = text.length;
  return { ok: length > 0 && length <= CAUSE_MAX, texte: text, longueur: length, reste: CAUSE_MAX - length };
}

/** @param {string|null|undefined} raw @returns {string} */
export function reasonCounter(raw) {
  return `${validCause(raw).longueur} / ${CAUSE_MAX}`;
}
