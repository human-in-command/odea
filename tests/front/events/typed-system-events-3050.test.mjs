process.env.TZ = 'UTC';

import assert from 'node:assert/strict';
import { test as nodeTest } from 'node:test';
import { eventIconKind } from '../../../web/js/events/event-icons-pure.ts';
import { eventRendering } from '../../../web/js/events/events-pure.ts';
import { EVENT_DISPLAY_LEVEL, groupEventSeries, seriesInlineLabel } from '../../../web/js/events/events-series-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
const test = (name, body) => nodeTest(name, async (t) => { try { await body(t); } finally { setAppLanguage('fr'); } });

globalThis.addEventListener ??= () => {};

const sys = (id, event, event_data = {}, extra = {}) => ({
  id,
  thread_id: 7,
  kind: 'system',
  event,
  event_data,
  content: 'raw server prose',
  created_at: '2026-12-29T21:00:00Z',
  ...extra,
});

test('GoalEvent.action renders set, replace, confirm, achieved, clear and preserves historical fallback', () => {
  setAppLanguage('en');

  const cases = [
    { data: { actor: { name: 'a@m' }, action: 'set', goal: 'Ship' }, icon: 'goal_set', label: 'Goal updated', text: 'A set the goal: “Ship”' },
    { data: { actor: { name: 'a@m' }, action: 'replace', goal: 'Ship v2', previous: 'Ship' }, icon: 'goal_set', label: 'Goal updated', text: 'A replaced the goal: “Ship v2”' },
    { data: { actor: { name: 'a@m' }, action: 'confirm', confirmed: true, goal: 'Ship v2' }, icon: 'goal_confirmed', label: 'Goal confirmed', text: 'A confirmed the goal: “Ship v2”' },
    { data: { actor: { name: 'a@m' }, action: 'achieved', goal: 'Ship v2' }, icon: 'goal_confirmed', label: 'Goal achieved', text: 'A achieved the goal: “Ship v2”' },
    { data: { actor: { name: 'a@m' }, action: 'clear', goal: '' }, icon: 'fermeture', label: 'Goal cleared', text: 'A cleared the goal' },
    { data: { actor: { name: 'a@m' }, goal: 'Old set' }, icon: 'goal_set', label: 'Goal updated', text: 'A set the goal: “Old set”' },
    { data: { actor: { name: 'a@m' }, goal: 'Old rep', previous: 'Prev' }, icon: 'goal_set', label: 'Goal updated', text: 'A replaced the goal: “Old rep”' },
    { data: { actor: { name: 'a@m' }, goal: 'Old conf', confirmed: true }, icon: 'goal_confirmed', label: 'Goal confirmed', text: 'A confirmed the goal: “Old conf”' },
  ];

  for (const tc of cases) {
    const m = sys(1, 'goal', tc.data);
    const rendering = eventRendering(m);
    assert.equal(rendering.texte, tc.text);
    assert.equal(eventIconKind(m, rendering), tc.icon);
    const series = groupEventSeries([{ m, members: [m], rendering }]);
    assert.equal(series.length, 1);
    assert.equal(seriesInlineLabel(series[0]), tc.label);
  }
});

test('access_changed renders as quiet event with typed icon in EN and FR', () => {
  assert.equal(EVENT_DISPLAY_LEVEL.access_changed, 'quiet');

  setAppLanguage('en');
  const mInv = sys(10, 'access_changed', { actor: { kind: 'human', name: 'alice@odea' }, from: 'free', to: 'invitation' });
  const rInv = eventRendering(mInv);
  assert.equal(rInv.texte, 'Alice restricted thread access (by invitation)');
  assert.equal(eventIconKind(mInv, rInv), 'access_changed');

  setAppLanguage('fr');
  const mFree = sys(11, 'access_changed', { actor: { kind: 'human', name: 'alice@odea' }, from: 'invitation', to: 'free' });
  const rFree = eventRendering(mFree);
  assert.equal(rFree.texte, 'Alice a ouvert l’accès au fil (accès libre)');
  assert.equal(eventIconKind(mFree, rFree), 'access_changed');
});

test('wake consumes structured what and cause first while preserving historical fallback', () => {
  setAppLanguage('en');

  const resume = sys(20, 'wake', { what: 'occurrence', cause: 'turn_cut_resume', text: 'Structured resume text' }, { content: 'Different raw content' });
  assert.equal(eventRendering(resume).texte, 'Structured resume text');

  const scheduled = sys(21, 'wake', { what: 'set', number: 3, actor: { name: 'a@m' }, text: 'Check CI', cadence: 'once' });
  assert.equal(eventRendering(scheduled).texte, 'Wake-up #3 set by A: Check CI — once');

  const legacy = sys(22, '', {}, { content: 'Wakeup #4 scheduled for 2026-12-20T10:00:00Z.' });
  const legacyRendered = eventRendering(legacy);
  assert.equal(legacyRendered.famille, 'reveil');
  assert.match(legacyRendered.texte, /#4/);
});
