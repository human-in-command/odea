import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { systemViews } from '../../../web/js/for-you/for-you-system-pure.ts';

const names = { session: () => '', agent: (a) => a };
const card = (over = {}) => ({
  id: 12, crew_id: 4, crew_name: 'Shop', structure_id: 2, gesture: 'close_thread', state: 'pending', act: 'close thread 42', why: 'Not foreseen.',
  asked_by: 'writer@host#ab12', asker_seat: 'desk', thread_id: 42, thread_subject: 'Release', created_at: '2027-01-01T09:00:00Z', ...over,
});
const viewOf = (over) => systemViews({ agreements: [card(over)] }, names)[0];

test('an agreement says who wants to do what, and what a refusal changes', () => {
  setAppLanguage('en');
  const view = viewOf({ asker_reason: 'finished' });
  assert.equal(view.key, 'sys-agreement-12');
  assert.equal(view.asks, true);
  assert.equal(view.seen, null);
  assert.equal(view.lines[0], 'writer@host#ab12 wants to close the thread “Release”.');
  assert.ok(!view.lines.some((line) => line.includes('Not foreseen.')));
  assert.match(view.lines[1], /“Shop” does not foresee it. If you refuse, nothing is done/);
  assert.ok(view.lines[2].includes('finished'));
});

test('a refusal needs a reason, an agreement does not', () => {
  const [yes, no] = viewOf().choices;
  assert.deepEqual([yes.path, yes.body, yes.reason], ['/api/v3/agreements/12/answer', { answer: 'yes' }, undefined]);
  assert.deepEqual([no.path, no.body, no.reason.field, no.reason.required], ['/api/v3/agreements/12/answer', { answer: 'no' }, 'reason', true]);
});

test('every gesture that can wait has its sentence in both languages, and a hidden title shows a number', () => {
  for (const lang of ['fr', 'en']) {
    setAppLanguage(lang);
    for (const gesture of ['open_thread', 'enter_thread', 'leave_thread', 'launch_session', 'close_thread', 'wake', 'rename_thread', 'reopen_thread']) {
      const [line] = viewOf({ gesture }).lines;
      assert.ok(line.startsWith('writer@host#ab12 ') && !line.includes('ag.'), line);
    }
    assert.ok(viewOf({ thread_subject: undefined }).lines[0].includes('#42'));
    assert.match(viewOf({ gesture: 'open_thread', thread_subject: undefined, thread_id: undefined }).lines[0], /(a thread|un fil)\.$/);
  }
});

test('the card names who is concerned, and the new name or goal', () => {
  setAppLanguage('en');
  const targets = ['reviewer@host#cd34'];
  const first = (over) => viewOf(over).lines[0];
  assert.match(first({ gesture: 'enter_thread', targets }), /bring reviewer@host#cd34 into the thread “Release”/);
  assert.match(first({ gesture: 'leave_thread', targets }), /remove reviewer@host#cd34 from the thread “Release”/);
  assert.match(first({ gesture: 'wake', targets }), /wake reviewer@host#cd34 in the thread “Release”/);
  assert.match(first({ gesture: 'rename_thread', new_subject: 'Autumn' }), /rename the thread “Release” to “Autumn”/);
  assert.match(first({ gesture: 'rename_thread', new_goal: 'Ship' }), /change the goal of the thread “Release” to “Ship”/);
  assert.match(first({ gesture: 'rename_thread' }), /the name or the goal/);
  assert.match(first({ gesture: 'launch_session' }), /launch a session in the thread “Release”\.$/);
  assert.match(first({ gesture: 'launch_session', thread_subject: undefined, thread_id: undefined }), /launch a session in a new thread\.$/);
  assert.equal(viewOf({ gesture: 'open_thread', targets }).lines[1], 'With: reviewer@host#cd34');
});

test('the card prefers session roles, falls back when missing, and adds session codes when two roles match', () => {
  setAppLanguage('fr');
  const named = viewOf({
    gesture: 'enter_thread',
    thread_subject: 'Pilotage litiges',
    asked_by: 'litiges-demo@nomade#ab12',
    asker_role: 'Pilote litiges',
    targets: ['litiges-demo@nomade#cd34'],
    target_roles: ['Juriste conformité'],
  });
  assert.equal(named.lines[0], 'Pilote litiges veut faire entrer Juriste conformité dans le fil « Pilotage litiges ».');

  const sameRole = viewOf({
    gesture: 'enter_thread',
    thread_subject: 'Pilotage litiges',
    asked_by: 'litiges-demo@nomade#ab12',
    asker_role: 'Analyste',
    targets: ['litiges-demo@nomade#cd34'],
    target_roles: ['Analyste'],
  });
  assert.equal(sameRole.lines[0], 'Analyste · ab12 veut faire entrer Analyste · cd34 dans le fil « Pilotage litiges ».');

  const partial = viewOf({
    gesture: 'open_thread',
    thread_subject: 'Pilotage litiges',
    asked_by: 'litiges-demo@nomade#ab12',
    asker_role: 'Pilote litiges',
    targets: ['litiges-demo@nomade#cd34', 'litiges-demo@nomade#ef56'],
    target_roles: ['Juriste', ''],
  });
  assert.equal(partial.lines[0], 'Pilote litiges veut ouvrir le fil « Pilotage litiges ».');
  assert.equal(partial.lines[1], 'Avec : Juriste, litiges-demo@nomade#ef56');
});
