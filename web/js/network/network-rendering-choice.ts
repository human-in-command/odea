
const STORE = 'odea-network-rendering';

export function keptRendering(offered: string[]) {
  try {
    const kept = localStorage.getItem(STORE);
    if (kept && offered.includes(kept)) return kept;
  } catch {}
  return offered[0];
}

export function circuitOffered() {
  try { return localStorage.getItem('odea_circuit_new') !== '0'; } catch { return true; }
}

export function keepRendering(name: string) {
  try { localStorage.setItem(STORE, name); } catch {}
}
