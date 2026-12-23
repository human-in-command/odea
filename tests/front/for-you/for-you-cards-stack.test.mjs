// Pure unit tests: "Pour toi" as cards — title and body of a question, option and its
// impact, order of the stack and "later", progress, and the finger gesture (a swipe
// never counts as a click).
//
// COMMAND (from the repository root):
//   node tests/front/for-you/for-you-cards-stack.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/for-you/for-you-pure.js', import.meta.url));
let P;
try { P = await import(chemin); } catch (e) { console.error(`FAILED: ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`FAILED: ${nom}\n  ${e.message}`); }
}

// -- title and body ----------------------------------------------------------

cas('a short first line followed by a body becomes the title', () => {
  const t = P.questionTitle('Terminer les sessions ?\n\n**Le problème** : quatre mécanismes.');
  assert.equal(t.title, 'Terminer les sessions ?');
  assert.equal(t.body, '**Le problème** : quatre mécanismes.');
});

cas('a single-line question: title only, empty body', () => {
  assert.deepEqual(P.questionTitle('  Comment j’enrôle le P52 ?  '), { title: 'Comment j’enrôle le P52 ?', body: '' });
});

cas('the title is read as plain text (Markdown heading, bold)', () => {
  assert.equal(P.questionTitle('## **Partage** : que vois-tu ?\nla suite').title, 'Partage : que vois-tu ?');
});

cas('a first line that is too long stays in the body', () => {
  const long = 'x'.repeat(P.TITLE_MAX + 1);
  assert.deepEqual(P.questionTitle(`${long}\nsuite`), { title: null, body: `${long}\nsuite` });
});

cas('a structural line does not make a title', () => {
  for (const s of ['- un\n- deux', '| a | b |\n|---|---|', '```\ncode\n```', '> citation\nsuite', '1. un\n2. deux']) {
    assert.equal(P.questionTitle(s).title, null, s);
  }
});

cas('empty or missing content', () => {
  assert.deepEqual(P.questionTitle(null), { title: null, body: '' });
});

// -- options -------------------------------------------------------------------

cas('"choice — impact" splits on the em dash', () => {
  assert.deepEqual(P.splitOption('Oui, tout le plan — Sessions d’abord ; filet de 30 j'),
    { title: 'Oui, tout le plan', detail: 'Sessions d’abord ; filet de 30 j' });
});

cas('the en dash also splits; only the first split counts', () => {
  assert.deepEqual(P.splitOption('Garder – b — c'), { title: 'Garder', detail: 'b — c' });
});

cas('a choice that is only a marker: the impact becomes the label', () => {
  assert.deepEqual(P.splitOption('A — figer = un état : lecture seule'),
    { title: 'figer = un état : lecture seule', detail: null });
  assert.deepEqual(P.splitOption('2) — garder'), { title: 'garder', detail: null });
  assert.deepEqual(P.splitOption('Oui — tout'), { title: 'Oui', detail: 'tout' });
});

cas('without a dash surrounded by spaces, the text alone', () => {
  assert.deepEqual(P.splitOption('Rien ne s’affiche'), { title: 'Rien ne s’affiche', detail: null });
  assert.deepEqual(P.splitOption('Wi-Fi—stable'), { title: 'Wi-Fi—stable', detail: null });
  assert.deepEqual(P.splitOption('Choix — '), { title: 'Choix —', detail: null });
});

// -- the stack ---------------------------------------------------------------

// the age is read from the timestamp (`age_min` no longer goes in the body) —
// `ageMin` minutes before a reference instant.
const DEPART = Date.parse('2026-10-20T10:00:00Z');
const q = (id, ageMin) => ({ request_id: id,
  created_at: new Date(DEPART - ageMin * 60000).toISOString() });

cas('oldest first, "later" at the end in gesture order', () => {
  const o = P.stackOrder([q(1, 5), q(2, 60), q(3, 30), q(4, 90)], [4, 2]);
  assert.deepEqual(o.toDecide.map((x) => x.request_id), [3, 1]);
  assert.deepEqual(o.later.map((x) => x.request_id), [4, 2]);
});

cas('on equal age, smallest id first; missing timestamp goes first', () => {
  const o = P.stackOrder([q(7, 10), q(5, 10), { request_id: 9 }], []);
  assert.deepEqual(o.toDecide.map((x) => x.request_id), [9, 5, 7]);
});

cas('the top card stays as long as it remains to be decided', () => {
  assert.equal(P.currentItem([3, 1], 1), 1);
  assert.equal(P.currentItem([3, 1], 8), 3);
  assert.equal(P.currentItem([], 1), null);
});

cas('"next" wraps around', () => {
  assert.equal(P.following([3, 1, 6], 1), 6);
  assert.equal(P.following([3, 1, 6], 6), 3);
  assert.equal(P.following([3], 3), 3);
});

cas('after a withdrawal, the next card takes its place', () => {
  assert.equal(P.afterWithdrawal([3, 1, 6], 1), 6);
  assert.equal(P.afterWithdrawal([3, 1, 6], 6), 3);
  assert.equal(P.afterWithdrawal([3], 3), null);
});

cas('later, bring back, forget gone questions', () => {
  assert.deepEqual(P.later([2, 4], 2), [4, 2]);
  assert.deepEqual(P.bringBackLate([4, 2], 4), [2]);
  assert.deepEqual(P.keepAlive([4, 2, 9], [2, 4]), [4, 2]);
});

// -- progress ------------------------------------------------------------------

cas('segments: done, to decide (top marked), later', () => {
  assert.deepEqual(P.progressValue(2, 3, 1, 0).segments, ['fait', 'fait', 'ici', '', '', 'tard']);
  assert.deepEqual(P.progressValue(0, 0, 0, -1).segments, []);
});

cas('too many segments: a continuous bar', () => {
  assert.deepEqual(P.progressValue(4, P.MAX_SEGMENTS, 0, 0), { part: 4 / (4 + P.MAX_SEGMENTS) });
});

// -- the finger gesture ------------------------------------------------------

cas('a still press is a tap', () => {
  assert.equal(P.classifyGesture(3, -4, 5), 'clic');
});

cas('a clear swipe left: later; upward: next', () => {
  assert.equal(P.classifyGesture(-120, 20, 122), 'tard');
  assert.equal(P.classifyGesture(10, -140, 141), 'suivante');
});

cas('a short swipe is neither gesture nor tap', () => {
  assert.equal(P.classifyGesture(-40, 0, 40), 'rien');
  assert.equal(P.classifyGesture(120, 0, 120), 'rien');
  assert.equal(P.classifyGesture(0, 120, 120), 'rien');
});

cas('a finger that slid then returned is not a tap', () => {
  assert.equal(P.classifyGesture(1, 1, 60), 'rien');
});

// -- texts -----------------------------------------------------------------------

cas('initials', () => {
  assert.equal(P.initials('Expert Odea'), 'EO');
  assert.equal(P.initials('demo-ops · jaket'), 'DO');
  assert.equal(P.initials('mabor'), 'MA');
  assert.equal(P.initials('Écrivain'), 'ÉC');
  assert.equal(P.initials(''), '?');
});

cas('the rest, as counts', () => {
  assert.equal(P.remainderSummary({ documents: 1, threads: 16 }), '1 document modifié · 16 fils');
  assert.equal(P.remainderSummary({ access: 2, requests: 1, sessions: 1, threads: 1 }),
    '2 alertes d’accès · 1 demande · 1 session à voir · 1 fil');
  assert.equal(P.remainderSummary({}), '');
});

cas('a card back from a reminder goes to the front', () => {
  const q = (id, remindBack) => ({ request_id: id, created_at: `2026-01-0${id}T00:00:00Z`, remind_back: remindBack });
  const o = P.stackOrder([q(1), q(2), q(3, true)], []);
  assert.deepEqual(o.toDecide.map((x) => x.request_id), [3, 1, 2]);
});

cas('beside the frieze the newest comes first, what is back from a reminder still ahead', () => {
  const at = (id, day, back = false) => ({ request_id: id, created_at: `2026-01-0${day}T00:00:00Z`, remind_back: back });
  const o = P.stackOrder([at(1, 1), at(2, 3), at(3, 2, true)], [], true);
  assert.deepEqual(o.toDecide.map((q) => q.request_id), [3, 2, 1]);
});

console.log(`${n - echecs}/${n} cas passent`);
if (echecs) process.exit(1);
