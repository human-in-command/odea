import assert from 'node:assert/strict';
import { test as nodeTest } from 'node:test';
import { fileURLToPath } from 'node:url';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const C = await import(STATIC + 'js/plans/prompt-cache-pure.ts');
const { setAppLanguage } = await import(STATIC + 'js/i18n/i18n-pure.ts');
const test = (name, body) => nodeTest(name, async () => { setAppLanguage('en'); try { await body(); } finally { setAppLanguage('fr'); } });

const usual1h = { precision: 'fixed', minutes: 60 };
const claudeCache = {
  set_by: 'client', usual: usual1h, choices: ['5m', '1h'], source: 'https://example.com/cache',
};
const claudeRatios = {
  write_5m: { min: 1.25, max: 1.25 }, write_1h: { min: 2, max: 2 }, read: { min: 0.1, max: 0.1 },
};
const rowsOf = (block) => Object.fromEntries(block.rows.map((r) => [r.label, r.text]));

test('known figures: lifetime, one price row per offered lifetime, and the documentation link', () => {
  const block = C.subscriptionCacheBlock(claudeCache, claudeRatios, false);
  assert.deepEqual(block.rows.map((r) => r.text), [
    '1 h, set by the tool',
    'write ×1.25 · read ×0.1',
    'write ×2 · read ×0.1',
  ]);
  assert.deepEqual(block.rows.map((r) => r.label), [
    'Lifetime', 'Price vs normal input, 5 min cache', 'Price vs normal input, 1 h cache',
  ]);
  assert.deepEqual(block.origin, { text: 'from the documentation', source: 'https://example.com/cache' });
});

test('approximate lifetime is said to be approximate', () => {
  const block = C.subscriptionCacheBlock({ ...claudeCache, usual: { precision: 'approximate', minutes: 60 } }, null, false);
  assert.equal(block.rows[0].text, 'about 1 h, set by the tool');
});

test('past the plan limit: shown only when it differs from the usual lifetime', () => {
  const differs = C.subscriptionCacheBlock({ ...claudeCache, past_limit: { precision: 'fixed', minutes: 5 } }, claudeRatios, false);
  assert.equal(rowsOf(differs)['Past the plan limit'], '5 min');
  const same = C.subscriptionCacheBlock({ ...claudeCache, past_limit: usual1h }, claudeRatios, false);
  assert.equal(rowsOf(same)['Past the plan limit'], undefined);
});

test('a lifetime decided by the provider, with no duration, is not invented', () => {
  const block = C.subscriptionCacheBlock({ set_by: 'provider', source: 'https://example.com/g' }, null, false);
  assert.equal(block.rows[0].text, 'decided by the provider');
  assert.equal(block.origin.source, 'https://example.com/g');
});

test('missing figures are unknown, never zero and never an empty cell', () => {
  const block = C.subscriptionCacheBlock(undefined, undefined, false);
  assert.equal(block.rows[0].text, 'unknown');
  assert.deepEqual(block.rows.slice(1).map((r) => r.text), ['write unknown · read unknown']);
  assert.deepEqual(block.origin, { text: 'source unknown', source: null });
  for (const row of block.rows) assert.notEqual(row.text.trim(), '');
  assert.ok(!block.rows.some((r) => /\b0\b|×0\b/.test(r.text)));
});

test('a ratio of zero is unknown, not a free cache', () => {
  const block = C.subscriptionCacheBlock(claudeCache, { read: { min: 0, max: 0 }, write_5m: { min: 0, max: 0 } }, false);
  assert.equal(block.rows[1].text, 'write unknown · read unknown');
});

test('model-dependent ratios show the range', () => {
  const block = C.subscriptionCacheBlock({ choices: ['5m'] },
    { write_5m: { min: 1, max: 1.25 }, read: { min: 0.05, max: 0.1 } }, false);
  assert.equal(block.rows[1].text, 'write ×1–×1.25 · read ×0.05–×0.1');
});

test('no lifetime choices: one row when both writes are equal, rows only for the known writes otherwise', () => {
  const equal = C.subscriptionCacheBlock({ set_by: 'provider' },
    { write_5m: { min: 1, max: 1 }, write_1h: { min: 1, max: 1 }, read: { min: 0.1, max: 0.1 } }, false);
  assert.deepEqual(equal.rows.slice(1), [{ label: 'Price vs normal input', text: 'write ×1 · read ×0.1' }]);
  const onlyFive = C.subscriptionCacheBlock({ set_by: 'provider' },
    { write_5m: { min: 1.25, max: 1.25 }, read: { min: 0.1, max: 0.1 } }, false);
  assert.deepEqual(onlyFive.rows.slice(1), [{ label: 'Price vs normal input, 5 min cache', text: 'write ×1.25 · read ×0.1' }]);
});

test('a local model shows no price', () => {
  const block = C.subscriptionCacheBlock(claudeCache, claudeRatios, true);
  assert.equal(rowsOf(block)['Price vs normal input'], 'none: local model');
  assert.ok(!block.rows.some((r) => r.text.includes('write')));
});

test('session: the lifetime it really has, with where the figure comes from', () => {
  assert.equal(C.sessionCacheText({ origin: 'measured', lifetime: { precision: 'fixed', minutes: 5 } }),
    '5 min, measured on this session');
  assert.equal(C.sessionCacheText({ origin: 'requested', lifetime: { precision: 'fixed', minutes: 60 } }),
    '1 h, requested at launch');
  assert.equal(C.sessionCacheText({ origin: 'usual', lifetime: { precision: 'approximate', minutes: 60 } }),
    'about 1 h, usual for this subscription');
});

test('a ratio keeps three decimals, so 0.025 is not shown as 0.03', () => {
  const block = C.subscriptionCacheBlock({ choices: ['5m'] },
    { write_5m: { min: 1.025, max: 1.025 }, read: { min: 0.025, max: 0.025 } }, false);
  assert.equal(block.rows[1].text, 'write ×1.025 · read ×0.025');
});

test('session: lifetime unknown without a lifetime or without a known origin', () => {
  assert.equal(C.sessionCacheText(undefined), 'lifetime unknown');
  assert.equal(C.sessionCacheText({ origin: 'unknown' }), 'lifetime unknown');
  assert.equal(C.sessionCacheText({ origin: 'usual', lifetime: { precision: 'fixed', minutes: 0 } }), 'lifetime unknown');
  assert.equal(C.sessionCacheText({ origin: 'mystery', lifetime: { precision: 'fixed', minutes: 5 } }), 'lifetime unknown');
});

test('French: the same figures, with the French catalogue and decimal mark', () => {
  setAppLanguage('fr');
  try {
    const block = C.subscriptionCacheBlock(claudeCache, claudeRatios, false);
    assert.equal(block.rows[0].text, '1 h, fixée par l’outil');
    assert.equal(block.rows[1].text, 'écriture ×1,25 · lecture ×0,1');
    assert.equal(block.origin.text, 'selon la documentation');
    assert.equal(
      C.sessionCacheText({
        origin: 'measured',
        lifetime: { precision: 'fixed', minutes: 5 },
        requested: { precision: 'fixed', minutes: 60 },
      }),
      '5 min, mesurée sur cette session (1 h demandée)',
    );
    const sel = C.subscriptionCacheSelector(
      { ...claudeCache, past_limit: { precision: 'fixed', minutes: 5 } },
      claudeRatios,
      false,
      ['5m', '1h'],
      '1h',
    );
    assert.equal(sel.label, 'Durée au lancement');
    assert.equal(sel.options[0].label, 'Par défaut de l’outil');
    assert.equal(sel.options[2].selected, true);
    assert.ok(sel.billedNote.includes('crédit facturé'));
  } finally {
    setAppLanguage('en');
  }
});

test('session: shows both measured and requested when they differ', () => {
  assert.equal(
    C.sessionCacheText({
      origin: 'measured',
      lifetime: { precision: 'fixed', minutes: 5 },
      requested: { precision: 'fixed', minutes: 60 },
    }),
    '5 min, measured on this session (1 h requested)',
  );
  assert.equal(
    C.sessionCacheText({
      origin: 'measured',
      lifetime: { precision: 'fixed', minutes: 60 },
      requested: { precision: 'fixed', minutes: 60 },
    }),
    '1 h, measured on this session',
  );
});

test('selector: offered only when catalog choices intersect tool choices, with write/read price and billed-usage note', () => {
  const offered = C.offeredSubscriptionCacheChoices(['5m', '1h'], [['5m', '1h']]);
  assert.deepEqual(offered, ['5m', '1h']);
  assert.deepEqual(C.offeredSubscriptionCacheChoices(['5m', '1h'], [undefined]), []);
  assert.deepEqual(C.offeredSubscriptionCacheChoices(undefined, [['5m', '1h']]), []);

  const sel = C.subscriptionCacheSelector(
    { ...claudeCache, past_limit: { precision: 'fixed', minutes: 5 } },
    claudeRatios,
    false,
    offered,
    null,
  );
  assert.equal(sel.label, 'Duration at launch');
  assert.deepEqual(sel.options, [
    { value: '', label: 'Tool default', price: null, selected: true },
    { value: '5m', label: '5 min', price: 'write ×1.25 · read ×0.1', selected: false },
    { value: '1h', label: '1 h', price: 'write ×2 · read ×0.1', selected: false },
  ]);
  assert.equal(
    sel.billedNote,
    'Past the plan limit, the tool drops to 5 min on billed usage credits; choosing 1 h keeps 1 h on billed usage credits.',
  );

  assert.equal(C.subscriptionCacheSelector(claudeCache, claudeRatios, true, offered, '5m'), null);
  assert.equal(C.subscriptionCacheSelector(claudeCache, claudeRatios, false, [], '5m'), null);
  const noPast = C.subscriptionCacheSelector(claudeCache, claudeRatios, false, offered, '5m');
  assert.equal(noPast.billedNote, null);
  assert.equal(noPast.options[1].selected, true);
  assert.ok(!JSON.stringify(sel).toLowerCase().includes('ttl'));
});
