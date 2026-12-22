// @ts-check
/*
 * Odea v2 — the user's interface, session-identity-pure.js:
 * the identity line of a session (`identity_proof` of GET /api/v3/ui/sessions), DOM-free.
 */

/** The catalog key of each identity proof the list may carry (closed list of `identity_proof`). */
const IDENTITY_KEYS = /** @type {Record<string, string>} */ (Object.freeze({
  session_secret: 'ss.identity_session_secret',
  machine_token: 'ss.identity_machine_token',
}));

/**
 * The catalog key of the identity line of a session, or null for a value the screens do not
 * know: the line is then left out, never a guess.
 * @param {string|null|undefined} proof the session's `identity_proof`
 * @returns {string|null}
 */
export function identityProofKey(proof) {
  return typeof proof === 'string' && Object.prototype.hasOwnProperty.call(IDENTITY_KEYS, proof)
    ? IDENTITY_KEYS[proof] : null;
}
