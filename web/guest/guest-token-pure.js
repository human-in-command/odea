// @ts-check

export const TOKEN_KEY = 'odea-guest-token';
// Pre-rename storage key (#1721): guest codes are single-use, so migrate rather than drop
// or active guests get locked out.
export const LEGACY_TOKEN_KEY = 'odea-passerelle-jeton';

/**
 * @typedef {{
 *   getItem(key: string): string | null,
 *   setItem(key: string, value: string): void,
 *   removeItem(key: string): void
 * }} KeyValueStore
 */

/**
 * @param {KeyValueStore} store
 * @returns {string}
 */
export function takeToken(store) {
  const current = store.getItem(TOKEN_KEY) || '';
  const legacy = store.getItem(LEGACY_TOKEN_KEY);
  if (legacy === null) return current;
  if (!current && legacy) store.setItem(TOKEN_KEY, legacy);
  store.removeItem(LEGACY_TOKEN_KEY);
  return current || legacy;
}

/**
 * @param {KeyValueStore} store
 * @param {string} token
 */
export function storeToken(store, token) {
  store.setItem(TOKEN_KEY, token);
  store.removeItem(LEGACY_TOKEN_KEY);
}

/**
 * @param {KeyValueStore} store
 */
export function forgetToken(store) {
  store.removeItem(TOKEN_KEY);
  store.removeItem(LEGACY_TOKEN_KEY);
}
