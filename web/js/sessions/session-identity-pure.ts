const IDENTITY_KEYS = (Object.freeze({
  session_secret: 'ss.identity_session_secret',
  machine_token: 'ss.identity_machine_token',
}) as Record<string, string>);

export function identityProofKey(proof: string | null | undefined): string | null {
  return typeof proof === 'string' && Object.prototype.hasOwnProperty.call(IDENTITY_KEYS, proof)
    ? IDENTITY_KEYS[proof] : null;
}
