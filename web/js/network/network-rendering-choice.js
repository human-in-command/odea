/*
 * Odea v2 — the user's interface, network-rendering-choice.js:
 * the rendering of the Network view chosen by the user, kept from one visit to the next.
 * Owner of its localStorage key.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

const STORE = 'odea-network-rendering';

/**
 * The rendering chosen at a previous visit if it is still offered, else the first offered.
 *
 * @param {string[]} offered
 */
export function keptRendering(offered) {
  try {
    const kept = localStorage.getItem(STORE);
    if (kept && offered.includes(kept)) return kept;
  } catch { /* localStorage refused: the default holds */ }
  return offered[0];
}

export function circuitOffered() {
  try { return localStorage.getItem('odea_circuit_new') === '1'; } catch { return false; }
}

/** @param {string} name */
export function keepRendering(name) {
  try { localStorage.setItem(STORE, name); } catch { /* same */ }
}
