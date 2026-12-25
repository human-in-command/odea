
const STORE = 'odea-network-rendering';

/**
 * @param {string[]} offered
 */
export function keptRendering(offered) {
  try {
    const kept = localStorage.getItem(STORE);
    if (kept && offered.includes(kept)) return kept;
  } catch {}
  return offered[0];
}

export function circuitOffered() {
  try { return localStorage.getItem('odea_circuit_new') !== '0'; } catch { return true; }
}

/** @param {string} name */
export function keepRendering(name) {
  try { localStorage.setItem(STORE, name); } catch {}
}
