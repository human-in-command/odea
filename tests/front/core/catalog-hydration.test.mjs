
import assert from 'node:assert/strict';
import { afterEach, test } from 'node:test';

import {
  ICONS,
  TOOLS,
  catalogVersion,
  connectableTools,
  hydrateCatalog,
  isCatalogLoaded,
  providerName,
  resetCatalog,
  toolDisplayName,
} from '../../../web/js/core/tools.ts';
import shipped from '../../../server/models/catalog/tools.json' with { type: 'json' };
import { loadCatalog } from '../../../web/js/core/catalog.ts';
import { createReader } from '../../../web/js/core/core-pure.ts';
import {
  PROVIDER_LABEL,
  creditProvider,
  zdrSubscription,
} from '../../../web/js/events/events-shared-pure.ts';
import { accountToolOptions } from '../../../web/js/plans/subscription-models-pure.ts';
import { shortTool } from '../../../web/js/activity/activity-pure.ts';
import { tokensByProviderFromTotals } from '../../../web/js/plans/plan-metering.ts';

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
  assert.equal(TOOLS['cursor-ide'].connectable, false);
  assert.equal(TOOLS['cursor-agent'].connectable, true);
  assert.equal(TOOLS['claude-desktop'].connectable, false);
  assert.equal(TOOLS.copilot.connectable, false);
  const connectable = connectableTools();
  assert.ok(connectable.includes('Cursor'));
  assert.ok(connectable.includes('Claude Code'));
  assert.ok(!connectable.includes('Copilot'));
  assert.ok(!connectable.includes('Claude'));
});

test('hydrateCatalog updates TOOLS, PROVIDERS, ICONS, connectableTools and resetCatalog restores defaults', () => {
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
  assert.equal(TOOLS.nova.connectable, true);
  assert.equal(TOOLS.nova.auto_read, true);
  assert.equal(TOOLS.nova.provider, 'acme');
  assert.deepEqual(ICONS.nova, { account: 'acme' });
  assert.ok(connectableTools().includes('Nova CLI'));
  assert.ok(!connectableTools().includes('Cursor IDE'));

  // Dynamic consumers read hydrated TOOLS without stale import-time snapshots.
  assert.equal(shortTool('nova'), 'Nova CLI');
  const totals = { tools: [{ tool: 'nova', points: [[0, 20]] }] };
  assert.deepEqual([...tokensByProviderFromTotals(totals, 2).keys()], ['acme']);

  // subscription-models-pure reads declared connectable from hydrated TOOLS.
  const opts = accountToolOptions(null).map((o) => o.value);
  assert.ok(opts.includes('nova'));
  assert.ok(!opts.includes('cursor-ide'));

  resetCatalog();
  assert.equal(isCatalogLoaded(), false);
  assert.equal(catalogVersion(), null);
  assert.equal(providerName('zai'), 'GLM');
  assert.equal(toolDisplayName('grok'), 'Grok');
  assert.equal(Object.hasOwn(TOOLS, 'nova'), false);
  assert.equal(Object.hasOwn(ICONS, 'nova'), false);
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
    unavailable: () => false,
    actionFailure: () => ({}),
    awaitResume: async () => {},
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

test('events-shared-pure unifies provider naming on providerName from tools.js', () => {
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
  const before = structuredClone(TOOLS);
  hydrateCatalog({ version: 'v-shipped', tools: shipped.tools });
  for (const id of Object.keys(before)) {
    assert.equal(TOOLS[id].provider, before[id].provider, `${id} provider`);
    assert.equal(TOOLS[id].connectable, before[id].connectable, `${id} connectable`);
    assert.equal(TOOLS[id].name, before[id].name, `${id} name`);
    assert.equal(TOOLS[id].account, before[id].account, `${id} account`);
    assert.equal(TOOLS[id].free_name, before[id].free_name, `${id} free_name`);
  }
  assert.equal(TOOLS.opencode.account, 'openrouter');
  assert.equal(TOOLS.application.free_name, true);
});

test('hydrateCatalog reads the account declared by the server', () => {
  hydrateCatalog({
    version: 'v-declared',
    tools: {
      opencode: { display_name: 'OpenCode', account: 'acme', connectable: true },
      application: { display_name: 'application', connectable: false },
      fresh: { display_name: 'Fresh', account: 'acme', connectable: true },
    },
  });
  assert.equal(TOOLS.opencode.account, 'acme', 'declared account wins over the fallback');
  assert.equal(TOOLS.fresh.account, 'acme');
  assert.equal(TOOLS.application.free_name, true, 'the sheet keeps free_name: no catalog declares it');
  resetCatalog();
  hydrateCatalog({ version: 'v-silent', tools: { opencode: { display_name: 'OpenCode', connectable: true } } });
  assert.equal(TOOLS.opencode.account, 'openrouter', 'no declared account keeps the fallback');
});

test('hydrateCatalog keeps the declared prompt cache, and none for a tool without data', () => {
  hydrateCatalog({ version: 'cache', providers: {}, tools: shipped.tools });
  assert.deepEqual(TOOLS['claude-code'].promptCache, shipped.tools['claude-code'].prompt_cache);
  assert.equal(TOOLS.opencode.promptCache, undefined);
});
