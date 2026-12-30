process.env.TZ = 'UTC';

import assert from 'node:assert/strict';
import test from 'node:test';
import { EVENT_ICON_STROKES, eventIconKind } from '../../../web/js/events/event-icons-pure.ts';
import { eventRendering, mergeEvents } from '../../../web/js/events/events-pure.ts';
import { EVENT_DISPLAY_LEVEL, groupEventSeries, seriesInlineLabel } from '../../../web/js/events/events-series-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { installDom } from '../for-you/for-you-fake-dom.mjs';

globalThis.addEventListener ??= () => {};

const sys = (id, event, event_data = {}, extra = {}) => ({
  id,
  thread_id: 7,
  kind: 'system',
  event,
  event_data,
  content: 'raw server prose that must not be parsed',
  created_at: '2026-12-29T21:00:00Z',
  ...extra,
});

test('every contract event in EVENT_DISPLAY_LEVEL maps to a typed non-neutre icon without text parsing', () => {
  for (const name of Object.keys(EVENT_DISPLAY_LEVEL)) {
    const m = sys(1, name, {});
    const rendering = eventRendering(m);
    const kind = eventIconKind(m, rendering);
    assert.notEqual(kind, 'neutre', `event ${name} must not fall back to neutre`);
    assert.ok(EVENT_ICON_STROKES.has(kind), `icon kind ${kind} missing from EVENT_ICON_STROKES`);
  }
});

test('all 25 typed icon kinds are derived from closed event_data fields', () => {
  const cases = [
    ['fil_ouvert', sys(1, 'opened', { actor: { name: 'a@m' } })],
    ['fil_renomme', sys(2, 'renamed', { actor: { name: 'a@m' }, old: 'A', new: 'B' })],
    ['fil_rouvert', sys(3, 'reopened', { actor: { name: 'a@m' } })],
    ['fermeture', sys(4, 'closed', { actor: { name: 'a@m' } })],
    ['goal_set', sys(5, 'goal', { actor: { name: 'a@m' }, goal: 'Ship' })],
    ['goal_confirmed', sys(6, 'goal', { actor: { name: 'a@m' }, goal: 'Ship', confirmed: true })],
    ['arrivee', sys(7, 'joined', { participant: 'a@m#PO' })],
    ['sortie', sys(8, 'left', { who: 'a@m#PO', auto: true })],
    ['handoff_relais', sys(9, 'invited', { cause: 'handoff', handoff: { predecessor: 'a@m#PO', successor: 'b@m#PO' } })],
    ['handoff_note', sys(10, 'invited', { cause: 'handoff', handoff: { stage: 'note_deposited', predecessor: 'a@m#PO' } })],
    ['invite_approved', sys(11, 'invite_approved', { owner_name: 'Bob', agent_name: 'api', action: 'thread_only' })],
    ['invite_refused', sys(12, 'invite_refused', { owner_name: 'Bob', agent_name: 'api' })],
    ['end_warned', sys(13, 'end_warned', { session: 'a@m#PO', minutes: 5 })],
    ['document', sys(14, 'document', { actor: { name: 'a@m' }, title: 'Plan' })],
    ['feedback', sys(15, 'document', { actor: { name: 'a@m' }, title: 'Plan', feedback: true })],
    ['doc_pin', sys(16, 'document', { actor: { name: 'a@m' }, title: 'Plan', pin_action: 'pin' })],
    ['doc_archive', sys(17, 'document', { actor: { name: 'a@m' }, title: 'Plan', archive_action: 'archive' })],
    ['doc_attach', sys(18, 'document', { actor: { name: 'a@m' }, title: 'Plan', action: 'attach', origin_thread_id: 2 })],
    ['block_decision', sys(19, 'block_status', { actor: { name: 'a@m' }, excerpt: 'E', status: 'kept' })],
    ['reveil', sys(20, 'wake', { number: 1, text: 'ping' })],
    ['question', sys(21, 'question_closed', { actor: { name: 'a@m' } })],
    ['mandat', sys(22, 'mandate', { actor: { name: 'a@m' } })],
    ['secret', sys(23, 'secret_for_human', { actor: { name: 'a@m' }, label: 'API' })],
    ['waiting_turn', sys(24, 'waiting_turn', { session: 'a@m#PO', message_ids: [1], since: '2026-12-29T20:00:00Z' })],
    ['echec', sys(25, 'invited', { cause: 'zdr', zdr: { subscription: 'google', label: 'Google' } })],
  ];
  for (const [expected, m] of cases) {
    assert.equal(eventIconKind(m, eventRendering(m)), expected);
  }
});

test('missing renderers: end_warned, invite_approved, invite_refused, left.auto, waiting_turn, zdr', () => {
  setAppLanguage('fr');
  assert.equal(eventRendering(sys(1, 'end_warned', { session: 'a@m#Dev', minutes: 5 })).texte,
    'Dev n’a plus de fil ouvert et sera terminée dans 5 min');
  assert.equal(eventRendering(sys(2, 'invite_approved', { owner_name: 'Bob', agent_name: 'api', action: 'thread_only' })).texte,
    'Bob a approuvé api pour ce fil');
  assert.equal(eventRendering(sys(3, 'invite_approved', { owner_name: 'Bob', agent_name: 'api', action: 'lend_team', team_name: 'Core' })).texte,
    'Bob a prêté api à Core');
  assert.equal(eventRendering(sys(4, 'invite_refused', { owner_name: 'Bob', agent_name: 'api' })).texte,
    'Bob a refusé api');
  assert.equal(eventRendering(sys(5, 'left', { who: 'a@m#Dev', auto: true })).texte,
    'Dev a quitté le fil automatiquement');
  const zdrTalk = eventRendering(sys(6, 'invited', { cause: 'zdr', zdr: { subscription: 'google', label: 'Google' } }));
  assert.equal(eventIconKind(sys(6, 'invited', { cause: 'zdr', zdr: { subscription: 'google', label: 'Google' } }), zdrTalk), 'echec');

  setAppLanguage('en');
  assert.equal(eventRendering(sys(1, 'end_warned', { session: 'a@m#Dev', minutes: 5 })).texte,
    'Dev has no open thread left and will be terminated in 5 min');
  assert.equal(eventRendering(sys(2, 'invite_approved', { owner_name: 'Bob', agent_name: 'api', action: 'thread_only' })).texte,
    'Bob approved api for this thread');
  assert.equal(eventRendering(sys(4, 'invite_refused', { owner_name: 'Bob', agent_name: 'api' })).texte,
    'Bob declined api');
  assert.equal(eventRendering(sys(5, 'left', { who: 'a@m#Dev', auto: true })).texte,
    'Dev left the thread automatically');
});

test('step events read as sentences in both languages, with the step text', () => {
  const actor = { name: 'alice@odea' };
  const lines = [
    sys(1, 'step_added', { actor, body: 'Write the plan', status: 'to_discuss' }),
    sys(2, 'step_removed', { actor, body: 'Write the plan' }),
    sys(3, 'step_status', { actor, body: 'Write the plan', from: 'to_discuss', to: 'in_progress' }),
    sys(4, 'step_status', { actor, body: 'Write the plan', from: 'done', to: 'done', previous_body: 'Plan' }),
  ];
  for (const [language, expected] of [
    ['fr', [/a ajouté une étape : Write the plan$/, /a retiré une étape : Write the plan$/,
      /à « en cours » : Write the plan$/, /a reformulé une étape : Write the plan$/]],
    ['en', [/added a step: Write the plan$/, /removed a step: Write the plan$/,
      /to “in progress”: Write the plan$/, /reworded a step: Write the plan$/]],
  ]) {
    setAppLanguage(language);
    lines.forEach((m, i) => assert.match(eventRendering(m).texte, expected[i]));
  }
});

test('quiet series inline labels: goal, session join/leave/round-trip, handoff relay, mixed series', () => {
  setAppLanguage('fr');
  const [gSet] = groupEventSeries(mergeEvents([sys(1, 'goal', { actor: { name: 'a@m' }, goal: 'X' })]));
  assert.equal(seriesInlineLabel(gSet), 'But mis à jour');

  const [gConf] = groupEventSeries(mergeEvents([sys(2, 'goal', { actor: { name: 'a@m' }, goal: 'X', confirmed: true })]));
  assert.equal(seriesInlineLabel(gConf), 'But confirmé');

  const [joinOnly] = groupEventSeries(mergeEvents([sys(3, 'joined', { participant: 'a@m#Dev' })]));
  assert.equal(seriesInlineLabel(joinOnly), 'Dev');

  const [roundTrip] = groupEventSeries(mergeEvents([
    sys(4, 'joined', { participant: 'a@m#Dev' }),
    sys(5, 'left', { who: 'a@m#Dev', auto: true }),
  ]));
  assert.deepEqual(roundTrip.icons, ['arrivee', 'sortie']);
  assert.equal(seriesInlineLabel(roundTrip), 'Dev');

  const [relay] = groupEventSeries(mergeEvents([
    sys(6, 'invited', { cause: 'handoff', handoff: { predecessor: 'a@m#PO', successor: 'b@m#PO' } }),
  ]));
  assert.equal(seriesInlineLabel(relay), 'Relais · PO');

  const [mixed] = groupEventSeries(mergeEvents([
    sys(7, 'joined', { participant: 'a@m#Dev' }),
    sys(8, 'document', { actor: { name: 'b@m' }, title: 'Spec', feedback: true }),
  ]));
  assert.equal(seriesInlineLabel(mixed), null);

  setAppLanguage('en');
  assert.equal(seriesInlineLabel(gSet), 'Goal updated');
  assert.equal(seriesInlineLabel(gConf), 'Goal confirmed');
  assert.equal(seriesInlineLabel(relay), 'Handoff · PO');
});

test('DOM: quiet series inline labels, mixed counter, alert card echec icon, and wakeup tint', async () => {
  const dom = installDom();
  try {
    const { createEventPills } = await import('../../../web/js/messages/messages-events.ts');
    setAppLanguage('fr');
    const msgsById = new Map();
    const pills = createEventPills({
      getMsgsById: () => msgsById,
      renderText: (t) => [document.createTextNode(t)],
      renderMessageEl: () => document.createElement('div'),
    });

    const [goalSeries] = groupEventSeries(mergeEvents([sys(1, 'goal', { actor: { name: 'a@m' }, goal: 'X', confirmed: true })]));
    const goalEl = pills.seriesEl(goalSeries);
    assert.equal(goalEl.querySelector('.msg-sys-quiet-label').textContent, 'But confirmé');
    assert.ok(goalEl.querySelector('.msg-sys-ic.ic-goal_confirmed svg'));
    assert.equal(goalEl.querySelector('.msg-sys-ic.ic-goal_confirmed svg').getAttribute('width'), '16');
    assert.equal(goalEl.querySelector('.msg-sys-ic.ic-goal_confirmed svg path').getAttribute('stroke-width'), '1.85');

    const [mixedSeries] = groupEventSeries(mergeEvents([
      sys(2, 'wake', { number: 1, text: 'ping' }),
      sys(3, 'document', { actor: { name: 'b@m' }, title: 'Spec', feedback: true }),
    ]));
    const mixedEl = pills.seriesEl(mixedSeries);
    assert.equal(mixedEl.querySelector('.msg-sys-quiet-label'), null);
    assert.equal(mixedEl.querySelector('.msg-sys-quiet-count').textContent, '×2');
    assert.ok(mixedEl.querySelector('.msg-sys-ic.ic-reveil'));

    const alertMsg = sys(4, 'launch_failed', { reason: 'poste muet' });
    const alertEl = pills.pillEl({ m: alertMsg, members: [alertMsg], rendering: eventRendering(alertMsg) });
    assert.ok(alertEl.className.includes('niv-alerte'));
    assert.ok(alertEl.querySelector('.msg-sys-ic.ic-echec svg'));
    assert.equal(alertEl.querySelector('.msg-sys-dot'), null);
  } finally {
    if (typeof dom === 'function') dom();
    else dom?.restore?.();
  }
});
