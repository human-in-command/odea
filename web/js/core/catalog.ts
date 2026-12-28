import { api } from './core.ts';
import { unfilteredPath } from './context-filter-pure.ts';
import { catalogVersion, hydrateCatalog } from './tools.ts';

type Reply<R extends keyof import('../../../tests/front/types/api.generated.js').Routes> = import('../../../tests/front/types/api.generated.js').Reply<R>;

let inFlight: Promise<boolean> | null = null;

export function loadCatalog(opts?: {
  read?: () => Promise<Reply<'GET /api/v3/ui/catalog'> | null>;
  onHydrated?: (catalog: Reply<'GET /api/v3/ui/catalog'>) => void;
}): Promise<boolean> {
  if (inFlight && !(opts && opts.read)) return inFlight;
  const read = (opts && opts.read) || (() => (
    api('GET', unfilteredPath('/api/v3/ui/catalog')) as Promise<Reply<'GET /api/v3/ui/catalog'>>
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
