// @ts-check
// Server serves the SPA shell for any screen route (/threads/<id>/doc/...), so direct reload works.

/** @param {string|null|undefined} ref @returns {boolean} */
export function validRef(ref) {
  return ref === 'files' || ref === 'docs' || /^(t|d)\d+$/.test(String(ref || ''));
}

/** @param {number|string} tid @param {string} ref @returns {string} */
export function layerPath(tid, ref) {
  if (ref === 'files') return `/threads/${tid}/files`;
  if (ref === 'docs') return `/threads/${tid}/docs`;
  return `/threads/${tid}/doc/${ref}`;
}

/** @param {string[]|null|undefined} shares @returns {string|null} */
export function refFromPath(shares) {
  if (!Array.isArray(shares) || shares[0] !== 'threads' || !/^\d+$/.test(shares[1] || '')) return null;
  if (shares.length === 3 && (shares[2] === 'files' || shares[2] === 'docs')) return shares[2];
  if (shares.length === 4 && shares[2] === 'doc' && /^(t|d)\d+$/.test(shares[3])) return shares[3];
  return null;
}

/** @param {number|string} tid @returns {string} */
export function threadPath(tid) { return `/threads/${tid}`; }
