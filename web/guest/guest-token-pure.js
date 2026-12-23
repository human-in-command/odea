// @ts-check
// The guest token kept in this browser. DOM-free: the storage is passed in, so the move
// from the old key is tested without a browser.

export const TOKEN_KEY = 'odea-guest-token';
// The key of the guest page before its rename to English (#1721). A guest code works only
// once: the token under the old key is moved, never dropped, or every current guest is
// locked out.
export const LEGACY_TOKEN_KEY = 'odea-passerelle-jeton';

/**
 * @typedef {{
 *   getItem(key: string): string | null,
 *   setItem(key: string, value: string): void,
 *   removeItem(key: string): void
 * }} KeyValueStore
 */

/**
 * The stored guest token. A token under the legacy key is copied to the current key and
 * removed from the legacy key, once.
 * @param {KeyValueStore} store
 * @returns {string} the token, or '' when none is kept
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
 * Keeps a token under the current key, and no copy under the legacy one.
 * @param {KeyValueStore} store
 * @param {string} token
 */
export function storeToken(store, token) {
  store.setItem(TOKEN_KEY, token);
  store.removeItem(LEGACY_TOKEN_KEY);
}

/**
 * Forgets the token under both keys.
 * @param {KeyValueStore} store
 */
export function forgetToken(store) {
  store.removeItem(TOKEN_KEY);
  store.removeItem(LEGACY_TOKEN_KEY);
}
