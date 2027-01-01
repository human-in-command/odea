
import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const E = await import(fileURLToPath(new URL(
  '../../../web/js/events/events-pure.ts', import.meta.url)));

import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

const ligne = (reactions, extraData = {}) => ({
  id: 9, kind: 'system', event: 'waiting_turn', thread_id: 1,
  content: 'raw server prose',
  event_data: { session: 'x', message_ids: [5, 6], since: '2026-12-19T10:00:00Z', ...extraData },
  reactions,
});

test('waiting_turn renders from structured fields without raw server prose', (ctx) => {
  ctx.mock.timers.enable({ apis: ['Date'], now: Date.parse('2026-12-01T12:00:00Z') });
  setAppLanguage('fr');
  const r = E.eventRendering(ligne([]));
  assert.equal(r.famille, 'waiting_turn');
  assert.equal(r.qui, 'x');
  assert.match(r.texte, /^x est en cours de tour \(depuis 19\/12 11:00\) — 2 messages en attente$/);
  assert.equal(r.libelle, null);

  setAppLanguage('en');
  const rEn = E.eventRendering(ligne([{ emoji: '✅' }], { message_ids: [5] }));
  assert.match(rEn.texte, /^x is busy with a turn \(since 19\/12 11:00\) — 1 message waiting$/);
  assert.equal(rEn.libelle, 'delivered ✅');
  setAppLanguage('fr');
});

