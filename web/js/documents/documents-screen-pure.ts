
export function validRef(ref: string|null|undefined): boolean {
  return ref === 'files' || ref === 'docs' || /^(t|d)\d+$/.test(String(ref || ''));
}

export function layerPath(tid: number|string, ref: string): string {
  if (ref === 'files') return `/threads/${tid}/files`;
  if (ref === 'docs') return `/threads/${tid}/docs`;
  return `/threads/${tid}/doc/${ref}`;
}

export function refFromPath(shares: string[]|null|undefined): string|null {
  if (!Array.isArray(shares) || shares[0] !== 'threads' || !/^\d+$/.test(shares[1] || '')) return null;
  if (shares.length === 3 && (shares[2] === 'files' || shares[2] === 'docs')) return shares[2];
  if (shares.length === 4 && shares[2] === 'doc' && /^(t|d)\d+$/.test(shares[3])) return shares[3];
  return null;
}

export function threadPath(tid: number|string): string { return `/threads/${tid}`; }

export function leaveDeck(historyLength: number, tid: number|string): { back: true } | { back: false, path: string } {
  return historyLength > 1 ? { back: true } : { back: false, path: threadPath(tid) };
}
