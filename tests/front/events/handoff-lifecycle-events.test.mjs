import assert from 'node:assert/strict';
import { test } from 'node:test';

import { classifyEvent, eventRendering, mergeEvents } from '../../../web/js/events/events-pure.ts';
import { eventIconKind } from '../../../web/js/events/event-icons-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

function handoffMsg(data) {
  return { kind: 'system', event: 'invited', event_data: { cause: 'handoff', handoff: { handoff_id: 42, ...data } } };
}

test('note_deposited stage renders classic and hibernated lines in FR and EN as discreet Level 3 pills', () => {
  setAppLanguage('fr');
  const classicFr = eventRendering(handoffMsg({
    stage: 'note_deposited',
    predecessor: 'agora-gemini@workstation#PO Odea',
    trigger: 'auto',
    context: 410000,
    threshold: 400000,
  }));
  assert.equal(classicFr.famille, 'fil');
  assert.equal(classicFr.ton, null);
  assert.equal(classicFr.qui, 'PO Odea');
  assert.equal(classicFr.texte, 'PO Odea a déposé sa passation · relève automatique, 410 k > 400 k');
  assert.equal(classifyEvent(handoffMsg({ stage: 'note_deposited', predecessor: 'agora-gemini@workstation#PO Odea' })), null);

  const hibFr = eventRendering(handoffMsg({
    stage: 'note_deposited',
    hibernated: true,
    predecessor: 'agora-gemini@workstation#Veilleur',
  }));
  assert.equal(hibFr.qui, 'Veilleur');
  assert.equal(hibFr.texte, 'Veilleur a déposé sa passation · veille automatique, réveil automatique au prochain message');

  setAppLanguage('en');
  const hibEn = eventRendering(handoffMsg({
    stage: 'note_deposited',
    hibernated: true,
    predecessor: 'agora-gemini@workstation#Watcher',
  }));
  assert.equal(hibEn.qui, 'Watcher');
  assert.equal(hibEn.texte, 'Watcher deposited its handoff note · automatic hibernation, woken automatically by the next message');
  setAppLanguage('fr');
});

test('launch_requested stage renders in FR and EN with optional tool/model changes and qui=null', () => {
  setAppLanguage('fr');
  const rFr = eventRendering(handoffMsg({
    stage: 'launch_requested',
    predecessor: 'agora-gemini@workstation#Veilleur',
    changes: { tool: ['claude-code', 'gemini'] },
  }));
  assert.equal(rFr.famille, 'arrivee');
  assert.equal(rFr.ton, null);
  assert.equal(rFr.qui, null);
  assert.equal(rFr.texte, 'Relève lancée pour Veilleur · outil claude-code → gemini');
  assert.equal(classifyEvent(handoffMsg({ stage: 'launch_requested', predecessor: 'agora-gemini@workstation#Veilleur' })), null);

  setAppLanguage('en');
  const rEn = eventRendering(handoffMsg({
    stage: 'launch_requested',
    predecessor: 'agora-gemini@workstation#Watcher',
  }));
  assert.equal(rEn.qui, null);
  assert.equal(rEn.texte, 'Successor launched for Watcher');
  setAppLanguage('fr');
});

test('a waiting or cancelled successor is its own line, never a takeover', () => {
  const predecessor = 'agora-gemini@workstation#Watcher';
  setAppLanguage('en');
  for (const [stage, text, icon] of [
    ['successor_waiting', 'The successor of Watcher is waiting: no model allowed by the seat is free', 'waiting_turn'],
    ['successor_cancelled', 'Watcher closed before its successor launched; the handoff note is kept', 'handoff_note'],
  ]) {
    const line = handoffMsg({ stage, predecessor });
    assert.equal(eventRendering(line).texte, text);
    assert.equal(eventIconKind(line, eventRendering(line)), icon);
    assert.equal(mergeEvents([handoffMsg({ stage: 'launch_requested', predecessor }), line]).length, 2);
  }
  for (const [waitCause, text] of [
    ['no_credit', 'Wake-up of Watcher is waiting for credit: no usable subscription is free; it will wake automatically when credit returns'],
    ['seat_levels', 'Wake-up of Watcher is waiting: no model allowed by the seat is free; it will wake automatically when one is'],
    [undefined, 'Wake-up of Watcher is waiting'],
  ]) {
    const line = handoffMsg({ stage: 'wake_waiting', ...(waitCause ? { wait_cause: waitCause } : {}), predecessor });
    assert.equal(eventRendering(line).texte, text);
    assert.equal(eventIconKind(line, eventRendering(line)), 'waiting_turn');
    assert.equal(mergeEvents([handoffMsg({ stage: 'launch_requested', predecessor }), line]).length, 2);
  }
  setAppLanguage('fr');
  assert.equal(
    eventRendering(handoffMsg({ stage: 'wake_waiting', wait_cause: 'no_credit', predecessor })).texte,
    'Le réveil de Watcher attend le retour du crédit : aucun abonnement utilisable n’est libre ; il repartira automatiquement dès son retour',
  );
  assert.equal(
    eventRendering(handoffMsg({ stage: 'wake_waiting', wait_cause: 'seat_levels', predecessor })).texte,
    'Le réveil de Watcher est en attente : aucun modèle permis par le poste n’est libre ; il repartira automatiquement dès qu’un modèle autorisé sera libre',
  );
  assert.equal(
    eventRendering(handoffMsg({ stage: 'wake_waiting', predecessor })).texte,
    'Le réveil de Watcher est en attente',
  );
});
