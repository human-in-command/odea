import { test } from 'node:test';
import assert from 'node:assert/strict';
import { tp } from '../../../web/js/i18n/i18n-pure.ts';
import { TEXTS as en } from '../../../web/js/i18n/locales/en/structures-pure.ts';
import { TEXTS as fr } from '../../../web/js/i18n/locales/fr/structures-pure.ts';
import { problemText } from '../../../web/js/structures/structure-problem-pure.ts';

const plan = { seats: [{ key: 'billing', name: 'Billing' }, { key: 'lead', name: 'Lead' }], threads: [] };
const flaw = (problem) => ({ why: 'seat "billing" is wrong', what_to_do: 'Fix it.', resource: 'seat', id: 'billing', plan_problem: problem });

const problems = (texts) => Object.keys(texts).filter((key) => key.startsWith('structures.problem_')).sort();

test('both languages have a sentence for the same problems, the compiler holds the closed list', () => {
  assert.ok(problems(en).length >= 60);
  assert.deepEqual(problems(fr), problems(en));
});

test('a problem names the blocks as they are shown, never by the server sentence', () => {
  const text = problemText(flaw({ code: 'seat_apart_from_seat_above', other_seats: ['lead'] }), plan);
  assert.match(text, /Billing.*Lead/);
  assert.doesNotMatch(text, /billing|\{/);
  assert.equal(problemText(flaw({ code: 'brand_new' }), plan), tp('structures.problem_unknown'));
  assert.match(problemText(flaw({ code: 'seat_loop', other_seats: ['gone'] }), plan), new RegExp(tp('structures.a_seat')));
});
