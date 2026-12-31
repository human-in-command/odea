
const STORE = 'odea-network-rendering';

export function keptRendering(offered: string[]) {
  try {
    const kept = localStorage.getItem(STORE);
    if (kept && offered.includes(kept)) return kept;
  } catch {}
  return offered[0];
}

export function keepRendering(name: string) {
  try { localStorage.setItem(STORE, name); } catch {}
}
