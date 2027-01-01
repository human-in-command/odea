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
  const view = viewOf({ given_reason: 'finished' });
  assert.equal(view.key, 'sys-agreement-12');
  assert.equal(view.asks, true);
  assert.equal(view.seen, null);
  assert.equal(view.lines[0], 'writer@host#ab12 wants to close the thread “Release”.');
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
