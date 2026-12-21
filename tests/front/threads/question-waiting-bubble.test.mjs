// Pure unit tests: the answer arriving live sets its time on the question in memory,
// as questionRetiree sets the withdrawal; the bubble leading back to a question off
// screen is placed at its height in the scroll (question-bubble-pure.js).
//
// COMMAND (from the repository root):
//   node tests/front/threads/question-waiting-bubble.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const js = (f) => fileURLToPath(new URL(`../../../web/js/${f}`, import.meta.url));
let E; let B;
try { E = await import(js('events/events-pure.js')); B = await import(js('threads/question-bubble-pure.js')); }
catch (e) { console.error(`ÉCHEC : ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}
const demande = (extra) => ({ id: 96315, thread_id: 385, kind: 'request',
  content: 'La question', author: { agent_type: 'claude' }, ...extra });

// -- questionRepondue: the answer arrives live -----------------------------------

cas('the answer sets its timestamp on the question without mutating it', () => {
  const q = demande();
  const r = E.answeredQuestion(q, { kind: 'message', created_at: '2026-11-20T12:34:56Z',
    author: { agent_type: 'humain' }, reply_to: 96315 });
  assert.equal(r.answered_at, '2026-11-20T12:34:56Z');
  assert.equal(q.repondu_a, undefined); // the received question does not change
});

// -- bullesQuestions: where to put the bubble -------------------------------------

const fen = { scrollTop: 2000, clientHeight: 500, scrollHeight: 3000 };

cas('an on-screen question has no bubble', () => {
  assert.deepEqual(B.questionBubbles([{ rid: 1, haut: 2200, hauteur: 300 }], fen), []);
});

cas('a half-scrolled-off question that is still visible enough has no bubble', () => {
  assert.deepEqual(B.questionBubbles([{ rid: 1, haut: 1800, hauteur: 300 }], fen), []);
});

cas('a question above: an upward bubble at its scroll height', () => {
  const [b] = B.questionBubbles([{ rid: 7, haut: 1200, hauteur: 300 }], fen);
  assert.deepEqual(b.rids, [7]);
  assert.equal(b.sens, 'haut');
  assert.equal(b.y, Math.round((1200 + 60) / 3000 * 500)); // 210
});

cas('a question below: the bubble points downward', () => {
  const [b] = B.questionBubbles([{ rid: 7, haut: 2600, hauteur: 200 }], fen);
  assert.equal(b.sens, 'bas');
});

cas('the bubble stays inside the viewport (margins)', () => {
  const [haut] = B.questionBubbles([{ rid: 1, haut: 0, hauteur: 40 }], fen);
  assert.equal(haut.y, B.MARGIN);
});

cas('two nearby questions merge into one bubble with the count', () => {
  const l = B.questionBubbles([{ rid: 2, haut: 1300, hauteur: 100 }, { rid: 1, haut: 1200, hauteur: 80 }], fen);
  assert.equal(l.length, 1);
  assert.deepEqual(l[0].rids, [1, 2]);
});

cas('two distant questions: two bubbles', () => {
  const l = B.questionBubbles([{ rid: 1, haut: 100, hauteur: 80 }, { rid: 2, haut: 1500, hauteur: 80 }], fen);
  assert.equal(l.length, 2);
});

cas('empty viewport or zero-height card: nothing', () => {
  assert.deepEqual(B.questionBubbles([{ rid: 1, haut: 0, hauteur: 0 }], fen), []);
  assert.deepEqual(B.questionBubbles([{ rid: 1, haut: 0, hauteur: 50 }], {}), []);
});

cas('the label states how many and where', () => {
  assert.equal(B.bubbleLabel(1, 'haut'), 'Une question t’attend plus haut — y aller');
  assert.equal(B.bubbleLabel(2, 'bas'), '2 questions t’attendent plus bas — y aller');
});

console.log(`${n - echecs}/${n} cas passent`);
if (echecs) process.exit(1);
