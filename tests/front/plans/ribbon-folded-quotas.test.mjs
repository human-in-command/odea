import assert from 'node:assert/strict';
import { test } from 'node:test';

import { installFakeDom } from '../decks/fake-dom.mjs';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

const NOW = Date.now();

function entryOf(allowances) {
  const cs = [{ id: 1, provider: 'google', label: 'Google', allowances, quotas: [], windows: [] }];
  return { provider: 'google', name: 'Google', cs, billingTier: 'paid', tokens7d: 0 };
}

const TWO_QUOTAS = [
  { quota_key: 'gemini', state: 'open', used_share: 11 },
  { quota_key: 'claude-gpt', state: 'exhausted', used_share: 100, renews_at: new Date(NOW + 6 * 86400e3).toISOString() },
];

test('the collapsed card names both quotas with their values', async () => {
  setAppLanguage('fr');
  const restore = installFakeDom(() => Promise.resolve({ ok: true, json: async () => ({}) }));
  try {
    const { renderCard } = await import('../../../web/js/plans/plans-tiles.ts');
    const chip = renderCard(entryOf(TWO_QUOTAS), false, () => {}, true);
    const text = chip.textContent;
    assert.ok(text.includes('Gemini 11%'), text);
    assert.ok(text.includes('Gemini 11% · Cl·GPT Plein'), text);
    assert.ok(!text.includes('↻'), 'the collapsed card carries no countdown');
  } finally {
    restore();
  }
});

test('the expanded card lists one line per quota and no single-quota state', async () => {
  setAppLanguage('fr');
  const restore = installFakeDom(() => Promise.resolve({ ok: true, json: async () => ({}) }));
  try {
    const { renderCard } = await import('../../../web/js/plans/plans-tiles.ts');
    const card = renderCard(entryOf(TWO_QUOTAS), false, () => {}, false);
    const lines = card.querySelectorAll('.pl-quota');
    assert.equal(lines.length, 2);
    assert.equal(card.querySelectorAll('.pl-state').length, 0, 'the single-quota state line is replaced');
    assert.equal(card.querySelectorAll('.pl-volume').length, 0, 'the volume moves to the tooltip');
  } finally {
    restore();
  }
});
