
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const dossier = '../../../web/js/sessions/';
let R;
try {
  R = await import(fileURLToPath(new URL(dossier + 'handoff-pure.ts', import.meta.url)));
} catch (e) { console.error(`ÉCHEC : ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

const ses = (id, pct, extra) => ({ id, role: `s${id}`, code: `c${id}`, machine: 'host', state: 'listening',
  ended_at: null, handoff: null, end: { mode: 'process', via: 'launch' },
  metrics: pct == null ? null : { percent: pct, context_used: 1000 }, ...extra });
const ids = (l) => l.map((x) => x.id);

cas('batch: the limit is 10', () => { assert.equal(R.HANDOFF_BATCH_MAX, 10); });

cas('batch: only handoffable sessions leave; the others excluded with their reason', () => {
  const l = [ses(1, 80), ses(2, 60, { handoff: { id: 4, state: 'handoff_note' } }),
    ses(3, 70, { ended_at: '2026-10-09T10:00:00Z' }), ses(4, 50, { handoff: { id: 5, state: 'done', successor: { name: 'x' } } })];
  const r = R.handoffBatch(l);
  assert.deepEqual(ids(r.parties), [1]);
  assert.deepEqual(r.exclues.map((x) => [x.s.id, x.raison]), [[2, 'relais en cours'], [3, 'terminée'], [4, 'relayée']]);
  assert.equal(r.desactive, false);
  assert.equal(r.libelle, 'Passer le relais à la sélection…');
});

cas('batch: above 10 handoffable, the button says so and disables itself', () => {
  const l = Array.from({ length: 11 }, (_, i) => ses(i + 1, 80));
  const r = R.handoffBatch(l);
  assert.equal(r.tooMany, true);
  assert.equal(r.desactive, true);
  assert.equal(r.libelle, 'Relais : 10 au plus (11 sélectionnées)');
  const dix = R.handoffBatch(l.slice(0, 10));
  assert.equal(dix.tooMany, false);
  assert.equal(dix.desactive, false);
});

cas('batch: nothing handoffable -> disabled, and the title says why', () => {
  const r = R.handoffBatch([ses(1, 80, { handoff: { id: 4, state: 'launch' } })]);
  assert.equal(r.desactive, true);
  assert.equal(r.titre, 'Aucune session sélectionnée ne peut passer le relais');
});

cas('batch: the effect shown before sending (one, several)', () => {
  assert.equal(R.batchHandoffEffect(1), '1 relève lancée ; l’ancienne terminée une fois sa passation écrite.');
  assert.equal(R.batchHandoffEffect(3),
    '3 relèves lancées l’une après l’autre ; les anciennes terminées une fois leur passation écrite.');
});

cas('batch: the effect per session comes from `end` (ended, closed, marked)', () => {
  assert.equal(R.shortHandoffEffect(ses(1, 1)), 'relève lancée, puis terminée par sa machine');
  assert.equal(R.shortHandoffEffect(ses(1, 1, { end: { mode: 'odea_only' } })), 'relève lancée, puis fermée dans Odea');
  assert.equal(R.shortHandoffEffect(ses(1, 1, { end: { mode: 'none', code: 'pas_lancee' } })),
    'relève lancée ; tenue hors d’Odea, marquée « relayée » : à fermer toi-même');
});

cas('batch: the report per session (the server line, or the refusal and its reason)', () => {
  assert.equal(R.handoffResult({ session_id: 1, ok: true, line: 'Relais demandé à s1.' }), 'Relais demandé à s1.');
  assert.equal(R.handoffResult({ session_id: 1, ok: true }), 'relais demandé');
  assert.equal(R.handoffResult({ session_id: 2, ok: false, code: 'relais_en_cours', reason: 'Un relais est déjà en cours.' }),
    'refusé : Un relais est déjà en cours');
  assert.equal(R.handoffResult({ session_id: 2, ok: false, code: 'x' }), 'refusé : x');
});

cas('batch: done handoff with ended successor is eligible again', () => {
  const r = R.handoffBatch([
    ses(1, 50, { handoff: { id: 5, state: 'done', successor: { name: 'x', ended_at: '2026-10-09T12:05:00Z' } } }),
  ]);
  assert.deepEqual(ids(r.parties), [1]);
  assert.equal(r.exclues.length, 0);
});

cas('batch: credit-paused sessions state immediate no-note launch in FR', () => {
  const paused = ses(1, 50, { state: 'will_not_answer', answer: { reason: 'subscription_paused' } });
  const suspended = ses(2, 50, { state: 'will_not_answer', answer: { reason: 'subscription_suspended' } });
  const turnCut = ses(3, 50, { delivery_blocked: 'turn' });
  assert.equal(R.isCreditPausedSession(paused), true);
  assert.equal(R.isCreditPausedSession(suspended), true);
  assert.equal(R.isCreditPausedSession(turnCut), true);
  assert.equal(R.isCreditPausedSession(ses(4, 50)), false);
  assert.match(R.shortHandoffEffect(paused), /pause crédit.*immédiatement sans passation/);
  assert.match(R.shortHandoffEffect(ses(4, 50, { end: { mode: 'odea_only' }, state: 'will_not_answer', answer: { reason: 'subscription_paused' } })), /fermée dans Odea/);
  assert.match(R.batchHandoffEffect(1, 1), /1 session en pause crédit.*immédiatement sans passation/);
  assert.match(R.batchHandoffEffect(2, 2), /2 sessions en pause crédit.*immédiatement sans passation/);
  assert.match(R.batchHandoffEffect(3, 1), /3 relèves.*1 en pause crédit immédiatement sans passation/);
});

console.log(`${n - echecs}/${n} cas`);
process.exit(echecs ? 1 : 0);
