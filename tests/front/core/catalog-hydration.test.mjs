// Unit tests for catalog hydration (outils.js, catalog.js, events-shared-pure.js,
// subscription-models-pure.js, and dynamic OUTILS consumers) without network or DOM.

import assert from 'node:assert/strict';
import { afterEach, test } from 'node:test';

import {
  ICONES,
  OUTILS,
  catalogVersion,
  connectableTools,
  hydrateCatalog,
  isCatalogLoaded,
  providerName,
  resetCatalog,
  toolDisplayName,
} from '../../../web/js/core/outils.js';
import shipped from '../../../server/models/catalog/tools.json' with { type: 'json' };
import { loadCatalog } from '../../../web/js/core/catalog.js';
import { createReader } from '../../../web/js/core/core-pure.js';
import {
  PROVIDER_LABEL,
  creditProvider,
  zdrSubscription,
} from '../../../web/js/events/events-shared-pure.js';
import { accountToolOptions } from '../../../web/js/plans/subscription-models-pure.js';
import { shortTool } from '../../../web/js/activity/activity-pure.js';
import { tokensByProvider } from '../../../web/js/plans/plan-metering.js';

afterEach(() => {
  resetCatalog();
});

test('pre-load fallback preserves network-free defaults and declared connectable flags', () => {
  assert.equal(isCatalogLoaded(), false);
  assert.equal(catalogVersion(), null);
  assert.equal(providerName('zai'), 'GLM');
  assert.equal(providerName('openai'), 'OpenAI');
  assert.equal(providerName('google'), 'Google');
  assert.equal(toolDisplayName('claude-code'), 'Claude Code');
  assert.equal(OUTILS['cursor-ide'].connectable, false);
  assert.equal(OUTILS['cursor-agent'].connectable, true);
  assert.equal(OUTILS['claude-desktop'].connectable, false);
  assert.equal(OUTILS.copilot.connectable, false);
  const connectable = connectableTools();
  assert.ok(connectable.includes('Cursor'));
  assert.ok(connectable.includes('Claude Code'));
  assert.ok(!connectable.includes('Copilot'));
  assert.ok(!connectable.includes('Claude'));
});

test('hydrateCatalog updates OUTILS, PROVIDERS, ICONES, connectableTools and resetCatalog restores defaults', () => {
  const ok = hydrateCatalog({
    version: 'cat-v2',
    providers: {
      zai: { display_name: 'Z.AI' },
      acme: { display_name: 'Acme AI' },
    },
    tools: {
      'cursor-ide': {
        display_name: 'Cursor IDE',
        family: 'cursor',
        icon: 'cursor',
        native_provider: 'cursor',
        connectable: false,
        auto_read: false,
      },
      nova: {
        display_name: 'Nova CLI',
        family: 'nova',
        icon: 'nova',
        engine: 'acme',
        native_provider: 'acme',
        multi_provider: false,
        connectable: true,
        auto_read: true,
      },
      grok: {
        display_name: 'Grok',
        family: 'grok',
        icon: 'grok',
        native_provider: 'xai',
        connectable: true,
        auto_read: true,
      },
    },
  });

  assert.equal(ok, true);
  assert.equal(isCatalogLoaded(), true);
  assert.equal(catalogVersion(), 'cat-v2');
  assert.equal(providerName('zai'), 'Z.AI');
  assert.equal(providerName('acme'), 'Acme AI');
  assert.equal(toolDisplayName('grok'), 'Grok');
  assert.equal(toolDisplayName('nova'), 'Nova CLI');
  assert.equal(OUTILS.nova.connectable, true);
  assert.equal(OUTILS.nova.releve_auto, true);
  assert.equal(OUTILS.nova.fournisseur, 'acme');
  assert.deepEqual(ICONES.nova, { compte: 'acme' });
  assert.ok(connectableTools().includes('Nova CLI'));
  assert.ok(!connectableTools().includes('Cursor IDE'));

  // Dynamic consumers read hydrated OUTILS without stale import-time snapshots.
  assert.equal(shortTool('nova'), 'Nova CLI');
  const hist = {
    start: '2026-12-20T00:00:00Z',
    step_min: 60,
    sessions: [{ tool: 'nova', slices: [{ start: '2026-12-20T00:00:00Z', input: 12, output: 8 }] }],
  };
  assert.deepEqual([...tokensByProvider(hist, 2).keys()], ['acme']);

  // subscription-models-pure reads declared connectable from hydrated OUTILS.
  const opts = accountToolOptions(null).map((o) => o.value);
  assert.ok(opts.includes('nova'));
  assert.ok(!opts.includes('cursor-ide'));

  resetCatalog();
  assert.equal(isCatalogLoaded(), false);
  assert.equal(catalogVersion(), null);
  assert.equal(providerName('zai'), 'GLM');
  assert.equal(toolDisplayName('grok'), 'Grok');
  assert.equal(Object.hasOwn(OUTILS, 'nova'), false);
  assert.equal(Object.hasOwn(ICONES, 'nova'), false);
});

test('loadCatalog revalidates ETag via If-None-Match, handles 304, and degrades silently on error', async () => {
  const seenHeaders = [];
  let round = 0;
  const fakeFetch = async (_path, query) => {
    seenHeaders.push(query.headers['If-None-Match'] || null);
    round += 1;
    if (round === 1) {
      return {
        ok: true,
        status: 200,
        headers: new Headers({ etag: '"v1"' }),
        json: async () => ({
          version: 'v1',
          providers: { acme: { display_name: 'Acme V1' } },
          tools: {},
        }),
      };
    }
    if (round === 2) {
      return {
        ok: false,
        status: 304,
        headers: new Headers({ etag: '"v1"' }),
        json: async () => null,
      };
    }
    return {
      ok: true,
      status: 200,
      headers: new Headers({ etag: '"v2"' }),
      json: async () => ({
        version: 'v2',
        providers: { acme: { display_name: 'Acme V2' } },
        tools: {},
      }),
    };
  };

  class TestApiError extends Error {
    constructor(status, body) {
      super(String(status));
      this.status = status;
      this.body = body;
    }
  }
  const reader = createReader({
    fetch: fakeFetch,
    indisponible: () => false,
    echecGeste: () => ({}),
    attendreReprise: async () => {},
    ApiError: TestApiError,
  });

  let hydratedCount = 0;
  const first = await loadCatalog({
    read: () => reader('GET', '/api/v3/ui/catalog'),
    onHydrated: () => { hydratedCount += 1; },
  });
  assert.equal(first, true);
  assert.equal(hydratedCount, 1);
  assert.equal(providerName('acme'), 'Acme V1');

  const second = await loadCatalog({
    read: () => reader('GET', '/api/v3/ui/catalog'),
    onHydrated: () => { hydratedCount += 1; },
  });
  assert.equal(second, false, '304 with identical version skips redundant re-hydration');
  assert.equal(hydratedCount, 1);

  const third = await loadCatalog({
    read: () => reader('GET', '/api/v3/ui/catalog'),
    onHydrated: () => { hydratedCount += 1; },
  });
  assert.equal(third, true);
  assert.equal(hydratedCount, 2);
  assert.equal(providerName('acme'), 'Acme V2');
  assert.deepEqual(seenHeaders, [null, '"v1"', '"v1"']);

  const failed = await loadCatalog({
    read: async () => { throw new Error('offline'); },
  });
  assert.equal(failed, false);
  assert.equal(providerName('acme'), 'Acme V2', 'failed load preserves existing catalog state');
});

test('events-shared-pure unifies provider naming on providerName from outils.js', () => {
  assert.equal(PROVIDER_LABEL('anthropic'), 'Claude');
  assert.equal(PROVIDER_LABEL('google'), 'Google');
  assert.equal(PROVIDER_LABEL('openai'), 'OpenAI');
  assert.equal(PROVIDER_LABEL('zai'), 'GLM');
  assert.equal(PROVIDER_LABEL('openrouter'), 'OpenRouter');
  assert.equal(creditProvider({ provider: 'openai' }), 'OpenAI');
  assert.equal(creditProvider({ provider: 'openai', provider_label: 'Custom OpenAI' }), 'Custom OpenAI');
  assert.equal(zdrSubscription({ subscription: 'google' }), 'Google');
  assert.equal(zdrSubscription({ label: 'Fallback Label' }), 'Fallback Label');
  assert.equal(zdrSubscription({ subscription: 'unknown-sub', label: 'Fallback Label' }), 'Fallback Label');

  hydrateCatalog({
    version: 'v-ev',
    providers: { zai: { display_name: 'Z.AI' } },
    tools: {},
  });
  assert.equal(PROVIDER_LABEL('zai'), 'Z.AI');
  assert.equal(creditProvider({ provider: 'zai' }), 'Z.AI');
  assert.equal(zdrSubscription({ subscription: 'zai' }), 'Z.AI');
});

test('hydrating the shipped tools catalog leaves fallback sheets unchanged', () => {
  const before = structuredClone(OUTILS);
  hydrateCatalog({ version: 'v-shipped', tools: shipped.tools });
  for (const id of Object.keys(before)) {
    assert.equal(OUTILS[id].fournisseur, before[id].fournisseur, `${id} provider`);
    assert.equal(OUTILS[id].connectable, before[id].connectable, `${id} connectable`);
    assert.equal(OUTILS[id].nom, before[id].nom, `${id} name`);
  }
});

test('hydrateCatalog keeps the declared prompt cache, and none for a tool without data', () => {
  hydrateCatalog({ version: 'cache', providers: {}, tools: shipped.tools });
  assert.deepEqual(OUTILS['claude-code'].promptCache, shipped.tools['claude-code'].prompt_cache);
  assert.equal(OUTILS.opencode.promptCache, undefined);
});
