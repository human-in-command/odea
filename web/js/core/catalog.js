/*
 * Odea v2 — the user's interface, catalog.js:
 * Fetches the read-only tool/provider/model catalog (`GET /api/v3/ui/catalog`) on
 * authenticated UI startup (using `core.js` ETag / `If-None-Match` revalidation) and
 * hydrates `core/outils.js`.
 *
 * Native ES module, no build tool.
 */

import { api } from './core.js';
import { unfilteredPath } from './context-filter-pure.js';
import { catalogVersion, hydrateCatalog } from './outils.js';

/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */

/** @type {Promise<boolean> | null} */
let inFlight = null;

/**
 * Fetches `GET /api/v3/ui/catalog` and hydrates `outils.js`.
 * Concurrent default calls coalesce; matching versions skip redundant re-hydration;
 * failures degrade silently to the pre-loaded fallback sheet.
 * @param {{
 *   read?: () => Promise<Reply<'GET /api/v3/ui/catalog'> | null>,
 *   onHydrated?: (catalog: Reply<'GET /api/v3/ui/catalog'>) => void,
 * }} [opts]
 * @returns {Promise<boolean>}
 */
export function loadCatalog(opts) {
  if (inFlight && !(opts && opts.read)) return inFlight;
  const read = (opts && opts.read) || (() => /** @type {Promise<Reply<'GET /api/v3/ui/catalog'>>} */ (
    api('GET', unfilteredPath('/api/v3/ui/catalog'))
  ));
  const pending = (async () => {
    try {
      const data = await read();
      if (!data || typeof data !== 'object') return false;
      if (typeof data.version === 'string' && data.version && data.version === catalogVersion()) {
        return false;
      }
      const updated = hydrateCatalog(data);
      if (updated && opts && typeof opts.onHydrated === 'function') {
        opts.onHydrated(data);
      }
      return updated;
    } catch (e) {
      return false;
    }
  })();
  if (!(opts && opts.read)) {
    inFlight = pending.finally(() => { if (inFlight === pending) inFlight = null; });
    return inFlight;
  }
  return pending;
}
