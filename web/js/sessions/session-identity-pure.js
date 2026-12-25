// @ts-check

const IDENTITY_KEYS = /** @type {Record<string, string>} */ (Object.freeze({
  session_secret: 'ss.identity_session_secret',
  machine_token: 'ss.identity_machine_token',
}));

// Omit unknown identity_proof values rather than guessing.
/**
 * @param {string|null|undefined} proof
 * @returns {string|null}
 */
export function identityProofKey(proof) {
  return typeof proof === 'string' && Object.prototype.hasOwnProperty.call(IDENTITY_KEYS, proof)
    ? IDENTITY_KEYS[proof] : null;
}
