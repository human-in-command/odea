
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const dossier = '../../../web/js/';
let R;
try {
  R = await import(fileURLToPath(new URL(dossier + 'network/network-pure.js', import.meta.url)));
} catch (e) { console.error(`ÉCHEC : ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

const msg = (id, fil, who) => ({ id, thread_id: fil, who });
const liv = (who, fil, upto) => ({ who, thread_id: fil, upto });

cas('a delivery brings messages from others since the last receipt', () => {
  const e = R.createDeliveries(100);
  R.recordMessages(e, [msg(101, 88, 'A'), msg(102, 88, 'B'), msg(103, 90, 'A')]);
  assert.deepEqual(R.recordDeliveries(e, [liv('B', 88, 102)]),
    [{ who: 'B', thread_id: 88, n: 1 }]);
  R.recordMessages(e, [msg(104, 88, 'A'), msg(105, 88, null)]);
  assert.deepEqual(R.recordDeliveries(e, [liv('B', 88, 105)]),
    [{ who: 'B', thread_id: 88, n: 2 }]);
});

cas('a re-read receipt (server margin) or one covering only its own: nothing', () => {
  const e = R.createDeliveries(100);
  R.recordMessages(e, [msg(101, 88, 'A'), msg(102, 88, 'B')]);
  assert.equal(R.recordDeliveries(e, [liv('B', 88, 102)]).length, 1);
  assert.deepEqual(R.recordDeliveries(e, [liv('B', 88, 102)]), []);
  assert.deepEqual(R.recordDeliveries(e, [liv('A', 88, 101)]), []);
});

cas('before the view opens, nothing is replayed', () => {
  const e = R.createDeliveries(100);
  assert.deepEqual(R.recordDeliveries(e, [liv('B', 88, 99)]), []);
  assert.deepEqual(R.recordDeliveries(e, [liv('B', 88, 100)]), []);
});

cas('message memory stays bounded', () => {
  const e = R.createDeliveries(0);
  R.recordMessages(e, Array.from({ length: 5000 }, (_, i) => msg(i + 1, 88, 'A')));
  assert.ok(e.msgs.get(88).length <= R.ELECTRONS.memory);
});

const O = R.ELECTRONS;

cas('an electron stays visible for the full duration of its trip (>= 3 s)', () => {
  assert.ok(O.tripMs >= 3000);
  const f = R.createQueue();
  R.schedule(f, [{ lien: 'L', sens: 'envoi' }], 1000);
  assert.equal(R.advance(f, 1000).length, 1);
  assert.equal(R.advance(f, 1000 + O.tripMs - 1).length, 1);
  assert.equal(R.advance(f, 1000 + O.tripMs).length, 0);
  assert.equal(f.electrons.length, 0, 'le fini est retiré');
});

cas('a burst on a line: one electron at a time, each leaving when the previous arrives', () => {
  const f = R.createQueue();
  R.schedule(f, [1, 2, 3].map(() => ({ lien: 'L', sens: 'envoi' })), 0);
  const debuts = f.electrons.map((x) => x.start);
  assert.deepEqual(debuts, [0, O.tripMs, 2 * O.tripMs]);
  const a = R.advance(f, O.tripMs - 1);
  assert.equal(a.length, 1);
  const b = R.advance(f, O.tripMs);
  assert.equal(b.length, 1);
  assert.ok(b[0].p < 0.05);
});

cas('the next electron waits for the previous one even across polls', () => {
  const f = R.createQueue();
  R.schedule(f, [{ lien: 'L', sens: 'envoi' }], 0);
  R.schedule(f, [{ lien: 'L', sens: 'envoi' }], 100);
  assert.equal(f.electrons[1].start, O.tripMs);
});

cas('both directions and two lines do not wait for each other', () => {
  const f = R.createQueue();
  R.schedule(f, [{ lien: 'L', sens: 'envoi' }, { lien: 'L', sens: 'livraison' },
    { lien: 'M', sens: 'envoi' }], 0);
  assert.deepEqual(f.electrons.map((x) => x.start), [0, 0, 0]);
});

cas('two beats — delivery leaves when its thread send arrives', () => {
  const f = R.createQueue();
  R.schedule(f, [
    { lien: 'S', threadId: 1, sens: 'livraison' },
    { lien: 'A', threadId: 1, sens: 'envoi' },
    { lien: 'S', threadId: 1, sens: 'livraison' },
    { lien: 'H', threadId: 1, sens: 'livraison' },
    { lien: 'T', threadId: 2, sens: 'livraison' },
  ], 1000);
  const d = (lien) => f.electrons.filter((x) => x.lien === lien).map((x) => x.start);
  assert.deepEqual(d('A'), [1000]);
  assert.deepEqual(d('S'), [1000 + O.tripMs, 1000 + 2 * O.tripMs]);
  assert.deepEqual(d('H'), [1000 + O.tripMs]);
  assert.deepEqual(d('T'), [1000]);
  const t = 1000 + O.tripMs;
  assert.equal(R.advance(f, t).find((x) => x.lien === 'S').p, 1);
});

cas('send: from session (0) to thread (1); delivery: the reverse', () => {
  const f = R.createQueue();
  R.schedule(f, [{ lien: 'L', sens: 'envoi' }, { lien: 'M', sens: 'livraison' }], 0);
  const [e1, l1] = R.advance(f, 1);
  assert.ok(e1.p < 0.05 && l1.p > 0.95);
  const [e2, l2] = R.advance(f, O.tripMs - 1);
  assert.ok(e2.p > 0.95 && l2.p < 0.05);
  const [e3] = R.advance(f, O.tripMs / 2);
  assert.ok(Math.abs(e3.p - 0.5) < 1e-9);
});

cas('the trail follows the electron on the side it comes from', () => {
  const f = R.createQueue();
  R.schedule(f, [{ lien: 'L', sens: 'envoi' }, { lien: 'M', sens: 'livraison' }], 0);
  const [e, l] = R.advance(f, O.tripMs / 2);
  assert.equal(e.trainee.length, O.trainee);
  assert.ok(e.trainee.every((p) => p < e.p));
  assert.ok(l.trainee.every((p) => p > l.p));
  assert.ok(e.trainee.every((p) => p >= 0 && p <= 1));
});

cas('reduced motion: still in the middle of the line, visible for the same duration', () => {
  const f = R.createQueue();
  R.schedule(f, [{ lien: 'L', sens: 'envoi' }], 0);
  const [a] = R.advance(f, 10, { reduced: true });
  assert.equal(a.p, 0.5);
  assert.deepEqual(a.trainee, []);
  assert.equal(R.advance(f, O.tripMs - 1, { reduced: true }).length, 1);
});

cas('a very long burst is bounded in time: one at a time, beyond maxWaitMs abandoned', () => {
  const f = R.createQueue();
  R.schedule(f, Array.from({ length: 200 }, () => ({ lien: 'L', sens: 'envoi' })), 0);
  const debuts = f.electrons.map((x) => x.start);
  for (let i = 1; i < debuts.length; i++) assert.ok(debuts[i] >= debuts[i - 1] + O.tripMs);
  assert.ok(Math.max(...debuts) <= O.maxWaitMs);
  assert.equal(f.electrons.length, Math.floor(O.maxWaitMs / O.tripMs) + 1);
});

cas('the electron keeps what the caller gives it (color)', () => {
  const f = R.createQueue();
  R.schedule(f, [{ lien: 'L', sens: 'envoi', couleur: '#abc' }], 0);
  assert.equal(R.advance(f, 0)[0].couleur, '#abc');
});

cas('a missing line re-reads the graph, once per debounce', () => {
  const r = R.createReread();
  assert.equal(R.mustReread(r, true, 0), true);
  assert.equal(R.mustReread(r, true, 1000), false);
  assert.equal(R.mustReread(r, true, O.relectureMs), true);
  assert.equal(R.mustReread(r, false, 10 * O.relectureMs), false);
});

cas('the electron of a missing line waits for the new graph, then expires', () => {
  const att = R.createWaiter();
  R.retain(att, [{ code: 'x', sens: 'envoi' }, { code: 'y', sens: 'envoi' }], 0);
  const resoudre = (e) => (e.code === 'x' ? 't88|s:x' : null);
  assert.deepEqual(R.takeBack(att, resoudre, 10), [{ code: 'x', sens: 'envoi', lien: 't88|s:x' }]);
  assert.deepEqual(R.takeBack(att, resoudre, 20), []);
  assert.deepEqual(R.takeBack(att, (e) => 't|' + e.code, O.attenteTraitMs + 1), []);
});

// Former values: core 3 px, head at 0.95, first trail 0.44, no halo.
cas('head is a larger core than before, opaque, with a wide additive halo', () => {
  const t = R.electronLook(0, O.trainee);
  assert.ok(t.coeurPx >= 4, `cœur ${t.coeurPx} px`);
  assert.ok(t.opaciteCoeur >= 0.99 && t.opaciteCoeur <= 1);
  assert.ok(t.haloPx >= 4 * t.coeurPx, `halo ${t.haloPx} px`);
  assert.ok(t.opaciteHalo >= 0.7 && t.opaciteHalo <= 1);
});

cas('the trail is much more visible than before (0.44) and fades toward the tail', () => {
  const a = Array.from({ length: O.trainee + 1 }, (_, k) => R.electronLook(k, O.trainee));
  assert.ok(a[1].opaciteCoeur >= 0.7, `première traînée ${a[1].opaciteCoeur}`);
  for (let k = 1; k <= O.trainee; k++) {
    assert.ok(a[k].opaciteCoeur < a[k - 1].opaciteCoeur);
    assert.ok(a[k].coeurPx < a[k - 1].coeurPx);
    assert.ok(a[k].haloPx < a[k - 1].haloPx);
    assert.ok(a[k].opaciteHalo < a[k - 1].opaciteHalo);
    assert.ok(a[k].opaciteCoeur > 0 && a[k].coeurPx > 0);
  }
  assert.ok(a[O.trainee].opaciteCoeur >= 0.3, 'the trail tail stays visible');
});

cas('the last trail point stays larger than the old one', () => {
  assert.ok(R.electronLook(O.trainee, O.trainee).coeurPx > 3 * (1 - 0.16 * O.trainee));
});

cas('trip duration and scheduling do not change', () => {
  assert.equal(O.tripMs, 3200);
  assert.equal(O.trainee, 4);
});

// Humans receive electrons on threads they participate in (wrote or mute member), never for their own messages.
const humMsg = (fil, author) => ({ thread_id: fil, author });
const parts = new Map([['emma@host', new Set([88, 90])]]);

cas('a message in a thread where the human takes part rises up to them', () => {
  assert.deepEqual(R.humanDeliveries([humMsg(88, null), humMsg(88, null), humMsg(90, null)], parts),
    [{ hum: 'emma@host', thread_id: 88, n: 2 }, { hum: 'emma@host', thread_id: 90, n: 1 }]);
});

cas('a thread where they do not take part: nothing', () => {
  assert.deepEqual(R.humanDeliveries([humMsg(91, null)], parts), []);
});

cas('their own message does not come back to them; another human message does', () => {
  assert.deepEqual(R.humanDeliveries([humMsg(88, 'emma@host')], parts), []);
  const deux = new Map([['emma@host', new Set([88])], ['alice@x', new Set([88])]]);
  assert.deepEqual(R.humanDeliveries([humMsg(88, 'alice@x')], deux),
    [{ hum: 'emma@host', thread_id: 88, n: 1 }]);
});

cas('participations are read from the human-thread lines of the graph', () => {
  const p = R.humanParticipations([
    { __hum: 'emma@host', __tid: 88 }, { __hum: 'emma@host', __tid: 90 },
    { __tid: 88 },
  ]);
  assert.deepEqual([...p.get('emma@host')].sort(), [88, 90]);
  assert.equal(p.size, 1);
});

const taker = (who, ...alias) => ({ who, alias });
const board = (...takersOfThread) => new Map([[88, takersOfThread]]);
const sent = (lands = 0) => {
  const e = R.createDeliveries(100);
  R.awaitDeliveries(e, [msg(101, 88, 'A')], lands);
  return e;
};
const held = (e, takers, now = 1) => [...R.waitingThreads(e, takers, now)];

cas('it waits once the send has landed, until every other session has its receipt', () => {
  const e = sent(3200);
  const takers = board(taker('A'), taker('B'), taker('C'));
  assert.deepEqual(held(e, takers, 3199), []);
  assert.deepEqual(held(e, takers, 3200), [88]);
  R.recordDeliveries(e, [liv('B', 88, 101)]);
  assert.deepEqual(held(e, takers, 9000), [88], 'C has no receipt yet');
  R.recordDeliveries(e, [liv('C', 88, 101)]);
  assert.deepEqual(held(e, takers, 9001), []);
  assert.equal(e.owing.length, 0);
});

cas('a receipt short of the message does not end the wait; time never does', () => {
  const e = sent();
  const takers = board(taker('B'));
  R.recordDeliveries(e, [liv('B', 88, 100)]);
  assert.deepEqual(held(e, takers, 3_600_000), [88]);
});

cas('the author owes nothing to itself; a session that left or ended no longer counts', () => {
  assert.deepEqual(held(sent(), board(taker('A'))), []);
  const e = sent();
  assert.deepEqual(held(e, board(taker('A'), taker('B'))), [88]);
  assert.deepEqual(held(e, board(taker('A'))), []);
});

cas('a session that joins later awaits nothing of an earlier message', () => {
  const e = sent();
  assert.deepEqual(held(e, board(taker('B'))), [88]);
  R.recordDeliveries(e, [liv('B', 88, 101)]);
  assert.deepEqual(held(e, board(taker('B'), taker('D'))), []);
});

cas('a thread not yet on the board keeps its message, and a receipt kept under a code counts', () => {
  const e = sent();
  assert.deepEqual(held(e, new Map()), []);
  assert.equal(e.owing.length, 1);
  R.recordDeliveries(e, [liv('c:x1', 88, 101)]);
  assert.deepEqual(held(e, board(taker('B', 'c:x1'))), []);
});

cas('nothing from before the view opened is awaited, and the memory stays bounded', () => {
  const e = R.createDeliveries(100);
  R.awaitDeliveries(e, [msg(100, 88, 'A')], 0);
  assert.equal(e.owing.length, 0);
  R.awaitDeliveries(e, Array.from({ length: 5000 }, (_, i) => msg(101 + i, 88, 'A')), 0);
  assert.ok(e.owing.length <= R.ELECTRONS.memory);
});

cas('a send queued behind a burst lands later: the glow waits for its electron', () => {
  const e = sent(0);
  const f = R.createQueue();
  R.schedule(f, [{ lien: 'L', sens: 'envoi' }, { lien: 'L', sens: 'envoi', mid: 101 }], 1000);
  R.landDeliveries(e, f.electrons);
  const lands = 1000 + O.tripMs + O.tripMs;
  assert.deepEqual(held(e, board(taker('B')), lands - 1), []);
  assert.deepEqual(held(e, board(taker('B')), lands), [88]);
});

cas('the glow breathes, and holds still in reduced motion', () => {
  assert.equal(R.waitingPulse(0), 0);
  assert.equal(R.waitingPulse(O.battementMs / 2), 1);
  assert.equal(R.waitingPulse(0, true), 1);
  assert.equal(R.waitingPulse(O.battementMs / 3, true), 1);
});

console.log(`${n - echecs}/${n} cas passés`);
if (echecs) process.exit(1);
