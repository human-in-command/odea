// @ts-check

export const FEED_MS = 100;

/**
 * @param {{ onNetwork: boolean, hidden: boolean, phone: boolean, forestRendering: boolean, enabled: boolean }} s
 * @returns {boolean}
 */
export function forestNewWanted(s) {
  return s.onNetwork && !s.hidden && !s.phone && s.forestRendering && s.enabled;
}

/**
 * @param {{ onNetwork: boolean, hidden: boolean, forestNew: boolean }} s
 * @returns {boolean}
 */
export function sceneRests(s) {
  return !s.onNetwork || s.hidden || s.forestNew;
}
