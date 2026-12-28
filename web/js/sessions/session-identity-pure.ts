const IDENTITY_KEYS = (Object.freeze({
  session_secret: 'ss.identity_session_secret',
  machine_token: 'ss.identity_machine_token',
}) as Record<string, string>);

// Omit unknown identity_proof values rather than guessing.
export function identityProofKey(proof: string | null | undefined): string | null {
  return typeof proof === 'string' && Object.prototype.hasOwnProperty.call(IDENTITY_KEYS, proof)
    ? IDENTITY_KEYS[proof] : null;
}
